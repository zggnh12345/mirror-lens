package version

import (
	"strings"
	"testing"
)

// The candidate must identify the target release, not its previous baseline.
func TestReleaseTarget3528(t *testing.T) {
	if Version != "3.5.28" {
		t.Fatalf("candidate version=%q, want 3.5.28", Version)
	}
	if !strings.HasPrefix(Info(), "mirror-lens 3.5.28 ") {
		t.Fatalf("runtime identity=%q", Info())
	}
}
