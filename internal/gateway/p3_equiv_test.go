package gateway

// §8.4 开关关等价性预核：同一 fixture、同一字段集合，JSON 落到 P3_EQUIV_OUT。
// 本文件被复制到 fb25614 基线 worktree 与候选树各跑一次，逐项对照。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

type p3EquivResult struct {
	Workers    map[string]int    `json:"workers"`
	Allocation []string          `json:"allocation"`
	Errors     map[string]string `json:"errors"`
	Resources  map[string]int    `json:"resources"`
	Publish    map[string]any    `json:"publish"`
	Range      map[string]any    `json:"range"`
	Abort      map[string]any    `json:"abort"`
	Recovery   map[string]any    `json:"recovery"`
}

func p3CountFD(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return 0
	}
	return len(entries)
}

func p3EquivRun(t *testing.T) p3EquivResult {
	t.Helper()
	const size = 9 << 20
	g, st, cs, body, origin, mirror, os_, ms := parFixture(t, size)
	g.zeroStallHandover = false // §8.4：开关关
	origin.delay = 20 * time.Millisecond
	mirror.delay = 20 * time.Millisecond
	plan, cand := parPlan(t, os_, body)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	}

	goBefore := runtime.NumGoroutine()
	fdBefore := p3CountFD(t)
	rec := parRun(g, plan)
	time.Sleep(2 * time.Second)
	goAfter := runtime.NumGoroutine()
	fdAfter := p3CountFD(t)

	peak := int(atomic.LoadInt32(&mirror.maxCur))
	if v := int(atomic.LoadInt32(&origin.maxCur)); v > peak {
		peak = v
	}
	allocation := append([]string(nil), mirror.ranges...)
	allocation = append(allocation, origin.ranges...)
	sort.Strings(allocation) // 段→源映射按段序归一化，清除完成顺序抖动

	e, _ := st.CacheGet(plan.CacheKey)
	sha := sha256Hex(body)
	blobOK := cs.Has(sha)
	partPath, _ := cs.PartialPaths(plan.CacheKey)
	_, partErr := os.Stat(partPath)
	bodyOK := rec.Code == http.StatusOK && bytes.Equal(rec.Body.Bytes(), body)

	// 断连语义：failWriter 第一次写就失败；服务端须停下且不发布对象。
	g2, st2, _, _, _, _, _, ms2 := parFixture(t, size)
	g2.zeroStallHandover = false
	plan2, cand2 := parPlan(t, ms2, body)
	g2.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms2.URL), c: cand2}, {u: plan2.Upstream}}
	}
	w := &failWriter{h: http.Header{}}
	req := httptest.NewRequest(http.MethodGet, "http://gw/v2/library/x/blobs/sha256:abc", nil)
	abortTaken := g2.tryParallel(w, req, plan2)
	time.Sleep(2 * time.Second)
	e2, _ := st2.CacheGet(plan2.CacheKey)

	// 错误分类：注入 5xx（mirror.failFrom）后是否回退官方源，归一化为一个标签。
	g3, _, _, _, _, mirror3, os3, ms3 := parFixture(t, size)
	g3.zeroStallHandover = false
	plan3, cand3 := parPlan(t, os3, body)
	mirror3.failFrom = int64(2 << 20)
	g3.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: mustURL(t, ms3.URL), c: cand3}, {u: plan3.Upstream}}
	}
	rec3 := parRun(g3, plan3)
	errClass := "abort"
	if rec3.Code == http.StatusOK && bytes.Equal(rec3.Body.Bytes(), body) {
		errClass = "failover_ok"
	}

	return p3EquivResult{
		Workers:    map[string]int{"peak": peak, "residual": goAfter - goBefore},
		Allocation: allocation,
		Errors:     map[string]string{"body": fmt.Sprint(bodyOK), "5xx": errClass},
		Resources:  map[string]int{"goroutines_delta": goAfter - goBefore, "fd_delta": fdAfter - fdBefore},
		Publish: map[string]any{
			"hit":      fmt.Sprint(e != nil),
			"verified": fmt.Sprint(e != nil && e.Verify == store.VerifyVerified),
			"sha":      sha,
			"size": func() int64 {
				if e != nil {
					return e.Size
				}
				return 0
			}(),
			"blob_ok": blobOK,
		},
		Range: map[string]any{
			"status":         rec.Code,
			"content_length": rec.Header().Get("Content-Length"),
			"accept_ranges":  rec.Header().Get("Accept-Ranges"),
			"content_range":  rec.Header().Get("Content-Range"),
			"cache":          rec.Header().Get("X-ML-Cache"),
			"parallel":       rec.Header().Get("X-ML-Parallel"),
		},
		Abort: map[string]any{
			"taken":     abortTaken,
			"published": e2 != nil,
		},
		Recovery: map[string]any{
			"partial_exists": partErr == nil,
			"published_size": func() int64 {
				if e != nil {
					return e.Size
				}
				return 0
			}(),
		},
	}
}

func TestP3SwitchOffEquivalence(t *testing.T) {
	res := p3EquivRun(t)
	out := os.Getenv("P3_EQUIV_OUT")
	if out == "" {
		t.Skip("P3_EQUIV_OUT 未设置：仅在 §8.4 预核对照运行中启用")
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("written %s", out)
}
