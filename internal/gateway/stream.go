package gateway

import (
	"context"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// streamHandoverProbeLine 是 *handoverProbe 的接线侧适配器：把具体 worker 句柄
// 转为控制器的 handoverProbeLine 接口。对 probe 的全部写操作经此收敛为命令，
// 控制器不接触 *handoverProbe 类型。
type streamHandoverProbeLine struct{ h *handoverProbe }

func (v streamHandoverProbeLine) State() int32               { return v.h.state.Load() }
func (v streamHandoverProbeLine) Ready() bool                { return v.h.ready.Load() }
func (v streamHandoverProbeLine) Chunks() <-chan upChunk     { return v.h.ch }
func (v streamHandoverProbeLine) Done() <-chan struct{}      { return v.h.done }
func (v streamHandoverProbeLine) ProbeOffset() int64         { return v.h.probeOffset }
func (v streamHandoverProbeLine) BufferEnd() int64           { return v.h.buffer.end() }
func (v streamHandoverProbeLine) Body() io.ReadCloser        { return v.h.body.Load() }
func (v streamHandoverProbeLine) Cancel() context.CancelFunc { return v.h.cancel }
func (v streamHandoverProbeLine) Target() *fetchTarget {
	// 与基线 tryCompleteHO 一致：cand 原地落到 h.target.c，直接返回 &v.h.target，
	// 避免每次交接提交拷贝 48 B fetchTarget（h.target 在 run/fail 中的读取均早于
	// 提交或与提交互斥，原地改 c 语义等价）。
	if v.h.cand != nil {
		v.h.target.c = v.h.cand
	}
	return &v.h.target
}
func (v streamHandoverProbeLine) ReadyFor(off, bps int64) bool {
	return v.h.readyFor(v.h.ring, off, bps)
}
func (v streamHandoverProbeLine) Activate(off int64) ([]byte, error) { return v.h.activate(off) }
func (v streamHandoverProbeLine) Abandon(reason string)              { v.h.abandon(reason) }
func (v streamHandoverProbeLine) StopAndWait()                       { v.h.stopAndWait() }
func (v streamHandoverProbeLine) AppendRing(off int64, b []byte) error {
	return v.h.ring.append(off, b)
}
func (v streamHandoverProbeLine) ReleaseLease() { v.h.releaseLeaseOnce() }

// streamHandoverWiring 是交接控制器的观测/命令接线状态，只在惰性构造控制器时分配。
// 主循环在 hs != nil 时把 sent/crossSource/rec 的最新值同步进来，避免这些局部量
// 因为接线闭包在编译期逃逸而在普通单源路径上无条件堆分配。
type streamHandoverWiring struct {
	gw            *Gateway
	ctx           context.Context
	plan          *adapter.Plan
	resp          *http.Response
	pm            *cache.PartialMeta
	blobIntegrity bool
	recoveryOwned bool
	have          int64
	cacheable     bool
	sent          int64
	crossSource   bool
	rec           *coldRecovery
}

func (o *streamHandoverWiring) Sent() int64       { return o.sent }
func (o *streamHandoverWiring) CrossSource() bool { return o.crossSource }
func (o *streamHandoverWiring) Exhausted() bool {
	sc := unified.FromContext(o.ctx)
	return sc != nil && sc.Exhausted()
}
func (o *streamHandoverWiring) Eligibility() handoverEligibility {
	return handoverEligibility{
		BlobIntegrity:                 o.blobIntegrity,
		RecoveryOwned:                 o.recoveryOwned,
		RecoveryHealthy:               o.rec != nil && !o.rec.failed && !o.rec.completed,
		Have:                          o.have,
		Cacheable:                     o.cacheable,
		RecoveryCacheControlForbidden: recoveryCacheControlForbidden(o.resp.Header),
		PartialMetaPresent:            o.pm != nil,
	}
}
func (o *streamHandoverWiring) Recovery() handoverRecoveryView {
	if o.rec == nil {
		return handoverRecoveryView{}
	}
	return handoverRecoveryView{Present: true, Healthy: !o.rec.failed && !o.rec.completed, Have: o.rec.have}
}
func (o *streamHandoverWiring) Bucket(t *fetchTarget) int { return o.gw.streamBucket(t) }
func (o *streamHandoverWiring) StartProbe(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) handoverProbeLine {
	h := o.gw.startHandover(ctx, plan, cur, probeOffset, total, sw)
	if h == nil {
		return nil
	}
	return streamHandoverProbeLine{h: h}
}
func (o *streamHandoverWiring) UpdateRecoveryMeta(meta handoverRecoveryMeta) {
	if o.rec != nil {
		o.rec.meta.Mixed = meta.Mixed
		o.rec.meta.LastSourceKind = meta.LastSourceKind
		o.rec.meta.LastSourceID = meta.LastSourceID
		o.rec.meta.LastEndpointID = meta.LastEndpointID
	}
}

var _ handoverObservation = (*streamHandoverWiring)(nil)
var _ handoverCommands = (*streamHandoverWiring)(nil)

// p3AppendFailureHashTakeover 把「Recovery append 失败后的摘要接管」判定抽成
// 可测纯函数：摘要可用 → 返回需补写 hasher 的字节（nil error）；摘要不可用 →
// fail-closed（error != nil，不得发送未经正确摘要管理的数据）。语义不变。
func p3AppendFailureHashTakeover(state []byte, snapErr, unmarshalErr error,
	b []byte, before, have int64) ([]byte, error) {
	if snapErr != nil {
		return nil, snapErr
	}
	if unmarshalErr != nil {
		return nil, unmarshalErr
	}
	_ = state
	if have < before || have-before > int64(len(b)) {
		return nil, fmt.Errorf("append 失败后摘要接管偏移越界: before=%d have=%d len=%d", before, have, len(b))
	}
	return b[have-before:], nil
}

// ServeHTTPProxy 处理 /http/<编码后的完整地址>。
func (g *Gateway) ServeHTTPProxy(w http.ResponseWriter, r *http.Request) {
	g.withAuth(func(w http.ResponseWriter, r *http.Request) { g.serveHTTP(w, r) })(w, r)
}

func (g *Gateway) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "405 只支持 GET/HEAD", http.StatusMethodNotAllowed)
		return
	}
	plan, err := g.httpAd.Plan(r)
	if err != nil {
		noStore(w.Header())
		http.Error(w, "400 "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := g.checkTarget(plan.Upstream, r.Host); err != nil {
		code := statusFor(err)
		markPolicyMissing(w, err)
		http.Error(w, fmt.Sprintf("%d %v", code, err), code)
		return
	}

	// 命中就从盘上切，ServeContent 自己处理 Range 和 HEAD。
	if e, _ := g.st.CacheGet(plan.CacheKey); e != nil && g.fresh(e) {
		g.serveCached(w, r, plan, e, "HIT", true)
		return
	}

	// 客户端只要一段（续传）或只 HEAD：直通不落盘，
	// 先缓存整份再切片只会白占盘。
	if r.Header.Get("Range") != "" || r.Method == http.MethodHead {
		g.passThrough(w, r, plan)
		return
	}

	// 同一个键串行填充：后来的请求等前一个填完再直接读盘，
	// 不会两份字节抢一个文件。
	unlock := g.lockKey(plan.CacheKey)
	defer unlock()
	if e, _ := g.st.CacheGet(plan.CacheKey); e != nil && g.fresh(e) {
		g.serveCached(w, r, plan, e, "HIT", true)
		return
	}
	g.fillStream(w, r, plan)
}

// checkTarget 在发出任何字节之前先判一次目标，别等拨号才发现是内网。
func (g *Gateway) checkTarget(u *url.URL, selfHost string) error {
	if err := g.guard.Check(u); err != nil {
		return err
	}
	if selfHost != "" && strings.EqualFold(u.Host, selfHost) {
		return fmt.Errorf("%w: 不能代理自己", adapter.ErrBadPath)
	}
	return nil
}

func (g *Gateway) fresh(e *store.CacheEntry) bool {
	if e.TTL <= 0 {
		return false
	}
	return g.now().Unix()-e.CreatedAt < e.TTL
}

// lockKey 用引用计数的锁表：否则每个 URL 留一把锁，只增不减。
// 注意不可重入：持锁期间别再对同一个 key 调它。
func (g *Gateway) lockKey(k string) func() {
	return g.locks.Lock(k)
}

// beginFill 给冷对象登记一个填充者：同一 CacheKey 只放一个请求回源。
func (g *Gateway) beginFill(key string) (chan struct{}, bool) {
	g.fillMu.Lock()
	defer g.fillMu.Unlock()
	if ch, ok := g.fillFlights[key]; ok {
		return ch, false
	}
	if g.fillFlights == nil {
		g.fillFlights = make(map[string]chan struct{})
	}
	ch := make(chan struct{})
	g.fillFlights[key] = ch
	return ch, true
}

// endFill 交还填充权并唤醒所有等待者。
func (g *Gateway) endFill(key string, ch chan struct{}) {
	g.fillMu.Lock()
	if g.fillFlights[key] == ch {
		delete(g.fillFlights, key)
	}
	g.fillMu.Unlock()
	close(ch)
}

// fillStream 边下边发；中途断了留下 .part，下次带 If-Range 续。
func (g *Gateway) fillStream(w http.ResponseWriter, r *http.Request, plan *adapter.Plan) {
	// 预算已在进入流式路径前耗尽时直接 503：此时还没写响应头，
	// 不能等到底层 RoundTrip 被拒才回一个笼统的 502。
	if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
		unified.WriteBudgetExhausted(w)
		return
	}
	// 租约持有者随请求走：midFill 同源接管时用它做 Transfer。
	r = r.WithContext(mustHolder(r.Context()))
	prev, _ := g.st.CacheGet(plan.CacheKey)

	var pm *cache.PartialMeta
	pm = g.pickPartial(plan.CacheKey, plan.Upstream)

	// 冷对象只放一个请求回源：热门发布时 N 个客户端同时下同一个包，
	// 不合并的话就是 N 份上游流量，而且互相抢带宽（实测 3 并发 12MB
	// 从 11s 变成 55/78/97s）。后来者等第一个下完，直接读缓存返回。
	// 私有内容不落盘，合并反而会让所有人串行等，所以只合并可缓存的。
	if prev == nil && pm == nil && plan.Cacheable && !plan.NoStore {
		for i := 0; i < 2; i++ {
			ch, leader := g.beginFill(plan.CacheKey)
			if leader {
				defer g.endFill(plan.CacheKey, ch)
				break
			}
			select {
			case <-ch:
			case <-r.Context().Done():
				return
			}
			if e, err := g.st.CacheGet(plan.CacheKey); err == nil && e != nil && g.freshFor(e, plan) {
				g.serveCached(w, r, plan, e, "HIT", true)
				return
			}
			// 第一个请求没成功（客户端中途断开等），下一轮自己抢着回源。
			prev, _ = g.st.CacheGet(plan.CacheKey)
		}
	}

	// 私有请求先试显式信任的自建中转（PAT 只发给白名单里的地址）。
	if pm == nil && prev == nil && g.tryTrusted(w, r, plan) {
		return
	}

	// 私有内容只能打官方源，但可以同源开多连接抢带宽（不落盘）。
	if pm == nil && prev == nil && g.tryOfficialParallel(w, r, plan) {
		return
	}

	// 有可信摘要且多台源支持 Range 时走分片并行；
	// 前提不成立就不写任何字节，继续单流。
	if pm == nil && prev == nil && g.tryParallel(w, r, plan) {
		return
	}

	for attempt := 0; attempt < 2; attempt++ {
		resp, tgt, ttfb, err := g.upstreamRequestFrom(r.Context(), plan, pm, prev)
		if err != nil {
			g.fail(w, r, plan, prev, err)
			return
		}

		releaseEarly := func() {
			// 响应头已拿到但走早退/中性分支：本次探测资格立即归还，
			// 不记源账也不让资格挂到 ctx 结束。
			if tgt != nil && g.sched != nil {
				g.sched.ReleaseProbe(plan.Sched(), tgt.c)
			}
		}
		switch resp.StatusCode {
		case http.StatusNotModified:
			resp.Body.Close()
			releaseEarly()
			if prev != nil {
				g.st.CacheRefresh(plan.CacheKey)
				g.serveCached(w, r, plan, prev, "HIT-REVAL", true)
				return
			}
			prev = nil // 没有缓存却回了 304，去掉条件头再来
			continue

		case http.StatusPartialContent:
			start, end, total, err := parseContentRange(resp.Header.Get("Content-Range"))
			if pm == nil || err != nil || start != pm.Have || end != total-1 || total != pm.Size {
				// 上游给的片段和我们的续传点对不上，宁可从头下
				resp.Body.Close()
				releaseEarly()
				g.cache.DropPartial(plan.CacheKey)
				pm = nil
				continue
			}

		case http.StatusRequestedRangeNotSatisfiable:
			resp.Body.Close()
			releaseEarly()
			g.cache.DropPartial(plan.CacheKey)
			pm = nil
			continue

		case http.StatusOK:
			pm = nil // 上游忽略 Range（或本来就没续传），从头写

		default:
			resp.Body.Close()
			releaseEarly()
			g.fail(w, r, plan, prev, &upstreamError{
				Code:       resp.StatusCode,
				RetryAfter: retryAfterHeader(resp.Header),
				Challenge:  resp.Header.Get("WWW-Authenticate"),
			})
			return
		}

		g.streamBody(w, r, plan, resp, pm, tgt, ttfb)
		return
	}
	http.Error(w, "502 上游反复返回对不上的分段响应", http.StatusBadGateway)
}

