package store

import "testing"

// TestNormalizeCapFrozenPriority 锁定冻结任务书 F9 L448-456 的内存优先级表 +
// 方案 A（L510/L635）的 wrote 处置语义。表驱动，逐类覆盖 R10 要求的 5 类 skip
// 与 G0「无策略行按 policy_gen=0、快照 0 应写入但仍必须 CapUnknown」边界。
//
// 注意：wrote=true 只表示 guarded UPDATE 五守卫全通过；它并不能推翻优先级表——
// 无策略行（PolicyGen==0）时 UPDATE 会成功写入（COALESCE(policy_gen,0)==快照 0），
// 但优先级 1 仍要求本轮有效能力为 CapUnknown。
func TestNormalizeCapFrozenPriority(t *testing.T) {
	mk := func(host string, enabled bool, policyGen int64, status, recovery string) SourceHost {
		return SourceHost{
			Host:            host,
			Enabled:         enabled,
			PolicyGen:       policyGen,
			EffectiveStatus: status,
			RecoveryState:   recovery,
		}
	}
	const snap = int64(7)
	gens := map[string]int64{"docker.io": snap, "ghcr.io": snap}
	probedYes := CapYes

	cases := []struct {
		name   string
		h      SourceHost
		probed int
		wrote  bool
		gens   map[string]int64
		want   int
	}{
		// 优先级 0：disabled → CapNo（即使探测成功且 wrote=true 也不能变可用）。
		{"p0_disabled_wrote_true", mk("docker.io", false, snap, HostStatusSupported, ""), probedYes, true, gens, RegistryCapNo},
		// 优先级 1：无策略行 PolicyGen==0 → CapUnknown，即使快照 0 匹配、UPDATE 实际写入。
		{"p1_no_policy_wrote_true", mk("docker.io", true, 0, HostStatusSupported, ""), probedYes, true, map[string]int64{"docker.io": 0}, CapUnknown},
		// 优先级 2：PolicyGen>0 且 Mismatch → CapMismatch，探测不得覆盖。
		{"p2_mismatch", mk("docker.io", true, snap, HostStatusMismatch, ""), probedYes, false, gens, RegistryCapMismatch},
		// 优先级 3：PolicyGen>0 且 hard-excluded → CapUnknown。
		{"p3_hard_excluded", mk("docker.io", true, snap, HostStatusSupported, "hard-excluded"), probedYes, false, gens, CapUnknown},
		// guard1：caps 行不存在（Host==""）→ CapUnknown，绝不进 usable。
		{"guard1_missing_row", mk("", true, snap, HostStatusSupported, ""), probedYes, false, gens, CapUnknown},
		// guard5：policy_gen 快照不匹配 → 探测结果不可信 → CapUnknown。
		{"guard5_snapshot_mismatch", mk("docker.io", true, snap, HostStatusSupported, ""), probedYes, false, map[string]int64{"docker.io": 9}, CapUnknown},
		// 优先级 4：其余正常且 wrote=true → 采用探测结果。
		{"p4_normal_wrote_true", mk("docker.io", true, snap, HostStatusSupported, ""), probedYes, true, gens, CapYes},
		// 正常 host 但 wrote=false 且无保护条件（guard1/guard5 之外不应发生）→ 保守 Unknown。
		{"normal_wrote_false", mk("docker.io", true, snap, HostStatusSupported, ""), probedYes, false, gens, CapUnknown},
		// Mismatch 与 hard-excluded 同时存在、有策略 → Mismatch 优先（L469）。
		{"mismatch_beats_hard_excluded", mk("docker.io", true, snap, HostStatusMismatch, "hard-excluded"), probedYes, false, gens, RegistryCapMismatch},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeCap(tc.h, tc.probed, tc.wrote, tc.gens)
			if got != tc.want {
				t.Fatalf("normalizeCap() = %d, want %d (h=%+v wrote=%v)", got, tc.want, tc.h, tc.wrote)
			}
		})
	}
}

// ---- CommitHubProbe 事务级集成测试（基线/守卫/完整性）----

func hubGens(t *testing.T, s *Store, id int64) map[string]int64 {
	t.Helper()
	src, err := s.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	gens := map[string]int64{}
	for _, h := range src.Hosts {
		gens[h.Host] = h.PolicyGen
	}
	return gens
}

