package store

// P0-3 核心 Store 事务验收测试（阶段 1，新增文件，不修改原有六个测试文件）。
// 直接验证 CommitHubProbe 对独立 TamperedKinds 信号的处理：
//   - 仅 TamperedKinds（Results 为空）即可在核心事务内判 blocked（不得早退）
//   - 白名单：仅 docker/ghcr/github 生效，未知 kind 不封禁
//   - 独立信号不写入普通 health 表
//   - 守卫顺序：archived / enabled=0 / base_url_changed 时独立信号不得覆盖

import (
	"testing"
)

// p03AddUsable 建一个可用的 Hub 源（docker.io 归属），返回 id 与带 Hosts 的快照。
func p03AddUsable(t *testing.T, s *Store) (int64, Source) {
	t.Helper()
	id := addSourceAt(t, s, "quay.io", true, CapUnknown)
	src, err := s.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	return id, *src
}

// TestP03_IndependentTamperedKindsBlocks：Results 为空但 TamperedKinds 非空，
// 仍进入核心事务并判 blocked；且独立信号不写普通 health 表。
func TestP03_IndependentTamperedKindsBlocksNoHealthPollution(t *testing.T) {
	s, _ := openTestStore(t)
	id, src := p03AddUsable(t, s)

	before, err := s.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 0 {
		t.Fatalf("初始 health 应为空，实际 %v", before)
	}

	out, err := s.CommitHubProbe(HubCommit{
		SourceID:        id,
		BaseURLSnapshot: src.BaseURL,
		TamperedKinds:   []string{"docker"}, // 只有独立安全信号，无普通结果
		Tier:            2,
		Gens:            hubGens(t, s, id),
	})
	if err != nil {
		t.Fatalf("CommitHubProbe: %v", err)
	}
	if !out.Committed {
		t.Fatalf("Results 为空但 TamperedKinds 非空必须进入并提交，got %+v", out)
	}
	if out.Status != "blocked" {
		t.Fatalf("有效 Tampered 信号应 blocked，实际 %s", out.Status)
	}

	after, err := s.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 0 {
		t.Fatalf("独立 Tampered 信号不得写普通 health 表，实际 %v", after)
	}
}

// TestP03_TamperedKindsWhitelist：未知 kind 不封禁；三种合法 kind 都封禁。
func TestP03_TamperedKindsWhitelist(t *testing.T) {
	// 纯函数白名单检查（不依赖 DB）
	cases := []struct {
		in   string
		want bool
	}{
		{"docker", true}, {"ghcr", true}, {"github", true},
		{"quay", false}, {"DOCKER", false}, {"", false},
	}
	for _, tc := range cases {
		if got := allowedTamperedKind(tc.in); got != tc.want {
			t.Fatalf("allowedTamperedKind(%q)=%v want %v", tc.in, got, tc.want)
		}
	}

	s, _ := openTestStore(t)
	id, src := p03AddUsable(t, s)
	out, err := s.CommitHubProbe(HubCommit{
		SourceID:        id,
		BaseURLSnapshot: src.BaseURL,
		TamperedKinds:   []string{"quay"}, // 白名单外 → 不封禁
		Tier:            2,
		Gens:            hubGens(t, s, id),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Committed || out.Status == "blocked" {
		t.Fatalf("白名单外 kind 不得封禁，got %+v", out)
	}
}

// TestP03_GuardsPrecedeTampered：archived / disabled / base_url_changed 时，
// 独立 Tampered 信号必须被守卫拒绝，不得覆盖这些权威状态。
func TestP03_GuardsPrecedeTampered(t *testing.T) {
	// base_url_changed：快照为旧地址，库内已改新地址 → 拒绝
	t.Run("base_url_changed", func(t *testing.T) {
		s, _ := openTestStore(t)
		id, src := p03AddUsable(t, s)
		if err := s.SetBaseURL(id, "https://new.example"); err != nil {
			t.Fatal(err)
		}
		out, err := s.CommitHubProbe(HubCommit{
			SourceID:        id,
			BaseURLSnapshot: src.BaseURL, // 旧快照
			TamperedKinds:   []string{"docker"},
			Tier:            2,
			Gens:            hubGens(t, s, id),
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Committed || out.Reason != "base_url_changed" {
			t.Fatalf("旧 Endpoint 的 Tampered 必须被 base_url_changed 拒绝，got %+v", out)
		}
		if got := hubStatus(t, s, id); got == "blocked" {
			t.Fatalf("旧 Tampered 不应把新配置封禁，实际 %s", got)
		}
	})

	// archived：归档源的探测结果（含独立安全信号）必须整笔拒绝
	t.Run("archived", func(t *testing.T) {
		s, _ := openTestStore(t)
		id, src := p03AddUsable(t, s)
		if err := s.SetStatusWhy(id, "archived", "test archive"); err != nil {
			t.Fatal(err)
		}
		out, err := s.CommitHubProbe(HubCommit{
			SourceID:        id,
			BaseURLSnapshot: src.BaseURL,
			TamperedKinds:   []string{"docker"},
			Tier:            2,
			Gens:            hubGens(t, s, id),
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Committed || out.Reason != "archived" {
			t.Fatalf("归档源的 Tampered 必须被 archived 拒绝，got %+v", out)
		}
		if got := hubStatus(t, s, id); got != "archived" {
			t.Fatalf("归档状态不得被独立 Tampered 覆盖，实际 %s", got)
		}
	})

	// enabled=0：禁用源的探测结果（含独立安全信号）必须整笔拒绝
	t.Run("source_disabled", func(t *testing.T) {
		s, _ := openTestStore(t)
		id, src := p03AddUsable(t, s)
		off := false
		if err := s.UpdateSource(id, &off, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		out, err := s.CommitHubProbe(HubCommit{
			SourceID:        id,
			BaseURLSnapshot: src.BaseURL,
			TamperedKinds:   []string{"docker"},
			Tier:            2,
			Gens:            hubGens(t, s, id),
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Committed || out.Reason != "source_disabled" {
			t.Fatalf("禁用源的 Tampered 必须被 source_disabled 拒绝，got %+v", out)
		}
	})
}

// TestP03_WhitelistDedup：normalizeTamperedKinds 去重并过滤。
func TestP03_WhitelistDedup(t *testing.T) {
	got := normalizeTamperedKinds([]string{"docker", "ghcr", "docker", "quay", "github"})
	want := []string{"docker", "ghcr", "github"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
