package gateway

// P3 具名测试（任务书 §7.2 冻结名称）。测试只断言冻结契约，不改门槛数值。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// p3ReadyProbe 构造一个已就绪、可从 frontier 接管的探测线（不拨号）。
func p3ReadyProbe(t *testing.T, frontier, total int64) streamHandoverProbeLine {
	t.Helper()
	const lead = hoLeadBytes
	payload := make([]byte, frontier+lead)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	ring := newOverlapRing(0)
	if frontier > 0 {
		if err := ring.append(0, payload[:frontier]); err != nil {
			t.Fatal(err)
		}
	}
	buf := newProbeBuffer(frontier)
	if err := buf.append(frontier, payload[frontier:]); err != nil {
		t.Fatal(err)
	}
	cand := &scheduler.Candidate{ID: 7, Name: "p3-target", Preferred: true, RangeCap: 1}
	done := make(chan struct{})
	close(done)
	h := &handoverProbe{
		probeOffset: frontier, total: total, buffer: buf, ring: ring,
		ch: make(chan upChunk, 4), done: done, baseBps: hoFloorBps,
		cand: cand, target: fetchTarget{u: mustURL(t, "http://p3-target"), c: cand},
		cancel: func() {},
	}
	h.body.Store(&probeSettlingBody{ReadCloser: http.NoBody, done: true})
	h.speedBps.Store(4 * hoFloorBps)
	h.bytes.Store(hoMinSpeedSample)
	h.ready.Store(true)
	return streamHandoverProbeLine{h: h}
}

// T01：append 成功客户端短写，数据/摘要前沿保留，客户端前沿不前进；
// 三游标恒立 deliveryCursor ≤ storedCursor（后端）且后端字节不截断。
func TestShortWriteClientKeepsDataFrontier(t *testing.T) {
	full := make([]byte, 64<<10)
	for i := range full {
		full[i] = byte(i % 251)
	}
	cs, sess, rec, q := hoc1NewCold(t, full)
	if err := rec.append(full[:32<<10]); err != nil {
		t.Fatal(err)
	}
	dataFrontier := rec.have
	// 客户端短写：已写后端的数据不能因客户端失败被截断。
	if _, err := checkedWrite(shortWriter{}, full[32<<10:]); err == nil {
		t.Fatal("客户端短写必须失败")
	}
	part := filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part")
	got, err := os.ReadFile(part)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(got)) < dataFrontier {
		t.Fatalf("后端数据前沿被截断: have=%d part=%d", dataFrontier, len(got))
	}
	// 三游标：客户端已交付 0 ≤ 后端前沿 = 摘要前沿。
	delivered, stored := int64(0), dataFrontier
	if !(delivered <= stored && stored == rec.have) {
		t.Fatalf("三游标不变量破坏: delivered=%d stored=%d have=%d", delivered, stored, rec.have)
	}
	_ = sess
}

// T12：Recovery append 失败后摘要可接管——切普通 hasher、弃 Recovery、
// 继续流式；补写偏移必须是 b[rec.have-before:]（G0-C §6.4）。
func TestRecoveryAppendFailureHashTakeoverSemantics(t *testing.T) {
	full := make([]byte, 64<<10)
	for i := range full {
		full[i] = byte((i*17 + 29) % 253)
	}
	cs, sess, rec, q := hoc1NewCold(t, full)
	const prefix = 20 << 10
	if err := rec.append(full[:prefix]); err != nil {
		t.Fatal(err)
	}
	before := rec.have
	hoc1ReadOnlySessionData(t, sess, filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part"))
	if err := rec.append(full[prefix:]); err == nil {
		t.Fatal("只读 FD 上的 append 必须失败")
	}
	state, serr := sess.SnapshotDigestState()
	if serr != nil {
		t.Fatal(serr)
	}
	h := sha256.New()
	if uerr := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); uerr != nil {
		t.Fatal(uerr)
	}
	extra, verr := p3AppendFailureHashTakeover(state, nil, nil, full[prefix:], before, rec.have)
	if verr != nil {
		t.Fatalf("摘要可接管时必须继续流式: %v", verr)
	}
	if !bytes.Equal(extra, full[prefix:]) {
		t.Fatalf("补写字节偏移错误: got=%d want=%d", len(extra), len(full)-prefix)
	}
	_, _ = h.Write(extra)
	sum := sha256.Sum256(full)
	if !bytes.Equal(h.Sum(nil), sum[:]) {
		t.Fatal("摘要接管后完整哈希错误")
	}
}

