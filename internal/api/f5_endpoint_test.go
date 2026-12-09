package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// TestEndpointChangedFlag 验证旧 PATCH 的地址语义（EP-P0-02）：
// 改到新地址必须 400 且 base_url 不变；重复提交现有地址幂等 200/false。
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

	rec := patchJSON(h, "/api/sources/"+itoa(id),
		`{"endpoint":{"scheme":"https","address":"127.0.0.2:2"}}`, ck)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "endpoint_change_requires_endpoints_api") {
		t.Fatalf("改地址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
	cur, _ := st.GetSource(id)
	if cur == nil || cur.BaseURL != "https://127.0.0.1:1" {
		t.Fatalf("改址被拒后 base_url 不得变化：%+v", cur)
	}

	eps, _ := st.ListEndpoints(id)
	if len(eps) == 0 {
		t.Fatal("fixture: 缺少初始 Endpoint")
	}
	rec = patchJSON(h, "/api/sources/"+itoa(id),
		`{"endpoint":{"scheme":"https","address":"127.0.0.1:1"}}`, ck)
	if rec.Code != 200 {
		t.Fatalf("同地址提交应成功，得到 %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK              bool `json:"ok"`
		EndpointChanged bool `json:"endpoint_changed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v / %s", err, rec.Body.String())
	}
	if !out.OK || out.EndpointChanged {
		t.Fatalf("同地址应 endpoint_changed=false，得到 %s", rec.Body.String())
	}
}

// F5 文案冻结随 P0-02 收口更新：编辑地址已从废弃的 PATCH /api/sources/{id}
// 迁移到 Endpoint 批量 API（新 ID + 退役旧 ID），旧文案“全部 Realm 策略已清除”
// 不再成立——批量保存会为新 Endpoint 按 Host 初始化 Realm，旧 Endpoint 仅退役。
const f5FinalMessage = "地址已更新：旧 Endpoint 已退役（历史保留，ID 不复用），请按需重新配置 Realm。"

// TestF5WebMessage 验证前端使用逐字冻结文案并由退役结果驱动显示，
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
	if !strings.Contains(src, "res.retired_endpoint_ids") {
		t.Error("前端未按 retired_endpoint_ids 决定是否显示提示")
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
