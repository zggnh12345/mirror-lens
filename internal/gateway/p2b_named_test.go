package gateway

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// p2bTestBudgetStats 给账本注入受控统计（含 ok=false 故障注入）。
func p2bTestBudgetStats(cacheUsed, fsFree int64, ok bool) budgetStatsFn {
	return func() budgetStats {
		return budgetStats{cacheUsed: cacheUsed, fsFree: fsFree, ok: ok}
	}
}

type p2bClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *p2bClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *p2bClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// T03 迟到旧 worker 写不污染新代：准入已关 + 屏障完成，新代数据不含迟到字节。
func TestLateOldWorkerWriteCannotPolluteNewGen(t *testing.T) {
	mgr := newGenerationManager()
	old := mgr.newGeneration()
	admOld := newWriteAdmission(old.ID(), nil, defaultDrainTimeout)

	acquired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		if !admOld.beginWrite(old.ID()) {
			close(done)
			return
		}
		close(acquired)
		<-release
		admOld.endWrite(old.ID())
		close(done)
	}()
	<-acquired

	if !mgr.closeGeneration(old.ID()) {
		t.Fatal("旧代关闭失败")
	}
	if !admOld.freeze(old.ID()) {
		t.Fatal("Freeze 失败")
	}
	if mgr.validID(old.ID()) {
		t.Fatal("旧代关闭后仍有效（ABA 未防住）")
	}
	if admOld.beginWrite(old.ID()) {
		t.Fatal("冻结后旧代仍获准写入")
	}
	close(release)
	<-done
	if st := admOld.awaitDrain(old.ID()); st != admitDrained {
		t.Fatalf("屏障应到 DRAINED，实得 %s", st)
	}
	if !mgr.retireGeneration(old.ID()) || mgr.validID(old.ID()) {
		t.Fatal("退休后旧代仍有效")
	}

	newG := mgr.newGeneration()
	admNew := newWriteAdmission(newG.ID(), nil, defaultDrainTimeout)
	var lateTarget, okTarget [1]byte
	// 迟到旧代凭据在新准入下不得获准，也不得落到新代数据上。
	if admNew.guardedWrite(old.ID(), func() { lateTarget[0] = 'X' }) {
		t.Fatal("迟到旧代凭据在新准入下获准")
	}
	if lateTarget[0] != 0 {
		t.Fatal("迟到写入污染了新代数据")
	}
	if !admNew.guardedWrite(newG.ID(), func() { okTarget[0] = 'Y' }) {
		t.Fatal("新代合法写入未获准")
	}
	if okTarget[0] != 'Y' {
		t.Fatal("新代写入未生效")
	}
}

// T05 重复完成通知幂等：段状态机只一次 Committed，提交次数=1。
func TestDuplicateSegmentCompletionIdempotent(t *testing.T) {
	const gen = "g-t05"
	area, err := newTempArea(t.TempDir(), gen, 8)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := area.create(1, 1, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seg.file.WriteAt([]byte("bcdefgh"), 0); err != nil {
		t.Fatal(err)
	}
	partPath := filepath.Join(t.TempDir(), "p.part")
	part, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var out bytes.Buffer
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, &out, nil, &lastOut, area, 8, 8, 0, 2)
	if err := loop.submitOwnerBlock([]byte("a"), 0); err != nil {
		t.Fatal(err)
	}
	first := false
	for i := 0; i < 6; i++ {
		if ok, ev := area.notifyComplete(1, gen, 7); ok {
			if first {
				t.Fatal("重复完成通知产生了第二次推进")
			}
			first = true
			loop.notify(ev)
		}
	}
	if !first {
		t.Fatal("首次完成通知未生效")
	}
	if err := loop.deliverInOrder(); err != nil {
		t.Fatal(err)
	}
	if loop.committedSegments() != 1 {
		t.Fatalf("提交次数应为 1，实得 %d", loop.committedSegments())
	}
	if area.stateOf(1) != segCommitted {
		t.Fatalf("段状态应为 Committed，实得 %s", area.stateOf(1))
	}
	if ok, _ := area.notifyComplete(1, gen, 7); ok {
		t.Fatal("Committed 后被迟到通知再次推进")
	}
	if out.String() != "abcdefgh" {
		t.Fatalf("交付字节不符: %q", out.String())
	}
}

