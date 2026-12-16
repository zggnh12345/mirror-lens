package gateway

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func metricCounter(t *testing.T, name string) uint64 {
	t.Helper()
	for _, line := range strings.Split(httptestRecorder(), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.HasSuffix(fields[0], "_"+name) {
			n, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				t.Fatalf("解析指标 %s 失败: %v", line, err)
			}
			return n
		}
	}
	t.Fatalf("指标 %s 不存在", name)
	return 0
}

// D3：候选源跨 Origin 必须继续拒绝（GW-02 语义不变），
// 同时留下可审计且不含凭据的拒绝观测。
func TestD3CandidateCrossOriginDenialObservation(t *testing.T) {
	from := "https://mirror-a.example/v2/library/alpine/manifests/1"
	to := "https://mirror-b.example/v2/library/alpine/manifests/1"

	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	metrics.Enable()
	t.Cleanup(metrics.Disable)
	before := metricCounter(t, "auth_redirect_cross_origin_denied_total")

	req := httptest.NewRequest(http.MethodGet, to, nil)
	req.Header.Set("Authorization", "Bearer SECRET-TOKEN")
	req.Header.Set("Cookie", "session=SECRET-COOKIE")
	prev := httptest.NewRequest(http.MethodGet, from, nil)
	p := v2auth.PolicySnapshot{
		SourceID: 7, LogicalHost: "policy-fallback.example", EndpointID: 9, EndpointGen: 1,
		CredGen: 1, CredGenKnown: true, PolicyGen: 1,
	}
	req = req.WithContext(withInitialHopStateForTest(req.Context(), p))
	id, err := v2auth.NewCandidateIdentity(7, "mirror-a.example")
	if err != nil {
		t.Fatal(err)
	}
	req = req.WithContext(v2auth.WithIdentity(req.Context(), id))
	rid, err := v2auth.NewRegistryRequestIdentity(7, "mirror-a.example", "")
	if err != nil {
		t.Fatal(err)
	}
	req = req.WithContext(v2auth.WithRegistryRequestIdentity(req.Context(), rid))

	// 使用带生命周期分类的 resolver，验证只读 target_class/target_endpoint_id 观测。
	err = applyRedirectPolicy(req, []*http.Request{prev}, true, d3SameOriginPolicy{})
	if err == nil {
		t.Fatal("候选源跨 Origin 必须拒绝")
	}
	if got, want := metricCounter(t, "auth_redirect_cross_origin_denied_total"), before+1; got != want {
		t.Fatalf("跨 Origin 拒绝计数=%d want %d", got, want)
	}

	out := logs.String()
	for _, want := range []string{
		"候选源跨 Origin 重定向拒绝",
		"request_id=",
		"source_id=7",
		"source_registry=mirror-a.example",
		"current_origin=https://mirror-a.example:443",
		"candidate_origin=https://mirror-b.example:443",
		"deny_reason=candidate_cross_origin",
		"matched_rule=GW-02.candidate_cross_origin_deny",
		"target_class=active",
		"target_endpoint_id=9",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("拒绝观测缺少 %q:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"SECRET-TOKEN", "SECRET-COOKIE", "Authorization", "Cookie"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("拒绝观测泄露敏感字段 %q:\n%s", forbidden, out)
		}
	}
}

// D3：权威身份缺失/无效时，拒绝观测不得回退逐跳策略身份。
func TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback(t *testing.T) {
	from := "https://mirror-a.example/v2/library/alpine/manifests/1"
	to := "https://mirror-b.example/v2/library/alpine/manifests/1"

	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	req := httptest.NewRequest(http.MethodGet, to, nil)
	prev := httptest.NewRequest(http.MethodGet, from, nil)
	p := v2auth.PolicySnapshot{
		SourceID: 7, LogicalHost: "policy-fallback.example", EndpointID: 9, EndpointGen: 1,
		CredGen: 1, CredGenKnown: true, PolicyGen: 1,
	}
	req = req.WithContext(withInitialHopStateForTest(req.Context(), p))
	id, err := v2auth.NewCandidateIdentity(7, "mirror-a.example")
	if err != nil {
		t.Fatal(err)
	}
	req = req.WithContext(v2auth.WithIdentity(req.Context(), id))

	if err := applyRedirectPolicy(req, []*http.Request{prev}, true, nil); err == nil {
		t.Fatal("候选源跨 Origin 必须拒绝")
	}
	out := logs.String()
	if strings.Contains(out, "source_id=7") {
		t.Fatalf("无权威身份时不得回退逐跳 SourceID:\n%s", out)
	}
	if strings.Contains(out, "policy-fallback.example") {
		t.Fatalf("无权威身份时不得回退逐跳 LogicalHost:\n%s", out)
	}
	if !strings.Contains(out, "source_registry=") {
		t.Fatalf("拒绝观测应保留空的 source_registry 字段:\n%s", out)
	}
}

type d3SameOriginPolicy struct{}

func (d3SameOriginPolicy) Resolve(context.Context, int64, string) (v2auth.PolicySnapshot, error) {
	return v2auth.PolicySnapshot{}, v2auth.ErrPolicyMissing
}

func (d3SameOriginPolicy) ClassifyEndpointOrigin(context.Context, int64, string) (store.EndpointOriginMatch, error) {
	return store.EndpointOriginMatch{State: store.EndpointOriginActive, EndpointID: 9, EndpointGen: 1}, nil
}

func (d3SameOriginPolicy) ResolveTarget(_ context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	ep, err := endpoint.FromURL(target)
	if err != nil {
		return v2auth.PolicySnapshot{}, err
	}
	return v2auth.PolicySnapshot{
		SourceID: sourceID, LogicalHost: host, EndpointID: 9, EndpointGen: 1,
		CredGen: 1, CredGenKnown: true, PolicyGen: 1, SourceOrigin: ep,
	}, nil
}

// D3：同 Origin 跳转不受跨 Origin 观测/拒绝影响。
func TestD3CandidateSameOriginNotCrossOriginDenied(t *testing.T) {
	from := "https://mirror-a.example/v2/library/alpine/manifests/1"
	to := "https://mirror-a.example/v2/library/alpine/blobs/sha256:1"
	toEP, err := endpoint.FromURL(mustURL(t, to))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, to, nil)
	prev := httptest.NewRequest(http.MethodGet, from, nil)
	p := v2auth.PolicySnapshot{
		SourceID: 7, LogicalHost: "mirror-a.example", EndpointID: 9, EndpointGen: 1,
		CredGen: 1, CredGenKnown: true, PolicyGen: 1, SourceOrigin: toEP,
	}
	req = req.WithContext(withInitialHopStateForTest(req.Context(), p))
	req = req.WithContext(withCandidateIdentity(req.Context(), 7, "mirror-a.example"))

	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	metrics.Enable()
	t.Cleanup(metrics.Disable)
	before := metricCounter(t, "auth_redirect_cross_origin_denied_total")

	if err := applyRedirectPolicy(req, []*http.Request{prev}, true, d3SameOriginPolicy{}); err != nil {
		t.Fatalf("同 Origin 跳转应通过: %v", err)
	}
	if got := metricCounter(t, "auth_redirect_cross_origin_denied_total"); got != before {
		t.Fatalf("同 Origin 不应增加跨 Origin 拒绝计数: before=%d after=%d", before, got)
	}
	if strings.Contains(logs.String(), "候选源跨 Origin 重定向拒绝") {
		t.Fatalf("同 Origin 不应产生跨 Origin 拒绝日志:\n%s", logs.String())
	}
}
