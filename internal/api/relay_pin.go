package api

import (
	"context"
	"fmt"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"log"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// relayLookup 可被测试替换，避免用例真的去查 DNS。
var relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// bogusPinAddr 只用于错误原因展示；安全判定只认 safehttp.CheckIPStrict。
// 刻意不维护第二套网段清单，避免与 safehttp 内置清单漂移（PIN-02..08）：
// 创建阶段放行、拨号阶段才拒的“半开”状态必须由单一事实源消除。
func bogusPinAddr(a netip.Addr) string {
	a = a.Unmap()
	if err := safehttp.Default().CheckIPStrict(a); err != nil {
		return err.Error()
	}
	return ""
}

// ensurePins 推进信任中转的钉住状态机。只在启动和面板改动时跑：
//
//	""            → 解析成功：pending（钉住本次结果）；失败：unresolved + 迁移窗口
//	pending       → 不动（永不重新解析）
//	confirmed     → 不动（只认管理员填的地址）
//	stale         → 不动（沿用上一次可用地址，拒绝新 DNS）
//	unresolved    → 窗口内重试，成功转 pending；窗口到期转 expired
//	expired       → 不动（禁止拨号）
//
// 失败不阻断信任源加载：窗口内仍按旧版系统解析走，只是单独计数并告警。

// repinConfirmedHost 仅用于显式确认新 Host 之后：清空旧 IP 后重新解析并
// 钉住新 pin。它不参与 ensurePins 对“未确认状态”的自动扫描；任何解析或
// 公网校验失败都不会回退系统 DNS。
func (s *Server) repinConfirmedHost(id int64) error {
	timeout := 5 * time.Second
	if cfg := s.cfg.Load(); cfg != nil {
		if d := cfg.Relay.ResolverTimeout.Duration; d > 0 {
			timeout = d
		}
	}
	list, err := s.st.ListTrustedRelays()
	if err != nil {
		return err
	}
	var relay *store.TrustedRelay
	for i := range list {
		if list[i].ID == id {
			relay = &list[i]
			break
		}
	}
	if relay == nil {
		return fmt.Errorf("源不存在或未勾选信任")
	}
	// 同一 Host 已 confirmed 且 IP 未清空时，确认接口是幂等的；此处直接
	// 保留现有 pin，不能误判成“状态已变化”而返回 500。
	if relay.PinState == "confirmed" {
		return nil
	}
	if relay.PinState != "" {
		return fmt.Errorf("显式确认状态已变化，请重新核对")
	}
	v4, v6, err := resolveRelayHost(relay.PinHost, timeout)
	if err != nil {
		return fmt.Errorf("重新确认 Host 后解析/校验失败: %w", err)
	}
	if err := s.st.SetRelayPin(relay.ID, "pending", strings.Join(v4, ","), strings.Join(v6, ","), 0); err != nil {
		return err
	}
	return nil
}

// relayResolverTimeout / relayGrace 读取全局信任中转策略（带默认值）。
func (s *Server) relayResolverTimeout() time.Duration {
	if cfg := s.cfg.Load(); cfg != nil && cfg.Relay.ResolverTimeout.Duration > 0 {
		return cfg.Relay.ResolverTimeout.Duration
	}
	return 5 * time.Second
}

func (s *Server) relayGrace() time.Duration {
	if cfg := s.cfg.Load(); cfg != nil && cfg.Relay.PinGraceHours > 0 {
		return time.Duration(cfg.Relay.PinGraceHours) * time.Hour
	}
	return 24 * time.Hour
}

// allStrictPublicIPs 判断列表中的每个地址都是严格公网地址（含去重后的有效解析）。
func allStrictPublicIPs(list []string) bool {
	guard := safehttp.Default()
	for _, s := range list {
		ip, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil {
			return false
		}
		if err := guard.CheckIPStrict(ip); err != nil {
			return false
		}
	}
	return true
}

func intersectsIPs(a, b []string) bool {
	set := make(map[string]bool, len(b))
	for _, v := range b {
		set[v] = true
	}
	for _, v := range a {
		if set[v] {
			return true
		}
	}
	return false
}

// migrateLegacyPinHosts 为旧库遗留的「confirmed + pin_host 为空」信任源补站点名。
// 只有旧 IP 全部为严格公网且当前解析仍命中至少一个旧 IP 时，才沿用旧 IP 并
// 保持 confirmed；否则清空旧 IP、按当前解析写 pending 并告警；解析失败则
// 进入现有迁移窗口（unresolved，到期 expired），绝不静默继续信任旧地址。
func (s *Server) migrateLegacyPinHosts() error {
	rows, err := s.st.LegacyConfirmedEmptyPinRelays()
	if err != nil {
		return err
	}
	timeout := s.relayResolverTimeout()
	grace := s.relayGrace()
	for _, r := range rows {
		origin, ok, err := s.st.SourceRouteOrigin(r.ID)
		if err != nil {
			return err
		}
		if !ok {
			continue // 无路由时 ListTrustedRelays 会标记 source_not_routable（fail closed）
		}
		want := store.RelayHost(origin)
		if want == "" {
			continue
		}
		old := append(store.RelayPinIPs(r.PinIPv4), store.RelayPinIPs(r.PinIPv6)...)
		oldValid := len(old) > 0 && allStrictPublicIPs(old)
		v4, v6, rerr := resolveRelayHost(want, timeout)
		if rerr == nil {
			resolved := append(append([]string{}, v4...), v6...)
			if oldValid && intersectsIPs(old, resolved) {
				ok, err := s.st.BackfillRelayPinHost(r.ID, want)
				if err != nil {
					return err
				}
				if ok {
					log.Printf("信任中转 %s 旧 pin_host 已自动补全为 %s：旧钉住 IP 与当前解析一致，保持 confirmed", r.Name, want)
				}
				continue
			}
			ok, err := s.st.MigrateLegacyRelayPin(r.ID, want, "pending",
				strings.Join(v4, ","), strings.Join(v6, ","), 0)
			if err != nil {
				return err
			}
			if ok {
				slog.Warn("信任中转旧 pin_host 已补全，但旧钉住 IP 未通过一致校验，已清空旧 IP 并按当前解析转 pending（待确认）", "source", r.Name, "pin_host", want)
			}
			continue
		}
		until := time.Now().Add(grace)
		migrated, err := s.st.MigrateLegacyRelayPin(r.ID, want, "unresolved", "", "", until.Unix())
		if err != nil {
			return err
		}
		if migrated {
			slog.Warn("信任中转旧 pin_host 已补全，但解析失败，进入迁移窗口",
				"source", r.Name, "pin_host", want, "error", rerr, "until", until.Format("2006-01-02 15:04"))
		}
	}
	return nil
}

// confirmedPinDriftLoop 的周期由 New 启动；此方法执行一次只读巡检：
// 只比较 confirmed pin 与当前 DNS，漂移仅记录告警，不改 pin/状态、不阻断拨号。
func (s *Server) checkConfirmedPinDriftOnce() {
	if s.st == nil {
		return
	}
	list, err := s.st.ListTrustedRelays()
	if err != nil {
		slog.Warn("信任中转 DNS 漂移巡检读取失败", "error", err)
		return
	}
	timeout := s.relayResolverTimeout()
	for _, t := range list {
		if t.PinState != "confirmed" || strings.TrimSpace(t.PinHost) == "" {
			continue
		}
		v4, v6, err := resolveRelayHost(t.PinHost, timeout)
		if err != nil {
			slog.Warn("信任中转 DNS 漂移巡检解析失败（保持原 pin）", "source", t.Name, "error", err)
			continue
		}
		pinned := append(store.RelayPinIPs(t.PinIPv4), store.RelayPinIPs(t.PinIPv6)...)
		resolved := append(append([]string{}, v4...), v6...)
		pinnedSet, resolvedSet := make(map[string]bool, len(pinned)), make(map[string]bool, len(resolved))
		for _, v := range pinned {
			pinnedSet[v] = true
		}
		for _, v := range resolved {
			resolvedSet[v] = true
		}
		same := len(pinnedSet) == len(resolvedSet)
		if same {
			for v := range pinnedSet {
				if !resolvedSet[v] {
					same = false
					break
				}
			}
		}
		if same {
			s.clearPinDrift(t.ID)
			continue
		}
		detail := fmt.Sprintf("钉住 %s，当前 DNS %s", strings.Join(pinned, ","), strings.Join(resolved, ","))
		s.setPinDrift(t.ID, detail)
		slog.Warn("信任中转 DNS 与已确认钉住地址不一致（保持原 pin，不自动切换）", "source", t.Name, "pinned", strings.Join(pinned, ","), "resolved", strings.Join(resolved, ","))
	}
}

func (s *Server) setPinDrift(id int64, detail string) {
	s.pinDriftMu.Lock()
	if s.pinDrift == nil {
		s.pinDrift = make(map[int64]string)
	}
	s.pinDrift[id] = detail
	s.pinDriftMu.Unlock()
}

func (s *Server) clearPinDrift(id int64) {
	s.pinDriftMu.Lock()
	delete(s.pinDrift, id)
	s.pinDriftMu.Unlock()
}

func (s *Server) pinDriftDetail(id int64) string {
	s.pinDriftMu.Lock()
	defer s.pinDriftMu.Unlock()
	return s.pinDrift[id]
}

// relayPausedReason 返回信任中转被暂停使用的可读原因；可拨号/迁移窗口内返回空串。
func relayPausedReason(t store.TrustedRelay) string {
	switch t.PinState {
	case "expired":
		return "钉住地址已过期，停止拨号"
	case "needs_reconfirmation":
		return "镜像 Host 已变化或历史 pin 为空，需重新确认"
	case "source_not_routable":
		return "无可路由 Endpoint，需重新确认"
	case "":
		return "尚未确认钉住地址"
	case "unresolved":
		// 迁移窗口内仍按系统解析拨号，不是暂停；窗口过后会先转成 expired。
		return ""
	}
	if strings.TrimSpace(t.PinHost) == "" {
		return "缺少钉住的主机名"
	}
	if len(store.RelayPinIPs(t.PinIPv4))+len(store.RelayPinIPs(t.PinIPv6)) == 0 {
		return "没有可用的钉住地址"
	}
	return ""
}

func (s *Server) ensurePins(list []store.TrustedRelay) {
	if len(list) == 0 {
		return
	}
	timeout := 5 * time.Second
	grace := 24 * time.Hour
	if cfg := s.cfg.Load(); cfg != nil {
		if d := cfg.Relay.ResolverTimeout.Duration; d > 0 {
			timeout = d
		}
		if h := cfg.Relay.PinGraceHours; h > 0 {
			grace = time.Duration(h) * time.Hour
		}
	}
	now := time.Now()
	var wg sync.WaitGroup
	for _, r := range list {
		switch r.PinState {
		case "pending", "confirmed", "stale", "expired", "needs_reconfirmation", "source_not_routable", "":
			continue
		case "unresolved":
			if r.PinGraceUntil > 0 && !now.Before(time.Unix(r.PinGraceUntil, 0)) {
				if err := s.st.SetRelayPin(r.ID, "expired", r.PinIPv4, r.PinIPv6, r.PinGraceUntil); err != nil {
					logging.Errorf("api: 信任中转 %s 标记 expired 失败: %v", r.Name, err)
				}
				log.Printf("信任中转 %s 迁移窗口已过仍未解析成功，停止拨号（expired）", r.Name)
				continue
			}
		}

		wg.Add(1)
		go func(r store.TrustedRelay) {
			defer wg.Done()
			v4, v6, err := resolveRelayHost(r.PinHost, timeout)
			if err == nil {
				if e := s.st.SetRelayPin(r.ID, "pending", strings.Join(v4, ","), strings.Join(v6, ","), 0); e != nil {
					logging.Errorf("api: 信任中转 %s 保存钉住结果失败: %v", r.Name, e)
					return
				}
				log.Printf("信任中转 %s 已钉住解析结果：v4=%v v6=%v", r.Name, v4, v6)
				return
			}
			if r.PinState == "unresolved" {
				logging.Errorf("信任中转 %s 仍解析失败：%v；继续沿用系统解析至 %s",
					r.Name, err, time.Unix(r.PinGraceUntil, 0).Format("2006-01-02 15:04"))
				return
			}
			until := now.Add(grace)
			if e := s.st.SetRelayPin(r.ID, "unresolved", "", "", until.Unix()); e != nil {
				logging.Errorf("api: 信任中转 %s 保存过渡状态失败: %v", r.Name, e)
				return
			}
			logging.Errorf("信任中转 %s 首次解析失败：%v；%s 内沿用系统解析（未钉住，高危）",
				r.Name, err, grace)
		}(r)
	}
	wg.Wait()
}

// checkPinList 校验管理员手填的地址：逐个合法、地址族对得上、且必须是
// 公网地址——否则「钉 IP」就成了绕过 Guard 连内网的后门。
func checkPinList(v string, want4 bool) error {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	ips := store.RelayPinIPs(v)
	if len(ips) != strings.Count(v, ",")+1 {
		return fmt.Errorf("含非法地址，逗号分隔只填 IP")
	}
	guard := safehttp.Default()
	for _, s := range ips {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return fmt.Errorf("%q 不是合法 IP", s)
		}
		if ip.Unmap().Is4() != want4 {
			return fmt.Errorf("%s 与地址族不符", s)
		}
		// 创建阶段与拨号阶段共用同一严格判定（public-only），
		// 不因 AllowPrivate/AllowLoopback 等配置放行任何非公网地址。
		if err := guard.CheckIPStrict(ip); err != nil {
			return fmt.Errorf("%s 不能作为拨号地址：%v", s, err)
		}
	}
	return nil
}