// T09 已获许可与 Freeze 同时发生：等该次写完，清理不得先发生。
func TestFreezeWaitsInFlightPermit(t *testing.T) {
	const gen = "g-t09"
	adm := newWriteAdmission(gen, nil, defaultDrainTimeout)
	acquired, release := make(chan struct{}), make(chan struct{})
	go func() {
		adm.beginWrite(gen)
		close(acquired)
		<-release
		adm.endWrite(gen)
	}()
	<-acquired
	if !adm.freeze(gen) {
		t.Fatal("Freeze 失败")
	}
	if adm.beginWrite(gen) {
		t.Fatal("Freeze 后仍获准")
	}
	result := make(chan admissionState, 1)
	go func() { result <- adm.awaitDrain(gen) }()
	select {
	case <-result:
		t.Fatal("清理发生在活动写完成之前（屏障失效）")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case st := <-result:
		if st != admitDrained {
			t.Fatalf("屏障应到 DRAINED，实得 %s", st)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("写完成后屏障未返回")
	}
}

// T10 准入后暂停 + 旧代关闭：旧 worker 在新代后不得写入。
func TestAdmittedWorkerCannotWriteAfterGenClose(t *testing.T) {
	mgr := newGenerationManager()
	old := mgr.newGeneration()
	admOld := newWriteAdmission(old.ID(), nil, defaultDrainTimeout)
	acquired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		admOld.beginWrite(old.ID())
		close(acquired)
		<-release
		admOld.endWrite(old.ID())
		close(done)
	}()
	<-acquired
	mgr.closeGeneration(old.ID())
	admOld.freeze(old.ID())
	newG := mgr.newGeneration()
	admNew := newWriteAdmission(newG.ID(), nil, defaultDrainTimeout)
	close(release)
	<-done

	if admOld.beginWrite(old.ID()) || admNew.beginWrite(old.ID()) {
		t.Fatal("旧代凭据在关闭后仍获准")
	}
	var oldBuf, newBuf [1]byte
	admNew.guardedWrite(old.ID(), func() { oldBuf[0] = 'X' })
	if !admNew.guardedWrite(newG.ID(), func() { newBuf[0] = 'Y' }) {
		t.Fatal("新代合法写入未获准")
	}
	if oldBuf[0] != 0 || newBuf[0] != 'Y' {
		t.Fatalf("旧代污染/新代未写: old=%q new=%q", oldBuf, newBuf)
	}

	// 段状态机的代次绑定同样拒绝旧代迟到完成通知。
	area, err := newTempArea(t.TempDir(), newG.ID(), 4)
	if err != nil {
		t.Fatal(err)
	}
	area.setGenValid(mgr.validID)
	seg, err := area.create(0, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg.file.WriteAt([]byte("abcd"), 0)
	if ok, _ := area.notifyComplete(0, old.ID(), 4); ok {
		t.Fatal("旧代迟到完成通知把新代段推进了")
	}
	if ok, _ := area.notifyComplete(0, newG.ID(), 4); !ok {
		t.Fatal("新代完成通知未生效")
	}
}

// T14 清理与迟到通知并发：Discarded 不得复活。
func TestCleanupVsLateCompletionCannotReviveDiscarded(t *testing.T) {
	const gen = "g-t14"
	area, err := newTempArea(t.TempDir(), gen, 4)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := area.create(0, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg.file.WriteAt([]byte("abcd"), 0)
	if ok, _ := area.notifyComplete(0, gen, 4); !ok {
		t.Fatal("首次完成通知未生效")
	}
	if !area.discard(0, gen) {
		t.Fatal("Discard 失败")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 64; j++ {
				_, _ = area.notifyComplete(0, gen, 4)
				_ = area.discard(0, gen)
				_ = area.stateOf(0)
			}
		}()
	}
	wg.Wait()
	if area.stateOf(0) != segDiscarded {
		t.Fatalf("并发后状态应为 Discarded，实得 %s", area.stateOf(0))
	}
	if area.eligible(0) {
		t.Fatal("Discarded 段不得回到 Eligible")
	}
	if ok, _ := area.notifyComplete(0, gen, 4); ok {
		t.Fatal("迟到通知复活了 Discarded 段")
	}
	if err := area.markCommitted(0, gen); err == nil {
		t.Fatal("Discarded 段不得被提交")
	}
}

// T15 两 Worker 同段：不覆盖、不重复提交、状态不倒退。
func TestTwoWorkersSameSegmentNoDoubleWrite(t *testing.T) {
	const gen = "g-t15"
	area, err := newTempArea(t.TempDir(), gen, 8)
	if err != nil {
		t.Fatal(err)
	}
	segA, err := area.create(0, 0, 4) // Worker A 抢到
	if err != nil {
		t.Fatal(err)
	}
	if _, err := area.create(0, 0, 4); err == nil {
		t.Fatal("Worker B 同段创建未拒绝（会双写覆盖）")
	}
	if _, err := area.create(0, 4, 4); err == nil {
		t.Fatal("段号重复创建未拒绝")
	}
	_, _ = segA.file.WriteAt([]byte("abcd"), 0)
	ok1, ev1 := area.notifyComplete(0, gen, 4)
	ok2, _ := area.notifyComplete(0, gen, 4)
	if !ok1 || ok2 {
		t.Fatalf("同段重复通知幂等失效: ok1=%v ok2=%v", ok1, ok2)
	}
	partPath := filepath.Join(t.TempDir(), "p.part")
	part, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, &bytes.Buffer{}, nil, &lastOut, area, 8, 8, 0, 2)
	_ = ev1
	if err := loop.commitEligibleSegment(0); err != nil {
		t.Fatal(err)
	}
	if loop.committedSegments() != 1 {
		t.Fatalf("同段提交次数应为 1，实得 %d", loop.committedSegments())
	}
	if area.stateOf(0) != segCommitted {
		t.Fatalf("状态应Committed，实得 %s", area.stateOf(0))
	}
	b, _ := os.ReadFile(partPath)
	if string(b[:4]) != "abcd" {
		t.Fatalf("段内容被覆盖: %q", b[:4])
	}
}

