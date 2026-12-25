package gateway

// 3.5.36 P1b/P2：Docker Blob 零停顿后台追赶引擎。
//
// 设计契约（冻结任务书 §5–§8）：旧源持续写客户端；目标只在后台 Range 读取并
// 写入有界缓冲；只有目标追上安全切换点、lead 足够、速度达标、重叠字节一致且
// 内容身份校验通过，主事件循环才线性化切换。后台 worker 绝不触碰
// ResponseWriter / RecoverySession / sent / rec.have / hasher。

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

const (
	hoProbeBufferBytes = 4 << 20
	hoRingBytes        = 4 << 20
	hoGlobalBudget     = 32 << 20
	hoMaxProbes        = 4
	hoLeadBytes        = 512 << 10
	hoMinSpeedSample   = 512 << 10
	hoTTFB             = 3 * time.Second
	hoDeadline         = 8 * time.Second
	hoFloorBps         = 1 << 20 // 1 MiB/s
	hoChunk            = 64 << 10
	hoMaxOverlap       = hoProbeBufferBytes - hoLeadBytes // 3.5 MiB
)

var (
	errRingDiscontinuity = errors.New("handover: ring 不连续")
	errRingOverflow      = errors.New("handover: ring 溢出")
	errProbeStopped      = errors.New("handover: probe 已停止")
)

type handoverBudget struct {
	mu    sync.Mutex
	bytes int64
	slots int
}

var globalHandoverBudget handoverBudget

func (b *handoverBudget) tryAcquire() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.slots >= hoMaxProbes || b.bytes+2*hoProbeBufferBytes > hoGlobalBudget {
		return false
	}
	b.slots++
	b.bytes += 2 * hoProbeBufferBytes
	return true
}

func (b *handoverBudget) releaseSlot() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.slots > 0 {
		b.slots--
	}
}

func (b *handoverBudget) releaseMemory(n int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bytes -= n
	if b.bytes < 0 {
		b.bytes = 0
	}
}

// overlapRing 只保存探测启动后旧源成功写完客户端的字节，最多 4 MiB。
// 追加点固定在 writeChunk 成功返回之后、缓冲归还之前。
type overlapRing struct {
	start int64
	data  []byte
	n     int
}

func newOverlapRing(start int64) *overlapRing {
	return &overlapRing{start: start, data: make([]byte, hoRingBytes)}
}

func (r *overlapRing) append(off int64, b []byte) error {
	if off != r.start+int64(r.n) {
		return errRingDiscontinuity
	}
	if r.n+len(b) > len(r.data) {
		return errRingOverflow
	}
	copy(r.data[r.n:], b)
	r.n += len(b)
	return nil
}

func (r *overlapRing) end() int64 { return r.start + int64(r.n) }

func (r *overlapRing) bytesAt(off int64, n int) ([]byte, bool) {
	if off < r.start || n < 0 || off+int64(n) > r.end() {
		return nil, false
	}
	return r.data[int(off-r.start) : int(off-r.start)+n], true
}

// probeBuffer 是目标缓冲。满时 worker 阻塞（背压），不扩容；主循环不排空它
// 直到切换，此时 activate 把 [handoverOffset, end) 的字节一次性交给主循环。
type probeBuffer struct {
	mu     sync.Mutex
	cond   *sync.Cond
	start  int64
	data   []byte
	n      int
	active bool
	closed bool
}

func newProbeBuffer(start int64) *probeBuffer {
	b := &probeBuffer{start: start, data: make([]byte, hoProbeBufferBytes)}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *probeBuffer) append(off int64, p []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.n+len(p) > len(b.data) && !b.active && !b.closed {
		b.cond.Wait() // 背压：目标缓冲满，停读，不放弃
	}
	if b.active || b.closed {
		return errProbeStopped
	}
	if off != b.start+int64(b.n) {
		return errProbeStopped
	}
	copy(b.data[b.n:], p)
	b.n += len(p)
	return nil
}

func (b *probeBuffer) end() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.start + int64(b.n)
}

