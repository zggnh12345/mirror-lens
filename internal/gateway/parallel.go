package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
)

// 并行分片下载。唯一前提是「有可信的整份摘要」：分片来自不同源，
// 版本不一致时每片都能成功、拼出来是错的，只有最后哈希能发现。
// 只在写任何字节前决定并行；每片校验 Content-Range，对不上回官方源、
// 再不行断开（绝不发拼错的文件）；整份哈希必须等于 ExpectSHA 才发布。

// preferMirrors 把官方源排到最后。官方直连通常最慢、还可能间歇性不通，
// 而第 0 段是直通客户端的，它排第一就会让整条流卡在开头。
func preferMirrors(srcs []parSource, upstream string) {
	if len(srcs) < 2 {
		return
	}
	sort.SliceStable(srcs, func(i, j int) bool {
		return srcs[i].t.u.String() != upstream && srcs[j].t.u.String() == upstream
	})
}

type parSource struct {
	t     fetchTarget
	name  string
	ctype string
}

// frontierPrefetched 判断当前前沿段是否已完整预取（T06）：已完整的段没有
// 在途 Owner 可供判慢，历史速度不得冒充当前 Owner 触发交接。
func frontierPrefetched(loop *deliveryLoop, area *tempArea, chunk int64) bool {
	stored, _ := loop.frontiers()
	if stored <= 0 || chunk <= 0 {
		return false
	}
	idx := int(stored / chunk)
	if idx < 1 {
		return false
	}
	switch area.stateOf(idx) {
	case segComplete, segEligible, segCommitted:
		return true
	default:
		return false
	}
}

// 可达性说明：parConsumeHandover 与 parRebuildFromFrontier 唯一调用点均在
// tryParallel 的 `if front != nil`（即 zeroStallHandover 开）分支内，
// 开关关路径（front == nil）不可达，与旧版本关路径等价。

// parConsumeHandover 把接管缓冲与候选正文统一经交付循环直供，不落临时区、
// 不经段状态机（§3.7）；OwnerPromotion 窗口内每块只做一次归属裁定。
func (g *Gateway) parConsumeHandover(ctrl *handoverController, loop *deliveryLoop, sw *streamWatch,
	promoted func(off int64, b []byte)) error {
	for {
		if err := ctrl.ctx.Err(); err != nil {
			return err
		}
		if pending := ctrl.NextPendingHO(hoChunk); len(pending) > 0 {
			off := loop.stored
			tw := time.Now()
			err := loop.submitOwnerBlock(pending, off)
			sw.addWrite(time.Since(tw))
			if err != nil {
				return err
			}
			if promoted != nil {
				promoted(off, pending)
			}
			// Buffered probe bytes predate promotion.
			continue
		}
		select {
		case <-ctrl.ctx.Done():
			return ctrl.ctx.Err()
		case ck, ok := <-ctrl.Up():
			if err := ctrl.ctx.Err(); err != nil {
				return err
			}
			if !ok {
				if loop.stored != loop.total {
					return errFrontierCandidate
				}
				return nil
			}
			if len(ck.b) > 0 {
				off := loop.stored
				tw := time.Now()
				err := loop.submitOwnerBlock(ck.b, off)
				sw.addWrite(time.Since(tw))
				if err != nil {
					return err
				}
				if promoted != nil {
					promoted(off, ck.b)
				}
				sw.add(int64(len(ck.b)))
				g.putBuf(ck.b)
			}
			if ck.err != nil {
				if errors.Is(ck.err, io.EOF) && loop.stored == loop.total {
					return nil
				}
				ctrl.stats.BodyFailures.Add(1)
				return fmt.Errorf("%w: %v", errFrontierCandidate, ck.err)
			}
		}
	}
}

// parNewGeneration 为交接/策略 B 建立独立代次与独立临时区（新旧不共享可写
// 临时区），并把交付循环的游标固定在前沿；前沿不回退。
func (g *Gateway) parNewGeneration(part *os.File, out io.Writer, flusher http.Flusher,
	lastOut *atomic.Int64, total, chunk int64, flushUntil, hold int64, n int,
	frontier, delivered int64) (*generation, *tempArea, *writeAdmission, *tempBudget, *deliveryLoop, error) {
	gen := globalGenerationManager.newGeneration()
	area, err := newTempArea(g.cache.Root(), gen.ID(), total)
	if err != nil {
		globalGenerationManager.retireGeneration(gen.ID())
		return nil, nil, nil, nil, nil, err
	}
	area.setGenValid(globalGenerationManager.validID)
	adm := newWriteAdmission(gen.ID(), g.now, defaultDrainTimeout)
	budget := newTempBudget(tempBudgetConfig{
		Total: total, Chunk: chunk, Workers: g.par.Workers,
		QuotaBytes: g.cacheMaxBytes, MinFreeBytes: g.cacheMinFree,
		Stats: gatewayBudgetStatsFn(g.cache.DiskUsage, g.cache.FSFree),
	})
	loop := newDeliveryLoop(part, out, flusher, lastOut, area, total, flushUntil, hold, n)
	loop.stored = frontier
	loop.delivered = delivered
	loop.setBudget(budget)
	return gen, area, adm, budget, loop, nil
}

// parRebuildFromFrontier 是 T11 策略 B：候选正文失败后从当前前沿新建 generation，
// 由专用 Owner Range 请求接续前沿，后方段重派给新代 Worker；失败保留原并行
// 失败语义（调用方 abort/short response），不退回未定义中间态。
func (g *Gateway) parRebuildFromFrontier(ctx context.Context, plan *adapter.Plan, srcs []parSource,
	total, chunk int64, flushUntil, hold int64, cachedPart *os.File, out io.Writer, flusher http.Flusher,
	lastOut *atomic.Int64, front int64, task *liveTask) (*deliveryLoop, error) {
	stored := front
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// 新代第一段专用 Owner 请求：从前沿接续，长度一段（不跨段、不回退）。
	segLen := chunk
	if segLen > total-front {
		segLen = total - front
	}
	gen, area, adm, budget, loop, err := g.parNewGeneration(cachedPart, out, flusher, lastOut,
		total, chunk, flushUntil, hold, int((total-front+chunk-1)/chunk), stored, min(stored, flushUntil))
	if err != nil {
		return nil, err
	}
	// 专用 Owner：Preferred/RangeCap 已由 startHandover 校验；这里只负责接续。
	owner := srcs[0]
	oreq, oerr := g.rangeReq(ctx, plan, owner.t.u, stored, stored+segLen-1,
		sourceIDFor(owner.t), logicalHostFor(owner.t, plan))
	if oerr != nil {
		cleanupTempArea(area)
		globalGenerationManager.retireGeneration(gen.ID())
		return nil, oerr
	}
	start, end, tot, perr := parseContentRange(oreq.Header.Get("Content-Range"))
	if perr != nil || oreq.StatusCode != http.StatusPartialContent || start != stored || end != stored+segLen-1 || tot != total {
		oreq.Body.Close()
		cleanupTempArea(area)
		globalGenerationManager.retireGeneration(gen.ID())
		return nil, io.ErrUnexpectedEOF
	}
	buf := make([]byte, deliveryBlockSize)
	var got int64
	for got < segLen {
		n, rerr := oreq.Body.Read(buf[:min(segLen-got, int64(len(buf)))])
		if n > 0 {
			if werr := loop.submitOwnerBlock(buf[:n], stored+got); werr != nil {
				oreq.Body.Close()
				cleanupTempArea(area)
				globalGenerationManager.retireGeneration(gen.ID())
				return nil, werr
			}
			got += int64(n)
			lastOut.Store(time.Now().UnixNano())
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			oreq.Body.Close()
			cleanupTempArea(area)
			globalGenerationManager.retireGeneration(gen.ID())
			return nil, rerr
		}
	}
	oreq.Body.Close()
	if got != segLen {
		cleanupTempArea(area)
		globalGenerationManager.retireGeneration(gen.ID())
		return nil, fmt.Errorf("重建 Owner 段长度不符: got=%d want=%d", got, segLen)
	}

	// 后方重派：前沿段之后的段由新代 Worker 池接续，独立临时区/准入/预算。
	remaining := total - (stored + segLen)
	nseg := int((remaining + chunk - 1) / chunk)
	rebuildStats := make([]parStat, len(srcs))
	if len(rebuildStats) == 0 {
		rebuildStats = make([]parStat, 1)
	}
	if nseg > 0 {
		loop.segments = nseg + 1
		var next atomic.Int64
		// 与 tryParallel 同构的顺序预留闸（后方重派段号 1..nseg）。
		var reservedNext atomic.Int64
		reservedNext.Store(1)
		reserveReady := make(chan struct{}, 1)
		advanceReserve := func() {
			reservedNext.Add(1)
			select {
			case reserveReady <- struct{}{}:
			default:
			}
		}
		var wg sync.WaitGroup
		for w := 0; w < g.par.Workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					i := int(next.Add(1))
					if int64(i) > int64(nseg) || ctx.Err() != nil {
						return
					}
					// 仅最小未预留段号可进入 reserveWait；其余在此排队。
					// 5ms 轮询兜底防止通道令牌被非目标 waiter 取走后漏唤醒。
					for int64(i) != reservedNext.Load() {
						if ctx.Err() != nil {
							return
						}
						select {
						case <-reserveReady:
						case <-time.After(5 * time.Millisecond):
						case <-ctx.Done():
							return
						}
					}
					off := stored + segLen + int64(i-1)*chunk
					length := chunk
					if off+length > total {
						length = total - off
					}
					key := strconv.Itoa(i)
					if !budget.reserveWait(gen.ID(), key, length, ctx) {
						advanceReserve() // 失败/取消也推进闸门，避免后续 worker 卡在闸口
						loop.notify(tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: errBudgetExhausted})
						return
					}
					advanceReserve() // 预留成功，推进闸门唤醒下一位
					seg, cerr := area.create(i, off, length)
					if cerr != nil {
						budget.settleFailed(gen.ID(), key, 0)
						loop.notify(tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: cerr})
						return
					}
					if !adm.beginWrite(gen.ID()) {
						budget.settleFailed(gen.ID(), key, 0)
						loop.notify(tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: errBudgetExhausted})
						return
					}
					err := g.parChunkInto(ctx, plan, owner, srcs, 0, off, length, total, seg.file, 0, rebuildStats, task)
					adm.endWrite(gen.ID())
					if err != nil {
						budget.settleFailed(gen.ID(), key, tempFileSize(seg.file))
						if ok, ev := area.notifyFailed(i, gen.ID(), err); ok {
							loop.notify(ev)
						}
						return
					}
					if ok, ev := area.notifyComplete(i, gen.ID(), length); ok {
						loop.notify(ev)
					}
				}
			}()
		}
		if err := loop.deliverInOrderContext(ctx); err != nil {
			cancel()
			wg.Wait()
			cleanupTempArea(area)
			globalGenerationManager.retireGeneration(gen.ID())
			return nil, err
		}
		wg.Wait()
	}
	adm.freeze(gen.ID())
	adm.awaitDrain(gen.ID())
	cleanupTempArea(area)
	adm.retire()
	globalGenerationManager.retireGeneration(gen.ID())
	return loop, nil
}

