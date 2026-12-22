package gateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// p2aStallSrv 在第 0 段发出 stallAfter 字节后挂起正文，用来证明客户端
// 在整网络段完成前已经收到连续字节（T18），且交付循环没有缓冲整段。
type p2aStallSrv struct {
	body       []byte
	stallAfter int64
	stalled    chan struct{}
	release    chan struct{}
	once       sync.Once
}

func (s *p2aStallSrv) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var from, to int64
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if to >= int64(len(s.body)) {
		to = int64(len(s.body)) - 1
	}
	chunk := append([]byte(nil), s.body[from:to+1]...)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(s.body)))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(chunk)))
	w.WriteHeader(http.StatusPartialContent)
	// 1 字节预检不挂起；只对第 0 段真实正文挂起。
	if from == 0 && int64(len(chunk)) > s.stallAfter && s.stallAfter > 0 {
		if _, err := w.Write(chunk[:s.stallAfter]); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		s.once.Do(func() { close(s.stalled) })
		select {
		case <-s.release:
		case <-r.Context().Done():
			return
		}
		if _, err := w.Write(chunk[s.stallAfter:]); err != nil {
			return
		}
		return
	}
	_, _ = w.Write(chunk)
}

// p2aStreamRecorder 实时截获每次客户端 Write，避免 httptest.ResponseRecorder
// 缓冲到请求结束才可见，从而可以观测首字节时刻。
type p2aStreamRecorder struct {
	header http.Header
	chunks chan []byte
	mu     sync.Mutex
	total  int64
	code   int
}

func newP2AStreamRecorder() *p2aStreamRecorder {
	return &p2aStreamRecorder{header: http.Header{}, chunks: make(chan []byte, 4096)}
}

func (r *p2aStreamRecorder) Header() http.Header { return r.header }
func (r *p2aStreamRecorder) WriteHeader(code int) {
	r.mu.Lock()
	r.code = code
	r.mu.Unlock()
}
func (r *p2aStreamRecorder) Write(p []byte) (int, error) {
	cp := append([]byte(nil), p...)
	r.mu.Lock()
	r.total += int64(len(cp))
	r.mu.Unlock()
	r.chunks <- cp
	return len(p), nil
}
func (r *p2aStreamRecorder) Flush() {}

func (r *p2aStreamRecorder) totalBytes() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

func (r *p2aStreamRecorder) collect() []byte {
	var out []byte
	for {
		select {
		case c := <-r.chunks:
			out = append(out, c...)
		default:
			return out
		}
	}
}

// T18：第 0 段整网络段未完成时客户端已收到首批连续数据，无越序/重复/SHA 错。
func TestFrontierStreamsBeforeWholeSegmentComplete(t *testing.T) {
	const size = 9 << 20
	const stallAfter = 128 << 10
	g, st, cs, body, _, _, os_, _ := parFixture(t, size)
	g.par.TailVerify = true
	plan, cand := parPlan(t, os_, body)

	stall := &p2aStallSrv{
		body:       body,
		stallAfter: stallAfter,
		stalled:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	ms := httptest.NewServer(stall)
	t.Cleanup(ms.Close)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	}

	rec := newP2AStreamRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://gw/v2/library/x/blobs/sha256:abc", nil)
	done := make(chan bool, 1)
	go func() { done <- g.tryParallel(rec, req, plan) }()

	select {
	case <-stall.stalled:
	case <-time.After(10 * time.Second):
		t.Fatal("第 0 段未在预期时间内挂起，无法验证 T18")
	}
	// 等待第一批交付块；此刻上游第 0 段仍被挂起（未整段完成）。
	var first []byte
	select {
	case first = <-rec.chunks:
	case <-time.After(10 * time.Second):
		t.Fatal("第 0 段未完成时客户端没有收到任何字节（T18 失败）")
	}
	if len(first) == 0 || !bytes.Equal(first, body[:len(first)]) {
		t.Fatalf("首批交付字节与正文前缀不符: len=%d", len(first))
	}
	if int64(len(first)) >= stallAfter {
		t.Fatalf("首字节发生在整段缓冲之后: got=%d stallAfter=%d", len(first), stallAfter)
	}
	close(stall.release)

	select {
	case ok := <-done:
		if !ok {
			t.Fatal("tryParallel 应接管请求")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("交付循环超时")
	}
	got := append(append([]byte(nil), first...), rec.collect()...)
	if !bytes.Equal(got, body) {
		t.Fatalf("完整响应与正文不符: got=%d want=%d", len(got), len(body))
	}
	e, _ := st.CacheGet(plan.CacheKey)
	if e == nil || e.SHA256 != plan.ExpectSHA {
		t.Fatal("整份 SHA 通过后应发布缓存索引")
	}
	partPath, _ := cs.PartialPaths(plan.CacheKey)
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("发布后 .part 应已清理: %v", err)
	}
	tempRoot := filepath.Join(cs.Root(), parallelTempDirName, p2aGenerationID)
	if _, err := os.Stat(tempRoot); !os.IsNotExist(err) {
		t.Fatalf("临时区应已清理: %v", err)
	}

	// §3.11：tailHold 子断言挂 T18 入口。
	t.Run("TailHoldDelaysLastBytesUntilVerify", func(t *testing.T) {
		runTailHoldDelaysLastBytesUntilVerify(t)
	})
}