func (b *probeBuffer) bytesAt(off int64, n int) ([]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if off < b.start || n < 0 || off+int64(n) > b.start+int64(b.n) {
		return nil, false
	}
	return append([]byte(nil), b.data[int(off-b.start):int(off-b.start)+n]...), true
}

func (b *probeBuffer) activate(off int64) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if off < b.start || off > b.start+int64(b.n) {
		return nil, errProbeStopped
	}
	b.active = true
	b.cond.Broadcast()
	out := append([]byte(nil), b.data[int(off-b.start):b.n]...)
	return out, nil
}

func (b *probeBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.cond.Broadcast()
}

type handoverChunk struct {
	b   []byte
	err error
}

// upChunk 是流式主循环与 reader generation 共用的块类型。
type upChunk = handoverChunk

// handoverProbe 是一次后台目标探测的全部状态。state: 0=PROBING, 1=ACTIVE, 2=ABANDONED。
type handoverProbe struct {
	g           *Gateway
	plan        *adapter.Plan
	cand        *scheduler.Candidate // 携带 KeepProbe 的探测候选
	target      fetchTarget
	lease       *scheduler.Lease
	reqCtx      context.Context
	cancel      context.CancelFunc
	probeOffset int64
	total       int64
	expectSHA   string
	buffer      *probeBuffer
	ring        *overlapRing
	body        atomic.Pointer[probeSettlingBody]
	timer       *time.Timer
	retryAfter  time.Duration
	ch          chan handoverChunk
	done        chan struct{}
	state       atomic.Int32
	ready       atomic.Bool
	bytes       atomic.Int64
	firstByte   atomic.Int64
	speedBps    atomic.Int64
	start       time.Time
	baseBps     int64
	failCode    atomic.Value
	slotOnce    sync.Once
	memOnce     sync.Once
	leaseOnce   sync.Once
}

func (h *handoverProbe) releaseSlot() {
	h.slotOnce.Do(func() { globalHandoverBudget.releaseSlot() })
}

func (h *handoverProbe) releaseMemory() {
	h.memOnce.Do(func() { globalHandoverBudget.releaseMemory(2 * hoProbeBufferBytes) })
}

func (h *handoverProbe) releaseLeaseOnce() {
	h.leaseOnce.Do(func() {
		if h.lease != nil {
			releaseLease(h.lease)
		}
	})
}

// stopAndWait 供主循环退出路径调用：无论 PROBING/ACTIVE 都 cancel/Close 并等待
// worker Done，最后归还租约。Done 是唯一退出证明，超时不作为许可。
func (h *handoverProbe) stopAndWait() {
	if h.state.Load() == 1 {
		h.cancel()
		if b := h.body.Load(); b != nil {
			_ = b.Close()
		}
	} else {
		h.abandon("request_exit")
	}
	<-h.done
	h.releaseLeaseOnce()
}

// abandon 是中性放弃：先 cancel child ctx，再 Close Body，then ReleaseProbe。
// 不记源失败，不污染 Sticky/样本。
func (h *handoverProbe) abandon(reason string) {
	if !h.state.CompareAndSwap(0, 2) {
		return
	}
	if h.timer != nil {
		h.timer.Stop()
	}
	h.cancel()
	if b := h.body.Load(); b != nil {
		_ = b.Close() // DEFERRED 模式不会自动结算
		b.settle(false, true)
	}
	h.releaseLeaseOnce()
	h.buffer.close()
	h.releaseSlot()
	h.releaseMemory()
	log.Printf("后台交接放弃 source=%s reason=%s offset=%d", logging.SanitizeKey(h.cand.Name), reason, h.probeOffset)
}

// fail 是真实目标故障：按既有源故障分类结算一次，不写探测样本。
func (h *handoverProbe) fail(reason string, code int) {
	if !h.state.CompareAndSwap(0, 2) {
		return
	}
	h.failCode.Store(reason)
	if h.timer != nil {
		h.timer.Stop()
	}
	// 先完成故障结算，再 cancel/Close：禁止先 cancel 使错误变中性释放。
	// 用携带 ProbeTok 的候选上报（rangeReqCand 注入的同一个对象）。
	tgt := h.target
	if h.cand != nil {
		tgt.c = h.cand
	}
	h.g.reportSource(planSched(h.plan), tgt, false, time.Since(h.start),
		scheduler.Hint{Code: code, Mode: "handover_probe", RetryAfter: h.retryAfter, Stage: "probe"})
	h.cancel()
	if b := h.body.Load(); b != nil {
		_ = b.Close()
	}
	h.releaseLeaseOnce()
	h.buffer.close()
	h.releaseSlot()
	h.releaseMemory()
	log.Printf("后台交接故障 source=%s reason=%s code=%d", logging.SanitizeKey(h.cand.Name), reason, code)
}

