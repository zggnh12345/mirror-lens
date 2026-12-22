package gateway

import (
	"sync"
	"time"
)

// write_admission.go — P2-B 写入准入协议（任务书 §3.4 / §3.3）。
//
// 每代原子许可：beginWrite 获准才写、endWrite 释放；
// 状态机 ACTIVE → CLOSING → DRAINED → RETIRED；Drain 超时旁路 QUARANTINED。
// Freeze 的线性化点是 ACTIVE→CLOSING（记录 freezeAt），此后 beginWrite 一律拒绝。
//
// 锁不成环（§2.2 / §3.4）：
//  - mu 只保护状态与计数，绝不持锁等待 worker 退出 / Drain；
//  - awaitDrain 用条件通道 + 短轮询，等待期间不持有 mu；
//  - 任何持锁路径都不调用 endWrite / worker 退出等待。
//
// Drain 超时谓词（§3.3 冻结）：now − freezeAt > drainTimeout 且 activeWrites > 0
// 才进 QUARANTINED；30s 内归零进 DRAINED。时钟与阈值可注入（T20 用 fake clock）。

const defaultDrainTimeout = 30 * time.Second

type admissionState string

const (
	admitActive      admissionState = "ACTIVE"
	admitClosing     admissionState = "CLOSING"
	admitDrained     admissionState = "DRAINED"
	admitRetired     admissionState = "RETIRED"
	admitQuarantined admissionState = "QUARANTINED"
)

type writeAdmission struct {
	mu           sync.Mutex
	genID        string
	state        admissionState
	active       int
	freezeAt     time.Time
	drainTimeout time.Duration
	now          func() time.Time
	changed      chan struct{} // endWrite 唤醒 awaitDrain（非阻塞发送）
}

func newWriteAdmission(genID string, now func() time.Time, timeout time.Duration) *writeAdmission {
	if now == nil {
		now = time.Now
	}
	if timeout <= 0 {
		timeout = defaultDrainTimeout
	}
	return &writeAdmission{
		genID:        genID,
		state:        admitActive,
		drainTimeout: timeout,
		now:          now,
		changed:      make(chan struct{}, 1),
	}
}

func (a *writeAdmission) signal() {
	select {
	case a.changed <- struct{}{}:
	default:
	}
}

// beginWrite 是唯一的写入准入点：只有 ACTIVE 且代次匹配才原子 +1。
func (a *writeAdmission) beginWrite(genID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state != admitActive || genID != a.genID {
		return false
	}
	a.active++
	return true
}

// endWrite 释放许可；归零时唤醒等待屏障。
func (a *writeAdmission) endWrite(genID string) {
	a.mu.Lock()
	if genID != a.genID || a.active <= 0 {
		a.mu.Unlock()
		return
	}
	a.active--
	zero := a.active == 0
	a.mu.Unlock()
	if zero {
		a.signal()
	}
}

// freeze 是 ACTIVE→CLOSING 的线性化点；记录 freezeAt 作为 Drain 计时起点。
// 绝不在此等待 worker 退出。
func (a *writeAdmission) freeze(genID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state != admitActive || genID != a.genID {
		return false
	}
	a.state = admitClosing
	a.freezeAt = a.now()
	return true
}

// awaitDrain 等待 activeWrites 归零进 DRAINED；超时且仍有活动写则进 QUARANTINED。
// 返回到达的终态。等待期间不持有 mu，锁不成环。
func (a *writeAdmission) awaitDrain(genID string) admissionState {
	for {
		a.mu.Lock()
		if genID == a.genID {
			switch a.state {
			case admitDrained, admitRetired, admitQuarantined:
				st := a.state
				a.mu.Unlock()
				return st
			case admitClosing:
				if a.active == 0 {
					a.state = admitDrained
					a.mu.Unlock()
					a.signal()
					return admitDrained
				}
				deadline := a.freezeAt.Add(a.drainTimeout)
				if a.now().After(deadline) && a.active > 0 {
					a.state = admitQuarantined
					a.mu.Unlock()
					a.signal()
					return admitQuarantined
				}
			}
		}
		a.mu.Unlock()
		// 短轮询 + 条件通道：等待真实时间极短；超时判定用注入时钟，
		// 不 sleep 等满 30s，也不无限等待冒充超时。
		wait := 5 * time.Millisecond
		select {
		case <-a.changed:
		case <-time.After(wait):
		}
	}
}

// canCleanup 表示屏障已通过、可以安全清理临时区：DRAINED，或 QUARANTINED
// 但 worker 已全退（active==0）。QUARANTINED 且仍有活动写时禁止清理/退休。
func (a *writeAdmission) canCleanup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.state {
	case admitDrained:
		return true
	case admitQuarantined:
		return a.active == 0
	default:
		return false
	}
}

// retire 在清理完成后推进 DRAINED→RETIRED（或 QUARANTINED 且已归零→RETIRED）。
func (a *writeAdmission) retire() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state == admitDrained || (a.state == admitQuarantined && a.active == 0) {
		a.state = admitRetired
		return true
	}
	return false
}

func (a *writeAdmission) stateOf() admissionState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

func (a *writeAdmission) activeWrites() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active
}

// guardedWrite 把「准入 + 执行 + 释放」封装成一次受保护写；fn 开始前必须已获准。
// 冻结后再次调用直接返回 false，旧代 worker 无法在新代写入。
func (a *writeAdmission) guardedWrite(genID string, fn func()) bool {
	if !a.beginWrite(genID) {
		return false
	}
	defer a.endWrite(genID)
	if fn != nil {
		fn()
	}
	return true
}
