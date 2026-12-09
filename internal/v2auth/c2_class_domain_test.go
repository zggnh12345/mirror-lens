package v2auth

import (
	"context"
	"fmt"
	"testing"
)

// TestC2RedirectClassDomain is the C2-compatible replacement for the dropped
// C1 exhaustive class/stage domain test. C1 treated disabled/retired and
// policy-less official/candidate redirect states as valid; the stricter C2
// Validate() rejects them, so the fixtures cannot be imported verbatim.
// Sweep the full 0..255 class domain on both stages, constructing the
// companion fields each recognized class requires, and assert that
// Validate() and the WithRedirectHopState panic boundary agree exactly with
// that acceptance set.
func TestC2RedirectClassDomain(t *testing.T) {
	for _, stage := range []RedirectStage{RedirectStageInitial, RedirectStageRedirect} {
		stage := stage
		t.Run(stage.String(), func(t *testing.T) {
			for n := 0; n <= 255; n++ {
				n := n
				t.Run(fmt.Sprintf("class_%d", n), func(t *testing.T) {
					state, wantValid := classDomainFixture(stage, RedirectTargetClass(n))
					if got := state.Validate() == nil; got != wantValid {
						t.Fatalf("Validate() accepted=%v want=%v for %+v", got, wantValid, state)
					}
					expectHopPanic(t, !wantValid, func() {
						WithRedirectHopState(context.Background(), state)
					})
				})
			}
		})
	}
}

func classDomainFixture(stage RedirectStage, class RedirectTargetClass) (RedirectHopState, bool) {
	switch stage {
	case RedirectStageInitial:
		return NewRedirectHopState(stage, 0, class), class == RedirectTargetUnknown
	case RedirectStageRedirect:
		base := NewRedirectHopState(stage, 1, class)
		switch class {
		case RedirectTargetOfficial, RedirectTargetCandidate:
			return base.
				WithPolicy(PolicySnapshot{SourceID: 1, LogicalHost: "docker.io"}).
				WithSnapshot(PolicySnapshot{SourceID: 2, LogicalHost: "candidate.example"}), true
		case RedirectTargetCDN, RedirectTargetExternal:
			return base.WithNoReauth().WithCleared().WithBasis(RedirectBasisCDNAllowlist), true
		default:
			return base, false
		}
	}
	panic("unreachable redirect stage")
}

func expectHopPanic(t *testing.T, want bool, f func()) {
	t.Helper()
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		f()
	}()
	if panicked != want {
		t.Fatalf("WithRedirectHopState panic=%v want=%v", panicked, want)
	}
}
