package gateway

import (
	"bytes"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
)

// 信任中转被暂停、私有请求退回官方前，必须给出明确原因日志。
func TestPrivateFallbackLogsRelayPauseReason(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })

	g := New(nil, Options{})
	g.SetTrusted([]TrustedRelay{{
		ID: 1, Name: "春川", URL: "https://relay.example",
		PinState: "expired", PinHost: "relay.example", PinIPv4: "1.1.1.1",
	}})
	req := httptest.NewRequest("GET", "http://gw/o/r/releases/download/v1/a.tar.gz", nil)
	plan := &adapter.Plan{OfficialOnly: true, Header: make(map[string][]string)}
	rec := httptest.NewRecorder()
	if g.tryTrusted(rec, req, plan) {
		t.Fatal("暂停的信任中转不应处理请求")
	}
	out := buf.String()
	if !strings.Contains(out, "私有请求退回官方") || !strings.Contains(out, "春川") || !strings.Contains(out, "没有可用的钉住地址") {
		t.Fatalf("退回官方前应记录明确原因，实际日志: %q", out)
	}
}
