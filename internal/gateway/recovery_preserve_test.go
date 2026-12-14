package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
)

// TestColdStreamPreservesExistingRecoveryState 是 P1-02 的跨请求真实用例：
// 第一次真实 GET 由上游断流留下带进度的恢复状态；第二次请求走到
// streamBody 的冷写路径（等价于「tryRecovery 检查之后、另一个请求才
// checkpoint」这个竞态窗口）。3.5.30 会在这里 Begin() → resetPart 把别人的
// 进度清零；修复后必须原样保留，且本次请求仍然正常完成。
func TestColdStreamPreservesExistingRecoveryState(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)

	// 第一次：真实断流（phase0），由生产路径自己建立恢复状态。
	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应恰好建立一个恢复 meta，实际 %d", len(metas))
	}
	id := strings.TrimSuffix(filepath.Base(metas[0]), ".json")
	before, err := cache.ReadRecoveryMetaSnapshot(metas[0], id)
	if err != nil || before == nil || before.Have <= 0 {
		t.Fatalf("首次断流应留下部分进度: meta=%+v err=%v", before, err)
	}
	partPath := strings.TrimSuffix(metas[0], ".json") + ".part"
	partBefore, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("part 不存在: %v", err)
	}

	// 第二次：绕过 tryRecovery 直接进入冷写路径。
	r, plan := stagePlan(t, g, tok, path)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(blobBytes)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(blobBytes)
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("取上游响应: %v", err)
	}

	preservedBefore := metrics.RecoveryTimingCounters().StatePreserved
	rec := httptest.NewRecorder()
	g.streamBody(rec, r, plan, resp, nil, nil, 0)

	if rec.Code != http.StatusOK || rec.Body.Len() != len(blobBytes) {
		t.Fatalf("第二次请求必须正常完成: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	got := sha256.Sum256(rec.Body.Bytes())
	if hex.EncodeToString(got[:]) != sha256Hex(blobBytes) {
		t.Fatal("第二次请求返回的正文与目标摘要不符")
	}

	after, err := cache.ReadRecoveryMetaSnapshot(metas[0], id)
	if err != nil {
		t.Fatalf("读回 meta: %v", err)
	}
	if after == nil {
		t.Fatal("已有恢复状态被清除：Begin() 不应在有效状态下执行")
	}
	if after.Have != before.Have || after.Total != before.Total {
		t.Fatalf("已有进度被改写: have %d->%d total %d->%d", before.Have, after.Have, before.Total, after.Total)
	}
	partAfter, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("part 被删除: %v", err)
	}
	if partAfter.Size() < int64(before.Have) || partAfter.Size() != partBefore.Size() {
		t.Fatalf("part 被截断/重写: size %d->%d (have=%d)", partBefore.Size(), partAfter.Size(), before.Have)
	}
	if got := metrics.RecoveryTimingCounters().StatePreserved; got <= preservedBefore {
		t.Fatalf("应记一次 recovery_state_preserved，before=%d after=%d", preservedBefore, got)
	}
}

// 没有既有状态时必须照常建立恢复点：修复不能把正常冷流也一并关掉。
func TestColdStreamStillCreatesRecoveryWhenNoState(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)

	r, plan := stagePlan(t, g, tok, path)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(blobBytes)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(blobBytes)
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("取上游响应: %v", err)
	}
	preservedBefore := metrics.RecoveryTimingCounters().StatePreserved
	rec := httptest.NewRecorder()
	g.streamBody(rec, r, plan, resp, nil, nil, 0)
	if rec.Code != http.StatusOK || rec.Body.Len() != len(blobBytes) {
		t.Fatalf("冷流失败: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if got := metrics.RecoveryTimingCounters().StatePreserved; got != preservedBefore {
		t.Fatalf("没有既有状态时不该走保留分支：before=%d after=%d", preservedBefore, got)
	}
}
