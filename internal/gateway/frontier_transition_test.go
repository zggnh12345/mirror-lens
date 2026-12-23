package gateway

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// The probe starts in range zero but cannot become Ready until the client
// has received the prefetch prefix of range one. No further owner read returns.
func TestT17ReadyAcrossBoundary(t *testing.T) {
	const chunk = 2 << 20
	const prefix = 128 << 10
	g, st, _, body, _, _, origin, _ := parFixture(t, 9<<20)
	plan, cand := parPlan(t, origin, body)
	plan.ResourceKind = adapter.ResourceBlob
	cand.RangeCap = 1
	g.zeroStallHandover = true
	g.par.WatchWindow = time.Second
	g.par.WatchMBps = 1
	g.par.TailVerify = true
	rec := newP2AStreamRecorder()
	probe := make(chan struct{})
	var start atomic.Int64
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a, b int
		fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &a, &b)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", a, b, len(body)))
		w.Header().Set("Content-Length", fmt.Sprint(b-a+1))
		w.WriteHeader(206)
		if b-a+1 == chunk && a <= chunk {
			w.Write(body[a : a+prefix])
			w.(http.Flusher).Flush()
			if a == chunk {
				select {
				case <-r.Context().Done():
				case <-time.After(7 * time.Second):
				}
				return
			}
			select {
			case <-probe:
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
				return
			}
			a += prefix
		}
		w.Write(body[a : b+1])
	}))
	defer owner.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var a, b int64
		fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &a, &b)
		if b != int64(len(body)-1) || !start.CompareAndSwap(0, a) {
			http.Error(w, "unexpected probe", 400)
			return
		}
		close(probe)
		deadline := time.Now().Add(2 * time.Second)
		for rec.totalBytes() < chunk+prefix {
			if time.Now().After(deadline) {
				return
			}
			time.Sleep(time.Millisecond)
		}
		(&p3FastCandidate{body: body, digest: plan.ExpectSHA}).ServeHTTP(w, r)
	}))
	defer backup.Close()
	u, v := mustURL(t, owner.URL), mustURL(t, backup.URL)
	var calls atomic.Int64
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		if calls.Add(1) == 1 {
			return []fetchTarget{{u: u, c: cand}, {u: plan.Upstream}}
		}
		return []fetchTarget{{u: v, c: &scheduler.Candidate{ID: 2, Name: "backup", RangeCap: 1, Preferred: true}}}
	}
	before := p3Observability.Commits.Load()
	req := httptest.NewRequest("GET", "http://gw/blob", nil)
	if !g.tryParallel(rec, req, plan) || start.Load() != prefix || p3Observability.Commits.Load()-before != 1 || !bytes.Equal(rec.collect(), body) {
		t.Fatalf("probe=%d delivered=%d commits=%d", start.Load(), rec.totalBytes(), p3Observability.Commits.Load()-before)
	}
	if entry, _ := st.CacheGet(plan.CacheKey); entry == nil || entry.SHA256 != plan.ExpectSHA {
		t.Fatal("missing cache")
	}
}

func TestT17CompletePrefetch(t *testing.T) {
	g, _, _, body, _, _, origin, mirror := parFixture(t, 19<<20)
	plan, cand := parPlan(t, origin, body)
	plan.ResourceKind = adapter.ResourceBlob
	g.zeroStallHandover = true
	g.par.TailVerify = true
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, mirror.URL), c: cand}, {u: plan.Upstream}}
	}
	before := p3Observability.Probes.Load()
	rec := parRun(g, plan)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), body) || before != p3Observability.Probes.Load() {
		t.Fatalf("code=%d len=%d", rec.Code, rec.Body.Len())
	}
}
