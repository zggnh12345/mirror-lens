package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// deliveryBlockSize 是 §3.7 冻结的交付块粒度（沿用第 0 段 64KiB 缓冲）。
const deliveryBlockSize = 64 << 10

// deliveryLoop 是所有字节进入后端（.part）与客户端（out）的唯一入口。
// Owner 块与预取段都经它按连续偏移提交；Worker 只写临时区并报事件，
// 绝不直接写 .part / Recovery / 客户端。
type deliveryLoop struct {
	part       *os.File
	out        io.Writer
	flusher    http.Flusher
	lastOut    *atomic.Int64
	area       *tempArea
	total      int64
	flushUntil int64
	hold       int64
	segments   int

	front  *parallelFrontier
	events chan tempCompletionEvent

	mu        sync.Mutex  // 线性化点：唯一 writer 与游标推进
	stored    int64       // 已连续写入 .part 的偏移
	delivered int64       // 已连续写出客户端的偏移（校验前 ≤ flushUntil）
	commitCnt int         // 已按序提交的预取段数
	budget    *tempBudget // P2-B：写完后事件处理时做块级物化转换（可选）
}

func newDeliveryLoop(part *os.File, out io.Writer, flusher http.Flusher, lastOut *atomic.Int64,
	area *tempArea, total, flushUntil, hold int64, segments int) *deliveryLoop {
	return &deliveryLoop{
		part:       part,
		out:        out,
		flusher:    flusher,
		lastOut:    lastOut,
		area:       area,
		total:      total,
		flushUntil: flushUntil,
		hold:       hold,
		segments:   segments,
		events:     make(chan tempCompletionEvent, segments+1),
	}
}

func (d *deliveryLoop) setBudget(b *tempBudget) { d.budget = b }

func writeAtFull(w io.WriterAt, p []byte, off int64) error {
	for len(p) > 0 {
		n, err := w.WriteAt(p, off)
		if err != nil {
			return err
		}
		if n <= 0 || n > len(p) {
			return io.ErrShortWrite
		}
		p = p[n:]
		off += int64(n)
	}
	return nil
}

func (d *deliveryLoop) writeClient(p []byte, limit int64) error {
	if len(p) == 0 {
		return nil
	}
	if d.delivered+int64(len(p)) > limit {
		return fmt.Errorf("交付越过上限: %d+%d > %d", d.delivered, len(p), limit)
	}
	n, err := d.out.Write(p)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	d.delivered += int64(n)
	if d.lastOut != nil {
		d.lastOut.Store(time.Now().UnixNano())
	}
	if d.flusher != nil {
		d.flusher.Flush()
	}
	return nil
}

// submitOwnerBlock 把 Frontier Owner 读到的一个交付块按连续偏移提交。
// 保留边读边写首字节语义（T18）：不等待整网络段完成，立即写 .part 与客户端；
// 尾部扣留仍然生效（§3.11），校验前最多交付到 flushUntil。
func (d *deliveryLoop) submitOwnerBlock(p []byte, off int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(p) == 0 {
		return nil
	}
	if off != d.stored {
		return fmt.Errorf("Owner 块偏移不连续: got=%d want=%d", off, d.stored)
	}
	if off+int64(len(p)) > d.total {
		return fmt.Errorf("Owner 块越界: off=%d len=%d total=%d", off, len(p), d.total)
	}
	if err := writeAtFull(d.part, p, off); err != nil {
		return err
	}
	// 后端已连续接受整块，客户端侧按 flushUntil 截断（tailHold）。
	wn := int64(len(p))
	if avail := d.flushUntil - d.delivered; avail < wn {
		wn = avail
	}
	if wn > 0 {
		if err := d.writeClient(p[:wn], d.flushUntil); err != nil {
			return err
		}
	}
	d.stored += int64(len(p))
	if d.front != nil {
		d.front.promote(d.stored)
	}
	return nil
}

// notify 由 Worker 调用，只投递事件，不触碰后端或客户端。
func (d *deliveryLoop) notify(ev tempCompletionEvent) {
	d.events <- ev
}

