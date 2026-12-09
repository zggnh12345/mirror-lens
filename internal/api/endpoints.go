package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// sourceEndpoints 处理 /api/sources/{id}/endpoints 及其子路径。
// 与 sourceHosts 同构：路由由 sourceItem 在解析 id 之前分流。
func (s *Server) sourceEndpoints(w http.ResponseWriter, r *http.Request, rest string) {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] != "endpoints" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "id 不对"})
		return
	}
	if _, err := s.st.GetSource(id); err != nil {
		writeJSON(w, 404, map[string]string{"error": "Source 不存在"})
		return
	}
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			res, err := s.st.EndpointBatchState(id)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]any{"source_id": id, "endpoints": res.Endpoints,
				"retired_endpoint_ids": res.RetiredEndpointIDs,
				"routable":             res.Routable, "base_url_mirror": res.BaseURLMirror,
				"policy_initialization": res.PolicyInitialization})
		case http.MethodPut:
			type endpointWire struct {
				store.EndpointUpdate
				Origin        string `json:"origin"`
				NodeID        int64  `json:"node_id"`
				Scheme        string `json:"scheme"`
				AddressKind   string `json:"address_kind"`
				CanonicalHost string `json:"canonical_host"`
				EffectivePort int    `json:"effective_port"`
				Gen           int64  `json:"gen"`
				Health        string `json:"health"`
				LastProbeAt   int64  `json:"last_probe_at"`
				Fails         int    `json:"fails"`
				LatencyMS     int64  `json:"latency_ms"`
				TLSOK         bool   `json:"tls_ok"`
				CertDays      int    `json:"cert_days"`
				HTTPCode      int    `json:"http_code"`
				ErrorText     string `json:"error"`
			}
			var in struct {
				Endpoints        []endpointWire `json:"endpoints"`
				ConfirmRetireAll bool           `json:"confirm_retire_all"`
			}
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
				return
			}
			if unknown, idx := firstUnknownArrayField(raw, "endpoints", []string{"id", "url", "origin", "enabled", "preferred", "tls_server_name", "node_id", "scheme", "address_kind", "canonical_host", "effective_port", "gen", "health", "last_probe_at", "fails", "latency_ms", "tls_ok", "cert_days", "http_code", "error"}); unknown != "" {
				writeJSON(w, 400, map[string]any{"error": "unknown_field", "field": unknown, "index": idx})
				return
			}
			if field, idx, ok := requireExplicitBooleans(raw, "endpoints", "enabled", "preferred"); !ok {
				writeJSON(w, 400, map[string]any{"error": "missing_boolean", "field": field, "index": idx})
				return
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
				return
			}
			updates := make([]store.EndpointUpdate, 0, len(in.Endpoints))
			for i := range in.Endpoints {
				u := in.Endpoints[i].EndpointUpdate
				u.URL = strings.TrimSpace(u.URL)
				if u.URL == "" {
					u.URL = strings.TrimSpace(in.Endpoints[i].Origin)
				}
				u.TLSServerName = strings.TrimSpace(u.TLSServerName)
				if u.URL == "" {
					writeJSON(w, 400, map[string]string{"error": "缺少 url", "field": "endpoints"})
					return
				}
				updates = append(updates, u)
			}
			res, err := s.st.BatchUpdateEndpoints(id, updates, in.ConfirmRetireAll)
			if err != nil {
				writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
				return
			}
			s.eng.InvalidateSource(id)
			if err := s.syncTrustedOrFailClosed(); err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			if res.PolicyInitialization.Status == "skipped_no_caps" {
				slog.Info("Endpoint Realm 初始化跳过：源缺少 host caps",
					"source_id", id, "status", res.PolicyInitialization.Status,
					"hosts", len(res.PolicyInitialization.Hosts))
			}
			s.audit(r, "source_endpoints_batch_update", strconv.FormatInt(id, 10), "", true)
			writeJSON(w, 200, map[string]any{
				"ok": true, "source_id": id, "endpoints": res.Endpoints,
				"retired_endpoint_ids": res.RetiredEndpointIDs, "routable": res.Routable,
				"base_url_mirror": res.BaseURLMirror, "policy_initialization": res.PolicyInitialization,
			})
		case http.MethodPost:
			// 所有者裁决 5a：首个 Endpoint 也必须走批量写入，POST 单条入口废弃。
			// 用 405 明确拒绝，不保留隐藏旧路径；UI 已改为 GET + PUT 全量列表。
			w.Header().Set("Allow", "GET, PUT")
			writeJSON(w, 405, map[string]string{
				"error": "endpoint_add_removed_use_batch",
				"hint":  "使用 PUT /api/sources/{id}/endpoints 提交完整列表（新条目 id=0）",
			})
		default:
			writeJSON(w, 405, map[string]string{"error": "method"})
		}
		return
	}

	eid, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || eid <= 0 {
		writeJSON(w, 400, map[string]string{"error": "endpoint id 不对"})
		return
	}
	ep, err := s.st.GetEndpoint(eid)
	if err != nil || ep.NodeID != id {
		// §3.8.8：Realm 路由上的 Endpoint 归属错误必须给稳定码，
		// 不能只给人类文本，否则客户端无法按 code 分支。
		if len(parts) >= 4 && parts[3] == "realm-policy" {
			writeJSON(w, 404, map[string]any{"error": "realm_endpoint_not_found", "message": "Endpoint 不存在"})
			return
		}
		writeJSON(w, 404, map[string]string{"error": "Endpoint 不存在"})
		return
	}
	if len(parts) == 3 {
		if r.Method != http.MethodDelete {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		if err := s.st.RetireEndpoint(eid); err != nil {
			writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
			return
		}
		s.eng.InvalidateSource(id)
		if err := s.syncTrustedOrFailClosed(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		s.audit(r, "source_endpoint_retire", strconv.FormatInt(id, 10), strconv.FormatInt(eid, 10), true)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if len(parts) != 4 {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	switch parts[3] {
	case "diagnostics":
		if r.Method != http.MethodGet {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		diag, err := s.st.EndpointDiagnostic(id, eid)
		if err != nil {
			writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"source_id": id, "endpoint": diag})
	case "enabled":
		if r.Method != http.MethodPut {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		if err := s.st.SetEndpointEnabled(eid, in.Enabled); err != nil {
			writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
			return
		}
		s.eng.InvalidateSource(id)
		if err := s.syncTrustedOrFailClosed(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		action := "source_endpoint_disable"
		if in.Enabled {
			action = "source_endpoint_enable"
		}
		s.audit(r, action, strconv.FormatInt(id, 10), strconv.FormatInt(eid, 10), true)
		writeJSON(w, 200, map[string]any{"ok": true})
	case "preferred":
		if r.Method != http.MethodPut {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		var in struct {
			Preferred bool `json:"preferred"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		if err := s.st.SetEndpointPreferred(eid, in.Preferred); err != nil {
			writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
			return
		}
		s.eng.InvalidateSource(id)
		if err := s.syncTrustedOrFailClosed(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		s.audit(r, "source_endpoint_prefer", strconv.FormatInt(id, 10), strconv.FormatInt(eid, 10), true)
		writeJSON(w, 200, map[string]any{"ok": true})
	case "realm-policy":
		s.endpointRealmPolicy(w, r, id, eid)
	default:
		writeJSON(w, 404, map[string]string{"error": "not found"})
	}
}

// endpointRealmPolicy 是 Endpoint 级 Realm 的唯一生产写入口（G0-REALM-P0-01）。
func (s *Server) endpointRealmPolicy(w http.ResponseWriter, r *http.Request, nodeID, endpointID int64) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeRealmInvalid(w, "查询参数格式不对")
		return
	}
	host := strings.TrimSpace(query.Get("host"))
	writeRow := func(p *store.RealmPolicy, status int) {
		writeJSON(w, status, map[string]any{
			"source_id": nodeID, "endpoint_id": endpointID, "host": p.Host,
			"primary_realm": p.PrimaryRealm, "extra_realms": p.ExtraRealms,
			"policy_gen": p.PolicyGen,
		})
	}
	switch r.Method {
	case http.MethodGet:
		if host == "" {
			writeRealmInvalid(w, "缺少 host")
			return
		}
		p, err := s.st.GetEndpointRealmPolicy(nodeID, endpointID, host)
		if err != nil {
			writeJSON(w, realmPolicyErrStatus(err), map[string]any{"error": realmPolicyErrCode(err), "message": err.Error()})
			return
		}
		writeRow(p, 200)
	case http.MethodPut:
		var in struct {
			Host              string   `json:"host"`
			PrimaryRealm      string   `json:"primary_realm"`
			ExtraRealms       []string `json:"extra_realms"`
			ExpectedPolicyGen *int64   `json:"expected_policy_gen"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			writeRealmInvalid(w, "请求格式不对")
			return
		}
		if host != "" && strings.TrimSpace(in.Host) != "" {
			queryHost, queryErr := registryhost.Normalize(host)
			bodyHost, bodyErr := registryhost.Normalize(in.Host)
			if queryErr != nil || bodyErr != nil || queryHost != bodyHost {
				writeRealmInvalid(w, "查询与请求体 host 不一致或无效")
				return
			}
		}
		if in.Host == "" {
			in.Host = host
		}
		if strings.TrimSpace(in.Host) == "" {
			writeRealmInvalid(w, "缺少 host")
			return
		}
		old, gerr := s.st.GetEndpointRealmPolicy(nodeID, endpointID, in.Host)
		exists := gerr == nil
		expected := int64(-1)
		if in.ExpectedPolicyGen != nil {
			if *in.ExpectedPolicyGen < 0 {
				writeRealmInvalid(w, "expected_policy_gen 必须为非负整数")
				return
			}
			expected = *in.ExpectedPolicyGen
		}
		p, err := s.st.PutEndpointRealmPolicy(r.Context(), nodeID, endpointID, in.Host, in.PrimaryRealm, in.ExtraRealms, expected, false)
		if err != nil {
			writeJSON(w, realmPolicyErrStatus(err), map[string]any{"error": realmPolicyErrCode(err), "message": err.Error()})
			return
		}
		s.eng.InvalidateSource(nodeID)
		s.audit(r, "endpoint_policy_update", strconv.FormatInt(nodeID, 10),
			realmPolicyAuditDetail(endpointID, in.Host, old, p.PrimaryRealm, p.ExtraRealms, p.PolicyGen), true)
		if exists {
			writeRow(p, 200)
		} else {
			writeRow(p, 201)
		}
	case http.MethodPatch:
		if host == "" {
			writeRealmInvalid(w, "缺少 host")
			return
		}
		cur, err := s.st.GetEndpointRealmPolicy(nodeID, endpointID, host)
		if err != nil {
			writeJSON(w, realmPolicyErrStatus(err), map[string]any{"error": realmPolicyErrCode(err), "message": err.Error()})
			return
		}
		var in struct {
			PrimaryRealm *string   `json:"primary_realm"`
			ExtraRealms  *[]string `json:"extra_realms"`
			ExpectedGen  *int64    `json:"expected_policy_gen"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			writeRealmInvalid(w, "请求格式不对")
			return
		}
		if in.PrimaryRealm == nil && in.ExtraRealms == nil {
			writeRealmInvalid(w, "至少提供一个字段")
			return
		}
		primary, extra := cur.PrimaryRealm, cur.ExtraRealms
		if in.PrimaryRealm != nil {
			primary = *in.PrimaryRealm
		}
		if in.ExtraRealms != nil {
			extra = *in.ExtraRealms
		}
		expected := cur.PolicyGen
		if in.ExpectedGen != nil {
			if *in.ExpectedGen < 0 {
				writeRealmInvalid(w, "expected_policy_gen 必须为非负整数")
				return
			}
			expected = *in.ExpectedGen
		}
		p, err := s.st.PutEndpointRealmPolicy(r.Context(), nodeID, endpointID, host, primary, extra, expected, false)
		if err != nil {
			writeJSON(w, realmPolicyErrStatus(err), map[string]any{"error": realmPolicyErrCode(err), "message": err.Error()})
			return
		}
		s.eng.InvalidateSource(nodeID)
		s.audit(r, "endpoint_policy_update", strconv.FormatInt(nodeID, 10),
			realmPolicyAuditDetail(endpointID, host, cur, p.PrimaryRealm, p.ExtraRealms, p.PolicyGen), true)
		writeRow(p, 200)
	case http.MethodDelete:
		if host == "" {
			writeRealmInvalid(w, "缺少 host")
			return
		}
		if r.URL.Query().Get("confirm") != "true" {
			writeRealmInvalid(w, "删除须带 confirm=true")
			return
		}
		expected := int64(-1)
		if values, supplied := query["expected_policy_gen"]; supplied {
			if len(values) != 1 {
				writeRealmInvalid(w, "expected_policy_gen 必须是单个非负整数")
				return
			}
			var err error
			expected, err = strconv.ParseInt(values[0], 10, 64)
			if err != nil || expected < 0 {
				writeRealmInvalid(w, "expected_policy_gen 必须是单个非负整数")
				return
			}
		}
		old, _ := s.st.GetEndpointRealmPolicy(nodeID, endpointID, host)
		if err := s.st.DeleteEndpointRealmPolicyAtGen(r.Context(), nodeID, endpointID, host, expected); err != nil {
			writeJSON(w, realmPolicyErrStatus(err), map[string]any{"error": realmPolicyErrCode(err), "message": err.Error()})
			return
		}
		s.eng.InvalidateSource(nodeID)
		s.audit(r, "endpoint_policy_delete", strconv.FormatInt(nodeID, 10),
			realmPolicyAuditDetail(endpointID, host, old, "", nil, 0), true)
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

// writeRealmInvalid 统一 §3.8.8 的 realm_invalid 出口：code 稳定，message 保留细节。
func writeRealmInvalid(w http.ResponseWriter, msg string) {
	writeJSON(w, 400, map[string]any{"error": "realm_invalid", "message": msg})
}

func realmPolicyErrStatus(err error) int {
	switch {
	case errors.Is(err, v2auth.ErrPolicyMissing), errors.Is(err, store.ErrRealmPolicyMissing), errors.Is(err, store.ErrEndpointNotFound), errors.Is(err, store.ErrSourceNotFound):
		return 404
	case errors.Is(err, store.ErrRealmPolicyExists), errors.Is(err, store.ErrRealmPolicyGenConflict), errors.Is(err, store.ErrRealmEndpointRetired):
		return 409
	case errors.Is(err, store.ErrHostCapsNotFound):
		return 400
	case errors.Is(err, store.ErrRealmPreferredConflict):
		// 任务书 §3.8.8：多个有效 preferred 属数据库异常，不得静默择一。
		return 500
	default:
		return 400
	}
}

// realmPolicyErrCode 把 store/v2auth 哨兵映射为任务书 §3.8.8 的稳定错误码。
// 客户端按 code 分支，message 保留人类可读文本，二者不得互相替代。
func realmPolicyErrCode(err error) string {
	switch {
	case errors.Is(err, store.ErrRealmEndpointRetired):
		return "realm_endpoint_retired"
	case errors.Is(err, store.ErrEndpointNotFound), errors.Is(err, store.ErrSourceNotFound):
		return "realm_endpoint_not_found"
	case errors.Is(err, store.ErrHostCapsNotFound):
		return "realm_host_not_in_caps"
	case errors.Is(err, v2auth.ErrPolicyMissing), errors.Is(err, store.ErrRealmPolicyMissing):
		return "realm_policy_not_found"
	case errors.Is(err, store.ErrRealmPolicyExists), errors.Is(err, store.ErrRealmPolicyGenConflict):
		return "realm_policy_gen_conflict"
	case errors.Is(err, store.ErrRealmPreferredConflict):
		return "realm_preferred_conflict"
	default:
		return "realm_invalid"
	}
}

func endpointErrStatus(err error) int {
	switch {
	case errors.Is(err, store.ErrEndpointNotFound):
		return 404
	case errors.Is(err, store.ErrEndpointDuplicate), errors.Is(err, store.ErrEndpointQuota), errors.Is(err, store.ErrEndpointInvalid), errors.Is(err, store.ErrEndpointRetireAllConfirm), errors.Is(err, store.ErrEndpointPreferredRequiresEnabled), errors.Is(err, store.ErrEndpointMultiplePreferred), errors.Is(err, store.ErrRealmPolicyMissing):
		return 400
	case errors.Is(err, store.ErrEndpointIdentityChange):
		return 409
	case errors.Is(err, store.ErrRealmPreferredConflict):
		return 409
	default:
		return 500
	}
}
