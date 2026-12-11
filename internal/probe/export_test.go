package probe

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
)

// A failed real dial is evidence of an attempted candidate, not evidence of a
// functioning transparent FakeIP network. Real-network success remains G5 E3.
func assertFakeIPDialFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil || errors.Is(err, safehttp.ErrBlocked) {
		t.Fatalf("expected allowed candidate's TCP failure, got %v", err)
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" && op.Addr != nil {
		host, _, splitErr := net.SplitHostPort(op.Addr.String())
		if splitErr != nil || host != "198.18.0.1" {
			t.Fatalf("lost original DNS candidate: %v", err)
		}
		return
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected numeric candidate dial or bounded timeout, got %T %v", err, err)
	}
}
