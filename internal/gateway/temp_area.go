package gateway

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zggnh12345/mirror-lens/internal/logging"
)

// P2-A 单一代次占位：字段与事件均已带 generationID，供 P2-B 代次化直接替换。
const p2aGenerationID = "gen-p2a-0"

// 临时区物理隔离目录名：与 cache/partial/*.part 及
// cache/blob-recovery-v1/*（Recovery Session）完全分离。
const parallelTempDirName = "parallel-temp"

type tempSegmentState string

const (
	segDownloading tempSegmentState = "Downloading"
	segComplete    tempSegmentState = "Complete"
	segEligible    tempSegmentState = "Eligible"
	segCommitted   tempSegmentState = "Committed"
	segFailed      tempSegmentState = "Failed"
	segDiscarded   tempSegmentState = "Discarded"
)

// deliveryBackendClass 实现 §3.8 双资格三分：一个请求只能对应一种后端类别。
type deliveryBackendClass int

const (
	deliveryClassRecovery deliveryBackendClass = iota
	deliveryClassNormalCacheable
	deliveryClassPassthrough
)

// classifyDeliveryBackend 按冻结契约给出资格分类；并行预取临时区只服务
// deliveryClassNormalCacheable（Recovery 合格走 Recovery Session，透传无数据后端）。
func classifyDeliveryBackend(cacheable, noStore bool, recoveryQualified bool) deliveryBackendClass {
	switch {
	case recoveryQualified:
		return deliveryClassRecovery
	case cacheable && !noStore:
		return deliveryClassNormalCacheable
	default:
		return deliveryClassPassthrough
	}
}

// tempCompletionEvent 是 Worker 发给交付循环的唯一完成/失败通知，
// 以 (segmentID, generationID) 作为幂等键。
type tempCompletionEvent struct {
	segmentID    int
	generationID string
	actual       int64
	err          error
}

type tempSegment struct {
	segmentID    int
	generationID string
	off          int64 // 段在整份对象中的起始偏移
	length       int64 // 预期长度
	actual       int64 // 实际落盘长度
	path         string
	file         *os.File
	fsm          *segmentFSM // P2-B：完整段状态机 + 代次绑定（单一状态源）
}

// tempAreaHooks 供包内段级故障注入测试使用；零值走真实 syscall，生产行为等价。
type tempAreaHooks struct {
	close     func(*os.File) error
	removeAll func(string) error
}

func (h *tempAreaHooks) doClose(f *os.File) error {
	if h.close != nil {
		return h.close(f)
	}
	return f.Close()
}

func (h *tempAreaHooks) doRemoveAll(root string) error {
	if h.removeAll != nil {
		return h.removeAll(root)
	}
	return os.RemoveAll(root)
}

// tempAreaFaultInject 仅在包内具名故障注入测试中设置；零值 nil 时生产无开销。
var tempAreaFaultInject func(*tempArea)

// tempAreaBeforeCleanupProbe 供具名测试在 cleanup 前构造未交付预算占用；
// 零值 nil 时生产无开销。
var tempAreaBeforeCleanupProbe func(genID string, budget *tempBudget, adm *writeAdmission)

// tempAreaCleanupProbe 供具名测试观察生产 cleanup 的错误与预算/准入状态；
// 零值 nil 时生产无开销。
var tempAreaCleanupProbe func(genID string, err error, budget *tempBudget, adm *writeAdmission)

// tempArea 是并行预取 Worker 的独立临时段存储。
// Worker 只写这里的段文件，绝不触碰 .part 或 Recovery Session 文件。
type tempArea struct {
	root         string
	generationID string
	total        int64
	mu           sync.Mutex
	segments     map[int]*tempSegment
	genValid     func(string) bool // P2-B：代次有效性（防 ABA）；nil 时退化为 ID 相等
	hooks        tempAreaHooks     // 零值走真实 syscall
}

