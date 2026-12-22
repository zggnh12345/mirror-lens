package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

type g5SlowBody struct {
	data   []byte
	gap    time.Duration
	agg    *atomic.Int64
	mu     sync.Mutex
	off    int64
	closed chan struct{}
	once   sync.Once
}

func newG5SlowBody(data []byte, gap time.Duration, agg *atomic.Int64) *g5SlowBody {
	return &g5SlowBody{data: data, gap: gap, agg: agg, closed: make(chan struct{})}
}

func (b *g5SlowBody) Read(p []byte) (int, error) {
	select {
	case <-b.closed:
		return 0, io.EOF
	default:
	}
	if b.gap > 0 {
		t := time.NewTimer(b.gap)
		select {
		case <-t.C:
		case <-b.closed:
			t.Stop()
			return 0, io.EOF
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.off >= int64(len(b.data)) {
		return 0, io.EOF
	}
	n := len(p)
	if n > 64<<10 {
		n = 64 << 10
	}
	if rem := int64(len(b.data)) - b.off; int64(n) > rem {
		n = int(rem)
	}
	copy(p, b.data[b.off:b.off+int64(n)])
	b.off += int64(n)
	if b.agg != nil {
		b.agg.Add(int64(n))
	}
	return n, nil
}

func (b *g5SlowBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

func g5TargetWrite(w http.ResponseWriter, data []byte, pace time.Duration, agg *atomic.Int64) error {
	const step = 1 << 20
	fl, _ := w.(http.Flusher)
	for len(data) > 0 {
		n := step
		if n > len(data) {
			n = len(data)
		}
		wn, err := w.Write(data[:n])
		if wn > 0 && agg != nil {
			agg.Add(int64(wn))
		}
		if err != nil {
			return err
		}
		if fl != nil {
			fl.Flush()
		}
		data = data[n:]
		if pace > 0 {
			time.Sleep(pace)
		}
	}
	return nil
}

func g5CountFDs() int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

// g5RSSChildEnv 标记当前测试二进制运行在 g5RunFreshSampledTest 启动的独立全新子进程中。
const g5RSSChildEnv = "G5_RSS_CHILD"

// g5ReadHWMKBOfPID 读取指定进程 /proc/<pid>/status 的 VmHWM（KiB）；pid<=0 读本进程。
func g5ReadHWMKBOfPID(pid int) int64 {
	status := "/proc/self/status"
	if pid > 0 {
		status = fmt.Sprintf("/proc/%d/status", pid)
	}
	b, err := os.ReadFile(status)
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			var kb int64
			_, _ = fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "VmHWM:")), "%d", &kb)
			return kb
		}
	}
	return -1
}

// g5ReadHWMKB 仅在独立全新子进程内采样 VmHWM（§7.3 资源阈值表 RSS 行）：
// 非全新实例调用直接返回 -1，禁止用长生命周期测试进程前后差冒充 RSS 峰值增量。
func g5ReadHWMKB() int64 {
	if os.Getenv(g5RSSChildEnv) != "1" {
		return -1
	}
	return g5ReadHWMKBOfPID(os.Getpid())
}

// g5RaceBuildEnabled 判断当前二进制是否在 -race 构建下运行
// （debug.ReadBuildInfo 的 Settings 含 -race=true）。-race 插桩
// （runtime/race shadow memory 与插桩代码）会显著放大 VmHWM，
// 使本文件以 ≤64 MiB 实体阈值判定的 VmHWM 前后差假红；这不是
// 生产代码泄漏：goroutine/FD 断言与 DATA RACE 报告仍全面生效。
func g5RaceBuildEnabled() bool {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	for _, s := range bi.Settings {
		if s.Key == "-race" && s.Value == "true" {
			return true
		}
	}
	return false
}

// g5AssertHWMWithinLimit 按 §7.3 判据检查 VmHWM 增量：非 race 构建
// 仍以 64 MiB 为 FAIL 阈值（不得放宽）；race 构建中插桩放大使该差值
// 不可与生产 RSS 等同，故只记录不 FAIL，goroutine/FD 判据不受影响。
func g5AssertHWMWithinLimit(t *testing.T, s g5Summary) {
	t.Helper()
	if s.HWMDeltaKB <= 64*1024 {
		return
	}
	if g5RaceBuildEnabled() {
		t.Logf("race 构建 VmHWM 增量 %d KiB (before=%d after=%d) 因 race 插桩放大仅记录、不作 FAIL（非 race 仍以 ≤64 MiB 判）",
			s.HWMDeltaKB, s.HWMBeforeKB, s.HWMAfterKB)
		return
	}
	t.Fatalf("VmHWM 增量 %d KiB > 64 MiB (before=%d after=%d)", s.HWMDeltaKB, s.HWMBeforeKB, s.HWMAfterKB)
}

