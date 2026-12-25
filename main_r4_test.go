package main

import (
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/version"
)

func TestR4ProductionVersion(t *testing.T) {
	if version.Version != "3.5.39" {
		t.Fatalf("version=%q, want 3.5.39", version.Version)
	}
}
