package gateway

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

type LocalEgressError struct {
	Kind  string
	Cause error
}

func (e *LocalEgressError) Error() string { return fmt.Sprintf("local egress %s: %v", e.Kind, e.Cause) }
func (e *LocalEgressError) Unwrap() error { return e.Cause }

func localAuthorization(cause string) error {
	return &LocalEgressError{Kind: "authorization_error", Cause: errors.New(cause)}
}

func IsLocalEgressError(err error) bool {
	var local *LocalEgressError
	return errors.As(err, &local)
}

func IsNeutralEgressError(err error) bool {
	return IsLocalEgressError(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// forceStageOther 复制 hints 并写死 Stage=other（3.5.39 F05 本地出站强制点）。
func forceStageOther(hints []scheduler.Hint) []scheduler.Hint {
	out := make([]scheduler.Hint, len(hints))
	copy(out, hints)
	if len(out) > 0 {
		out[0].Stage = "other"
	}
	return out
}

func (g *Gateway) reportSourceError(kind string, t fetchTarget, err error, d time.Duration, hints ...scheduler.Hint) {
	if IsLocalEgressError(err) {
		var local *LocalEgressError
		errors.As(err, &local)
		if local.Kind == "connect_control" {
			// :39 单独强制 other（不经 :44 改写点）。
			g.reportSource(kind, t, false, d, forceStageOther(hints)...)
			return
		}
		log.Printf("gateway local egress failure kind=%s source_id=%d (source health neutral)", local.Kind, sourceIDFor(t))
		if g.sched != nil && t.c != nil {
			g.sched.ReportOutcome(kind, *t.c, scheduler.OutcomeLocalEgress, d, forceStageOther(hints)...)
		}
		return
	}
	if IsNeutralEgressError(err) {
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(kind, t.c)
		}
		return
	}
	g.reportSource(kind, t, false, d, hints...)
}