// tryParallel 返回 true 表示已接管（可能已写出字节）；
// false 表示什么都没写，调用方继续单流。
func (g *Gateway) tryParallel(w http.ResponseWriter, r *http.Request, plan *adapter.Plan) bool {
	if !g.par.Enabled || g.par.Workers < 2 || g.par.ChunkSize <= 0 {
		return false
	}
	// 没有可信摘要就没有拼装的资格；客户端自己带 Range 的（续传）也不掺和。
	if plan.ExpectSHA == "" || !plan.Stream || !plan.Cacheable || g.lowDisk() || r.Header.Get("Range") != "" {
		return false
	}
	if _, ok := g.cache.ReadPartial(plan.CacheKey); ok {
		return false
	}
	targets := g.parallelTargets(plan)
	if g.parTargets != nil {
		targets = g.parTargets(plan)
	}
	if len(targets) < 2 {
		g.decline("只有官方源可用")
		return false
	}

	// 冷启动至少需要两台源。若有效负缓存已排除这种可能，不要等
	// 唯一剩余源的探测。中途接入允许单源，留给它按需做共享预检。
	possible := 0
	for _, t := range targets {
		if !g.rangeKnownOff(t) {
			possible++
			if possible == 2 {
				break
			}
		}
	}
	if possible < 2 {
		g.decline("Range 负缓存排除后不足两台源，跳过冷拉预检")
		return false
	}

	ctx := r.Context()
	srcs, total := g.parPreflightShared(ctx, plan, targets, 0)
	// 官方源只用来确认总长，不参与供数：国内直连 ghcr.io / docker.io 常常
	// 只有几十 KB/s、甚至间歇性不通，而第 0 段是直通客户端的。官方排在
	// 第一位时整条流会卡死在开头（线上实测 22 KB/s、38 秒只走 1.2 MB）。
	preferMirrors(srcs, plan.Upstream.String())
	// 先看大小：够不上分片就没必要纠结几台源。
	if total > 0 && total < g.par.MinSize {
		g.decline(fmt.Sprintf("文件 %d 字节小于分片下限 %d", total, g.par.MinSize))
		return false
	}
	if len(srcs) < 2 {
		g.decline(fmt.Sprintf("%d 台源里只有 %d 台支持分片", len(targets), len(srcs)))
		return false
	}
	// 星标源被分片预检剔除时宁可单流：用户手动置顶的源通常快一个数量级
	// （实测春川单流 50MB/s，sparkcr 并行 2.8MB/s），并行看着热闹实际更慢。
	// 多台星标源时：只要有一台快就单流；全部持续慢才考虑降级。
	var slow []*scheduler.Candidate
	for _, t := range targets {
		if t.c == nil || !t.c.Preferred {
			continue
		}
		found := false
		for _, s := range srcs {
			if s.t.u.String() == t.u.String() {
				found = true
				break
			}
		}
		if found {
			continue
		}
		// 不做速度预测：只有最近 3 次真实单流下载都很慢时才降级，
		// 否则固定单流。预测要靠探测数据，量到的是冷启动，容易误判。
		if !g.starTooSlow(plan, t.c) {
			g.decline("星标源不支持分片，回落单流优先用它")
			return false
		}
		slow = append(slow, t.c)
	}
	if len(slow) > 0 {
		ok := false
		for _, c := range slow {
			if g.allowParallelNow(c.ID) {
				ok = true
				break
			}
		}
		if !ok {
			g.decline("星标源不支持分片，回落单流优先用它")
			return false
		}
		log.Printf("并行填充：星标源最近 3 次单流都低于 4MB/s，临时改走并行")
	}
	if total > g.limitFor(plan) {
		g.decline(fmt.Sprintf("文件 %d 字节超过单文件上限 %d", total, g.limitFor(plan)))
		return false
	}

	chunk := g.par.ChunkSize
	if chunk > total/2 {
		chunk = total / 2
	}
	if chunk < 256<<10 {
		chunk = 256 << 10
	}
	n := int((total + chunk - 1) / chunk)
	// 段数封顶：再大的对象也最多切 256 段。10GB 按 4MB 是 2560 个请求，
	// 每个请求的头/鉴权开销会把并行省下的时间吃回去；抬到 256 段后
	// 每段 40MB，依然是多源并行，只是每段更"值钱"。
	for n > 256 {
		chunk *= 2
		n = int((total + chunk - 1) / chunk)
	}
	// 3.5.17：RangeWork 准入与「每 Range 最多 4 个目标（含官方源）」。
	// 超限时放弃并行、退回单流，不改分段语义。
	keep, admitted := rangeAdmit(ctx, len(srcs), n)
	if !admitted {
		g.decline("RangeWork 超过 RequestScope 上限")
		g.parFalls.Add(1)
		return false
	}
	if keep > 0 && keep < len(srcs) {
		srcs = srcs[:keep]
	}

	// 先开 .part，再写响应头：开不了文件还能干净地退回单流。
	if err := g.cache.ResetPartial(plan.CacheKey); err != nil {
		log.Printf("并行填充：建 .part 失败，退回单流: %v", logging.SafeErr(err))
		g.parFalls.Add(1)
		return false
	}
	endFill := g.cache.BeginFill(plan.CacheKey)
	defer endFill()
	part, err := g.cache.OpenPartial(plan.CacheKey)
	if err != nil {
		log.Printf("并行填充：打开 .part 失败，退回单流: %v", logging.SafeErr(err))
		g.parFalls.Add(1)
		return false
	}
	drop := func() {
		part.Close()
		g.cache.DropPartial(plan.CacheKey)
	}
	// P2-B：启动孤儿回收（代际标记 + 无活跃登记），再申请新代次并登记。
	reclaimOnStart(g.cache.Root(), globalGenerationManager)
	gen := globalGenerationManager.newGeneration()
	area, aerr := newTempArea(g.cache.Root(), gen.ID(), total)
	if aerr != nil {
		globalGenerationManager.retireGeneration(gen.ID())
		drop()
		g.parFalls.Add(1)
		log.Printf("并行填充：建临时区失败，退回单流: %v", logging.SafeErr(aerr))
		return false
	}
	area.setGenValid(globalGenerationManager.validID)

	// P2-B：预算双账本。统计失败 / 预算耗尽在派活前 fail-closed 退回单流。
	budget := newTempBudget(tempBudgetConfig{
		Total:        total,
		Chunk:        chunk,
		Workers:      g.par.Workers,
		QuotaBytes:   g.cacheMaxBytes, // main.go:433 cfg.Cache.MaxGB << 30
		MinFreeBytes: g.cacheMinFree,  // main.go:434 cfg.Cache.MinFreeGB << 30
		Stats:        gatewayBudgetStatsFn(g.cache.DiskUsage, g.cache.FSFree),
	})
	bsnap := budget.snapshot()
	if !bsnap.StatOK || bsnap.GlobalMax <= 0 {
		globalGenerationManager.retireGeneration(gen.ID())
		cleanupTempArea(area)
		drop()
		g.parFalls.Add(1)
		log.Printf("并行填充：磁盘统计不可用或预算耗尽（%s），禁新增预留，退回单流", bsnap.String())
		return false
	}

	// P2-B：写入准入绑定本代；Freeze 线性化点 ACTIVE→CLOSING，Drain 超时 30s。
	admission := newWriteAdmission(gen.ID(), g.now, defaultDrainTimeout)

	// 终态收尾：关准入 → 等 Drain 屏障 → 超时进 QUARANTINED → 屏障后才清理，
	// 清理完成才退休代次。任何锁都不在等待路径上持有。
	defer func() {
		admission.freeze(gen.ID())
		st := admission.awaitDrain(gen.ID())
		if st == admitQuarantined {
			budget.quarantineGeneration(gen.ID())
		}
		if admission.canCleanup() {
			if tempAreaBeforeCleanupProbe != nil {
				tempAreaBeforeCleanupProbe(gen.ID(), budget, admission)
			}
			cerr := area.cleanup()
			if cerr != nil {
				// 关闭/清理失败：错误可见，保留 QUARANTINED 占用与准入状态，
				// 绝不误释放预算/准入；代次已冻结，后续写入仍被拒绝。
				budget.quarantineGeneration(gen.ID())
				log.Printf("并行临时区清理失败，保留隔离预算与准入: %v", logging.SafeErr(cerr))
			} else {
				budget.releaseQuarantine(gen.ID())
				admission.retire()
			}
			if tempAreaCleanupProbe != nil {
				tempAreaCleanupProbe(gen.ID(), cerr, budget, admission)
			}
		}
		globalGenerationManager.retireGeneration(gen.ID())
	}()

	// 填充期间连续 90s 一字节都没送到客户端，就认定这条路卡死了
	// （源半路断流、分片 goroutine 卡在等名额/读盘都会是这个症状）。
	// 没有这道闸，客户端断开也唤不醒卡住的填充：请求线程回不来，
	// .part 一直躺在 partial 目录里，只有 janitor 到点才清。
	var lastOut atomic.Int64
	lastOut.Store(time.Now().UnixNano())
	watchCtx, watchCancel := context.WithCancel(ctx)
	defer watchCancel()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-t.C:
				if time.Since(time.Unix(0, lastOut.Load())) > 90*time.Second {
					log.Printf("并行填充：90s 无进展，取消上游并清理半截文件")
					watchCancel()
					return
				}
			}
		}
	}()
	ctx = watchCtx

	// 尾部扣留：最后 hold 字节先不给客户端，整份哈希对上才放出去。
	// 校验失败时客户端收到的是「内容比 Content-Length 少」的短响应，
	// 必然报错；不会像旧行为那样收下一个长度正确、内容错误的 200。
	// 代价只是末尾多等一个校验的时间，不占额外磁盘，也不推迟首字节。
	hold := int64(0)
	if g.par.TailVerify {
		hold = tailHold(total)
	}
	flushUntil := total - hold

	firstLen := chunk
	if n == 1 {
		firstLen = total
	}
	l0, lerr := g.leaseFor(ctx, srcs[0].t, scheduler.KindNormal)
	if lerr != nil {
		drop()
		g.parFalls.Add(1)
		return false
	}
	firstCtx := ctx
	var stopFirst context.CancelFunc
	if g.zeroStallHandover {
		firstCtx, stopFirst = context.WithCancel(ctx)
		defer stopFirst()
	}
	resp0, err := g.rangeReq(firstCtx, plan, srcs[0].t.u, 0, firstLen-1, sourceIDFor(srcs[0].t), logicalHostFor(srcs[0].t, plan))
	if err != nil {
		releaseLease(l0)
		drop()
		g.parFalls.Add(1)
		return false
	}
	if resp0, err = wrapLease(resp0, l0); err != nil {
		resp0.Body.Close()
		releaseLease(l0)
		drop()
		g.parFalls.Add(1)
		return false
	}
	if start, _, tot, perr := parseContentRange(resp0.Header.Get("Content-Range")); resp0.StatusCode != http.StatusPartialContent ||
		perr != nil || start != 0 || tot != total {
		resp0.Body.Close()
		drop()
		g.parFalls.Add(1)
		return false
	}

	// 从这里开始就是承诺了：响应头一旦写出，失败只能断开连接。
	h := w.Header()
	ctype := resp0.Header.Get("Content-Type")
	if ctype == "" {
		ctype = srcs[0].ctype
	}
	if ctype != "" {
		h.Set("Content-Type", ctype)
	}
	copyHeader(h, resp0.Header, "Content-Disposition", "Content-Language")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Content-Length", strconv.FormatInt(total, 10))
	h.Set("X-ML-Cache", "MISS")
	h.Set("X-ML-Parallel", fmt.Sprintf("%d 段 / %d 源 / %d 并发", n, len(srcs), g.par.Workers))
	h.Set("X-ML-Source", strings.Join(parNames(srcs), ","))
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	// 面板：一条任务、多台源的贡献分开记，结束后进最近完成。
	task := g.tasks.start(plan.Kind, planLabel(plan), "parallel", total, parNames(srcs))
	task.setPar(n, g.par.Workers)
	ok := false
	defer func() { task.finish(ok) }()
	out := io.Writer(w)
	if task != nil {
		out = &taskWriter{ResponseWriter: w, t: task}
	}

	start := time.Now()
	g.parFills.Add(1)
	g.parBytes.Add(total)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// 交付循环是 .part / 客户端的唯一 writer；Worker 只写临时区并报事件。
	var loop = newDeliveryLoop(part, out, flusher, &lastOut, area, total, flushUntil, hold, n)
	loop.setBudget(budget)
	// 每台源实际供了几段、失败几段按结果记账：预检只证明支持 Range，
	// 不代表它真把数据给全了。
	stats := make([]parStat, len(srcs))

	// ---- P3：Frontier Owner 触发的无停顿交接（开关开时接线）----
	var wg sync.WaitGroup
	workersDone := make(chan struct{})
	var front *parallelFrontier
	var hoCtrl *handoverController
	var hoSW *streamWatch
	var ownerDone chan struct{}
	if g.zeroStallHandover {
		hoSW = newStreamWatch(g.par)
		winHO := &sampleWindow{at: time.Now(), base: 0, bucket: g.streamBucket(&srcs[0].t)}
		obs := streamHandoverObservation{
			sent:        func() int64 { s, _ := loop.frontiers(); return s },
			exhausted:   func() bool { return false },
			crossSource: func() bool { return false },
			eligibility: func() handoverEligibility {
				s, _ := loop.frontiers()
				return handoverEligibility{
					BlobIntegrity:   plan.ExpectSHA != "",
					RecoveryOwned:   false,
					RecoveryHealthy: true,
					Have:            s,
					Cacheable:       plan.Cacheable,
				}
			},
			recovery: func() handoverRecoveryView {
				s, _ := loop.frontiers()
				return handoverRecoveryView{Present: true, Healthy: true, Have: s}
			},
			bucket: g.streamBucket,
		}
		cmds := streamHandoverCommands{
			startProbe: func(hctx context.Context, pl *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) handoverProbeLine {
				h := g.startHandover(hctx, pl, cur, probeOffset, total, sw)
				if h == nil {
					return nil
				}
				return streamHandoverProbeLine{h: h}
			},
			updateRecoveryMeta: func(handoverRecoveryMeta) { /* 并行路径没有 Recovery Session */ },
		}
		hoCtrl = newHandoverController(g, r, plan, &srcs[0].t, total, winHO, hoSW, obs, cmds)
		hoCtrl.EnableParallelMode()
		hoCtrl.drain = func(oldGen *readerGen) bool {
			// FREEZE（§3.2 第 3 项 / §3.4）：关 P2-B 写入准入 + 取消全部旧代任务。
			admission.freeze(gen.ID())
			stopFirst()
			cancel()

			return hoCtrl.parDrain(workersDone, oldGen.done, admission, gen.ID())
		}
		ownerStop := make(chan struct{})
		ownerDone = make(chan struct{})
		hoCtrl.ctx = watchCtx
		hoCtrl.PrepareReader(true, nil, ownerStop, ownerDone, nil)
		defer hoCtrl.StopProbe()
		front = &parallelFrontier{slots: make([]frontierSlot, n), blocks: make(chan frontierBlock), ctx: ctx, adm: admission, loop: loop, ctrl: hoCtrl, chunk: chunk}
		front.slots[0] = frontierSlot{target: &srcs[0].t, since: time.Now()}
		loop.front = front
	}

	// 动态派活：谁先干完谁领下一段。静态 i%源数 的毛病是慢源手里压着好几段、
	// 快源早早空转，最后一段被最慢那台按住，整份时长全看它。
	// 段数不变、并发不变，只是把「按序号发牌」换成「按空闲领活」。
	var next atomic.Int64
	next.Store(1) // 第 0 段由初始 Frontier Owner 流式供数，经交付循环提交
	// 顺序预留闸：预留必须与按序交付前沿同序。唯一的预算释放点是
	// delivery_loop.go 按 want 段 commit 时的 budget.commit；若后置段先
	// 占满 perRequestMax，而 want 段 worker 卡在 reserveWait，就会形成
	// 「交付等事件 / worker 等预算」循环等待。仅 i==reservedNext 的 worker
	// 可进入 reserveWait，预留成功/失败退出后推进闸门并唤醒下一位。
	var reservedNext atomic.Int64
	reservedNext.Store(1)
	reserveReady := make(chan struct{}, 1)
	advanceReserve := func() {
		reservedNext.Add(1)
		select {
		case reserveReady <- struct{}{}:
		default:
		}
	}
	busy := make([]atomic.Int32, len(srcs))
	pick := func() int {
		best, bestBusy, bestFail := -1, int32(1<<30), int32(1<<30)
		for j := range srcs {
			// 官方源是兜底不是主力：只有镜像源全不可用时（parChunk 换源）
			// 才轮到它，派活阶段一律跳过。
			if j > 0 && srcs[j].t.u.String() == plan.Upstream.String() {
				continue
			}
			bz, fl := busy[j].Load(), atomic.LoadInt32(&stats[j].fail)
			if best < 0 || bz < bestBusy || (bz == bestBusy && fl < bestFail) {
				best, bestBusy, bestFail = j, bz, fl
			}
		}
		if best < 0 {
			return 0
		}
		// 空闲源里有明显更快的就换给它。慢源多领一段，整份就得多等它
		// 一段——分片是等齐了才收尾，最后那段总是落在最慢那台上。
		if busy[best].Load() == 0 {
			if vb := sourceSpeed(stats, best); vb > 0 {
				for j := range srcs {
					if j == best || busy[j].Load() > 0 {
						continue
					}
					if j > 0 && srcs[j].t.u.String() == plan.Upstream.String() {
						continue
					}
					if sourceSpeed(stats, j) > vb*2 {
						return j
					}
				}
			}
		}
		return best
	}
	// 中途放弃必须先 cancel、等协程退出、最后才删 .part：
	// 反过来会让协程往已关闭或已重建的文件里写。
	abort := func() {
		if front != nil {
			stopFirst()
			admission.freeze(gen.ID())
		}
		cancel()
		wg.Wait()
		if front != nil {
			<-ownerDone
		}
		drop()
	}
	for w := 0; w < g.par.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= n || ctx.Err() != nil {
					return
				}
				// 仅最小未预留段号可进入 reserveWait；其余在此排队。
				// 5ms 轮询兜底：通道令牌可能被非目标 waiter 取走，避免漏唤醒死锁。
				for int64(i) != reservedNext.Load() {
					if ctx.Err() != nil {
						return
					}
					select {
					case <-reserveReady:
					case <-time.After(5 * time.Millisecond):
					case <-ctx.Done():
						return
					}
				}
				off := int64(i) * chunk
				length := chunk
				if off+length > total {
					length = total - off
				}
				segKey := strconv.Itoa(i)
				if front != nil {
					reserved, err := front.reserve(i, segKey, length)
					advanceReserve()
					if err != nil {
						loop.notify(tempCompletionEvent{segmentID: i, err: err})
						return
					}
					fw := &frontierWriter{f: front, id: i, ack: make(chan struct{}, 1)}
					if reserved {
						seg, err := area.create(i, off, length)
						if err != nil {
							budget.releaseReservation(gen.ID(), segKey)
							loop.notify(tempCompletionEvent{segmentID: i, err: err})
							return
						}
						fw.file = seg.file
					}
					si := pick()
					busy[si].Add(1)
					err = g.parChunkInto(ctx, plan, srcs[si], srcs, si, off, length, total, fw, 0, stats, task)
					busy[si].Add(-1)
					if ctx.Err() != nil {
						return
					}
					ev := tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: err}
					if reserved {
						if err != nil {
							area.notifyFailed(i, gen.ID(), err)
						} else if front.slotStored(i) == length {
							if ok, complete := area.notifyComplete(i, gen.ID(), length); ok {
								ev = complete
							} else {
								ev.err = errAdmissionClosed
							}
						}
					}
					loop.notify(ev)
					if ev.err != nil {
						return
					}
					continue
				}
				// P2-B：派活前原子预留（双额度 + 代次绑定）；失败停新预取，
				// 不豁免任何等待屏障。预留才开网络读 / 写临时区。
				if !budget.reserveWait(gen.ID(), segKey, length, ctx) {
					// 失败/取消必须推进闸门并唤醒下一位，避免后续 worker 永久卡在闸口。
					advanceReserve()
					// 预算暂时占满会在 reserveWait 内等交付释放；此处只可能是
					// 取消或 FSFree/统计失败（fail-closed），按错误收尾。
					loop.notify(tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: errBudgetExhausted})
					return
				}
				advanceReserve() // 预留成功，推进闸门唤醒下一位
				si := pick()
				busy[si].Add(1)
				seg, cerr := area.create(i, off, length)
				if cerr != nil {
					budget.settleFailed(gen.ID(), segKey, 0)
					busy[si].Add(-1)
					loop.notify(tempCompletionEvent{segmentID: i, generationID: area.generation(), err: cerr})
					return
				}
				// P2-A：Worker 只写独立临时段（段内偏移 0），禁 WriteAt 共享 .part / Recovery。
				// P2-B：写入准入许可；Freeze 后旧代不再获准（T03/T10）。
				if !admission.beginWrite(gen.ID()) {
					budget.settleFailed(gen.ID(), segKey, 0)
					busy[si].Add(-1)
					loop.notify(tempCompletionEvent{segmentID: i, generationID: gen.ID(), err: errBudgetExhausted})
					return
				}
				err := g.parChunkInto(ctx, plan, srcs[si], srcs, si, off, length, total, seg.file, 0, stats, task)
				admission.endWrite(gen.ID())
				busy[si].Add(-1)
				if err != nil {
					// 失败 / 取消按已写字节结算（多余预留释放）。
					budget.settleFailed(gen.ID(), segKey, tempFileSize(seg.file))
					if ok, ev := area.notifyFailed(i, area.generation(), err); ok {
						loop.notify(ev)
					}
					return
				}
				if ok, ev := area.notifyComplete(i, area.generation(), length); ok {
					loop.notify(ev)
				}
			}
		}()
	}
	// DRAIN 屏障用的「旧代 Worker 全退」信号；Add 都已完成，Wait 安全。
	// 开关关时不启动额外等待协程，保持与 fb25614 完全一致的调度行为。
	if g.zeroStallHandover {
		go func() { wg.Wait(); close(workersDone) }()
	}

	if front != nil {
		go front.first(resp0.Body, firstLen, ownerDone)
		active, err := front.deliver(stats)
		if err != nil {
			abort()
			metrics.MidfillAborted()
			log.Printf("并行前沿交付失败: %v", logging.SafeErr(err))
			return true
		}
		<-ownerDone
		if active {
			frontier, delivered := loop.frontiers()
			if err := area.cleanup(); err != nil {
				budget.quarantineGeneration(gen.ID())
				abort()
				return true
			}
			admission.retire()
			globalGenerationManager.retireGeneration(gen.ID())
			ng, na, nadm, nb, nloop, nerr := g.parNewGeneration(part, out, flusher, &lastOut,
				total, chunk, flushUntil, hold, n, frontier, delivered)
			if nerr != nil {
				abort()
				log.Printf("P3 交接提交后建新代失败: %v", logging.SafeErr(nerr))
				return true
			}
			gen, area, admission, budget, loop = ng, na, nadm, nb, nloop
			// §3.7：接管换源后样本窗口从零重建，预取/候选流量不混入。
			hoSW.resetForOwnerPromotion()
			// Probe 缓冲与候选正文经 OwnerPromotion 窗口转直供，禁双做。
			if err := g.parConsumeHandover(hoCtrl, loop, hoSW, func(off int64, b []byte) {
				owner := newBufferOwner(gen.ID(), globalGenerationManager.validID)
				if owner.reserve(gen.ID()) {
					owner.decide(gen.ID(), bufDirectDelivery)
				}
			}); err != nil {
				// T11 策略 B：候选正文失败后从前沿新建 generation 并重派后方段。
				if !errors.Is(err, errFrontierCandidate) || watchCtx.Err() != nil {
					abort()
					return true
				}
				hoCtrl.StopProbe()
				front, _ := loop.frontiers()
				rebuilt, rerr := g.parRebuildFromFrontier(watchCtx, plan, srcs, total, chunk,
					flushUntil, hold, part, out, flusher, &lastOut, front, task)
				if rerr != nil {
					abort()
					log.Printf("P3 候选正文失败且策略 B 重建失败: %v", logging.SafeErr(rerr))
					return true
				}
				loop = rebuilt
				hoCtrl.stats.Rebuilds.Add(1)
				p3Observability.Rebuild.Add(1)
			}
		}
	} else {
		buf := make([]byte, deliveryBlockSize)
		var got int64
		for got < firstLen {
			nr, rerr := resp0.Body.Read(buf)
			if nr > 0 {
				// 第 0 段 Owner 交付块改经交付循环：边读边写（T18），
				// flushUntil 扣留与 .part 唯一 writer 语义由交付循环保证。
				if werr := loop.submitOwnerBlock(buf[:nr], got); werr != nil {
					resp0.Body.Close()
					abort()
					if r.Context().Err() == nil {
						log.Printf("并行填充：交付第 0 段失败，断开: %v", logging.SafeErr(werr))
					}
					return true // 客户端走了，不落缓存（分片是乱序的，留下也没法续）
				}
				got += int64(nr)
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				clientGone := r.Context().Err() != nil
				resp0.Body.Close()
				abort()
				if !clientGone {
					atomic.AddInt32(&stats[0].fail, 1)
				}
				log.Printf("并行填充：第 0 段中断 %s: %v", srcs[0].name, logging.SafeErr(rerr))
				return true
			}
		}
		resp0.Body.Close()
		if got != firstLen {
			clientGone := r.Context().Err() != nil
			abort()
			if !clientGone {
				atomic.AddInt32(&stats[0].fail, 1)
			}
			log.Printf("并行填充：第 0 段长度不符，期望 %d 实得 %d", firstLen, got)
			return true
		}
		atomic.AddInt32(&stats[0].ok, 1)

		// 预取段 Eligible 后按序经交付循环提交，保证字节流从头连续。
		if err := loop.deliverInOrder(); err != nil {
			abort()
			metrics.MidfillAborted() // 已写出前若干段，只能让响应异常截断
			log.Printf("并行填充：按序交付失败，断开连接: %v", logging.SafeErr(err))
			return true
		}
	}
	wg.Wait()

	// 整份校验：只有它能把「每片都成功、拼起来是错的」这种情况拦下来。
	if _, err := part.Seek(0, io.SeekStart); err != nil {
		drop()
		log.Printf("并行填充：回读 .part 失败: %v", logging.SafeErr(err))
		return true
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, part); err != nil {
		drop()
		log.Printf("并行填充：哈希失败: %v", logging.SafeErr(err))
		return true
	}
	sha := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(sha, plan.ExpectSHA) {
		g.verifyFail.Add(1)
		var failSrc *fetchTarget
		if len(srcs) == 1 {
			failSrc = &srcs[0].t
		}
		g.recordIntegrityFailure(plan, sha, failSrc)
		drop()
		// 拼错只证明「组合」错了：单源才归因记失败，
		// 多源时不动评分，免得正常源被熔断。
		if len(srcs) == 1 {
			g.reportSource(plan.Sched(), srcs[0].t, false, time.Since(start), scheduler.Hint{Stage: "fetch", ErrKind: "hash"})
		}
		log.Printf("并行填充：整份校验失败，不入缓存：期望 %s 实得 %s (%s)", plan.ExpectSHA, sha, parNames(srcs))
		return true
	}

	// 哈希对了，把扣住的尾巴补齐；客户端这才拿到完整长度。
	if err := loop.deliverTail(); err != nil {
		abort()
		log.Printf("并行填充：补发尾部失败: %v", logging.SafeErr(err))
		return true
	}

	ok = true // 分片全到齐且整份哈希对上：这条任务算成功
	part.Close()
	partPath, _ := g.cache.PartialPaths(plan.CacheKey)
	unlock := g.cache.LockBlob(sha)
	if _, err := g.cache.Commit(partPath, sha); err != nil {
		unlock()
		g.cache.DropPartial(plan.CacheKey)
		log.Printf("并行填充：落盘失败: %v", logging.SafeErr(err))
		return true
	}
	e := store.CacheEntry{
		Key:          plan.CacheKey,
		SHA256:       sha,
		Size:         total,
		ContentType:  ctype,
		ETag:         resp0.Header.Get("ETag"),
		LastModified: resp0.Header.Get("Last-Modified"),
		Upstream:     plan.Upstream.String(),
		CreatedAt:    g.now().Unix(),
		TTL:          int64(plan.TTL.Seconds()),
		Verify:       store.VerifyVerified,
	}
	err = g.st.CachePut(e)
	unlock()
	if err != nil {
		log.Printf("并行填充：写索引失败 %s: %v", logging.SanitizeKey(plan.CacheKey), logging.SafeErr(err))
	} else {
		g.recordBlobProvenance(e.SHA256, plan)
	}
	g.cache.DropPartial(plan.CacheKey)
	g.st.RecordTraffic(store.TrafficFill, store.KindOfKey(plan.CacheKey), total)
	// 按每台源实际供的段数记账：一段没供上的记失败，
	// 供过且没出错的才记成功。
	for i := range srcs {
		switch {
		case atomic.LoadInt32(&stats[i].fail) > 0:
			g.reportSource(plan.Sched(), srcs[i].t, false, time.Since(start),
				scheduler.Hint{Code: int(atomic.LoadInt32(&stats[i].code)), Mode: "parallel", Stage: "fetch"})
		case atomic.LoadInt32(&stats[i].ok) > 0:
			// 并行分片成功拿到的是 206，不是 200；不记的话这条成功事件
			// 在 429 率的分母里就不存在了。
			g.reportSource(plan.Sched(), srcs[i].t, true, time.Since(start),
				scheduler.Hint{Code: http.StatusPartialContent, Mode: "parallel", Stage: "fetch"})
		}
	}
	log.Printf("并行填充完成：%s %d 字节，%d 段 × %d 源，用时 %s%s", logging.SanitizeKey(plan.CacheKey), total, n, len(srcs),
		time.Since(start).Round(time.Millisecond), parSpeedNote(srcs, stats))
	return true
}

