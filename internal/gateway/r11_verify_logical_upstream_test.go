package gateway

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// snapshotCaptureRT 在 verify 请求离开 context 前记录官方起点快照。
// 它只替换测试 Transport，不改生产装配；verify 的失败/成功仍由
// withRegistryPolicy 决定，因此删除 LogicalUpstream 会让本测试 FAIL。
type snapshotCaptureRT struct {
	snap v2auth.PolicySnapshot
	ok   bool
}

func (rt *snapshotCaptureRT) RoundTrip(req *http.Request) (*http.Response, error) {
	if snap, ok := v2auth.InitialOfficialSnapshot(req.Context()); ok {
		rt.snap, rt.ok = snap, true
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("{}")),
		Request:    req,
	}, nil
}

// S-42/R-11：VerifyCredential 必须把同一个官方 URL 同时写入 Upstream 与
// LogicalUpstream；官方分支只信任 LogicalUpstream，缺失即 fail closed。
func TestR11_VerifyCredentialCarriesLogicalUpstreamSnapshot(t *testing.T) {
	up := &privUpstream{basicUser: "robot", basicPass: "p"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true,
		Username: "robot", Password: "p", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	rt := &snapshotCaptureRT{}
	f.gw.cli.Transport = rt

	res := f.gw.VerifyCredential(context.Background(), f.host)
	if res.Status != http.StatusOK || res.Code != "ok" {
		t.Fatalf("verify 应成功，得到 status=%d code=%q", res.Status, res.Code)
	}
	if !rt.ok {
		t.Fatal("verify 请求 context 缺少 InitialOfficialSnapshot")
	}
	if rt.snap.SourceID != 0 || !rt.snap.Official {
		t.Fatalf("verify 必须走官方身份，得到 %+v", rt.snap)
	}
	if rt.snap.LogicalHost != f.host || rt.snap.CredentialTargetHost != f.host {
		t.Fatalf("LogicalUpstream 推导失败: LogicalHost=%q CredentialTargetHost=%q want %q",
			rt.snap.LogicalHost, rt.snap.CredentialTargetHost, f.host)
	}
}
