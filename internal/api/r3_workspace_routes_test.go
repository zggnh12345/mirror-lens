package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestR3WorkspaceRoutes(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, _ := signedIn(t, st, h)
	for _, path := range []string{"/", "/sources", "/race", "/cross"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(ck)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), `id="dashboardHome"`) {
				t.Fatalf("workspace %s: %d", path, rec.Code)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("session shell must not cache: %v", rec.Header())
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/unknown-workspace", nil)
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("unknown route=%d", rec.Code)
	}
}
