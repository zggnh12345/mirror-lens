package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// F5 最终文案必须逐字一致；前端依 endpoint_changed 决定显示，不凭提交值。
const f5FinalMessage = "地址已更新。该源原有的全部 Realm 策略已清除，包括 docker.io、ghcr.io 及其他 Host。重新配置前，该源不会作为 Registry 回源目标；已缓存内容仍可能命中。请重新配置 Realm。"

// TestEndpointChangedFlag 验证 PATCH 成功响应的 endpoint_changed 由服务端按
// 实际新旧地址比较得出：改动地址返回 true，重复提交同一地址返回 false（R4/R9）。
func TestEndpointChangedFlag(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "ep", BaseURL: "https://127.0.0.1:1", Status: "usable", Enabled: true,
		DockerCap: store.CapYes, GithubCap: store.CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 改到新地址：endpoint_changed 应为 true。
	rec := patchJSON(h, "/api/sources/"+itoa(id),
		`{"endpoint":{"scheme":"https","address":"127.0.0.2:2"}}`, ck)
	if rec.Code != 200 {
		t.Fatalf("改地址应成功，得到 %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK              bool `json:"ok"`
		EndpointChanged bool `json:"endpoint_changed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v / %s", err, rec.Body.String())
	}
	if !out.OK || !out.EndpointChanged {
		t.Fatalf("改地址应 endpoint_changed=true，得到 %s", rec.Body.String())
	}
	cur, _ := st.GetSource(id)
	if cur == nil || cur.BaseURL != "https://127.0.0.2:2" {
		t.Fatalf("base_url 未落库：%+v", cur)
	}

	// 重复提交同一地址：endpoint_changed 应为 false。
	rec = patchJSON(h, "/api/sources/"+itoa(id),
		`{"endpoint":{"scheme":"https","address":"127.0.0.2:2"}}`, ck)
	if rec.Code != 200 {
		t.Fatalf("同地址提交应成功，得到 %d %s", rec.Code, rec.Body.String())
	}
	out = struct {
		OK              bool `json:"ok"`
		EndpointChanged bool `json:"endpoint_changed"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v / %s", err, rec.Body.String())
	}
	if out.EndpointChanged {
		t.Fatalf("同地址提交应 endpoint_changed=false，得到 %s", rec.Body.String())
	}
}

// TestF5WebMessage 验证前端使用逐字冻结文案并由 endpoint_changed 驱动显示，
// 且旧提示「已保存，正在重新识别」已从地址编辑流程移除。
func TestF5WebMessage(t *testing.T) {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, f5FinalMessage) {
		t.Error("缺少 F5 逐字最终文案")
	}
	if !strings.Contains(src, "res.endpoint_changed") {
		t.Error("前端未按 endpoint_changed 决定是否显示提示")
	}
	// 地址编辑保存处不应再出现旧提示；其它开关的提示可保留。
	idx := strings.Index(src, "btnEditGo")
	if idx < 0 {
		t.Fatal("缺少 btnEditGo 地址编辑入口")
	}
	seg := src[idx:]
	if end := strings.Index(seg, "btnProbe"); end > 0 {
		seg = seg[:end]
	}
	if strings.Contains(seg, "已保存，正在重新识别") {
		t.Error("地址编辑仍在显示旧提示「已保存，正在重新识别」")
	}
	// R17-9：blocked 只读展示，不得保留人工解除封禁入口。
	if strings.Contains(src, "解除封禁并复检") {
		t.Error("R17-9：Web 仍存在「解除封禁并复检」人工解除入口")
	}
}