// evaluateLayerWait 是 D1/D5 在普通链首派前的判据入口。
// 返回 (trigger, evaluated, reason)：evaluated=true 仅当 D-4 已拿到全部
// 合格输入并跑完公式；此时 trigger=false 可对前两候选非阻塞立即降级。
// 缺值/不可比/小层/零预算一律 fail-closed（evaluated=false 或 trigger=false），
// 绝不改候选顺序、共享截止、404/503 提前 continue 或 epoch 语义，
// 也不新增任何上游请求。
func (g *Gateway) evaluateLayerWait(plan *adapter.Plan, targets []fetchTarget, deadline ...time.Time) (bool, bool, scheduler.DegradeReason) {
	if g == nil || plan == nil || g.sched == nil || plan.ResourceKind != adapter.ResourceBlob {
		return false, false, scheduler.DegradeEntry
	}
	mode := g.sched.AdmissionMode()
	if mode != "" && mode != "wait_then_fallback" {
		return false, false, scheduler.DegradeEntry
	}
	kind := plan.Sched()
	// F07 手动指定段优先：即使层长未知或自动收益公式不成立，只要手动
	// 指定段首选仍有效，就必须先等它（剩余预算耗尽再转非阻塞）。
	if len(targets) >= 1 && targets[0].c != nil && g.sched.IsManualSegment(kind, targets[0].c.ID) {
		return true, true, scheduler.DegradeNone
	}
	if plan.LayerBytes <= 0 {
		host := plan.LogicalHost
		if host == "" && plan.Upstream != nil {
			host = plan.Upstream.Hostname()
		}
		digest := plan.ExpectSHA
		if digest != "" && !strings.HasPrefix(digest, "sha256:") {
			digest = "sha256:" + digest
		}
		if host == "" || plan.Repo == "" || digest == "" {
			return false, false, scheduler.DegradeMissing
		}
		n, ok := registryDescriptors.layerBytes(host, plan.Repo, digest)
		if !ok {
			return false, false, scheduler.DegradeMissing
		}
		plan.LayerBytes = n
	}
	if len(targets) < 2 || targets[0].c == nil || targets[1].c == nil {
		return false, false, scheduler.DegradeMissing
	}
	epoch := g.sched.Epoch()
	first, backup := targets[0].c, targets[1].c
	bucketP := scheduler.ConcurrencyBucket(g.sched.InFlight(first.ID))
	// D-3：concurrency_bucket 取「该源单流开始时的在途数」。写侧在流已持 lease
	// 时取在途（含自己），单流样本落 bucket1。判定时 backup 尚未派发、InFlight 不含
	// 本请求；本请求一旦派发即成为该源的单流（+1），故须 +1 才对得上写入口径，
	// 且天然满足 D-4 第 1 条「后备空闲」：backup 非空闲时 +1 落到更高档而取不到单流样本，
	// 自动 fail-closed。first 是被等待方、本请求此时不占它，保持当前在途即可。
	bucketB := scheduler.ConcurrencyBucket(g.sched.InFlight(backup.ID) + 1)
	vp, okp, rp := scheduler.SpeedComparable(first.ID, first.Gen, kind, epoch, bucketP)
	vb, okb, rb := scheduler.SpeedComparable(backup.ID, backup.Gen, kind, epoch, bucketB)
	if !okp || !okb {
		if rp != scheduler.DegradeNone {
			return false, false, rp
		}
		return false, false, rb
	}
	// L1-F5：D-4 的等待预算取整请求共享截止的剩余，不用配置上限重开预算。
	budget := g.sched.WaitTimeout()
	if len(deadline) > 0 && !deadline[0].IsZero() {
		if rem := time.Until(deadline[0]); rem < budget {
			budget = rem
		}
	}
	if budget <= 0 {
		return false, false, scheduler.DegradeNoBudget
	}
	_, trigger, reason := scheduler.AutoWaitBenefit(scheduler.WaitInputs{
		LayerBytes:          plan.LayerBytes,
		VPreferred:          vp,
		VBackup:             vb,
		WaitBudgetRemaining: budget,
		EntryApplicable:     true,
	})
	// 已拿齐层长与两侧可比速度并跑完公式 ⇒ D-4 已完整评估。
	return trigger, true, reason
}

// leaseForWaitDecision 把 D-4/D-5 判定接到准入：
//   - D-4/D-5 触发等待（或手动段）→ 按共享截止阻塞等首选；
//   - 未触发等待且（已完整评估 或 后续有空闲后备源可立即降级）→ 前两个候选
//     走非阻塞 TryAcquireLease 立即降级，不空等首选；
//   - 判据退化（未完整评估/缺值/不可比/小层）且后续无空闲后备 → 仍按原准入
//     规则有限等待首个合格源（T44 同源争用/预留回滚语义），预算不重开；
//   - index≥2 始终走原共享截止等待链；官方源/无调度器沿用 leaseForUntil。
func (g *Gateway) leaseForWaitDecision(ctx context.Context, t fetchTarget, kind scheduler.LeaseKind, deadline time.Time, index int, trigger, evaluated, idleBackup bool) (*scheduler.Lease, error) {
	if g == nil || g.sched == nil || t.c == nil {
		return g.leaseForUntil(ctx, t, kind, deadline)
	}
	if !trigger && index < 2 && (evaluated || idleBackup) {
		return g.sched.TryAcquireLease(ctx, t.c.ID, kind)
	}
	return g.sched.AcquireLeaseUntil(ctx, t.c.ID, kind, deadline)
}