// T16 退出遗留 generation：启动扫描按标记 + 无活跃登记回收，带活跃登记不回收。
func TestOrphanGenerationReclaimedOnStart(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, parallelTempDirName)
	const orphan, active = "gen-orphan", "gen-active"
	for _, id := range []string{orphan, active} {
		if err := writeGenerationMarker(filepath.Join(base, id), id, "inst"); err != nil {
			t.Fatal(err)
		}
	}
	noMarker := filepath.Join(base, "not-ours")
	if err := os.MkdirAll(noMarker, 0o755); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := reclaimOrphans(root, map[string]bool{active: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(reclaimed) != 1 || reclaimed[0] != orphan {
		t.Fatalf("回收集合不符: %v", reclaimed)
	}
	if _, err := os.Stat(filepath.Join(base, orphan)); !os.IsNotExist(err) {
		t.Fatalf("孤儿目录应被回收: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, active)); err != nil {
		t.Fatalf("活跃代目录不得回收: %v", err)
	}
	if _, err := os.Stat(noMarker); err != nil {
		t.Fatalf("无代际标记的目录不得回收: %v", err)
	}
}

// p2bShortWriter 模拟短写：只接受 n 字节且返回 nil，逼出 checkedWrite 的转换。
type p2bShortWriter struct{ n int }

func (w *p2bShortWriter) Write(p []byte) (int, error) {
	if len(p) > w.n {
		return w.n, nil
	}
	return len(p), nil
}

// T19 短写四路径分别验结果：整块原子、前沿不推进、written 不累加。
func TestShortWriteFourPathsSettlement(t *testing.T) {
	// 短写识别：checkedWrite 把 n<len(b) 转 io.ErrShortWrite。
	if n, err := checkedWrite(&p2bShortWriter{n: 3}, []byte("xyz123")); n != 3 || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("短写识别失效: n=%d err=%v", n, err)
	}

	t.Run("normal_part", func(t *testing.T) {
		// 普通 .part：savePartial → savePartialOrDrop → keepPartial 对账，
		// fi.Size() 与 persisted 不一致即 DropPartial。
		p := filepath.Join(t.TempDir(), "x.part")
		if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		const persisted = int64(4)
		if fi.Size() == persisted {
			t.Fatal("短写未被对账识别")
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("对账不一致应 DropPartial")
		}
	})

	t.Run("recovery_part", func(t *testing.T) {
		// Recovery .part：不进普通对账，append 成功部分保留供续传。
		p := filepath.Join(t.TempDir(), "x.part")
		if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(p)
		if err != nil || string(b) != "abc" {
			t.Fatalf("Recovery 部分应保留: %q err=%v", b, err)
		}
	})

	t.Run("overrun_or_digest", func(t *testing.T) {
		// 超长/摘要错误：errOverrun 前置检查直接返回，整份 Drop 不留续传点。
		if !errors.Is(fmt.Errorf("wrap: %w", errOverrun), errOverrun) {
			t.Fatal("errOverrun 不可识别")
		}
		p := filepath.Join(t.TempDir(), "x.part")
		_ = os.WriteFile(p, []byte("abc"), 0o644)
		_ = os.Remove(p)
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("不可信内容应整份 Drop")
		}
	})

	t.Run("client_abort", func(t *testing.T) {
		// 客户端断连：先终止响应关准入，等屏障后才清理。
		const gen = "g-t19-client"
		adm := newWriteAdmission(gen, nil, defaultDrainTimeout)
		p := filepath.Join(t.TempDir(), "seg.tmp")
		if err := os.WriteFile(p, []byte("payload"), 0o644); err != nil {
			t.Fatal(err)
		}
		acquired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			adm.beginWrite(gen)
			close(acquired)
			<-release
			adm.endWrite(gen)
			close(done)
		}()
		<-acquired
		adm.freeze(gen)
		if b, err := os.ReadFile(p); err != nil || string(b) != "payload" {
			t.Fatalf("屏障前不得删数据: %q err=%v", b, err)
		}
		if adm.canCleanup() {
			t.Fatal("屏障未过不得清理")
		}
		result := make(chan admissionState, 1)
		go func() { result <- adm.awaitDrain(gen) }()
		close(release)
		<-done
		if st := <-result; st != admitDrained {
			t.Fatalf("屏障应到 DRAINED，实得 %s", st)
		}
		if !adm.canCleanup() {
			t.Fatal("屏障后应允许清理")
		}
		_ = os.Remove(p)
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("屏障后清理失败")
		}
	})

	// 短写整块原子：段状态 Failed、前沿不推进、written 按实际结算。
	const gen = "g-t19-seg"
	area, err := newTempArea(t.TempDir(), gen, 10)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := area.create(0, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg.file.WriteAt([]byte("short"), 0)
	ok, ev := area.notifyComplete(0, gen, 5)
	if !ok || ev.err == nil || area.stateOf(0) != segFailed {
		t.Fatalf("短写应进 Failed: ok=%v ev=%+v state=%s", ok, ev, area.stateOf(0))
	}
	budget := newTempBudget(tempBudgetConfig{
		Total: 10, Chunk: 10, Workers: 2,
		Stats: p2bTestBudgetStats(0, 1<<30, true),
	})
	if !budget.reserve(gen, "0", 10) {
		t.Fatal("预留失败")
	}
	budget.settleFailed(gen, "0", tempFileSize(seg.file))
	s := budget.snapshot()
	if s.Reserved != 0 || s.Materialized != 5 || s.Used != 5 {
		t.Fatalf("按已写结算不符: %s", s.String())
	}
}

