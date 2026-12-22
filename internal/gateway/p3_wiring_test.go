package gateway

// P3 接线端到端证据：开关开时并行前沿判慢→探测→FREEZE/DRAIN/COMMIT→
// 新代从前沿接续；预取命中率通过 p3Observability 可观测，不退化纯单流。

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// p3SlowOwner 以 64KiB/300ms 的节奏慢慢供第 0 段，制造可判慢的 Owner。
type p3SlowOwner struct {
	body []byte
}

func (s *p3SlowOwner) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var from, to int64
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); err != nil {
		http.Error(w, "bad range", http.StatusBadRequest)
		return
	}
	if to >= int64(len(s.body)) {
		to = int64(len(s.body)) - 1
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(s.body)))
	w.Header().Set("Content-Length", strconv.FormatInt(to-from+1, 10))
	w.WriteHeader(http.StatusPartialContent)
	for off := from; off <= to; off += 64 << 10 {
		end := off + 64<<10
		if end > to+1 {
			end = to + 1
		}
		if _, err := w.Write(s.body[off:end]); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}
}

// p3FastCandidate 提供完整 A1 探测响应（206 + 正确 Content-Range + digest）。
type p3FastCandidate struct {
	body   []byte
	digest string
}

func (s *p3FastCandidate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var from, to int64
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); err != nil {
		http.Error(w, "bad range", http.StatusBadRequest)
		return
	}
	if to >= int64(len(s.body)) {
		to = int64(len(s.body)) - 1
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(s.body)))
	w.Header().Set("Content-Length", strconv.FormatInt(to-from+1, 10))
	w.Header().Set("Docker-Content-Digest", "sha256:"+s.digest)
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(s.body[from : to+1])
}

// TestP3SwitchOnPrefetchHitObservable：开关开时真实接管发生，观测计数非零，
// 且客户端拿到完整正确正文/缓存发布（不是纯单流让行）。
func TestP3SwitchOnPrefetchHitObservable(t *testing.T) {
	const size = 9 << 20
	g, st, _, body, _, _, os_, _ := parFixture(t, size)
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])

	g.zeroStallHandover = true
	g.par.WatchWindow = time.Second
	g.par.WatchMBps = 1
	g.par.ChunkSize = 2 << 20
	g.par.Workers = 4

	slow := httptest.NewServer(&p3SlowOwner{body: body})
	defer slow.Close()
	fast := httptest.NewServer(&p3FastCandidate{body: body, digest: digest})
	defer fast.Close()
	plan, _ := parPlan(t, os_, body)
	plan.ResourceKind = adapter.ResourceBlob
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{
			{u: mustURL(t, slow.URL), c: &scheduler.Candidate{ID: 1, Name: "slow-owner", RangeCap: 1}},
			{u: mustURL(t, fast.URL), c: &scheduler.Candidate{ID: 2, Name: "fast-candidate", Preferred: true, RangeCap: 1}},
			{u: plan.Upstream},
		}
	}

	beforeProbes := p3Observability.Probes.Load()
	beforeCommits := p3Observability.Commits.Load()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- parRun(g, plan) }()
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-done:
	case <-time.After(40 * time.Second):
		t.Fatal("开关开并行交接超时")
	}
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
		t.Fatalf("交接后正文错误: code=%d len=%d want=%d", rec.Code, rec.Body.Len(), len(body))
	}
	if e, _ := st.CacheGet(plan.CacheKey); e == nil || e.SHA256 != digest {
		t.Fatal("交接后应发布整份已验证缓存")
	}
	probes := p3Observability.Probes.Load() - beforeProbes
	commits := p3Observability.Commits.Load() - beforeCommits
	if probes <= 0 || commits <= 0 {
		t.Fatalf("开关开预取命中不可观测: probes=%d commits=%d", probes, commits)
	}
	t.Logf("P3 开关开观测：probes=%d commits=%d（非零，未退化纯单流）", probes, commits)
}