// upstreamRequestFrom 在写响应头之前选源，之后换源会拼出混合字节流。
// 有 pm 或 prev 时只回官方源：If-Range/ETag 绑定了原来那台服务器。
func (g *Gateway) upstreamRequestFrom(ctx context.Context, plan *adapter.Plan, pm *cache.PartialMeta, prev *store.CacheEntry) (*http.Response, *fetchTarget, time.Duration, error) {
	// 代次必须在快照候选之前捕获：链上每个候选都带自己的 epoch，
	// J0 用「快照代次 + 候选代次」双重校验，避免旧链跨代提交。
	epoch := uint64(0)
	if g.sched != nil {
		epoch = g.sched.Epoch()
	}
	targets := g.targets(plan, prev)
	// B/D1+D5：首派前的判据入口。只把已校验描述符层长挂到 Plan 并评估
	// 自动等待收益；缺值/不可比/小层一律 fail-closed（wait_triggered=0），
	// 不改 A 的候选顺序、共享截止、404/503 提前 continue 与 epoch 校验。
	// 整请求共享等待截止：首候选取 min(now+wait_timeout, ctx.Deadline)，
	// 后续候选只用剩余预算，耗尽转非阻塞。D-4 判定使用同一预算（L1-F5）。
	var deadline time.Time
	if g.sched != nil && g.sched.Enabled() {
		deadline = time.Now().Add(g.sched.WaitTimeout())
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
	}
	waitTrigger, waitEvaluated, waitReason := g.evaluateLayerWait(plan, targets, deadline)
	// C 只读诊断钩子：记录 D-5 退化原因（固定枚举），不参与任何派发判定。
	diagObserveDegrade(plan, waitReason)
	if pm != nil {
		targets = targets[:1] // 续传只认官方源
		if len(targets) == 1 {
			targets[0] = fetchTarget{u: plan.Upstream}
		}
	}
	seen := map[int64]bool{}
	var tried map[int64]bool // 仅在实际派发候选时按需分配，避免无候选请求多一次 map 分配
	refills, reselects := 0, 0
	attempts := 0
	var lastErr error
	var i int
	// reselect：代次失效时丢弃整条旧链并按新快照重建；但已实际派发过的源
	// 跨代保留在 tried 里，新快照不得把刚失败/超时的源再派发一次。
	// 次数受 MaxReselect 约束，等待预算不重开。
	reselect := func() bool {
		reselects++
		if reselects > scheduler.MaxReselect {
			lastErr = fmt.Errorf("scheduler config epoch superseded")
			return false
		}
		epoch = g.sched.Epoch()
		next := g.targets(plan, prev)
		// F2：新链的等待判定必须基于新代次候选重算，不能沿用旧判定。
		waitTrigger, waitEvaluated, waitReason = g.evaluateLayerWait(plan, next, deadline)
		diagObserveDegrade(plan, waitReason)
		if pm != nil {
			next = next[:1]
			if len(next) == 1 {
				next[0] = fetchTarget{u: plan.Upstream}
			}
		}
		targets = next
		i = -1
		return true
	}
	// policyErr 单独保存策略/身份缺失：换源链里后续的上游状态码
	// 不能把配置错误盖成 401/404（v1.6 §B/§E）。
	var policyErr error
	finish := func(def error) error {
		if policyErr != nil {
			return policyErr
		}
		return def
	}
	for ; ; i++ {
		if i >= len(targets) {
			// 有限补位：初始快照 max_candidates，按需补批 <= MAX_REFILL=2。
			if refills < scheduler.MaxRefill && pm == nil && prev == nil && !plan.OfficialOnly &&
				g.sched != nil && g.sched.Enabled() && attempts < g.sched.MaxCandidates() {
				refills++
				targets = g.refillTargets(plan, prev, targets, seen, refills)
				if i < len(targets) {
					i--
					continue
				}
			}
			break
		}
		t := targets[i]
		if t.c != nil && tried[t.c.ID] {
			// 重选后的新快照可能仍以刚失败/超时的源开头：跨代不重复派发。
			// 注意不能复用 seen：refillTargets 会把新补位源记进 seen 做去重。
			continue
		}
		if t.c == nil && refills < scheduler.MaxRefill && pm == nil && prev == nil && !plan.OfficialOnly &&
			g.sched != nil && g.sched.Enabled() && attempts < g.sched.MaxCandidates() {
			// 官方目标之前先按需补一批镜像候选：A/B/C 都在提交前失格时，
			// 仍应尝试 D、E，而不是直接落到官方兜底（§5 补位语义）。
			refills++
			nt := g.refillTargets(plan, prev, targets, seen, refills)
			if len(nt) > len(targets) {
				targets = nt
				i--
				continue
			}
		}
		if t.c != nil && g.sched != nil && attempts >= g.sched.MaxCandidates() {
			// 已提交尝试数达到普通候选上限：不再派发后续镜像候选，
			// 官方兜底（t.c==nil）不受该名额限制。
			continue
		}
		// J0：候选自带代次必须等于本次快照代次；跨代候选一律不拨号。
		if t.c != nil && epoch != 0 && t.c.Epoch != epoch {
			if !reselect() {
				break
			}
			continue
		}
		if t.c != nil {
			seen[t.c.ID] = true
		}
		// 分段复算：手动段耗尽后进入自动后备时，不能再沿用首派的等待判定，
		// 必须按当前候选与它的后继重新跑 F07/D-4。
		curTrigger, curEval := waitTrigger, waitEvaluated
		if i > 0 && t.c != nil {
			if g.sched != nil && g.sched.IsManualSegment(plan.Sched(), t.c.ID) {
				curTrigger, curEval = true, true
			} else {
				curTrigger, curEval, _ = g.evaluateLayerWait(plan, targets[i:], deadline)
			}
		}
		// 名额必须在拨号之前拿到：否则限流保护不到建连和 TLS 握手阶段。
		// D-5：后续是否存在此刻有空闲派发名额的后备源（空闲后备才立即降级）。
		idleBackup := false
		if !curTrigger && i < 2 && g.sched != nil {
			for j := i + 1; j < len(targets); j++ {
				if targets[j].c != nil && g.sched.CanDispatch(targets[j].c.ID) {
					idleBackup = true
					break
				}
			}
		}
		l, lerr := g.leaseForWaitDecision(ctx, t, scheduler.KindNormal, deadline, i, curTrigger, curEval, idleBackup)
		if lerr != nil {
			lastErr = lerr
			continue
		}
		if l == nil && t.c != nil && g.sched != nil && g.sched.LeaseEnforced() {
			// 要求租约的入口：(nil, nil) 不是获位；预算耗尽/队列饱和/满载时跳过该候选。
			lastErr = scheduler.ErrLeaseAtCap
			continue
		}
		// epoch 预占 J0：提交前再验代次；失效则归还租约一次并重建重选。
		if g.sched != nil && epoch != 0 && !g.sched.EpochValid(epoch) {
			releaseLease(l)
			if !reselect() {
				break
			}
			continue
		}
		// 拿到租约且通过代次预占后进入派发；真正发生拨号（非 errProbeBusy 短路）
		// 才记入 tried，后续跨代重选不得再派发同一源。
		// L1-F1：探测资格在 doUpstream → openUpstreamAs 真正派发前占用；
		// 这里只做预占可见性检查会与派发处重复占用，故不在此占用。
		var onCommit func()
		if t.c != nil {
			onCommit = func() {
				attempts++
			}
		}
		start := time.Now()
		if t.c != nil {
			// 主派发错误由本循环统一分类：失败走 reportSourceError 结算，
			// 中性/终止分支显式 ReleaseProbe；openUpstreamAs 不得先释放。
			t.c.KeepProbe = true
		}
		resp, err := g.doUpstream(ctx, plan, pm, prev, t.u, sourceIDFor(t), logicalHostFor(t, plan), t.c, onCommit)
		if err != nil && errors.Is(err, errProbeBusy) {
			// 半开探测已有在飞尝试：本次未拨号，不罚源、不冷却，换下一个候选。
			releaseLease(l)
			lastErr = err
			continue
		}
		if t.c != nil {
			if tried == nil {
				tried = map[int64]bool{}
			}
			tried[t.c.ID] = true
		}
		if err != nil {
			releaseLease(l)
			// 最高优先级终止守卫，与 generalPolicy 正交：父取消/parent deadline/
			// scope 耗尽/budget/本地出站错误/超大响应先于一切配置错误判定，
			// 立即终止且零后继拨号，不记 policyErr、不记源账。
			relay := isRelayableTargetError(ctx, err)
			generalPolicy := errors.Is(err, v2auth.ErrPolicyMissing) &&
				!errors.Is(err, ErrRedirectTargetUntrusted) &&
				!errors.Is(err, ErrRedirectTargetDisabled) &&
				!errors.Is(err, ErrRedirectTargetRetired)
			if isTerminalTargetError(ctx, err) {
				if t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
				return nil, nil, 0, err // 最高优先级：终止错误不能被历史 policyErr 盖掉
			}
			if t.c == nil {
				return nil, nil, 0, finish(err) // 官方目标：沿用既有 policyErr 优先级
			}
			// redirect sentinel 是本跳目的地拒绝，可接力到下一个已规划目标；
			// 一般 policy missing 仍继续已规划目标但记为配置错误（不记源站账），
			// 仅在整条链都失败时由 finish() 优先返回。
			if generalPolicy && policyErr == nil {
				policyErr = err
			}
			// 只接力可接力的局部错误与已规划链上的配置错误；
			// 只遍历请求开始时已组装的目标列表，不虚构目标、不跟随被拒 Location、
			// 不加 CDN 信任、也不记源账（generalPolicy 分支）。
			if !relay && !generalPolicy {
				if t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
				return nil, nil, 0, finish(err)
			}
			// 客户端自己取消（关页面/断网）不是这台源的问题。
			if generalPolicy {
				// 配置错误不记源账，但探测资格必须归还，不能挂到 ctx 结束。
				if t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
			} else {
				g.reportSourceError(plan.Sched(), t, err, time.Since(start), scheduler.Hint{Stage: "fetch"})
			}
			loggw(slog.LevelWarn, "源连不上，换下一个", ctx, plan, codeFor(err), err, "source", t.c.Name)
			lastErr = err
			continue
		}
		// 镜像缺文件就换源但不冷却它：Release 同步慢半拍很常见，
		// 按故障处理会废掉一台好源。
		if t.c != nil && isMiss(resp.StatusCode) {
			io.CopyN(io.Discard, resp.Body, 4096)
			resp.Body.Close()
			metrics.SourceMiss(plan.Kind, resp.StatusCode)
			g.reportSource(plan.Sched(), t, true, time.Since(start), scheduler.Hint{Code: resp.StatusCode, Mode: "stream", Stage: "fetch"})
			loggw(slog.LevelInfo, "源未命中，换下一个", ctx, plan, "", nil, "source", t.c.Name, "status", resp.StatusCode)
			lastErr = &upstreamError{Code: resp.StatusCode, RetryAfter: retryAfterHeader(resp.Header)}
			// F01：提交前中性 continue 必须显式归还租约一次，避免名额残留。
			releaseLease(l)
			continue
		}
		if t.c != nil && retryableFromMirror(resp.StatusCode) {
			io.CopyN(io.Discard, resp.Body, 4096)
			resp.Body.Close()
			ue := &upstreamError{Code: resp.StatusCode, RetryAfter: retryAfterHeader(resp.Header), Challenge: resp.Header.Get("WWW-Authenticate")}
			// 401/403 是「没资格问」，换源不代表这台源坏了，别冷却它；
			// 429/5xx 才是源自身故障，要记失败。ok=true 且带 code 时
			// reportSource 会把 401/403 归为 neutral。
			g.reportSource(plan.Sched(), t, isAuthDenied(ue.Code), time.Since(start), scheduler.Hint{RetryAfter: ue.RetryAfter, Code: ue.Code, Stage: "fetch"})
			if ue.RetryAfter > 0 {
				loggw(slog.LevelInfo, "源限流，换下一个", ctx, plan, logging.UpstreamRateLimited, nil, "source", t.c.Name, "status", resp.StatusCode, "retry_after_s", int(ue.RetryAfter.Seconds()))
			} else {
				loggw(slog.LevelInfo, "源返回错误，换下一个", ctx, plan, logging.UpstreamHTTPError, nil, "source", t.c.Name, "status", resp.StatusCode)
			}
			lastErr = ue
			// F01：提交前中性 continue 必须显式归还租约一次，避免名额残留。
			releaseLease(l)
			continue
		}
		resp, werr := wrapLease(resp, l)
		if werr != nil {
			resp.Body.Close()
			releaseLease(l)
			if t.c != nil && g.sched != nil {
				g.sched.ReleaseProbe(plan.Sched(), t.c)
			}
			lastErr = werr
			continue
		}
		if lb, ok := resp.Body.(*leaseBody); ok && l != nil {
			go lb.watch(90 * time.Second)
		}
		holderFrom(ctx).set(l)
		// 成功不在这里记：响应头到了不代表身子能收完。见 streamBody 的收尾。
		if t.c != nil {
			plan.Source = t.c.Name
			plan.Upstream = t.u
		}
		return resp, &t, time.Since(start), nil
	}
	if lastErr == nil {
		lastErr = adapter.ErrNoTarget
	}
	return nil, nil, 0, finish(lastErr)
}