// pathWithin 判断 child 是否位于 parent 目录内（含 parent 自身）。
func pathWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil || rel == ".." {
		return false
	}
	return rel == "." || !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// newTempArea 在缓存根下建立独立临时区，并断言与 partial / Recovery 目录物理分离。
func newTempArea(cacheRoot, generationID string, total int64) (*tempArea, error) {
	if cacheRoot == "" {
		return nil, fmt.Errorf("临时区缓存根为空")
	}
	if generationID == "" {
		generationID = p2aGenerationID
	}
	root := filepath.Join(cacheRoot, parallelTempDirName, generationID)
	for _, forbidden := range []string{
		filepath.Join(cacheRoot, "partial"),
		filepath.Join(cacheRoot, "blob-recovery-v1"),
	} {
		if pathWithin(forbidden, root) || pathWithin(root, forbidden) {
			return nil, fmt.Errorf("临时区路径 %s 与受保护目录 %s 未物理分离", root, forbidden)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("创建临时区 %s: %w", root, err)
	}
	// 代际标记供启动孤儿回收：带标记 + 无活跃登记才回收。
	_ = writeGenerationMarker(root, generationID, "p2a")
	a := &tempArea{
		root:         root,
		generationID: generationID,
		total:        total,
		segments:     make(map[int]*tempSegment),
		genValid:     func(id string) bool { return id == generationID },
	}
	if tempAreaFaultInject != nil {
		tempAreaFaultInject(a)
	}
	return a, nil
}

// setGenValid 注入真正的代次有效性检查（P2-B 接线用 generationManager.validID）。
func (a *tempArea) setGenValid(fn func(string) bool) {
	if fn != nil {
		a.genValid = fn
	}
}

func (a *tempArea) rootPath() string { return a.root }

func (a *tempArea) generation() string { return a.generationID }

// create 新建一个 Downloading 段；重复调用同一段号直接报错，防两 Worker 同段双写。
func (a *tempArea) create(segmentID int, off, length int64) (*tempSegment, error) {
	if segmentID < 0 || off < 0 || length <= 0 || off+length > a.total {
		return nil, fmt.Errorf("临时段参数越界: id=%d off=%d len=%d total=%d", segmentID, off, length, a.total)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.segments[segmentID]; exists {
		return nil, fmt.Errorf("临时段 %d 已存在，拒绝双写", segmentID)
	}
	path := filepath.Join(a.root, fmt.Sprintf("seg-%04d.tmp", segmentID))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("创建临时段 %s: %w", path, err)
	}
	seg := &tempSegment{
		segmentID:    segmentID,
		generationID: a.generationID,
		off:          off,
		length:       length,
		path:         path,
		file:         f,
		fsm:          newSegmentFSM(a.generationID, a.genValid),
	}
	a.segments[segmentID] = seg
	return seg, nil
}

func (a *tempArea) segment(segmentID int) (*tempSegment, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	return seg, ok
}

// eligible 实现 §3.8 的 Eligible 判据：代次有效、偏移/长度合任务、
// 实际长度完整、未 Committed/Discarded。
func (a *tempArea) eligible(segmentID int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	if !ok || !seg.fsm.bindingValid(a.generationID) {
		return false
	}
	if seg.off < 0 || seg.length <= 0 || seg.off+seg.length > a.total || seg.actual != seg.length {
		return false
	}
	return seg.fsm.current() == segEligible
}

// notifyComplete 处理 (segmentID, generationID) 幂等完成通知。
// 只有长度完整（Complete）且通过 Eligible 判据的段才返回 (true, 事件)；
// 重复通知、迟到通知、Failed/Discarded 段不再产生第二次事件，也不状态倒退。
func (a *tempArea) notifyComplete(segmentID int, generationID string, actual int64) (bool, tempCompletionEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	if !ok || seg.generationID != generationID || generationID != a.generationID || !a.genValid(generationID) {
		return false, tempCompletionEvent{}
	}
	switch seg.fsm.current() {
	case segCommitted, segFailed, segDiscarded:
		return false, tempCompletionEvent{}
	case segComplete, segEligible:
		// 幂等：同一完成通知只准触发一次状态推进与一次交付事件。
		return false, tempCompletionEvent{}
	case segDownloading:
	}
	seg.actual = actual
	if actual != seg.length || seg.off < 0 || seg.length <= 0 || seg.off+seg.length > a.total {
		seg.fsm.transition(segFailed, generationID)
		return true, tempCompletionEvent{
			segmentID: segmentID, generationID: generationID, actual: actual,
			err: fmt.Errorf("临时段 %d 长度不符: 期望 %d 实得 %d", segmentID, seg.length, actual),
		}
	}
	// Complete 只代表长度完整（206 + Content-Range + 实际长度），
	// 不是密码学校验；整份 SHA-256 仍是最终可信边界。
	seg.fsm.transition(segComplete, generationID)
	seg.fsm.transition(segEligible, generationID)
	return true, tempCompletionEvent{segmentID: segmentID, generationID: generationID, actual: actual}
}

// notifyFailed 记录下载失败；Failed/Discarded/Committed 不回退。
func (a *tempArea) notifyFailed(segmentID int, generationID string, err error) (bool, tempCompletionEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	if !ok || seg.generationID != generationID || generationID != a.generationID || !a.genValid(generationID) {
		return false, tempCompletionEvent{}
	}
	if seg.fsm.current() != segDownloading {
		return false, tempCompletionEvent{}
	}
	seg.fsm.transition(segFailed, generationID)
	return true, tempCompletionEvent{segmentID: segmentID, generationID: generationID, err: err}
}

// discard 将段旁路到 Discarded；迟到通知不得把它推回 Eligible。
func (a *tempArea) discard(segmentID int, generationID string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	if !ok || seg.generationID != generationID {
		return false
	}
	return seg.fsm.transition(segDiscarded, generationID)
}

// markCommitted 仅限交付循环调用：把已 Eligible 的段标记为已按序提交。
func (a *tempArea) markCommitted(segmentID int, generationID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	seg, ok := a.segments[segmentID]
	if !ok || seg.generationID != generationID {
		return fmt.Errorf("段 %d 代次不匹配", segmentID)
	}
	if seg.fsm.current() != segEligible {
		return fmt.Errorf("段 %d 状态 %s 不可提交", segmentID, seg.fsm.current())
	}
	if !seg.fsm.transition(segCommitted, generationID) {
		return fmt.Errorf("段 %d 代次无效或状态不可提交", segmentID)
	}
	return nil
}

func (a *tempArea) stateOf(segmentID int) tempSegmentState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if seg, ok := a.segments[segmentID]; ok {
		return seg.fsm.current()
	}
	return ""
}

