package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var errFrontierCandidate = errors.New("candidate body incomplete")

// One slot per scheduled range. The delivery goroutine alone advances owner.
// mu serializes promotion with write reports, never network, disk or client I/O.
type parallelFrontier struct {
	mu      sync.Mutex
	owner   int
	slots   []frontierSlot
	blocks  chan frontierBlock
	ctx     context.Context
	adm     *writeAdmission
	loop    *deliveryLoop
	ctrl    *handoverController
	chunk   int64
	sampled *fetchTarget
}
type frontierSlot struct {
	target *fetchTarget
	since  time.Time
	stored int64 // acknowledged temp prefix, local to this range
}
type frontierBlock struct {
	off  int64
	data []byte
	ack  chan struct{}
}
type frontierWriter struct {
	f      *parallelFrontier
	id     int
	file   io.WriterAt
	ack    chan struct{}
	cursor int64 // next range-relative read, retained across retries
}

func (f *parallelFrontier) promote(stored int64) {
	if stored >= f.loop.total || stored%f.chunk != 0 {
		return
	}
	f.mu.Lock()
	f.owner = int(stored / f.chunk)
	f.slots[f.owner].since = time.Now()
	// sampled retained across segment promotion: snapshot() compares source
	// identity and only resets the window when the measurement source changes.
	f.mu.Unlock()
}

// A retry is a new measurement, even when its source ID is unchanged.
func (w *frontierWriter) attempt(t fetchTarget) {
	w.f.mu.Lock()
	s := &w.f.slots[w.id]
	s.target = &t
	s.since = time.Now()
	if w.f.owner == w.id && sameMeasurementSource(w.f.sampled, &t) {
		// Retry of the same segment by the same source is a fresh measurement;
		// snapshot() must reset even though the source identity is unchanged.
		w.f.sampled = nil
	}
	w.f.mu.Unlock()
}

