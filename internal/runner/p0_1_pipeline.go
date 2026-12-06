package runner

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// p0_1_pipeline.go — P0-1 实施：collectOne（阶段1）/ commitAndFinish（阶段2）
// 与受保护提交 commitWithToken。严格遵循 G1 冻结设计 §4/§5/§6。
// 保留 P0-3-R1 已验收的双通道安全信号（TamperedKinds），只改变其调用时机
// 与代次/快照绑定（G1 授权边界：不改 P0-3 行为契约，只改 commitProbeResults 调用时机）。

// probeAll 对一个 Source 的所有适用协议并发探测，返回 (kind -> Result)。
// 网络探测只在 ctx 内、不持任何 sl.mu；ctx 派生自 e.lifecycleCtx（DR4-01）。
// slotForSource 取 Source 的协调槽位，并用持久化 generation 初始化（Stage D）。
// 测试用 Store（st=nil 或无 generation 行）回退到旧 get()，保持测试等价；
// 生产 Store 读到有效 gen 时走 getWithGen，关闭跨重启 ABA 窗口。
func (e *Engine) slotForSource(id int64) *sourceSlot {
	if e.st != nil {
		if g, err := e.st.NodeGeneration(id); err == nil && g > 0 {
			if sl, ok := e.slots.getWithGen(id, g); ok {
				return sl
			}
		}
	}
	return e.slots.get(id)
}

// probeAll 对一个 Source 的所有适用协议并发探测，返回 (kind -> Result)。
// 网络探测只在 ctx 内、不持任何 sl.mu；ctx 派生自 e.lifecycleCtx（DR4-01）。
func (e *Engine) probeAll(s store.Source, tier int, ctx context.Context, expected string) map[string]probe.Result {
	if e.test != nil && e.test.probePanic {
		panic("test: probeAll panic in parent goroutine")
	}
	kinds := kindsFor(s, tier)
	res := make(map[string]probe.Result, len(kinds))
	var mu sync.Mutex
	var wg sync.WaitGroup
	// T27：子 goroutine panic 无法被上层 recover（会崩进程）。测试模式下，
	// 子 goroutine 先 recover 把 panic 值经 channel 转发给父 goroutine，父在
	// wg.Wait() 后原样重抛——等价于子 panic 的收尾/传播语义，且不崩测试进程。
	// 生产路径（childPanicForward=false）无 channel、无 recover，行为完全不变。
	var childPanic chan interface{}
	if e.test != nil && e.test.childPanicForward {
		childPanic = make(chan interface{}, len(kinds))
	}
	for _, k := range kinds {
		wg.Add(1)
		go func(kind string) {
			defer wg.Done()
			if childPanic != nil {
				defer func() {
					if r := recover(); r != nil {
						childPanic <- r
					}
				}()
			}
			if e.test != nil && e.test.probeEnter != nil {
				e.test.probeEnter(probeRunToken{sourceID: s.ID, tier: tier}, kind)
			}
			if e.test != nil && e.test.childPanicForward && kind == "docker" {
				panic("test: child goroutine panic")
			}
			r := e.runProbe(ctx, kind, s.BaseURL, tier, expected)
			mu.Lock()
			res[kind] = r
			mu.Unlock()
		}(k)
	}
	wg.Wait()
	if childPanic != nil {
		select {
		case r := <-childPanic:
			panic(r) // 在父 goroutine 原样重抛，交给 collectOne 的 defer 收尾
		default:
		}
	}
	return res
}

// collectOne 保留原签名，作为非 Round 路径的兼容包装：
// 新增的 Round 票据传递由 collectOneWithRound 承载，本函数恒传零值票据。
func (e *Engine) collectOne(s store.Source, tier int, roundHint uint64, expected string) (pending, bool) {
	return e.collectOneWithRound(s, tier, roundTicket{}, expected)
}