func maxBps(a, b int64) int64 {
	if b > a {
		return b
	}
	return a
}

func planSched(p *adapter.Plan) string {
	if p == nil {
		return "docker"
	}
	return p.Sched()
}

// verifyOverlap 逐字节比较目标缓冲与旧源 ring 的重叠区间。
func (h *handoverProbe) verifyOverlap(ring *overlapRing, handoverOffset int64) bool {
	n := handoverOffset - h.probeOffset
	if n < 0 || n > hoMaxOverlap {
		return false
	}
	old, ok := ring.bytesAt(h.probeOffset, int(n))
	if !ok {
		return false
	}
	got, ok := h.buffer.bytesAt(h.probeOffset, int(n))
	if !ok {
		return false
	}
	return bytes.Equal(old, got)
}

// speedOK 按冻结的动态门槛判定：max(F, P/1.3, C*1.2)。
func (h *handoverProbe) speedOK(currentBps int64) bool {
	threshold := h.baseBps
	if c := currentBps * 12 / 10; c > threshold {
		threshold = c
	}
	return h.speedBps.Load() >= threshold && h.bytes.Load() >= hoMinSpeedSample
}

func (h *handoverProbe) readyFor(ring *overlapRing, handoverOffset int64, currentBps int64) bool {
	if !h.ready.Load() || h.state.Load() != 0 {
		return false
	}
	if handoverOffset-h.probeOffset > hoMaxOverlap {
		return false
	}
	if h.buffer.end() < handoverOffset+hoLeadBytes {
		return false
	}
	if !h.verifyOverlap(ring, handoverOffset) {
		return false
	}
	return h.speedOK(currentBps)
}

// activate 由主事件循环调用，返回从 handoverOffset 起的已缓冲字节。
func (h *handoverProbe) activate(handoverOffset int64) ([]byte, error) {
	if !h.state.CompareAndSwap(0, 1) {
		return nil, errProbeStopped
	}
	if h.timer != nil {
		h.timer.Stop()
	}
	h.releaseSlot() // ACTIVE 后不再是探测
	out, err := h.buffer.activate(handoverOffset)
	// 无论成功失败都归还未排空的预算；失败时 worker 由 stopAndWait 收尾。
	h.releaseMemory()
	return out, err
}

// handoverCandidateEligible 是 A1 目标准入（Preferred + RangeCap=1 + 非当前源）。
func handoverCandidateEligible(t fetchTarget, cur *fetchTarget) bool {
	if t.c == nil || !t.c.Preferred || t.c.RangeCap != 1 || sourceIDFor(t) == 0 {
		return false
	}
	if cur != nil && sourceIDFor(t) == sourceIDFor(*cur) {
		return false
	}
	return true
}

