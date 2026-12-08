package redirecttrust

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
)

func testEntry(pattern string) Entry {
	return Entry{
		Scope: ScopeOfficial, SourceID: 0, LogicalHost: "docker.io",
		Kind: KindCDN, HostPattern: pattern, Evidence: "test-fixture",
	}
}

func trustTable(t *testing.T, entries ...Entry) *Table {
	t.Helper()
	tb, err := New(entries)
	if err != nil {
		t.Fatalf("构造测试表失败: %v", err)
	}
	return tb
}

func target(t *testing.T, raw string) endpoint.Endpoint {
	t.Helper()
	ep, err := endpoint.Parse(raw)
	if err != nil {
		t.Fatalf("测试目标非法 %q: %v", raw, err)
	}
	return ep
}

func wantReason(t *testing.T, err error, want DenyReason) {
	t.Helper()
	var deny *DenyError
	if !errors.As(err, &deny) {
		t.Fatalf("期望 *DenyError，得到 %v", err)
	}
	if deny.Reason != want {
		t.Fatalf("拒绝原因 = %s，期望 %s", deny.Reason, want)
	}
}

func TestNewRejectsWildcardAndSuffixEntries(t *testing.T) {
	for _, pattern := range []string{"*.cdn.example", "cdn*.example", "cdn.example/path", "cdn.example:443", "cdn.example?x=1", "cdn.example#f", "user@cdn.example"} {
		if _, err := New([]Entry{testEntry(pattern)}); err == nil {
			t.Fatalf("非法 host_pattern %q 应被拒绝", pattern)
		}
	}
}

func TestNewRejectsIPAndNonASCIIEntries(t *testing.T) {
	for _, pattern := range []string{"198.18.0.1", "2001:db8::1", "例子.example", "[2001:db8::1]"} {
		if _, err := New([]Entry{testEntry(pattern)}); err == nil {
			t.Fatalf("非法 host_pattern %q 应被拒绝", pattern)
		}
	}
}

func TestNewNormalizesEntryHostAndLogicalHost(t *testing.T) {
	tb := trustTable(t, Entry{
		Scope: ScopeOfficial, SourceID: 0, LogicalHost: "DOCKER.IO.",
		Kind: KindCDN, HostPattern: "CDN.Example.", Evidence: "test-fixture",
	})
	got := tb.Entries()
	if len(got) != 1 || got[0].LogicalHost != "docker.io" || got[0].HostPattern != "cdn.example" {
		t.Fatalf("条目未按唯一管道规范化: %+v", got)
	}
}

func TestNewRejectsDuplicateAndEmptyEvidence(t *testing.T) {
	if _, err := New([]Entry{testEntry("cdn.example"), testEntry("cdn.example")}); err == nil {
		t.Fatal("重复条目必须失败")
	}
	e := testEntry("cdn.example")
	e.Evidence = "  "
	if _, err := New([]Entry{e}); err == nil {
		t.Fatal("空证据条目必须失败")
	}
}

func TestNewRejectsBadScopeAndKind(t *testing.T) {
	cases := []Entry{
		{Scope: "all", SourceID: 0, LogicalHost: "docker.io", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "x"},
		{Scope: ScopeOfficial, SourceID: 7, LogicalHost: "docker.io", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "x"},
		{Scope: ScopeCandidate, SourceID: 0, LogicalHost: "docker.io", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "x"},
		{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "docker.io", Kind: "mirror", HostPattern: "cdn.example", Evidence: "x"},
		{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "x"},
		{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "docker.io:5000", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "x"},
	}
	for i, e := range cases {
		if _, err := New([]Entry{e}); err == nil {
			t.Fatalf("非法条目 #%d 应被拒绝: %+v", i, e)
		}
	}
}

func TestEmptyTableFailsClosed(t *testing.T) {
	_, err := Default().MatchOfficialCDN("docker.io", target(t, "https://cdn.example/blob"))
	wantReason(t, err, DenyEmptyTable)
	var deny *DenyError
	errors.As(err, &deny)
	if deny.Key != (Key{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "docker.io", Kind: KindCDN}) {
		t.Fatalf("拒绝键不完整: %+v", deny.Key)
	}
	if Default().Len() != 0 {
		t.Fatalf("生产表必须为空，得到 %d 条", Default().Len())
	}
}

