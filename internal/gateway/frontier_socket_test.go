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

// Both mirrors can own the blocked segment. Only the other mirror may serve the tail.
func TestT17Socket(t *testing.T) {
	for _, seg := range []int{0, 1} {
		t.Run(fmt.Sprintf("segment%d", seg), func(t *testing.T) {
			const size = 9 << 20
			const chunk = 2 << 20
			g, st, _, body, _, _, origin, _ := parFixture(t, size)
			for i := range body {
				body[i] ^= byte(i >> 16)
			}
			plan, _ := parPlan(t, origin, body)
			plan.ResourceKind = adapter.ResourceBlob
			g.zeroStallHandover = true
			g.par.WatchWindow = time.Second
			g.par.WatchMBps = 1
			var owner, backup, offset atomic.Int64
			release := make(chan struct{})
			var targets []fetchTarget
			for id := int64(1); id <= 2; id++ {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var start, end int64
					fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end)
					if start == int64(seg*chunk) && end == start+chunk-1 {
						owner.Store(id)
						if seg == 0 {
							(&p3SlowOwner{body: body}).ServeHTTP(w, r)
							return
						}
						select {
						case <-release:
						case <-r.Context().Done():
							return
						case <-time.After(15 * time.Second):
							return
						}
					}
					if end == size-1 && start < 2*chunk {
						backup.Store(id)
						offset.Store(start)
					}
					(&p3FastCandidate{body: body, digest: plan.ExpectSHA}).ServeHTTP(w, r)
				}))
				defer srv.Close()
				targets = append(targets, fetchTarget{u: mustURL(t, srv.URL), c: &scheduler.Candidate{ID: id, Name: fmt.Sprintf("mirror%d", id), Preferred: true, RangeCap: 1}})
			}
			g.parTargets = func(*adapter.Plan) []fetchTarget { return targets }
			p, c := p3Observability.Probes.Load(), p3Observability.Commits.Load()
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- parRun(g, plan) }()
			var rec *httptest.ResponseRecorder
			select {
			case rec = <-done:
			case <-time.After(6 * time.Second):
				t.Errorf("blocked segment=%d owner=%d probes=%d commits=%d: no takeover before gate release", seg, owner.Load(), p3Observability.Probes.Load()-p, p3Observability.Commits.Load()-c)
				close(release)
				select {
				case rec = <-done:
				case <-time.After(12 * time.Second):
					t.Fatal("cleanup timeout")
				}
			}
			if rec.Code != 200 || rec.Header().Get("X-ML-Parallel") == "" || !bytes.Equal(rec.Body.Bytes(), body) {
				t.Fatalf("response %d bytes=%d", rec.Code, rec.Body.Len())
			}
			if entry, _ := st.CacheGet(plan.CacheKey); entry == nil || entry.SHA256 != plan.ExpectSHA {
				t.Fatal("missing verified cache")
			}
			probes, commits := p3Observability.Probes.Load()-p, p3Observability.Commits.Load()-c
			t.Logf("owner=%d backup=%d offset=%d probes=%d commits=%d", owner.Load(), backup.Load(), offset.Load(), probes, commits)
			if owner.Load() == 0 || backup.Load() == 0 || owner.Load() == backup.Load() || offset.Load() <= 0 || int(offset.Load())/chunk != seg || probes != 1 || commits != 1 {
				t.Fatal("missing distinct mirror takeover at frontier")
			}
		})
	}
}