func runTailHoldDelaysLastBytesUntilVerify(t *testing.T) {
	t.Helper()
	const size = 9 << 20
	hold := tailHold(size)
	if hold <= 0 {
		t.Fatalf("tailHold(%d) 应 > 0", size)
	}

	// 成功路径：校验通过才放行尾部，客户端拿到完整正文与已验证缓存。
	g, st, _, body, origin, mirror, os_, ms := parFixture(t, size)
	g.par.TailVerify = true
	plan, cand := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	}
	rec := parRun(g, plan)
	if !bytes.Equal(rec.Body.Bytes(), body) {
		t.Fatalf("校验通过后应发完整正文: got=%d want=%d", rec.Body.Len(), len(body))
	}
	if e, _ := st.CacheGet(plan.CacheKey); e == nil || e.Verify != store.VerifyVerified {
		t.Fatal("校验通过后应发布已验证缓存条目")
	}
	_ = origin
	_ = mirror

	// 失败路径：破坏点落在 tailHold 覆盖的尾部，客户端只收到 ≤ total-hold 的短响应，不发布。
	g2, st2, cs2, body2, origin2, mirror2, os2, ms2 := parFixture(t, size)
	g2.par.TailVerify = true
	bad := int64(len(body2)) - hold/2
	origin2.corruptAt = bad
	mirror2.corruptAt = bad
	plan2, cand2 := parPlan(t, os2, body2)
	g2.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms2.URL), c: cand2}, {u: plan2.Upstream}}
	}
	rec2 := parRun(g2, plan2)
	limit := int64(len(body2)) - hold
	if int64(rec2.Body.Len()) > limit {
		t.Fatalf("校验失败前越过了 flushUntil: got=%d limit=%d", rec2.Body.Len(), limit)
	}
	if !bytes.Equal(body2[:rec2.Body.Len()], rec2.Body.Bytes()) {
		t.Fatal("短响应前缀与正文不一致")
	}
	if e, _ := st2.CacheGet(plan2.CacheKey); e != nil {
		t.Fatal("校验失败的内容不得发布")
	}
	tempRoot := filepath.Join(cs2.Root(), parallelTempDirName, p2aGenerationID)
	if _, err := os.Stat(tempRoot); !os.IsNotExist(err) {
		t.Fatalf("失败路径临时区应清理: %v", err)
	}
}

// 独立具名入口（挂 T18 子断言），便于 G5 按名逐项 -v 执行。
func TestTailHoldDelaysLastBytesUntilVerify(t *testing.T) {
	runTailHoldDelaysLastBytesUntilVerify(t)
}

// 内部落盘等价性：同 fixture 下最终 .part 字节布局、整份 SHA、发布条目
// 与改动前直写语义（段 i 落 [i*chunk, (i+1)*chunk)）逐字节一致。
func TestP2AInternalDiskEquivalence(t *testing.T) {
	const size = 9 << 20
	const chunk = 2 << 20
	g, st, cs, body, _, _, os_, ms := parFixture(t, size)
	g.par.TailVerify = true
	plan, cand := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	}
	rec := parRun(g, plan)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
		t.Fatalf("响应不一致: code=%d got=%d", rec.Code, rec.Body.Len())
	}
	// 旧路径期望布局：第 0 段 WriteAt(0..firstLen)，其余段 NewOffsetWriter(part, i*chunk)。
	wantPart := make([]byte, len(body))
	n := int((int64(len(body)) + chunk - 1) / chunk)
	for i := 0; i < n; i++ {
		off := int64(i) * chunk
		end := off + chunk
		if end > int64(len(body)) {
			end = int64(len(body))
		}
		copy(wantPart[off:end], body[off:end])
	}
	sum := sha256.Sum256(wantPart)
	if hex.EncodeToString(sum[:]) != plan.ExpectSHA {
		t.Fatal("fixture 正文 SHA 与 Plan 不符")
	}
	pub := cs.BlobPath(plan.ExpectSHA)
	pubBytes, err := os.ReadFile(pub)
	if err != nil {
		t.Fatalf("读取发布 blob 失败: %v", err)
	}
	if !bytes.Equal(pubBytes, wantPart) {
		t.Fatalf("发布内容与设计布局不一致: got=%d want=%d", len(pubBytes), len(wantPart))
	}
	e, err := st.CacheGet(plan.CacheKey)
	if err != nil || e == nil || e.SHA256 != plan.ExpectSHA || e.Size != int64(len(body)) || e.Verify != store.VerifyVerified {
		t.Fatalf("缓存索引与旧语义不一致: entry=%+v err=%v", e, err)
	}
	partPath, _ := cs.PartialPaths(plan.CacheKey)
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf(".part 发布后应移除: %v", err)
	}
}

