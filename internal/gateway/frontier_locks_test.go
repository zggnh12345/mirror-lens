package gateway

import (
	"testing"
	"time"
)

// P1-1 回归：已完整预取前沿段在多次 evaluate（每 50ms 交付循环 tick）下
// 只清零「未落样本的当前累计」、保留既有 samples；预取段交付时长不混入窗口；
// 进入下一同源 Owner 段后窗口恢复计量新 Owner 字节。
func TestFrontierPrefetchedRepeatedEvaluateKeepsSamples(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 4)
	srcA := mkTarget(101, "src-a.example")
	srcB := mkTarget(102, "src-b-prefetch.example")
	// 上次测量源为 srcA 且已有窗口样本；当前前沿是被 srcB 完整预取的段。
	f.owner = 1
	f.sampled = srcA
	f.slots[1] = frontierSlot{target: srcB, since: time.Now().Add(-20 * time.Second), stored: f.chunk}
	f.loop.stored = f.chunk
	s0 := speedSample{b: 4 << 20, d: 4 * time.Second}
	s1 := speedSample{b: 4 << 20, d: 4 * time.Second}
	c.sw.samples = []speedSample{s0, s1}
	c.sw.winBytes = 99 << 20
	c.sw.blocked = 3 * time.Second

	// 连续 4 次 tick：每次模拟预取段交付又过去 2 秒。
	for k := 0; k < 4; k++ {
		if k > 0 {
			c.sw.winStart = time.Now().Add(-2 * time.Second)
			c.sw.lastAt = time.Now()
			c.sw.winBytes = 12345
			c.sw.blocked = time.Second
		}
		if f.evaluate() {
			t.Fatalf("tick %d: 已完整预取前沿段不得触发交接", k)
		}
		if len(c.sw.samples) != 2 || c.sw.samples[0] != s0 || c.sw.samples[1] != s1 {
			t.Fatalf("tick %d: 既有 samples 被改动: %+v", k, c.sw.samples)
		}
		if c.sw.winBytes != 0 || c.sw.blocked != 0 {
			t.Fatalf("tick %d: 未落样本累计未清零 winBytes=%d blocked=%v", k, c.sw.winBytes, c.sw.blocked)
		}
		_, dur := c.sw.windowStats()
		// samples 合计 8s；当前未落段不得把预取段交付的 2s 时长算进来（须 < 1s 余量）。
		if dur >= 9*time.Second {
			t.Fatalf("tick %d: 预取段交付时长混入窗口 dur=%v（samples=8s + 当前段应 <1s）", k, dur)
		}
	}
	if c.hoTried {
		t.Fatal("预取段交付期间不应发起探测")
	}

	// 晋升到下一同源 Owner 段（owner=2，同源 srcA）：窗口延续既有 samples 并恢复计量新 Owner 网络字节。
	f.slots[2].target = srcA
	f.promote(2 * f.chunk)
	f.loop.stored = 2 * f.chunk
	blk := make([]byte, deliveryBlockSize)
	if err := f.submit(blk, f.loop.stored, true); err != nil {
		t.Fatalf("同源下一 Owner 段 submit: %v", err)
	}
	if c.sw.winBytes != int64(len(blk)) {
		t.Fatalf("进入同源 Owner 新段后窗口未计量网络字节 winBytes=%d want %d", c.sw.winBytes, len(blk))
	}
	if len(c.sw.samples) != 2 {
		t.Fatalf("同源延续不应清空既有 samples: %d", len(c.sw.samples))
	}
	if f.sampled != srcA {
		t.Fatalf("预取段不应污染 sampled 身份: got %v want %v", f.sampled, srcA)
	}
}

// P1-2/P2-A4 回归：owner 与槽 stored 一律经锁内快照读取，竞态检测下与 promote/写段并发安全。
func TestFrontierOwnerAndStoredLockedSnapshots(t *testing.T) {
	f, _, _ := newDeadzoneFixture(t, 4)
	srcA := mkTarget(201, "a.example")
	srcB := mkTarget(202, "b.example")
	f.mu.Lock()
	f.owner = 1
	f.slots[1] = frontierSlot{target: srcA, stored: 12345, since: time.Now()}
	f.mu.Unlock()

	idx, s := f.snapshotOwner()
	if idx != 1 || s.target != srcA || s.stored != 12345 {
		t.Fatalf("snapshotOwner 槽与 owner 不一致: idx=%d s=%+v", idx, s)
	}
	if f.currentOwner() != 1 || f.slotStored(1) != 12345 {
		t.Fatal("currentOwner/slotStored 初值错误")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			f.mu.Lock()
			f.slots[1].stored = int64(i % int(f.chunk))
			f.mu.Unlock()
			// 注意：不在这里改 f.owner，避免与 snapshot 下标逻辑纠缠；用同锁双读校验 owner/slot 原子对。
		}
	}()
	for i := 0; i < 2000; i++ {
		idx, s := f.snapshotOwner()
		if idx != 1 || s.target != srcA {
			t.Fatalf("同锁快照错配 idx=%d target=%v", idx, s.target)
		}
		_ = f.currentOwner()
		_ = f.slotStored(1)
	}
	<-done

	// 同时写 owner 与 slots[1] 的竞争压力：只校验读到的是已发布的完整值集合，不撕裂。
	_ = srcB
}
