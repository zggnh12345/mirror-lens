package store

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func TestSourceRealmPolicyKeyedByEndpoint(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://m1.example/", Name: "ep-realm", RepoHost: "docker.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.NodeEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
	}
	e1 := eps[0]
	e2id, err := st.AddEndpoint(id, "https://m2.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	e2, err := st.GetEndpoint(e2id)
	if err != nil {
		t.Fatal(err)
	}
	// 同一 Node 的两个 Endpoint 写不同 Realm 白名单。
	for _, x := range []struct {
		id    int64
		realm string
	}{{e1.ID, "https://r1.example"}, {e2.ID, "https://r2.example"}} {
		if _, err := st.db.Exec(`UPDATE source_realm_policy SET primary_realm=?, extra_realms='[]'
			WHERE endpoint_id=? AND host='docker.io'`, x.realm, x.id); err != nil {
			t.Fatal(err)
		}
	}
	pol := NewStorePolicy(st)
	target := func(origin string) *url.URL {
		u, err := url.Parse(origin)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	p1, err := pol.ResolveTarget(context.Background(), id, "docker.io", target(e1.Origin))
	if err != nil {
		t.Fatal(err)
	}
	p2, err := pol.ResolveTarget(context.Background(), id, "docker.io", target(e2.Origin))
	if err != nil {
		t.Fatal(err)
	}
	if p1.EndpointID != e1.ID || p2.EndpointID != e2.ID {
		t.Fatalf("Endpoint 身份串用: p1=%d p2=%d，期望 %d/%d", p1.EndpointID, p2.EndpointID, e1.ID, e2.ID)
	}
	if len(p1.Realms) != 1 || p1.Realms[0] != "https://r1.example" {
		t.Fatalf("e1 Realm 串用: %+v", p1.Realms)
	}
	if len(p2.Realms) != 1 || p2.Realms[0] != "https://r2.example" {
		t.Fatalf("e2 Realm 串用: %+v", p2.Realms)
	}
}

func TestResolveTargetIPv6RealmMatchesChallenge(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stored    string
		wantCanon string
	}{
		{"IPv6 带端口输入", "https://[2001:db8::12]:5001", "https://[2001:db8::12]"},
		{"兼容旧的 IPv6 无方括号持久值", "https://2001:db8::12", "https://[2001:db8::12]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := openTest(t)
			id, err := st.AddSource(Source{
				BaseURL: "https://[2001:db8::12]:443/", Name: "ipv6-realm", RepoHost: "docker.io",
				DockerCap: 1, Status: "usable", Enabled: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			eps, err := st.NodeEndpoints(id)
			if err != nil || len(eps) != 1 {
				t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
			}
			if _, err := st.db.Exec(`UPDATE source_realm_policy SET primary_realm=?, extra_realms='[]'
				WHERE endpoint_id=? AND host='docker.io'`, tc.stored, eps[0].ID); err != nil {
				t.Fatal(err)
			}
			target, err := url.Parse("https://[2001:db8::12]:443/v2/")
			if err != nil {
				t.Fatal(err)
			}
			snap, err := NewStorePolicy(st).ResolveTarget(context.Background(), id, "docker.io", target)
			if err != nil {
				t.Fatal(err)
			}
			if len(snap.Realms) != 1 || snap.Realms[0] != tc.wantCanon {
				t.Fatalf("IPv6 Realm canonical=%q，期望 %q", snap.Realms, tc.wantCanon)
			}
			challenge, _ := url.Parse("https://[2001:db8::12]:5001/token")
			if err := snap.Allows(challenge); err != nil {
				t.Fatalf("IPv6 Challenge 应被同一 Endpoint 策略放行: %v", err)
			}
			other, _ := url.Parse("https://[fd00:5::13]:5001/token")
			if err := snap.Allows(other); err == nil {
				t.Fatal("其它 IPv6 Realm 不应放行")
			}
		})
	}
}

func TestResolveTargetUnknownEndpointFailsClosed(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://m1.example/", Name: "unknown-ep", RepoHost: "docker.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse("https://unknown.example:443/v2/")
	_, err = NewStorePolicy(st).ResolveTarget(context.Background(), id, "docker.io", u)
	if !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("未知 Endpoint 必须 fail closed，实际 err=%v", err)
	}
}

