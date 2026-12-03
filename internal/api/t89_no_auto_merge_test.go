// T89：前端不自动合并 Node —— 静态契约断言（DOM / JS 源码级）。
//
// 冻结规格逐字（任务书 §13.6 / G1-TEST-MATRIX.md）：
//
//	「T89：前端不自动合并 Node；」
//
// 语义界定（本测试覆盖什么、不覆盖什么）：
//   - 覆盖：所有随二进制 embed 的前端文件（web/*.html，JS 内联在 HTML 中，
//     无独立 .js 文件）中不存在「按地址/Host/名称把多个 Node 自动归并成一行」
//     的逻辑；不存在页面加载/筛选/渲染时自动调用合并 API 的行为。
//   - 允许且要求：§8.5.4 的人工合并向导入口（data-merge 按钮 + 明确确认后
//     POST /api/nodes/merge）。它是用户显式触发的运维动作，不是自动合并。
//   - 不覆盖：实机浏览器交互（无 DOM 运行时）；这里是静态源码契约，与
//     T84/T85/T90/T103 的 TestEndpointUIContract 同口径。
//
// 依据：§13.6 T89；§8.5.1「Node 列表」；§8.5.4「合并向导」；§6.8 合并状态机；
//
//	§8.4「不能让前端自行根据多个字段推断 Node 状态」；
//	§15「TESTS_PASS ≠ IMPLEMENTED ≠ ACCEPTED」。
package api

import (
	"io/fs"
	"strings"
	"testing"
)

// t89WebFiles 列出 go:embed web 目录下所有 HTML（JS 全部内联，无独立 .js）。
// 通过 fs.WalkDir 动态枚举，确保未来新增前端页面也纳入断言（不会漏文件）。
func t89WebHTMLFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		b, err := webFS.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// 前端入口必须存在，否则断言会退化成「空集合恒真」。
	if _, ok := out["web/index.html"]; !ok {
		t.Fatal("embed 缺少 web/index.html，T89 断言不可为空")
	}
	if len(out) < 1 {
		t.Fatal("未枚举到任何前端 HTML")
	}
	return out
}

// TestT89_FrontendDoesNotAutoMergeNodes 是 T89 的主断言：
// 前端源码不得出现自动合并 Node 的函数、合并 API 调用或按地址归并的节点。
func TestT89_FrontendDoesNotAutoMergeNodes(t *testing.T) {
	files := t89WebHTMLFiles(t)

	// (A) 禁止出现的合并标识：覆盖常见自动合并实现命名与 §7、§8.5.4 冻结的
	//     合并路由/字段。任一命中即视为前端存在（或正在接入）合并逻辑。
	forbidden := []string{
		// 自动合并函数/变量命名（显式 openMerge 不在此列）
		"mergeNodes", "mergeNode(", "mergeSource", "autoMerge", "autoMergeNode",
		"combineNodes", "nodeMerge",
		// 自动合并 DOM 标记
		"data-merge-node", "自动合并",
		// 按地址/Host 把多个 Node 归并的通用模式
		"dedup", "groupBy(", "byOrigin",
	}
	for path, html := range files {
		for _, tok := range forbidden {
			if strings.Contains(html, tok) {
				t.Errorf("T89 违反：%s 含自动合并 Node 标识 %q", path, tok)
			}
		}
	}

	// (B) 正面 DOM 证据：Node 列表按服务端返回的每一行 1:1 渲染，不做归并。
	//     load() 直接把 /api/sources 的 sources 数组赋给 DATA；visible() 只做
	//     filter（筛选），render() 用 list.map(rowHtml).join('') 逐行渲染，
	//     rowHtml 用 x.id 作为每行的 data-id。整条链上没有任何 reduce/group/
	//     拼接两个 Node 的操作。
	index := files["web/index.html"]
	must := []string{
		"DATA = d.sources || []",            // 服务端原样接收，不重分组
		"list.map(rowHtml).join('')",        // 每行独立渲染
		"'<div class=\"row ' + rowClass(x)", // 每个 Node 一个独立 .row
		"data-id=\"' + x.id + '\">'",        // 行身份 = 服务端 Node ID
		"function visible()",                // 仅筛选，不合并
		"+ endpointsHtml(x)",                // Endpoint 是 Node 内展开，不是跨 Node 归并
	}
	for _, m := range must {
		if !strings.Contains(index, m) {
			t.Errorf("T89 DOM 契约缺失 %q", m)
		}
	}

	// (B2) 人工合并向导必须是显式入口：按钮 data-merge + 确认复选框 + 提交
	//      /api/nodes/merge；禁止在 load/render 路径里自动调用。
	for _, m := range []string{"data-merge=\"' + x.id + '\"", "id=\"mergeConfirm\"", "/api/nodes/merge", "function openMerge("} {
		if !strings.Contains(index, m) {
			t.Errorf("T89 合并向导缺少显式入口 %q", m)
		}
	}
	if strings.Contains(index, "load(){") && strings.Contains(index, "api('/api/nodes/merge'") {
		// 粗检：合并 API 只允许出现在 mergeGo 的点击处理里。
		if strings.Count(index, "/api/nodes/merge") > 1 {
			t.Error("T89：/api/nodes/merge 只允许出现在显式确认提交处")
		}
	}

	// (C) 前端不得自行按多个字段推断/聚合 Node 状态（§8.4）：渲染链里不得出现
	//     对 Node 数组做归并式 reduce 产生「合并后的 Node」。
	if strings.Contains(index, "DATA.reduce(") || strings.Contains(index, "list.reduce(") {
		t.Error("T89：前端不得用 reduce 把 Node 数组归并成合并后的 Node")
	}
}

// TestT89_NoStandaloneFrontendJS 记录 (1) 中核实的事实：
// 实现分支实际前端文件为 internal/api/web/*.html（JS 内联），不存在 web/app.js
// 或任何独立 .js 文件；因此 T89 的「前端 JS」检查面就是上述 HTML 全集。
// 若未来新增独立 .js，本测试会失败并要求把它纳入 TestT89 的扫描范围。
func TestT89_NoStandaloneFrontendJS(t *testing.T) {
	var js []string
	err := fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".js") {
			js = append(js, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(js) != 0 {
		t.Fatalf("发现独立前端 JS %v；必须将其纳入 TestT89_FrontendDoesNotAutoMergeNodes 的扫描", js)
	}
}