// startHandover 选取一个 Preferred + RangeCap=1 的目标并发起后台 Range 探测。
// 任何资源/策略失败都是中性放弃，绝不阻塞旧源。
func (g *Gateway) startHandover(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) *handoverProbe {
	if !globalHandoverBudget.tryAcquire() {
		return nil
	}
	targets := g.switchCandidates(plan)
	var picked *fetchTarget
	var fallback *fetchTarget
	for i := range targets {
		t := targets[i]
		if !handoverCandidateEligible(t, cur) {
			continue
		}
		if fallback == nil {
			fallback = &t
		}
		// 有新鲜完整样本且达标的候选优先；被豁免的无样本候选排在其后。
		sp := g.recentProxySpeeds(t.c.ID, plan.Kind, 5)
		if len(sp) >= 3 && medianInt64(sp)*1000 >= maxBps(hoFloorBps, g.peerMedianBps(plan, cur, t.c.ID, nil)) {
			picked = &t
			break
		}
	}
	if picked == nil {
		picked = fallback
	}
	if picked == nil {
		globalHandoverBudget.releaseSlot()
		globalHandoverBudget.releaseMemory(2 * hoProbeBufferBytes)
		return nil
	}
	lease, err := g.leaseFor(ctx, *picked, scheduler.KindHandover)
	if err != nil {
		globalHandoverBudget.releaseSlot()
		globalHandoverBudget.releaseMemory(2 * hoProbeBufferBytes)
		return nil
	}
	reqCtx, cancel := context.WithCancel(ctx)
	cand := *picked.c
	cand.KeepProbe = true
	h := &handoverProbe{
		g: g, plan: plan, cand: &cand, target: *picked, lease: lease,
		reqCtx: reqCtx, cancel: cancel, probeOffset: probeOffset, total: total,
		expectSHA: plan.ExpectSHA, buffer: newProbeBuffer(probeOffset),
		ring: newOverlapRing(probeOffset), ch: make(chan handoverChunk, 4),
		done: make(chan struct{}), start: time.Now(),
	}
	// 8s 只约束探测阶段；接管成功后 timer 不再生效，同一 Body 继续供数。
	h.timer = time.AfterFunc(hoDeadline, func() {
		if h.state.Load() == 0 {
			h.fail("probe_timeout", 0)
		}
	})
	peer := g.peerMedianBps(plan, cur, cand.ID, nil)
	if peer < hoFloorBps {
		peer = hoFloorBps
	}
	h.baseBps = peer / 13 * 10 // peerMedian / 1.3
	if h.baseBps < hoFloorBps {
		h.baseBps = hoFloorBps
	}
	go h.run(ctx)
	return h
}

func (h *handoverProbe) run(parent context.Context) {
	defer close(h.done)
	targetURL := h.target.u
	logical := logicalHostFor(h.target, h.plan)
	type hdr struct {
		resp *http.Response
		err  error
	}
	hdrCh := make(chan hdr, 1)
	go func() {
		resp, err := h.g.rangeReqCand(h.reqCtx, h.plan, targetURL, h.probeOffset, h.total-1, h.cand.ID, logical, h.cand)
		hdrCh <- hdr{resp: resp, err: err}
	}()
	var resp *http.Response
	select {
	case got := <-hdrCh:
		if got.err != nil {
			h.fail("dial_error", 0)
			return
		}
		resp = got.resp
	case <-time.After(hoTTFB):
		go func() {
			if late := <-hdrCh; late.resp != nil && late.resp.Body != nil {
				_ = late.resp.Body.Close()
			}
		}()
		h.fail("ttfb_timeout", 0)
		return
	case <-parent.Done():
		go func() {
			if late := <-hdrCh; late.resp != nil && late.resp.Body != nil {
				_ = late.resp.Body.Close()
			}
		}()
		h.abandon("client_cancel")
		return
	}
	if !validateHandoverResponse(resp, h.probeOffset, h.total, h.expectSHA) {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if respStatus(resp) == http.StatusTooManyRequests {
			h.retryAfter = retryAfterHeader(resp.Header)
		}
		h.fail("bad_response", respStatus(resp))
		return
	}
	if psb, ok := resp.Body.(*probeSettlingBody); ok {
		psb.mode = probeSettleDeferred
		h.body.Store(psb)
	}
	buf := make([]byte, hoChunk)
	var off int64
	var first time.Time
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if first.IsZero() {
				first = time.Now()
				h.firstByte.Store(first.UnixNano())
			}
			off += int64(n)
			h.bytes.Store(off)
			if elapsed := time.Since(first).Seconds(); elapsed > 0 {
				h.speedBps.Store(int64(float64(off) / elapsed))
			}
			if h.state.Load() == 1 { // ACTIVE：直接把后续字节交给主循环通道
				c := h.g.getBuf()[:n]
				copy(c, buf[:n])
				select {
				case h.ch <- handoverChunk{b: c}:
				case <-h.reqCtx.Done():
					h.g.putBuf(c)
					return
				}
			} else if aerr := h.buffer.append(h.probeOffset+off-int64(n), buf[:n]); aerr != nil {
				// 激活边界竞态：主循环已把 buffer 切换为 ACTIVE 并拷贝了当时
				// 的字节，这块已读但没进缓冲的字节必须转交同一 Body 的通道。
				if h.state.Load() == 1 {
					c := h.g.getBuf()[:n]
					copy(c, buf[:n])
					select {
					case h.ch <- handoverChunk{b: c}:
					case <-h.reqCtx.Done():
						h.g.putBuf(c)
						return
					}
				} else if h.state.Load() == 0 {
					h.abandon("buffer_stopped")
					return
				} else {
					return
				}
			}
			if h.speedBps.Load() >= h.baseBps && off >= hoMinSpeedSample && h.buffer.end() >= h.probeOffset+hoLeadBytes {
				h.ready.Store(true)
			}
		}
		if err != nil {
			if h.state.Load() == 1 {
				// ACTIVE 后任何 Read 退出（含 8s 到期、非 EOF 错误）都必须
				// 向主循环投递错误，不能静默退出导致主循环挂起。
				select {
				case h.ch <- handoverChunk{err: err}:
				case <-h.reqCtx.Done():
				}
				return
			}
			if parent.Err() != nil {
				h.abandon("client_cancel")
			} else if errors.Is(err, context.DeadlineExceeded) || h.reqCtx.Err() != nil {
				h.fail("probe_timeout", 0)
			} else if errors.Is(err, io.EOF) {
				h.fail("short_read", 0)
			} else {
				h.fail("body_error", 0)
			}
			return
		}
	}
}

