package gateway

// G3 复核修复的回归测试：严格头解析、失败先结算后 cancel、探测阶段不提前结算。

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

func TestHandoverContentRangeRejectsTrailingGarbage(t *testing.T) {
	r := hoResponse(http.StatusPartialContent, "bytes 0-3/4, bytes 0-3/4", 4, hoDigest)
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("歧义 Content-Range 必须拒绝")
	}
}

func TestHandoverFailureAccountedBeforeCancel(t *testing.T) {
	// 复现 G3-B 1.2：先 cancel 再以无令牌候选上报会 200/200 判 stale。
	// 修复后 fail() 先以携带 ProbeTok 的候选结算，熔断必须真正打开。
	s := scheduler.New(nil, scheduler.Config{Enabled: true})
	c := &scheduler.Candidate{ID: 77, Name: "target"}
	g := &Gateway{sched: s}
	ctx, cancel := context.WithCancel(context.Background())
	h := &handoverProbe{
		g: g, plan: nil, target: fetchTarget{c: c}, cand: c,
		buffer: newProbeBuffer(0), start: time.Now(), retryAfter: 2 * time.Minute,
		reqCtx: ctx, cancel: cancel,
	}
	h.state.Store(0)
	h.fail("bad_response", http.StatusTooManyRequests)
	// 失败被记账后熔断打开，探测资格不可立即占用；stale 路径则不会建熔断。
	again := &scheduler.Candidate{ID: 77, Name: "target"}
	if s.ReserveProbe(context.Background(), "docker", again) {
		t.Fatal("429 失败必须先结算到熔断，不得因 cancel 变为中性")
	}
}

func TestHandoverDeferredEOFDoesNotAutoSettle(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader([]byte("abcd"))},
		sched:      f, kind: "docker", cand: &scheduler.Candidate{ID: 1},
		ctx: context.Background(), remain: 4, known: true, mode: probeSettleDeferred,
	}
	buf := make([]byte, 8)
	_, _ = b.Read(buf)
	_, _ = b.Read(buf) // 读到 EOF
	if len(f.settles) != 0 || len(f.releases) != 0 {
		t.Fatalf("DEFERRED 读满到 EOF 不得结算: %+v", f)
	}
}