func TestExactMatchOnly(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	if _, err := tb.MatchOfficialCDN("docker.io", target(t, "https://cdn.example/blob")); err != nil {
		t.Fatalf("精确命中应放行: %v", err)
	}
	// 一个尾部 "." 由唯一规范化管道去掉，属于合法等价输入。
	if _, err := tb.MatchOfficialCDN("docker.io", target(t, "https://cdn.example./blob")); err != nil {
		t.Fatalf("尾点域应规范化后命中: %v", err)
	}
	for _, host := range []string{"a.cdn.example", "cdn.example.evil", "badcdn.example"} {
		_, err := tb.MatchOfficialCDN("docker.io", target(t, "https://"+host+"/blob"))
		if err == nil {
			t.Fatalf("%s 不得命中 cdn.example", host)
		}
	}
}

func TestKeyIsolation(t *testing.T) {
	tb := trustTable(t,
		Entry{Scope: ScopeCandidate, SourceID: 7, LogicalHost: "docker.io", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "test-fixture"},
		Entry{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "ghcr.io", Kind: KindCDN, HostPattern: "cdn.example", Evidence: "test-fixture"},
		Entry{Scope: ScopeOfficial, SourceID: 0, LogicalHost: "docker.io", Kind: KindExternal, HostPattern: "cdn.example", Evidence: "test-fixture"},
	)
	_, err := tb.MatchOfficialCDN("docker.io", target(t, "https://cdn.example/blob"))
	wantReason(t, err, DenyNoMatch)
}

func TestRejectsBadScheme(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	_, err := tb.MatchOfficialCDN("docker.io", target(t, "http://cdn.example:443/blob"))
	wantReason(t, err, DenyBadScheme)
}

func TestRejectsNon443Port(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	for _, raw := range []string{"https://cdn.example:8443/blob", "https://cdn.example:80/blob", "https://cdn.example:444/blob"} {
		_, err := tb.MatchOfficialCDN("docker.io", target(t, raw))
		wantReason(t, err, DenyBadPort)
	}
	for _, raw := range []string{"https://cdn.example/blob", "https://cdn.example:443/blob"} {
		if _, err := tb.MatchOfficialCDN("docker.io", target(t, raw)); err != nil {
			t.Fatalf("%s 应通过端口校验: %v", raw, err)
		}
	}
}

func TestRejectsIPLiteral(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	for _, raw := range []string{"https://198.18.0.1/blob", "https://[2001:db8::1]/blob", "https://[::ffff:198.18.0.1]/blob"} {
		_, err := tb.MatchOfficialCDN("docker.io", target(t, raw))
		wantReason(t, err, DenyIPLiteral)
	}
}

func TestRejectsNonCanonicalLogicalHost(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	for _, lh := range []string{"DOCKER.IO", "registry-1.docker.io", " cdn.example ", ""} {
		_, err := tb.MatchOfficialCDN(lh, target(t, "https://cdn.example/blob"))
		wantReason(t, err, DenyInvalidHost)
	}
}

func TestProductionTableEntriesValid(t *testing.T) {
	for _, e := range Default().Entries() {
		if e.Scope != ScopeOfficial || e.SourceID != 0 || e.Kind != KindCDN {
			t.Fatalf("生产条目作用域/类别非法: %+v", e)
		}
		if strings.TrimSpace(e.Evidence) == "" {
			t.Fatalf("生产条目缺少证据: %+v", e)
		}
		for _, banned := range []string{".example", ".test", "localhost"} {
			if strings.Contains(e.HostPattern, banned) {
				t.Fatalf("生产表不得出现测试 Host %q: %+v", banned, e)
			}
		}
	}
}

func TestMatchIsConcurrentSafe(t *testing.T) {
	tb := trustTable(t, testEntry("cdn.example"))
	ep := target(t, "https://cdn.example/blob")
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if _, err := tb.MatchOfficialCDN("docker.io", ep); err != nil {
					t.Errorf("并发匹配失败: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestMatchTypeOnlyExact(t *testing.T) {
	e := testEntry("cdn.example")
	if _, err := New([]Entry{e}); err != nil {
		t.Fatalf("空 match_type 必须归一为 exact: %v", err)
	}
	e.MatchType = MatchTypeExact
	if _, err := New([]Entry{e}); err != nil {
		t.Fatalf("match_type=exact 必须接受: %v", err)
	}
	for _, mt := range []MatchType{MatchTypeSuffix, "wildcard", "Exact", " exact"} {
		bad := testEntry("cdn.example")
		bad.MatchType = mt
		if _, err := New([]Entry{bad}); err == nil {
			t.Fatalf("match_type=%q 必须拒绝，不得放宽", mt)
		}
	}
}