// g5RunFreshSampledTest 把整个 G5 场景放进独立子进程（全新实例）执行：
// 子进程内的 VmHWM 前后差即 §7.3 表的「独立子进程/全新实例 VmHWM 前后差」，
// 父进程另外通过 /proc/<child_pid>/status 观测该子进程的峰值作为旁证。
// goroutine/FD 仍按 §7.3 表在同一实例内取请求前后基线。
func g5RunFreshSampledTest(t *testing.T, body func(*testing.T)) {
	t.Helper()
	if os.Getenv(g5RSSChildEnv) == "1" {
		body(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v", "-test.count=1")
	cmd.Env = append(os.Environ(), g5RSSChildEnv+"=1")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	var out []byte
	var err error
	var peak atomic.Int64
	if err = cmd.Start(); err == nil {
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			tk := time.NewTicker(20 * time.Millisecond)
			defer tk.Stop()
			for {
				select {
				case <-stop:
					return
				case <-tk.C:
					if kb := g5ReadHWMKBOfPID(cmd.Process.Pid); kb > peak.Load() {
						peak.Store(kb)
					}
				}
			}
		}()
		err = cmd.Wait()
		close(stop)
		<-done
		out = buf.Bytes()
	}
	if err != nil {
		t.Fatalf("独立全新子进程运行失败: %v\n%s", err, out)
	}
	var sums []g5Summary
	for _, line := range strings.Split(string(out), "\n") {
		if idx := strings.Index(line, "G5JSON:"); idx >= 0 {
			payload := line[idx:]
			t.Log(payload)
			var s g5Summary
			if jerr := json.Unmarshal([]byte(strings.TrimPrefix(payload, "G5JSON:")), &s); jerr != nil {
				t.Fatalf("解析子进程 G5JSON 失败: %v: %s", jerr, payload)
			}
			sums = append(sums, s)
		}
	}
	if len(sums) == 0 {
		t.Fatalf("独立全新子进程未产出 G5JSON: %s", out)
	}
	// §7.3 统一表：goroutine ±4、FD ±2、RSS 峰值增量 ≤64 MiB（VmHWM 前后差）。
	for _, s := range sums {
		if s.HWMBeforeKB <= 0 || s.HWMAfterKB <= 0 {
			t.Fatalf("独立全新子进程 VmHWM 未采样: %+v", s)
		}
		g5AssertHWMWithinLimit(t, s)
		if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
			t.Fatalf("goroutine 回基线超 ±4: %+v", s)
		}
		if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
			t.Fatalf("FD 回基线超 ±2: %+v", s)
		}
	}
	t.Logf("G5PARENTHWM: child=%d peak=%d KiB (independent /proc/<pid>/status VmHWM)",
		cmd.Process.Pid, peak.Load())
}

type g5MetaView struct {
	Identity       string `json:"identity"`
	Total          int64  `json:"total"`
	Have           int64  `json:"have"`
	Mixed          bool   `json:"mixed"`
	LastSourceKind string `json:"last_source_kind"`
	LastSourceID   int64  `json:"last_source_id"`
	LastEndpointID int64  `json:"last_endpoint_id"`
	PrefixSHA256   string `json:"prefix_sha256"`
}

func g5GatherMetas(g *Gateway) []g5MetaView {
	_, metas := stageRecoveryFiles(g)
	var out []g5MetaView
	for _, p := range metas {
		id := strings.TrimSuffix(filepath.Base(p), ".json")
		snap, err := cache.ReadRecoveryMetaSnapshot(p, id)
		if err != nil || snap == nil {
			continue
		}
		out = append(out, g5MetaView{
			Identity: snap.IdentitySHA256, Total: snap.Total, Have: snap.Have,
			Mixed: snap.Mixed, LastSourceKind: snap.LastSourceKind,
			LastSourceID: snap.LastSourceID, LastEndpointID: snap.LastEndpointID,
			PrefixSHA256: snap.PrefixSHA256,
		})
	}
	return out
}

type g5ClientResult struct {
	Bytes         int64    `json:"bytes"`
	SHA           string   `json:"sha"`
	Status        int      `json:"status"`
	ContentLength int64    `json:"content_length"`
	ReadErr       string   `json:"read_err"`
	DoErr         string   `json:"do_err"`
	FirstByteMs   int64    `json:"first_byte_ms"`
	LastByteMs    int64    `json:"last_byte_ms"`
	FirstChunks   []string `json:"first_chunks"`
}