// 段乱序完成按序交付 + (segmentID, generationID) 幂等完成通知 + Discarded 不可复活。
func TestP2AOrderedDeliveryOutOfOrderCompletion(t *testing.T) {
	dir := t.TempDir()
	total := int64(7)
	area, err := newTempArea(dir, p2aGenerationID, total)
	if err != nil {
		t.Fatal(err)
	}
	segs := []struct {
		id  int
		off int64
		len int64
	}{
		{1, 1, 2}, {2, 3, 2}, {3, 5, 2},
	}
	for _, s := range segs {
		seg, err := area.create(s.id, s.off, s.len)
		if err != nil {
			t.Fatal(err)
		}
		data := []byte("abcdefg")[s.off : s.off+s.len]
		if _, err := seg.file.WriteAt(data, 0); err != nil {
			t.Fatal(err)
		}
	}
	partPath := filepath.Join(dir, "test.part")
	part, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var out bytes.Buffer
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, &out, nil, &lastOut, area, total, total, 0, 4)
	// 第 0 字节由 Owner 块提交，后续三段乱序完成。
	if err := loop.submitOwnerBlock([]byte("a"), 0); err != nil {
		t.Fatal(err)
	}

	// 乱序通知：3 → 1 → 重复 1 → 2，交付顺序必须恒为 1,2,3。
	for _, id := range []int{3, 1, 1, 2} {
		if ok, ev := area.notifyComplete(id, area.generation(), 2); ok {
			loop.notify(ev)
		}
	}
	if err := loop.deliverInOrder(); err != nil {
		t.Fatalf("按序交付失败: %v", err)
	}
	partBytes, _ := os.ReadFile(partPath)
	if string(partBytes) != "abcdefg" || out.String() != "abcdefg" {
		t.Fatalf("落盘/交付字节不符: part=%q out=%q", partBytes, out.String())
	}
	if loop.committedSegments() != 3 {
		t.Fatalf("提交次数应为 3，实得 %d", loop.committedSegments())
	}
	for _, s := range segs {
		if area.stateOf(s.id) != segCommitted {
			t.Fatalf("段 %d 应为 Committed，实得 %s", s.id, area.stateOf(s.id))
		}
	}
	// Discarded 不可由迟到完成通知复活。
	area.discard(2, area.generation())
	if ok, _ := area.notifyComplete(2, area.generation(), 2); ok || area.eligible(2) {
		t.Fatal("Discarded 段不得被迟到完成通知推回 Eligible")
	}
}

// 交付循环层直接验证 tailHold / flushUntil：校验前至多交付至 flushUntil。
func TestP2ADeliveryLoopFlushUntil(t *testing.T) {
	dir := t.TempDir()
	total := int64(1024)
	hold := tailHold(total)
	flushUntil := total - hold
	area, err := newTempArea(dir, p2aGenerationID, total)
	if err != nil {
		t.Fatal(err)
	}
	partPath := filepath.Join(dir, "test.part")
	part, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	var out bytes.Buffer
	var lastOut atomic.Int64
	loop := newDeliveryLoop(part, &out, nil, &lastOut, area, total, flushUntil, hold, 1)
	data := make([]byte, total)
	for i := range data {
		data[i] = byte(i*13 + 7)
	}
	if err := loop.submitOwnerBlock(data, 0); err != nil {
		t.Fatal(err)
	}
	stored, delivered := loop.frontiers()
	if stored != total || delivered != flushUntil {
		t.Fatalf("校验前游标不符: stored=%d delivered=%d flushUntil=%d", stored, delivered, flushUntil)
	}
	if !bytes.Equal(out.Bytes(), data[:flushUntil]) {
		t.Fatal("校验前交付越界或前缀不符")
	}
	// 整份哈希校验（模拟 tryParallel）。
	partBytes, _ := os.ReadFile(partPath)
	sum := sha256.Sum256(partBytes)
	if !bytes.Equal(partBytes, data) {
		t.Fatal("后端落盘内容与 Owner 块不一致")
	}
	if err := loop.deliverTail(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Fatalf("放行尾部后响应不完整: got=%d want=%d", out.Len(), len(data))
	}
	_ = sum
}

