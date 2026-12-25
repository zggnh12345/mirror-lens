package metrics

import (
	"strings"
	"testing"
)

// 3.5.39 F07：候选源数量维度（mode/kind）与旧指标兼容。

func TestCandidateCountModeLabel(t *testing.T) {
	Enable()
	defer Disable()
	SourceCandidatesByMode("docker", "normal", 3)
	SourceCandidatesByMode("docker", "parallel", 5)
	out := string(Get().render())
	if !strings.Contains(out, `source_candidate_count_by_mode_count{kind="docker",mode="normal"} 1`) {
		t.Fatalf("normal 维度缺失:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
	if !strings.Contains(out, `source_candidate_count_by_mode_count{kind="docker",mode="parallel"} 1`) {
		t.Fatalf("parallel 维度缺失:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
}

func TestCandidateCountKindLabel(t *testing.T) {
	Enable()
	defer Disable()
	SourceCandidatesByMode("registry:registry.k8s.io", "normal", 2)
	SourceCandidatesByMode("ghcr", "normal", 2)
	out := string(Get().render())
	if !strings.Contains(out, `kind="registry"`) {
		t.Fatalf("registry:<host> 应归一为 registry:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
	if strings.Contains(out, `kind="registry:registry.k8s.io"`) {
		t.Fatal("新指标 kind 不得含 host")
	}
	// kind 值中不得出现 ':'（T39-14 同口径）。
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "source_candidate_count_by_mode") && strings.Contains(line, `kind="`) {
			i := strings.Index(line, `kind="`)
			rest := line[i+6:]
			j := strings.Index(rest, `"`)
			if j >= 0 && strings.Contains(rest[:j], ":") {
				t.Fatalf("kind 标签含冒号: %s", line)
			}
		}
	}
}

func TestCandidateCountUnknownModeOther(t *testing.T) {
	Enable()
	defer Disable()
	SourceCandidatesByMode("docker", "stream", 1) // Hint.Mode 值不得进入 F07 标签
	SourceCandidatesByMode("docker", "", 1)
	out := string(Get().render())
	if !strings.Contains(out, `source_candidate_count_by_mode_count{kind="docker",mode="other"} 2`) {
		t.Fatalf("未知 mode 应折叠 other:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
	if strings.Contains(out, `mode="stream"`) {
		t.Fatal("Hint.Mode 值 stream 不得进入 F07 mode 标签")
	}
}

func TestCandidateCountBoundedCardinality(t *testing.T) {
	Enable()
	defer Disable()
	for _, k := range []string{"docker", "ghcr", "github", "git", "raw", "registry", "registry:x.io", "weird-host.example", ""} {
		SourceCandidatesByMode(k, "normal", 1)
	}
	for _, m := range []string{"normal", "parallel", "other", "bogus", "stream", "head", ""} {
		SourceCandidatesByMode("docker", m, 1)
	}
	// 序列数上界：kind 折叠后 ≤7 类、mode ≤3 类 → ≤21 组合 + 每组合直方图行（固定桶数）。
	// 直接计数带 kind=/mode= 的 bucket_count 行数量级：不得随输入 Host 膨胀。
	out := string(Get().render())
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "source_candidate_count_by_mode_bucket") {
			n++
		}
	}
	// 每组合 8 桶（7 桶 + Inf）之外的 _sum/_count 不计；组合数 ≤ 21 → ≤168 行。
	if n > 21*8 {
		t.Fatalf("基数膨胀：bucket 行 %d", n)
	}
}

func TestCandidateCountHistogramConsistent(t *testing.T) {
	Enable()
	defer Disable()
	SourceCandidatesByMode("docker", "normal", 0)
	SourceCandidatesByMode("docker", "normal", 3)
	SourceCandidatesByMode("docker", "normal", 30)
	out := string(Get().render())
	if !strings.Contains(out, `source_candidate_count_by_mode_bucket{kind="docker",mode="normal",le="+Inf"} 3`) {
		t.Fatalf("+Inf 应等于样本数:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
	if !strings.Contains(out, `source_candidate_count_by_mode_count{kind="docker",mode="normal"} 3`) {
		t.Fatalf("_count 应为 3:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
	if !strings.Contains(out, `source_candidate_count_by_mode_sum{kind="docker",mode="normal"} 33`) {
		t.Fatalf("_sum 应为 33:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
}

func TestCandidateCountLegacyCompat(t *testing.T) {
	Enable()
	defer Disable()
	SourceCandidates(3)
	SourceCandidatesByMode("docker", "normal", 3)
	out := string(Get().render())
	// 旧指标不变：无标签 histogram。
	if !strings.Contains(out, "source_candidate_count_count 1") {
		t.Fatalf("旧 source_candidate_count 应不变:\n%s", onlyLines(out, "source_candidate_count_count"))
	}
	if !strings.Contains(out, `source_candidate_count_by_mode_count{kind="docker",mode="normal"} 1`) {
		t.Fatalf("新指标应并存:\n%s", onlyLines(out, "source_candidate_count_by_mode"))
	}
}