func g5ClientRead(ctx context.Context, client *http.Client, url string, maxChunks int) g5ClientResult {
	res := g5ClientResult{FirstByteMs: -1, LastByteMs: -1}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		res.DoErr = err.Error()
		return res
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		res.DoErr = err.Error()
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	res.ContentLength = resp.ContentLength
	h := sha256.New()
	buf := make([]byte, 64<<10)
	chunks := 0
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			now := time.Since(start)
			if res.FirstByteMs < 0 {
				res.FirstByteMs = now.Milliseconds()
			}
			res.LastByteMs = now.Milliseconds()
			res.Bytes += int64(n)
			h.Write(buf[:n])
			if chunks < maxChunks {
				res.FirstChunks = append(res.FirstChunks, fmt.Sprintf("%dms:%d", now.Milliseconds(), res.Bytes))
				chunks++
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				res.ReadErr = rerr.Error()
			}
			break
		}
	}
	res.SHA = fmt.Sprintf("%x", h.Sum(nil))
	return res
}

type g5Summary struct {
	Test                string         `json:"test"`
	Total               int64          `json:"total"`
	WantSHA             string         `json:"want_sha"`
	Client              g5ClientResult `json:"client"`
	TargetHits          int64          `json:"target_hits"`
	TargetBytes         int64          `json:"target_bytes"`
	TargetRanges        []string       `json:"target_ranges"`
	OldBytes            int64          `json:"old_bytes"`
	ClientAtFirstTarget int64          `json:"client_bytes_at_first_target_hit"`
	FirstTargetHitMs    int64          `json:"first_target_hit_ms"`
	MetaObserved        []g5MetaView   `json:"meta_observed"`
	CacheEntry          bool           `json:"cache_entry"`
	CacheSHA            string         `json:"cache_sha"`
	CacheSize           int64          `json:"cache_size"`
	CacheVerify         string         `json:"cache_verify"`
	BlobSHA             string         `json:"blob_sha"`
	RecoveryParts       int            `json:"recovery_parts_left"`
	RecoveryMetas       int            `json:"recovery_metas_left"`
	GoroutinesBase      int            `json:"goroutines_base"`
	GoroutinesEnd       int            `json:"goroutines_end"`
	FDBase              int            `json:"fd_base"`
	FDEnd               int            `json:"fd_end"`
	HWMBeforeKB         int64          `json:"hwm_before_kb"`
	HWMAfterKB          int64          `json:"hwm_after_kb"`
	HWMDeltaKB          int64          `json:"hwm_delta_kb"`
	Panics              []string       `json:"panics"`
	Note                string         `json:"note,omitempty"`
}

func g5Emit(t *testing.T, s g5Summary) {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("G5JSON:%s", b)
}

func g5CountRecoveryParts(g *Gateway) int {
	dir := filepath.Join(g.CacheRoot(), "blob-recovery-v1")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			n++
		}
	}
	return n
}

func g5MetaPoll(g *Gateway, wantN int, stop <-chan struct{}) []g5MetaView {
	seen := map[string]g5MetaView{}
	tk := time.NewTicker(50 * time.Millisecond)
	defer tk.Stop()
	collect := func() []g5MetaView {
		out := make([]g5MetaView, 0, len(seen))
		for _, m := range seen {
			out = append(out, m)
		}
		return out
	}
	for {
		for _, m := range g5GatherMetas(g) {
			seen[m.Identity] = m
		}
		if len(seen) >= wantN {
			allMixed := true
			for _, m := range seen {
				if !m.Mixed {
					allMixed = false
					break
				}
			}
			if allMixed {
				return collect()
			}
		}
		select {
		case <-stop:
			return collect()
		case <-tk.C:
		}
	}
}

func g5RealServer(t *testing.T, f *hobFixture, plans map[string]*adapter.Plan, oldGap time.Duration, oldAgg *atomic.Int64, doneCh chan<- any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aplan := plans[r.URL.Path]
		if aplan == nil {
			http.Error(w, "no plan", http.StatusNotFound)
			if doneCh != nil {
				doneCh <- nil
			}
			return
		}
		old := newG5SlowBody(f.data, oldGap, oldAgg)
		f.lastOld.Store(old)
		resp := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": {"application/octet-stream"}},
			ContentLength: int64(len(f.data)),
			Body:          old,
		}
		var rec any
		func() {
			defer func() { rec = recover() }()
			r = r.WithContext(v2auth.WithRegistry(r.Context()))
			f.g.streamBody(w, r, aplan, resp, nil, &fetchTarget{u: aplan.Upstream}, 0)
		}()
		if doneCh != nil {
			doneCh <- rec
		}
		if rec == http.ErrAbortHandler {
			panic(rec)
		}
	}))
}