// resolveRelayHost 解析并过滤结果：只留公网地址，按解析器返回顺序
// 分别保留 v4/v6，去重。域名已经是 IP 字面量时直接用它。
func resolveRelayHost(hostport string, timeout time.Duration) (v4, v6 []string, err error) {
	host := hostport
	if h, _, e := net.SplitHostPort(hostport); e == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return nil, nil, fmt.Errorf("缺少域名")
	}
	guard := safehttp.Default()
	if ip, e := netip.ParseAddr(host); e == nil {
		if e := guard.CheckIPStrict(ip); e != nil {
			return nil, nil, e
		}
		if ip.Unmap().Is4() {
			return []string{ip.Unmap().String()}, nil, nil
		}
		return nil, []string{ip.Unmap().String()}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	addrs, err := relayLookup(ctx, host)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, a := range addrs {
		a = a.Unmap()
		if !a.IsValid() || seen[a.String()] {
			continue
		}
		// 解析结果同样走严格 public-only；bogusPinAddr 仅用于日志原因展示。
		if e := guard.CheckIPStrict(a); e != nil {
			log.Printf("信任中转 %s 的解析结果被拒绝：%v", host, e)
			continue
		}
		seen[a.String()] = true
		if a.Is4() {
			v4 = append(v4, a.String())
		} else {
			v6 = append(v6, a.String())
		}
	}
	if len(v4)+len(v6) == 0 {
		return nil, nil, fmt.Errorf("%s 没有可用的公网地址", host)
	}
	return v4, v6, nil
}
