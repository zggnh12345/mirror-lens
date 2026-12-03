package store

import (
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"
)

// G6（3.5.27）Endpoint 维度微基准：只测新增管理/选择/探测路径，
// 用于把「Endpoint 管理开销」「正常请求路径开销」「并发探测开销」
// 分开量化，而不是只给一个总耗时。
func openG6Store(tb testing.TB) *Store {
	tb.Helper()
	st, err := Open(filepath.Join(tb.TempDir(), "g6-3527.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { st.Close() })
	return st
}

func seedG6Nodes(tb testing.TB, st *Store, nodes, epsPerNode int) []int64 {
	tb.Helper()
	ids := make([]int64, 0, nodes)
	for i := 0; i < nodes; i++ {
		id, err := st.AddSource(Source{
			BaseURL: fmt.Sprintf("https://g6-node-%d.example", i),
			Name:    fmt.Sprintf("g6-node-%d", i),
			Status:  "usable",
			Enabled: true,
		})
		if err != nil {
			tb.Fatalf("AddSource(%d): %v", i, err)
		}
		for j := 1; j < epsPerNode; j++ {
			if _, err := st.AddEndpoint(id, fmt.Sprintf("https://g6-node-%d-ep%d.example", i, j), ""); err != nil {
				tb.Fatalf("AddEndpoint(%d,%d): %v", i, j, err)
			}
		}
		ids = append(ids, id)
	}
	return ids
}

func BenchmarkG6NodeEndpoints1EP(b *testing.B) {
	st := openG6Store(b)
	ids := seedG6Nodes(b, st, 100, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.NodeEndpoints(ids[i%len(ids)]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkG6NodeEndpoints2EP(b *testing.B) {
	st := openG6Store(b)
	ids := seedG6Nodes(b, st, 100, 2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.NodeEndpoints(ids[i%len(ids)]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkG6SelectEndpoint2EP(b *testing.B) {
	st := openG6Store(b)
	ids := seedG6Nodes(b, st, 100, 2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.SelectEndpoint(ids[i%len(ids)]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkG6ListDueEndpointProbes200EP(b *testing.B) {
	st := openG6Store(b)
	seedG6Nodes(b, st, 100, 2)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.ListDueEndpointProbes(1_700_000_000); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkG6CommitEndpointProbe200EP(b *testing.B) {
	st := openG6Store(b)
	seedG6Nodes(b, st, 100, 2)
	eps, err := st.ListEndpoints(1)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ep := eps[i%len(eps)]
		res, err := st.CommitEndpointProbe(EndpointProbeCommit{
			NodeID: 1, EndpointID: ep.ID, Gen: ep.Gen,
			OK: true, At: int64(1_700_000_000 + i), Kind: "registry",
			LatencyMS: 3, TLSOK: true, CertDays: 90, HTTPCode: 200,
		})
		if err != nil {
			b.Fatal(err)
		}
		if res != EndpointProbeCommitted {
			b.Fatalf("commit %d: %v", i, res)
		}
	}
}

// G6：Endpoint 管理开销。MaxEndpointsPerNode 限制单 Node 额度，
// 因此按真实运维动作度量「新建 Node 并挂满 8 个 Endpoint」的批量成本，
// 以及「新建 Node + 1 个 Endpoint」的单点成本。
func BenchmarkG6OnboardNode8EP(b *testing.B) {
	st := openG6Store(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id, err := st.AddSource(Source{
			BaseURL: fmt.Sprintf("https://g6-onboard-%d.example", i),
			Name:    fmt.Sprintf("g6-onboard-%d", i),
			Status:  "usable",
			Enabled: true,
		})
		if err != nil {
			b.Fatalf("AddSource(%d): %v", i, err)
		}
		for j := 1; j < MaxEndpointsPerNode; j++ {
			if _, err := st.AddEndpoint(id, fmt.Sprintf("https://g6-onboard-%d-ep%d.example", i, j), ""); err != nil {
				b.Fatalf("AddEndpoint(%d,%d): %v", i, j, err)
			}
		}
	}
}

func BenchmarkG6OnboardNode1EP(b *testing.B) {
	st := openG6Store(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.AddSource(Source{
			BaseURL: fmt.Sprintf("https://g6-one-%d.example", i),
			Name:    fmt.Sprintf("g6-one-%d", i),
			Status:  "usable",
			Enabled: true,
		}); err != nil {
			b.Fatalf("AddSource(%d): %v", i, err)
		}
	}
}

func BenchmarkG6SetEndpointPreferred(b *testing.B) {
	st := openG6Store(b)
	ids := seedG6Nodes(b, st, 100, 2)
	eps, err := st.ListEndpoints(ids[0])
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ep := eps[i%len(eps)]
		if err := st.SetEndpointPreferred(ep.ID, i%2 == 0); err != nil {
			b.Fatal(err)
		}
	}
}

// G6：小型部署（10 个 Registry 源）的候选查询，用于判断
// Endpoint 维度子查询在真实常见规模下是否造成可感知退化。
func BenchmarkG6RegistryCandidates10(b *testing.B) {
	st := openG6Store(b)
	seedG6RegistrySources(b, st, 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.RegistryCandidatesRaw("quay.io"); err != nil {
			b.Fatal(err)
		}
	}
}

func seedG6RegistrySources(tb testing.TB, st *Store, n int) {
	tb.Helper()
	now := timeNowForG6()
	for i := 0; i < n; i++ {
		id, err := st.AddSource(Source{
			BaseURL:      fmt.Sprintf("https://g6-reg-%d.example/", i),
			Name:         fmt.Sprintf("g6-reg-%d", i),
			RepoHost:     "quay.io",
			DockerCap:    CapYes,
			RegistryCap:  CapYes,
			RegistryPath: PathNative,
			Status:       "usable",
			Enabled:      true,
		})
		if err != nil {
			tb.Fatalf("AddSource(%d): %v", i, err)
		}
		if _, err := st.db.Exec(`INSERT INTO registry_host_recovery
			(source_id,family,scope,state,gen,last_probe_at,last_success_at,next_probe_at,updated_at)
			VALUES(?, 'registry', 'quay.io', 'ok', 0, ?, ?, 0, ?)
			ON CONFLICT(source_id,endpoint_id,family,scope) DO UPDATE SET state='ok', last_probe_at=excluded.last_probe_at,
				last_success_at=excluded.last_success_at, next_probe_at=0, updated_at=excluded.updated_at`,
			id, now, now, now); err != nil {
			tb.Fatalf("recovery(%d): %v", i, err)
		}
	}
}

func timeNowForG6() int64 { return time.Now().Unix() }

// TestG6LockWaitP95 以 8 个并发写者提交 Endpoint 探测结果，量化 SQLite
// 单写者锁排队（锁等待）与吞吐。失败阈值只防死锁/长阻塞，不把性能抖动
// 当成功能失败。
func TestG6LockWaitP95(t *testing.T) {
	st := openG6Store(t)
	seedG6Nodes(t, st, 4, 4)
	eps, err := st.ListEndpoints(1)
	if err != nil {
		t.Fatal(err)
	}
	const workers, perWorker = 8, 50
	var wg sync.WaitGroup
	var mu sync.Mutex
	lat := make([]time.Duration, 0, workers*perWorker)
	start := time.Now()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				ep := eps[(w*perWorker+i)%len(eps)]
				t0 := time.Now()
				_, err := st.CommitEndpointProbe(EndpointProbeCommit{
					NodeID: 1, EndpointID: ep.ID, Gen: ep.Gen,
					OK: true, At: int64(1_700_000_000 + w*perWorker + i), Kind: "registry",
					LatencyMS: 3, TLSOK: true, CertDays: 90, HTTPCode: 200,
				})
				d := time.Since(t0)
				if err != nil {
					t.Errorf("commit: %v", err)
					return
				}
				mu.Lock()
				lat = append(lat, d)
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	elapsed := time.Since(start)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p50 := lat[len(lat)*50/100]
	p95 := lat[len(lat)*95/100]
	max := lat[len(lat)-1]
	if max > 2*time.Second {
		t.Fatalf("单次提交锁等待过长: max=%s", max)
	}
	t.Logf("workers=%d ops=%d total=%s throughput=%.0f ops/s p50=%s p95=%s max=%s",
		workers, len(lat), elapsed, float64(len(lat))/elapsed.Seconds(), p50, p95, max)
}
