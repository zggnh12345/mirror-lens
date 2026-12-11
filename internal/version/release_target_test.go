package version

import (
	"strings"
	"testing"
)

// The candidate must identify the target release, not its previous baseline.
func TestReleaseTarget3529(t *testing.T) {
	if Version != "3.5.29" {
		t.Fatalf("candidate version=%q, want 3.5.29", Version)
	}
	if !strings.HasPrefix(Info(), "mirror-lens 3.5.29 ") {
		t.Fatalf("runtime identity=%q", Info())
	}
}
