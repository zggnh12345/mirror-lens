package gateway

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

const (
	testDigestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testDigestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	testMT      = "application/vnd.docker.distribution.manifest.v2+json"
)

func manifestBody(layers ...string) []byte {
	var b strings.Builder
	b.WriteString(`{"mediaType":"` + testMT + `","layers":[`)
	for i, l := range layers {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(l)
	}
	b.WriteString("]}")
	return []byte(b.String())
}

// T36：层长未知不得触发额外探测/预检，也不得用 MaxBytes 补位。
// 解析失败、媒体类型不符、摘要格式不符、未命中一律 LayerBytes 未知。
func TestT36LayerBytesUnknownNoProbe(t *testing.T) {
	idx := newDescriptorIndex(time.Now)
	idx.resetForTest()
	plan := &adapter.Plan{Kind: "registry", ResourceKind: adapter.ResourceBlob, MaxBytes: 4294967296}
	if plan.LayerBytes != 0 {
		t.Fatal("Plan 初始 LayerBytes 应为 0（未知）")
	}
	// 未写入任何 manifest → 未知。
	if _, ok := idx.layerBytes("registry.example", "repo/app", testDigestA); ok {
		t.Fatal("未命中时层长应未知")
	}
	// 解析失败不得污染索引。
	idx.observeManifest("registry.example", "repo/app", testMT, []byte("{not-json"))
	if _, ok := idx.layerBytes("registry.example", "repo/app", testDigestA); ok {
		t.Fatal("解析失败时层长应未知")
	}
	// manifest list 不是 image manifest，不递归抓子清单。
	idx.observeManifest("registry.example", "repo/app",
		"application/vnd.docker.distribution.manifest.list.v2+json", manifestBody(`{"digest":"`+testDigestA+`","size":123}`))
	if _, ok := idx.layerBytes("registry.example", "repo/app", testDigestA); ok {
		t.Fatal("manifest list 不得提供层长")
	}
	// 合法 image manifest：digest 必须 sha256:64hex 才入索引。
	idx.observeManifest("registry.example", "repo/app", testMT,
		manifestBody(`{"digest":"sha256:xyz","size":999}`, `{"digest":"`+testDigestA+`","size":12345}`))
	if n, ok := idx.layerBytes("registry.example", "repo/app", "sha256:xyz"); ok || n != 0 {
		t.Fatal("非 64hex 摘要不得入索引")
	}
	if n, ok := idx.layerBytes("registry.example", "repo/app", testDigestA); !ok || n != 12345 {
		t.Fatalf("已校验层长应为 12345，实际 n=%d ok=%v", n, ok)
	}
	// 首派前接线：只有已校验 digest 与 blob 请求匹配时才挂到 Plan。
	g := &Gateway{sched: scheduler.New(nil, scheduler.Config{Enabled: true})}
	if trigger, evaluated, r := g.evaluateLayerWait(plan, nil); trigger || evaluated || r != scheduler.DegradeMissing {
		t.Fatalf("无层长时应 fail-closed: %v %v %s", trigger, evaluated, r)
	}
	plan.ExpectSHA = testDigestB // 不匹配的摘要
	registryDescriptors.resetForTest()
	registryDescriptors.observeManifest("registry.example", "repo/app", testMT,
		manifestBody(`{"digest":"`+testDigestA+`","size":12345}`))
	plan.LogicalHost = "registry.example"
	plan.Repo = "repo/app"
	plan.Upstream, _ = url.Parse("https://registry.example/v2/repo/app/blobs/sha256:bbbb")
	if trigger, evaluated, r := g.evaluateLayerWait(plan, nil); trigger || evaluated || r != scheduler.DegradeMissing {
		t.Fatalf("摘要不匹配时层长应未知: %v %v %s", trigger, evaluated, r)
	}
	if plan.LayerBytes != 0 {
		t.Fatal("摘要不匹配时不得以 MaxBytes 补 LayerBytes")
	}
}

// D1：TTL 15min、LRU 4096、同键冲突记未知。
func TestT36DescriptorTTLAndConflict(t *testing.T) {
	now := time.Unix(1000, 0)
	idx := newDescriptorIndex(func() time.Time { return now })
	idx.resetForTest()
	idx.observeManifest("h", "r", testMT, manifestBody(`{"digest":"`+testDigestA+`","size":100}`))
	if n, ok := idx.layerBytes("h", "r", testDigestA); !ok || n != 100 {
		t.Fatalf("初始层长应为 100: %d %v", n, ok)
	}
	// 同键冲突：旧值删除，新值不写入 → 未知。
	idx.observeManifest("h", "r", testMT, manifestBody(`{"digest":"`+testDigestA+`","size":999}`))
	if _, ok := idx.layerBytes("h", "r", testDigestA); ok {
		t.Fatal("同键冲突应记未知")
	}
	// TTL 过期。
	idx.observeManifest("h", "r", testMT, manifestBody(`{"digest":"`+testDigestA+`","size":100}`))
	now = now.Add(descriptorTTL + time.Second)
	if _, ok := idx.layerBytes("h", "r", testDigestA); ok {
		t.Fatal("TTL 过期应记未知")
	}
	// LRU 上限：插满 4097 个不同键后最旧键被淘汰。
	now = time.Unix(2000, 0)
	idx.resetForTest()
	for i := 0; i <= descriptorMaxItems; i++ {
		d := "sha256:" + fmt.Sprintf("%064x", i+1)
		idx.observeManifest("h", "r", testMT, manifestBody(`{"digest":"`+d+`","size":1}`))
	}
	if _, ok := idx.layerBytes("h", "r", "sha256:"+fmt.Sprintf("%064x", 1)); ok {
		t.Fatal("LRU 淘汰后最旧键应未知")
	}
}