// 这些状态码代表镜像「现在不好用」，值得换一台。
// 404/410 是资源不存在，换源没用，按上游结果处理。
func retryableFromMirror(code int) bool {
	switch code {
	case http.StatusForbidden, http.StatusUnauthorized, http.StatusTooManyRequests,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return code >= 500
}

func (g *Gateway) doUpstream(ctx context.Context, plan *adapter.Plan, pm *cache.PartialMeta, prev *store.CacheEntry, u *url.URL, sourceID int64, logicalHost string, cand *scheduler.Candidate, onCommit func()) (*http.Response, error) {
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
	for k, vs := range plan.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	switch {
	case pm != nil && pm.Have > 0:
		req.Header.Set("Range", "bytes="+strconv.FormatInt(pm.Have, 10)+"-")
		if pm.ETag != "" {
			req.Header.Set("If-Range", pm.ETag)
		} else {
			req.Header.Set("If-Range", pm.LastModified)
		}
	case prev != nil:
		if prev.ETag != "" {
			req.Header.Set("If-None-Match", prev.ETag)
		} else if prev.LastModified != "" {
			req.Header.Set("If-Modified-Since", prev.LastModified)
		}
	}
	var once sync.Once
	mark := func() {
		once.Do(func() {
			if onCommit != nil {
				onCommit()
			}
		})
	}
	ctx = unified.WithCommitHook(ctx, mark)
	req = req.WithContext(ctx)
	// 提交点统一落在 PTransport 真正发出请求前的一瞬（有 Scope 时由
	// res.Commit() 成功触发，无 Scope 时由 RoundTrip 入口触发）；
	// 这里不再以「请求构造完成」代替提交。
	// L1-F1：主流派发也必须在真正拨号前原子占用半开探测资格。
	if g.sched != nil && plan != nil && sourceID != 0 {
		if cand == nil {
			cand = &scheduler.Candidate{ID: sourceID}
		}
		if !g.sched.ReserveProbe(ctx, plan.Sched(), cand) {
			return nil, errProbeBusy
		}
	}
	return g.cli.Do(req)
}

// 取数三态结局。中性 = 不是源的错（客户端断开、写盘失败），不记评分。
type fetchOutcome int

const (
	outcomeNeutral fetchOutcome = iota
	outcomeOK
	outcomeFail
)

// minSpeedSample 是记吞吐样本的最小字节数：再小的话握手和慢启动
// 占比太高，会把源站估慢。单流和整份落盘两条路径必须用同一个门槛，
// 否则同一个文件在两条路径下一条记、一条不记，均速会被带偏。
const minSpeedSample = 16 << 20

// sampleWindow 是一次「单一来源供数」的测速窗口。
// 换源即换窗口：起点、起始字节、下游阻塞时间必须一起重置，
// 否则旧源的阻塞会被当成新源的下游背压。
type sampleWindow struct {
	at      time.Time
	base    int64
	blocked time.Duration
	bucket  int // 单流开始时该源的并发档，D-2 样本按此档写入
}

// restart 在成功接管新源后调用：从这个字节数开始重新计时计阻塞。
// 注意只在真正换源成功后调用，换源失败不能重置。
func (w *sampleWindow) restart(sent int64) {
	w.at = time.Now()
	w.base = sent
	w.blocked = 0
}

// streamBucket 取并发档（D-2：单流开始时的在途任务数）。g.sched 为 nil 时
// 返回 0，且不写 D-2 样本，保持既有行为。
func (g *Gateway) streamBucket(t *fetchTarget) int {
	if g == nil || g.sched == nil || t == nil || t.c == nil {
		return 0
	}
	return scheduler.ConcurrencyBucket(g.sched.InFlight(t.c.ID))
}

// noteSpeed 保留既有 5 参签名（既有测试与调用点不变）；并发档按当前在途取值。
func (g *Gateway) noteSpeed(t *fetchTarget, kind string, bytes int64, start time.Time, blocked time.Duration) {
	g.noteSpeedWithBucket(t, kind, bytes, start, blocked, g.streamBucket(t))
}

// noteSpeedWithBucket 记一次完整单流下载的真实吞吐。
// bucket 是该单流开始时捕获的并发档，只用于 D-2 合格样本写入。
func (g *Gateway) noteSpeedWithBucket(t *fetchTarget, kind string, bytes int64, start time.Time, blocked time.Duration, bucket int) {
	if t == nil || t.c == nil || bytes < minSpeedSample {
		return
	}
	// 只计上游有效时间：客户端限速/慢、写盘慢都不该算进「源站速度」。
	el := time.Since(start)
	if el <= 0 {
		return
	}
	// 下游阻塞占比过高，说明这次传输是被客户端限速/慢网拖住的：
	// 上游读到的只是 TCP 背压后的节奏，不是源站能力，直接丢弃这条样本。
	// 实测：客户端限速 1MB/s、源站 10MB/s 时，仅扣时间仍会记成 1.6MB/s。
	if blocked*3 > el {
		// 下游（客户端/落盘）阻塞占比过高：这条样本不代表源站能力，直接丢弃。
		// 只在「本来够格」的大样本上打一行，方便解释「为什么没有 proxy_speed」。
		log.Printf("测速样本丢弃：下游阻塞 %v / 总耗时 %v（源 %d）", blocked, el, t.c.ID)
		return
	}
	if up := el - blocked; up >= time.Millisecond {
		// 既有 proxy_speed：g.st 为 nil 时保持原行为，不记这条。
		if g.st != nil {
			_ = g.st.AddProxySpeed(t.c.ID, kind, bytes, up.Milliseconds())
		}
		// D-2 合格单流样本：同源身份(gen)+同配置代次(epoch)+同并发档的原值。
		// g.sched 为 nil 时不写，保持既有行为；单位固定 bytes / elapsed_ns。
		if g.sched != nil {
			_, _ = scheduler.AddSpeedSample(t.c.ID, t.c.Gen, kind, g.sched.Epoch(), bucket, bytes, up.Nanoseconds())
		}
	}
}

// noteLive 把本次窗口的真实速度记进 live_speed，供下一次选源参考。
// 只在下滑时记，且窗口至少 3 秒，避免把冷启动当成源慢。
func (g *Gateway) noteLive(t *fetchTarget, kind string, w *streamWatch) {
	if g.st == nil || t == nil || t.c == nil {
		return
	}
	kb, sec := w.sample()
	if sec < 3 || kb <= 0 {
		return
	}
	_ = g.st.AddLiveSpeed(t.c.ID, kind, kb*int64(sec)*1000, sec)
}

func (g *Gateway) streamBody(w http.ResponseWriter, r *http.Request, plan *adapter.Plan, resp *http.Response, pm *cache.PartialMeta, initTgt *fetchTarget, ttfb time.Duration) {
	// 预算耗尽时由 Scope 主动关闭当前未完成 Body，中断传输。
	// 换源后必须重新登记：旧 Body 已关闭，登记它等于没登记。
	ctx := r.Context()
	unregBody := func() {}
	if sc := unified.FromContext(ctx); sc != nil {
		unregBody, _ = sc.TrackBody(func() { resp.Body.Close() })
	}
	defer func() { unregBody() }()
	defer func() { resp.Body.Close() }()
	t0 := time.Now()
	// exhausted 报告本 Scope 是否已耗尽：耗尽不是上游故障，不能记失败样本。
	// 只捕获 ctx（r.Context() 在 newRequestScope 之后不再变化），绝不把
	// *http.Request 装进控制器闭包，避免 ServeRegistry 的 new(Request) 逃逸到堆。
	exhausted := func() bool {
		sc := unified.FromContext(ctx)
		return sc != nil && sc.Exhausted()
	}
	// ctrl 在测速窗口建立后按条件惰性赋值；早退路径上的 defer 依赖 nil 安全的访问方法。
	var ctrl *handoverController
	curTgt := initTgt
	currentTarget := func() *fetchTarget {
		if ctrl == nil {
			return curTgt
		}
		return ctrl.Target()
	}

	outcome := outcomeNeutral
	defer func() {
		tgt := currentTarget()
		if tgt == nil {
			return
		}
		if outcome == outcomeNeutral {
			// 中性出口（客户端取消、预算耗尽、写盘/补前缀失败、304/416 等
			// 早退）：不记源账，但本次探测资格必须立即归还，不能等 ctx 结束。
			if g.sched != nil {
				g.sched.ReleaseProbe(plan.Sched(), tgt.c)
			}
			return
		}
		// 只有整份传完才记成功，否则「握手快、传输慢」的源会一直粘着流量。
		// 调度记整次耗时（非 TTFB），TTFB 另记 source_ttfb_seconds 供监控。
		metrics.SourceTTFB(plan.Kind, "stream", ttfb)
		g.reportSource(plan.Sched(), *tgt, outcome == outcomeOK, ttfb+time.Since(t0), scheduler.Hint{Code: resp.StatusCode, Mode: "stream", Stage: "fetch"})
	}()

	total := resp.ContentLength
	have := int64(0)
	if resp.StatusCode == http.StatusPartialContent {
		start, end, t, err := parseContentRange(resp.Header.Get("Content-Range"))
		if err != nil || end != t-1 {
			loggw(slog.LevelWarn, "上游 Content-Range 解析失败", r.Context(), plan, logging.UpstreamHTTPError, err)
			http.Error(w, "502 上游分段响应不合法", http.StatusBadGateway)
			return
		}
		have, total = start, t
	}

	cacheable := plan.Cacheable && !g.lowDisk()
	ttl := plan.TTL
	if plan.OnResponse != nil {
		cacheable, ttl = plan.OnResponse(resp)
	}
	// 磁盘底线放在 OnResponse 之后判：适配器可能把 Cacheable 又改回 true，
	// 也顺手把 no-store 之类的结论一并覆盖。这一处是最终裁决。
	if g.lowDisk() {
		cacheable = false
	}
	limit := g.limitFor(plan)
	if total > limit {
		cacheable = false // 超过单文件上限就只透传，不占盘
	}

	// 补发旧前缀与「这次落不落盘」无关：策略可能中途变了（新上限、上游
	// 改 no-store），不缓存也要补齐前缀，否则 206 后半段会被当整份发出去。
	partPath, _ := g.cache.PartialPaths(plan.CacheKey)
	var prefix *os.File
	if have > 0 {
		pf, perr := os.Open(partPath)
		if perr == nil {
			if fi, serr := pf.Stat(); serr != nil {
				pf.Close()
				perr = serr
			} else if fi.Size() != have {
				pf.Close()
				perr = fmt.Errorf("续传文件长度 %d，续传点是 %d", fi.Size(), have)
			}
		}
		if perr != nil {
			// 只有 206 后半段时发出去就是残缺文件：丢掉续传点，
			// 让客户端重试完整 GET。
			g.cache.DropPartial(plan.CacheKey)
			log.Printf("续传数据缺失，要求客户端重试: %v (%s)", logging.SafeErr(perr), safeUpstream(plan.Upstream))
			noStore(w.Header())
			http.Error(w, "502 续传数据缺失，请重新请求", http.StatusBadGateway)
			return
		}
		prefix = pf
		defer prefix.Close()
	}

	h := w.Header()
	copyHeader(h, resp.Header, "Content-Type", "Content-Disposition", "Content-Language")
	h.Set("Accept-Ranges", "bytes")
	if et := resp.Header.Get("ETag"); et != "" {
		h.Set("ETag", et)
	}
	if lm := resp.Header.Get("Last-Modified"); lm != "" {
		h.Set("Last-Modified", lm)
	}
	if total >= 0 {
		h.Set("Content-Length", strconv.FormatInt(total, 10))
	}
	label := "MISS"
	if have > 0 {
		label = "RESUME"
	} else if !cacheable {
		label = "BYPASS" // 不落盘：太大、no-store，或者写盘出错
	}
	h.Set("X-ML-Cache", label)
	if plan.Source != "" {
		h.Set("X-ML-Source", plan.Source)
	}
	// 边下边发也要写清缓存语义，否则边缘只能按默认策略猜，
	// 大文件反而最不可缓存。
	g.cacheHeadersPlan(h, plan)
	// 3.5.30：blob 首个响应头一旦提交，整个响应期间不再跨源 trySwitch/midFill。
	sealed := plan.ResourceKind == adapter.ResourceBlob

	// 3.5.36：sealed 承载的语义拆为四个独立概念，互不影响。
	blobIntegrity := sealed             // Blob 完整性/异常终止
	blobLegacySwitchForbidden := sealed // 发头后禁旧 trySwitch/midFill
	coldRecoveryEligible := sealed      // 冷恢复建会话资格（原合取式见下）
	_ = blobIntegrity
	_ = blobLegacySwitchForbidden

	// 3.5.30：冷单源 blob 在响应头提交前建立恢复点。并行/private/no-store/
	// 客户端 Range/HEAD/未知长度/低盘都不建；session 或 Begin 失败只记录原因，
	// 原普通单源流式继续（本次不承诺 P3）。
	var rec *coldRecovery
	// P1-3：currentBody/currentStop 已迁入控制器，register=false 路径的关闭
	// 由 ctrl.PrepareReader 接管；主循环不再持有这两个临时句柄。
	// 3.5.36 P1：reader generation 注册表与交接运行态统一迁至 handoverController。
	// 退出时的屏障顺序：cancel/Close 全部 generation → 等待全部 Done → 最后
	// checkpoint → Release；2 秒超时不作为许可。
	if coldRecoveryEligible && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk() {
		if q, qok := g.qualifyRecovery(r, plan); qok && total <= q.maxBytes {
			if sess, aerr := g.cache.AcquireRecovery(r.Context(), q.identity); aerr == nil {
				// 持锁后必须再确认一次：另一个请求可能已经 checkpoint 了有效
				// 进度。此时绝不能 Begin——resetPart 会撤掉它的 meta、删掉它
				// 的 part，把别人已下载的字节静默清零（3.5.30 的实际行为）。
				//
				// 这里选择「保留状态、本次不建恢复写者」而不是就地续传：
				// 就地续传要先放掉当前已持有的源租约再发 Range，单源满额时
				// 会自锁；而把已经拿到的 200 换成未验证的 Range 路径，会让
				// 本可成功的请求多一个失败面。保留状态下，这个状态仍可被
				// 后续能安全续传的请求使用；过期由手工「清缓存」触发的
				// SweepRecovery 或下一次同名请求的 Load 失败路径清理。
				m, perr := sess.PeekMeta()
				switch {
				case perr != nil:
					// meta 读失败分不清「真损坏」和「瞬时 IO」（EACCES/EIO、
					// rename 竞态）。分不清就不动状态：本次不建恢复写者，
					// 真损坏的 meta 由 tryRecovery 的 Load 失败路径 Drop。
					metrics.RecoveryStateKeptOnError()
					log.Printf("恢复 meta 读取失败，本次不重置以免误删进度: %v (%s)",
						logging.SafeErr(perr), logging.SanitizeKey(plan.CacheKey))
					sess.Release()
				case m != nil && m.Have > 0 && m.Total == total:
					metrics.RecoveryStatePreserved()
					log.Printf("恢复状态已存在(have=%d/%d)，本次不重置以免覆盖其他请求的进度: %s",
						m.Have, m.Total, logging.SanitizeKey(plan.CacheKey))
					sess.Release()
				default:
					if m != nil && m.Have > 0 && m.Total != total {
						// 同 digest 不同长度：旧进度对新长度不可续，重置有据，
						// 但必须可观测，否则「preserved=0」分不清是没触发还是被这里吃掉。
						metrics.RecoveryStateReset("total_mismatch")
						log.Printf("恢复进度长度不符(have=%d 旧total=%d 新total=%d)，按新长度重置: %s",
							m.Have, m.Total, total, logging.SanitizeKey(plan.CacheKey))
					}
					if berr := sess.Begin(total); berr == nil {
						rec = newColdRecovery(sess, q, total)
					} else {
						sess.Release()
					}
				}
			}
		}
	}
	// 一旦建立 session，本次绝不创建 legacy writer；退出 defer 无条件归还交接租约。
	recoveryOwned := rec != nil
	if rec != nil {
		// 固定捕获恢复对象：后续 failAndDrop 会把 rec 置 nil，但退出清理仍要
		// 释放原会话的 shard gate 与锁 FD，否则同 shard 再请求会被占住。
		// currentReaderDone 仍在退出时读当前变量，不能把最初的 nil 一并捕获。
		finalRec := rec
		defer func() {
			// 3.5.36 P1：屏障顺序固定为 cancel/Close 全部 generation →
			// 等待全部 Done → 最后 checkpoint → Release。2 秒超时不作为许可。
			ctrl.CloseAllReaderGens()
			ctrl.WaitAllReaderGens()
			ctrl.ReleaseLease()
			finalRec.release()
		}()
	}

	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	// 面板的活跃任务：从写出响应头的这一刻开始算，写完（或断开）才消失。
	task := g.tasks.start(plan.Kind, planLabel(plan), "stream", total, oneSource(initTgt))
	defer func() { task.finish(outcome == outcomeOK) }()
	out := io.Writer(w)
	if task != nil {
		out = &taskWriter{ResponseWriter: w, t: task}
	}

	hasher := sha256.New()
	var part *os.File
	sent := int64(0)    // 已经发给客户端的字节
	written := int64(0) // 这次真正写进 .part 的字节
	// 换源只靠摘要兜底时置位：这份 .part 的版本无法自证，不能留着续传。
	unverified := false
	// 本次响应已经跨源拼接：按策略 A，未完整结束的 .part 一律丢弃，
	// 不做「换源后断流留续传点」这种混合来源续传（下次必然无法安全复用）。
	crossSource := false
	// 只有完整成功（缓存已提交，或整份透传完成）才不清理 .part。
	committed := false
	// C 只读诊断钩子：成功对象字节对账。本地有效前缀 have + 本次源贡献
	// (sent-have) = 成功对象长度 total；只在整份成功时记，不改 sent/part/缓存。
	defer func() {
		if committed && outcome == outcomeOK && total >= 0 && sent >= have {
			diagRecordObject(have, map[string]int64{"winner": sent - have}, total, 0, 0, 0)
		}
	}()
	savePartial := func() {
		if recoveryOwned {
			return
		}
		g.savePartialOrDrop(plan, resp, total, have+written, part, unverified || crossSource)
	}
	defer func() {
		if crossSource && !committed {
			if part != nil {
				part.Close()
			}
			g.cache.DropPartial(plan.CacheKey)
			log.Printf("换源后未完整结束，丢弃续传点: %s", logging.SanitizeKey(plan.CacheKey))
		}
	}()

	// 先把旧前缀补给客户端并接着算哈希：这步与 cacheable 无关，
	// 不落盘也要补齐客户端那半份。
	if prefix != nil {
		n, cerr := io.Copy(io.MultiWriter(out, hasher), prefix)
		if cerr != nil {
			// 只是补发旧字节时客户端断了：盘上那份没动过，续传点保持原样。
			g.keepPartial(plan, resp, total, 0, nil)
			return
		}
		sent = n
		if !cacheable {
			// 已经决定不落盘，盘上这份半成品留着只会一直过期。
			g.cache.DropPartial(plan.CacheKey)
		}
	}

	if cacheable && !recoveryOwned {
		if have == 0 {
			if err := g.cache.ResetPartial(plan.CacheKey); err != nil {
				cacheable = false
			}
		}
		if cacheable {
			// 先登记再开文件：清理侧靠它覆盖「已拿到 Lease、还没持文件锁」的窗口。
			endFill := g.cache.BeginFill(plan.CacheKey)
			defer endFill()
			var err error
			part, err = g.cache.OpenPartial(plan.CacheKey)
			if err != nil {
				log.Printf("打开缓存文件失败，降级为透传: %v", logging.SafeErr(err))
				cacheable = false
			}
		}
	}

	// win 记录「这一段是哪个源在供数」的测速窗口；起点、起始字节数和下游阻塞时间。
	// 换源必须整体重启窗口，否则旧源的阻塞时间会被算到新源头上。
	// winFast 为栈上窗口：无交接路径不把它的地址交给控制器，保持 0 B/op；
	// 仅惰性构造控制器时另分配 winHO 供控制器与主循环共享。
	var winFast sampleWindow
	var winHO *sampleWindow
	winFast = sampleWindow{at: time.Now(), base: sent, bucket: g.streamBucket(initTgt)}
	winOf := func() *sampleWindow {
		if winHO != nil {
			return winHO
		}
		return &winFast
	}
	sw := newStreamWatch(g.par)
	var hs *streamHandoverWiring
	if g.zeroStallHandover || rec != nil {
		// 3.5.36：零停顿交接前沿控制器（三类线接口：观测输入 / 控制命令 / 异步事件）。
		// 仅开关打开或存在冷恢复会话时惰性构造，且接线状态与窗口分配均只发生在此分支内。
		winHO = &sampleWindow{at: winFast.at, base: winFast.base, bucket: winFast.bucket}
		hs = &streamHandoverWiring{
			gw: g, ctx: ctx, plan: plan, resp: resp, pm: pm,
			blobIntegrity: blobIntegrity, recoveryOwned: recoveryOwned,
			have: have, cacheable: cacheable, sent: sent,
			crossSource: crossSource, rec: rec,
		}
		ctrl = newHandoverController(g, r, plan, initTgt, total, winHO, sw, hs, hs)
	}
	win := winOf()
	tried := map[int64]bool{}
	if ct := currentTarget(); ct != nil && ct.c != nil {
		tried[ct.c.ID] = true
	}

	// writeChunk 把一段上游字节写到客户端和 partial。
	// 返回 errOverrun 表示上游多给了字节（继续收尾判失败），其它错误直接结束。
	writeChunk := func(b []byte) error {
		if total >= 0 && sent+int64(len(b)) > total {
			// 先判超长再写：超出的字节绝不能进入客户端或 .part。
			return errOverrun
		}
		// §3.4 准入：FREEZE 后新写入被拒；获准才计数，退出必释放。
		if err := ctrl.beginWrite(); err != nil {
			return err
		}
		defer ctrl.endWrite()
		tw := time.Now()
		// 3.5.30：写盘先于客户端写；按真实写入 n 计 Have。
		// 写盘失败只废弃本次恢复记录，原单源流式继续（不再承诺 P3）。
		// 健康 session 是唯一 SHA owner。故障后才 handoff 到普通流 hasher。
		if recoveryOwned && rec == nil {
			_, _ = hasher.Write(b)
		}
		if rec != nil {
			before := rec.have
			if aerr := rec.append(b); aerr != nil {
				state, serr := rec.sess.SnapshotDigestState()
				var uerr error
				if serr == nil {
					uerr = hasher.(encoding.BinaryUnmarshaler).UnmarshalBinary(state)
				}
				extra, verr := p3AppendFailureHashTakeover(state, serr, uerr, b, before, rec.have)
				if verr != nil {
					rec.failAndDrop()
					abortBlobResponse(w, r)
					return verr // 无法接管摘要时 fail closed，不透传伪成功
				}
				_, _ = hasher.Write(extra)
				rec.failAndDrop()
				rec = nil
				if hs != nil {
					hs.rec = nil
				}
			}
		}
		_, werr := checkedWrite(out, b)
		win.blocked += time.Since(tw)
		if werr != nil {
			savePartial()
			return werr
		}
		if part != nil {
			tp := time.Now()
			_, werr := checkedWrite(part, b)
			win.blocked += time.Since(tp)
			if werr != nil {
				savePartial()
				return werr
			}
			hasher.Write(b)
			written += int64(len(b))
		}
		sent += int64(len(b))
		if hs != nil {
			hs.sent = sent
		}
		if total >= 0 && sent > total {
			// 上游多给了字节：这份内容已经不可信，停在这里，交给收尾判失败。
			return errOverrun
		}
		if part != nil && sent > limit {
			// 超过单文件缓存上限：转透传，不再落盘。
			part.Close()
			part = nil
			hasher = sha256.New()
			written = 0
			log.Printf("超过单文件上限，转透传: %s", safeUpstream(plan.Upstream))
		}
		if flusher != nil {
			tf := time.Now()
			flusher.Flush()
			win.blocked += time.Since(tf)
		}
		return nil
	}

	// finished 表示当前连接已不需要再读（接管、换源失败或客户端走了）。
	finished := false
	// restartReader 在读循环初始化后赋值；换源成功时换成新连接继续读。
	var restartReader func()
	// ctrl==nil 时沿用基线的非代次 reader 句柄与 up 通道（不构造控制器）。
	var up <-chan upChunk
	var fallbackStop chan struct{}
	var fallbackBody io.ReadCloser
	// tryComplete 在交接提交后同步主循环的 up 通道到新代（ctrl==nil 时恒 false）。
	tryComplete := func() bool {
		if ctrl == nil || !ctrl.TryComplete() {
			return false
		}
		up = ctrl.Up()
		return true
	}
	// onSlow 处理一次判慢：先试换源，换不了再试中途并行。
	onSlow := func() {
		// 3.5.30：blob 响应头已提交后封 trySwitch 与 midFill；
		// 3.5.36：A1 后台探测在此独立求值，不受旧换源禁用影响。
		if blobLegacySwitchForbidden {
			ctrl.MaybeStart()
			return
		}
		if exhausted() {
			// 耗尽后禁止换源/中途并行：不再发起任何新派发。
			return
		}
		curKB, _ := sw.sample() // 当前供数源实时速度（KiB/s）
		curBps := curKB * 1024  // 动态门槛统一用 B/s
		nresp, ntgt, first, verified, serr := g.trySwitchWithSpeed(r.Context(), plan, currentTarget(), resp.Header, sent, total, curBps, tried)
		if serr != nil {
			sw.setGiveUp()
			g.noteLive(currentTarget(), plan.Kind, sw)
			log.Printf("单流判慢：%v", logging.SafeErr(serr))
			killConn, canAbort := abortResponse(w)
			if !canAbort {
				log.Printf("中途并行跳过：连接不支持异常终止（HTTP/2 或不支持 Hijack）")
			}
			if taken, ok := g.midFill(out, plan, part, sent, total, flusher, resp, killConn); taken {
				curTgt = nil
				ctrl.SetTarget(nil) // 记账分散到各台源，这里不再重复记当前源
				if ok {
					outcome = outcomeOK
					committed = true // 中途并行自己完成了落盘
				}
				finished = true
				return
			}
			log.Printf("中途并行没接上，继续当前连接")
			return
		}
		g.noteLive(currentTarget(), plan.Kind, sw)
		resp.Body.Close()
		resp = nresp
		unregBody()
		if sc := unified.FromContext(ctx); sc != nil {
			unregBody, _ = sc.TrackBody(func() { resp.Body.Close() })
		}
		curTgt = ntgt
		ctrl.SetTarget(ntgt)
		if ntgt != nil && ntgt.c != nil {
			// 续传元数据必须绑定真正在供数的源，不能停在初始地址。
			plan.Upstream = ntgt.u
			plan.Source = ntgt.c.Name
		}
		if !verified {
			// 靠 ExpectSHA 兜底换来的前缀无法证明版本，断流时不留 partial。
			unverified = true
		}
		// 策略 A：一旦换源，本次请求的 .part 就是混合来源，任何未完成退出都不留续传点。
		crossSource = true
		if hs != nil {
			hs.crossSource = true
		}
		sw.afterSwitch()
		// 换源后的吞吐只算新源这一段，别把旧源的慢速混进来。
		// blocked 也要一起清零：它是旧源期间的写客户端/写盘阻塞，
		// 留着会把新源的有效时间扣掉，甚至让整条样本被丢弃。
		win.restart(sent)
		win.bucket = g.streamBucket(currentTarget()) // 换源后按新源在流开始时的并发档重取
		if resp.StatusCode == http.StatusOK {
			// 新源忽略 Range，从 0 重发。first 的前 sent 字节是客户端已有的前缀，
			// 超出部分必须走正常的写出路径（客户端、.part、哈希、计数），
			// 不能整块丢掉，否则客户端会少一截、长度校验必然失败。
			n := int64(len(first))
			switch {
			case n < sent:
				// 回放预算独立：超时必须真正中断阻塞中的 Read，不能只检查 ctx。
				// 旧源已关闭，失败路径只能结束请求，绝不能回退。
				derr := discardWithDeadline(r.Context(), resp.Body, sent-n, g.replayTimeout())
				if derr != nil {
					savePartial()
					finished = true
					return
				}
			case n > sent:
				if ferr := writeChunk(first[sent:]); ferr != nil {
					finished = true
					return
				}
				sw.add(n - sent)
			}
		} else if len(first) > 0 {
			if ferr := writeChunk(first); ferr != nil {
				finished = true
				return
			}
			sw.add(int64(len(first)))
		}
		if resp.StatusCode == http.StatusPartialContent {
			// 206 接管：剩余字节必须恰好是 total-sent。有 CL 读满即止；
			// 无 CL/chunked 读满后再读 1 字节确认 EOF，超时不算 EOF。
			need := total - sent
			if need < 0 {
				savePartial()
				finished = true
				return
			}
			resp.Body = newSwitchBody(resp.Body, need, resp.ContentLength < 0, switchBodyEOFTimeout)
		}
		restartReader()
	}

	// tryCompleteHO 已迁至 handoverController.TryComplete（线性化点按 §3.2）。

	// 读上游放到独立 goroutine：主循环用 ticker 推进测速窗口，
	// 这样源站卡住时窗口照样前进，判慢不会因为「没有 add 调用」而失效。
	restartReader = func() {
		st := make(chan struct{})
		ch := make(chan upChunk, 4)
		done := make(chan struct{})
		if ctrl != nil {
			// 旧代失效与非代次句柄关闭统一由 ctrl.PrepareReader 接管。
			ctrl.PrepareReader(rec != nil || g.zeroStallHandover, resp.Body, st, done, ch)
			up = ctrl.Up()
		} else {
			// 无交接控制器：沿用基线，关闭上一轮非代次 reader 句柄。
			if fallbackStop != nil {
				close(fallbackStop)
				fallbackStop = nil
			}
			if fallbackBody != nil {
				_ = fallbackBody.Close()
				fallbackBody = nil
			}
			up = ch
			fallbackStop = st
			fallbackBody = resp.Body
		}
		// 3.5.36 P1：Body 按值捕获，goroutine 内不得读会被换源改写的 resp。
		go func(stop <-chan struct{}, body io.ReadCloser) {
			defer close(done)
			defer close(ch)
			b := make([]byte, 64<<10)
			for {
				n, err := body.Read(b)
				if n > 0 {
					// 4GB 的层按 64KB 切是 6.5 万次分配，每块都新申请会把
					// GC 推得很勤；从池里取，写完立刻归还。
					c := g.getBuf()[:n]
					copy(c, b[:n])
					select {
					case ch <- upChunk{b: c}:
					case <-stop:
						return
					}
				}
				if err != nil {
					select {
					case ch <- upChunk{err: err}:
					case <-stop:
					}
					return
				}
			}
		}(st, resp.Body)
	}
	restartReader()

	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	for !finished {
		// 接管后的目标缓冲字节优先喂入原 writeChunk 链，每块 ≤64KiB。
		if pending := ctrl.NextPendingHO(hoChunk); len(pending) > 0 {
			tw := time.Now()
			werr := writeChunk(pending)
			sw.addWrite(time.Since(tw))
			if werr != nil && !errors.Is(werr, errOverrun) {
				return
			}
			if werr == nil {
				sw.add(int64(len(pending)))
			}
			continue
		}
		select {
		case ck, ok := <-up:
			if !ok {
				up = nil
				ctrl.CloseUp()
				finished = true
				break
			}
			if len(ck.b) > 0 {
				ln := len(ck.b)
				before := sent
				tw := time.Now()
				werr := writeChunk(ck.b)
				// 3.5.36：ring 只在完整成功写完后追加，且早于 putBuf。
				if werr == nil {
					ctrl.AppendRing(before, ck.b)
				}
				// writeChunk 同步写完才返回，此刻归还缓冲是安全的。
				g.putBuf(ck.b)
				// 写客户端/落盘的阻塞不是源站慢，从测速窗口里扣掉。
				sw.addWrite(time.Since(tw))
				if werr != nil && !errors.Is(werr, errOverrun) {
					return
				}
				keep := werr == nil
				sw.add(int64(ln))
				if keep {
					ctrl.MaybeStart()
					if tryComplete() {
						continue
					}
					if sw.slow(sent, total) {
						onSlow()
						if finished {
							break
						}
					}
				}
				if exhausted() {
					// 已发正文后耗尽：中断现有传输、丢弃半成品，
					// 不提交缓存、不记上游失败（由 Scope 关闭 Body 收尾）。
					g.cache.DropPartial(plan.CacheKey)
					outcome = outcomeNeutral
					return
				}
				if !keep {
					finished = true
					break
				}
			}
			if ck.err != nil {
				if errors.Is(ck.err, io.EOF) {
					finished = true
					break
				}
				if exhausted() {
					// 预算是我们自己的终止条件：不写失败样本、不留 .part。
					g.cache.DropPartial(plan.CacheKey)
					outcome = outcomeNeutral
					return
				}
				// 客户端自己走了（取消）不算源的错；否则就是「头到了、身子断了」。
				if r.Context().Err() == nil {
					outcome = outcomeFail
				}
				savePartial()
				if sealed && r.Context().Err() == nil {
					// 已发 blob 响应头后发现源断流：不能正常 return 造成伪成功
					// EOF。最后 checkpoint 保住前缀，再在 ServeHTTP goroutine
					// 异常终止（HTTP/1 RST，H2 panic ErrAbortHandler）。
					if rec != nil {
						_ = rec.checkpoint()
					}
					abortBlobResponse(w, r)
				}
				return
			}
		case <-tick.C:
			sw.tick()
			ctrl.MaybeStart()
			if tryComplete() {
				continue
			}
			if sw.slow(sent, total) {
				onSlow()
			}
		case <-r.Context().Done():
			ctrl.StopProbe()
			// 客户端走了。可续传的进度要落成元信息；不能再续的
			// （无强验证器、长度对不上）由 savePartialOrDrop 当场删掉，
			// 否则 .part 会以「无元数据的孤儿」形式一直躺在 partial 目录，
			// 既续不上也占着盘。
			savePartial()
			return
		}
	}
	ctrl.StopProbe()
	if finished && currentTarget() == nil {
		// 中途并行已接管，收尾由它负责。
		return
	}

	// 完整下完才记：这是单流独占带宽下的持续吞吐，比探测那 4MB 准。
	// 客户端中途断开不计，避免把「用户网速」记成「源站速度」。
	if total < 0 || sent == total {
		wg := win
		g.noteSpeedWithBucket(currentTarget(), plan.Kind, sent-wg.base, wg.at, wg.blocked, wg.bucket)
	}
	if part == nil && !recoveryOwned {
		if total >= 0 && sent != total {
			outcome = outcomeFail
		} else {
			outcome = outcomeOK
			committed = true // 整份透传完成，没有需要保留的 .part
		}
		g.st.RecordTraffic(store.TrafficBypass, store.KindOfKey(plan.CacheKey), sent-have)
		return
	}
	if part != nil {
		part.Close()
	}
	if total >= 0 && sent != total {
		g.cache.DropPartial(plan.CacheKey)
		log.Printf("长度不符，丢弃：期望 %d 实得 %d (%s)", total, sent, safeUpstream(plan.Upstream))
		if r.Context().Err() == nil {
			outcome = outcomeFail
		}
		if rec != nil {
			_ = rec.checkpoint()
		}
		if sealed {
			abortBlobResponse(w, r)
		}
		return
	}

	if exhausted() {
		// 不完整/未验证的缓存一律不提交，并清掉 .part。
		if part != nil {
			part.Close()
		}
		if rec != nil {
			rec.failAndDrop()
		}
		g.cache.DropPartial(plan.CacheKey)
		outcome = outcomeNeutral
		return
	}
	var sha string
	if rec != nil {
		// 后台 checkpoint 必须先把已发布进度 durable 落盘，才能继续做
		// 全文摘要校验与最终发布；失败绝不把未持久化进度当成功。
		if aerr := rec.sess.WaitAsyncCheckpoint(); aerr != nil {
			rec.failAndDrop()
			outcome = outcomeFail
			abortBlobResponse(w, r)
			return
		}
	}
	if rec != nil {
		var err error
		sha, err = rec.sess.Digest()
		if err != nil {
			rec.failAndDrop()
			outcome = outcomeFail
			abortBlobResponse(w, r)
			return
		}
	} else {
		sha = hex.EncodeToString(hasher.Sum(nil))
	}
	if plan.ExpectSHA != "" && !strings.EqualFold(sha, plan.ExpectSHA) {
		// 坏字节可能已经发给客户端（没法收回，它会自校验）；
		// 这里唯一要保证的是绝不把错内容写进缓存。
		g.cache.DropPartial(plan.CacheKey)
		if rec != nil {
			rec.failAndDrop()
			rec = nil
		}
		g.verifyFail.Add(1)
		g.recordIntegrityFailure(plan, sha, currentTarget())
		log.Printf("内容校验失败，不入缓存：期望 %s 实得 %s (%s)", plan.ExpectSHA, sha, safeUpstream(plan.Upstream))
		outcome = outcomeFail
		if sealed {
			// 已发响应头：让连接异常终止，不能当普通完整 EOF 成功。
			abortBlobResponse(w, r)
		}
		return
	}
	if checked, ok := checkDigest(resp.Header, sha); checked && !ok {
		g.cache.DropPartial(plan.CacheKey)
		if rec != nil {
			rec.failAndDrop()
			rec = nil
		}
		g.verifyFail.Add(1)
		log.Printf("内容与上游声明的摘要不符，不入缓存：%s", safeUpstream(plan.Upstream))
		outcome = outcomeFail
		if sealed {
			abortBlobResponse(w, r)
		}
		return
	}
	if recoveryOwned {
		if rec == nil {
			// 恢复写盘失败后的普通流仍已通过全文 network digest，不落残缺缓存。
			g.st.RecordTraffic(store.TrafficBypass, store.KindOfKey(plan.CacheKey), sent)
			outcome, committed = outcomeOK, true
			return
		}
		if !strings.EqualFold(sha, rec.q.sha) {
			rec.failAndDrop()
			outcome = outcomeFail
			abortBlobResponse(w, r)
			return
		}
		e := store.CacheEntry{Key: plan.CacheKey, SHA256: sha, Size: sent,
			ContentType: resp.Header.Get("Content-Type"), ETag: resp.Header.Get("ETag"),
			LastModified: resp.Header.Get("Last-Modified"), Upstream: plan.Upstream.String(),
			CreatedAt: g.now().Unix(), TTL: int64(ttl.Seconds()), Verify: store.VerifyVerified}
		f, err := g.publishRecoveryBlobResult(plan, rec.q, g.recoveryPartPath(rec.q.identity), sent, rec.sess, &e)
		if err != nil {
			rec.failAndDrop()
			log.Printf("恢复缓存发布失败: %v", logging.SafeErr(err))
			return // 已发头，绝不 writeRecoveryError/第二响应
		}
		_ = f.Close()
		rec.completed = true
		_ = rec.sess.Drop()
		g.recordBlobProvenance(e.SHA256, plan)
		g.st.RecordTraffic(store.TrafficFill, store.KindOfKey(plan.CacheKey), sent)
		outcome, committed = outcomeOK, true
		return
	}
	// 与 fetch()/并行填充共用 blob 锁：否则落盘到写索引之间
	// 会被 janitor 当孤儿删掉。
	unlock := g.cache.LockBlob(sha)
	if _, err := g.cache.Commit(partPath, sha); err != nil {
		unlock()
		g.cache.DropPartial(plan.CacheKey)
		log.Printf("缓存落盘失败: %v", logging.SafeErr(err))
		return
	}
	committed = true
	e := store.CacheEntry{
		Key:          plan.CacheKey,
		SHA256:       sha,
		Size:         sent,
		ContentType:  resp.Header.Get("Content-Type"),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Upstream:     plan.Upstream.String(),
		CreatedAt:    g.now().Unix(),
		TTL:          int64(ttl.Seconds()),
		Verify:       verifyState(plan),
	}
	err := g.st.CachePut(e)
	unlock()
	if err != nil {
		log.Printf("写缓存索引失败 %s: %v", logging.SanitizeKey(plan.CacheKey), logging.SafeErr(err))
	} else {
		g.recordBlobProvenance(e.SHA256, plan)
	}
	g.cache.DropPartial(plan.CacheKey)
	g.st.RecordTraffic(store.TrafficFill, store.KindOfKey(plan.CacheKey), sent)
	outcome = outcomeOK
}

// keepPartial 保留半截文件供续传；无 ETag/Last-Modified 就丢，
// 免得旧版本前半段拼到新版本上。
// 续传点只认盘上真实字节（persisted）：长度对不上就丢，
// 否则下次会从不存在的位置拼起，得到中间缺一段的文件。
// savePartialOrDrop 决定这次断流能不能留下续传点。
// unverified 表示当前前缀来自「没有可比验证器、只能靠摘要兜底」的换源，
// 版本无法自证：宁可丢掉，也不能让下一次续传拿到错误前缀。
func (g *Gateway) savePartialOrDrop(plan *adapter.Plan, resp *http.Response, total, persisted int64, part *os.File, unverified bool) {
	if unverified {
		g.cache.DropPartial(plan.CacheKey)
		return
	}
	g.keepPartial(plan, resp, total, persisted, part)
}

// pickPartial 只接受绑定当前上游的 .part。来源变了就丢弃：把上一个源的半截
// 内容当成本源续传基点会写入错误字节（G0：resume 来源与实际回源来源一致）。
func (g *Gateway) pickPartial(key string, u *url.URL) *cache.PartialMeta {
	p, ok := g.cache.ReadPartial(key)
	if !ok {
		return nil
	}
	if u != nil && p.URL == u.String() {
		return p
	}
	g.cache.DropPartial(key)
	return nil
}

func (g *Gateway) keepPartial(plan *adapter.Plan, resp *http.Response, total, persisted int64, part *os.File) {
	partPath, metaPath := g.cache.PartialPaths(plan.CacheKey)
	if part != nil {
		part.Close()
	} else {
		// 这次没写盘就不新建续传点；元信息只在数据文件消失时清掉。
		if fi, err := os.Stat(partPath); err != nil || fi.Size() == 0 {
			_ = os.Remove(metaPath)
		}
		return
	}

	fi, err := os.Stat(partPath)
	if err != nil || fi.Size() == 0 {
		g.cache.DropPartial(plan.CacheKey)
		return
	}
	et := resp.Header.Get("ETag")
	lm := resp.Header.Get("Last-Modified")
	size := fi.Size()
	// 实际长度必须与预期一致：写盘中途失败时文件可能短一截，这种不能续。
	if size != persisted || total < 0 || size >= total || (et == "" && lm == "") {
		g.cache.DropPartial(plan.CacheKey)
		return
	}
	if err := g.cache.WritePartial(plan.CacheKey, cache.PartialMeta{
		URL:          plan.Upstream.String(),
		ETag:         et,
		LastModified: lm,
		ContentType:  resp.Header.Get("Content-Type"),
		Size:         total,
		Have:         size,
		Updated:      g.now().Unix(),
	}); err != nil {
		log.Printf("记录续传点失败: %v", logging.SafeErr(err))
		g.cache.DropPartial(plan.CacheKey)
	}
}

// passThrough 原样转发 Range/条件请求。401/403 直接回给客户端、不换源
// （换源等于替客户端猜权限）；404/410 换源但不冷却，429/5xx 同理。
func (g *Gateway) passThrough(w http.ResponseWriter, r *http.Request, plan *adapter.Plan) {
	if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
		unified.WriteBudgetExhausted(w)
		return
	}
	// 直通也要挑源：Range 常是大文件续传，绕过镜像等于把
	// 最费流量的请求丢回官方源。
	targets := g.targets(plan, nil)
	if !plan.Stream {
		// 注册表自己已经挑过源了：非流式只留官方源。但备用站点要一起留，
		// 否则裸名拉 ghcr 镜像的 HEAD/小清单会卡在 Docker Hub 的 401 上。
		var keep []fetchTarget
		for _, t := range targets {
			if t.c == nil || t.fb {
				keep = append(keep, t)
			}
		}
		targets = keep
	}

	var (
		resp    *http.Response
		err     error
		src     string
		chosen  *fetchTarget
		chosenT time.Time
	)
	for i, t := range targets {
		tt := t
		start := time.Now()
		rctx, perr := g.withRegistryPolicy(r.Context(), plan, sourceIDFor(t), logicalHostFor(t, plan), logicalHostFor(t, plan), t.u)
		if perr != nil {
			err = perr
			continue
		}
		req, rerr := http.NewRequestWithContext(rctx, r.Method, t.u.String(), nil)
		if rerr != nil {
			err = rerr
			continue
		}
		req.Header.Set("User-Agent", "mirror-lens/"+Version+" (+https://github.com/zggnh12345/mirror-lens)")
		req.Header.Set("Accept-Encoding", "identity")
		for _, k := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
			if v := r.Header.Get(k); v != "" {
				req.Header.Set(k, v)
			}
		}
		for k, vs := range plan.Header {
			for _, v := range vs {
				req.Header.Add(k, v)
			}
		}
		_, gerr := g.probeGate(rctx, plan, tt.c)
		if gerr != nil {
			err = gerr
			continue
		}
		resp, err = g.cli.Do(req)
		if err != nil {
			// 失败也由 reportSourceError → ReportOutcome 结算探测资格：
			// 先 gate() 释放会把令牌清零，随后的失败被当成无主结果丢弃。
			g.reportSourceError(plan.Sched(), tt, err, time.Since(start), scheduler.Hint{Mode: "pass", Stage: "fetch"})
			continue
		}
		// 裸格式（Docker Hub 名）的 401/403 说明镜像不在 Hub 上：
		// 后面还有备用站点（ghcr）就换过去，别直接把 401 丢给客户端。
		authFailover := plan.OnFallback != nil && isAuthDenied(resp.StatusCode)
		if (failoverStatus(resp.StatusCode) || authFailover) && i < len(targets)-1 {
			// 换源前先记这次响应（分母要有它）：5xx/429 进冷却，
			// 404/410 只记未命中不冷却；响应未写出时才换源。
			code, ra := resp.StatusCode, retryAfterHeader(resp.Header)
			resp.Body.Close()
			if isMiss(code) {
				metrics.SourceMiss(plan.Kind, code)
			}
			g.reportPass(plan.Sched(), tt, start, code, ra, passOK(code))
			continue
		}
		if t.c != nil {
			src = t.c.Name
			plan.Source = src
		}
		// 成功拿到可用响应才记住这个站点。之前写成「开始试就记」，
		// 主链成功、备链被取消时也会写，一次请求就把镜像锁死在
		// ghcr.io，后续全部 404/401。
		if tt.fb && plan.OnFallback != nil {
			plan.OnFallback(tt.fbHost)
		}
		chosen, chosenT = &tt, start
		break
	}
	if resp == nil {
		code := statusFor(err)
		log.Printf("透传失败 %s: %v", safeUpstream(plan.Upstream), logging.SafeErr(err))
		noStore(w.Header())
		markPolicyMissing(w, err)
		http.Error(w, fmt.Sprintf("%d %v", code, err), code)
		return
	}
	if sc := unified.FromContext(r.Context()); sc != nil {
		unreg, _ := sc.TrackBody(func() { resp.Body.Close() })
		defer unreg()
	}
	defer resp.Body.Close()

	copyHeader(w.Header(), resp.Header, "Content-Type", "Content-Length", "Content-Range",
		"Accept-Ranges", "ETag", "Last-Modified", "Content-Disposition", "Cache-Control", "Retry-After",
		"Docker-Content-Digest", "Docker-Distribution-Api-Version",
		// 稳定认证错误码：私有认证失败必须让客户端/验收脚本看见。
		"X-ML-Auth-Error",
		// 上游偶尔无视 Accept-Encoding: identity；不转发这个头，客户端会把
		// 压缩体当原文件写盘，拉取直接失败。
		"Content-Encoding")
	// 307 到 CDN 后落地响应常缺 Docker-Content-Digest，按请求路径补。
	// 这不是校验结果：X-ML-Digest: request 标明来源，
	// 免得把「补齐」读成「已验证」。
	if w.Header().Get("Docker-Content-Digest") == "" {
		if d := blobDigestFromPath(r.URL.Path); d != "" {
			w.Header().Set("Docker-Content-Digest", d)
			w.Header().Set("X-ML-Digest", "request")
		}
	}
	if src != "" {
		w.Header().Set("X-ML-Source", src)
	}
	if plan.NoStore {
		// 私有认证 Host：明确标记绕过，不读也不写共享缓存。
		//
		// 上游的 Cache-Control 不能透传：私有 manifest/blob 常带
		// public, max-age=31536000, immutable，一旦被反代/CDN 缓存，
		// 就等于把私有内容公开。这里强制 no-store，并清掉共享缓存标记。
		w.Header().Set("X-ML-Cache", "BYPASS")
		w.Header().Set("Cache-Control", "no-store, private")
		w.Header().Del("Expires")
		w.Header().Del("Age")
		w.Header().Del("Cache-Tag")
		w.Header().Del("Surrogate-Key")
		w.Header().Del("CDN-Cache-Control")
	} else {
		w.Header().Set("X-ML-Cache", "PASS")
	}
	w.WriteHeader(resp.StatusCode)
	// 直通也要归因：Range/HEAD 都走这条路，不记的话 429
	// 既不进熔断也不进 429 率。
	if r.Method == http.MethodHead {
		if chosen != nil {
			g.reportPass(plan.Sched(), *chosen, chosenT, resp.StatusCode, retryAfterHeader(resp.Header), passOK(resp.StatusCode))
		}
		return
	}
	n, cerr := io.Copy(w, resp.Body)
	g.st.RecordTraffic(store.TrafficBypass, store.KindOfKey(plan.CacheKey), n)
	if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
		// 预算耗尽中断了传输：这是本服务自己的终止条件，不能记成上游失败；
		// 已占用的探测资格是中性出口，显式归还。
		if chosen != nil && g.sched != nil {
			g.sched.ReleaseProbe(plan.Sched(), chosen.c)
		}
		return
	}
	if chosen != nil {
		g.reportPass(plan.Sched(), *chosen, chosenT, resp.StatusCode, retryAfterHeader(resp.Header), cerr == nil && passOK(resp.StatusCode))
	}
}