// collectOneWithRound 是 P0-1 §4.1 阶段1的实际实现：取槽位 + 捕获 token +
// 注册 Round 成员 + 网络探测 + 收集结果（不提交）。
// 策略快照前移到 tryStart 之前（DR3-01）；tryStart 成功后一次性构造完整 token
// 并绑定 settler（DR2-05/DR3-01），defer 覆盖 tryStart 成功后任一 panic。
// 相对 collectOne 只增两处：(a) tryStartTicket 成功后注册 Round 成员；
// (b) token.round = tk。其余（gens 快照、settler、setCancelWithTicket、
// probeAll、panic defer）完全不变。
func (e *Engine) collectOneWithRound(s store.Source, tier int, tk roundTicket, expected string) (pending, bool) {
	// EP-P0-01：没有任何 enabled 且可用的 Endpoint 时不可路由，禁止回退
	// sources.base_url 拨号。
	_, routable, rerr := e.st.SourceRouteOrigin(s.ID)
	if rerr != nil {
		log.Printf("runner: route endpoint %d: %v", s.ID, rerr)
		return pending{}, false
	}
	if !routable {
		return pending{}, false
	}
	if e.test != nil && e.test.gensPanic {
		panic("test: gens panic before tryStart")
	}
	gens := hubGensFromSource(s)
	if gens == nil {
		gens = map[string]int64{} // 非 nil 空快照 + hasGens=true（F-13，防 nil 跳过 CAS）
	}
	sl := e.slotForSource(s.ID) // 捕获具体 sl 实例，全程只用这一个 sl（补强1/DR2-04）；gen 从持久化载入
	gen, attempt, started := sl.tryStartTicket(tier)
	if !started {
		return pending{}, false // 已有在途，rerun 已合并，不建并发任务
	}
	// (a) 注册 Round 成员：tk.rd != nil 表示本任务属于 tier3 路径 B。
	// 顺序：sl.mu（此处由 tryStartTicket 持有后释放，注册时再次持有）→
	// e.roundGate → rd.barrier.Lock() → 写 members[id]。
	// 若 rd 已 seal/失效/不再是 activeRound，放弃任务绑定（settler 仍收尾，不提交）。
	if tk.rd != nil {
		// 候选 origin → Endpoint 身份在进入槽位锁之前解析；解析失败/歧义
		// 一律放弃绑定（不猜测 Endpoint），由下一轮重新发现。
		epID, epGen, ierr := e.st.EndpointIdentity(s.ID, s.BaseURL)
		var ok bool
		if ierr == nil {
			sl.mu.Lock()
			ok = e.roundRegister(tk.rd, &tk, s.ID, s.BaseURL, gen, epID, uint64(epGen))
			sl.mu.Unlock()
		} else {
			log.Printf("runner: endpoint identity %d/%s: %v", s.ID, s.BaseURL, ierr)
		}
		if !ok {
			st0 := &settler{sl: sl, token: probeRunToken{
				sourceID: s.ID, runGen: gen, attempt: attempt, baseURL: s.BaseURL,
				gens: gens, hasGens: true, tier: tier, round: tk,
			}}
			st0.settle(e)
			return pending{}, false
		}
	}
	token := probeRunToken{
		sourceID: s.ID, runGen: gen, attempt: attempt, baseURL: s.BaseURL,
		gens: gens, hasGens: true, tier: tier, round: tk, // (b) 票据随任务传递到 COMMIT
	}
	st := &settler{sl: sl, token: token} // 建立即完整绑定
	// DR2-01/DR3-01：defer 注册于 token 完整绑定之后，覆盖 tryStart 后任一 panic。
	defer func() {
		if r := recover(); r != nil {
			st.settle(e)
			panic(r)
		}
	}()

	ctx, cancel := context.WithTimeout(e.lifecycleCtx, e.opt.Timeout)
	if !sl.setCancelWithTicket(gen, attempt, cancel) {
		st.settle(e) // 放弃提交路径同样立即收尾
		return pending{}, false
	}
	defer cancel()

	out := e.probeAll(s, tier, ctx, expected)

	// 把结果转成带 kind 的切片，供 consensus 过滤 docker 票。
	results := make(map[string]probeResultWithKind, len(out))
	for k, r := range out {
		results[k] = probeResultWithKind{kind: k, res: r}
	}
	return pending{sl: sl, src: s, token: token, outcome: probeOutcome{token: token, results: results}, settler: st}, true
}

// commitAndFinish 是 P0-1 §4.1 阶段2：consensus 后受保护提交 + 恰好一次收尾。
// 调用方（Run/RunSource/dispatchRerun/Wake）已在入口取租约并 defer release。
func (e *Engine) commitAndFinish(p pending) {
	if p.settler == nil {
		return
	}
	defer p.settler.settle(e) // 提交成功/失败/panic 都收尾；Once 保证唯一
	if e.lifecycleCtx.Err() != nil {
		return // 关闭期间放弃提交，但 defer 仍收尾
	}
	if e.test != nil && e.test.commitToken != nil {
		e.test.commitToken(p.token)
	}
	if e.test != nil && e.test.commitPanic {
		panic("test: commit panic between phases")
	}
	// 全部写点线性化在 commitIfRoundValid 内（DR1-01/§2.2）：AddCheck/TouchProbe/
	// CommitHubProbe。Round 路径持 barrier.RLock 从最后检查覆盖到 COMMIT；
	// 非 Round 路径（零值票据）退化为原 commitIfValid 的 gen 校验语义。
	// expected/DigestOK 已在 Run 阶段1 consensus 后写入 outcome（§4.2）。
	accepted, committed, err := p.sl.commitIfRoundValid(
		p.token.runGen, p.token.attempt, p.token.round, func() error {
			return e.commitWithToken(p.src, p.outcome, p.token)
		})
	_ = accepted // Round 拒绝时 committed=false，不触发 Changed()；测试经 commitEnter/hubCommit 计数观测

	// P0-3 行为契约：成功应用探测结果后通知调度器失效候选/sticky 缓存。
	// 必须在 commitIfValid 返回后（sl.mu 已释放）执行，避免在 sl.mu 内嵌套 s.mu。
	// 仅当代次准入成功且提交成功才通知；代次拒绝/提交错误/生命周期取消/panic 均不通知。
	// Changed() 仅用于缓存失效，不承担探测派发职责（§7.4）。
	if committed && err == nil {
		// §7.1 持久化 one-shot：成功提交后推进 DB 代次，使旧 runGen 在
		// 重启后重新载入时因与 DB gen 不匹配而被拒（权威防重）。
		if berr := e.st.BumpSourceGeneration(p.token.sourceID); berr != nil {
			log.Printf("runner: bump source generation %d: %v", p.token.sourceID, berr)
		}
		e.Changed()
	}
	if err != nil {
		log.Printf("runner: commit_if_valid %d/%d: %v", p.token.sourceID, p.token.tier, err)
	}
}

