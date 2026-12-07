package redirecttrust

// productionEntries 是运行时唯一的 Redirect 信任数据源。
//
// 3.5.28 G2-C3 当前为 0 条：G0 取证没有给出任何可批准的 CDN Host，
// 所有者裁决 D1=1 要求逐项取证、逐项批准；未批准前必须 fail closed。
// 新增条目只能改这里，并同时更新 docs/evidence/3.5.28/redirect-trust-allowlist.md
// 与对应测试；不得从响应头、后缀、IP 段或测试夹具推断条目。
var productionEntries = []Entry{}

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
