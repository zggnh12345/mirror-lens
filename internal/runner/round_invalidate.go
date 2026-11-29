package runner

// round_invalidate.go — 3.5.26 T42 / P3：Round 失效护栏（方案 §3.2 / §4）。
//
// 锁序严格 slot → gate → barrier（冻结 C8）：调用方必须已持目标 Source 的
// sl.mu；acquireRoundGate 先取 roundGate，在 gate 内做 O(1) 成员判定，仅当
// 目标是活动 Round 的成员时才取该 Round 的 barrier 独占写锁。
//
// 5 秒 deadline 共用一次计时（TryLock 轮询 + Gosched 退避），超时发生在
// Store 事务开始前：slot/gate/barrier 三把锁中任一把未取得即原样释放已持
// 有的锁并 abort，零内存副作用、零 DB 副作用。

import (
	"runtime"
	"time"
)

// roundGuard 把 e.roundGate + 条件 Round 独占屏障封装为一个准入区间。
type roundGuard struct {
	e           *Engine
	rd          *round
	gateHeld    bool
	barrierHeld bool
}

// tryLockUntil 在 deadline 前轮询 TryLock；成功返回 true，超时返回 false。
// 每轮让出处理器并微小休眠，避免高竞争下 CPU 空转（方案 §7）。
func tryLockUntil(mu interface{ TryLock() bool }, deadline time.Time) bool {
	for {
		if mu.TryLock() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		runtime.Gosched()
		time.Sleep(100 * time.Microsecond)
	}
}

// acquireRoundGuard 按 slot(调用方已持) → gate → barrier 顺序获取护栏。
// gate 内读 activeRound 并做 O(1) 成员判定；非成员/无活动 Round 时只持 gate。
// 获取失败返回 (zero, false)，不持有任何锁（调用方的 sl.mu 仍由其负责释放）。
func (e *Engine) acquireRoundGuard(id int64, deadline time.Time) (roundGuard, bool) {
	g := roundGuard{e: e}
	if !tryLockUntil(&e.roundGate, deadline) {
		return roundGuard{}, false
	}
	g.gateHeld = true
	rd := e.activeRound
	if rd == nil {
		// 无活动 Round：仅持 gate，供调用方在事务期间阻止 roundBegin/Seal/End。
		return g, true
	}
	if _, ok := rd.memberTicket(id); !ok {
		// 非成员：不取 barrier，不阻塞在途共享消费者（C8）。
		g.rd = rd
		return g, true
	}
	if !tryLockUntil(&rd.barrier, deadline) {
		g.abort()
		return roundGuard{}, false
	}
	g.barrierHeld = true
	g.rd = rd
	return g, true
}

// commit 仅在 Store 事务 COMMIT 成功后调用：
// 若持 barrier（成员）→ 置 rd.valid=false → 释放 barrier；随后释放 gate。
func (g *roundGuard) commit() {
	if g.barrierHeld && g.rd != nil {
		g.rd.valid = false // barrier 写锁内，符合 coord.go 的 valid 契约
	}
	g.release()
}

// abort 在事务未变更/失败/deadline 超时时调用：只释放锁，不改内存状态。
func (g *roundGuard) abort() { g.release() }

func (g *roundGuard) release() {
	if g.barrierHeld && g.rd != nil {
		g.barrierHeld = false
		g.rd.barrier.Unlock()
	}
	if g.gateHeld {
		g.gateHeld = false
		g.e.roundGate.Unlock()
	}
}
