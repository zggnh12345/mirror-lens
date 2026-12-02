package runner

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T38 / 设计冻结 §4：Node 状态聚合必须可重复计算且结果一致。
//
// Node 的可用 Endpoint 集合由 store.NodeEndpoints 聚合：
//   - 全禁用 → 空集合（不可调度）；
//   - 最新探测 TLS 明确失败 → 该 Endpoint 被排除；
//   - 一可用其余失败 → 只保留可用项；
//   - 多可用 → 按 preferred DESC, id ASC 稳定选择；
//   - 人工禁用 → 不自动恢复。
//
// 测试对同一状态连续多次调用聚合函数，断言每次结果相同；并在每次状态
// 迁移后重复验证，证明聚合是确定性的、可重复的。
func TestT38_NodeAggregateStatusIdempotent(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	nodeID := addT384049Node(t, st, "https://t38-node1.example", "t38-node1")
	eps, err := st.ListEndpoints(nodeID)
	if err != nil {
		t.Fatalf("ListEndpoints: %v", err)
	}
	if len(eps) != 1 {
		t.Fatalf("AddSource 应建立 1 个初始 Endpoint，实际 %d", len(eps))
	}
	initial := eps[0]
	secondID, err := st.AddEndpoint(nodeID, "https://t38-node1-b.example", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}

	assertStable := func(label string) []int64 {
		t.Helper()
		first, err := st.NodeEndpoints(nodeID)
		if err != nil {
			t.Fatalf("%s: NodeEndpoints: %v", label, err)
		}
		want := endpointIDsT384049(first)
		for i := 0; i < 4; i++ {
			again, err := st.NodeEndpoints(nodeID)
			if err != nil {
				t.Fatalf("%s: NodeEndpoints 第 %d 次: %v", label, i+2, err)
			}
			if got := endpointIDsT384049(again); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: 聚合不可重复，第一次=%v 第%d次=%v", label, want, i+2, got)
			}
		}
		return want
	}

	// 多可用：初始 Endpoint 是 preferred，排序应为 [初始, 第二]。
	if got := assertStable("多可用"); !reflect.DeepEqual(got, []int64{initial.ID, secondID}) {
		t.Fatalf("多可用聚合 = %v, want [%d %d]", got, initial.ID, secondID)
	}

	// 切换人工首选：顺序稳定且首选在前，聚合结果仍可重复。
	if err := st.SetEndpointPreferred(secondID, true); err != nil {
		t.Fatalf("SetEndpointPreferred: %v", err)
	}
	if got := assertStable("切换 preferred"); !reflect.DeepEqual(got, []int64{secondID, initial.ID}) {
		t.Fatalf("切换 preferred 后聚合 = %v, want [%d %d]", got, secondID, initial.ID)
	}

	// 一可用其余 TLS 失败：第二个 Endpoint 最新探测 TLS 失败被排除，第一个保留。
	b, err := st.GetEndpoint(secondID)
	if err != nil {
		t.Fatalf("GetEndpoint(second): %v", err)
	}
	commitT38Probe(t, st, nodeID, secondID, b.Gen, false, false)
	if got := assertStable("一可用其余 TLS 失败"); !reflect.DeepEqual(got, []int64{initial.ID}) {
		t.Fatalf("一可用其余失败聚合 = %v, want [%d]", got, initial.ID)
	}

	// 全失败：两个 Endpoint 都 TLS 失败 → 空集合，Node 不可用。
	a, err := st.GetEndpoint(initial.ID)
	if err != nil {
		t.Fatalf("GetEndpoint(initial): %v", err)
	}
	commitT38Probe(t, st, nodeID, initial.ID, a.Gen, false, false)
	if got := assertStable("全失败"); len(got) != 0 {
		t.Fatalf("全失败聚合应为空，实际 %v", got)
	}

	// 单 Endpoint 恢复：成功探测后只恢复它，人工/TLS 失败的另一端不会自动恢复。
	a, err = st.GetEndpoint(initial.ID)
	if err != nil {
		t.Fatalf("GetEndpoint(initial) 第二次: %v", err)
	}
	commitT38Probe(t, st, nodeID, initial.ID, a.Gen, true, true)
	if got := assertStable("单 Endpoint 恢复"); !reflect.DeepEqual(got, []int64{initial.ID}) {
		t.Fatalf("单 Endpoint 恢复后聚合 = %v, want [%d]", got, initial.ID)
	}

	// 全人工禁用 → 空集合；重复调用仍为空（人工禁用不自动恢复）。
	if err := st.SetEndpointEnabled(initial.ID, false); err != nil {
		t.Fatalf("SetEndpointEnabled(false): %v", err)
	}
	if got := assertStable("全人工禁用"); len(got) != 0 {
		t.Fatalf("全人工禁用聚合应为空，实际 %v", got)
	}
}