// tailHold 返回要扣住的字节数：总量的八分之一，最多 1MB。
// 小文件扣得少，大文件封顶，延迟只落在最后一个校验上。
func tailHold(total int64) int64 {
	if total <= 0 {
		return 0
	}
	h := total / 8
	if h > 1<<20 {
		h = 1 << 20
	}
	return h
}

type parStat struct {
	ok, fail int32
	code     int32 // 最后一次非 206 的状态码，用来区分「限流」和「坏了」
	// 已完成段的实测吞吐，用来把木桶里最矮那块板换掉。
	bytes, nanos int64
}

// sourceSpeed 返回这台源的实测吞吐（MB/s）；没有样本时返回 0。
func sourceSpeed(stats []parStat, j int) float64 {
	b, ns := atomic.LoadInt64(&stats[j].bytes), atomic.LoadInt64(&stats[j].nanos)
	if b <= 0 || ns <= 0 {
		return 0
	}
	return float64(b) * 1e9 / (float64(ns) * 1048576)
}

// preflightStatusIsSourceFailure：reportSource(false) 会推熔断、拉长冷却，
// 只有「源真不可用」才触发。鉴权/404/能力缺失/Range 不满足都只是不匹配。
func preflightStatusIsSourceFailure(status int) bool {
	switch status {
	case http.StatusRequestTimeout, // 408 临时超时
		http.StatusTooManyRequests: // 429 限流：现在别再来，冷却正是要的效果
		return true
	case http.StatusNotImplemented, // 501 没实现这个能力
		http.StatusHTTPVersionNotSupported,       // 505 协议版本不兼容
		http.StatusVariantAlsoNegotiates,         // 506 内容协商配置错，换请求头可解
		http.StatusLoopDetected,                  // 508 上游自己成环，配置问题不是负载
		http.StatusNotExtended,                   // 510 要求扩展策略，能力缺失
		http.StatusNetworkAuthenticationRequired: // 511 需要先过认证门户
		return false
	}
	// 425（Too Early）不记：它只是「重放一遍」的提示，不代表源坏了。
	// 其余 5xx（500/502/503/504/507）算服务端异常。
	return status >= 500 && status <= 599
}

