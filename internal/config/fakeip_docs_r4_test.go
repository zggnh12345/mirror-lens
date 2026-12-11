package config

import (
	"gopkg.in/yaml.v3"
	"os"
	"strings"
	"testing"
)

func TestFakeIPSecurityDocsExample(t *testing.T) {
	for _, key := range []string{"security", "security.allow_fakeip"} {
		if Docs(key) == "" {
			t.Fatalf("missing docs %s", key)
		}
	}
	hint := Docs("security.allow_fakeip")
	for _, text := range []string{"默认关闭", "域名", "DNS", "198.18.0.0/15", "fc00::/18", "字面量", "接管", "不配置路由", "不需", "canary", "重启"} {
		if !strings.Contains(hint, text) {
			t.Errorf("missing hint %q", text)
		}
	}
	for _, key := range []string{"gateway", "gateway.fakeip_resolver", "gateway.fakeip_canary"} {
		if Docs(key) != "" {
			t.Errorf("obsolete docs %s", key)
		}
	}
	b, err := os.ReadFile("../../config.example.yaml")
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	sec, ok := doc["security"].(map[string]any)
	if !ok || sec["allow_fakeip"] != false {
		t.Fatal("example must explicitly default false")
	}
	if _, err := Load("../../config.example.yaml", true); err != nil {
		t.Fatal(err)
	}
	var n yaml.Node
	if err := n.Encode(Default()); err != nil {
		t.Fatal(err)
	}
	Annotate(&n)
	out, err := yaml.Marshal(&n)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), hint) {
		t.Fatal("generated YAML missing security hint")
	}
}