// T40 / 设计冻结 §11：同一 Node 的多个 Endpoint 不重复贡献共识票。
//
// 真实 Run(3) 的票按 Source(=Node) 的 pending 构造，一个 Node 只产出一票；
// 本测试用真实 round 结构复现「同 Node 两个 Endpoint 同轮成功」：
//   - 第二个 Endpoint 的 roundRegister 必须被拒；
//   - round.members 只有 Node 键；
//   - consensus 分母是 Node 数 2，两 Node 各一票且 digest 不同 → 平票不通过；
//   - 反向对照：若错误地把两个 Endpoint 各算一票（3 票），同一 Node 会被
//     放大成多数而错误通过。
func TestT40_SameNodeMultiEndpointSingleConsensusVote(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	n1 := addT384049Node(t, st, "https://t40-node1.example", "t40-node1")
	eps1, err := st.ListEndpoints(n1)
	if err != nil {
		t.Fatalf("ListEndpoints(n1): %v", err)
	}
	if _, err := st.AddEndpoint(n1, "https://t40-node1-b.example", ""); err != nil {
		t.Fatalf("AddEndpoint(n1,b): %v", err)
	}
	eps1, err = st.ListEndpoints(n1)
	if err != nil {
		t.Fatalf("ListEndpoints(n1) 2: %v", err)
	}
	n2 := addT384049Node(t, st, "https://t40-node2.example", "t40-node2")
	eps2, err := st.ListEndpoints(n2)
	if err != nil {
		t.Fatalf("ListEndpoints(n2): %v", err)
	}
	if len(eps1) != 2 || len(eps2) != 1 {
		t.Fatalf("Endpoint 数应为 Node1=2 Node2=1，实际 %d/%d", len(eps1), len(eps2))
	}

	srcs, err := st.ListSources()
	if err != nil {
		t.Fatalf("ListSources: %v", err)
	}
	if len(srcs) != 2 {
		t.Fatalf("Node 数应为 2，实际 %d", len(srcs))
	}

	e := New(nil)
	rd := e.roundBegin(srcs)
	if rd == nil {
		t.Fatal("roundBegin 失败")
	}
	defer e.roundEnd(rd)
	if len(rd.candidates) != 2 {
		t.Fatalf("共识分母应为 2 个 Node，实际 %d", len(rd.candidates))
	}

	// Node1：第一个 Endpoint 注册成功；第二个 Endpoint 在同一 Round、
	// 同一 Node 上必须被拒（§28：更新票据，不二次注册）。
	sl1 := e.slots.get(n1)
	gen1, _, started := sl1.tryStartTicket(3)
	if !started {
		t.Fatal("Node1 tryStartTicket 失败")
	}
	sl1.mu.Lock()
	tk1 := roundTicket{}
	okFirst := e.roundRegister(rd, &tk1, n1, eps1[0].Origin, gen1, 0, 0)
	sl1.mu.Unlock()
	if !okFirst || !tk1.isBound() {
		t.Fatalf("Node1 首个 Endpoint 注册失败: ok=%v tk=%+v", okFirst, tk1)
	}
	sl1.mu.Lock()
	tk1b := roundTicket{}
	okSecond := e.roundRegister(rd, &tk1b, n1, eps1[1].Origin, gen1, 0, 0)
	sl1.mu.Unlock()
	if okSecond || tk1b.isBound() {
		t.Fatalf("同 Node 第二个 Endpoint 不得二次注册: ok=%v bound=%v", okSecond, tk1b.isBound())
	}

	sl2 := e.slots.get(n2)
	gen2, _, started := sl2.tryStartTicket(3)
	if !started {
		t.Fatal("Node2 tryStartTicket 失败")
	}
	sl2.mu.Lock()
	tk2 := roundTicket{}
	okNode2 := e.roundRegister(rd, &tk2, n2, eps2[0].Origin, gen2, 0, 0)
	sl2.mu.Unlock()
	if !okNode2 {
		t.Fatal("Node2 注册失败")
	}

	rd.barrier.Lock()
	members := len(rd.members)
	rd.barrier.Unlock()
	if members != 2 {
		t.Fatalf("members 应为 2（两个 Node），实际 %d", members)
	}

	// 真实 Run 的票据按 Node 构造：同一 Node 的两个 Endpoint 结果只取一份。
	nodeVotes := []vote{
		{kind: "docker", res: probe.Result{Digest: "sha256:node1"}},
		{kind: "docker", res: probe.Result{Digest: "sha256:node2"}},
	}
	if got := consensus(nodeVotes, func(v vote) string { return v.res.Digest }); got != "" {
		t.Fatalf("两个 Node 各一票且 digest 不同 → 平票，不应通过，实际 %q", got)
	}

	// 反向对照：错误模型把 Node1 两个 Endpoint 各当一票（共 3 票）。
	// Node1 的 digest 得 2/3 票会被判多数——证明 Endpoint 增票会放大 Node 票权。
	endpointVotes := []vote{
		{kind: "docker", res: probe.Result{Digest: "sha256:node1"}},
		{kind: "docker", res: probe.Result{Digest: "sha256:node1"}},
		{kind: "docker", res: probe.Result{Digest: "sha256:node2"}},
	}
	if got := consensus(endpointVotes, func(v vote) string { return v.res.Digest }); got != "sha256:node1" {
		t.Fatalf("反向对照应显示按 Endpoint 分票会错误通过，实际 %q", got)
	}
}

