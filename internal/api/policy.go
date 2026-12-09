package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// policies 提供 Host 只读汇总与某 Host 下 Source 级策略列表。
// 多源开关仍由 config.yaml 管理，这里只读展示，不提供修改。
func (s *Server) policies(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	host := strings.TrimSpace(r.URL.Query().Get("host"))
	if host == "" {
		hosts, err := s.st.ListPolicyHosts()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		var allowed []string
		if cfg := s.cfg.Load(); cfg != nil {
			allowed = cfg.Registry.MultiOriginHosts
		}
		writeJSON(w, 200, map[string]any{
			"hosts":              hosts,
			"multi_origin_hosts": allowed,
		})
		return
	}
	items, err := s.st.ListRealmPolicies(host)
	if err != nil {
		// §3.8.8：多个有效 preferred 是数据库异常，必须 500 + 稳定码，
		// 不得用 400 或静默择一。
		if errors.Is(err, store.ErrRealmPreferredConflict) {
			writeJSON(w, 500, map[string]any{"error": "realm_preferred_conflict", "message": err.Error()})
			return
		}
		writeJSON(w, 400, map[string]any{"error": "realm_invalid", "message": err.Error()})
		return
	}
	for _, it := range items {
		if it.Reason == "realm_preferred_conflict" {
			writeJSON(w, 500, map[string]any{"error": "realm_preferred_conflict",
				"message": "同一 Node 存在多个有效 preferred Endpoint"})
			return
		}
	}
	writeJSON(w, 200, map[string]any{"host": host, "sources": items})
}

// policyItem 读取、替换或删除一条 Source 级 Realm 策略。
// 删除即停用语义：运行时必须 fail closed，不虚构 enabled 字段。
func (s *Server) policyItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/policies/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "id 不对"})
		return
	}
	host := strings.TrimSpace(r.URL.Query().Get("host"))
	if host == "" {
		writeJSON(w, 400, map[string]string{"error": "缺少 host"})
		return
	}
	// G0-REALM-P0-01：Node 级写接口已废弃，必须显式 409 并在任何 Store
	// 读写/审计之前返回；Realm 写入唯一入口是 Endpoint 级 realm-policy。
	if r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
		writeJSON(w, 409, map[string]any{
			"error":                "legacy_policy_endpoint_required",
			"endpoint_id_required": true,
			"message":              "Realm 策略必须按 Endpoint 提交：/api/sources/{id}/endpoints/{eid}/realm-policy",
		})
		return
	}
	switch r.Method {
	case http.MethodGet:
		p, err := s.st.GetRealmPolicy(id, host)
		if errors.Is(err, store.ErrNoActiveEndpoint) {
			writeJSON(w, 404, map[string]any{"error": "no_preferred_enabled_endpoint", "reason": "no_preferred_enabled_endpoint"})
			return
		}
		if errors.Is(err, store.ErrRealmPreferredConflict) {
			writeJSON(w, 500, map[string]any{"error": "realm_preferred_conflict", "message": err.Error()})
			return
		}
		if errors.Is(err, v2auth.ErrPolicyMissing) {
			writeJSON(w, 404, map[string]any{"error": "realm_policy_missing", "reason": "realm_policy_missing"})
			return
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, p)
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

// policyAudit 返回策略变更事件。source_id=0 表示全部。
func (s *Server) policyAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var sid int64
	if v := strings.TrimSpace(r.URL.Query().Get("source_id")); v != "" {
		sid, _ = strconv.ParseInt(v, 10, 64)
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.st.ListPolicyEvents(sid, limit)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"events": events})
}

// realmPolicyAuditDetail 写 Endpoint/Host/代次与新旧 Realm，不写凭据明文。
func realmPolicyAuditDetail(endpointID int64, host string, old *store.RealmPolicy, primary string, extra []string, gen int64) string {
	oldDesc := "无"
	if old != nil {
		oldDesc = old.PrimaryRealm
		if len(old.ExtraRealms) > 0 {
			oldDesc += " + " + strings.Join(old.ExtraRealms, ",")
		}
	}
	newDesc := primary
	if len(extra) > 0 {
		newDesc += " + " + strings.Join(extra, ",")
	}
	if newDesc == "" {
		newDesc = "删除"
	}
	return "endpoint=" + strconv.FormatInt(endpointID, 10) + " host=" + host +
		" gen=" + strconv.FormatInt(gen, 10) + " old=" + oldDesc + " new=" + newDesc
}