func respStatus(r *http.Response) int {
	if r == nil {
		return 0
	}
	return r.StatusCode
}

// validateHandoverResponse 是目标响应的全部硬校验（§5.2、§7.3）。
// 200 一律拒绝；重复/歧义头拒绝；Docker digest 必须唯一、规范且与 ExpectSHA 一致。
func validateHandoverResponse(resp *http.Response, probeOffset, total int64, expectSHA string) bool {
	if resp == nil || resp.StatusCode != http.StatusPartialContent {
		return false
	}
	cr := resp.Header.Values("Content-Range")
	if len(cr) != 1 {
		return false
	}
	var start, end, size int64
	if _, err := fmt.Sscanf(cr[0], "bytes %d-%d/%d", &start, &end, &size); err != nil {
		return false
	}
	if start != probeOffset || end != total-1 || size != total {
		return false
	}
	// Sscanf 不要求吃完整串；用重建字符串拒绝尾随/逗号多值等歧义头。
	if cr[0] != fmt.Sprintf("bytes %d-%d/%d", start, end, size) {
		return false
	}
	cl := resp.Header.Values("Content-Length")
	if len(cl) > 1 || resp.ContentLength != total-probeOffset {
		return false
	}
	if resp.Header.Get("Content-Encoding") != "" && !strings.EqualFold(resp.Header.Get("Content-Encoding"), "identity") {
		return false
	}
	if len(resp.Header.Values("Content-Encoding")) > 1 {
		return false
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "multipart/") {
		return false
	}
	for _, h := range []string{"Cache-Control", "Pragma"} {
		v := strings.ToLower(resp.Header.Get(h))
		if strings.Contains(v, "private") || strings.Contains(v, "no-store") {
			return false
		}
	}
	return validateBlobDigest(resp.Header.Values("Docker-Content-Digest"), expectSHA)
}

// validateBlobDigest 只接受规范的 sha256:<64 hex>；缺失/重复/多算法/不匹配均拒绝。
func validateBlobDigest(values []string, expectSHA string) bool {
	if len(values) != 1 || expectSHA == "" {
		return false
	}
	v := strings.TrimSpace(values[0])
	if !strings.HasPrefix(v, "sha256:") {
		return false
	}
	hexpart := strings.TrimPrefix(v, "sha256:")
	if len(hexpart) != 64 {
		return false
	}
	if _, err := hex.DecodeString(hexpart); err != nil {
		return false
	}
	want := strings.TrimPrefix(strings.ToLower(expectSHA), "sha256:")
	return strings.EqualFold(hexpart, want)
}