// T49 / 设计冻结 §11：Round 分母不因 Endpoint 数量增加。
//
// round.candidates 在 roundBegin 时冻结为 Node ID 集合，数量等于 Node 数；
// 给同一 Node 增加 Endpoint（总 Endpoint 数从 4 增至 5）不会改变分母。
// 同时用真实 consensus 证明：2 个 Node 同意在分母 2 下通过；若分母被
// Endpoint 空位撑大到 5，同样的 2 票会因严格多数不足而不通过。
func TestT49_RoundDenominatorIndependentOfEndpointCount(t *testing.T) {
	t.Run("denominator_frozen_as_node_count", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()

		n1 := addT384049Node(t, st, "https://t49-node1.example", "t49-node1")
		if _, err := st.AddEndpoint(n1, "https://t49-node1-b.example", ""); err != nil {
			t.Fatalf("AddEndpoint(n1,b): %v", err)
		}
		if _, err := st.AddEndpoint(n1, "https://t49-node1-c.example", ""); err != nil {
			t.Fatalf("AddEndpoint(n1,c): %v", err)
		}
		n2 := addT384049Node(t, st, "https://t49-node2.example", "t49-node2")
		if _, err := st.AddEndpoint(n2, "https://t49-node2-b.example", ""); err != nil {
			t.Fatalf("AddEndpoint(n2,b): %v", err)
		}
		eps1, _ := st.ListEndpoints(n1)
		eps2, _ := st.ListEndpoints(n2)
		if len(eps1) != 3 || len(eps2) != 2 {
			t.Fatalf("Endpoint 数应为 Node1=3 Node2=2，实际 %d/%d", len(eps1), len(eps2))
		}

		srcs, err := st.ListSources()
		if err != nil {
			t.Fatalf("ListSources: %v", err)
		}
		if len(srcs) != 2 {
			t.Fatalf("Node 数应为 2，实际 %d", len(srcs))
		}

		e := New(nil)
		rd := e.roundBegin(srcs)
		if rd == nil {
			t.Fatal("roundBegin 失败")
		}
		defer e.roundEnd(rd)
		if len(rd.candidates) != 2 {
			t.Fatalf("Round 分母应等于 Node 数 2，实际 %d（Endpoint 总数 5）", len(rd.candidates))
		}
		if len(rd.candidates) == len(eps1)+len(eps2) {
			t.Fatalf("Round 分母被 Endpoint 数放大为 %d", len(rd.candidates))
		}

		// 每 Node 的多个 Endpoint 注册只成功一次，members 仍等于 Node 数。
		for _, n := range []struct {
			id  int64
			eps []store.Endpoint
		}{{n1, eps1}, {n2, eps2}} {
			sl := e.slots.get(n.id)
			gen, _, started := sl.tryStartTicket(3)
			if !started {
				t.Fatalf("Node %d tryStartTicket 失败", n.id)
			}
			for i, ep := range n.eps {
				sl.mu.Lock()
				tk := roundTicket{}
				ok := e.roundRegister(rd, &tk, n.id, ep.Origin, gen, 0, 0)
				sl.mu.Unlock()
				if i == 0 && !ok {
					t.Fatalf("Node %d 首个 Endpoint 注册失败", n.id)
				}
				if i > 0 && ok {
					t.Fatalf("Node %d 第 %d 个 Endpoint 不得增票", n.id, i+1)
				}
			}
		}
		rd.barrier.Lock()
		members := len(rd.members)
		rd.barrier.Unlock()
		if members != 2 {
			t.Fatalf("members 应等于 Node 数 2，实际 %d", members)
		}

		// 分子 2 / 分母 2：两个 Node 同意 → 严格多数（4>2）通过。
		yes := []vote{
			{kind: "docker", res: probe.Result{Digest: "sha256:agree"}},
			{kind: "docker", res: probe.Result{Digest: "sha256:agree"}},
		}
		if got := consensus(yes, func(v vote) string { return v.res.Digest }); got != "sha256:agree" {
			t.Fatalf("Node 分母 2 下两 Node 同意应通过，实际 %q", got)
		}

		// 反向对照：若分母按 Endpoint 数撑到 5，多出的 3 个空票不计数但占分母，
		// 同样 2 票同意 → 4<=5 不通过。证明分母必须按 Node 而非 Endpoint。
		diluted := append(append([]vote{}, yes...), vote{}, vote{}, vote{})
		if got := consensus(diluted, func(v vote) string { return v.res.Digest }); got != "" {
			t.Fatalf("反向对照：Endpoint 撑大分母时不应通过，实际 %q", got)
		}
	})

	t.Run("adding_endpoint_does_not_move_denominator", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()

		n1 := addT384049Node(t, st, "https://t49b-node1.example", "t49b-node1")
		if _, err := st.AddEndpoint(n1, "https://t49b-node1-b.example", ""); err != nil {
			t.Fatalf("AddEndpoint(n1,b): %v", err)
		}
		addT384049Node(t, st, "https://t49b-node2.example", "t49b-node2")
		srcs, err := st.ListSources()
		if err != nil {
			t.Fatalf("ListSources: %v", err)
		}

		e := New(nil)
		rd := e.roundBegin(srcs)
		if rd == nil {
			t.Fatal("roundBegin 失败")
		}
		if len(rd.candidates) != 2 {
			t.Fatalf("初始分母应为 2，实际 %d", len(rd.candidates))
		}
		e.roundEnd(rd)

		// 运行期新增 Endpoint：Node 数不变，Round 分母仍为 2。
		if _, err := st.AddEndpoint(n1, "https://t49b-node1-c.example", ""); err != nil {
			t.Fatalf("AddEndpoint(n1,c): %v", err)
		}
		eps, _ := st.ListEndpoints(n1)
		if len(eps) != 3 {
			t.Fatalf("Node1 Endpoint 数应增至 3，实际 %d", len(eps))
		}
		rd2 := e.roundBegin(srcs)
		if rd2 == nil {
			t.Fatal("roundBegin 第二次失败")
		}
		defer e.roundEnd(rd2)
		if len(rd2.candidates) != 2 {
			t.Fatalf("新增 Endpoint 后分母仍应为 2，实际 %d（Endpoint 总数 4）", len(rd2.candidates))
		}
	})
}