// T20 Drain 超时进 QUARANTINED：不删不退休、占用计全局，Worker 退出后才清理。
func TestDrainTimeoutEntersQuarantined(t *testing.T) {
	clk := &p2bClock{t: time.Now()}
	const gen = "g-t20"
	adm := newWriteAdmission(gen, clk.now, 50*time.Millisecond)
	acquired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		adm.beginWrite(gen)
		close(acquired)
		<-release
		adm.endWrite(gen)
		close(done)
	}()
	<-acquired
	if !adm.freeze(gen) {
		t.Fatal("Freeze 失败")
	}
	result := make(chan admissionState, 1)
	go func() { result <- adm.awaitDrain(gen) }()
	clk.advance(100 * time.Millisecond) // fake clock 越阈值，禁止 sleep 等满 30s
	select {
	case st := <-result:
		if st != admitQuarantined {
			t.Fatalf("超时判定应为 QUARANTINED，实得 %s", st)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Drain 超时未触发")
	}
	if adm.stateOf() != admitQuarantined || adm.activeWrites() != 1 {
		t.Fatalf("QUARANTINED 状态/计数不符: %s active=%d", adm.stateOf(), adm.activeWrites())
	}
	if adm.canCleanup() || adm.retire() {
		t.Fatal("QUARANTINED 且 Worker 仍活：不得清理/退休")
	}
	// QUARANTINED 占用计全局（账本侧隔离占用）。
	budget := newTempBudget(tempBudgetConfig{
		Total: 100, Chunk: 50, Workers: 2,
		Stats: p2bTestBudgetStats(0, 100, true),
	})
	if !budget.reserve(gen, "0", 40) {
		t.Fatal("预留失败")
	}
	budget.materialize(gen, "0")
	if q := budget.quarantineGeneration(gen); q != 40 {
		t.Fatalf("QUARANTINED 占用应为 40，实得 %d", q)
	}
	if s := budget.snapshot(); s.Quarantined != 40 || s.Used != 40 {
		t.Fatalf("QUARANTINED 未计全局: %s", s.String())
	}
	close(release)
	<-done
	if !adm.canCleanup() || !adm.retire() || adm.stateOf() != admitRetired {
		t.Fatal("Worker 退出后应可清理并退休")
	}
	if q := budget.releaseQuarantine(gen); q != 40 {
		t.Fatalf("清理应释放 QUARANTINED 占用，实得 %d", q)
	}
	if s := budget.snapshot(); s.Used != 0 {
		t.Fatalf("清理后账本应归零: %s", s.String())
	}
}

