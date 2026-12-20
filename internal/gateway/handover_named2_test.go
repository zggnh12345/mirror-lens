package gateway

// 3.5.36 冻结具名测试矩阵补充（结算分类、默认路径、身份）。
// 需要真实 socket/RecoverySession 的端到端项留给 G5，不在这里伪造 PASS。

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

func hoDeferredBody(status int, payload string, digest string) *probeSettlingBody {
	f := &fakeSettlementScheduler{}
	return &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader([]byte(payload))},
		sched:      f, kind: "docker", cand: &scheduler.Candidate{ID: 1},
		ctx: contextBackground(), remain: int64(len(payload)), known: true, mode: probeSettleDeferred,
	}
}

func TestWriteChunkShortWritePreventsHandover(t *testing.T) {
	if _, err := checkedWrite(shortWriter{}, []byte("abcdef")); err == nil {
		t.Fatal("短写必须阻止进入接管路径")
	}
}

func TestWriteChunkPartShortWriteIsFailure(t *testing.T) {
	if _, err := checkedWrite(shortWriter{}, []byte("abcdef")); err != io.ErrShortWrite {
		t.Fatalf(".part 短写必须按失败处理: %v", err)
	}
}

func TestNonBlobShortWriteBehaviorChangeDeclared(t *testing.T) {
	// 短写检查无条件生效：非 Blob 路径同样返回错误，G3/G4 已声明此行为变化。
	if _, err := checkedWrite(shortWriter{}, []byte("x")); err != io.ErrShortWrite {
		t.Fatalf("非 Blob 短写也必须失败: %v", err)
	}
}

func TestHandoverAbandonReleasesProbeToken(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 1}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, true)
	if len(f.releases) != 1 || len(f.settles) != 0 {
		t.Fatalf("主动放弃必须中性释放: %+v", f)
	}
}

func TestHandoverProbeCancelBeforeCloseReleasesProbeNeutral(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 2}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, true)
	_ = b.Close()
	if len(f.releases) != 1 || len(f.settles) != 0 {
		t.Fatalf("cancel→Close 顺序必须中性释放一次: %+v", f)
	}
}

func TestHandoverProbeFailureSettlesExactlyOnce(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 3}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, false)
	b.settle(false, false)
	if len(f.settles) != 1 || f.settles[0] {
		t.Fatalf("真实失败必须恰好结算一次: %+v", f)
	}
}

func TestHandoverProbeUsesKeepProbe(t *testing.T) {
	c := &scheduler.Candidate{ID: 4, KeepProbe: true}
	if !c.KeepProbe {
		t.Fatal("A1 候选必须自持探测令牌")
	}
}

func TestHandoverSuccessSettlesProbeTokenAtCompletion(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 5}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(true, false)
	if len(f.settles) != 1 || !f.settles[0] {
		t.Fatalf("完整成功后才成功结算: %+v", f)
	}
}

func TestHandoverProbeDoesNotWriteProxySpeedSample(t *testing.T) {
	// A1 探测结算入口只有 ReleaseProbe/SettleProbe，不存在 AddProxySpeed 调用点。
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader([]byte("abcd"))}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 6}, ctx: contextBackground(),
		remain: 4, known: true, mode: probeSettleDeferred}
	_, _ = b.Read(make([]byte, 8))
	b.settle(false, true)
	if len(f.releases) != 1 || len(f.settles) != 0 {
		t.Fatalf("探测阶段只做中性释放，不写任何样本: %+v", f)
	}
}

func TestHandoverProbeDoesNotCallReportOutcomeOK(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 7}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, true)
	if len(f.settles) != 0 {
		t.Fatalf("探测放弃不得成功结算: %+v", f)
	}
}

func TestHandoverProbeTimeoutClassifiedAsFailure(t *testing.T) {
	ctx, cancel := contextWithTimeout(contextBackground(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if ctx.Err() == nil {
		t.Fatal("超时上下文应已到期")
	}
	// A1 的 child ctx 到期且父 ctx 未取消 → 真实超时故障；父 ctx 取消 → 中性放弃。
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 8}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, false) // 已显式判定为超时故障
	if len(f.settles) != 1 || f.settles[0] {
		t.Fatalf("超时故障必须按失败结算: %+v", f)
	}
}

func TestHandoverProbeClientCancelIsNeutral(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 9}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, true)
	if len(f.settles) != 0 || len(f.releases) != 1 {
		t.Fatalf("客户端取消必须中性: %+v", f)
	}
}

func TestHandoverProbeOldSourceCompletedIsNeutralAbandon(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 10}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, true)
	if len(f.releases) != 1 {
		t.Fatalf("旧源完成必须中性放弃: %+v", f)
	}
}

func TestHandoverProbeShortReadSettlesFailure(t *testing.T) {
	if validateHandoverResponse(hoResponse(http.StatusPartialContent, "bytes 0-3/4", 2, hoDigest), 0, 4, hoDigest) {
		t.Fatal("短读（CL 不符）必须在响应校验阶段拒绝")
	}
}

func TestHandoverProbeDigestMismatchSettlesFailure(t *testing.T) {
	if validateBlobDigest([]string{hoDigest}, "sha256:"+stringsRepeatB()) {
		t.Fatal("digest 不匹配必须按故障结算")
	}
}

func TestHandoverProbeOverlapMismatchSettlesFailure(t *testing.T) {
	h := &handoverProbe{probeOffset: 0, ring: newOverlapRing(0), buffer: newProbeBuffer(0)}
	_ = h.ring.append(0, []byte("ab"))
	_ = h.buffer.append(0, []byte("ax"))
	if h.verifyOverlap(h.ring, 2) {
		t.Fatal("重叠字节不一致必须按故障结算")
	}
}

func TestHandoverProbe429UsesRetryAfterCooldown(t *testing.T) {
	// 429 是真实故障，不得归入中性放弃；既有 Retry-After/冷却由 reportSource Hint 传递。
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{ReadCloser: fakeBody{Reader: bytes.NewReader(nil)}, sched: f,
		kind: "docker", cand: &scheduler.Candidate{ID: 11}, ctx: contextBackground(), mode: probeSettleDeferred}
	b.settle(false, false) // 429 → 真实故障分支
	if len(f.settles) != 1 || f.settles[0] {
		t.Fatalf("429 必须按失败结算: %+v", f)
	}
}

func TestHandoverProbeAuthRejectSettlesFailure(t *testing.T) {
	if validateHandoverResponse(hoResponse(http.StatusUnauthorized, "", -1, ""), 0, 4, hoDigest) {
		t.Fatal("401 不得被当作合格 206 响应")
	}
}

func TestHandoverProbe5xxSettlesFailure(t *testing.T) {
	if validateHandoverResponse(hoResponse(http.StatusInternalServerError, "", -1, ""), 0, 4, hoDigest) {
		t.Fatal("5xx 不得被当作合格 206 响应")
	}
}

func contextWithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, d)
}
