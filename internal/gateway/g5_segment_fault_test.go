package gateway

// OPEN-3：段存储故障组具名注入测试。
// 通过 tempArea.hooks（零值走真实 syscall，生产行为等价）注入
// 「关闭失败」「清理失败」「句柄泄漏」三类段级故障，
// 断言错误可见、句柄不泄漏（或泄漏被显式发现）、预算/准入不误释放。
// 磁盘短写（T19）与空间耗尽停预取（T23）由既有具名测试回归。

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
)

// g5CountTempFDs 精确统计指向本测试临时区的打开句柄数（/proc/self/fd 符号链接），
// 不受 HTTP transport 空闲连接影响，专用于段级句柄泄漏断言。
func g5CountTempFDs(cacheRoot string) int {
	prefix := filepath.Join(cacheRoot, parallelTempDirName)
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	n := 0
	for _, e := range entries {
		target, rerr := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if rerr == nil && strings.HasPrefix(target, prefix) {
			n++
		}
	}
	return n
}

type g5SegmentFaultProbe struct {
	err         error
	quarantined int64
	used        int64
	admState    admissionState
	fired       bool
}

// g5RunSegmentFaultScenario 用真实 tryParallel 交付路径运行注入场景，
// 通过 tempAreaFaultInject / tempAreaCleanupProbe 观察生产 cleanup 错误与预算/准入状态。
// seedQuarantine 在 cleanup 前构造一笔未交付预算占用，用于验证清理失败不误释放预算。
func g5RunSegmentFaultScenario(t *testing.T, inject func(*tempArea), abortClient bool, seedQuarantine bool) (g5SegmentFaultProbe, string, int, int) {
	t.Helper()
	var mu sync.Mutex
	var pr g5SegmentFaultProbe
	prevInject, prevProbe := tempAreaFaultInject, tempAreaCleanupProbe
	prevBefore := tempAreaBeforeCleanupProbe
	tempAreaFaultInject = inject
	tempAreaCleanupProbe = func(genID string, err error, b *tempBudget, adm *writeAdmission) {
		mu.Lock()
		defer mu.Unlock()
		snap := b.snapshot()
		pr = g5SegmentFaultProbe{
			err: err, quarantined: snap.Quarantined, used: snap.Used,
			admState: adm.stateOf(), fired: true,
		}
	}
	if seedQuarantine {
		tempAreaBeforeCleanupProbe = func(genID string, b *tempBudget, adm *writeAdmission) {
			b.reserve(genID, "g5-fault-uncommitted", 1<<20)
		}
	} else {
		tempAreaBeforeCleanupProbe = nil
	}
	defer func() {
		tempAreaFaultInject, tempAreaCleanupProbe = prevInject, prevProbe
		tempAreaBeforeCleanupProbe = prevBefore
	}()

	const size = 9 << 20
	g, _, _, body, _, _, os_, ms_ := parFixture(t, size)
	plan, cand := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms_.URL), c: cand}, {u: plan.Upstream}}
	}
	cacheRoot := g.cache.Root()
	fdBase := g5CountFDs()
	if abortClient {
		w := &failWriter{h: http.Header{}}
		req := httptest.NewRequest(http.MethodGet, "http://gw/v2/library/x/blobs/sha256:abc", nil)
		if !g.tryParallel(w, req, plan) {
			t.Fatal("段故障场景应进入并行接管路径")
		}
	} else {
		rec := parRun(g, plan)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
			t.Fatalf("段故障注入不得破坏正常交付: code=%d len=%d want=%d",
				rec.Code, rec.Body.Len(), len(body))
		}
	}
	g5CloseUpstreamIdle(g.cli)
	g5CloseUpstreamIdle(g.fallbackClient())
	time.Sleep(200 * time.Millisecond)
	fdEnd := g5CountFDs()
	mu.Lock()
	got := pr
	mu.Unlock()
	return got, cacheRoot, fdBase, fdEnd
}

func g5TempDirLeftovers(cacheRoot string) string {
	ents, _ := os.ReadDir(filepath.Join(cacheRoot, parallelTempDirName))
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return strings.Join(names, ",")
}

// 段级关闭失败：注入 Close 返回 EIO（钩子先真实关闭以免制造无关 FD 泄漏），
// 断言错误不静默丢弃、句柄不泄漏、准入/预算不误释放。
func TestSegmentCloseFailureFaultInjection(t *testing.T) {
	injected := errors.New("segment close EIO")
	pr, cacheRoot, fdBase, fdEnd := g5RunSegmentFaultScenario(t, func(a *tempArea) {
		a.hooks.close = func(f *os.File) error {
			_ = f.Close()
			return injected
		}
	}, false, true)
	if !pr.fired || !errors.Is(pr.err, injected) || !strings.Contains(pr.err.Error(), "关闭临时段") {
		t.Fatalf("关闭失败未可见上抛: fired=%v err=%v", pr.fired, pr.err)
	}
	if n := g5CountTempFDs(cacheRoot); n != 0 {
		t.Fatalf("关闭失败注入仍不应泄漏段句柄: tempFDs=%d", n)
	}
	if diff := fdEnd - fdBase; diff < -2 || diff > 4 {
		t.Fatalf("进程 FD 异常波动: base=%d end=%d", fdBase, fdEnd)
	}
	if pr.admState == admitRetired {
		t.Fatalf("清理失败却误退休准入: state=%s", pr.admState)
	}
	if pr.quarantined <= 0 {
		t.Fatalf("清理失败却误释放隔离预算: quarantined=%d used=%d", pr.quarantined, pr.used)
	}
	if leftover := g5TempDirLeftovers(cacheRoot); leftover != "" {
		t.Fatalf("关闭失败但清理成功时不应残留临时区: %s", leftover)
	}
	t.Logf("OPEN-3-close-failure: err=%q fdDelta=%d tempFDs=%d admState=%s used=%d quarantined=%d",
		pr.err, fdEnd-fdBase, g5CountTempFDs(cacheRoot), pr.admState, pr.used, pr.quarantined)
}

