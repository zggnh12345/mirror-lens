package v2auth

import (
	"context"
	"reflect"
	"testing"
)

// TestC2RedirectStageDomain restores the illegal-stage coverage dropped with
// the C1 class-domain test: Validate and the WithRedirectHopState panic
// boundary must reject any stage outside {Initial, Redirect}.
func TestC2RedirectStageDomain(t *testing.T) {
	for _, stage := range []RedirectStage{2, 128, 255} {
		stage := stage
		t.Run(stage.String(), func(t *testing.T) {
			st := NewRedirectHopState(stage, 0, RedirectTargetUnknown)
			if err := st.Validate(); err == nil {
				t.Fatalf("illegal stage %d accepted", stage)
			}
			expectHopPanic(t, true, func() {
				WithRedirectHopState(context.Background(), st)
			})
		})
	}
}

// TestC2InitialPolicySnapshotMustBePaired covers the initial-stage negative
// invariant (redirect_state.go:169-171): policy and snapshot must be present
// together or absent together.
func TestC2InitialPolicySnapshotMustBePaired(t *testing.T) {
	pol := PolicySnapshot{SourceID: 1, LogicalHost: "docker.io", Realms: []string{"https://quay.io/token"}}
	cases := map[string]RedirectHopState{
		"policy_only":   NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown).WithPolicy(pol),
		"snapshot_only": NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown).WithSnapshot(pol),
	}
	for name, st := range cases {
		st := st
		t.Run(name, func(t *testing.T) {
			if err := st.Validate(); err == nil {
				t.Fatalf("one-sided initial state accepted: %+v", st)
			}
			expectHopPanic(t, true, func() {
				WithRedirectHopState(context.Background(), st)
			})
		})
	}
}

// TestC2RedirectCompanionInvariants covers redirect-stage negative invariants
// that the positive class-domain sweep does not exercise: official/candidate
// must carry both policy and snapshot, disabled/retired must be rejected even
// with full companions, and a valid redirect official state with explicitly
// empty policy/snapshot must keep presence semantics.
func TestC2RedirectCompanionInvariants(t *testing.T) {
	pol := PolicySnapshot{SourceID: 1, LogicalHost: "docker.io", Realms: []string{"https://quay.io/token"}}
	snp := PolicySnapshot{SourceID: 2, LogicalHost: "candidate.example", Realms: []string{"https://candidate.example/token"}}
	for _, class := range []RedirectTargetClass{RedirectTargetOfficial, RedirectTargetCandidate} {
		class := class
		t.Run(class.String(), func(t *testing.T) {
			bad := map[string]RedirectHopState{
				"neither":          NewRedirectHopState(RedirectStageRedirect, 1, class),
				"policy_only":      NewRedirectHopState(RedirectStageRedirect, 1, class).WithPolicy(pol),
				"snapshot_only":    NewRedirectHopState(RedirectStageRedirect, 1, class).WithSnapshot(snp),
				"official_cleared": NewRedirectHopState(RedirectStageRedirect, 1, class).WithPolicy(pol).WithSnapshot(snp).WithCleared(),
			}
			for name, st := range bad {
				if err := st.Validate(); err == nil {
					t.Fatalf("%s/%s accepted", class, name)
				}
				expectHopPanic(t, true, func() {
					WithRedirectHopState(context.Background(), st)
				})
			}
		})
	}
	for _, class := range []RedirectTargetClass{RedirectTargetDisabled, RedirectTargetRetired} {
		class := class
		t.Run(class.String(), func(t *testing.T) {
			st := NewRedirectHopState(RedirectStageRedirect, 1, class).WithPolicy(pol).WithSnapshot(snp)
			if err := st.Validate(); err == nil {
				t.Fatalf("%s with full companions accepted", class)
			}
			expectHopPanic(t, true, func() {
				WithRedirectHopState(context.Background(), st)
			})
		})
	}

	empty := NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetOfficial).
		WithPolicy(PolicySnapshot{}).
		WithSnapshot(PolicySnapshot{})
	if err := empty.Validate(); err != nil {
		t.Fatalf("valid redirect official double-empty rejected: %v", err)
	}
	if p, ok := empty.Policy(); !ok || !reflect.DeepEqual(p, PolicySnapshot{}) {
		t.Fatalf("empty policy not present: %+v ok=%v", p, ok)
	}
	if s, ok := empty.Snapshot(); !ok || !reflect.DeepEqual(s, PolicySnapshot{}) {
		t.Fatalf("empty snapshot not present: %+v ok=%v", s, ok)
	}
}