// commitEligibleSegment 把单个 Eligible 预取段按 64KiB 交付块写入同一后端与客户端。
func (d *deliveryLoop) commitEligibleSegment(segmentID int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.area.eligible(segmentID) {
		return fmt.Errorf("临时段 %d 未达 Eligible 资格", segmentID)
	}
	seg, ok := d.area.segment(segmentID)
	if !ok {
		return fmt.Errorf("临时段 %d 不存在", segmentID)
	}
	if seg.off != d.stored {
		return fmt.Errorf("预取段 %d 偏移不连续: got=%d want=%d", segmentID, seg.off, d.stored)
	}
	buf := make([]byte, deliveryBlockSize)
	var local int64
	for local < seg.length {
		nr := int64(len(buf))
		if remain := seg.length - local; remain < nr {
			nr = remain
		}
		read, rerr := io.ReadFull(io.NewSectionReader(seg.file, local, nr), buf[:nr])
		if rerr != nil || int64(read) != nr {
			return fmt.Errorf("读取临时段 %d 失败: %v", segmentID, rerr)
		}
		off := seg.off + local
		if err := writeAtFull(d.part, buf[:nr], off); err != nil {
			return err
		}
		// 与旧顺序回读一致：按 flushUntil 截断客户端交付。
		wn := nr
		if avail := d.flushUntil - d.delivered; avail < wn {
			wn = avail
		}
		if wn > 0 {
			if err := d.writeClient(buf[:wn], d.flushUntil); err != nil {
				return err
			}
		}
		local += nr
	}
	if err := d.area.markCommitted(segmentID, d.area.generation()); err != nil {
		return err
	}
	// §3.9 块级转换：写完后事件处理、storedCursor 推进的同一临界区内把
	// 未物化预留原子转为已物化，随后因已提交前缀不计预算而释放。
	if d.budget != nil {
		gen := d.area.generation()
		key := fmt.Sprintf("%d", segmentID)
		d.budget.materialize(gen, key)
		d.budget.commit(gen, key)
	}
	d.stored += seg.length
	d.commitCnt++
	return nil
}

// deliverInOrder 是唯一按序消费预取段事件的入口。乱序完成的段先挂在 pending
// 中，等前驱提交后按连续偏移推进；任何失败立即中止交付，绝不跳过缺口。
func (d *deliveryLoop) deliverInOrder() error { return d.deliverInOrderContext(context.Background()) }
func (d *deliveryLoop) deliverInOrderContext(ctx context.Context) error {
	want := 1
	pending := make(map[int]tempCompletionEvent)
	for want < d.segments {
		var ev tempCompletionEvent
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev = <-d.events:
		}
		if ev.err != nil {
			d.area.discard(ev.segmentID, ev.generationID)
			return ev.err
		}
		if ev.segmentID >= want && ev.segmentID < d.segments {
			// 重复通知以同一 (segmentID, generationID) 覆盖，幂等。
			pending[ev.segmentID] = ev
		}
		for want < d.segments {
			_, ok := pending[want]
			if !ok {
				break
			}
			delete(pending, want)
			if err := d.commitEligibleSegment(want); err != nil {
				return err
			}
			want++
		}
	}
	return nil
}

// deliverTail 在整份哈希校验通过后放行扣留的尾部字节（§3.11）。
func (d *deliveryLoop) deliverTail() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hold <= 0 {
		return nil
	}
	buf := make([]byte, deliveryBlockSize)
	var off = d.flushUntil
	for off < d.total {
		nr := int64(len(buf))
		if remain := d.total - off; remain < nr {
			nr = remain
		}
		read, rerr := io.ReadFull(io.NewSectionReader(d.part, off, nr), buf[:nr])
		if rerr != nil || int64(read) != nr {
			return fmt.Errorf("补发尾部读取失败: %v", rerr)
		}
		if err := d.writeClient(buf[:nr], d.total); err != nil {
			return err
		}
		off += nr
	}
	return nil
}

func (d *deliveryLoop) frontiers() (stored, delivered int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stored, d.delivered
}

func (d *deliveryLoop) committedSegments() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.commitCnt
}
