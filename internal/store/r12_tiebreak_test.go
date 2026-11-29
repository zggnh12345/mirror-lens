package store

import (
	"testing"
)

// R12: ConsecutiveClean 与 ConsecutiveFailures 在同秒多样本时必须用 id DESC
// 作确定性 tiebreak。ts 相同、id 递增插入，取最近 5 条应从最后插入的开始。
// 插入顺序：clean, clean, FAIL(同秒) —— 最近一条是 FAIL，连续干净应为 0。
// 若缺 id DESC，SQLite 可能返回按 rowid 升序的旧样本，错误地数出 2。
func TestConsecutiveCleanSameSecondIdTiebreak(t *testing.T) {
	st := openLifecycle(t)
	id := addLifecycleSource(t, st, "cc-tie", "blocked", true)
	const ts = int64(1700000000)
	add := func(ok bool, digestOK int) {
		t.Helper()
		if err := st.AddCheck(Check{SourceID: id, Kind: "docker", Tier: 2, OK: ok, DigestOK: digestOK, TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
	add(true, 1)  // id 最小：最早
	add(true, 1)  // id 中间
	add(false, 0) // id 最大：同秒但最新样本是脏的
	if n := st.ConsecutiveClean(id, "docker"); n != 0 {
		t.Fatalf("同秒最新样本为脏，连续干净应为 0，得到 %d", n)
	}
}

// R12: 对称验证 ConsecutiveFailures。插入：fail, fail, CLEAN(同秒最新)。
func TestConsecutiveFailuresSameSecondIdTiebreak(t *testing.T) {
	st := openLifecycle(t)
	id := addLifecycleSource(t, st, "cf-tie", "usable", true)
	const ts = int64(1700000000)
	add := func(ok bool) {
		t.Helper()
		if err := st.AddCheck(Check{SourceID: id, Kind: "docker", Tier: 2, OK: ok, TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
	add(false) // 最早
	add(false)
	add(true) // 同秒最新：干净
	if n := st.ConsecutiveFailures(id, "docker"); n != 0 {
		t.Fatalf("同秒最新样本为干净，连续失败应为 0，得到 %d", n)
	}
}
