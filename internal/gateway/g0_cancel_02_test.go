package gateway

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// G0-CANCEL-02：凭据已过期（ErrCredentialStale）且 context 已取消时，
// authSnapshot 必须在任何重新解析之前原样返回 context.Canceled，
// 不得把取消吞成凭据过期，也不得调用 resolver。
func TestG0Cancel02AuthSnapshotCanceledBeforeStaleResolve(t *testing.T) {
	pol := &seqPolicy{gens: []int64{1}}
	tr := &registryAuthTransport{
		resolver: pol,
		priv: PrivateAuthOptions{
			Enabled:      true,
			RequireToken: true,
			Hosts:        map[string]bool{"quay.io": true},
			// 凭据 gen=2，策略 gen=1：AuthorizeCredentialWithPolicy 必然返回
			// ErrCredentialStale，从而走到「重解析前先看 ctx」的分支。
			Creds: &fakeCreds{host: "quay.io", view: CredentialView{
				Host: "quay.io", Generation: 2, HasCredential: true,
				Username: "robot", Password: "p", Mode: "basic",
			}},
		},
	}
	policy := v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: "quay.io", CredentialTargetHost: "quay.io",
		Official: true, AllowSameHost: true, Scheme: "https",
		CredGen: 1, CredGenKnown: true,
	}
	id, err := v2auth.NewOfficialIdentity("quay.io", "https://quay.io")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ctx = v2auth.WithIdentity(ctx, id)

	_, _, _, err = tr.authSnapshot(ctx, policy, "quay.io")
	if err == nil {
		t.Fatal("已取消的 context 必须返回错误，不能静默成功")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("必须原样返回 context.Canceled，实际 %v", err)
	}
	if errors.Is(err, v2auth.ErrCredentialStale) {
		t.Fatalf("取消不得被包装成凭据过期: %v", err)
	}
	if got := atomic.LoadInt32(&pol.calls); got != 0 {
		t.Fatalf("取消后不得调用 resolver，实际 %d 次", got)
	}
}

// TP-01（gateway 侧）：pin_host 为空时即使 pin_state/IP 看起来可用，
// pinUsable 也必须 fail closed 返回 errRelayUnpinned，禁止按未钉住地址放行。
// 该断言必须同包调用未导出的 pinUsable，故与 G0-CANCEL-02 放在唯一允许
// 新建的 gateway 测试文件中。
func TestPinUsableRejectsEmptyPinHost(t *testing.T) {
	g := &Gateway{}
	pinned, err := g.pinUsable(TrustedRelay{
		PinState: "confirmed",
		PinHost:  "",
		PinIPv4:  "1.1.1.1",
	})
	if pinned {
		t.Fatalf("空 pin_host 不得判定为已钉住: %+v", TrustedRelay{PinState: "confirmed", PinIPv4: "1.1.1.1"})
	}
	if !errors.Is(err, errRelayUnpinned) {
		t.Fatalf("空 pin_host 必须返回 errRelayUnpinned，实际 %v", err)
	}
}