func g5FastFixture(t *testing.T, total int, pace time.Duration, targetBytes *atomic.Int64) *hobFixture {
	t.Helper()
	var f *hobFixture
	f = hobNewFixture(t, true, total, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = g5TargetWrite(w, f.data[start:end+1], pace, targetBytes)
	})
	return f
}

func g5Client() *http.Client {
	return &http.Client{
		Timeout:   120 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

func g5CloseUpstreamIdle(cli *http.Client) {
	if cli == nil {
		return
	}
	cli.CloseIdleConnections()
	rt := cli.Transport
	if auth, ok := rt.(*registryAuthTransport); ok {
		rt = auth.base
	}
	if pt, ok := rt.(*unified.PTransport); ok {
		rt = pt.Base
	}
	if sni, ok := rt.(*sniRoutedTransport); ok {
		rt = sni.outer
	}
	if tr, ok := rt.(interface{ CloseIdleConnections() }); ok {
		tr.CloseIdleConnections()
	}
}

func g5CheckCache(t *testing.T, f *hobFixture, plan *adapter.Plan, s *g5Summary) {
	t.Helper()
	e, err := f.st.CacheGet(plan.CacheKey)
	if err != nil || e == nil {
		t.Fatalf("cache entry missing for %s: %+v err=%v", plan.CacheKey, e, err)
	}
	s.CacheEntry = true
	s.CacheSHA = e.SHA256
	s.CacheSize = e.Size
	s.CacheVerify = e.Verify
	bf, err := os.Open(f.g.cache.BlobPath(e.SHA256))
	if err != nil {
		t.Fatalf("read published blob: %v", err)
	}
	bh := sha256.New()
	_, cpyErr := io.Copy(bh, bf)
	_ = bf.Close()
	if cpyErr != nil {
		t.Fatalf("hash published blob: %v", cpyErr)
	}
	s.BlobSHA = fmt.Sprintf("%x", bh.Sum(nil))
	if e.SHA256 != f.sha || e.Size != int64(len(f.data)) || e.Verify != "verified" || s.BlobSHA != f.sha {
		t.Fatalf("cache mismatch sha=%s size=%d verify=%s blob=%s want %s/%d",
			e.SHA256, e.Size, e.Verify, s.BlobSHA, f.sha, len(f.data))
	}
}

func TestG5Runtime120MiBRealTCP(t *testing.T) {
	g5RunFreshSampledTest(t, testG5Runtime120MiBRealTCP)
}

func testG5Runtime120MiBRealTCP(t *testing.T) {
	const total = 120 << 20
	var targetBytes atomic.Int64
	var oldBytes atomic.Int64
	f := g5FastFixture(t, total, 3*time.Millisecond, &targetBytes)
	path := f.req.URL.Path
	plans := map[string]*adapter.Plan{path: f.plan}
	doneCh := make(chan any, 4)
	srv := g5RealServer(t, f, plans, 110*time.Millisecond, &oldBytes, doneCh)
	defer srv.Close()

	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	hwmBefore := g5ReadHWMKB()
	metaStop := make(chan struct{})
	var metaWG sync.WaitGroup
	var observed []g5MetaView
	metaWG.Add(1)
	go func() {
		defer metaWG.Done()
		observed = g5MetaPoll(f.g, 1, metaStop)
	}()

	var firstHitBytes atomic.Int64
	firstHitMs := int64(-1)
	var hitOnce sync.Once
	stopProbe := make(chan struct{})
	go func() {
		start := time.Now()
		for {
			select {
			case <-stopProbe:
				return
			default:
			}
			if f.targetHits.Load() > 0 {
				hitOnce.Do(func() {
					firstHitMs = time.Since(start).Milliseconds()
					firstHitBytes.Store(oldBytes.Load())
				})
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()

	res := g5ClientRead(context.Background(), g5Client(), srv.URL+path, 12)
	close(stopProbe)
	close(metaStop)
	metaWG.Wait()

	s := g5Summary{Test: "120MiB-real-tcp", Total: total, WantSHA: f.sha, Client: res,
		TargetHits: f.targetHits.Load(), TargetBytes: targetBytes.Load(), TargetRanges: f.hobRangeCopy(),
		OldBytes: oldBytes.Load(), ClientAtFirstTarget: firstHitBytes.Load(), FirstTargetHitMs: firstHitMs,
		MetaObserved: observed, HWMBeforeKB: hwmBefore}
	select {
	case rec := <-doneCh:
		if rec != nil && rec != http.ErrAbortHandler {
			s.Panics = append(s.Panics, fmt.Sprintf("%T %v", rec, rec))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not finish within 3s")
	}
	if res.DoErr != "" || res.ReadErr != "" || res.Status != http.StatusOK || res.Bytes != total || res.SHA != f.sha {
		t.Fatalf("client result bad: %+v", res)
	}
	if f.targetHits.Load() == 0 || targetBytes.Load() <= 0 || oldBytes.Load() <= 0 || oldBytes.Load() >= total {
		t.Fatalf("handover evidence bad: hits=%d targetBytes=%d oldBytes=%d total=%d",
			f.targetHits.Load(), targetBytes.Load(), oldBytes.Load(), total)
	}
	if len(observed) == 0 || !observed[0].Mixed || observed[0].LastSourceKind != "candidate" || observed[0].LastSourceID != f.targetID {
		t.Fatalf("recovery meta not observed as mixed candidate: %+v", observed)
	}
	g5CheckCache(t, f, f.plan, &s)
	time.Sleep(2 * time.Second)
	s.GoroutinesBase, s.GoroutinesEnd = baseG, runtime.NumGoroutine()
	s.FDBase, s.FDEnd = baseFD, g5CountFDs()
	s.RecoveryParts, s.RecoveryMetas = g5CountRecoveryParts(f.g), len(g5GatherMetas(f.g))
	s.HWMAfterKB = g5ReadHWMKB()
	s.HWMDeltaKB = s.HWMAfterKB - s.HWMBeforeKB
	if s.Panics != nil {
		t.Fatalf("unexpected handler panics: %v", s.Panics)
	}
	if s.RecoveryParts != 0 || s.RecoveryMetas != 0 {
		t.Fatalf("recovery artifacts left: parts=%d metas=%d", s.RecoveryParts, s.RecoveryMetas)
	}
	if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
		t.Fatalf("goroutine leak: base=%d end=%d", s.GoroutinesBase, s.GoroutinesEnd)
	}
	if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
		t.Fatalf("fd leak: base=%d end=%d", s.FDBase, s.FDEnd)
	}
	g5Emit(t, s)
}

func TestG5Runtime185MiBFourConcurrent(t *testing.T) {
	g5RunFreshSampledTest(t, testG5Runtime185MiBFourConcurrent)
}

func testG5Runtime185MiBFourConcurrent(t *testing.T) {
	const total = 185 << 20
	var targetBytes atomic.Int64
	var oldBytes atomic.Int64
	f := g5FastFixture(t, total, 2*time.Millisecond, &targetBytes)
	tok, _, err := f.st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{f.req.URL.Path}
	for i := 1; i < 4; i++ {
		paths = append(paths, fmt.Sprintf("/v2/library/g5a%d/blobs/sha256:%s", i, f.sha))
	}
	plans := map[string]*adapter.Plan{}
	ordered := make([]*adapter.Plan, 4)
	ordered[0] = f.plan
	plans[paths[0]] = f.plan
	for i := 1; i < 4; i++ {
		_, p := stagePlan(t, f.g, tok, paths[i])
		ordered[i], plans[paths[i]] = p, p
	}
	doneCh := make(chan any, 8)
	srv := g5RealServer(t, f, plans, 110*time.Millisecond, &oldBytes, doneCh)
	defer srv.Close()

	runtime.GC()
	hwmBefore := g5ReadHWMKB()
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	metaStop := make(chan struct{})
	var metaWG sync.WaitGroup
	var observed []g5MetaView
	metaWG.Add(1)
	go func() {
		defer metaWG.Done()
		observed = g5MetaPoll(f.g, 4, metaStop)
	}()

	client := g5Client()
	results := make([]g5ClientResult, 4)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = g5ClientRead(context.Background(), client, srv.URL+paths[i], 4)
		}(i)
	}
	wg.Wait()
	close(metaStop)
	metaWG.Wait()

	s := g5Summary{Test: "185MiB-four-concurrent-real-tcp", Total: total, WantSHA: f.sha,
		TargetHits: f.targetHits.Load(), TargetBytes: targetBytes.Load(), TargetRanges: f.hobRangeCopy(),
		OldBytes: oldBytes.Load(), MetaObserved: observed, HWMBeforeKB: hwmBefore}
	for i := 0; i < 4; i++ {
		select {
		case rec := <-doneCh:
			if rec != nil && rec != http.ErrAbortHandler {
				s.Panics = append(s.Panics, fmt.Sprintf("%T %v", rec, rec))
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("handler %d did not finish", i)
		}
	}
	for i, r := range results {
		if r.DoErr != "" || r.ReadErr != "" || r.Status != http.StatusOK || r.Bytes != total || r.SHA != f.sha {
			t.Fatalf("client[%d] bad: %+v", i, r)
		}
	}
	if s.Panics != nil {
		t.Fatalf("unexpected handler panics: %v", s.Panics)
	}
	if f.targetHits.Load() < 4 || targetBytes.Load() <= 0 || oldBytes.Load() <= 0 || oldBytes.Load() >= int64(4*total) {
		t.Fatalf("concurrent handover evidence bad: hits=%d targetBytes=%d oldBytes=%d",
			f.targetHits.Load(), targetBytes.Load(), oldBytes.Load())
	}
	if len(observed) < 4 {
		t.Fatalf("mixed metadata observed=%d want 4: %+v", len(observed), observed)
	}
	for _, m := range observed {
		if !m.Mixed || m.LastSourceKind != "candidate" || m.LastSourceID != f.targetID {
			t.Fatalf("bad mixed metadata: %+v", m)
		}
	}
	for i := 0; i < 4; i++ {
		g5CheckCache(t, f, ordered[i], &s)
	}
	time.Sleep(200 * time.Millisecond)
	g5CloseUpstreamIdle(f.g.cli)
	g5CloseUpstreamIdle(f.g.fallbackClient())
	client.CloseIdleConnections()
	srv.CloseClientConnections()
	time.Sleep(2 * time.Second)
	g5CloseUpstreamIdle(f.g.cli)
	g5CloseUpstreamIdle(f.g.fallbackClient())
	client.CloseIdleConnections()
	srv.CloseClientConnections()
	time.Sleep(100 * time.Millisecond)
	s.GoroutinesBase, s.GoroutinesEnd = baseG, runtime.NumGoroutine()
	s.FDBase, s.FDEnd = baseFD, g5CountFDs()
	s.RecoveryParts, s.RecoveryMetas = g5CountRecoveryParts(f.g), len(g5GatherMetas(f.g))
	s.HWMAfterKB = g5ReadHWMKB()
	s.HWMDeltaKB = s.HWMAfterKB - s.HWMBeforeKB
	if s.RecoveryParts != 0 || s.RecoveryMetas != 0 {
		t.Fatalf("recovery artifacts left: parts=%d metas=%d", s.RecoveryParts, s.RecoveryMetas)
	}
	if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		t.Logf("GOROUTINES:\n%s", buf[:n])
		t.Fatalf("goroutine leak: base=%d end=%d", s.GoroutinesBase, s.GoroutinesEnd)
	}
	if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
		t.Fatalf("fd leak: base=%d end=%d", s.FDBase, s.FDEnd)
	}
	g5AssertHWMWithinLimit(t, s)
	g5Emit(t, s)
}

func TestG5RuntimePostHandoverAbortRealTCP(t *testing.T) {
	g5RunFreshSampledTest(t, testG5RuntimePostHandoverAbortRealTCP)
}

func testG5RuntimePostHandoverAbortRealTCP(t *testing.T) {
	const total = 120 << 20
	var targetBytes, oldBytes atomic.Int64
	targetHeld := make(chan struct{})
	releaseTarget := make(chan struct{})
	var heldOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseTarget) }) }
	t.Cleanup(release)
	var f *hobFixture
	f = hobNewFixture(t, true, total, func(w http.ResponseWriter, r *http.Request) {
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		n := int64(4 << 20)
		if start+n > int64(len(f.data)) {
			n = int64(len(f.data)) - start
		}
		if err := g5TargetWrite(w, f.data[start:start+n], 0, &targetBytes); err != nil {
			return
		}
		heldOnce.Do(func() { close(targetHeld) })
		<-releaseTarget
	})
	path := f.req.URL.Path
	plans := map[string]*adapter.Plan{path: f.plan}
	doneCh := make(chan any, 4)
	srv := g5RealServer(t, f, plans, 110*time.Millisecond, &oldBytes, doneCh)
	defer srv.Close()
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	hwmbefore := g5ReadHWMKB()
	beforeFail := hobSourceFail(f.st, f.targetID)

	resCh := make(chan g5ClientResult, 1)
	go func() {
		resCh <- g5ClientRead(context.Background(), g5Client(), srv.URL+path, 8)
	}()
	select {
	case <-targetHeld:
	case <-time.After(12 * time.Second):
		t.Fatal("target did not deliver probe/handover lead")
	}
	// 等待交接真正激活（激活会 Close 旧源 Body），再让目标断流。
	// 固定 100ms sleep 与旧源 110ms/64KiB 的分块节奏赛跑：若在 PROBING
	// 阶段就断流，目标按探测失败结算、旧源继续慢速供数，客户端 10s 内
	// 不会退出（-count=20 偶发失败即此竞态）。
	hobWait(t, 5*time.Second, "handover activation (old source closed)", func() bool {
		ob := f.lastOld.Load()
		if ob == nil {
			return false
		}
		select {
		case <-ob.closed:
			return true
		default:
			return false
		}
	})
	release()
	var res g5ClientResult
	select {
	case res = <-resCh:
	case <-time.After(10 * time.Second):
		t.Fatal("client did not exit after post-handover abort")
	}
	s := g5Summary{Test: "post-handover-abort-real-tcp", Total: total, WantSHA: f.sha, Client: res,
		TargetHits: f.targetHits.Load(), TargetBytes: targetBytes.Load(), TargetRanges: f.hobRangeCopy(),
		OldBytes: oldBytes.Load(), HWMBeforeKB: hwmbefore}
	select {
	case rec := <-doneCh:
		if rec != nil && rec != http.ErrAbortHandler {
			s.Panics = append(s.Panics, fmt.Sprintf("%T %v", rec, rec))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not finish after abort")
	}
	if res.Status != http.StatusOK || res.Bytes >= total || (res.ReadErr == "" && res.DoErr == "") {
		t.Fatalf("truncated post-handover response not surfaced as abnormal: %+v", res)
	}
	if s.Panics != nil {
		t.Fatalf("unexpected handler panics: %v", s.Panics)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("post-handover abort published cache: %+v", e)
	}
	meta := g5GatherMetas(f.g)
	if len(meta) != 1 || !meta[0].Mixed || meta[0].LastSourceKind != "candidate" || meta[0].LastSourceID != f.targetID || meta[0].Have >= total {
		t.Fatalf("post-handover abort checkpoint bad: %+v", meta)
	}
	s.MetaObserved = meta
	if after := hobSourceFail(f.st, f.targetID); after <= beforeFail {
		t.Fatalf("target failure not settled: before=%d after=%d", beforeFail, after)
	}
	time.Sleep(2 * time.Second)
	s.GoroutinesBase, s.GoroutinesEnd = baseG, runtime.NumGoroutine()
	s.FDBase, s.FDEnd = baseFD, g5CountFDs()
	s.RecoveryParts, s.RecoveryMetas = g5CountRecoveryParts(f.g), len(g5GatherMetas(f.g))
	s.HWMAfterKB = g5ReadHWMKB()
	s.HWMDeltaKB = s.HWMAfterKB - s.HWMBeforeKB
	if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
		t.Fatalf("goroutine leak after abort: base=%d end=%d", s.GoroutinesBase, s.GoroutinesEnd)
	}
	if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
		t.Fatalf("fd leak after abort: base=%d end=%d", s.FDBase, s.FDEnd)
	}
	g5Emit(t, s)
}

