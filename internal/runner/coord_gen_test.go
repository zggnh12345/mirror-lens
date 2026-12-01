package runner

import (
	"errors"
	"testing"
)

// Stage D / §7.6 #1：槽位 gen 从持久化代次载入；dbGen<=0 拒绝；
// 忘记（退役/删除）后重建须用新 DB gen，旧票据不复用。
func TestSlotsGetWithGenLoadsPersistentGen(t *testing.T) {
	ss := newSourceSlots()
	sl, ok := ss.getWithGen(7, 5)
	if !ok || sl == nil {
		t.Fatalf("getWithGen(5): ok=%v sl=%v", ok, sl)
	}
	if sl.gen != 5 {
		t.Fatalf("gen not loaded: got %d want 5", sl.gen)
	}
	// 已存在槽位不被覆盖（运行期 gen 是本进程权威）；DB gen 变化只在重建后生效。
	sl2, ok := ss.getWithGen(7, 6)
	if !ok || sl2 != sl {
		t.Fatalf("same slot expected: ok=%v same=%v", ok, sl2 == sl)
	}
	if sl.gen != 5 {
		t.Fatalf("existing slot must not be overwritten: got %d want 5", sl.gen)
	}
}

func TestSlotsGetWithGenRejectsNonPositive(t *testing.T) {
	ss := newSourceSlots()
	for _, g := range []int64{0, -1} {
		if sl, ok := ss.getWithGen(9, g); ok || sl != nil {
			t.Fatalf("dbGen=%d should reject: ok=%v sl=%v", g, ok, sl)
		}
	}
	if _, exists := ss.byID[9]; exists {
		t.Fatal("rejected getWithGen created a slot")
	}
}

func TestSlotsGetWithGenAfterForgetUsesNewGen(t *testing.T) {
	ss := newSourceSlots()
	old, _ := ss.getWithGen(11, 3)
	ss.forget(11)
	// 删除重建：新节点 ID 或新 DB gen；旧槽位已移除。
	fresh, ok := ss.getWithGen(11, 1)
	if !ok || fresh == old {
		t.Fatalf("fresh slot expected: ok=%v same=%v", ok, fresh == old)
	}
	if fresh.gen != 1 {
		t.Fatalf("fresh gen: got %d want 1", fresh.gen)
	}
}


// Stage D2 / §7.1：成功提交后持久化代次 +1（权威防重载体）。
func TestStageD2_SuccessfulCommitBumpsDBGen(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	g0, err := st.NodeGeneration(id)
	if err != nil {
		t.Fatalf("node gen: %v", err)
	}
	e.RunSource(id)
	g1, err := st.NodeGeneration(id)
	if err != nil {
		t.Fatalf("node gen after: %v", err)
	}
	if g1 != g0+1 {
		t.Fatalf("successful commit must bump DB generation once: before=%d after=%d", g0, g1)
	}
}

// Stage D2：重启后新槽位用推进后的 DB gen 载入，旧 runGen 与新槽 gen 不同即被拒。
func TestStageD2_RestartReloadsBumpedGen(t *testing.T) {
	ss := newSourceSlots()
	old, _ := ss.getWithGen(21, 4)
	oldGen, _, ok := old.tryStartTicket(2)
	if !ok {
		t.Fatal("old tryStart should start")
	}
	// 模拟一次成功提交推进 DB gen 到 5。
	ss.forget(21)
	fresh, _ := ss.getWithGen(21, 5)
	if fresh.gen != 5 {
		t.Fatalf("restart slot gen: got %d want 5", fresh.gen)
	}
	if fresh.gen == oldGen {
		t.Fatalf("old ticket gen %d must differ from reloaded gen %d", oldGen, fresh.gen)
	}
}


// Stage D2 负路径：提交失败（commitErr）不得推进 DB 代次。
func TestStageD2_FailedCommitDoesNotBumpDBGen(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	e.test = &engineTestHooks{commitErr: errors.New("test: commit failed")}
	g0, err := st.NodeGeneration(id)
	if err != nil {
		t.Fatalf("node gen: %v", err)
	}
	e.RunSource(id)
	g1, err := st.NodeGeneration(id)
	if err != nil {
		t.Fatalf("node gen after: %v", err)
	}
	if g1 != g0 {
		t.Fatalf("failed commit must not bump DB generation: before=%d after=%d", g0, g1)
	}
}