// parPreflight 用 1 字节 Range 探测各源支持分片、总长一致。
// 官方源排最前，总长以它为准，镜像报的只用于核对。
// 各源同时探：串行探 3 台，客户端就得等到最后一台回来才有第一滴数据。
// parProbeTimeout 限制预检总时长。探测只取 1 字节，正常源 1s 内必回；
// 官方源被墙时曾经把首包拖满 20s 的连接超时。
var parProbeTimeout = 5 * time.Second

func (g *Gateway) parPreflight(ctx context.Context, plan *adapter.Plan, targets []fetchTarget, timeout time.Duration) ([]parSource, int64) {
	ordered := make([]fetchTarget, 0, len(targets))
	for _, t := range targets {
		if t.u.String() == plan.Upstream.String() {
			ordered = append(ordered, t)
		}
	}
	for _, t := range targets {
		if t.u.String() != plan.Upstream.String() {
			ordered = append(ordered, t)
		}
	}
	n := len(ordered)
	// 分片只用 Workers 台，但预检要多探几台：默认源池里排第 5 位之后的
	// 优质源（比如南京大学 GHCR）否则永远进不了候选。
	if max := g.par.Workers * 2; n > max {
		n = max
	}
	if n == 0 {
		return nil, -1
	}

	// 预检必须有时长上限：官方源不可达时它会一直等满 ResponseHeaderTimeout
	// （20s），而响应头要等预检结束才写，用户看到的就是「点了没反应」。
	if timeout <= 0 {
		timeout = parProbeTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type probeResult struct {
		idx int
		p   parProbe
	}
	results := make(chan probeResult, n)
	// 分母：每轮进入预检的目标数。没有它，capped 只是分子，算不出任何比例。
	metrics.PreflightTargets(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			t := ordered[i]
			// 已知不支持 Range 的源不发探测：负缓存命中时既省网络也省名额。
			// 这一步必须在 acquirePreflight 之前，否则它照样占一个 permit，
			// 把名额从真正未知的源手里抢走。
			if g.rangeKnownOff(t) {
				metrics.PreflightSkippedReason("known_off")
				results <- probeResult{idx: i, p: parProbe{}}
				return
			}
			if ctx.Err() != nil {
				metrics.PreflightSkippedReason("cancelled")
				results <- probeResult{idx: i, p: parProbe{}}
				return
			}
			// 预检有全局在途上限：拿不到就跳过这台源，不占着名额排队。
			if !g.acquirePreflight() {
				// 取消与容量不足是两回事：取消不记 capped。
				if ctx.Err() != nil {
					metrics.PreflightSkippedReason("cancelled")
				} else {
					metrics.PreflightCapped()
				}
				results <- probeResult{idx: i, p: parProbe{src: parSource{t: t}}}
				return
			}
			defer g.releasePreflight()
			p := g.probeTarget(ctx, plan, t)
			results <- probeResult{idx: i, p: p}
		}(i)
	}

	out := make([]parProbe, n)
	received := make([]bool, n)
	receivedCount := 0
	earlyStopped := false
	var graceTimer *time.Timer
	var graceCh <-chan time.Time
	stopRemaining := func() {
		if earlyStopped {
			return
		}
		earlyStopped = true
		cancel()
		graceTimer = time.NewTimer(250 * time.Millisecond)
		graceCh = graceTimer.C
	}
	defer func() {
		if graceTimer != nil {
			graceTimer.Stop()
		}
	}()

	consistentTotal := int64(-1)
	consistentCount := 0
	mirrorOKCount := 0
	for receivedCount < n {
		select {
		case r := <-results:
			out[r.idx] = r.p
			received[r.idx] = true
			receivedCount++
			if r.p.ok && r.p.total > 0 {
				if ordered[r.idx].u.String() != plan.Upstream.String() {
					mirrorOKCount++
				}
				if consistentTotal < 0 {
					consistentTotal = r.p.total
					consistentCount = 1
				} else if r.p.total == consistentTotal {
					consistentCount++
				}
				// 两台镜像都确认过同一总长时才早停：只看任意两台会把唯一
				// 后备镜像当慢源丢弃，分片失败时无可用镜像只能回官方。
				if mirrorOKCount >= 2 && consistentCount >= 2 {
					stopRemaining()
				} else if r.p.total < g.par.MinSize || r.p.total > g.limitFor(plan) {
					stopRemaining()
				}
			}
			if receivedCount == n {
				break
			}
		case <-ctx.Done():
			if !earlyStopped {
				stopRemaining()
			}
			if receivedCount == n {
				break
			}
			select {
			case r := <-results:
				out[r.idx] = r.p
				received[r.idx] = true
				receivedCount++
			case <-graceCh:
				goto harvested
			}
		case <-graceCh:
			goto harvested
		}
	}
harvested:
	if earlyStopped {
		for i := range received {
			if !received[i] {
				metrics.PreflightProbe("cancelled")
				out[i] = parProbe{}
			}
		}
	}

	// 写回 Range 结论后让调度候选缓存失效：orderN 返回的是值拷贝，只改
	// 本次请求的 Candidate 影响不到缓存里的旧 RangeAt，后续请求在 ListTTL
	// 内还会继续按旧值重探。整轮只失效一次——8 台源各失效一次会把下一次
	// 请求的候选重建（实测 200–380ms）放大成 8 次。
	for i := range out {
		if out[i].wrote {
			if g.sched != nil {
				g.sched.InvalidateCandidates()
			}
			break
		}
	}

	var srcs []parSource
	total := int64(-1)
	for _, p := range out {
		if !p.ok || p.total <= 0 {
			continue
		}
		if total < 0 {
			total = p.total
		} else if p.total != total {
			// 两台源说的总长不一样：不是同一个对象，拼起来必错。
			// 版本不一致是镜像缓存滞后，不是源故障，同样不降权。
			log.Printf("并行填充：%s 报的总长 %d 与 %d 不符，排除", p.src.name, p.total, total)
			continue
		}
		srcs = append(srcs, p.src)
	}
	return srcs, total
}