func (w *frontierWriter) WriteAt(b []byte, off int64) (int, error) {
	if off != w.cursor {
		return 0, fmt.Errorf("frontier: block offset %d want %d", off, w.cursor)
	}
	f := w.f
	gen := f.loop.area.generation()
	f.mu.Lock()
	if f.ctx.Err() != nil {
		f.mu.Unlock()
		return 0, f.ctx.Err()
	}
	// Reserve this buffer before admitting a temp write. A promotion during
	// WriteAt revokes the unreported write: only the retained buffer is sent.
	direct := f.owner == w.id
	if !direct && !f.adm.beginWrite(gen) {
		f.mu.Unlock()
		return 0, errAdmissionClosed
	}
	f.mu.Unlock()
	if !direct {
		err := writeAtFull(w.file, b, off)
		f.adm.endWrite(gen)
		f.mu.Lock()
		direct = f.owner == w.id
		if err == nil && !direct && f.ctx.Err() == nil {
			f.loop.budget.materializeBlocks(gen, strconv.Itoa(w.id), int64(len(b)))
			f.slots[w.id].stored += int64(len(b))
		}
		f.mu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	if direct {
		block := frontierBlock{int64(w.id)*f.chunk + off, b, w.ack}
		select {
		case f.blocks <- block:
		case <-f.ctx.Done():
			return 0, f.ctx.Err()
		}
		// Never reuse a borrowed buffer before delivery. On cancel the copy
		// exits with an error, so no subsequent Read may overwrite this slice.
		select {
		case <-w.ack:
		case <-f.ctx.Done():
			return 0, f.ctx.Err()
		}
	}
	w.cursor += int64(len(b))
	return len(b), nil
}

// Only the next range may bypass a waiting temp reservation. Its worker
// becomes a dedicated network owner, with no temp file or speculative bytes.
func (f *parallelFrontier) reserve(i int, key string, length int64) (bool, error) {
	for {
		if err := f.ctx.Err(); err != nil {
			return false, err
		}
		f.mu.Lock()
		direct := f.owner == i
		f.mu.Unlock()
		if direct {
			return false, nil
		}
		if f.loop.budget.reserve(f.loop.area.generation(), key, length) {
			return true, nil
		}
		select {
		case <-f.ctx.Done():
			return false, f.ctx.Err()
		case <-f.loop.budget.changed:
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// sameMeasurementSource reports whether two targets are the same measurement
// source. Official direct (c == nil, ID 0) is one source; distinct
// configured candidates are distinct even when ID 0. URL changes within one
// candidate ID do not restart the slow window.
func sameMeasurementSource(a, b *fetchTarget) bool {
	if a == nil || b == nil {
		return false
	}
	if a.c == nil && b.c == nil {
		return true
	}
	if a.c == nil || b.c == nil {
		return false
	}
	return a.c.ID != 0 && a.c.ID == b.c.ID
}

func (f *parallelFrontier) snapshot() frontierSlot {
	_, s := f.snapshotOwner()
	return s
}

// snapshotOwner returns the owner index and its slot captured under the same
// lock so callers never pair a newer slot with a stale owner index.
func (f *parallelFrontier) snapshotOwner() (int, frontierSlot) {
	f.mu.Lock()
	idx := f.owner
	s := f.slots[idx]
	// 已完整预取的前沿段不是网络测量源（§3.7）：不把预取 target 写进
	// sampled（避免它污染后续测量源比较），也不在此 reset 清空既有 samples；
	// 仅由 evaluate 预取分支清零未落样本的当前累计。测量源判等只对在测 Owner 段发生。
	prefetched := s.stored >= min(f.chunk, f.loop.total-int64(idx)*f.chunk)
	changed := s.target != nil && !prefetched && s.target != f.sampled
	prev := f.sampled
	if changed {
		// Update under f.mu: attempt() clears sampled from worker goroutines.
		f.sampled = s.target
	}
	f.mu.Unlock()
	if changed {
		continuing := sameMeasurementSource(prev, s.target)
		f.ctrl.SetTarget(s.target)
		if !continuing {
			f.ctrl.sw.resetForOwnerPromotion()
			f.ctrl.sw.winStart = s.since
			f.ctrl.sw.lastAt = s.since
			f.ctrl.win.restart(f.loop.stored)
			f.ctrl.win.at = s.since
			f.ctrl.SetWinBucket()
		}
	}
	return idx, s
}

func (f *parallelFrontier) currentOwner() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owner
}

func (f *parallelFrontier) slotStored(id int) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.slots[id].stored
}

func (f *parallelFrontier) submit(b []byte, off int64, network bool) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	if network {
		f.snapshot()
		f.ctrl.sw.add(int64(len(b)))
	}
	start := time.Now()
	prev := f.currentOwner()
	if err := f.loop.submitOwnerBlock(b, off); err != nil {
		return err
	}
	if prev == f.currentOwner() {
		f.ctrl.sw.addWrite(time.Since(start))
	}
	f.ctrl.AppendRing(off, b)
	return nil
}

func (f *parallelFrontier) evaluate() bool {
	c := f.ctrl
	if f.ctx.Err() != nil || f.loop.stored >= f.loop.total {
		return false
	}
	ownerIdx, s := f.snapshotOwner()
	if s.target == nil || s.stored >= min(f.chunk, f.loop.total-int64(ownerIdx)*f.chunk) {
		if s.target != nil && c.sw != nil {
			// 已完整预取的前沿段不判慢；其交付期间窗口不累积（字节、时长与
			// 未落样本的当前累计一并清零），保留既有 samples 供后续段延续。
			// 每次 tick 都把当前未落段的起点推到 now：windowStats 用
			// time.Since(winStart) 计当前段时长，若不推进 winStart，预取段交付
			// 耗时会被算进窗口（0 字节 + 长时长造成假慢），且 >1s 时 roll 会落
			// 入 0 字节样本；推进后既不计预取段时长也不产新样本，samples 原样保留。
			c.sw.winStart = time.Now()
			c.sw.lastAt = c.sw.winStart
			c.sw.winBytes = 0
			c.sw.blocked = 0
		}
		return false
	}
	if !c.hoTried {
		c.sw.tick()
		if c.sw.slowMeasured() && !frontierPrefetched(f.loop, f.loop.area, f.chunk) {
			c.MaybeStart()
		}
	}
	if c.ho == nil {
		return false
	}
	// A probe can outlive its original owner, but cannot switch to itself.
	if v, ok := c.ho.(streamHandoverProbeLine); ok && sourceIDFor(v.h.target) == sourceIDFor(*s.target) {
		if f.loop.stored-c.ho.ProbeOffset() > hoMaxOverlap {
			c.ho.Abandon("overlap_cap")
		}
		return false
	}
	return c.TryComplete()
}

// The initial reader and promoted workers use the same bounded hand-off.
func (f *parallelFrontier) first(body io.ReadCloser, length int64, done chan struct{}) {
	defer close(done)
	defer body.Close()
	w := frontierWriter{f: f, ack: make(chan struct{}, 1)}
	buf := make([]byte, deliveryBlockSize)
	for w.cursor < length {
		n, err := body.Read(buf[:min(int64(len(buf)), length-w.cursor)])
		if n > 0 {
			if _, we := w.WriteAt(buf[:n], w.cursor); we != nil {
				err = we
			}
		}
		if err != nil {
			if err == io.EOF && w.cursor == length {
				break
			}
			f.loop.notify(tempCompletionEvent{err: err})
			return
		}
	}
	f.loop.notify(tempCompletionEvent{segmentID: 0})
}

func (f *parallelFrontier) deliver(stats []parStat) (bool, error) {
	d := f.loop
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	buf := make([]byte, deliveryBlockSize)
	completed := make([]bool, d.segments)
	finished := 0
	for finished < d.segments {
		if err := f.ctx.Err(); err != nil {
			return false, err
		}
		for finished < d.segments && completed[finished] && d.stored >= min(int64(finished+1)*f.chunk, d.total) {
			if finished > 0 {
				gen := d.area.generation()
				if d.area.eligible(finished) {
					if err := d.area.markCommitted(finished, gen); err != nil {
						return false, err
					}
					d.commitCnt++
				} else {
					d.area.discard(finished, gen)
				}
				f.release(finished, gen)
			}
			finished++
		}
		if finished == d.segments {
			break
		}
		i, s := f.snapshotOwner()
		off := int64(i) * f.chunk
		end := min(off+f.chunk, d.total)
		if d.stored < off+s.stored {
			seg, ok := d.area.segment(i)
			if !ok {
				return false, fmt.Errorf("missing temp range %d", i)
			}
			full := off+s.stored == end
			if !full || completed[i] {
				if full && !d.area.eligible(i) {
					return false, fmt.Errorf("ineligible temp range %d", i)
				}
				for d.stored < off+s.stored {
					b := buf[:min(int64(len(buf)), off+s.stored-d.stored)]
					if _, err := seg.file.ReadAt(b, d.stored-off); err != nil {
						return false, err
					}
					if err := f.submit(b, d.stored, false); err != nil {
						return false, err
					}
				}
				continue
			}
		}
		if f.evaluate() {
			return true, nil
		}
		if f.ctx.Err() != nil {
			return false, f.ctx.Err()
		}
		select {
		case <-f.ctx.Done():
			return false, f.ctx.Err()
		case <-tick.C:
		case block := <-f.blocks:
			if err := f.submit(block.data, block.off, true); err != nil {
				return false, err
			}
			block.ack <- struct{}{}
		case ev := <-d.events:
			if ev.err != nil {
				return false, ev.err
			}
			id := ev.segmentID
			if completed[id] {
				continue
			}
			completed[id] = true
			if id == 0 {
				atomic.AddInt32(&stats[0].ok, 1)
			}
		}

	}
	return false, nil
}

// commit() settles all materialized bytes for a generation. Multiple
// prefetched prefixes coexist here, so release only the completed range.
func (f *parallelFrontier) release(id int, gen string) {
	f.mu.Lock()
	stored := f.slots[id].stored
	f.mu.Unlock()
	b := f.loop.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	key := reqKey(gen, strconv.Itoa(id))
	pending := b.pendingSeg[key]
	delete(b.pendingSeg, key)
	b.reserved -= pending
	b.reqReserved[gen] -= pending
	b.materialized -= stored
	b.reqMaterialized[gen] -= stored
	b.signal()
}
