package api

import (
	"strings"
	"testing"
)

// G5-UI 实机验收发现：编辑地址仍走已废弃的 PATCH /api/sources/{id}，
// 被服务端以 endpoint_change_requires_endpoints_api 拒绝，UI 换址不可用。
// 这里锁住修复后的契约：编辑地址必须读取并提交 Endpoint 批量 API，
// 换址语义为“新 ID + 退役旧 ID”，不得回退到原地改 Origin。
func TestEndpointUIEditAddressUsesBatchAPI(t *testing.T) {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	if strings.Contains(html, "'/api/sources/'+EDIT_ID, {method:'PATCH'") {
		t.Fatal("编辑地址仍走 PATCH /api/sources/{id}（该路径已被 400 endpoint_change_requires_endpoints_api 拒绝）")
	}
	if strings.Contains(html, "endpoint_changed") {
		t.Fatal("编辑地址仍依赖已废弃的 endpoint_changed 响应字段")
	}
	must := []string{
		"var cur = await api('/api/sources/'+EDIT_ID+'/endpoints')",
		"api('/api/sources/'+EDIT_ID+'/endpoints', {method:'PUT'",
		"retired_endpoint_ids",
		"旧 Endpoint 已退役",
		"function canonicalURL(scheme, host)",
		"var nextURL = canonicalURL(scheme, host)",
		"toast('地址未变化'); EDIT_ID = null; btn.disabled = false; return;",
	}
	for _, m := range must {
		if !strings.Contains(html, m) {
			t.Errorf("前端编辑地址缺少批量 API 契约片段 %q", m)
		}
	}
}

// 移动端触控目标不得小于 44px（WCAG 2.5.5）；此前的 390×844 实机检查
// 77 个可交互元素 0 个达标，这里锁住关键控件的移动端最小尺寸回归。
func TestMobileTouchTargetsAtLeast44(t *testing.T) {
	raw, err := webFS.ReadFile("web/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	idx := strings.Index(css, "/* 移动端触控：")
	if idx < 0 {
		t.Fatal("缺少移动端触控目标样式块")
	}
	block := css[idx:]
	must := []string{
		"@media (max-width: 860px)",
		"min-height:44px",
		".iconbtn{width:44px;height:44px}",
		".seg button{min-height:44px}",
		".ren{width:44px;height:44px;min-width:44px;min-height:44px}",
		".search,.gs{min-height:44px}",
		".ovc .ovclr{width:44px;height:44px}",
		".gchip{min-height:44px;min-width:44px}",
		".sw::before",
		".pref::before",
		"inset:-11px -3px",
		"inset:-13px -12px",
	}
	for _, m := range must {
		if !strings.Contains(block, m) {
			t.Errorf("移动端触控样式缺少 %q", m)
		}
	}
}