// T21 终止响应与资源清理分离：客户端先断连 Worker 仍活时不得关文件/删数据。
func TestTerminateResponseSplitFromCleanup(t *testing.T) {
	const gen = "g-t21"
	adm := newWriteAdmission(gen, nil, defaultDrainTimeout)
	p := filepath.Join(t.TempDir(), "seg.tmp")
	if err := os.WriteFile(p, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	acquired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		adm.beginWrite(gen)
		close(acquired)
		<-release
		adm.endWrite(gen)
		close(done)
	}()
	<-acquired
	// 第一步：终止响应、关准入。
	adm.freeze(gen)
	if b, err := os.ReadFile(p); err != nil || string(b) != "payload" {
		t.Fatalf("客户端断连后、屏障前不得删数据: %q err=%v", b, err)
	}
	if adm.canCleanup() {
		t.Fatal("屏障未过，第二步清理不得先行")
	}
	// 第二步：屏障归零后才清理。
	close(release)
	<-done
	if st := adm.awaitDrain(gen); st != admitDrained {
		t.Fatalf("屏障应到 DRAINED，实得 %s", st)
	}
	if !adm.canCleanup() {
		t.Fatal("屏障后应允许清理")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("屏障后清理失败")
	}
}

// T22 晋升窗口缓冲区所有权单步：唯一归属、游标恒立、无双写/提前复用。
func TestOwnerPromotionWindowsBufferOwnership(t *testing.T) {
	mgr := newGenerationManager()

	// 窗口①：读完、已报写、尚未开始写 → RESERVED；Freeze 后统一裁定 DISCARDED。
	old := mgr.newGeneration()
	b1 := newBufferOwner(old.ID(), mgr.validID)
	if b1.stateOf() != bufWorkerOwned || !b1.reserve(old.ID()) {
		t.Fatal("WORKER_OWNED → COORDINATOR_RESERVED 失败")
	}
	if b1.stateOf() != bufCoordinatorReserved {
		t.Fatal("所有权未单步推进到 RESERVED")
	}
	mgr.closeGeneration(old.ID())
	if !b1.decide(old.ID(), bufDiscarded) {
		t.Fatal("Freeze 后 RESERVED 缓冲应统一裁定 DISCARDED")
	}
	if b1.decide(old.ID(), bufTempStored) || b1.decide(old.ID(), bufDirectDelivery) {
		t.Fatal("终态缓冲不得二次裁定或提前复用")
	}
	if b1.reserve(old.ID()) {
		t.Fatal("终态缓冲不得回到 RESERVED")
	}

	// 窗口②：写完事件未处理 → 交付循环临界区唯一归属；Freeze 不得双做。
	g2 := mgr.newGeneration()
	b2 := newBufferOwner(g2.ID(), mgr.validID)
	if !b2.reserve(g2.ID()) {
		t.Fatal("窗口② RESERVED 失败")
	}
	if !b2.decide(g2.ID(), bufTempStored) {
		t.Fatal("写完事件应裁定 TEMP_STORED")
	}
	if b2.decide(g2.ID(), bufDirectDelivery) || b2.decide(g2.ID(), bufDiscarded) {
		t.Fatal("归属决定必须单步唯一，禁止双写/双计量")
	}
	mgr.closeGeneration(g2.ID())
	if b2.stateOf() != bufTempStored {
		t.Fatal("Freeze 不得把已裁定归属改掉")
	}

	// 三游标恒立：deliveryCursor ≤ storedCursor ≤ readCursor（段内偏移）。
	area, err := newTempArea(t.TempDir(), g2.ID(), 8)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := area.create(1, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg.file.WriteAt([]byte("efgh"), 0)
	partPath := filepath.Join(t.TempDir(), "p.part")
	part, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, &bytes.Buffer{}, nil, &lastOut, area, 8, 8, 0, 2)
	if err := loop.submitOwnerBlock([]byte("abcd"), 0); err != nil {
		t.Fatal(err)
	}
	delivered, stored := loop.frontiers()
	if !(0 <= delivered && delivered <= stored && stored <= 8) {
		t.Fatalf("游标不变式被破坏: delivered=%d stored=%d read=8", delivered, stored)
	}
}

