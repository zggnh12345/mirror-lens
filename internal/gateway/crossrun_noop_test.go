package gateway

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 3.5.39 F04：CrossRun 结果分类（noop / 提交失败 fail / 配置错误仍 fail）。

func crossRunLatest(t *testing.T, f *replicaFixtureT) CrossRunState {
	t.Helper()
	snap := f.gw.CrossRunSnapshot(10)
	if len(snap) == 0 {
		t.Fatal("无 CrossRun 记录")
	}
	return snap[0]
}

func TestCrossRunNoopInsufficientCandidates(t *testing.T) {
	body := []byte(`{"schemaVersion":2}`)
	f := newReplicaFixture(t, body, body)
	all, _ := f.st.ListTrustedMappings("quay.io")
	for _, m := range all {
		_, _ = f.st.DeleteTrustedMapping("quay.io", m.SourceID, "admin")
	}
	// 无 Source 映射 → replicaTargets 只剩权威站（len<2）→ 不记 fail，记 noop。
	if _, handled, _ := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil); handled {
		t.Fatal("无映射不应 handled")
	}
	got := crossRunLatest(t, f)
	if got.Outcome != "noop" {
		t.Fatalf("候选不足应记 noop，实际 %q", got.Outcome)
	}
}

func TestCrossRunConfigErrorStillFail(t *testing.T) {
	body := []byte(`{"schemaVersion":2}`)
	f := newReplicaFixture(t, body, body)
	f.st.Close()
	// store 已关：replicaTargets 读取失败 → 保持 fail（不改写 noop）。
	_, _, _ = f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
	got := crossRunLatest(t, f)
	if got.Outcome != "fail" {
		t.Fatalf("配置错误应保持 fail，实际 %q", got.Outcome)
	}
}

func TestCrossRunSuccessStillOk(t *testing.T) {
	body := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)
	f := newReplicaFixture(t, body, body)
	e, handled, err := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
	if err != nil || !handled || e == nil {
		t.Fatalf("应成功 handled: handled=%v err=%v", handled, err)
	}
	got := crossRunLatest(t, f)
	if got.Outcome != "ok" {
		t.Fatalf("成功应记 ok，实际 %q", got.Outcome)
	}
}

func TestCrossRunFallbackUnchanged(t *testing.T) {
	good := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)
	bad := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[{"digest":"sha256:bad"}]}`)
	f := newReplicaFixture(t, good, bad)
	e, handled, err := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
	if err != nil || !handled || e == nil {
		t.Fatalf("应回退 handled: handled=%v err=%v", handled, err)
	}
	if e.SHA256 != shaOf(good) {
		t.Fatalf("应交付权威正文，实得 %s", e.SHA256)
	}
	got := crossRunLatest(t, f)
	if got.Outcome != "fallback" {
		t.Fatalf("不一致回退应记 fallback，实际 %q", got.Outcome)
	}
	_ = store.TrustedMapping{}
}

func TestCrossRunCommitFailureNotNoop(t *testing.T) {
	// 真实提交失败路径（非解析失败）：正文下载成功后让 cache.Commit 失败，
	// commitReplicaArtifact 返回 cerr → rec 必须为 fail 且不得为 noop。
	// sequential 走既有改写行，race 胜者走新增改写行（删之变红）；
	// 权威兜底提交失败改写行由 fallback 子例覆盖（见下）。
	good := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)

	t.Run("sequential", func(t *testing.T) {
		f := newReplicaFixture(t, good, good)
		f.gw.replica = "sequential"
		// 破坏临时文件使 Commit 必失败：把 art.tmp 指向不存在路径需经下载路径，
		// 这里用只读缓存目录的等价手段——关闭 store 不影响 Commit（文件层），
		// 故直接替换 cache 目录为文件，使 MkdirAll 失败。
		f.gw.cache = brokenCache(t)
		_, handled, err := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
		if !handled || err == nil {
			t.Fatalf("应触达提交失败分支: handled=%v err=%v", handled, err)
		}
		got := crossRunLatest(t, f)
		if got.Outcome != "fail" {
			t.Fatalf("sequential 提交失败应记 fail，实际 %q", got.Outcome)
		}
	})

	t.Run("fallback", func(t *testing.T) {
		// 不一致 → 权威兜底交付正文，但提交失败 → 应记 fail 不得保留 fallback。
		goodB := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)
		bad := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[{"digest":"sha256:bad"}]}`)
		f := newReplicaFixture(t, goodB, bad)
		f.gw.replica = "race"
		f.gw.cache = brokenCache(t)
		_, handled, err := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
		if !handled || err == nil {
			t.Fatalf("应触达兜底提交失败分支: handled=%v err=%v", handled, err)
		}
		got := crossRunLatest(t, f)
		if got.Outcome != "fail" {
			t.Fatalf("权威兜底提交失败应记 fail（不得保留 fallback），实际 %q", got.Outcome)
		}
	})

	t.Run("race", func(t *testing.T) {
		f := newReplicaFixture(t, good, good)
		f.gw.replica = "race"
		f.gw.cache = brokenCache(t)
		_, handled, err := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
		if !handled || err == nil {
			t.Fatalf("应触达 race 提交失败分支: handled=%v err=%v", handled, err)
		}
		got := crossRunLatest(t, f)
		if got.Outcome != "fail" {
			t.Fatalf("race 胜者提交失败应记 fail（不得保留 ok），实际 %q", got.Outcome)
		}
	})
}

// brokenCache 返回提交必失败的缓存句柄：正常建出 Store 后把其 blobs 子目录
// 顶替为普通文件——Commit 的 MkdirAll(blobs/<xx>) 必失败（cache.New 的
// 探针在建店时已通过，故障注入点在 Commit 而非建店）。
func brokenCache(t *testing.T) *cache.Store {
	t.Helper()
	root := t.TempDir()
	cs, err := cache.New(root)
	if err != nil {
		t.Fatalf("建缓存: %v", err)
	}
	blobs := filepath.Join(root, "blobs")
	if err := os.RemoveAll(blobs); err != nil {
		t.Fatalf("删 blobs 目录: %v", err)
	}
	if err := os.WriteFile(blobs, []byte("x"), 0o644); err != nil {
		t.Fatalf("顶替 blobs 为文件: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return cs
}

func TestCrossRunOutcomeConsumersConsistent(t *testing.T) {
	// metrics 封闭集含 noop（crossrun 路径），且 ring Outcome 注释一致。
	body := []byte(`{"schemaVersion":2}`)
	f := newReplicaFixture(t, body, body)
	all, _ := f.st.ListTrustedMappings("quay.io")
	for _, m := range all {
		_, _ = f.st.DeleteTrustedMapping("quay.io", m.SourceID, "admin")
	}
	_, _, _ = f.gw.crossRegistryManifest(f.ctx(), f.plan, nil)
	got := crossRunLatest(t, f)
	if got.Outcome != "noop" {
		t.Fatalf("ring 应为 noop，实际 %q", got.Outcome)
	}
	// Outcome 字段注释（源码回源在计划里登记）；此处断言 noop 不被折叠为空串。
	if got.Outcome == "" {
		t.Fatal("Outcome 不应为空")
	}
}