// 段级清理失败：注入 RemoveAll 失败（真实保留临时区文件），
// 断言错误上抛、所有段句柄已关闭、预算/准入不误释放，随后测试清理残留目录。
func TestSegmentCleanupFailureFaultInjection(t *testing.T) {
	injected := errors.New("segment cleanup removeall EIO")
	pr, cacheRoot, fdBase, fdEnd := g5RunSegmentFaultScenario(t, func(a *tempArea) {
		a.hooks.removeAll = func(string) error { return injected }
	}, true, true)
	if !pr.fired || !errors.Is(pr.err, injected) || !strings.Contains(pr.err.Error(), "清理临时区") {
		t.Fatalf("清理失败未可见上抛: fired=%v err=%v", pr.fired, pr.err)
	}
	if n := g5CountTempFDs(cacheRoot); n != 0 {
		t.Fatalf("清理失败注入不应泄漏段句柄: tempFDs=%d", n)
	}
	if diff := fdEnd - fdBase; diff < -2 || diff > 4 {
		t.Fatalf("进程 FD 异常波动: base=%d end=%d", fdBase, fdEnd)
	}
	if pr.admState == admitRetired {
		t.Fatalf("清理失败却误退休准入: state=%s", pr.admState)
	}
	if pr.quarantined <= 0 {
		t.Fatalf("清理失败却误释放隔离预算: quarantined=%d used=%d", pr.quarantined, pr.used)
	}
	if leftover := g5TempDirLeftovers(cacheRoot); leftover == "" {
		t.Fatal("清理失败应保留临时区以便排障/重试，不应被静默删除")
	}
	t.Logf("OPEN-3-cleanup-failure: err=%q fdDelta=%d tempFDs=%d admState=%s used=%d quarantined=%d leftover=%s",
		pr.err, fdEnd-fdBase, g5CountTempFDs(cacheRoot), pr.admState, pr.used, pr.quarantined,
		g5TempDirLeftovers(cacheRoot))
}

// 段级句柄泄漏：注入故意不关闭首个段文件并返回错误，
// 断言泄漏被错误与段句柄计数显式发现、预算/准入不误释放；测试随后补关泄漏句柄恢复基线。
func TestSegmentHandleLeakFaultInjection(t *testing.T) {
	injected := errors.New("segment close skipped: handle leak")
	var mu sync.Mutex
	var leaked []*os.File
	pr, cacheRoot, fdBase, fdEnd := g5RunSegmentFaultScenario(t, func(a *tempArea) {
		var once sync.Once
		a.hooks.close = func(f *os.File) error {
			leak := false
			once.Do(func() {
				leak = true
				mu.Lock()
				leaked = append(leaked, f)
				mu.Unlock()
			})
			if leak {
				return injected // 故意跳过 f.Close()，模拟真实句柄泄漏
			}
			return f.Close()
		}
	}, false, true)
	defer func() {
		mu.Lock()
		files := leaked
		leaked = nil
		mu.Unlock()
		for _, f := range files {
			_ = f.Close()
		}
	}()
	if !pr.fired || !errors.Is(pr.err, injected) || !strings.Contains(pr.err.Error(), "关闭临时段") {
		t.Fatalf("句柄泄漏故障未可见上抛: fired=%v err=%v", pr.fired, pr.err)
	}
	if n := g5CountTempFDs(cacheRoot); n != 1 {
		t.Fatalf("注入的句柄泄漏应被段句柄计数显式发现(+1): tempFDs=%d", n)
	}
	if diff := fdEnd - fdBase; diff < 1 || diff > 5 {
		t.Fatalf("进程 FD 应反映 1 个泄漏句柄: base=%d end=%d diff=%d", fdBase, fdEnd, diff)
	}
	mu.Lock()
	nLeak := len(leaked)
	mu.Unlock()
	if nLeak != 1 {
		t.Fatalf("注入的泄漏句柄数应为 1，实得 %d", nLeak)
	}
	if pr.admState == admitRetired {
		t.Fatalf("句柄泄漏/清理失败却误退休准入: state=%s", pr.admState)
	}
	if pr.quarantined <= 0 {
		t.Fatalf("清理失败时隔离预算未保留: quarantined=%d used=%d", pr.quarantined, pr.used)
	}
	t.Logf("OPEN-3-handle-leak: err=%q fdDelta=%d tempFDs=%d leaked=%d admState=%s quarantined=%d",
		pr.err, fdEnd-fdBase, g5CountTempFDs(cacheRoot), nLeak, pr.admState, pr.quarantined)
}