// vote 是 consensus 投票项（kind + 结果），供 docker 票过滤用。
type vote struct {
	kind string
	res  probe.Result
}

// commitWithToken 在 commitIfValid 持锁回调内执行三个写点（§5.5 / §8.1）：
// ① AddCheck（独立 SQL）② TouchProbe（独立 SQL）③ CommitHubProbe（自身单事务）。
// 使用 token 的 baseURL 快照与 gens 快照（探测起点），不重新读取 cur。
// 保留 P0-3 双通道：AddCheck 失败的 Tampered 结果进入 TamperedKinds 独立安全信号。
func (e *Engine) commitWithToken(s store.Source, outcome probeOutcome, token probeRunToken) error {
	if e.test != nil && e.test.commitEnter != nil {
		e.test.commitEnter(token)
	}
	if e.test != nil && e.test.commitErr != nil {
		return e.test.commitErr // 测试替身：模拟提交错误（验证失败路径不通知）
	}
	// Round 票据的 Endpoint 身份在写库前再校验一次：Endpoint 被停用/退役/
	// 改址都会 bump gen，此处不匹配即整笔拒绝（G3 P0：旧票据不得写回）。
	if token.round.isBound() && !token.round.rd.isValid() {
		return fmt.Errorf("round %d 已失效，拒绝迟到票据写回", token.round.id)
	}
	if token.round.isBound() && token.round.member.endpointID > 0 {
		ok, err := e.st.EndpointCurrent(token.round.member.endpointID, int64(token.round.member.endpointGen))
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("endpoint %d gen %d 已失效，拒绝提交旧票据",
				token.round.member.endpointID, token.round.member.endpointGen)
		}
	}
	results := make(map[string]probe.Result, len(outcome.results))
	for k, v := range outcome.results {
		results[k] = v.res
	}
	addErrs := map[string]error{}
	for kind, r := range results {
		c := store.Check{
			SourceID: s.ID, Kind: kind, Tier: token.tier,
			EndpointID: token.round.member.endpointID,
			OK:         r.OK, LatencyMS: r.LatencyMS, SpeedKBps: r.SpeedKBps,
			Digest: r.Digest, DigestOK: r.DigestOK, BlobOK: r.BlobOK,
			TTFBMS: r.TTFBMS, TLSOK: r.TLSOK, CertDays: r.CertDays,
			HTTPCode: r.HTTPCode, Error: r.Error, TS: time.Now().Unix(),
		}
		if err := e.st.AddCheck(c); err != nil {
			log.Printf("runner: add check %d/%s: %v", s.ID, kind, err)
			addErrs[kind] = err
		}
	}
	// 双通道分流：AddCheck 成功的结果保留；失败但 Tampered 的 kind 进独立安全信号。
	res := make(map[string]probe.Result, len(results))
	var tamperedKinds []string
	for kind, r := range results {
		if err := addErrs[kind]; err != nil {
			if k := tamperedKindFor(kind, err, r); k != "" {
				tamperedKinds = append(tamperedKinds, k)
			}
			continue
		}
		res[kind] = r
	}
	if len(res) == 0 && len(tamperedKinds) == 0 {
		return nil // 无成功结果、无安全信号：不提交、不 TouchProbe（与原语义一致）
	}
	if err := e.st.TouchProbe(s.ID); err != nil {
		log.Printf("runner: touch probe %d: %v", s.ID, err)
	}
	hc := store.HubCommit{
		SourceID:        s.ID,
		BaseURLSnapshot: token.baseURL, // 探测起点快照（§6.2）
		Results:         toHubResults(res),
		TamperedKinds:   tamperedKinds, // P0-3 双通道安全信号，保留
		Tier:            token.tier,
		Gens:            token.gens, // 探测起点策略快照（§6.1），不重新读 cur
		Now:             time.Now().Unix(),
	}
	if e.test != nil && e.test.hubCommit != nil {
		e.test.hubCommit(hc)
	}
	_, err := e.st.CommitHubProbe(hc)
	if err != nil {
		log.Printf("runner: commit hub probe %d: %v", s.ID, err)
	}
	return err
}