// cleanup 在 abort / 校验失败 / 发布完成后关闭所有段句柄并删除整个临时区。
// 返回所有关闭/清理错误（errors.Join），不再静默丢弃；成功关闭才把句柄置 nil。
func (a *tempArea) cleanup() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var errs []error
	for _, seg := range a.segments {
		if seg.file != nil {
			f := seg.file
			if err := a.hooks.doClose(f); err != nil {
				errs = append(errs, fmt.Errorf("关闭临时段 %d (%s): %w", seg.segmentID, seg.path, err))
				// 不重复 close 同一 *os.File（底层 fd 可能已被复用）；
				// 若注入的钩子未真正关闭，错误已上抛，由外层保留隔离预算。
				seg.file = nil
			} else {
				seg.file = nil
			}
		}
	}
	if err := a.hooks.doRemoveAll(a.root); err != nil {
		errs = append(errs, fmt.Errorf("清理临时区 %s: %w", a.root, err))
	}
	return errors.Join(errs...)
}

// cleanupTempArea 是非终态清理路径的统一入口：错误如实记录，不静默丢弃。
func cleanupTempArea(a *tempArea) {
	if a == nil {
		return
	}
	if err := a.cleanup(); err != nil {
		log.Printf("并行临时区清理失败: %v", logging.SafeErr(err))
	}
}
