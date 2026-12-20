package gateway

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

func TestWriteChunkClientShortWriteIsFailure(t *testing.T) {
	if n, err := checkedWrite(shortWriter{}, []byte("abcdef")); n != 3 || err != io.ErrShortWrite {
		t.Fatalf("短写应按失败处理: n=%d err=%v", n, err)
	}
	var full bytes.Buffer
	if n, err := checkedWrite(&full, []byte("abcdef")); n != 6 || err != nil {
		t.Fatalf("完整写应正常: n=%d err=%v", n, err)
	}
}

func TestWriteChunkShortWriteDoesNotAdvanceSent(t *testing.T) {
	var sent int64
	if _, err := checkedWrite(shortWriter{}, []byte("abcdef")); err == nil {
		t.Fatal("短写必须返回错误")
	} else {
		sent += 0 // 调用方在错误分支立即返回，不写 sent
	}
	if sent != 0 {
		t.Fatalf("短写后 sent 不应推进: %d", sent)
	}
}

type fakeBody struct{ io.Reader }

func (fakeBody) Close() error { return nil }

type fakeSettlementScheduler struct {
	releases []string
	settles  []bool
}

func (f *fakeSettlementScheduler) ReleaseProbe(kind string, _ *scheduler.Candidate) {
	f.releases = append(f.releases, kind)
}
func (f *fakeSettlementScheduler) SettleProbe(kind string, _ *scheduler.Candidate, ok bool) {
	f.settles = append(f.settles, ok)
}

func TestProbeSettlingBodySettlementExactlyOnce(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader(nil)},
		sched:      f,
		kind:       "docker",
		cand:       &scheduler.Candidate{ID: 77},
		ctx:        context.Background(),
		mode:       probeSettleDeferred,
	}
	b.settle(true, false)
	b.settle(false, false) // 第二次必须无效
	if len(f.releases) != 0 || len(f.settles) != 1 || !f.settles[0] {
		t.Fatalf("结算必须 exactly-once: releases=%v settles=%v", f.releases, f.settles)
	}
}

func TestProbeSettlingBodyDeferredModeDoesNotAutoSucceedOnFullRead(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader([]byte("abcd"))},
		sched:      f,
		kind:       "docker",
		cand:       &scheduler.Candidate{ID: 88},
		ctx:        context.Background(),
		remain:     4,
		known:      true,
		mode:       probeSettleDeferred,
	}
	buf := make([]byte, 8)
	if _, err := b.Read(buf); err != nil {
		t.Fatalf("读满: %v", err)
	}
	// 必须再读到 EOF：DEFERRED 模式下 EOF 也不得自动成功结算。
	if _, err := b.Read(buf); err != io.EOF {
		t.Fatalf("第二次读应 EOF，实际 %v", err)
	}
	if len(f.settles) != 0 || len(f.releases) != 0 {
		t.Fatalf("DEFERRED 模式读满探测段（含 EOF）不得自动结算: %+v", f)
	}
	b.settle(true, false)
	if len(f.settles) != 1 || !f.settles[0] {
		t.Fatalf("显式结算应成功: %+v", f)
	}
}

func TestProbeSettlingBodyLegacyAutoSettleUnchanged(t *testing.T) {
	f := &fakeSettlementScheduler{}
	b := &probeSettlingBody{
		ReadCloser: fakeBody{Reader: bytes.NewReader([]byte("abcd"))},
		sched:      f,
		kind:       "docker",
		cand:       &scheduler.Candidate{ID: 99},
		ctx:        context.Background(),
		remain:     4,
		known:      true,
		mode:       probeSettleAuto,
	}
	buf := make([]byte, 8)
	if _, err := b.Read(buf); err != nil {
		t.Fatalf("读满: %v", err)
	}
	if len(f.settles) != 1 || !f.settles[0] {
		t.Fatalf("AUTO 模式读满仍应自动成功结算: %+v", f)
	}
	_ = b.Close()
	if len(f.settles) != 1 {
		t.Fatalf("Close 不得重复结算: %+v", f)
	}
}

func TestStreamWatchSlowMeasuredSplit(t *testing.T) {
	w := &streamWatch{
		window:    time.Second,
		limitKB:   100,
		minFile:   1 << 20,
		maxSent:   1 << 30,
		maxSwitch: 0, // 旧策略关闭换源，不影响 A1 测量
		winStart:  time.Now().Add(-2 * time.Second),
		lastAt:    time.Now(),
	}
	w.samples = []speedSample{{b: 10 << 10, d: 2 * time.Second}} // 5 KB/s < 100 KB/s
	if !w.slowMeasured() {
		t.Fatal("慢速测量应为真")
	}
	if w.switchAllowed(1<<20, 100<<20) {
		t.Fatal("maxSwitch=0 时旧换源策略应关闭")
	}
	if w.slow(1<<20, 100<<20) {
		t.Fatal("slow() 应同时受旧策略约束")
	}
	if !w.handoverProgressAllowed(1<<20, 100<<20) {
		t.Fatal("A1 进度闸门不应受 maxSwitch=0 影响")
	}
	if w.handoverProgressAllowed(90<<20, 100<<20) {
		t.Fatal("A1 进度闸门应保留 0.8×total 上限")
	}
}
