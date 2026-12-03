package runner

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
)

// T94-M2：G1 冻结的并发模型要求每 Endpoint 单飞、每 Node K_node（默认 2）、
// 全局 N_global。本测试用同一 Node 的 5 个 Endpoint 和另一个 Node 的 2 个
// Endpoint 验证：单 Node 同时在跑的探测不超过 K_node，且不会因为该 Node
// 超额而阻塞另一个 Node 入队。
func TestT94_M2PerNodeConcurrencyCap(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")

	var mu sync.Mutex
	active := map[int64]int{}
	maxActive := map[int64]int{}
	started := make(chan int64, 16)
	release := make(chan struct{})

	jobs := []HostProbeJob{
		{SourceID: 1, Host: "a1", EndpointID: 101, EndpointGen: 1, BaseURL: "https://a1.example"},
		{SourceID: 1, Host: "a2", EndpointID: 102, EndpointGen: 1, BaseURL: "https://a2.example"},
		{SourceID: 1, Host: "a3", EndpointID: 103, EndpointGen: 1, BaseURL: "https://a3.example"},
		{SourceID: 1, Host: "a4", EndpointID: 104, EndpointGen: 1, BaseURL: "https://a4.example"},
		{SourceID: 1, Host: "a5", EndpointID: 105, EndpointGen: 1, BaseURL: "https://a5.example"},
		{SourceID: 2, Host: "b1", EndpointID: 201, EndpointGen: 1, BaseURL: "https://b1.example"},
		{SourceID: 2, Host: "b2", EndpointID: 202, EndpointGen: 1, BaseURL: "https://b2.example"},
	}

	r := NewHostProbeRunner(HostProbeOptions{
		Store:              f.st,
		Creds:              f.creds,
		Concurrency:        8,
		PerNodeConcurrency: 2,
		Timeout:            time.Second,
		Now:                func() time.Time { return f.now },
		JobsAt: func(context.Context, time.Time) ([]HostProbeJob, error) {
			return jobs, nil
		},
		Probe: func(ctx context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
			mu.Lock()
			active[p.SourceID]++
			if active[p.SourceID] > maxActive[p.SourceID] {
				maxActive[p.SourceID] = active[p.SourceID]
			}
			mu.Unlock()
			started <- p.SourceID
			<-release
			mu.Lock()
			active[p.SourceID]--
			mu.Unlock()
			return yesOutcome()
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r.Once(ctx)
		close(done)
	}()

	// 等到至少 4 个探测已启动（两个 Node 各 2 个），再多给一点时间确认
	// 没有第 5 个同 Node 探测被放进来。
	deadline := time.After(2 * time.Second)
	seen := 0
	for seen < 4 {
		select {
		case <-started:
			seen++
		case <-deadline:
			t.Fatalf("只启动了 %d 个探测，期望至少 4 个", seen)
		}
	}
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	gotA, gotB := maxActive[1], maxActive[2]
	mu.Unlock()
	if gotA > 2 || gotB > 2 {
		t.Fatalf("每 Node 并发超过 K_node=2: node1=%d node2=%d", gotA, gotB)
	}
	if gotA == 0 || gotB == 0 {
		t.Fatalf("两个 Node 都应有探测启动: node1=%d node2=%d", gotA, gotB)
	}

	// 取消后 runOne 在提交前返回，避免测试依赖不存在的 Endpoint 行。
	cancel()
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Once 未在取消后结束")
	}
}