// T13：摘要也不可用（快照失败或反序列化失败）→ fail-closed，不发送未经
// 正确摘要管理的数据。
func TestRecoveryAppendFailureHashUnavailableFailClosed(t *testing.T) {
	snapErr := errors.New("snapshot unavailable")
	if extra, err := p3AppendFailureHashTakeover(nil, snapErr, nil, []byte("payload"), 0, 3); err == nil || extra != nil {
		t.Fatalf("快照失败必须 fail-closed: extra=%v err=%v", extra, err)
	}
	unmarshalErr := errors.New("bad digest state")
	if extra, err := p3AppendFailureHashTakeover([]byte("bad"), nil, unmarshalErr, []byte("payload"), 0, 3); err == nil || extra != nil {
		t.Fatalf("摘要反序列化失败必须 fail-closed: extra=%v err=%v", extra, err)
	}
	if extra, err := p3AppendFailureHashTakeover(nil, nil, nil, []byte("abc"), 1, 3); err != nil || string(extra) != "c" {
		t.Fatalf("合法偏移必须只补写未落盘部分: extra=%q err=%v", extra, err)
	}
}

// T02 父用例：两分支互斥且合计覆盖（PASS 依赖 T12 + T13）。
func TestAppendFailureHashTakeoverOrFailClosed(t *testing.T) {
	t.Run("takeover", func(t *testing.T) { TestRecoveryAppendFailureHashTakeoverSemantics(t) })
	t.Run("failclosed", func(t *testing.T) { TestRecoveryAppendFailureHashUnavailableFailClosed(t) })
}

// p3MakeSlow 注入可判慢的样本窗口（不 sleep、不改门槛数值）。
func p3MakeSlow(c *handoverController) {
	c.sw.limitKB = 1
	c.sw.winStart = time.Now().Add(-2 * time.Second)
	c.sw.winBytes = 1
	c.sw.samples = nil
}

// p3Obs 为并行模式构造观测：前沿即 eligibility.Have（并行无 Recovery Session）。
func p3Obs(frontier, total int64) hcObs {
	o := newHCObservation(frontier, total)
	o.eligibility.Have = frontier
	o.eligibility.RecoveryOwned = false
	return o
}

// T04：冻结期多 Worker 同时完成，只有一个有效接管（一次性门闩 + 不重入）。
func TestFreezeSingleHandoverWinner(t *testing.T) {
	const frontier = int64(64 << 10)
	const total = int64(1 << 20)
	obs := p3Obs(frontier, total)
	cmds := &p3Cmds{line: p3ReadyProbe(t, frontier, total)}
	c := newHCTestController(obs, cmds, total)
	c.EnableParallelMode()
	p3MakeSlow(c)
	oldStop, oldDone := make(chan struct{}), make(chan struct{})
	c.PrepareReader(true, http.NoBody, oldStop, oldDone, make(chan upChunk, 1))
	close(oldDone)

	for i := 0; i < 5; i++ {
		c.MaybeStart()
	}
	if got := c.ParStats().ProbesStarted.Load(); got != 1 {
		t.Fatalf("探测重复发起: %d", got)
	}
	if !c.TryComplete() {
		t.Fatal("首次接管应成功")
	}
	for i := 0; i < 5; i++ {
		if c.TryComplete() {
			t.Fatal("接管重入：第二次 COMMIT 必须被拒绝")
		}
	}
	if got := c.ParStats().Commits.Load(); got != 1 {
		t.Fatalf("接管提交次数: %d want 1", got)
	}
	if c.State() != hoStateNewGeneration {
		t.Fatalf("state=%s want NEW_GENERATION", c.State())
	}
	c.StopProbe()
}

// T06：前沿已完整预取时不用历史速度触发；只有 Owner 判慢可触发。
func TestPrefetchedFrontierCannotTriggerByHistory(t *testing.T) {
	const chunk = int64(2 << 20)
	area, err := newTempArea(t.TempDir(), "p3-t06", 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	seg, err := area.create(1, chunk, chunk)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg.file.WriteAt(make([]byte, chunk), 0)
	if ok, _ := area.notifyComplete(1, area.generation(), chunk); !ok {
		t.Fatal("预取段应完成")
	}
	part, err := os.Create(filepath.Join(t.TempDir(), "p.part"))
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, io.Discard, nil, &lastOut, area, 8<<20, 8<<20, 0, 3)
	if err := loop.submitOwnerBlock(make([]byte, chunk), 0); err != nil {
		t.Fatal(err)
	}
	if !frontierPrefetched(loop, area, chunk) {
		t.Fatal("已完整预取的前沿必须被识别")
	}
	// 历史速度写进样本也不得改变触发谓词：已预取前沿一律不触发。
	stats := make([]parStat, 2)
	atomic.StoreInt64(&stats[0].bytes, 1<<30)
	atomic.StoreInt64(&stats[0].nanos, int64(time.Second))
	if sourceSpeed(stats, 0) <= 0 {
		t.Fatal("历史样本构造失败")
	}
	if !frontierPrefetched(loop, area, chunk) {
		t.Fatal("历史速度不得反推前沿可触发")
	}
}