// probeTarget 探一台源：能不能给 1 字节 Range，对象总长多少。
func (g *Gateway) probeTarget(ctx context.Context, plan *adapter.Plan, t fetchTarget) parProbe {
	// 上次已判定不做 Range（HubProxy 这类整层转发的反代）且结论没过期时，
	// 预检只会让它把整个层再传一遍，直接跳过。
	//
	// 这里是防御性复查：正常路径已由 parPreflight 在取 permit 之前判过并记了
	// 一个 skipped 桶，所以本分支在预检轮次里不可达、刻意不重复计数。
	// 直接调用 probeTarget 的测试/新调用方不走轮次分母，也不需要桶。
	if g.rangeKnownOff(t) {
		return parProbe{}
	}
	st := time.Now()
	resp, err := g.rangeReq(ctx, plan, t.u, 0, 0, sourceIDFor(t), logicalHostFor(t, plan))
	if err != nil {
		// 连不上、超时才算源故障；本次任务被取消则中性。
		if ctx.Err() != nil {
			metrics.PreflightProbe("cancelled")
			return parProbe{}
		}
		metrics.PreflightProbe("transport_fail")
		g.reportSourceError(plan.Sched(), t, err, time.Since(st), scheduler.Hint{Stage: "probe"})
		return parProbe{}
	}
	start, _, tot, perr := parseContentRange(resp.Header.Get("Content-Range"))
	ctype := resp.Header.Get("Content-Type")
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		// 不是 206：可能是不支持 Range（200）、认证/权限、对象不存在、
		// 限流或服务端异常。只有最后一类才记源故障。
		if ctx.Err() == nil && preflightStatusIsSourceFailure(resp.StatusCode) {
			// 429 的 Retry-After 交给调度器：源自己说了等多久，比固定退避准。
			// 解析不出来就是 0，退回本地退避。
			ra := time.Duration(0)
			if resp.StatusCode == http.StatusTooManyRequests {
				ra = retryAfterHeader(resp.Header)
				if ra > 0 {
					log.Printf("并行填充：%s 限流，Retry-After=%s", t.u.Host, ra)
				}
			}
			g.reportSource(plan.Sched(), t, false, time.Since(st), scheduler.Hint{RetryAfter: ra, Code: resp.StatusCode, Mode: "chunk", Stage: "probe"})
		}
		if resp.StatusCode == http.StatusOK && resp.Header.Get("Content-Range") == "" {
			// 200 全量 = 明确不认 Range，记下来免得下次再白拉一遍。
			metrics.PreflightProbe("no_range")
			log.Printf("并行填充：%s 不参与分片（HTTP %d，Content-Range=%q）",
				t.u.Host, resp.StatusCode, resp.Header.Get("Content-Range"))
			return parProbe{wrote: g.noteRangeCap(t, 0)}
		}
		metrics.PreflightProbe("http_fail")
		log.Printf("并行填充：%s 不参与分片（HTTP %d，Content-Range=%q）",
			t.u.Host, resp.StatusCode, resp.Header.Get("Content-Range"))
		return parProbe{}
	}
	if perr != nil || start != 0 || tot <= 0 {
		// 回了 206 却给不出合法的 Content-Range：这不是「没有 Range 能力」，
		// 是协议响应本身有问题，按源故障记。
		metrics.PreflightProbe("bad_range")
		if ctx.Err() == nil {
			g.reportSource(plan.Sched(), t, false, time.Since(st), scheduler.Hint{Code: resp.StatusCode, Mode: "chunk", Stage: "probe"})
		}
		log.Printf("并行填充：%s 返回异常 Range 响应（Content-Range=%q）",
			t.u.Host, resp.Header.Get("Content-Range"))
		return parProbe{}
	}
	// 预检只证明「支持 Range」，不代表这次真的传成功，不记成功样本。
	metrics.PreflightProbe("range_ok")
	return parProbe{src: parSource{t: t, name: parName(t), ctype: ctype}, total: tot, ok: true, wrote: g.noteRangeCap(t, 1)}
}

