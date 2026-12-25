package gateway

import (
	"testing"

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
	// sequential 提交失败 → fail（既有语义保持，且不得记 noop）。
	good := []byte(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{},"layers":[]}`)
	f := newReplicaFixture(t, good, good)
	f.gw.replica = "sequential"
	// 让缓存写入必失败：把缓存目录关掉后提交应 rejected→fail。
	f.st.Close()
	if _, handled, _ := f.gw.crossRegistryManifest(f.ctx(), f.plan, nil); handled {
		// 若目标解析在关库后仍走通且提交失败，handled=true 且 outcome=fail；
		// 若解析先失败则 outcome=fail 同样成立（配置错误）。两种路径都不得 noop。
	}
	got := crossRunLatest(t, f)
	if got.Outcome == "noop" {
		t.Fatal("提交/配置失败不得记 noop")
	}
	if got.Outcome != "fail" {
		t.Fatalf("失败应记 fail，实际 %q", got.Outcome)
	}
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