// retryableStatus：换一台源还可能成功。
// 5xx 是它自己出问题，429 是让我们慢点；其余 4xx 换源也一样。
func retryableStatus(code int) bool {
	return code >= 500 || code == http.StatusTooManyRequests
}

// failoverStatus 在 retryableStatus 之外再加上未命中：镜像上没有这个文件，
// 下一个源可能有。两种情况的区别只在记账——未命中不冷却源站。
func failoverStatus(code int) bool {
	return retryableStatus(code) || isMiss(code)
}

// passOK：429/5xx 是源在拒绝我们，要进冷却；
// 其余（含 404、304）是正常回答，只是内容不在。
func passOK(code int) bool {
	return !retryableStatus(code)
}

// reportPass 记一次直通回源结果；官方源（t.c == nil）无可归因，自动跳过。
func (g *Gateway) reportPass(kind string, t fetchTarget, start time.Time, code int, ra time.Duration, ok bool) {
	g.reportSource(kind, t, ok, time.Since(start), scheduler.Hint{Code: code, Mode: "pass", RetryAfter: ra, Stage: "fetch"})
}

func (g *Gateway) fail(w http.ResponseWriter, r *http.Request, plan *adapter.Plan, prev *store.CacheEntry, err error) {
	// 预算耗尽（含被 Scope 取消的在途 Attempt）必须走独立 503 通道，
	// 不能折叠成 502/401；此刻还没写响应头，仍可安全返回。
	if unified.IsBudgetExhausted(err) {
		unified.WriteBudgetExhausted(w)
		return
	}
	if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
		unified.WriteBudgetExhausted(w)
		return
	}
	var ue *upstreamError
	if errors.As(err, &ue) && (ue.Code == http.StatusNotFound || ue.Code == http.StatusGone) {
		g.st.CacheDelete(plan.CacheKey)
		noStore(w.Header())
		http.Error(w, fmt.Sprintf("404 上游返回 %d", ue.Code), http.StatusNotFound)
		return
	}
	if prev != nil {
		if !logging.IsAbort(err) {
			log.Printf("回源失败，用旧缓存 %s: %v", logging.SanitizeKey(plan.CacheKey), logging.SafeErr(err))
		}
		g.serveCached(w, r, plan, prev, "STALE", true)
		return
	}
	code := statusFor(err)
	if !logging.IsAbort(err) {
		log.Printf("回源失败 %s: %v", logging.SanitizeKey(plan.CacheKey), logging.SafeErr(err))
	}
	noStore(w.Header())
	markPolicyMissing(w, err)
	setRetryAfter(w, err)
	setAuthChallenge(w, err)
	http.Error(w, fmt.Sprintf("%d %v", code, err), code)
}