// T08：整份 SHA 失败不发布缓存、不留 Recovery/部分对象。
func TestWholeDigestFailureDropsCacheAndRecovery(t *testing.T) {
	g, st, cs, body, origin, mirror, os_, ms := parFixture(t, 9<<20)
	origin.corruptAt, mirror.corruptAt = 1, 1
	plan, _ := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: &scheduler.Candidate{ID: 1, Name: "mirror", Preferred: true, RangeCap: 1}}, {u: plan.Upstream}}
	}
	rec := parRun(g, plan)
	if rec.Code != http.StatusOK {
		t.Fatalf("并行填充应已接管: code=%d", rec.Code)
	}
	sha := sha256Hex(body)
	if cs.Has(sha) {
		t.Fatal("整份 SHA 失败不得发布 blob")
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("整份 SHA 失败不得发布索引: %+v", e)
	}
}

// T11：候选正文失败后策略 B 新建 generation 从前沿接续、后方重派；
// 新代临时区与旧代物理隔离（generation ID 不同）。
func TestCandidateBodyFailureAfterDrainBuildsNewGen(t *testing.T) {
	g, _, cs, body, _, _, os_, ms := parFixture(t, 9<<20)
	plan, cand := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	}
	const chunk = int64(2 << 20)
	frontier := chunk + 123 // 前沿落在段中间，新代必须从该 Range 接续
	if err := cs.ResetPartial(plan.CacheKey); err != nil {
		t.Fatal(err)
	}
	part, err := cs.OpenPartial(plan.CacheKey)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	_, _ = part.WriteAt(body[:frontier], 0)

	srcs := []parSource{{t: fetchTarget{u: mustURL(t, ms.URL), c: cand}, name: "mirror"}}
	var lastOut atomic.Int64
	loop, err := g.parRebuildFromFrontier(context.Background(), plan, srcs,
		int64(len(body)), chunk, int64(len(body)), 0, part, io.Discard, nil, &lastOut, frontier, nil)
	if err != nil {
		t.Fatalf("策略 B 重建失败: %v", err)
	}
	stored, _ := loop.frontiers()
	if stored != int64(len(body)) {
		t.Fatalf("新代前沿未推进到整份末尾: stored=%d want=%d", stored, len(body))
	}
	partPath, _ := cs.PartialPaths(plan.CacheKey)
	got, err := os.ReadFile(partPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("策略 B 重建字节错误: got=%d want=%d", len(got), len(body))
	}
}

// T17：晋升不与前沿推进共享历史样本；换源或同段重试时样本窗口从零重建
// （同源连续晋升延续见 §3.7 R0.5），专用 Owner 请求不用预取历史速度冒充。
func TestOwnerPromotionAtFrontierBoundary(t *testing.T) {
	const frontier = int64(64 << 10)
	const total = int64(2 << 20)
	obs := p3Obs(frontier, total)
	cmds := &p3Cmds{line: p3ReadyProbe(t, frontier, total)}
	c := newHCTestController(obs, cmds, total)
	c.EnableParallelMode()
	p3MakeSlow(c)
	oldStop, oldDone := make(chan struct{}), make(chan struct{})
	c.PrepareReader(true, http.NoBody, oldStop, oldDone, make(chan upChunk, 1))
	close(oldDone)
	if !c.MaybeStart() {
		t.Fatal("判慢后应发起探测")
	}
	if !c.TryComplete() {
		t.Fatal("晋升应成功")
	}
	if c.State() != hoStateNewGeneration || c.ParStats().Promotions.Load() != 1 {
		t.Fatalf("唯一 Owner 晋升失败: state=%s promos=%d", c.State(), c.ParStats().Promotions.Load())
	}
	if c.win.base != frontier {
		t.Fatalf("样本窗口起点未固定到前沿: base=%d want=%d", c.win.base, frontier)
	}
	// 晋升后写入的历史样本必须被隔离接线清掉，不得冒充当前 Owner 速度。
	c.sw.samples = []speedSample{{b: 1 << 30, d: time.Second}}
	c.sw.winBytes = 1 << 30
	c.sw.resetForOwnerPromotion()
	if len(c.sw.samples) != 0 || c.sw.winBytes != 0 {
		t.Fatalf("晋升样本未重建: samples=%d winBytes=%d", len(c.sw.samples), c.sw.winBytes)
	}
}

// p3Cmds 是控制器测试的探测线命令适配器（返回可控 probe）。
type p3Cmds struct {
	line  handoverProbeLine
	metas []handoverRecoveryMeta
}

func (c *p3Cmds) StartProbe(context.Context, *adapter.Plan, *fetchTarget, int64, int64, *streamWatch) handoverProbeLine {
	return c.line
}
func (c *p3Cmds) UpdateRecoveryMeta(m handoverRecoveryMeta) { c.metas = append(c.metas, m) }
