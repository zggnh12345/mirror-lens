package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/auth"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// syncTrusted 把「勾了信任」的源推给网关，改完立刻生效。
// 推之前先推进钉住状态机：没有解析结果的源在这里补一次解析，
// 失败进入 24h 过渡窗口，而不是直接断掉私有下载。
func (s *Server) syncTrusted() error {
	if err := s.migrateLegacyPinHosts(); err != nil {
		return err
	}
	list, err := s.st.ListTrustedRelays()
	if err != nil {
		return err
	}
	s.ensurePins(list)
	if list, err = s.st.ListTrustedRelays(); err != nil {
		return err
	}
	out := make([]gateway.TrustedRelay, 0, len(list))
	for _, t := range list {
		out = append(out, gateway.TrustedRelay{
			ID: t.ID, Name: t.Name, URL: t.URL,
			PinHost: t.PinHost, PinIPv4: t.PinIPv4, PinIPv6: t.PinIPv6,
			PinState: t.PinState, GraceEnd: time.Unix(t.PinGraceUntil, 0),
		})
	}
	s.gw.SetTrusted(out)
	return nil
}

// syncTrustedOrFailClosed 在 Endpoint/合并等路由变更后刷新网关信任快照。
// 刷新失败时清空白名单（fail closed），不能让网关继续使用旧 Host/pin。
func (s *Server) syncTrustedOrFailClosed() error {
	if err := s.syncTrusted(); err != nil {
		s.gw.SetTrusted(nil)
		return err
	}
	return nil
}

// trusted 列出所有已有源及各自的信任标记——面板直接勾选，不用手输地址。
func (s *Server) trusted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	list, err := s.st.ListSources()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	gs, err := s.st.ListGroups()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	pins, err := s.st.ListTrustedRelays()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	byID := make(map[int64]store.TrustedRelay, len(pins))
	for _, p := range pins {
		byID[p.ID] = p
	}
	out := make([]map[string]any, 0, len(list))
	alerts := make([]map[string]any, 0)
	for _, x := range list {
		pin := byID[x.ID]
		confirm := map[string]any{}
		if eid, egen, origin, ok, err := s.st.SourceRouteEndpointInfo(x.ID); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		} else if ok {
			confirm["endpoint_id"] = eid
			confirm["endpoint_gen"] = egen
			confirm["host"] = store.RelayHost(origin)
		}
		// 窗口到期但还没重启/改配置时，面板按实际生效状态显示：
		// 网关已经在拒绝拨号，这里不能还写着「过渡中」。
		if pin.PinState == "unresolved" && pin.PinGraceUntil > 0 && time.Now().Unix() >= pin.PinGraceUntil {
			pin.PinState = "expired"
		}
		if pin.ID != 0 {
			if reason := relayPausedReason(pin); reason != "" {
				alerts = append(alerts, map[string]any{
					"id": pin.ID, "name": pin.Name, "reason": reason, "level": "paused",
				})
			} else if pin.PinState == "unresolved" {
				alerts = append(alerts, map[string]any{
					"id": pin.ID, "name": pin.Name, "reason": "未钉住，迁移窗口内沿用系统解析", "level": "warning",
				})
			} else if pin.PinState == "pending" {
				alerts = append(alerts, map[string]any{
					"id": pin.ID, "name": pin.Name, "reason": "已按当前解析钉住新地址，待确认", "level": "pending",
				})
			}
			if drift := s.pinDriftDetail(x.ID); drift != "" {
				alerts = append(alerts, map[string]any{
					"id": pin.ID, "name": pin.Name, "reason": "DNS 已漂移（保持原 pin，不自动切换）：" + drift, "level": "warning",
				})
			}
		}
		out = append(out, map[string]any{
			"id":                   x.ID,
			"name":                 x.Name,
			"base_url":             x.BaseURL,
			"status":               x.Status,
			"enabled":              x.Enabled,
			"trusted":              x.Trusted,
			"group_id":             x.GroupID,
			"pin_host":             pin.PinHost,
			"pin_ipv4":             pin.PinIPv4,
			"pin_ipv6":             pin.PinIPv6,
			"pin_state":            pin.PinState,
			"pin_at":               pin.PinAt,
			"pin_confirmed_at":     pin.PinConfirmedAt,
			"pin_grace_until":      pin.PinGraceUntil,
			"pin_drift":            s.pinDriftDetail(x.ID),
			"confirm_host_request": confirm,
		})
	}
	writeJSON(w, 200, map[string]any{"sources": out, "groups": gs, "alerts": alerts})
}

