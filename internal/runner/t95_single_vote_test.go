package runner

import (
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T95 / §11：每 Node 每 Round 只允许一次 roundRegister。第二次注册必须被
// 拒绝，且不能覆盖已注册成员的 baseURL/gen（旧 Endpoint 票据不得抢占位）。
func TestT95_RoundRegisterRejectsDuplicateNode(t *testing.T) {
	e := New(nil)
	e.roundGate.Lock()
	// 直接构造 round，避免依赖 Engine.Run。
	rd := &round{
		id:          1,
		candidates:  []int64{7},
		ruleVersion: 1,
		members:     make(map[int64]roundMember),
		valid:       true,
	}
	e.activeRound = rd
	e.roundGate.Unlock()

	sl := e.slots.get(7)
	gen, _, started := sl.tryStartTicket(3)
	if !started {
		t.Fatal("tryStartTicket 应成功")
	}

	sl.mu.Lock()
	tk := roundTicket{}
	ok := e.roundRegister(rd, &tk, 7, "https://a.example", gen, 0, 0)
	sl.mu.Unlock()
	if !ok || !tk.isBound() || tk.member.baseURL != "https://a.example" || tk.member.gen != gen {
		t.Fatalf("首次注册失败: ok=%v tk=%+v", ok, tk)
	}

	// 第二次注册：必须是 false，且 members 中仍是最初的 baseURL/gen。
	sl.mu.Lock()
	tk2 := roundTicket{}
	ok2 := e.roundRegister(rd, &tk2, 7, "https://b.example", gen+99, 0, 0)
	sl.mu.Unlock()
	if ok2 {
		t.Fatal("同一 Node 第二次 roundRegister 必须被拒绝")
	}
	if tk2.isBound() {
		t.Fatal("被拒绝的注册不得绑定票据")
	}
	rd.barrier.Lock()
	m := rd.members[7]
	rd.barrier.Unlock()
	if m.baseURL != "https://a.example" || m.gen != gen {
		t.Fatalf("重复注册覆盖了已注册成员: %+v", m)
	}
	if len(rd.members) != 1 {
		t.Fatalf("Node 单票：members 只应有 1 个 Node 键，实际 %d", len(rd.members))
	}

	// 另一个 Node 仍可注册（不同 Node 不冲突）。
	sl2 := e.slots.get(8)
	gen2, _, _ := sl2.tryStartTicket(3)
	sl2.mu.Lock()
	tk3 := roundTicket{}
	ok3 := e.roundRegister(rd, &tk3, 8, "https://c.example", gen2, 0, 0)
	sl2.mu.Unlock()
	if !ok3 || len(rd.members) != 2 {
		t.Fatalf("不同 Node 应能各自注册: ok=%v members=%d", ok3, len(rd.members))
	}

	// seal 后任何注册都拒绝。
	e.roundSeal(rd)
	sl.mu.Lock()
	tk4 := roundTicket{}
	ok4 := e.roundRegister(rd, &tk4, 7, "https://d.example", gen, 0, 0)
	sl.mu.Unlock()
	if ok4 {
		t.Fatal("seal 后注册必须被拒绝")
	}
}

// T98/T40/T49 引擎层单票证据：同 Node 两个 Endpoint 不产生第二个成员键，
// 共识分母以 candidates（Node 数）为准，不随 Endpoint 数增加。
func TestT98_EndpointsDoNotIncreaseRoundMembers(t *testing.T) {
	e := New(nil)
	nodes := []store.Source{
		{ID: 1, BaseURL: "https://n1.example"},
		{ID: 2, BaseURL: "https://n2.example"},
	}
	rd := e.roundBegin(nodes)
	if rd == nil {
		t.Fatal("roundBegin 失败")
	}
	defer e.roundEnd(rd)
	if len(rd.candidates) != 2 {
		t.Fatalf("共识分母应为 2 个 Node，实际 %d", len(rd.candidates))
	}

	// 每个 Node 各自注册一次；「两个 Endpoint」在现架构里不进入 round 成员，
	// 因此重复注册（模拟第二个 Endpoint 试图注册）必须被拒，成员数恒为 2。
	for _, n := range nodes {
		sl := e.slots.get(n.ID)
		gen, _, _ := sl.tryStartTicket(3)
		sl.mu.Lock()
		tk := roundTicket{}
		if !e.roundRegister(rd, &tk, n.ID, n.BaseURL, gen, 0, 0) {
			sl.mu.Unlock()
			t.Fatalf("Node %d 首次注册失败", n.ID)
		}
		sl.mu.Unlock()
		// 同 Node 第二次（第二个 Endpoint 载体）不得成为新票。
		sl.mu.Lock()
		tk2 := roundTicket{}
		dup := e.roundRegister(rd, &tk2, n.ID, n.BaseURL+"/other", gen, 0, 0)
		sl.mu.Unlock()
		if dup {
			t.Fatalf("Node %d 的第二个 Endpoint 不得二次注册", n.ID)
		}
	}
	rd.barrier.Lock()
	count := len(rd.members)
	rd.barrier.Unlock()
	if count != 2 {
		t.Fatalf("Node 单票：members=2，实际 %d（Endpoint 不得增票）", count)
	}
}
