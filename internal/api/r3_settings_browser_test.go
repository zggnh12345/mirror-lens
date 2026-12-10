package api

import (
	"github.com/zggnh12345/mirror-lens/internal/config"
	"gopkg.in/yaml.v3"
	"net/http"
	"os"
	"testing"
	"time"
)

// Opt-in loopback fixture for the independent r3-settings browser session.
// Cookie injection is confined to this test-only listener; production auth is unchanged.
func TestR3SettingsBrowserFixture(t *testing.T) {
	addr := os.Getenv("R3_BROWSER_ADDRESS")
	if addr == "" {
		t.Skip("opt-in local browser fixture")
	}
	_, _, h := newCredAPIFixture(t)
	ck := setupPanel(t, h)
	c := config.Default()
	c.Data = t.TempDir()
	path := t.TempDir() + "/config.yaml"
	b, err := yaml.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	WithConfig(c, path)(h.(*Server))
	if r := credReq(h, "PUT", "/api/credentials/quay.io", `{"mode":"basic","username":"browser-fixture","password":"local-test-value"}`, ck, true, true); r.Code != 200 {
		t.Fatalf("seed HTTP %d", r.Code)
	}
	srv := &http.Server{Addr: addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(ck)
		r.Header.Set("X-Forwarded-Proto", "https")
		h.ServeHTTP(w, r)
	})}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			t.Log(err)
		}
	}()
	defer srv.Close()
	t.Log("BROWSER_FIXTURE_READY", addr)
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-timer.C:
			return
		case <-tick.C:
			if _, err := os.Stat(os.Getenv("R3_BROWSER_STOP")); err == nil {
				return
			}
		}
	}
}