// starTooSlow 判断星标源是否持续慢：最近 3 次真实单流下载都低于 4MB/s。
// 样本不够就返回 false —— 没有真实数据时一律信星标源走单流。
func (g *Gateway) starTooSlow(plan *adapter.Plan, c *scheduler.Candidate) bool {
	if g.st == nil {
		return false
	}
	limit := g.par.DegradeMBps * 1024
	if limit <= 0 {
		limit = 4 * 1024
	}
	v := g.st.RecentProxySpeeds(c.ID, plan.Kind, 3)
	if len(v) < 3 {
		// 整份样本还没攒够时，用下载过程中的窗口测速兜底：
		// 最近 10 分钟连着 3 次窗口都慢，也算这台源现在慢。
		live := g.st.RecentLiveSpeeds(c.ID, plan.Kind, time.Now().Add(-10*time.Minute).Unix(), 3)
		if len(live) < 3 {
			return false
		}
		for _, s := range live {
			if s >= limit {
				return false
			}
		}
		return true
	}
	for _, s := range v {
		if s >= limit {
			return false
		}
	}
	return true
}

// allowParallelNow 控制降级后的冷却：切到并行后至少跑 30 分钟，
// 之后放一次单流试探；试探还慢就再并行一个周期。
func (g *Gateway) allowParallelNow(id int64) bool {
	now := time.Now()
	g.degradeMu.Lock()
	defer g.degradeMu.Unlock()
	since, ok := g.degradeAt[id]
	if !ok {
		g.degradeAt[id] = now
		return true
	}
	hold := g.par.DegradeHold
	if hold <= 0 {
		hold = 30 * time.Minute
	}
	if now.Sub(since) < hold {
		return true
	}
	if p, ok := g.probeAt[id]; ok && now.Sub(p) < hold {
		return true
	}
	// 冷却到了，放一次单流试探，等下个周期再用新样本判断。
	g.probeAt[id] = now
	delete(g.degradeAt, id)
	return false
}

