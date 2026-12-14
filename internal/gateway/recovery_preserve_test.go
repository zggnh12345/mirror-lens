package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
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

	// 保留的目的不是「不删」，而是「后续请求还能从这一点续」。
	// 直接走恢复引擎的入口 Load：必须能重新载入同一进度、给出可读句柄，
	// 且前缀内容与原始字节一致（Load 内部会重算前缀 SHA256 比对）。
	r2, plan2 := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r2, plan2)
	if !ok {
		t.Fatal("资格判定失败，无法验证保留状态可复用")
	}
	sess, err := g.cache.AcquireRecovery(context.Background(), q.identity)
	if err != nil {
		t.Fatalf("取恢复会话: %v", err)
	}
	defer sess.Release()
	m2, rc, err := sess.Load(q.identity)
	if err != nil || m2 == nil || rc == nil {
		t.Fatalf("保留的状态不可复用: meta=%+v reader=%v err=%v", m2, rc, err)
	}
	defer rc.Close()
	if m2.Have != before.Have {
		t.Fatalf("复用时进度变了: %d -> %d", before.Have, m2.Have)
	}
	prefix := make([]byte, before.Have)
	if _, err := io.ReadFull(rc, prefix); err != nil {
		t.Fatalf("读回前缀: %v", err)
	}
	if !bytes.Equal(prefix, blobBytes[:before.Have]) {
		t.Fatal("复用的前缀内容与原始字节不符")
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

// meta 读失败时不能假定「损坏」就重置：瞬时 IO（EACCES/EIO、rename 竞态）
// 也会走这条路径，重置会把别人已下载的字节删掉。必须 fail closed。
func TestColdStreamKeepsStateWhenMetaUnreadable(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)

	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应建立一个恢复 meta，实际 %d", len(metas))
	}
	partPath := strings.TrimSuffix(metas[0], ".json") + ".part"
	partBefore, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("part 不存在: %v", err)
	}
	// 把 meta 写成不可解析内容，模拟读失败。
	if err := os.WriteFile(metas[0], []byte("not-a-json"), 0o600); err != nil {
		t.Fatalf("写坏 meta: %v", err)
	}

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

	keptBefore := metrics.RecoveryTimingCounters().StateKeptOnErr
	rec := httptest.NewRecorder()
	g.streamBody(rec, r, plan, resp, nil, nil, 0)
	if rec.Code != http.StatusOK || rec.Body.Len() != len(blobBytes) {
		t.Fatalf("请求仍须正常完成: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if got := metrics.RecoveryTimingCounters().StateKeptOnErr; got != keptBefore+1 {
		t.Fatalf("应记一次 recovery_state_kept_on_error，before=%d after=%d", keptBefore, got)
	}
	partAfter, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("part 被删除: %v", err)
	}
	if partAfter.Size() != partBefore.Size() {
		t.Fatalf("part 被改写: %d -> %d", partBefore.Size(), partAfter.Size())
	}
	if b, err := os.ReadFile(metas[0]); err != nil || string(b) != "not-a-json" {
		t.Fatalf("meta 被重置: %q %v", b, err)
	}
}

// 同 digest 报了不同长度：旧进度不可续，重置有据，但必须可观测。
// 否则 recovery_state_preserved_total=0 分不清「没触发」还是「被重置路径吃掉」。
func TestRecoveryResetOnTotalMismatch(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应建立一个恢复 meta，实际 %d", len(metas))
	}

	r, plan := stagePlan(t, g, tok, path)
	longer := make([]byte, len(blobBytes)+4096)
	copy(longer, blobBytes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(longer)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(longer)
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("取上游响应: %v", err)
	}

	before := metrics.RecoveryTimingCounters().StateResets["total_mismatch"]
	rec := httptest.NewRecorder()
	g.streamBody(rec, r, plan, resp, nil, nil, 0)
	after := metrics.RecoveryTimingCounters().StateResets["total_mismatch"]
	if after != before+1 {
		t.Fatalf("应记一次 reset{total_mismatch}，before=%d after=%d", before, after)
	}
}

