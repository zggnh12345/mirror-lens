package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/store"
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
			eps, err := s.st.ListEndpoints(id)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]any{"source_id": id, "endpoints": eps})
		case http.MethodPost:
			var in struct {
				URL           string `json:"url"`
				TLSServerName string `json:"tls_server_name"`
			}
			body := http.MaxBytesReader(w, r.Body, 8192)
			raw, err := io.ReadAll(body)
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
				return
			}
			if unknown := firstUnknownField(raw, []string{"url", "tls_server_name"}, nil); unknown != "" {
				writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": unknown})
				return
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
				return
			}
			if strings.TrimSpace(in.URL) == "" {
				writeJSON(w, 400, map[string]string{"error": "缺少 url", "field": "url"})
				return
			}
			eid, err := s.st.AddEndpoint(id, in.URL, strings.TrimSpace(in.TLSServerName))
			if err != nil {
				writeJSON(w, endpointErrStatus(err), map[string]string{"error": err.Error()})
				return
			}
			s.eng.InvalidateSource(id)
			s.audit(r, "source_endpoint_add", strconv.FormatInt(id, 10), strconv.FormatInt(eid, 10), true)
			writeJSON(w, 200, map[string]any{"ok": true, "endpoint_id": eid})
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
		s.audit(r, "source_endpoint_prefer", strconv.FormatInt(id, 10), strconv.FormatInt(eid, 10), true)
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 404, map[string]string{"error": "not found"})
	}
}

func endpointErrStatus(err error) int {
	switch {
	case errors.Is(err, store.ErrEndpointNotFound):
		return 404
	case errors.Is(err, store.ErrEndpointDuplicate), errors.Is(err, store.ErrEndpointQuota), errors.Is(err, store.ErrEndpointInvalid):
		return 400
	default:
		return 500
	}
}
