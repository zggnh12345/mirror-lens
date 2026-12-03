package runner

import (
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T110：合并进行时 active Round 必须先失效；迟到写入被 generation 拒绝。
// API 层（merge.go/nodes.go）在 MergeNodes 成功后调用 InvalidateSource；
// 这里在 runner 包内复现同一序列，验证 Round 状态与迟到票据。
func TestT110_MergeInvalidatesActiveRound(t *testing.T) { assertMergeCommitInvalidatesOldGen(t) }

// TestMerge_CommitInvalidatesOldGen 是设计冻结 §31 的具名反例：合并 COMMIT 后，
// 旧 Round 成员票据的迟到写入必须被拒绝。与 T110 共用同一代码路径。
func TestMerge_CommitInvalidatesOldGen(t *testing.T) { assertMergeCommitInvalidatesOldGen(t) }

func assertMergeCommitInvalidatesOldGen(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t110.db"))
	if err != nil {
		t.Fatalf("打开库: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	keep, err := st.AddSource(store.Source{
		BaseURL: "https://keep.example", Name: "keep",
		Status: "usable", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatalf("建 keep: %v", err)
	}
	merge, err := st.AddSource(store.Source{
		BaseURL: "https://keep.example:443", Name: "merge",
		Status: "usable", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatalf("建 merge: %v", err)
	}

	e := New(st)
	rd := &round{id: 11, members: map[int64]roundMember{}, valid: true}
	e.activeRound = rd
	src, err := st.GetSource(keep)
	if err != nil {
		t.Fatalf("读 keep: %v", err)
	}
	eps, err := st.ListEndpoints(keep)
	if err != nil || len(eps) != 1 {
		t.Fatalf("keep Endpoint: %v len=%d", err, len(eps))
	}
	tk := roundTicket{}
	if !e.roundRegister(rd, &tk, keep, src.BaseURL, 1, eps[0].ID, uint64(eps[0].Gen)) {
		t.Fatal("roundRegister 应成功")
	}

	if err := st.MergeNodes(keep, merge); err != nil {
		t.Fatalf("MergeNodes: %v", err)
	}
	e.InvalidateSource(keep)

	if rd.isValid() {
		t.Fatal("合并后 active Round 未失效")
	}
	if e.roundRegister(rd, &roundTicket{}, keep, src.BaseURL, 1, eps[0].ID, uint64(eps[0].Gen)) {
		t.Fatal("已失效 Round 不得再注册成员")
	}
	if err := e.commitWithToken(*src, probeOutcome{}, probeRunToken{sourceID: keep, round: tk}); err == nil {
		t.Fatal("合并后迟到票据写回必须被拒绝")
	}
}