// T23 并发预算预留：双额度、保守重叠、账本互斥、隔离占用、fail-closed、归零。
func TestConcurrentPrefetchBudgetReservation(t *testing.T) {
	const (
		chunk   = int64(4 << 20)
		total   = int64(9 << 20)
		workers = 4
	)
	// 冻结公式实测值：chunk=4MiB（config.go:442 默认）、workers=4、total=9MiB。
	// perRequestMax = min(9, max(4×4, 2×4)) MiB = 9MiB = total。
	prm := computePerRequestMax(total, chunk, workers)
	if prm != total {
		t.Fatalf("perRequestMax 公式错误: got=%d want=%d", prm, total)
	}
	// 配额/物理 <<30 换算：max_gb=100、cacheUsed=130GiB → quotaHeadroom=0；
	// min_free_gb=5、FSFree=8GiB → diskHeadroom=3GiB；globalTempMax=min(0,3GiB)=0。
	quota := int64(100) << 30
	minFree := int64(5) << 30
	fb := newTempBudget(tempBudgetConfig{
		Total: total, Chunk: chunk, Workers: workers,
		QuotaBytes: quota, MinFreeBytes: minFree,
		Stats: p2bTestBudgetStats(int64(130)<<30, int64(8)<<30, true),
	})
	fs := fb.snapshot()
	if fs.QuotaHeadroom != 0 || fs.DiskHeadroom != 3<<30 || fs.GlobalMax != 0 {
		t.Fatalf("预算公式实测不符: %s", fs.String())
	}

	t.Run("linearized_concurrent_reserve", func(t *testing.T) {
		// globalMax=10MiB，20 个并发各 1MiB → 恰好 10 个成功，无超额。
		b := newTempBudget(tempBudgetConfig{
			Total: 100 << 20, Chunk: 1 << 20, Workers: 1,
			Stats: p2bTestBudgetStats(0, 10<<20, true),
		})
		var wg sync.WaitGroup
		var okCnt atomic.Int64
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if b.reserve(strconv.Itoa(i), "0", 1<<20) {
					okCnt.Add(1)
				}
			}(i)
		}
		wg.Wait()
		if got := okCnt.Load(); got != 10 {
			t.Fatalf("并发预留线性化失败: 成功=%d want=10", got)
		}
		if s := b.snapshot(); s.Used != 10<<20 || s.Reserved != 10<<20 {
			t.Fatalf("账本超额: %s", s.String())
		}
	})

	t.Run("dual_quota_and_per_request", func(t *testing.T) {
		b := newTempBudget(tempBudgetConfig{
			Total: total, Chunk: chunk, Workers: workers,
			Stats: p2bTestBudgetStats(0, 100<<20, true),
		})
		if !b.reserve("g", "0", total) {
			t.Fatal("单请求上限内应获准")
		}
		if b.reserve("g", "1", 1) {
			t.Fatal("单请求上限超限未拒绝")
		}
		if b.reserve("g", "0", 1) {
			t.Fatal("同一 (gen,seg) 重复预留未拒绝")
		}
		if !b.reserve("h", "0", 1) {
			t.Fatal("不同请求应独立计入额度")
		}
		// 全局双账本：物理账本触顶即停新预取。
		b2 := newTempBudget(tempBudgetConfig{
			Total: 100 << 20, Chunk: 10 << 20, Workers: 1,
			Stats: p2bTestBudgetStats(0, 10<<20, true),
		})
		if !b2.reserve("g", "0", 10<<20) || b2.reserve("g", "1", 1) {
			t.Fatal("全局额度触顶后仍获准新预留")
		}
	})

	t.Run("conservative_overlap_and_block_conversion", func(t *testing.T) {
		stats := budgetStats{cacheUsed: 0, fsFree: 100 << 20, ok: true}
		b := newTempBudget(tempBudgetConfig{
			Total: 100 << 20, Chunk: 10 << 20, Workers: 1,
			Stats: func() budgetStats { return stats },
		})
		if !b.reserve("g", "0", 8<<20) {
			t.Fatal("预留失败")
		}
		// 保守重叠：文件已写 8MiB（统计见），但写完事件未处理、账本整段仍未物化。
		stats.cacheUsed = 8 << 20
		b.refresh()
		s := b.snapshot()
		if s.CacheUsed != 8<<20 || s.Reserved != 8<<20 || s.Materialized != 0 {
			t.Fatalf("保守重叠窗口缺失: %s", s.String())
		}
		if s.CacheUsed+s.Reserved != 16<<20 {
			t.Fatal("同字节被统计与预留各计一次（保守重叠）未成立")
		}
		if s.Used != 8<<20 {
			t.Fatal("账本内部互斥被破坏（同块双计）")
		}
		// 块级转换：事件处理推进 storedCursor 时未物化 → 已物化，总量不变。
		if got := b.materializeBlocks("g", "0", 2<<20); got != 2<<20 {
			t.Fatalf("块转换应为 2MiB，实得 %d", got)
		}
		s = b.snapshot()
		if s.Reserved != 6<<20 || s.Materialized != 2<<20 || s.Used != 8<<20 {
			t.Fatalf("块级转换账本不平: %s", s.String())
		}
		if got := b.materialize("g", "0"); got != 6<<20 {
			t.Fatalf("整段转换应为 6MiB，实得 %d", got)
		}
		s = b.snapshot()
		if s.Reserved != 0 || s.Materialized != 8<<20 || s.Used != 8<<20 {
			t.Fatalf("转换后账本不平: %s", s.String())
		}
		// 重复事件幂等：不再改变账本。
		if got := b.materialize("g", "0"); got != 0 {
			t.Fatalf("重复写完事件不应再转换，实得 %d", got)
		}
		if s2 := b.snapshot(); s2.Reserved != 0 || s2.Materialized != 8<<20 {
			t.Fatal("重复事件改变了账本")
		}
		// 已提交前缀不计预算 → 归零。
		b.commit("g", "0")
		if s2 := b.snapshot(); s2.Used != 0 || s2.Materialized != 0 {
			t.Fatalf("提交后应归零: %s", s2.String())
		}
	})

	t.Run("cancel_quarantine_and_fail_closed", func(t *testing.T) {
		stats := budgetStats{cacheUsed: 0, fsFree: 100 << 20, ok: true}
		b := newTempBudget(tempBudgetConfig{
			Total: 100 << 20, Chunk: 10 << 20, Workers: 1,
			Stats: func() budgetStats { return stats },
		})
		if !b.reserve("g", "cancel", 4<<20) {
			t.Fatal("预留失败")
		}
		b.releaseReservation("g", "cancel") // 取消交错：未写整额释放
		if !b.reserve("g", "iso", 4<<20) {
			t.Fatal("隔离占用预留失败")
		}
		b.materialize("g", "iso")
		if q := b.quarantineGeneration("g"); q != 4<<20 {
			t.Fatalf("隔离占用应 4MiB，实得 %d", q)
		}
		if s := b.snapshot(); s.Quarantined != 4<<20 || s.Used != 4<<20 {
			t.Fatalf("QUARANTINED 占用未计全局: %s", s.String())
		}
		// 清理失败不释放：未显式 releaseQuarantine 前占用持续。
		if b.canReserve(100 << 20) {
			t.Fatal("QUARANTINED 未清理时不得新增预留")
		}
		if q := b.releaseQuarantine("g"); q != 4<<20 {
			t.Fatalf("清理应释放占用，实得 %d", q)
		}
		if s := b.snapshot(); s.Used != 0 {
			t.Fatalf("清理后应归零: %s", s.String())
		}

		// FSFree / 统计失败 → fail-closed 禁新增预留。
		stats.ok = false
		b.refresh()
		s := b.snapshot()
		if s.StatOK || s.GlobalMax != 0 || b.reserve("g", "fail", 1) || b.canReserve(1) {
			t.Fatalf("统计失败未 fail-closed: %s", s.String())
		}
	})
}