func hubCaps(t *testing.T, s *Store, id int64, host string) (last, effective string) {
	t.Helper()
	if err := s.db.QueryRow(`SELECT last_verdict,effective_status FROM source_host_caps WHERE source_id=? AND host=?`, id, host).Scan(&last, &effective); err != nil {
		t.Fatalf("caps %s: %v", host, err)
	}
	return
}

func hubStatus(t *testing.T, s *Store, id int64) string {
	t.Helper()
	var v string
	if err := s.db.QueryRow(`SELECT status FROM sources WHERE id=?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// 正常路径：valid 快照 + 成功探测 → caps 写 Supported，status 由 pending → usable。
func TestCommitHubProbeHappyPath(t *testing.T) {
	s, _ := openTestStore(t)
	id := addSourceAt(t, s, "quay.io", true, CapUnknown)
	src, err := s.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	gens := hubGens(t, s, id)
	out, err := s.CommitHubProbe(HubCommit{
		SourceID:        id,
		BaseURLSnapshot: src.BaseURL,
		Tier:            2,
		Gens:            gens,
		Results: map[string]HubProbeResult{
			"docker": {OK: true, Verdict: hubVerdictYes, HTTPCode: 200},
		},
	})
	if err != nil {
		t.Fatalf("CommitHubProbe: %v", err)
	}
	if !out.Committed || out.Reason != "ok" {
		t.Fatalf("want committed/ok, got %+v", out)
	}
	if out.Status != "usable" {
		t.Fatalf("want usable, got %q", out.Status)
	}
	last, eff := hubCaps(t, s, id, "docker.io")
	if last != HostVerdictSupported || eff != HostStatusSupported {
		t.Fatalf("docker caps = %s/%s, want Supported/Supported", last, eff)
	}
	if got := hubStatus(t, s, id); got != "usable" {
		t.Fatalf("db status = %q, want usable", got)
	}
}

// BaseURL 快照守卫：探测期间地址变了 → 整笔拒绝，零写入。
func TestCommitHubProbeBaseURLChanged(t *testing.T) {
	s, _ := openTestStore(t)
	id := addSourceAt(t, s, "quay.io", true, CapUnknown)
	src, _ := s.GetSource(id)
	if _, err := s.db.Exec(`UPDATE sources SET base_url='https://changed.example' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	gens := hubGens(t, s, id)
	out, err := s.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: src.BaseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{"docker": {OK: true, Verdict: hubVerdictYes}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Committed || out.Reason != "base_url_changed" {
		t.Fatalf("want rejected base_url_changed, got %+v", out)
	}
	last, eff := hubCaps(t, s, id, "docker.io")
	if last == HostVerdictSupported || eff == HostStatusSupported {
		t.Fatalf("rejected commit must not write caps, got %s/%s", last, eff)
	}
	if got := hubStatus(t, s, id); got != "usable" {
		t.Fatalf("rejected commit must not flip status, got %q", got)
	}
}

// Tampered 冻结优先级：docker 篡改 + 其他协议成功 → 仍 blocked。
func TestCommitHubProbeTamperedBeatsSuccess(t *testing.T) {
	s, _ := openTestStore(t)
	id := addSourceAt(t, s, "quay.io", true, CapUnknown)
	src, _ := s.GetSource(id)
	gens := hubGens(t, s, id)
	out, err := s.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: src.BaseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{
			"docker": {OK: true, Verdict: hubVerdictYes, Tampered: true},
			"ghcr":   {OK: true, Verdict: hubVerdictYes},
			"github": {OK: true, Verdict: hubVerdictYes},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Committed || out.Status != "blocked" {
		t.Fatalf("tampered must → blocked, got %+v", out)
	}
}

// 无策略行（快照 0）：即使探测成功，也不能把 status 推到 usable（聚合不得跑在持久化能力前）。
func TestCommitHubProbeNoPolicyNotUsable(t *testing.T) {
	s, _ := openTestStore(t)
	id := addSourceAt(t, s, "quay.io", true, CapUnknown)
	src, _ := s.GetSource(id)
	if _, err := s.db.Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='docker.io'`, id); err != nil {
		t.Fatal(err)
	}
	gens := map[string]int64{"docker.io": 0, "ghcr.io": hubGens(t, s, id)["ghcr.io"]}
	out, err := s.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: src.BaseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{"docker": {OK: true, Verdict: hubVerdictYes}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Committed {
		t.Fatalf("want committed, got %+v", out)
	}
	if out.Status == "usable" {
		t.Fatalf("no-policy host must not make source usable, got %q", out.Status)
	}
}
