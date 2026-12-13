package gateway

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// h2StatusWriter 统计真实 ServeHTTP 链上的 WriteHeader 次数，用于断言异常终止
// 不写第二状态。它保留 Unwrap/Flush，且不实现 Hijacker，因此 HTTP/2 下
// abortResponse 必然走 panic(http.ErrAbortHandler) 分支。
type h2StatusWriter struct {
	http.ResponseWriter
	writes *atomic.Int32
}

func (w *h2StatusWriter) WriteHeader(code int) {
	w.writes.Add(1)
	w.ResponseWriter.WriteHeader(code)
}

func (w *h2StatusWriter) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *h2StatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// TestR04H2EndToEnd 是 §8-R04/G3-C3/G5 的 H2 端到端补完：
// 真实 TLS/ALPN 协商 HTTP/2，请求走完整 ServeRegistry→serveBlob→fillStream→
// streamBody blob 链；上游声明全长却只吐前半段后断流，断言客户端读到非 nil、
// 非纯 EOF 的 stream 错误、body 长度不足、无第二状态、零 peer 上游请求、
// 无有效缓存索引。panic(http.ErrAbortHandler) 只在 ServeHTTP goroutine 上被
// net/http 捕获（否则进程会崩溃或客户端拿到伪成功 EOF）。
func TestR04H2EndToEnd(t *testing.T) {
	g, st, up, tok := newStageBlobFixture(t)
	up.setPhase(0) // 声明全长，只写前半段，真实断流
	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(blobBytes)

	var serverWrites atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.ServeRegistry(&h2StatusWriter{ResponseWriter: w, writes: &serverWrites}, r)
	})
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	tr, ok := srv.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("httptest 客户端传输类型不符")
	}
	tr.ForceAttemptHTTP2 = true
	cli := &http.Client{Transport: tr}

	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("x", tok)
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("H2 请求建立失败: %v", err)
	}
	defer resp.Body.Close()
	// 真实协议协商证据：必须真的是 HTTP/2，否则本测试不算 H2。
	if resp.ProtoMajor != 2 {
		t.Fatalf("期望 HTTP/2，实际 %s", resp.Proto)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("首状态=%d，期望 200", resp.StatusCode)
	}

	body, readErr := io.ReadAll(resp.Body)
	if readErr == nil {
		t.Fatalf("中途断流必须得到非 nil 错误，实际读到 %d 字节且无错误", len(body))
	}
	if errors.Is(readErr, io.EOF) {
		t.Fatal("不得是纯 EOF 成功（必须是 stream reset 等非 EOF 错误）")
	}
	if len(body) >= len(blobBytes) {
		t.Fatalf("断流 body 长度 %d 不小于完整长度 %d", len(body), len(blobBytes))
	}
	t.Logf("H2 协商=%s 首状态=%d 实读=%d/%d 错误=%v", resp.Proto, resp.StatusCode, len(body), len(blobBytes), readErr)

	if n := serverWrites.Load(); n != 1 {
		t.Fatalf("服务端 WriteHeader 次数=%d，期望恰好 1（无第二状态）", n)
	}

	rr, plan := stagePlan(t, g, tok, path)
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("中途失败不得写有效缓存索引: %+v", e)
	}

	q, ok := g.qualifyRecovery(rr, plan)
	if !ok {
		t.Fatal("H2 abort 后同一 blob 应仍有恢复资格")
	}
	id := q.identity
	lockPath := filepath.Join(g.CacheRoot(), "blob-recovery-v1", ".lock-"+id[:2])
	deadline := time.Now().Add(5 * time.Second)
	for {
		sess, aerr := g.cache.TryAcquireRecovery(id)
		if aerr == nil {
			sess.Release()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("H2 abort 后恢复锁/session 未释放: %v", aerr)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := countOpenFDTo(t, lockPath); n != 0 {
		t.Fatalf("H2 abort 后本 shard 锁 FD 泄漏：仍打开 %d 个 %s", n, lockPath)
	}
	alt, err := g.cache.TryAcquireRecovery(sameShardOtherIdentity(id))
	if err != nil {
		t.Fatalf("H2 abort 后同 shard、不同 identity 被连带阻塞: %v", err)
	}
	alt.Release()
	if n := countOpenFDTo(t, lockPath); n != 0 {
		t.Fatalf("H2 abort 释放后本 shard 锁 FD 未回稳：仍打开 %d 个", n)
	}

	up.mu.Lock()
	ranges := append([]string(nil), up.ranges...)
	up.mu.Unlock()
	if len(ranges) != 1 {
		t.Fatalf("peer 上游请求数应为 0（仅首跳 1 次，零重试）: ranges=%v", ranges)
	}
	if strings.Join(ranges, ",") != "" {
		t.Fatalf("断流请求不应带旧 If-Range/条件头: %v", ranges)
	}
	_ = fmt.Sprint(readErr)
}