// 临时区与 Recovery / partial 物理分离证明 + 双资格三分。
func TestP2ATempAreaPhysicalSeparation(t *testing.T) {
	root := t.TempDir()
	area, err := newTempArea(root, p2aGenerationID, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer area.cleanup()
	seg, err := area.create(0, 0, 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		filepath.Join(root, "partial"),
		filepath.Join(root, "blob-recovery-v1"),
	} {
		if pathWithin(forbidden, seg.path) {
			t.Fatalf("临时段路径 %s 侵入受保护目录 %s", seg.path, forbidden)
		}
	}
	if strings.HasSuffix(seg.path, ".part") {
		t.Fatalf("临时段不得使用 .part 后缀: %s", seg.path)
	}
	if got := classifyDeliveryBackend(true, false, false); got != deliveryClassNormalCacheable {
		t.Fatalf("普通可缓存分类错误: %v", got)
	}
	if got := classifyDeliveryBackend(true, false, true); got != deliveryClassRecovery {
		t.Fatalf("Recovery 合格分类错误: %v", got)
	}
	if got := classifyDeliveryBackend(false, true, false); got != deliveryClassPassthrough {
		t.Fatalf("透传分类错误: %v", got)
	}
	if _, err := area.create(0, 0, 1<<10); err == nil {
		t.Fatal("同段重复创建必须拒绝，防两 Worker 同段双写")
	}
	if ok, _ := area.notifyComplete(0, "wrong-gen", 1<<10); ok {
		t.Fatal("代次不匹配的完成通知不得生效")
	}
	if ok, ev := area.notifyComplete(0, area.generation(), 1<<10); !ok || ev.err != nil {
		t.Fatalf("合法完成通知应进入 Eligible: ok=%v ev=%+v", ok, ev)
	}
	if ok, _ := area.notifyComplete(0, area.generation(), 1<<10); ok {
		t.Fatal("重复完成通知必须幂等忽略")
	}
	if !area.eligible(0) {
		t.Fatal("段应处于 Eligible 状态")
	}
	if err := area.markCommitted(0, area.generation()); err != nil {
		t.Fatal(err)
	}
	if ok, _ := area.notifyComplete(0, area.generation(), 1<<10); ok {
		t.Fatal("Committed 段不得被重复完成通知再次推进")
	}
	if area.stateOf(0) != segCommitted {
		t.Fatal("状态不得倒退")
	}
}

func TestP2ATempAreaFailureAndDiscardBypass(t *testing.T) {
	root := t.TempDir()
	area, err := newTempArea(root, p2aGenerationID, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer area.cleanup()
	seg, err := area.create(1, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seg.file.WriteAt([]byte("short"), 0); err != nil {
		t.Fatal(err)
	}
	ok, ev := area.notifyComplete(1, area.generation(), 5)
	if !ok || ev.err == nil || area.stateOf(1) != segFailed {
		t.Fatalf("短读应进入 Failed: ok=%v ev=%+v state=%s", ok, ev, area.stateOf(1))
	}
	if ok, _ := area.notifyComplete(1, area.generation(), 50); ok || area.stateOf(1) != segFailed {
		t.Fatal("Failed 段不得被迟到通知复活")
	}
	seg2, err := area.create(2, 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = seg2.file.WriteAt(bytes.Repeat([]byte("x"), 50), 0)
	area.discard(2, area.generation())
	if ok, _ := area.notifyComplete(2, area.generation(), 50); ok || area.eligible(2) {
		t.Fatal("Discarded 段不得进 Eligible")
	}
	if area.stateOf(2) != segDiscarded {
		t.Fatalf("段 2 状态应为 Discarded，实得 %s", area.stateOf(2))
	}
	if ok, ev := area.notifyFailed(2, area.generation(), io.EOF); ok || ev.err != nil {
		t.Fatal("Discarded 段不应产生失败事件")
	}
}
