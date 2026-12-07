package v2auth

import (
	"context"
	"errors"
	"testing"
)

func TestCredentialTargetHostIsTheOnlyCredentialBinding(t *testing.T) {
	cred := Credentials{Username: "u", Password: "p", Mode: "basic"}
	ctx := officialCtx(t, "quay.io", 3, true)
	if err := AuthorizeCredential(ctx, snap("quay.io", 3, cred)); err != nil {
		t.Fatalf("合法官方请求应通过: %v", err)
	}

	// 策略的 CredentialTargetHost 与身份 Host 不一致时必须拒绝。
	id, err := NewOfficialIdentity("quay.io", "https://quay.io")
	if err != nil {
		t.Fatal(err)
	}
	mismatch := WithPolicy(WithIdentity(context.Background(), id), PolicySnapshot{
		SourceID: 0, LogicalHost: "quay.io", CredentialTargetHost: "gcr.io",
		Official: true, CredGen: 3, CredGenKnown: true,
	})
	if err := AuthorizeCredential(mismatch, snap("quay.io", 3, cred)); !errors.Is(err, ErrCredentialHostMismatch) {
		t.Fatalf("CredentialTargetHost 不一致应拒绝，得到 %v", err)
	}

	// 空或非法 CredentialTargetHost 必须 fail closed，不能回退 LogicalHost。
	for _, host := range []string{"", "quay.io:99999", "quay.io/path", "ünicode.example"} {
		bad := officialCtx(t, "quay.io", 3, true)
		bad = WithPolicy(bad, PolicySnapshot{
			SourceID: 0, LogicalHost: "quay.io", CredentialTargetHost: host,
			Official: true, CredGen: 3, CredGenKnown: true,
		})
		if err := AuthorizeCredential(bad, snap("quay.io", 3, cred)); !errors.Is(err, ErrCredentialHostMismatch) {
			t.Fatalf("CredentialTargetHost=%q 应 fail closed，得到 %v", host, err)
		}
	}
}

func TestCredentialHostKeyASCIIOnlyAndExactPort(t *testing.T) {
	cases := map[string]string{
		" QUAY.IO ":         "quay.io",
		"quay.io:443":       "quay.io:443",
		"quay.io:0443":      "",
		"quay.io:":          "",
		"quay.io.":          "quay.io",
		"127.0.0.1:5000":    "127.0.0.1:5000",
		"[::1]:5000":        "[::1]:5000",
		"":                  "",
		"quay.io/path":      "",
		"quay.io:99999":     "",
		"ünicode.example":   "",
		"quay.io@evil.test": "",
	}
	for raw, want := range cases {
		if got := CredentialHostKey(raw); got != want {
			t.Fatalf("CredentialHostKey(%q)=%q want %q", raw, got, want)
		}
	}
}

func TestC1IdentityRejectsInvalidHostAndOriginMismatch(t *testing.T) {
	for _, host := range []string{"", "ünicode.example", "quay.io/path", "quay.io@evil.test", "quay.io:"} {
		if _, err := NewOfficialIdentity(host, "https://quay.io"); err == nil {
			t.Fatalf("官方身份 Host=%q 应拒绝", host)
		}
		if _, err := NewCandidateIdentity(7, host); err == nil {
			t.Fatalf("候选身份 Host=%q 应拒绝", host)
		}
	}
	if _, err := NewOfficialIdentity("registry.k8s.io", "https://mirror.evil.example"); err == nil {
		t.Fatal("官方身份 Origin 与 Host 不一致应拒绝")
	}
	if _, err := NewOfficialIdentity("registry.k8s.io", ""); err == nil {
		t.Fatal("官方身份缺少 Origin 应拒绝")
	}
	if _, err := NewOfficialIdentity("quay.io:5000", "https://quay.io"); err == nil {
		t.Fatal("官方身份端口不一致应拒绝")
	}
	if _, err := NewOfficialIdentity("quay.io:5000", "https://quay.io:5000"); err != nil {
		t.Fatal("官方身份端口一致应通过")
	}
	id, err := NewOfficialIdentity("registry.k8s.io", "https://registry.k8s.io")
	if err != nil || !id.Valid() {
		t.Fatalf("合法官方身份被拒: id=%+v err=%v", id, err)
	}
}

func TestInitialOfficialSnapshotIsImmutable(t *testing.T) {
	realms := []string{"https://quay.io/token"}
	p := PolicySnapshot{SourceID: 0, LogicalHost: "quay.io", Official: true, Realms: realms}
	ctx := WithInitialOfficialSnapshot(context.Background(), p)
	realms[0] = "https://evil.example/token"
	got, ok := InitialOfficialSnapshot(ctx)
	if !ok {
		t.Fatal("初始官方快照缺失")
	}
	if len(got.Realms) != 1 || got.Realms[0] != "https://quay.io/token" {
		t.Fatalf("初始快照被外部切片污染: %#v", got.Realms)
	}
}

func TestRedirectHopStateValidationAndRoundTrip(t *testing.T) {
	initial := NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown)
	if err := initial.Validate(); err != nil {
		t.Fatalf("合法起点状态被拒: %v", err)
	}
	if err := NewRedirectHopState(RedirectStageInitial, 1, RedirectTargetUnknown).Validate(); err == nil {
		t.Fatal("起点不能带跳数")
	}
	next := NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetOfficial)
	if err := next.Validate(); err != nil {
		t.Fatalf("合法后续跳被拒: %v", err)
	}
	if err := NewRedirectHopState(RedirectStageRedirect, 0, RedirectTargetOfficial).Validate(); err == nil {
		t.Fatal("后续跳必须有正整数跳数")
	}
	if err := NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetUnknown).Validate(); err == nil {
		t.Fatal("后续跳必须有目标分类")
	}

	ctx := WithRedirectHopState(context.Background(), next)
	got, ok := RedirectHopStateFromContext(ctx)
	if !ok || got.Stage() != RedirectStageRedirect || got.Hop() != 1 || got.Class() != RedirectTargetOfficial {
		t.Fatalf("逐跳状态回读不一致: %+v ok=%v", got, ok)
	}
}