// ② 生产链路写入证明：noteSpeed 按 D-2 口径写 (bytes, elapsed_ns) 原值，
// 源代次/配置代次/并发档任一不符时 comparable=0。
func TestT37ProductionSpeedSampleAndMismatch(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1})
	epoch := s.Epoch()
	g := &Gateway{sched: s}
	cand := &scheduler.Candidate{ID: 424242, Gen: 5}
	tgt := &fetchTarget{c: cand}
	kind := "registry:example.test"
	start := time.Now().Add(-10 * time.Second)
	for i := 0; i < 3; i++ {
		g.noteSpeedWithBucket(tgt, kind, 20<<20, start, 0, 2)
	}
	v, ok, r := scheduler.SpeedComparable(424242, 5, kind, epoch, 2)
	if !ok || v <= 0 {
		t.Fatalf("生产链路应写入可比样本: v=%v ok=%v reason=%s", v, ok, r)
	}
	if _, ok2, _ := scheduler.SpeedComparable(424242, 6, kind, epoch, 2); ok2 {
		t.Fatal("源代次不符必须 comparable=0")
	}
	if _, ok3, _ := scheduler.SpeedComparable(424242, 5, kind, epoch+1, 2); ok3 {
		t.Fatal("配置代次不符必须 comparable=0")
	}
	if _, ok4, _ := scheduler.SpeedComparable(424242, 5, kind, epoch, 3); ok4 {
		t.Fatal("并发档不符必须 comparable=0")
	}
}

// ③ D-4 判定接准入：evaluated && !trigger 时前两个候选非阻塞立即降级；
// 判据未完整评估时仍按共享截止等待，预算不重开、截止不重置。
func TestT25AdmissionNoExtraWaitAndBudgetNotReset(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1, Admission: "wait_then_fallback", WaitTimeout: 2 * time.Second,
	})
	g := &Gateway{sched: s}
	ctx := context.Background()
	// 源 1 占满：dispatch 上限 1 ⇒ held=1 即满载。
	l, err := s.AcquireLease(ctx, 1, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("夹具占满失败: %v", err)
	}
	defer l.Release(l.Token())
	full := fetchTarget{c: &scheduler.Candidate{ID: 1}}

	// 已完整评估且不触发：index 0/1 走非阻塞，立即返回。
	t0 := time.Now()
	l1, e1 := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, time.Time{}, 0, false, true)
	fast := time.Since(t0)
	if l1 != nil || e1 != nil || fast > 25*time.Millisecond {
		t.Fatalf("已评估不等待应非阻塞立即降级: l=%v err=%v elapsed=%v", l1, e1, fast)
	}

	// 判据未完整评估：同一满载源按共享截止等待，不立即降级，也不重开预算。
	deadline := time.Now().Add(80 * time.Millisecond)
	t1 := time.Now()
	l2, _ := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, deadline, 0, false, false)
	slow := time.Since(t1)
	if l2 != nil || slow < 40*time.Millisecond {
		t.Fatalf("未完整评估应按共享截止等待且预算不重开: elapsed=%v", slow)
	}
	// 第三个候选即便已评估也不走非阻塞（无空闲后备时走原等待链）。
	t2 := time.Now()
	_, _ = g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, time.Now().Add(60*time.Millisecond), 2, false, true)
	if time.Since(t2) < 30*time.Millisecond {
		t.Fatal("第三候选应走原等待链，不得当空闲后备处理")
	}
}

// T04/T13/T15/T40 等 G5/G6 项：本单元不具备真实多源 socket 时间线、
// digest-range 缓存读回与坏内容不发布链路、整镜像墙钟条件，登记条件跳过；
// SKIP 不计 PASS，须在 G5/G6 与 B/C 集成门真实补齐并计 PASS。
func TestTG5G6DeferredItems(t *testing.T) {
	t.Skip("T04(四模式上游到达序)/T13(逐路径字节对账)/T15(坏内容不发布)/T40(多摘要瀑布墙钟)：需 G5 真实 socket 时间线与 G6 整镜像采样，B 单元只登记不冒充 PASS")
}