// setAuthChallenge 只透传最终选定的上游错误里的 WWW-Authenticate。
// 最终错误必须来自官方目标；候选源和 fallback 的挑战不能出现在这里，
// 但仍由调用链保证“候选错误不会成为最终错误”，本函数不重复判断来源。
func setAuthChallenge(w http.ResponseWriter, err error) {
	var ue *upstreamError
	if errors.As(err, &ue) && ue.Challenge != "" && isAuthDenied(ue.Code) {
		w.Header().Set("WWW-Authenticate", ue.Challenge)
	}
}

// blobDigestFromPath 从 /v2/<name>/blobs/<digest> 取摘要；
// 不是 blob 路径返回空。
func blobDigestFromPath(p string) string {
	i := strings.LastIndex(p, "/blobs/")
	if i < 0 {
		return ""
	}
	d := p[i+len("/blobs/"):]
	if !strings.HasPrefix(d, "sha256:") || strings.ContainsAny(d, "/?#") || len(d) != len("sha256:")+64 {
		return ""
	}
	return d
}

// parseContentRange 解析 "bytes 100-499/1234"，总长未知时返回 -1。
func parseContentRange(s string) (start, end, total int64, err error) {
	if !strings.HasPrefix(s, "bytes ") {
		return 0, 0, 0, fmt.Errorf("Content-Range 格式不对: %q", s)
	}
	s = strings.TrimPrefix(s, "bytes ")
	slash := strings.LastIndex(s, "/")
	if slash < 0 {
		return 0, 0, 0, fmt.Errorf("Content-Range 缺总长: %q", s)
	}
	rangePart, totalPart := s[:slash], s[slash+1:]
	dash := strings.Index(rangePart, "-")
	if dash < 0 {
		return 0, 0, 0, fmt.Errorf("Content-Range 缺区间: %q", s)
	}
	start, err = strconv.ParseInt(rangePart[:dash], 10, 64)
	if err != nil {
		return 0, 0, 0, err
	}
	end, err = strconv.ParseInt(rangePart[dash+1:], 10, 64)
	if err != nil {
		return 0, 0, 0, err
	}
	if end < start {
		return 0, 0, 0, fmt.Errorf("Content-Range 区间倒置: %q", s)
	}
	if totalPart == "*" {
		return start, end, -1, nil
	}
	total, err = strconv.ParseInt(totalPart, 10, 64)
	return start, end, total, err
}

