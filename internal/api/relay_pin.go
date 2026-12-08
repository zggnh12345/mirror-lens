package api

import (
	"context"
	"fmt"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"log"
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
