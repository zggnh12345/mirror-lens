package version

import (
	"strings"
	"testing"
)

// 候选必须标识目标版本，而不是其基线。
func TestReleaseTarget3533(t *testing.T) {
	if Version != "3.5.34" {
		t.Fatalf("candidate version=%q, want 3.5.34", Version)
	}
	if !strings.HasPrefix(Info(), "mirror-lens 3.5.34 ") {
		t.Fatalf("runtime identity=%q", Info())
	}
}

// 负例：基线版本标签不得残留。它只断言“不是旧值”，不削弱上面的正例。
func TestReleaseTargetRejectsBaseline3530(t *testing.T) {
	if Version == "3.5.30" {
		t.Fatal("版本仍是基线 3.5.30，未完成目标版本切换")
	}
	if strings.Contains(Info(), "3.5.30") {
		t.Fatalf("runtime identity=%q 仍含基线版本 3.5.30", Info())
	}
}