func TestG5RuntimeClientCancelReleases(t *testing.T) {
	g5RunFreshSampledTest(t, testG5RuntimeClientCancelReleases)
}

func testG5RuntimeClientCancelReleases(t *testing.T) {
	const total = 24 << 20
	var targetBytes, oldBytes atomic.Int64
	f := g5FastFixture(t, total, 2*time.Millisecond, &targetBytes)
	path := f.req.URL.Path
	q := hoc1Qualify(t, f)
	plans := map[string]*adapter.Plan{path: f.plan}
	doneCh := make(chan any, 4)
	srv := g5RealServer(t, f, plans, 30*time.Millisecond, &oldBytes, doneCh)
	defer srv.Close()
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	hwmbefore := g5ReadHWMKB()

	client := g5Client()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64<<10)
	var got int64
	for got < 512<<10 {
		n, rerr := resp.Body.Read(buf)
		got += int64(n)
		if rerr != nil {
			break
		}
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case rec := <-doneCh:
		if rec != nil && rec != http.ErrAbortHandler && rec != context.Canceled {
			t.Logf("handler returned during client cancel: %T %v", rec, rec)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not exit within 3s after client cancel")
	}
	time.Sleep(2 * time.Second)
	s := g5Summary{Test: "client-cancel-real-tcp", Total: total, WantSHA: f.sha,
		TargetHits: f.targetHits.Load(), TargetBytes: targetBytes.Load(), TargetRanges: f.hobRangeCopy(),
		OldBytes: oldBytes.Load(), MetaObserved: g5GatherMetas(f.g), HWMBeforeKB: hwmbefore,
		Note: fmt.Sprintf("client_read_before_cancel=%d", got)}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("canceled request published cache: %+v", e)
	}
	actx, acancel := context.WithTimeout(context.Background(), time.Second)
	sess, aerr := f.g.cache.AcquireRecovery(actx, q.identity)
	acancel()
	if aerr != nil {
		t.Fatalf("recovery session not released after workers exited: %v", aerr)
	}
	sess.Release()
	time.Sleep(200 * time.Millisecond)
	s.GoroutinesBase, s.GoroutinesEnd = baseG, runtime.NumGoroutine()
	s.FDBase, s.FDEnd = baseFD, g5CountFDs()
	s.RecoveryParts, s.RecoveryMetas = g5CountRecoveryParts(f.g), len(g5GatherMetas(f.g))
	s.HWMAfterKB = g5ReadHWMKB()
	s.HWMDeltaKB = s.HWMAfterKB - s.HWMBeforeKB
	if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
		t.Fatalf("goroutine leak after cancel: base=%d end=%d", s.GoroutinesBase, s.GoroutinesEnd)
	}
	if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
		t.Fatalf("fd leak after cancel: base=%d end=%d", s.FDBase, s.FDEnd)
	}
	g5Emit(t, s)
}