var errSwitchIncomplete = errors.New("换源响应未完整结束")

// switchBodyEOFTimeout 是无 Content-Length 的 206 在读完预期字节后，
// 再读 1 字节确认 EOF 的独立超时。超时不能当作 EOF。
const switchBodyEOFTimeout = 2 * time.Second

// switchBody 把换源接管的 206 Body 限制在 total-sent 字节内，并在结束时
// 证明响应确实完整：
//   - 有 Content-Length：读满即 EOF，不额外等待；
//   - 无 Content-Length/chunked：读满后再读 1 字节，必须 EOF，读到字节算超长；
//   - 二次读取超时/出错：完整性无法证明，返回错误。
type switchBody struct {
	rc       io.ReadCloser
	remain   int64
	checkEOF bool
	timeout  time.Duration
	err      error
	once     sync.Once
	closeErr error
}

func newSwitchBody(rc io.ReadCloser, remain int64, checkEOF bool, timeout time.Duration) *switchBody {
	return &switchBody{rc: rc, remain: remain, checkEOF: checkEOF, timeout: timeout}
}

func (b *switchBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if b.remain > 0 {
		if int64(len(p)) > b.remain {
			p = p[:b.remain]
		}
		n, err := b.rc.Read(p)
		b.remain -= int64(n)
		if err != nil {
			if errors.Is(err, io.EOF) {
				if b.remain > 0 {
					b.err = errSwitchIncomplete
					return n, b.err
				}
				return n, io.EOF
			}
			b.err = err
			return n, err
		}
		if n == 0 {
			b.err = errSwitchIncomplete
			return 0, b.err
		}
		return n, nil
	}
	if !b.checkEOF {
		return 0, io.EOF
	}
	b.checkEOF = false
	var one [1]byte
	timer := time.AfterFunc(b.timeout, func() { _ = b.Close() })
	n, err := b.rc.Read(one[:])
	if !timer.Stop() {
		// 超时已经触发 Close：阻塞的 Read 被解除，但不能把超时当成 EOF。
		b.err = errSwitchIncomplete
		return 0, b.err
	}
	if n > 0 {
		b.err = errOverrun
		return n, b.err
	}
	if errors.Is(err, io.EOF) {
		return 0, io.EOF
	}
	if err == nil {
		b.err = errSwitchIncomplete
		return 0, b.err
	}
	b.err = err
	return 0, err
}

func (b *switchBody) Close() error {
	b.once.Do(func() { b.closeErr = b.rc.Close() })
	return b.closeErr
}

func copyHeader(dst, src http.Header, keys ...string) {
	for _, k := range keys {
		if v := src.Get(k); v != "" {
			dst.Set(k, v)
		}
	}
}

// oneSource 给面板用的源名列表；没有镜像源时写“官方”。
func oneSource(t *fetchTarget) []string {
	if t == nil || t.c == nil {
		return []string{"官方"}
	}
	return []string{t.c.Name}
}

// getBuf 取一块 64KB 缓冲。池可能没初始化（测试里直接构造 Gateway），
// 那时退化成一次分配，不能 Get 出 nil 再断言。
func (g *Gateway) getBuf() []byte {
	if v := g.bufs.Get(); v != nil {
		return *v.(*[]byte)
	}
	return make([]byte, 64<<10)
}

// putBuf 归还转发缓冲。池里的切片长度固定 64KB，写入方只借 len 前缀。
func (g *Gateway) putBuf(b []byte) {
	if cap(b) >= 64<<10 {
		b = b[:cap(b)]
		g.bufs.Put(&b) // 存指针，避免 Put 时把切片装箱分配
	}
}