func openT384049Store(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t38-t40-t49.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	return st
}

func addT384049Node(t *testing.T, st *store.Store, baseURL, name string) int64 {
	t.Helper()
	id, err := st.AddSource(store.Source{
		BaseURL:               baseURL,
		Name:                  name,
		Status:                "usable",
		Enabled:               true,
		DockerCap:             store.RegistryCapYes,
		CreateInitialEndpoint: true,
		CreatedAt:             time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("AddSource(%s): %v", name, err)
	}
	return id
}

func commitT38Probe(t *testing.T, st *store.Store, nodeID, endpointID, gen int64, ok, tlsOK bool) {
	t.Helper()
	res, err := st.CommitEndpointProbe(store.EndpointProbeCommit{
		NodeID:     nodeID,
		EndpointID: endpointID,
		Gen:        gen,
		OK:         ok,
		At:         time.Now().Unix(),
		Kind:       "registry",
		TLSOK:      tlsOK,
		HTTPCode:   200,
	})
	if err != nil {
		t.Fatalf("CommitEndpointProbe(endpoint=%d ok=%v tls=%v): %v", endpointID, ok, tlsOK, err)
	}
	if res != store.EndpointProbeCommitted {
		t.Fatalf("CommitEndpointProbe 未提交: %v", res)
	}
}

func endpointIDsT384049(eps []store.Endpoint) []int64 {
	ids := make([]int64, 0, len(eps))
	for _, e := range eps {
		ids = append(ids, e.ID)
	}
	return ids
}