func TestG5RuntimeTruncatedContentLengthRealTCP(t *testing.T) {
	g5RunFreshSampledTest(t, testG5RuntimeTruncatedContentLengthRealTCP)
}

func testG5RuntimeTruncatedContentLengthRealTCP(t *testing.T) {
	const total = 120 << 20
	var oldBytes atomic.Int64
	f := hobNewFixture(t, false, total, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not used", http.StatusServiceUnavailable)
	})
	path := f.req.URL.Path
	doneCh := make(chan any, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		old := newG5SlowBody(f.data[:1<<20], 0, &oldBytes)
		resp := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": {"application/octet-stream"}},
			ContentLength: total,
			Body:          old,
		}
		var rec any
		func() {
			defer func() { rec = recover() }()
			r = r.WithContext(v2auth.WithRegistry(r.Context()))
			f.g.streamBody(w, r, f.plan, resp, nil, &fetchTarget{u: f.plan.Upstream}, 0)
		}()
		doneCh <- rec
		if rec == http.ErrAbortHandler {
			panic(rec)
		}
	}))
	defer srv.Close()
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	hwmBefore := g5ReadHWMKB()
	start := time.Now()
	res := g5ClientRead(context.Background(), g5Client(), srv.URL+path, 8)
	s := g5Summary{Test: "truncated-content-length-real-tcp", Total: total, WantSHA: f.sha, Client: res,
		OldBytes: oldBytes.Load(), HWMBeforeKB: hwmBefore}
	select {
	case rec := <-doneCh:
		if rec != nil && rec != http.ErrAbortHandler {
			s.Panics = append(s.Panics, fmt.Sprintf("%T %v", rec, rec))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not close/return within 2s")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("truncated response did not terminate within 2s: %v", elapsed)
	}
	if res.Status != http.StatusOK || res.ContentLength != total || res.Bytes >= total {
		t.Fatalf("expected declared CL and short body: %+v", res)
	}
	if res.ReadErr == "" && res.DoErr == "" {
		t.Fatalf("client accepted truncated body as clean EOF: %+v", res)
	}
	if s.Panics != nil {
		t.Fatalf("unexpected handler panics: %v", s.Panics)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("truncated response published cache: %+v", e)
	}
	time.Sleep(2 * time.Second)
	s.GoroutinesBase, s.GoroutinesEnd = baseG, runtime.NumGoroutine()
	s.FDBase, s.FDEnd = baseFD, g5CountFDs()
	s.HWMAfterKB = g5ReadHWMKB()
	s.HWMDeltaKB = s.HWMAfterKB - s.HWMBeforeKB
	if diff := s.GoroutinesEnd - s.GoroutinesBase; diff < -4 || diff > 4 {
		t.Fatalf("goroutine leak: base=%d end=%d", s.GoroutinesBase, s.GoroutinesEnd)
	}
	if diff := s.FDEnd - s.FDBase; diff < -2 || diff > 2 {
		t.Fatalf("fd leak: base=%d end=%d", s.FDBase, s.FDEnd)
	}
	g5Emit(t, s)
}
