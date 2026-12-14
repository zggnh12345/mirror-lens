package redirecttrust

// productionEntries 是运行时唯一的 Redirect 信任数据源。
//
// 3.5.31 起包含两条**已逐项批准**的官方 CDN 条目（所有者裁决 D1=1）：
//   - docker.io -> production.cloudfront.docker.com
//   - ghcr.io   -> pkg-containers.githubusercontent.com
//
// 两条均有同一窗口的生产拒绝日志（deny_reason=empty_table）、精确 Host、
// TLS 证书 SAN 校验与对应正/负例测试；证据与取证命令见
// docs/evidence/3.5.28/redirect-trust-allowlist.md §5。
//
// 仍然必须 fail closed：未列出的 Host、同域其它主机、非 443、IP 字面量、
// 通配符/后缀一律拒绝；新增条目只能改这里，并同时更新上述证据文档与
// internal/gateway/redirect_c3_test.go 的生产表守卫测试；
// 不得从响应头、后缀、IP 段或测试夹具推断条目。
var productionEntries = []Entry{
	{
		Scope:       ScopeOfficial,
		SourceID:    0,
		LogicalHost: "docker.io",
		Kind:        KindCDN,
		HostPattern: "production.cloudfront.docker.com",
		MatchType:   MatchTypeExact,
		Evidence:    "3.5.31 批准：2026-12-13T12:36Z..2026-12-14T00:58Z 共 40 次 empty_table 拒绝；SAN *.cloudfront.docker.com；见 docs/evidence/3.5.28/redirect-trust-allowlist.md §5",
	},
	{
		Scope:       ScopeOfficial,
		SourceID:    0,
		LogicalHost: "ghcr.io",
		Kind:        KindCDN,
		HostPattern: "pkg-containers.githubusercontent.com",
		MatchType:   MatchTypeExact,
		Evidence:    "3.5.31 批准：2026-12-13T15:44Z..2026-12-14T02:55Z 共 10 次 empty_table 拒绝；SAN *.githubusercontent.com；见 docs/evidence/3.5.28/redirect-trust-allowlist.md §5",
	},
}

var productionTable = mustNew(productionEntries)

// Default 返回生产表；永不为 nil。空表即全部拒绝。
func Default() *Table { return productionTable }

func mustNew(entries []Entry) *Table {
	t, err := New(entries)
	if err != nil {
		panic(err)
	}
	return t
}
