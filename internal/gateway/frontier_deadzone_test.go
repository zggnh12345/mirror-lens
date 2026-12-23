package gateway

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

func mkTarget(id int64, name string) *fetchTarget {
	u, _ := url.Parse("http://" + name)
	return &fetchTarget{u: u, c: &scheduler.Candidate{ID: id, Name: name}}
}

// 与 internal/config/config.go:442,453-454 当前默认一致（WatchSec=10、WatchMBps=3、ChunkMB=4）。
func newDeadzoneFixture(t *testing.T, segments int) (*parallelFrontier, *deliveryLoop, *handoverController) {
	t.Helper()
	const chunk = int64(4 << 20)
	total := int64(segments) * chunk
	obs := hcObs{
		sent:        chunk,
		eligibility: handoverEligibility{BlobIntegrity: true, RecoveryHealthy: true, Have: chunk, Cacheable: true},
		recovery:    handoverRecoveryView{Present: true, Healthy: true, Have: chunk},
	}
	c := newHCTestController(obs, &hcCmds{}, total)
	c.EnableParallelMode()
	c.plan = &adapter.Plan{ResourceKind: adapter.ResourceBlob}
	c.sw = newStreamWatch(ParOptions{WatchWindow: 10 * time.Second, WatchMBps: 3, SwitchMinFileMiB: 8})
	c.win = &sampleWindow{at: time.Now()}
	part, err := os.CreateTemp(t.TempDir(), "part")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = part.Close() })
	loop := &deliveryLoop{part: part, total: total, segments: segments}
	f := &parallelFrontier{ctrl: c, loop: loop, chunk: chunk, slots: make([]frontierSlot, segments), ctx: context.Background()}
	loop.front = f
	return f, loop, c
}

// driveOwnerSegment 经生产 submit 路径写入一整段 4MiB Owner 直供字节。
func driveOwnerSegment(t *testing.T, f *parallelFrontier, seg int) {
	t.Helper()
	blk := make([]byte, deliveryBlockSize)
	off := int64(seg) * f.chunk
	for off < int64(seg+1)*f.chunk {
		if err := f.submit(blk, off, true); err != nil {
			t.Fatalf("submit off=%d: %v", off, err)
		}
		off += int64(len(blk))
	}
}

// 同源连续跨段：窗口跨晋升延续，3×4MiB / 12s 应判慢（R0.5 §3.7）。
// 若每段晋升都重建窗口（R0.4 旧语义），窗口攒不满 10s，此测试必红。
func TestFrontierSameSourceCrossSegmentSlow(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 3)
	f.slots[0] = frontierSlot{target: mkTarget(1, "mirror-a"), since: time.Now().Add(-4 * time.Second)}
	for i := 1; i < 3; i++ {
		// 预取 worker 的 attempt() 在晋升前登记目标；晋升时刻由 promote 写 since。
		f.slots[i] = frontierSlot{target: mkTarget(1, "mirror-a")}
	}
	for seg := 0; seg < 3; seg++ {
		if seg > 0 {
			// 模拟上一段已消耗 4s（不 sleep）：延续分支不清 winStart，回拨只对
			// 延续语义生效；重建分支会把 winStart 重置回晋升时刻。
			c.sw.winStart = c.sw.winStart.Add(-4 * time.Second)
		}
		driveOwnerSegment(t, f, seg)
	}
	c.sw.tick()
	b, d := c.sw.windowStats()
	if b < 8<<20 || d < 10*time.Second {
		t.Fatalf("同源跨段窗口未同时累积字节与时长: bytes=%d dur=%v samples=%d", b, d, len(c.sw.samples))
	}
	if !c.sw.slowMeasured() {
		t.Fatalf("同源跨段未判慢: bytes=%d dur=%v samples=%d", b, d, len(c.sw.samples))
	}
}

// 换源：晋升到不同测量源后窗口必须从零重建，旧样本清空、不得判慢。
func TestFrontierOwnerSourceChangeResetsWindow(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 4)
	f.slots[0] = frontierSlot{target: mkTarget(1, "mirror-a"), since: time.Now().Add(-4 * time.Second)}
	for i := 1; i < 3; i++ {
		f.slots[i] = frontierSlot{target: mkTarget(1, "mirror-a")}
	}
	f.slots[3] = frontierSlot{target: mkTarget(2, "mirror-b")}
	for seg := 0; seg < 3; seg++ {
		if seg > 0 {
			c.sw.winStart = c.sw.winStart.Add(-4 * time.Second)
		}
		driveOwnerSegment(t, f, seg)
	}
	if !c.sw.slowMeasured() {
		t.Fatal("前置：同源 3 段应已判慢")
	}
	c.sw.winStart = c.sw.winStart.Add(-4 * time.Second)
	driveOwnerSegment(t, f, 3)
	if c.sw.slowMeasured() {
		t.Fatal("换源后窗口必须从零重建，不得沿用旧源样本判慢")
	}
	if len(c.sw.samples) != 0 {
		t.Fatalf("换源后旧样本未清空: samples=%d", len(c.sw.samples))
	}
}