// trustedItem 只改一个源的信任标记：PATCH {"trusted": true|false}。
func (s *Server) trustedItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/trusted/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "id 不合法"})
		return
	}
	if r.Method != http.MethodPatch {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		Trusted     *bool   `json:"trusted"`
		PinIPv4     *string `json:"pin_ipv4"`
		PinIPv6     *string `json:"pin_ipv6"`
		ConfirmHost *bool   `json:"confirm_host"`
		EndpointID  *int64  `json:"endpoint_id"`
		EndpointGen *int64  `json:"endpoint_gen"`
		Host        *string `json:"host"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Trusted == nil && in.PinIPv4 == nil && in.PinIPv6 == nil && in.ConfirmHost == nil) {
		writeJSON(w, 400, map[string]string{"error": "需要 trusted、pin_ipv4/pin_ipv6 或 confirm_host 字段"})
		return
	}

	// TP-05/06：显式确认当前路由 Host；不可与普通信任/手工 IP 混用。
	if in.ConfirmHost != nil {
		if !*in.ConfirmHost {
			writeJSON(w, 400, map[string]string{"error": "confirm_host 必须为 true"})
			return
		}
		if in.Trusted != nil || in.PinIPv4 != nil || in.PinIPv6 != nil {
			writeJSON(w, 400, map[string]string{"error": "confirm_host 不得与 trusted/pin_ipv4/pin_ipv6 混用"})
			return
		}
		if in.EndpointID == nil || in.EndpointGen == nil || in.Host == nil || *in.EndpointID <= 0 || *in.EndpointGen < 0 || strings.TrimSpace(*in.Host) == "" {
			writeJSON(w, 400, map[string]string{"error": "confirm_host 需要有效 endpoint_id、endpoint_gen 与 host"})
			return
		}
		ok, err := s.st.ConfirmTrustedHost(id, *in.EndpointID, *in.EndpointGen, *in.Host, s.actor(r), auth.ClientIP(r))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, 409, map[string]string{"error": "确认对象已变化、无可路由来源或未勾选信任；请重新核对"})
			return
		}
		// 确认已落库后立刻撤下旧 pin；即使重新解析失败，旧 IP 也不能继续
		// 被网关使用。成功后再由 syncTrusted 装回新 pin。
		s.gw.RemoveTrusted(id)
		if err := s.repinConfirmedHost(id); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := s.syncTrusted(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "note": "已确认新 Host；旧 IP 已清空并重新解析"})
		return
	}

	// 手动钉 IP：管理员显式确认，直接进入 confirmed；非法地址整体拒绝，
	// 避免把半截地址写进拨号白名单。
	if in.PinIPv4 != nil || in.PinIPv6 != nil {
		v4, v6 := "", ""
		if in.PinIPv4 != nil {
			v4 = strings.TrimSpace(*in.PinIPv4)
		}
		if in.PinIPv6 != nil {
			v6 = strings.TrimSpace(*in.PinIPv6)
		}
		if err := checkPinList(v4, true); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := checkPinList(v6, false); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		ok, err := s.st.UpdateRelayPin(id, v4, v6)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "源不存在或未勾选信任"})
			return
		}
		if err := s.syncTrusted(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "note": "已按手工地址钉住（confirmed），立即生效"})
		return
	}

	ok, err := s.st.SetSourceTrusted(id, *in.Trusted)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "源不存在"})
		return
	}
	if err := s.syncTrusted(); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if *in.Trusted {
		writeJSON(w, 200, map[string]any{"ok": true, "note": "已加入竞速白名单，立即生效"})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "note": "已移出白名单"})
}
