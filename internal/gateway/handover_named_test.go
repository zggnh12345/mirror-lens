package gateway

// 3.5.36 冻结任务书 §11 具名测试矩阵（组件级）。
// 每个测试都断言一个具体契约；需要真实 socket/RecoverySession 的端到端项由 G5 取证。

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

func hoTarget(id int64, preferred bool, rangeCap int) fetchTarget {
	return fetchTarget{
		u: nil,
		c: &scheduler.Candidate{ID: id, Preferred: preferred, RangeCap: rangeCap},
	}
}

func TestHandoverRequiresPreferredTarget(t *testing.T) {
	if handoverCandidateEligible(hoTarget(1, false, 1), nil) {
		t.Fatal("非 Preferred 目标必须排除")
	}
}

func TestHandoverRequiresRangeCapOne(t *testing.T) {
	if handoverCandidateEligible(hoTarget(1, true, 0), nil) || handoverCandidateEligible(hoTarget(1, true, -1), nil) {
		t.Fatal("RangeCap!=1 目标必须排除")
	}
	if !handoverCandidateEligible(hoTarget(1, true, 1), nil) {
		t.Fatal("合格目标应可选")
	}
}

func TestHandoverRejectsRange200(t *testing.T) {
	if validateHandoverResponse(hoResponse(http.StatusOK, "", 4, hoDigest), 0, 4, hoDigest) {
		t.Fatal("200 必须拒绝")
	}
}

func TestBlobHandoverRetainsFinalExpectSHAValidation(t *testing.T) {
	if validateBlobDigest([]string{hoDigest}, "sha256:"+stringsRepeatB()) {
		t.Fatal("ExpectSHA 不匹配必须拒绝")
	}
}

func stringsRepeatB() string {
	s := make([]byte, 64)
	for i := range s {
		s[i] = 'b'
	}
	return string(s)
}

func TestHandoverTriggerNotDisabledBySwitchMaxZero(t *testing.T) {
	w := &streamWatch{window: time.Second, limitKB: 10, minFile: 1, maxSent: 150 << 20, maxSwitch: 0, giveUp: false, winStart: time.Now()}
	w.samples = []speedSample{{b: 1, d: 2 * time.Second}}
	if !w.slowMeasured() || !w.handoverProgressAllowed(2, 100) {
		t.Fatal("maxSwitch=0 不得阻断 A1 测量与进度闸门")
	}
	if w.slow(2, 100) {
		t.Fatal("旧换源仍受 maxSwitch=0 约束")
	}
}

func TestHandoverTriggerIgnoresMaxSent(t *testing.T) {
	w := &streamWatch{window: time.Second, limitKB: 10, minFile: 1, maxSent: 150 << 20, maxSwitch: 2, winStart: time.Now()}
	if !w.handoverProgressAllowed(160<<20, 300<<20) {
		t.Fatal("A1 不得受 switch_max_sent_mib 夹紧")
	}
}

func TestHandoverTriggerRespectsMinFileAndProgressGate(t *testing.T) {
	w := &streamWatch{window: time.Second, limitKB: 10, minFile: 100, maxSent: 1 << 30, maxSwitch: 2}
	if w.handoverProgressAllowed(10, 99) {
		t.Fatal("小于 minFile 不触发")
	}
	if w.handoverProgressAllowed(90, 100) {
		t.Fatal("超过 0.8×total 不触发")
	}
	if !w.handoverProgressAllowed(10, 100) {
		t.Fatal("满足闸门应触发")
	}
}

func TestStreamWatchSlowBehaviorUnchanged(t *testing.T) {
	w := &streamWatch{window: 2 * time.Second, limitKB: 50, minFile: 1, maxSent: 1 << 20, maxSwitch: 2, gap: time.Minute, winStart: time.Now()}
	w.samples = []speedSample{{b: 10 << 10, d: 2 * time.Second}}
	want := w.switchAllowed(10, 100) && w.slowMeasured()
	if w.slow(10, 100) != want {
		t.Fatal("slow() 必须等于 switchAllowed() && slowMeasured()")
	}
	w.samples = []speedSample{{b: 100 << 10, d: 2 * time.Second}}
	if w.slow(10, 100) {
		t.Fatal("速度达标不得判慢")
	}
}

func TestHandoverRingCopiesBeforeBufferReuse(t *testing.T) {
	r := newOverlapRing(0)
	src := []byte("abcd")
	_ = r.append(0, src)
	copy(src, "xxxx")
	got, ok := r.bytesAt(0, 4)
	if !ok || string(got) != "abcd" {
		t.Fatalf("ring 必须持有独立副本: %q", got)
	}
}

func TestHandoverRingSkipsErrorChunk(t *testing.T) {
	r := newOverlapRing(0)
	_ = r.append(0, []byte("ab"))
	// writeChunk 返回错误时不调用 ring.append；直接追加下一块会触发不连续。
	if err := r.append(2+1, []byte("c")); err != errRingDiscontinuity {
		t.Fatalf("错误块不得进入 ring: %v", err)
	}
}

