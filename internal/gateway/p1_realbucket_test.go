package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// TestP1RealBucketMismatch 坐实真实链路 bucket 口径缺陷：
// 写侧在流已持 lease 时取在途（单流=1，含自己），故单流样本落在 bucket1；
// 但 D-4 判定时 backup 空闲，查询用 ConcurrencyBucket(InFlight(backup))=bucket0，
// 取不到 bucket1 的样本 ⇒ okb=false ⇒ D-4 恒 fail-closed。
// 本测试断言：真实单流样本下 D-4 应触发（当前代码预期 FAIL=红）。
func TestP1RealBucketMismatch(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1,
		Admission: "wait_then_fallback", WaitTimeout: 200 * time.Millisecond,
	})
	const kind = "docker:registry.test"
	epoch := s.Epoch()
	fast := &scheduler.Candidate{ID: 7001, Gen: 1}
	slow := &scheduler.Candidate{ID: 7002, Gen: 1}
	const layer = int64(20 << 20)

	// 真实单流写入口径：流已持 lease，InFlight=1 ⇒ bucket1。注入 3 条模拟历史单流样本。
	// fast=20MiB/s（20MiB 用 1s），slow=1MiB/s（20MiB 用 20s）。
	for i := 0; i < 3; i++ {
		scheduler.AddSpeedSample(fast.ID, fast.Gen, kind, epoch, 1, layer, int64(time.Second))
		scheduler.AddSpeedSample(slow.ID, slow.Gen, kind, epoch, 1, layer, int64(20*time.Second))
	}

	// 模拟 fast 满载：占一个 lease ⇒ InFlight(fast)=1；slow 空闲 ⇒ InFlight(slow)=0。
	l, err := s.AcquireLease(context.Background(), fast.ID, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占 fast lease 失败: %v", err)
	}
	defer l.Release(l.Token())

	plan := &adapter.Plan{
		Kind: "docker", SchedKey: kind, ResourceKind: adapter.ResourceBlob, LayerBytes: layer,
	}
	targets := []fetchTarget{{c: fast}, {c: slow}}
	g := &Gateway{sched: s}

	trig, eval, reason := g.evaluateLayerWait(plan, targets)
	// 与 evaluateLayerWait 内部一致的口径：backup 取「本请求派发后的在途数」= InFlight+1。
	bP := scheduler.ConcurrencyBucket(s.InFlight(fast.ID))
	bB := scheduler.ConcurrencyBucket(s.InFlight(slow.ID) + 1)
	t.Logf("bucketP=%d bucketB=%d trig=%v eval=%v reason=%s", bP, bB, trig, eval, reason)
	if !trig || !eval {
		t.Fatalf("真实单流 bucket1 样本下 D-4 应触发：trigger=%v eval=%v reason=%s", trig, eval, reason)
	}
}
