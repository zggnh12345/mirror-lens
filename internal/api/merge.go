package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func (s *Server) mergePlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	q := r.URL.Query()
	keepID, kerr := strconv.ParseInt(q.Get("keep_id"), 10, 64)
	mergeID, merr := strconv.ParseInt(q.Get("merge_id"), 10, 64)
	if kerr != nil || merr != nil || keepID <= 0 || mergeID <= 0 || keepID == mergeID {
		writeJSON(w, 400, map[string]string{"error": "keep_id/merge_id 非法或相同"})
		return
	}
	plan, err := s.st.MergeHostPlan(keepID, mergeID)
	if err != nil {
		if errors.Is(err, store.ErrMergeInvalidTarget) {
			writeJSON(w, 404, map[string]string{"error": "Node 非法"})
			return
		}
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, plan)
}

// sourceMerge 是 Node 合并的 API 入口（T106–T111 / §31 / X06 的 HTTP 面）。
//
// 路由：POST /api/sources/{keep_id}/merge
// body: {"merge_id": <int64>, "confirm": true}
//
// 冻结设计约束：
//   - 合并是运维动作，必须经 guard(登录) + csrf；confirm 强制显式确认，防误触。
//   - Store 层 MergeNodes 负责逐 Host 冲突拒绝（不取并集）、单事务、整体回滚、
//     不删历史、不改凭据；本层只做参数校验与错误映射，不重复业务判定。
func (s *Server) sourceMerge(w http.ResponseWriter, r *http.Request, keepID int64) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		MergeID int64 `json:"merge_id"`
		Confirm bool  `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if in.MergeID <= 0 || in.MergeID == keepID {
		writeJSON(w, 400, map[string]string{"error": "merge_id 非法或与保留方相同"})
		return
	}
	if !in.Confirm {
		writeJSON(w, 400, map[string]string{"error": "合并需 confirm:true 显式确认（逐 Host 审查后）"})
		return
	}
	if err := s.st.MergeNodes(keepID, in.MergeID); err != nil {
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
	s.eng.InvalidateSource(keepID)
	s.eng.InvalidateSource(in.MergeID)
	if err := s.syncTrustedOrFailClosed(); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":          true,
		"keep_id":     keepID,
		"merge_id":    in.MergeID,
		"merged_into": keepID,
	})
}

// sourceItemRetired 在 sourceItem 处理前解析旧 ID（T111 旧 ID 兼容）。
//
// 语义（冻结 L49）：退役行返回 410 + 指向 merged_into 的 Location；活跃行放行。
// 若 merged_into 链损坏（环/断链），返回 409/404，不做隐式猜测。
func (s *Server) sourceItemRetired(w http.ResponseWriter, id int64) (activeID int64, handled bool) {
	activeID, wasRetired, err := s.st.ResolveMergedNode(id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrMergeChainCycle):
			deleted, derr := s.st.RetiredWithoutMerge(id)
			if derr != nil {
				writeJSON(w, 500, map[string]string{"error": "读取退役状态失败"})
				return 0, true
			}
			if deleted {
				w.Header().Set("X-Retired", "deleted")
				writeJSON(w, 410, map[string]any{
					"error":   "该 Node 已删除，历史数据保留但在管理接口中不再可用",
					"deleted": true,
					"old_id":  id,
				})
				return 0, true
			}
			writeJSON(w, 409, map[string]string{"error": "旧 ID 合并链损坏，拒绝解析"})
		case errors.Is(err, store.ErrMergeInvalidTarget):
			writeJSON(w, 404, map[string]string{"error": "Node 不存在"})
		default:
			writeJSON(w, 500, map[string]string{"error": "解析旧 ID 失败"})
		}
		return 0, true
	}
	if wasRetired {
		w.Header().Set("Location", "/api/sources/"+strconv.FormatInt(activeID, 10))
		w.Header().Set("X-Merged-Into", strconv.FormatInt(activeID, 10))
		writeJSON(w, 410, map[string]any{
			"error":       "该 Node 已合并退役，请使用新 ID",
			"merged_into": activeID,
			"old_id":      id,
		})
		return 0, true
	}
	return activeID, false
}

// mergeSubPath 识别 "27/merge" 子路径；返回 (keepID, ok)。
func mergeSubPath(rest string) (int64, bool) {
	if !strings.HasSuffix(rest, "/merge") {
		return 0, false
	}
	head := strings.TrimSuffix(rest, "/merge")
	if head == "" || strings.Contains(head, "/") {
		return 0, false
	}
	v, err := strconv.ParseInt(head, 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}
