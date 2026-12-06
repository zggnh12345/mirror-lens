package probe

import (
	"context"
	"fmt"
	"net"
	"testing"
)

func TestClassifyErrDNSBeforeTimeout(t *testing.T) {
	dns := &net.DNSError{Err: "i/o timeout", Name: "example.test", IsTimeout: true}
	reason, transport := classifyErr(fmt.Errorf("lookup: %w", dns))
	if reason != ReasonTransportError || transport != TransportDNS {
		t.Fatalf("DNS 超时应归 DNS，得到 %s/%s", reason, transport)
	}
	reason, transport = classifyErr(context.DeadlineExceeded)
	if reason != ReasonTransportError || transport != TransportTimeout {
		t.Fatalf("上下文超时应归 Timeout，得到 %s/%s", reason, transport)
	}
}