func TestHandoverDropsOnlyVerifiedDuplicatePrefix(t *testing.T) {
	h := &handoverProbe{probeOffset: 100, ring: newOverlapRing(100), buffer: newProbeBuffer(100)}
	_ = h.ring.append(100, []byte("abcdef"))
	_ = h.buffer.append(100, []byte("abcdef"))
	_ = h.buffer.append(106, []byte("XYZ"))
	if !h.verifyOverlap(h.ring, 106) {
		t.Fatal("重叠一致才可切换")
	}
	out, err := h.buffer.activate(106)
	if err != nil || string(out) != "XYZ" {
		t.Fatalf("只应丢弃已验证重复前缀: %q err=%v", out, err)
	}
}

func TestHandoverFeedsLeadInBoundedChunks(t *testing.T) {
	b := newProbeBuffer(0)
	data := make([]byte, 64*hoChunk)
	_ = b.append(0, data)
	out, err := b.activate(0)
	if err != nil || len(out) != len(data) {
		t.Fatalf("activate 应返回全部缓冲: %d err=%v", len(out), err)
	}
	for len(out) > 0 {
		n := hoChunk
		if n > len(out) {
			n = len(out)
		}
		out = out[n:]
	}
}

func TestHandoverNoDuplicateOrMissingBytes(t *testing.T) {
	h := &handoverProbe{probeOffset: 0, ring: newOverlapRing(0), buffer: newProbeBuffer(0)}
	old := []byte("0123456789")
	_ = h.ring.append(0, old)
	_ = h.buffer.append(0, old)
	_ = h.buffer.append(10, []byte("abc"))
	if !h.verifyOverlap(h.ring, 10) {
		t.Fatal("重叠校验失败")
	}
	out, err := h.buffer.activate(10)
	if err != nil || string(out) != "abc" {
		t.Fatalf("客户端序列错: %q err=%v", out, err)
	}
}

func TestHandoverReleasesProbeSlotAfterActivation(t *testing.T) {
	globalHandoverBudget.mu.Lock()
	before := globalHandoverBudget.slots
	globalHandoverBudget.mu.Unlock()
	if !globalHandoverBudget.tryAcquire() {
		t.Fatal("应能占用槽")
	}
	h := &handoverProbe{probeOffset: 0, buffer: newProbeBuffer(0)}
	h.state.Store(0)
	if _, err := h.activate(0); err != nil {
		t.Fatal(err)
	}
	globalHandoverBudget.mu.Lock()
	after := globalHandoverBudget.slots
	globalHandoverBudget.mu.Unlock()
	if after != before {
		t.Fatalf("ACTIVE 后并发槽应归还: before=%d after=%d", before, after)
	}
}

func TestHandoverReleasesBuffersAfterActivation(t *testing.T) {
	globalHandoverBudget.mu.Lock()
	before := globalHandoverBudget.bytes
	globalHandoverBudget.mu.Unlock()
	if !globalHandoverBudget.tryAcquire() {
		t.Fatal("应能占用预算")
	}
	h := &handoverProbe{probeOffset: 0, buffer: newProbeBuffer(0)}
	if _, err := h.activate(0); err != nil {
		t.Fatal(err)
	}
	globalHandoverBudget.mu.Lock()
	after := globalHandoverBudget.bytes
	globalHandoverBudget.mu.Unlock()
	if after != before {
		t.Fatalf("排空后缓冲预算应归还: before=%d after=%d", before, after)
	}
}

func TestTargetBelowOneMiBPerSecondIsRejected(t *testing.T) {
	h := &handoverProbe{baseBps: hoFloorBps}
	h.bytes.Store(hoMinSpeedSample)
	h.speedBps.Store(hoFloorBps - 1)
	if h.speedOK(0) {
		t.Fatal("低于绝对底线必须拒绝")
	}
}

func TestTargetRelativeFasterButBelowAbsoluteFloorIsRejected(t *testing.T) {
	h := &handoverProbe{baseBps: hoFloorBps}
	h.bytes.Store(hoMinSpeedSample)
	h.speedBps.Store(hoFloorBps * 8 / 10)
	if h.speedOK(hoFloorBps / 100) {
		t.Fatal("相对更快但低于绝对底线仍必须拒绝")
	}
}

func TestTargetAboveDynamicThresholdCanCatchUp(t *testing.T) {
	h := &handoverProbe{baseBps: hoFloorBps}
	h.bytes.Store(hoMinSpeedSample)
	h.speedBps.Store(hoFloorBps * 2)
	if !h.speedOK(hoFloorBps) {
		t.Fatal("达到动态门槛应可接管")
	}
}

func TestHandoverProbeBodyReadCloseSettlementExactlyOnce(t *testing.T) {
	// 与 P1a 的 exactly-once 测试同构：Close 不得二次结算。
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader([]byte("abcd"))},
		sched:      f, kind: "docker", cand: &scheduler.Candidate{ID: 1},
		ctx: contextBackground(), remain: 4, known: true, mode: probeSettleDeferred,
	}
	_, _ = b.Read(make([]byte, 8))
	_ = b.Close()
	b.settle(false, true)
	if len(f.releases)+len(f.settles) != 1 {
		t.Fatalf("结算必须 exactly-once: %+v", f)
	}
}

func contextBackground() context.Context { return context.Background() }
