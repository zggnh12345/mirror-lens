package api

import (
	"strings"
	"testing"
)

// T84/T85/T90/T103 前端契约静态证据：Endpoint 面板必须逐条渲染、不合并
// Node、显示上限 16 与逐 Endpoint 状态（启用/首选/代次/退役），且走真实
// Endpoint API 路径。DOM 交互由实机验收补，这里锁住不可退化的契约面。
func TestEndpointUIContract(t *testing.T) {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	must := []string{
		"上限 16",                              // T103 上限展示
		"function endpointsHtml",             // T85 详情逐条渲染
		"data-ep-add=",                       // T78 添加
		"data-ep-pref=",                      // 首选（单 Node 至多一个）
		"data-ep-tog=",                       // T80/T81 启停
		"data-ep-del=",                       // T82 退役
		"esc(e.origin)",                      // 逐 Endpoint origin
		"e.gen",                              // 代次可见
		"e.enabled",                          // 状态不隐藏
		"e.preferred",                        // 首选状态可见
		"/api/sources/' + sid + '/endpoints", // T90 与后端 API 一致
		"/preferred", "/enabled",             // 契约路径
	}
	for _, m := range must {
		if !strings.Contains(html, m) {
			t.Errorf("前端缺少契约片段 %q", m)
		}
	}
	// T84：Node 列表行不重复展开 Endpoint（只在展开区渲染一次）。
	if strings.Count(html, "function endpointsHtml") != 1 ||
		strings.Count(html, "+ endpointsHtml(x)") != 1 {
		t.Fatal("Node 行只应引用一次 endpointsHtml，避免重复展示 Endpoint")
	}
	// T89：前端不得自行合并 Node（无合并向导/自动合并逻辑）。
	for _, forbidden := range []string{"mergeNodes(", "autoMerge", "data-merge-node"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("前端不应自动合并 Node: %s", forbidden)
		}
	}
	css, err := webFS.ReadFile("web/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".eprow") || !strings.Contains(string(css), ".eprow.off") {
		t.Fatal("CSS 必须区分可用/停用 Endpoint 的逐条状态")
	}
}