func TestAddSourceSeedsPolicyAndEvent(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://m.daocloud.io/", Name: "daocloud", RepoHost: "public.ecr.aws",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.GetRealmPolicy(id, "public.ecr.aws")
	if err != nil {
		t.Fatal(err)
	}
	if p.PrimaryRealm != "https://m.daocloud.io" || p.PolicyGen != 1 {
		t.Fatalf("第三方镜像策略应使用 BaseURL origin: %+v", p)
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM source_events WHERE source_id=? AND kind=?`, id, SourceEventPolicyChange).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("AddSource 应写一条策略事件，实际 %d", n)
	}
	// 策略事件不能进入健康三态统计。
	ok, neutral, fail, _, err := st.SourceEvents(id, 20)
	if err != nil {
		t.Fatal(err)
	}
	if ok != 0 || neutral != 0 || fail != 0 {
		t.Fatalf("策略事件污染健康统计: %d/%d/%d", ok, neutral, fail)
	}
}

func TestStorePolicyOfficialAndMissing(t *testing.T) {
	st := openTest(t)
	pol := NewStorePolicy(st)
	p, err := pol.Resolve(context.Background(), 0, "registry.example")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Official || !p.AllowSameHost || p.PolicyGen != 0 {
		t.Fatalf("官方策略不正确: %+v", p)
	}
	if err := p.Allows(mustURL(t, "https://registry.example/token")); err != nil {
		t.Fatalf("官方同 Host 应放行: %v", err)
	}
	if _, err := pol.Resolve(context.Background(), 7, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("无策略 Source 必须 fail closed，实际 %v", err)
	}
}

func TestStorePolicyExtraLimitAndGeneration(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://quay.io", []string{"https://auth.example"}); err != nil {
		t.Fatal(err)
	}
	p, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if p.PolicyGen != 2 || len(p.ExtraRealms) != 1 {
		t.Fatalf("策略更新未递增 generation: %+v", p)
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://quay.io", []string{"https://a", "https://b", "https://c", "https://d"}); err == nil {
		t.Fatal("超过 3 个额外 Realm 必须拒绝")
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://quay.io", []string{"http://insecure.example"}); err == nil {
		t.Fatal("http Realm 必须拒绝")
	}
}

func TestSetRepoHostReplacesPolicyAtomically(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://quay.io", []string{"https://old.example"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRepoHost(id, "gcr.io"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetRealmPolicy(id, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("旧 Host 策略应删除，实际 %v", err)
	}
	p, err := st.GetRealmPolicy(id, "gcr.io")
	if err != nil {
		t.Fatal(err)
	}
	if p.PrimaryRealm == "" || p.PolicyGen <= 0 {
		t.Fatalf("新 Host 策略不完整: %+v", p)
	}
	var oldCount int
	if err := st.db.QueryRow(`SELECT count(*) FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='quay.io'`, id).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 {
		t.Fatal("SetRepoHost 后仍残留旧 Host 策略")
	}
}

// 同 Host 重设 SetRepoHost 不能把管理员自定义的 primary/extra 用种子覆盖掉，
// 但仍要递增 generation 让旧 Token 失效。
func TestSetRepoHostSameHostKeepsCustomPolicy(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://custom.example", []string{"https://extra.example"}); err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetRepoHost(id, "quay.io"); err != nil {
		t.Fatal(err)
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PrimaryRealm != "https://custom.example" {
		t.Fatalf("同 Host 重设覆盖了自定义 primary: %+v", after)
	}
	if len(after.ExtraRealms) != 1 || after.ExtraRealms[0] != "https://extra.example" {
		t.Fatalf("同 Host 重设覆盖了自定义 extra: %+v", after)
	}
	if after.PolicyGen <= before.PolicyGen {
		t.Fatalf("同 Host 重设应递增 generation: before=%d after=%d", before.PolicyGen, after.PolicyGen)
	}
}

func TestAddSourceRollsBackWhenPolicyInsertFails(t *testing.T) {
	st := openTest(t)
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy BEFORE INSERT ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy insert'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err == nil {
		t.Fatal("注入策略插入失败时 AddSource 应失败")
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM sources`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("AddSource 失败留下 %d 条源", n)
	}
}

func TestSetRealmPolicyRollsBackWhenEventFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_event BEFORE INSERT ON source_events
		WHEN NEW.kind='policy_change'
		BEGIN SELECT RAISE(ABORT, 'inject policy event'); END`); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "quay.io", "https://new.example", nil); err == nil {
		t.Fatal("注入事件失败时 SetRealmPolicy 应失败")
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PrimaryRealm != before.PrimaryRealm || after.PolicyGen != before.PolicyGen {
		t.Fatalf("策略未被回滚: before=%+v after=%+v", before, after)
	}
}

func TestRealmPolicyRejectsUnsafeRealm(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	bad := []string{
		"https://*.example",
		"http://quay.io",
		"https://user:pass@quay.io",
		"https://quay.io/path",
		"https://127.0.0.1",
	}
	for _, realm := range bad {
		if err := st.SetRealmPolicy(id, "quay.io", realm, nil); err == nil {
			t.Fatalf("不安全 Realm 必须拒绝: %q", realm)
		}
	}
}

func TestStorePolicyUsesHostGeneration(t *testing.T) {
	st := openTest(t)
	if _, err := st.db.Exec(`INSERT INTO registry_host_gen(host,gen,cred_digest,updated_at)
		VALUES('quay.io',7,'digest',1700000000)`); err != nil {
		t.Fatal(err)
	}
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewStorePolicy(st).Resolve(context.Background(), id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if p.CredGen != 7 || p.PolicyGen != 1 {
		t.Fatalf("StorePolicy 身份代次不正确: %+v", p)
	}
}

func TestPolicyEventIsExcludedFromHealth(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 人为再加一条真实探测事件，确认统计只算它。
	if _, err := st.db.Exec(`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code)
		VALUES(?,?,?,?,?,?,?)`, id, "registry:quay.io", time.Now().Unix(), 1, 0, 10, 200); err != nil {
		t.Fatal(err)
	}
	ok, neutral, fail, _, err := st.SourceEvents(id, 20)
	if err != nil {
		t.Fatal(err)
	}
	if ok != 1 || neutral != 0 || fail != 0 {
		t.Fatalf("健康统计应只算真实探测事件: %d/%d/%d", ok, neutral, fail)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
