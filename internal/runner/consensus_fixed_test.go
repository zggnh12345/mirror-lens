package runner

import "testing"

// P1-2（C5，冻结）：consensus 分母必须是候选投票集合的固定大小，结果失效
// 只减少有效票、不缩小分母。旧实现用有效票数作分母，剔除空票后会同步降低
// 多数阈值——安全缺陷。例：4 个候选里只有 2 票相同、另 2 票失效，旧实现
// 会把 2/2 当成「过半」而钉死共识；固定分母阈值=floor(4/2)+1=3，2 票不足。
func TestConsensusFixedDenominatorNoShrinking(t *testing.T) {
	id := func(s string) string { return s }
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"a", "a", "", ""}, ""},        // 2 票/4 候选，固定阈值 3，不足
		{[]string{"a", "a", "a", ""}, "a"},      // 3 票/4 候选，达标
		{[]string{"a", "a", "a", "b", ""}, "a"}, // 3/5，阈值 3，达标
		{[]string{"a", "a", "", "", ""}, ""},    // 2/5，阈值 3，不足
	}
	for _, c := range cases {
		if got := consensus(c.in, id); got != c.want {
			t.Fatalf("%v => %q，期望 %q（固定分母不得随失效票缩小）", c.in, got, c.want)
		}
	}
}
