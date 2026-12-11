package config

import (
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// SW-CFG: exercise real Load/Validate and serialized public configuration.
func TestFakeIPSecurityLoad(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        bool
	}{
		{"default", "", false},
		{"enabled", "security:\n  allow_fakeip: true\n", true},
		{"disabled", "security:\n  allow_fakeip: false\n", false},
		{"old pair ignored", "gateway:\n  fakeip_resolver: '10.0.0.1:53'\n  fakeip_canary: canary.example\n", false},
		{"old invalid ignored", "gateway:\n  fakeip_resolver: garbage\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := yaml.Marshal(Default())
			if err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(t.TempDir(), "config.yaml")
			// Default has no security value before this feature; append via YAML nodes to avoid duplicate keys.
			var doc map[string]any
			if err := yaml.Unmarshal(b, &doc); err != nil {
				t.Fatal(err)
			}
			var extra map[string]any
			if err := yaml.Unmarshal([]byte(tc.extra), &extra); err != nil {
				t.Fatal(err)
			}
			for k, v := range extra {
				doc[k] = v
			}
			b, err = yaml.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, b, 0600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(p, true)
			if err != nil {
				t.Fatal(err)
			}
			f := reflect.ValueOf(c).Elem().FieldByName("Security")
			if !f.IsValid() {
				t.Fatal("missing Config.Security")
			}
			allow := f.FieldByName("AllowFakeIP")
			if !allow.IsValid() || allow.Kind() != reflect.Bool || allow.Bool() != tc.want {
				t.Fatalf("AllowFakeIP want %v", tc.want)
			}
			out, err := yaml.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), "allow_fakeip:") || strings.Contains(string(out), "fakeip_resolver:") || strings.Contains(string(out), "fakeip_canary:") {
				t.Fatalf("unexpected schema: %s", out)
			}
			if reflect.ValueOf(c).Elem().FieldByName("Gateway").IsValid() {
				t.Fatal("obsolete Gateway configuration remains")
			}
		})
	}
}