// 前缀被篡改时 Load 必须拒绝（返回 nil,nil,nil），而不是拿坏数据续传。
// 正例只证明「校验跑了」，负例才证明「校验生效」。
func TestRecoveryLoadRejectsTamperedPrefix(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应建立一个恢复 meta，实际 %d", len(metas))
	}
	id := strings.TrimSuffix(filepath.Base(metas[0]), ".json")
	partPath := strings.TrimSuffix(metas[0], ".json") + ".part"

	f, err := os.OpenFile(partPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("打开 part: %v", err)
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], 3); err != nil {
		f.Close()
		t.Fatalf("读 part: %v", err)
	}
	b[0] ^= 0xff
	if _, err := f.WriteAt(b[:], 3); err != nil {
		f.Close()
		t.Fatalf("写 part: %v", err)
	}
	f.Close()

	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("资格判定失败")
	}
	sess, err := g.cache.AcquireRecovery(context.Background(), q.identity)
	if err != nil {
		t.Fatalf("取恢复会话: %v", err)
	}
	defer sess.Release()
	m, rc, err := sess.Load(id)
	if err != nil {
		t.Fatalf("Load 不该以错误收场（应静默拒绝）: %v", err)
	}
	if m != nil || rc != nil {
		t.Fatalf("前缀被篡改后必须拒绝复用: meta=%+v reader=%v", m, rc)
	}
	sess.Release()

	// 这次 Load 读了前缀并算完 SHA256 才判定不符：经由网关入口必须计入
	// 恢复耗时，否则「最贵的一次诊断」在指标里是空白。
	before := metrics.RecoveryTimingCounters()
	rec := httptest.NewRecorder()
	if g.tryRecovery(rec, r, plan) {
		t.Fatal("前缀被篡改时不该接管响应")
	}
	if got := metrics.RecoveryTimingCounters(); got.LoadCount != before.LoadCount+1 {
		t.Fatalf("哈希不符的 Load 也应记账：before=%d after=%d", before.LoadCount, got.LoadCount)
	}
}

// tryRecovery 的 Load 失败只有「确认不可用」（ErrRecoveryMeta）才 Drop；
// 瞬时 IO（这里用 EACCES 模拟）必须保留状态，否则一次权限抖动就删掉进度。
func TestTryRecoveryKeepsStateOnIOError(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应建立一个恢复 meta，实际 %d", len(metas))
	}
	if err := os.Chmod(metas[0], 0o000); err != nil {
		t.Fatalf("chmod meta: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(metas[0], 0o600) })

	r, plan := stagePlan(t, g, tok, path)
	keptBefore := metrics.RecoveryTimingCounters().StateKeptOnErr
	rec := httptest.NewRecorder()
	if g.tryRecovery(rec, r, plan) {
		t.Fatal("meta 读不了时不该接管响应")
	}
	if _, err := os.Stat(metas[0]); err != nil {
		t.Fatalf("瞬时 IO 不得删掉恢复状态: %v", err)
	}
	if got := metrics.RecoveryTimingCounters().StateKeptOnErr; got != keptBefore+1 {
		t.Fatalf("应记一次 kept_on_error，before=%d after=%d", keptBefore, got)
	}
}

// 反向半边：确认损坏（结构性非法、非瞬时 IO）必须 Drop，否则陈旧 meta
// 会永久滞留。上一轮只测了「IO 错误要保留」，缺这一侧。
func TestTryRecoveryDropsCorruptMeta(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	if w := blobGet(g, tok, path); w.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应建立一个恢复 meta，实际 %d", len(metas))
	}
	// 结构性非法：JSON 可解析、identity 与文件名不符 → readRecoveryMetaStrict
	// 返回 ErrRecoveryMeta（不是 IO），必须按「确认不可用」丢弃。
	bad := `{"version":2,"identity_sha256":"` + strings.Repeat("0", 64) + `","total":1,"have":1,"prefix_sha256":"` + strings.Repeat("0", 64) + `"}`
	if err := os.WriteFile(metas[0], []byte(bad), 0o600); err != nil {
		t.Fatalf("写坏 meta: %v", err)
	}
	r, plan := stagePlan(t, g, tok, path)
	rec := httptest.NewRecorder()
	if g.tryRecovery(rec, r, plan) {
		t.Fatal("损坏 meta 时不该接管响应")
	}
	if _, err := os.Stat(metas[0]); !os.IsNotExist(err) {
		t.Fatalf("确认损坏的 meta 应被 Drop，实际仍存在: %v", err)
	}
}

// 空 Load（无 meta、无前缀读取）不得计入 recovery_load 样本，否则 p50 被稀释。
func TestTryRecoveryEmptyLoadNotCounted(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	before := metrics.RecoveryTimingCounters()
	rec := httptest.NewRecorder()
	if g.tryRecovery(rec, r, plan) {
		t.Fatal("没有恢复工件时不该接管响应")
	}
	if got := metrics.RecoveryTimingCounters(); got.LoadCount != before.LoadCount {
		t.Fatalf("空 Load 不该入样本：before=%d after=%d", before.LoadCount, got.LoadCount)
	}
}
