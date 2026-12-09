package v2auth

import (
	"context"
	"reflect"
	"testing"
)

func TestRedirectHopStatePolicyGetterIsolation(t *testing.T) {
	for _, roundtrip := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "context"}[roundtrip], func(t *testing.T) {
			policyWant := []string{"https://quay.io/token", "https://auth.example/token"}
			// Distinct snapshot values make a Policy()/Snapshot() swap visible;
			// identical values would let such a swap pass unnoticed.
			snapshotWant := []string{"https://snapshot.example/token"}
			policyInput := PolicySnapshot{Realms: append([]string(nil), policyWant...)}
			snapshotInput := PolicySnapshot{Realms: append([]string(nil), snapshotWant...)}
			state := NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown).WithPolicy(policyInput).WithSnapshot(snapshotInput)
			ctx := WithRedirectHopState(context.Background(), state)
			read := func() (PolicySnapshot, bool) {
				if roundtrip {
					s, ok := RedirectHopStateFromContext(ctx)
					if !ok {
						t.Fatal("missing context state")
					}
					return s.Policy()
				}
				return state.Policy()
			}
			policyInput.Realms[0] = "policy input mutation"
			snapshotInput.Realms[0] = "snapshot input mutation"
			first, ok := read()
			if !ok || !reflect.DeepEqual(first.Realms, policyWant) {
				t.Fatalf("input contaminated policy: %+v, ok=%v", first, ok)
			}
			first.Realms[0] = "getter mutation"
			second, ok := read()
			if !ok || !reflect.DeepEqual(second.Realms, policyWant) {
				t.Fatalf("getter contaminated policy: %+v, ok=%v", second, ok)
			}
		})
	}
}

func TestRedirectHopStateSnapshotGetterIsolation(t *testing.T) {
	for _, roundtrip := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "context"}[roundtrip], func(t *testing.T) {
			policyWant := []string{"https://quay.io/token", "https://auth.example/token"}
			snapshotWant := []string{"https://snapshot.example/token"}
			policyInput := PolicySnapshot{Realms: append([]string(nil), policyWant...)}
			snapshotInput := PolicySnapshot{Realms: append([]string(nil), snapshotWant...)}
			state := NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown).WithPolicy(policyInput).WithSnapshot(snapshotInput)
			ctx := WithRedirectHopState(context.Background(), state)
			read := func() (PolicySnapshot, bool) {
				if roundtrip {
					s, ok := RedirectHopStateFromContext(ctx)
					if !ok {
						t.Fatal("missing context state")
					}
					return s.Snapshot()
				}
				return state.Snapshot()
			}
			policyInput.Realms[0] = "policy input mutation"
			snapshotInput.Realms[0] = "snapshot input mutation"
			first, ok := read()
			if !ok || !reflect.DeepEqual(first.Realms, snapshotWant) {
				t.Fatalf("input contaminated snapshot: %+v, ok=%v", first, ok)
			}
			first.Realms[0] = "getter mutation"
			second, ok := read()
			if !ok || !reflect.DeepEqual(second.Realms, snapshotWant) {
				t.Fatalf("getter contaminated snapshot: %+v, ok=%v", second, ok)
			}
		})
	}
}

// These boundaries preserve existing C1 bool semantics, not a new bug fix.

func TestInitialOfficialSnapshotGetterIsolation(t *testing.T) {
	want := []string{"https://quay.io/token", "https://auth.example/token"}
	input := PolicySnapshot{Realms: append([]string(nil), want...)}
	ctx := WithInitialOfficialSnapshot(context.Background(), input)
	input.Realms[0] = "input mutation"
	first, ok := InitialOfficialSnapshot(ctx)
	if !ok || !reflect.DeepEqual(first.Realms, want) {
		t.Fatalf("input contaminated initial snapshot: %+v, ok=%v", first, ok)
	}
	first.Realms[0] = "getter mutation"
	second, ok := InitialOfficialSnapshot(ctx)
	if !ok || !reflect.DeepEqual(second.Realms, want) {
		t.Fatalf("getter contaminated initial snapshot: %+v, ok=%v", second, ok)
	}
}

// C2-compatible preservation of the C1 empty-snapshot presence semantics.
// The C1 version asserted presence on states that the stricter C2 contract
// rejects (one-sided policy/snapshot, disabled/retired redirect classes), so
// those fixtures cannot be imported verbatim. This keeps the same presence and
// absence assertions on states that are valid under C2: an absent key must
// report ok=false with a zero value, and an explicitly stored empty snapshot
// must report ok=true with a zero value.
func TestC1EmptySnapshotPresenceC2(t *testing.T) {
	if got, ok := InitialOfficialSnapshot(context.Background()); ok || !reflect.DeepEqual(got, PolicySnapshot{}) {
		t.Fatalf("absent initial snapshot: got=%+v ok=%v", got, ok)
	}
	ctx := WithInitialOfficialSnapshot(context.Background(), PolicySnapshot{})
	if got, ok := InitialOfficialSnapshot(ctx); !ok || !reflect.DeepEqual(got, PolicySnapshot{}) {
		t.Fatalf("empty initial snapshot must be present: got=%+v ok=%v", got, ok)
	}

	empty := NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown)
	if err := empty.Validate(); err != nil {
		t.Fatalf("valid initial state rejected: %v", err)
	}
	if p, ok := empty.Policy(); ok || !reflect.DeepEqual(p, PolicySnapshot{}) {
		t.Fatalf("absent policy: got=%+v ok=%v", p, ok)
	}
	if s, ok := empty.Snapshot(); ok || !reflect.DeepEqual(s, PolicySnapshot{}) {
		t.Fatalf("absent snapshot: got=%+v ok=%v", s, ok)
	}

	set := empty.WithPolicy(PolicySnapshot{}).WithSnapshot(PolicySnapshot{})
	if err := set.Validate(); err != nil {
		t.Fatalf("valid initial state with empty policy/snapshot rejected: %v", err)
	}
	if p, ok := set.Policy(); !ok || !reflect.DeepEqual(p, PolicySnapshot{}) {
		t.Fatalf("empty policy must be present: got=%+v ok=%v", p, ok)
	}
	if s, ok := set.Snapshot(); !ok || !reflect.DeepEqual(s, PolicySnapshot{}) {
		t.Fatalf("empty snapshot must be present: got=%+v ok=%v", s, ok)
	}
}
