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
		" QUAY.IO ":            "quay.io",
		"quay.io.":             "quay.io",
		"registry-1.docker.io": "docker.io",
		"index.docker.io":      "docker.io",
		"DOCKER.IO.":           "docker.io",
		"evil-docker.io":       "evil-docker.io",
		"docker.io.evil":       "docker.io.evil",
		"quay.io:443":          "",
		"quay.io:0443":         "",
		"quay.io:":             "",
		"127.0.0.1:5000":       "",
		"[::1]:5000":           "",
		"127.0.0.1":            "",
		"::1":                  "",
		"":                     "",
		"quay.io/path":         "",
		"quay.io:99999":        "",
		"ünicode.example":      "",
		"quay.io@evil.test":    "",
	}
	for raw, want := range cases {
		got, err := CredentialHostKey(raw)
		if want == "" {
			if err == nil || got != "" {
				t.Fatalf("CredentialHostKey(%q)=(%q,%v)，期望错误", raw, got, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Fatalf("CredentialHostKey(%q)=(%q,%v) want %q", raw, got, err, want)
		}
	}
	if a, _ := CredentialHostKey("registry-1.docker.io"); a != "docker.io" {
		t.Fatalf("docker 别名未归一: %q", a)
	}
}

func TestC1IdentityRejectsInvalidHostAndOriginMismatch(t *testing.T) {
	for _, host := range []string{"", "ünicode.example", "quay.io/path", "quay.io@evil.test", "quay.io:", "quay.io:5000", "127.0.0.1:5000"} {
		if _, err := NewOfficialIdentity(host, "https://quay.io"); err == nil {
			t.Fatalf("官方身份 Host=%q 应拒绝", host)
		}
	}
	for _, host := range []string{"", "ünicode.example", "quay.io/path", "quay.io@evil.test", "quay.io:", "127.0.0.1:5000"} {
		if _, err := NewCandidateIdentity(7, host); err == nil {
			t.Fatalf("候选身份 Host=%q 应拒绝", host)
		}
	}
	if _, err := NewOfficialIdentity("registry.k8s.io", "https://mirror.evil.example"); err == nil {
		t.Fatal("官方身份 Origin 与 Host 不一致应拒绝")
	}
	if _, err := NewOfficialIdentity("127.0.0.1", "https://127.0.0.1"); err == nil {
		t.Fatal("官方身份 IP Host 即使 Origin 匹配也必须拒绝")
	}
	if _, err := NewOfficialIdentity("registry.k8s.io", ""); err == nil {
		t.Fatal("官方身份缺少 Origin 应拒绝")
	}
	if _, err := NewOfficialIdentity("quay.io", "https://quay.io:5000"); err == nil {
		t.Fatal("官方身份 Origin 端口不一致应拒绝")
	}
	// Docker Hub 三别名按同一别名表视为合法一致。
	id, err := NewOfficialIdentity("registry-1.docker.io", "https://docker.io")
	if err != nil || !id.Valid() {
		t.Fatalf("docker 别名官方身份被拒: id=%+v err=%v", id, err)
	}
	id, err = NewOfficialIdentity("registry.k8s.io", "https://registry.k8s.io")
	if err != nil || !id.Valid() {
		t.Fatalf("合法官方身份被拒: id=%+v err=%v", id, err)
	}
}

func TestC1CandidateIdentityUsesPolicyHostNotIdentityHost(t *testing.T) {
	id, err := NewCandidateIdentity(7, "Policy.Example")
	if err != nil || !id.Valid() {
		t.Fatalf("候选身份构造失败: %v", err)
	}
	if id.Host() != "policy.example" || id.SourceID() != 7 || id.Official() {
		t.Fatalf("候选身份未使用逐跳 policyHost: %+v", id)
	}
}

func TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy(t *testing.T) {
	cred := Credentials{Username: "u", Password: "p", Mode: "basic"}
	id, err := NewOfficialIdentity("quay.io", "https://quay.io")
	if err != nil {
		t.Fatal(err)
	}
	// Context 里放一个旧策略，显式参数必须是唯一来源。
	ctx := WithPolicy(WithIdentity(context.Background(), id), PolicySnapshot{
		SourceID: 0, LogicalHost: "quay.io", CredentialTargetHost: "evil.example",
		Official: true, CredGen: 3, CredGenKnown: true,
	})
	good := PolicySnapshot{SourceID: 0, LogicalHost: "quay.io", CredentialTargetHost: "quay.io",
		Official: true, CredGen: 3, CredGenKnown: true}
	if err := AuthorizeCredentialWithPolicy(ctx, good, snap("quay.io", 3, cred)); err != nil {
		t.Fatalf("显式策略应通过而不读 Context: %v", err)
	}
	// Context 完全没有策略时也必须只依赖显式参数。
	if err := AuthorizeCredentialWithPolicy(WithIdentity(context.Background(), id), good, snap("quay.io", 3, cred)); err != nil {
		t.Fatalf("Context 无策略时显式门禁应通过: %v", err)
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
	// 读回后修改也不得污染下一层，且同一 context 再次读取仍是原值。
	got.Realms[0] = "https://evil2.example/token"
	got2, ok := InitialOfficialSnapshot(ctx)
	if !ok || len(got2.Realms) != 1 || got2.Realms[0] != "https://quay.io/token" {
		t.Fatalf("初始快照读回可变: %#v", got2.Realms)
	}
}

func TestPolicyFromContextIsImmutable(t *testing.T) {
	p := PolicySnapshot{SourceID: 0, LogicalHost: "quay.io", Official: true, Realms: []string{"https://quay.io/token"}}
	ctx := WithPolicy(context.Background(), p)
	got, ok := PolicyFromContext(ctx)
	if !ok || len(got.Realms) != 1 {
		t.Fatalf("策略回读失败: %+v ok=%v", got, ok)
	}
	got.Realms[0] = "https://evil.example/token"
	again, _ := PolicyFromContext(ctx)
	if again.Realms[0] != "https://quay.io/token" {
		t.Fatalf("PolicyFromContext 共享底层切片: %#v", again.Realms)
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
	next := NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetOfficial).
		WithPolicy(PolicySnapshot{SourceID: 0, LogicalHost: "docker.io"}).
		WithSnapshot(PolicySnapshot{SourceID: 0, LogicalHost: "docker.io"})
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

func TestRedirectHopStateRejectsInvalidNoReauthCombinations(t *testing.T) {
	good := NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).
		WithNoReauth().WithCleared().WithBasis(RedirectBasisLegacyCDN)
	if err := good.Validate(); err != nil {
		t.Fatalf("合法 B 状态被拒: %v", err)
	}
	cases := []RedirectHopState{
		NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).WithCleared().WithBasis(RedirectBasisLegacyCDN),
		NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).WithNoReauth().WithBasis(RedirectBasisLegacyCDN),
		NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).WithNoReauth().WithCleared(),
		NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).WithNoReauth().WithCleared().WithBasis(RedirectBasisLegacyCDN).WithPolicy(PolicySnapshot{}),
	}
	for i, st := range cases {
		if err := st.Validate(); err == nil {
			t.Fatalf("非法 B/C 状态 %d 未被拒绝: %+v", i, st)
		}
	}
}