// rangeKnownOff 判断这台源上次是否已判定不支持 Range，且结论还没过期。
func (g *Gateway) rangeKnownOff(t fetchTarget) bool {
	if t.c == nil || t.c.RangeCap != 0 || g.par.RangeTTL <= 0 || t.c.RangeAt <= 0 {
		return false
	}
	return time.Since(time.Unix(t.c.RangeAt, 0)) < g.par.RangeTTL
}

// rangeCapFresh 判断上次的 Range 预检结论是否还在有效期内。
// at<=0 表示没有时间戳（源恢复 usable 时 SetStatusLive 会把它清零），
// 这种情况一律按「过期」处理，必须重新写回，否则负缓存永远不生效。
func (g *Gateway) rangeCapFresh(at int64) bool {
	return at > 0 && g.par.RangeTTL > 0 && time.Since(time.Unix(at, 0)) < g.par.RangeTTL
}

// noteRangeCap 把预检结论写回源表，返回是否真的写了库。
//
// 写库条件不能只看 cap 是否变化：SetStatusLive 在源重新变成 usable 时会把
// range_at 归零（强制重新探测，语义正确），此时 cap 仍是 0；只比 cap 就会
// 永远补不上时间戳，rangeKnownOff 也永远不生效，于是每次冷拉都重探同一批
// 根本不认 Range 的源。cap=1 不需要刷新时间戳：rangeKnownOff 只消费 cap=0。
func (g *Gateway) noteRangeCap(t fetchTarget, cap int) bool {
	if g.st == nil || t.c == nil {
		return false
	}
	c := t.c
	need := c.RangeCap != cap
	// RangeTTL<=0 表示「每次预检都探」：此时 range_at 没有任何读者，
	// 写它只会让每轮预检都触发一次候选缓存失效（重建 200–380ms）。
	if !need && cap == 0 && g.par.RangeTTL > 0 {
		need = !g.rangeCapFresh(c.RangeAt)
	}
	if !need {
		return false
	}
	now := time.Now().Unix()
	if err := g.st.SetRangeCap(c.ID, cap); err != nil {
		// 写库失败不能伪装成本地已持久化：保持原值，下次预检再试。
		log.Printf("并行填充：写回 Range 能力失败 id=%d cap=%d: %v", c.ID, cap, logging.SafeErr(err))
		return false
	}
	c.RangeCap, c.RangeAt = cap, now
	return true
}

// parProbe 一台源的预检结果。
type parProbe struct {
	src   parSource
	total int64
	ok    bool
	// wrote 表示本次探测写回了 Range 能力结论，调用方据此让候选缓存失效。
	wrote bool
}

// decline 记一次「本来可以并行但条件不满足」，并把原因写进日志。
// 这类日志只在请求带可信摘要时出现，量很小，值得留。
func (g *Gateway) decline(reason string) {
	g.parFalls.Add(1)
	log.Printf("并行填充：退回单流（%s）", reason)
}

func (g *Gateway) reportSource(kind string, t fetchTarget, ok bool, d time.Duration, hints ...scheduler.Hint) {
	if t.c == nil {
		return
	}
	o := scheduler.OutcomeFail
	if ok {
		o = scheduler.OutcomeOK
	}
	// 中性结果：404/410 是「没这个文件」，401/403 是「没资格问」。
	// 它们既不是成功也不是源故障——照旧换源，但不建粘性、不进冷却、不进 429 率分母。
	if ok && len(hints) > 0 {
		switch code := hints[0].Code; {
		case isMiss(code):
			o = scheduler.OutcomeMiss
		case isAuthDenied(code):
			o = scheduler.OutcomeAuth
		}
	}
	g.sched.ReportOutcome(kind, *t.c, o, d, hints...)
}

// parChunk 取一段写进指定的落盘后端（基线调用方传共享 .part）。
// 顺序是：分到的源 → 其它参与分片的镜像源 → 官方源。
// 分片失败只换这一段，不整份重来；只有分到的那台源失败才记它的账，
// 借用别的源成功算那台源的功劳，借用后仍失败不记（不是它接的活）。
func (g *Gateway) parChunk(ctx context.Context, plan *adapter.Plan, src parSource, srcs []parSource, idx int,
	off, length, total int64, part *os.File, stats []parStat, task *liveTask) error {
	return g.parChunkInto(ctx, plan, src, srcs, idx, off, length, total, part, off, stats, task)
}

// parChunkInto 是 P2-A 的统一分片下载入口：dst 可以是临时区段文件（Worker，
// dstOff=0）或既有调用方的 .part（dstOff=off）；文件游标永不共享。
func (g *Gateway) parChunkInto(ctx context.Context, plan *adapter.Plan, src parSource, srcs []parSource, idx int,
	off, length, total int64, dst io.WriterAt, dstOff int64, stats []parStat, task *liveTask) error {
	type attempt struct {
		u           *url.URL
		idx         int  // -1 = 官方源
		blame       bool // 失败是否归因到这台源
		sourceID    int64
		logicalHost string
	}
	atts := []attempt{{u: src.t.u, idx: idx, blame: true, sourceID: sourceIDFor(src.t), logicalHost: logicalHostFor(src.t, plan)}}
	for j := range srcs {
		// 官方源在 srcs 里也有一席（预检会把它算进去），但换源时它必须垫底：
		// 否则「官方排在第一位」就等于每段失败都直接回慢路。
		if j == idx || srcs[j].t.u.String() == src.t.u.String() || srcs[j].t.u.String() == plan.Upstream.String() {
			continue
		}
		atts = append(atts, attempt{u: srcs[j].t.u, idx: j, sourceID: sourceIDFor(srcs[j].t), logicalHost: logicalHostFor(srcs[j].t, plan)})
	}
	if src.t.u.String() != plan.Upstream.String() {
		atts = append(atts, attempt{u: plan.Upstream, idx: -1, logicalHost: plan.LogicalHost})
	}

	var last error
	fw, _ := dst.(*frontierWriter)
	for _, a := range atts {
		if fw != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			t := fetchTarget{u: a.u}
			if a.idx >= 0 {
				t = srcs[a.idx].t
			}
			fw.attempt(t)
		}
		// 借用别的源先占它的并发名额：否则最快的源会被打成最慢。
		// 名额与在途都由 chunkLease 记账，所有出口走 finish()。
		var cl *chunkLease
		if a.idx >= 0 {
			if c := srcs[a.idx].t.c; c != nil {
				var aerr error
				cl, aerr = g.openChunkLease(ctx, srcs[a.idx].t)
				if aerr != nil {
					// 名额有限等待超时只是「这台源此刻没空」，不是段失败：
					// 直接换下一个源，别让一个慢源把整份传输掐断。
					if ctx.Err() == nil && errors.Is(aerr, scheduler.ErrLeaseWaitTimeout) {
						metrics.ParFillLeaseTimeout()
						last = aerr
						continue
					}
					return aerr
				}
			}
		}
		// t0 必须在这里：排在上面会把「等并发名额」的时间算进源速度，
		// 让最快的源显示成最慢的，AIMD 据此降速就形成了负反馈。
		t0 := time.Now()
		// 每次上游尝试都有独立的 Attempt Context：Reclaim 只取消这一次尝试，
		// 不影响同分片的重试，也不复用客户端请求的 Context。
		actx, acancel := context.WithCancel(ctx)
		if cl != nil {
			if !cl.bindAttempt(actx, acancel) {
				// 名额在登记前已被回收：不拨号。
				acancel()
				cl.finish(nil)
				return fmt.Errorf("名额已被回收，放弃分片: %w", context.Canceled)
			}
		}
		var resume int64
		if fw != nil {
			resume = fw.cursor
		}
		resp, err := g.rangeReq(actx, plan, a.u, off+resume, off+length-1, a.sourceID, a.logicalHost)
		if err != nil {
			acancel()
			cl.finish(nil)
			if ctx.Err() == nil {
				log.Printf("分片请求失败: 源=%s range=%d-%d err=%v", a.u.Host, off, off+length-1, err)
			}
			if a.blame && ctx.Err() == nil && !IsNeutralEgressError(err) {
				atomic.AddInt32(&stats[a.idx].fail, 1)
				if src.t.c != nil {
					g.sched.Observe(src.t.c.ID, 0, 0, false, 0)
				}
			}
			last = err
			continue
		}
		// finish 是成功/短读/写盘失败三条出口的统一结算点：
		// 有 chunkLease 时由它 Close（retire + Release + done），
		// 没有名额时（官方源 fallback、源被删、无调度器）直接关原始 Body。
		finish := func() {
			// 先结算 Body（否则取消 Context 会打断连接复用），再收尾 Attempt。
			cl.finish(resp.Body)
			acancel()
		}
		start, end, tot, perr := parseContentRange(resp.Header.Get("Content-Range"))
		if resp.StatusCode != http.StatusPartialContent || perr != nil || start != off+resume || (fw != nil && end != off+length-1) || tot != total {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			finish()
			log.Printf("分片响应异常: 源=%s range=%d-%d status=%d content-range=%q content-length=%d",
				a.u.Host, off, off+length-1, resp.StatusCode, resp.Header.Get("Content-Range"), resp.ContentLength)
			if a.blame && ctx.Err() == nil {
				atomic.AddInt32(&stats[a.idx].fail, 1)
				atomic.StoreInt32(&stats[a.idx].code, int32(resp.StatusCode))
			}
			last = fmt.Errorf("分段响应对不上：%s 返回 %d %q", a.u.Host, resp.StatusCode, resp.Header.Get("Content-Range"))
			continue
		}
		if cl != nil {
			if err := cl.attach(resp); err != nil {
				// Activate 失败说明名额状态已失效，不是源的问题：本段放弃。
				// attach 内部已经关掉原始 Body。
				acancel()
				cl.finish(nil)
				return err
			}
		}
		dw := &diskWriter{w: io.NewOffsetWriter(dst, dstOff+resume)}
		n, cerr := io.Copy(dw, io.LimitReader(resp.Body, length-resume))
		finish()
		if dw.err != nil {
			// 写自己的 .part 失败：盘的问题，换源重试也一样。
			return local(fmt.Errorf("写分片失败: %w", dw.err))
		}
		if cerr != nil || n != length-resume {
			if ctx.Err() == nil {
				log.Printf("分片短读: 源=%s range=%d-%d got=%d want=%d err=%v",
					a.u.Host, off, off+length-1, n, length, cerr)
			}
			if a.blame && ctx.Err() == nil {
				atomic.AddInt32(&stats[a.idx].fail, 1)
			}
			if cerr != nil {
				last = cerr
			} else {
				last = fmt.Errorf("%s 少给了 %d 字节", a.u.Host, length-n)
			}
			continue
		}
		if a.idx >= 0 {
			atomic.AddInt32(&stats[a.idx].ok, 1)
			atomic.AddInt64(&stats[a.idx].bytes, n)
			atomic.AddInt64(&stats[a.idx].nanos, int64(time.Since(t0)))
			if c := srcs[a.idx].t.c; c != nil {
				// 分片是带宽控制器最准的样本：字节数和耗时都真实。
				g.sched.Observe(c.ID, n, time.Since(t0), true, resp.StatusCode)
				metrics.SourceBytes(c.ID, plan.Kind, n)
			}
			task.addSource(a.idx, n, true)
		}
		return nil
	}
	if last == nil {
		last = fmt.Errorf("没有可用源")
	}
	log.Printf("分片放弃: range=%d-%d 尝试=%d 台源 last=%v", off, off+length-1, len(atts), last)
	return last
}

