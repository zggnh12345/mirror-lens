package api

import (
	"bytes"
	"encoding/json"
	"github.com/zggnh12345/mirror-lens/internal/config"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SW-API: actual schema, transaction, disk Load, saved GET and failure handler.
func TestFakeIPSecurityAPI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeInitialConfig(t, p)
	s := newCfgServer(t, p)
	var field *cfgField
	for i := range cfgSchema {
		f := &cfgSchema[i]
		if strings.HasPrefix(f.Key, "gateway.fakeip_") {
			t.Fatal("obsolete API field")
		}
		if f.Key == "security.allow_fakeip" {
			if field != nil {
				t.Fatal("duplicate field")
			}
			field = f
		}
	}
	if field == nil {
		t.Fatal("missing security.allow_fakeip schema")
	}
	if field.Section != "出站安全" || cfgSectionGroup[field.Section] != "安全" || field.Label != "允许FakeIP网段" || field.Kind != "bool" || !field.Restart {
		t.Fatalf("bad schema %+v", field)
	}
	if field.Hint != config.Docs(field.Key) {
		t.Fatal("API must carry complete security documentation")
	}
	for _, v := range []string{"true", "false", "true"} {
		before := s.cfg.Load()
		changed, _, err := s.saveConfig(map[string]string{field.Key: v})
		if err != nil {
			t.Fatal(err)
		}
		if len(changed) != 1 || changed[0] != field.Key {
			t.Fatalf("changed %v", changed)
		}
		disk, err := config.Load(p, true)
		if err != nil {
			t.Fatal(err)
		}
		if field.Get(disk) != v || field.Get(s.cfg.Load()) != v {
			t.Fatal("save/load mismatch")
		}
		if field.Get(before) == v && v == "true" {
			t.Fatal("old published snapshot was mutated")
		}
		rec := httptest.NewRecorder()
		s.configHandler(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"key":"security.allow_fakeip"`) || !strings.Contains(rec.Body.String(), `"value":"`+v+`"`) {
			t.Fatalf("GET %d %s", rec.Code, rec.Body.String())
		}
	}
	// Missing key preserves the saved value.
	if _, _, err := s.saveConfig(map[string]string{"addr": ":8081"}); err != nil {
		t.Fatal(err)
	}
	if field.Get(s.cfg.Load()) != "true" {
		t.Fatal("missing key resets permission")
	}
	for _, v := range []string{"", "TRUE", "False", "1", "0", "yes", "on", " true", "false ", "garbage"} {
		t.Run("reject_"+v, func(t *testing.T) {
			old := s.cfg.Load()
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]any{"values": map[string]string{field.Key: v, "addr": ":9999"}})
			rec := httptest.NewRecorder()
			s.configHandler(rec, httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewReader(body)))
			after, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"field":"security.allow_fakeip"`) || !bytes.Equal(b, after) || s.cfg.Load() != old {
				t.Fatalf("invalid input changed state: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	for _, v := range []string{"true", "false", "null", "1"} {
		b, _ := os.ReadFile(p)
		old := s.cfg.Load()
		rec := httptest.NewRecorder()
		s.configHandler(rec, httptest.NewRequest(http.MethodPut, "/api/config", strings.NewReader(`{"values":{"security.allow_fakeip":`+v+`}}`)))
		after, _ := os.ReadFile(p)
		if rec.Code != 400 || !bytes.Equal(b, after) || s.cfg.Load() != old {
			t.Fatalf("non-string %s accepted: %d", v, rec.Code)
		}
	}
}
