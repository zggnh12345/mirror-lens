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

// ③ D-4/D-5 判定接准入：未触发等待（含 evaluated && !trigger 与退化未评估）时
// 前两个候选非阻塞立即降级；D-4 触发等待时按共享截止等待，预算不重开、截止不重置。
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

	// 已完整评估且不触发：index 0/1 走非阻塞，立即返回（无后备也直接降级）。
	t0 := time.Now()
	l1, e1 := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, time.Time{}, 0, false, true, false)
	fast := time.Since(t0)
	if l1 != nil || e1 != nil || fast > 25*time.Millisecond {
		t.Fatalf("已评估不等待应非阻塞立即降级: l=%v err=%v elapsed=%v", l1, e1, fast)
	}

	// 判据退化（未完整评估）且无空闲后备：保持原准入有限等待语义（T44 同源争用），
	// 按共享截止阻塞而非立即放弃。
	deadline := time.Now().Add(80 * time.Millisecond)
	t1 := time.Now()
	l2, e2 := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, deadline, 0, false, false, false)
	degraded := time.Since(t1)
	if l2 != nil || e2 == nil || degraded < 40*time.Millisecond {
		t.Fatalf("退化且无空闲后备应按共享截止等待至超时: l=%v err=%v elapsed=%v", l2, e2, degraded)
	}

	// D-5 有空闲后备立即降级：退化时首选满载、后面有可派发的后备源 →
	// 前两个候选非阻塞，不得空等首选（否则长首字节慢源把最早首字节推迟整段预算）。
	deadline2 := time.Now().Add(80 * time.Millisecond)
	t2 := time.Now()
	l4, e4 := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, deadline2, 0, false, false, true)
	if l4 != nil || e4 != nil || time.Since(t2) > 25*time.Millisecond {
		t.Fatalf("退化且有闲后备应非阻塞立即降级: l=%v err=%v elapsed=%v", l4, e4, time.Since(t2))
	}

	// D-4 触发等待：仍按共享截止阻塞，不重开预算。
	t3 := time.Now()
	l3, _ := g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, deadline2, 0, true, true, true)
	if l3 != nil || time.Since(t3) < 40*time.Millisecond {
		t.Fatalf("D-4 触发等待应按共享截止阻塞: l=%v elapsed=%v", l3, time.Since(t3))
	}

	// 第三个候选即便未触发也不走非阻塞（无空闲后备时走原等待链）。
	t4 := time.Now()
	_, _ = g.leaseForWaitDecision(ctx, full, scheduler.KindNormal, time.Now().Add(60*time.Millisecond), 2, false, false, false)
	if time.Since(t4) < 30*time.Millisecond {
		t.Fatal("第三候选应走原等待链，不得当空闲后备处理")
	}
}

// TestD5DegradedNoExtraWaitImmediateFallback：D-5「无合格数据不额外等待」的
// 具名回归。退化（未评估/缺值）时首选满载且后备空闲必须立即降级，不得等满
// 共享预算后再回退；否则首选释放时间超出预算的场景（如长首字节慢源）最早
// 首字节被无收益地推迟一整个预算，构成首字节性能回退。
func TestD5DegradedNoExtraWaitImmediateFallback(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1, Admission: "wait_then_fallback", WaitTimeout: 160 * time.Millisecond,
	})
	g := &Gateway{sched: s}
	ctx := context.Background()
	held, err := s.AcquireLease(ctx, 1, scheduler.KindNormal)
	if err != nil || held == nil {
		t.Fatalf("夹具占满首选失败: %v", err)
	}
	defer held.Release(held.Token())
	preferred := fetchTarget{c: &scheduler.Candidate{ID: 1}}
	backup := fetchTarget{c: &scheduler.Candidate{ID: 2}}
	deadline := time.Now().Add(160 * time.Millisecond)

	start := time.Now()
	if l, e := g.leaseForWaitDecision(ctx, preferred, scheduler.KindNormal, deadline, 0, false, false, true); l != nil || e != nil {
		t.Fatalf("退化时首选满载必须非阻塞失败: l=%v err=%v", l, e)
	}
	if d := time.Since(start); d > 25*time.Millisecond {
		t.Fatalf("退化且有空闲后备时不得空等首选预算: elapsed=%v", d)
	}
	lb, eb := g.leaseForWaitDecision(ctx, backup, scheduler.KindNormal, deadline, 1, false, false, false)
	if lb == nil || eb != nil {
		t.Fatalf("空闲后备应立即获位: l=%v err=%v", lb, eb)
	}
	lb.Release(lb.Token())
}

// T04/T13/T15/T40 等 G5/G6 项：本单元不具备真实多源 socket 时间线、
// digest-range 缓存读回与坏内容不发布链路、整镜像墙钟条件，登记条件跳过；
// SKIP 不计 PASS，须在 G5/G6 与 B/C 集成门真实补齐并计 PASS。
func TestTG5G6DeferredItems(t *testing.T) {
	t.Skip("T04(四模式上游到达序)/T13(逐路径字节对账)/T15(坏内容不发布)/T40(多摘要瀑布墙钟)：需 G5 真实 socket 时间线与 G6 整镜像采样，B 单元只登记不冒充 PASS")
}