// probeSettlementMode 区分结算语义：AUTO 保留既有 Parallel/恢复/预检路径的
// “读满即成功”行为；DEFERRED 供 3.5.36 A1 显式延迟结算（读满不等于内容验证通过）。
type probeSettlementMode int

const (
	probeSettleAuto probeSettlementMode = iota
	probeSettleDeferred
)

type probeSettlementScheduler interface {
	ReleaseProbe(kind string, c *scheduler.Candidate)
	SettleProbe(kind string, c *scheduler.Candidate, ok bool)
}

// probeSettlingBody 把直连派发的探测结算延后到正文真正读完：
// 头部 200/206 不等于成功，短读/协议错必须按失败结算；Close 时仍未读完
// 视为失败，绝不提前删除熔断或延长冷却。
type probeSettlingBody struct {
	io.ReadCloser
	sched  probeSettlementScheduler
	kind   string
	cand   *scheduler.Candidate
	ctx    context.Context
	remain int64
	known  bool
	mode   probeSettlementMode
	mu     sync.Mutex // 保护 done/remain：Read 与 Close 并发时结算 exactly-once
	done   bool
}

// settle 是唯一的结算入口，mutex 保护检查—置位，保证 exactly-once。
// neutral=true 表示调用方已判定为主动放弃/客户端取消，按中性释放，不记失败。
func (b *probeSettlingBody) settle(ok, neutral bool) {
	b.mu.Lock()
	if b.done {
		b.mu.Unlock()
		return
	}
	b.done = true
	b.mu.Unlock()
	if neutral || (b.mode == probeSettleAuto && b.ctx != nil && b.ctx.Err() != nil) {
		// 取消/共享截止导致的短读不是源故障：只归还资格，不结算失败。
		b.sched.ReleaseProbe(b.kind, b.cand)
		return
	}
	b.sched.SettleProbe(b.kind, b.cand, ok)
}

// settleLegacy 保留旧调用点（AUTO 模式）的行为。
func (b *probeSettlingBody) settleLegacy(ok bool) { b.settle(ok, false) }

func (b *probeSettlingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.mu.Lock()
	if b.remain > 0 {
		b.remain -= int64(n)
		if b.remain <= 0 && b.mode == probeSettleAuto {
			b.mu.Unlock()
			b.settleLegacy(true)
			b.mu.Lock()
		}
	}
	// DEFERRED 模式下读满探测段（含 EOF）不得自动成功结算；
	// 成功只在全文完成后的显式结算点发生。
	short := err == io.EOF && !b.done && b.mode == probeSettleAuto
	b.mu.Unlock()
	if short {
		// 已知长度时提前 EOF 就是短读，必须按失败结算。
		b.mu.Lock()
		remain := b.remain
		b.mu.Unlock()
		b.settleLegacy(!b.known || remain <= 0)
	}
	return n, err
}

func (b *probeSettlingBody) Close() error {
	err := b.ReadCloser.Close()
	if b.mode == probeSettleAuto {
		b.mu.Lock()
		done := b.done
		b.mu.Unlock()
		if !done {
			b.settleLegacy(false)
		}
	}
	return err
}

// rangeReq 发一个带 Range 的上游请求。
// 认证由 bearerTransport 使用 context 里的策略快照处理，不按 Host 重新查表。
func (g *Gateway) rangeReq(ctx context.Context, plan *adapter.Plan, u *url.URL, from, to int64, sourceID int64, logicalHost string) (*http.Response, error) {
	return g.rangeReqCand(ctx, plan, u, from, to, sourceID, logicalHost, nil)
}

// rangeReqCand 允许调用方注入自己的候选（如 A1 的 KeepProbe 候选），
// 使 ReserveProbe 与结算使用同一个 Candidate 对象，避免探测令牌泄漏。
func (g *Gateway) rangeReqCand(ctx context.Context, plan *adapter.Plan, u *url.URL, from, to int64, sourceID int64, logicalHost string, injected *scheduler.Candidate) (*http.Response, error) {
	if sc := unified.FromContext(ctx); sc != nil && sc.Exhausted() {
		return nil, &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
	}
	ctx = withScopeCancel(ctx)
	ctx, err := g.withRegistryPolicy(ctx, plan, sourceID, logicalHost, logicalHost, u)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mirror-lens/"+Version+" (+https://github.com/zggnh12345/mirror-lens)")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to))
	for k, vs := range plan.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	// L1-F1：分片/预检也是真实派发，必须走同一半开探测闸门。
	cand := injected
	if cand == nil && sourceID != 0 && g.sched != nil {
		cand = &scheduler.Candidate{ID: sourceID}
	}
	if cand != nil && sourceID != 0 && g.sched != nil {
		if !g.sched.ReserveProbe(ctx, plan.Sched(), cand) {
			return nil, errProbeBusy
		}
	}
	kind := plan.Sched()
	resp, err := g.cli.Do(req)
	if cand != nil {
		switch {
		case err != nil:
			g.sched.ReleaseProbe(kind, cand)
			// 令牌已归还：必须同步清除候选上的副本，避免后续以失效令牌
			// 上报被判 token_mismatch 而丢失真实故障记账。
			cand.ProbeTok = 0
		case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent:
			// 头部成功只代表可以开始读；结算留到正文读完/短读/关闭。
			resp.Body = &probeSettlingBody{
				ReadCloser: resp.Body,
				sched:      g.sched,
				kind:       kind,
				cand:       cand,
				ctx:        ctx,
				remain:     resp.ContentLength,
				known:      resp.ContentLength >= 0,
			}
		default:
			g.sched.ReleaseProbe(kind, cand)
			cand.ProbeTok = 0
		}
	}
	return resp, err
}

func parName(t fetchTarget) string {
	if t.c != nil {
		return t.c.Name
	}
	return "官方"
}

func parNames(srcs []parSource) []string {
	out := make([]string, 0, len(srcs))
	for _, s := range srcs {
		out = append(out, s.name)
	}
	return out
}

// ParallelStats 给面板用。
func (g *Gateway) ParallelStats() map[string]int64 {
	if g == nil {
		return nil
	}
	return map[string]int64{
		"fills":     g.parFills.Load(),
		"bytes":     g.parBytes.Load(),
		"fallbacks": g.parFalls.Load(),
	}
}

// parSpeedNote 把每台源的实测吞吐拼成一句，出问题时一眼看出是谁拖的。
func parSpeedNote(srcs []parSource, stats []parStat) string {
	if len(srcs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("（")
	for i := range srcs {
		if i > 0 {
			b.WriteString("，")
		}
		fmt.Fprintf(&b, "%s %.1fMB/s", srcs[i].name, sourceSpeed(stats, i))
	}
	b.WriteString("）")
	return b.String()
}