// 同段重试：当前 Owner 段同源重试自该时刻从零重建窗口。
func TestFrontierOwnerRetrySameSourceResetsWindow(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 2)
	f.slots[0] = frontierSlot{target: mkTarget(1, "mirror-a"), since: time.Now().Add(-12 * time.Second)}
	f.slots[1] = frontierSlot{target: mkTarget(1, "mirror-a")}
	blk := make([]byte, deliveryBlockSize)
	for off := int64(0); off < f.chunk/2; off += int64(len(blk)) {
		if err := f.submit(blk, off, true); err != nil {
			t.Fatalf("submit off=%d: %v", off, err)
		}
	}
	if !c.sw.slowMeasured() {
		b, d := c.sw.windowStats()
		t.Fatalf("前置：窗口未判慢 bytes=%d dur=%v", b, d)
	}
	w := &frontierWriter{f: f, id: 0, ack: make(chan struct{}, 1)}
	w.attempt(fetchTarget{u: mkTarget(1, "mirror-a").u, c: &scheduler.Candidate{ID: 1, Name: "mirror-a"}})
	f.snapshot()
	if len(c.sw.samples) != 0 || c.sw.winBytes != 0 || c.sw.slowMeasured() {
		t.Fatalf("同段重试后窗口未从零重建: samples=%d winBytes=%d slow=%v", len(c.sw.samples), c.sw.winBytes, c.sw.slowMeasured())
	}
	if d := time.Since(c.sw.winStart); d > time.Second {
		t.Fatalf("重试后 winStart 未刷新: %v", d)
	}
}

// 官方直连（c==nil）为同一测量源，跨段延续；URL 不参与判等。
func TestFrontierOfficialSourceCrossSegmentSlow(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 3)
	u0, _ := url.Parse("http://official")
	u1, _ := url.Parse("http://official-alt")
	f.slots[0] = frontierSlot{target: &fetchTarget{u: u0}, since: time.Now().Add(-4 * time.Second)}
	f.slots[1] = frontierSlot{target: &fetchTarget{u: u0}}
	f.slots[2] = frontierSlot{target: &fetchTarget{u: u1}}
	for seg := 0; seg < 3; seg++ {
		if seg > 0 {
			c.sw.winStart = c.sw.winStart.Add(-4 * time.Second)
		}
		driveOwnerSegment(t, f, seg)
	}
	c.sw.tick()
	if !c.sw.slowMeasured() {
		b, d := c.sw.windowStats()
		t.Fatalf("官方源连续跨段未累积判慢: bytes=%d dur=%v", b, d)
	}
}

// 已完整预取的前沿段：不判慢，交付期间窗口暂停（字节/时长清零，samples 保留）。
func TestFrontierPrefetchedFrontierWindowPaused(t *testing.T) {
	f, _, c := newDeadzoneFixture(t, 2)
	src := mkTarget(1, "mirror-a")
	f.slots[0] = frontierSlot{target: src, since: time.Now().Add(-12 * time.Second), stored: f.chunk}
	f.sampled = src // snapshot 不重置，直接进入已完整预取分支
	c.sw.samples = []speedSample{{b: 4 << 20, d: 4 * time.Second}}
	c.sw.winBytes = 8 << 20
	c.sw.blocked = 0
	c.sw.winStart = time.Now().Add(-12 * time.Second)
	if !c.sw.slowMeasured() {
		t.Fatal("前置：窗口应判慢")
	}
	if f.evaluate() {
		t.Fatal("已完整预取的前沿段不得发起接管")
	}
	if c.sw.slowMeasured() {
		t.Fatal("已完整预取段交付期间窗口应暂停（不计字节与时长）")
	}
	if len(c.sw.samples) != 1 {
		t.Fatalf("已预取段不应清空历史 samples: %d", len(c.sw.samples))
	}
	if c.sw.winBytes != 0 || c.sw.blocked != 0 {
		t.Fatalf("已预取段窗口字节/阻塞未清零: winBytes=%d blocked=%v", c.sw.winBytes, c.sw.blocked)
	}
	if d := time.Since(c.sw.winStart); d > time.Second {
		t.Fatalf("已预取段 winStart 未刷新: %v", d)
	}
}

// 测量源身份判等键（R0.5 §3.7）：候选按非零 ID；官方直连单一源；ID 0 候选不延续。
func TestFrontierMeasurementSourceIdentity(t *testing.T) {
	off1 := &fetchTarget{u: &url.URL{Host: "official-a"}}
	off2 := &fetchTarget{u: &url.URL{Host: "official-b"}}
	if !sameMeasurementSource(off1, off2) {
		t.Fatal("官方直连应为同一测量源（URL 不参与判等）")
	}
	if sameMeasurementSource(off1, mkTarget(1, "a")) {
		t.Fatal("官方源与候选源不得同源")
	}
	if !sameMeasurementSource(mkTarget(1, "a"), mkTarget(1, "b")) {
		t.Fatal("同候选 ID 不同 URL 视为同一测量源")
	}
	if sameMeasurementSource(mkTarget(1, "a"), mkTarget(2, "a")) {
		t.Fatal("不同候选 ID 不得同源")
	}
	if sameMeasurementSource(mkTarget(0, "off-a"), mkTarget(0, "off-b")) {
		t.Fatal("ID 0 候选不得视为同源")
	}
	if sameMeasurementSource(mkTarget(0, "off-a"), mkTarget(0, "off-a")) {
		t.Fatal("ID 0 候选连自身也不延续（每次晋升重建）")
	}
}