func TestRegistryRequestIdentityAuthorityAndValidity(t *testing.T) {
	official, err := NewRegistryRequestIdentity(0, "registry-1.docker.io", "https://registry-1.docker.io")
	if err != nil || !official.Valid() {
		t.Fatalf("官方权威身份构造失败: %+v err=%v", official, err)
	}
	if official.LogicalHost() != "docker.io" || official.OfficialOrigin() == "" {
		t.Fatalf("官方权威身份必须复用别名表并带 Origin: %+v", official)
	}
	alias, err := NewRegistryRequestIdentity(0, "registry-1.docker.io", "https://docker.io")
	if err != nil || !alias.Valid() || alias.LogicalHost() != "docker.io" {
		t.Fatalf("官方权威身份别名 Origin 应通过: %+v err=%v", alias, err)
	}
	candidate, err := NewRegistryRequestIdentity(7, "authoritative.example", "")
	if err != nil || !candidate.Valid() || candidate.SourceID() != 7 || candidate.OfficialOrigin() != "" {
		t.Fatalf("候选权威身份构造失败: %+v err=%v", candidate, err)
	}
	rejects := []struct {
		name     string
		sourceID int64
		host     string
		origin   string
	}{
		{"negative-source", -1, "quay.io", ""},
		{"empty-host", 7, "", ""},
		{"unicode", 7, "ünicode.example", ""},
		{"path", 7, "quay.io/path", ""},
		{"candidate-origin", 7, "quay.io", "https://quay.io"},
		{"official-missing-origin", 0, "quay.io", ""},
		{"official-bad-origin", 0, "quay.io", "ftp://quay.io"},
		{"official-origin-mismatch", 0, "quay.io", "https://evil.example"},
		{"official-ip", 0, "127.0.0.1", "https://127.0.0.1"},
		{"official-ip-port", 0, "[::1]:5000", "https://[::1]:5000"},
	}
	for _, tc := range rejects {
		if _, err := NewRegistryRequestIdentity(tc.sourceID, tc.host, tc.origin); err == nil {
			t.Fatalf("%s 应拒绝", tc.name)
		}
	}
	zero := RegistryRequestIdentity{}
	if zero.Valid() {
		t.Fatal("零值权威身份必须无效")
	}
}
