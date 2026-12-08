package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// nodes 是冻结设计 §7 的 /api/nodes 资源面：与 /api/sources 同一 Store 语义，
// 只做路径别名，不复制业务逻辑。GET/POST 由 sources 处理（含 csrf/guard）。
func (s *Server) nodes(w http.ResponseWriter, r *http.Request) {
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/api/sources"
	s.sources(w, r2)
}

// nodesItem 处理 /api/nodes/{id}[/endpoints|/hosts] 与 /api/nodes/merge。
// 除 /merge 外全部改写为 /api/sources/... 后交给 sourceItem，保证两套路由
// 的行为、错误码、旧 ID 410 语义完全一致。
func (s *Server) nodesItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/nodes/")
	if rest == "merge" {
		s.nodesMerge(w, r)
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/api/sources/" + rest
	s.sourceItem(w, r2)
}

// nodesMerge 是 §7 的 POST /api/nodes/merge：body 同时给出 keep_id 与 merge_id。
// 与 /api/sources/{keep}/merge 共用同一 Store 判定与错误映射。
func (s *Server) nodesMerge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		KeepID  int64 `json:"keep_id"`
		MergeID int64 `json:"merge_id"`
		Confirm bool  `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if in.KeepID <= 0 || in.MergeID <= 0 || in.KeepID == in.MergeID {
		writeJSON(w, 400, map[string]string{"error": "keep_id/merge_id 非法或相同"})
		return
	}
	if !in.Confirm {
		writeJSON(w, 400, map[string]string{"error": "合并需 confirm:true 显式确认（逐 Host 审查后）"})
		return
	}
	if err := s.st.MergeNodes(in.KeepID, in.MergeID); err != nil {
		switch {
		case errors.Is(err, store.ErrMergeConflict):
			writeJSON(w, 409, map[string]string{"error": "逐 Host Trust/Realm/Caps 判定不一致，需确认后合并（不自动取并集）"})
		case errors.Is(err, store.ErrMergeAlreadyBusy):
			writeJSON(w, 409, map[string]string{"error": "已有合并进行中，请稍后重试"})
		case errors.Is(err, store.ErrMergeInvalidTarget):
			writeJSON(w, 404, map[string]string{"error": "保留方或被合并方 Node 不存在/已退役"})
		default:
			writeJSON(w, 500, map[string]string{"error": "合并失败：" + err.Error()})
		}
		return
	}
	// 合并是管理变更：使保留方与被合并方的在途任务/active Round 全部失效。
	s.eng.InvalidateSource(in.KeepID)
	s.eng.InvalidateSource(in.MergeID)
	if err := s.syncTrustedOrFailClosed(); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":          true,
		"keep_id":     in.KeepID,
		"merge_id":    in.MergeID,
		"merged_into": in.KeepID,
	})
}
