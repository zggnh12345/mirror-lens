package runner

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// G3 P0：Round 票据必须携带 Endpoint 身份；Endpoint 停用/退役（bump gen）
// 后，旧票据在写库前必须被拒绝，不能把结果写回已失效 Endpoint。
func TestRoundTicketEndpointIdentityAndStaleReject(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "round-ep.db"))
	if err != nil {
		t.Fatalf("打开库: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.AddSource(store.Source{
		BaseURL: "https://round-ep.example", Name: "round-ep",
		Status: "usable", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatalf("建源: %v", err)
	}
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatalf("读源: %v", err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
	}
	epID, epGen := eps[0].ID, eps[0].Gen

	// 候选 origin 能精确解析到 Endpoint 身份。
	gotID, gotGen, err := st.EndpointIdentity(id, src.BaseURL)
	if err != nil || gotID != epID || gotGen != epGen {
		t.Fatalf("EndpointIdentity=(%d,%d,%v)，期望 (%d,%d)", gotID, gotGen, err, epID, epGen)
	}

	e := New(st)
	rd := &round{id: 7, members: map[int64]roundMember{}, valid: true}
	e.activeRound = rd
	tk := roundTicket{}
	if !e.roundRegister(rd, &tk, id, src.BaseURL, 1, epID, uint64(epGen)) {
		t.Fatal("roundRegister 应成功")
	}
	if tk.member.endpointID != epID || tk.member.endpointGen != uint64(epGen) {
		t.Fatalf("票据未携带 Endpoint 身份: %+v", tk.member)
	}

	// 停用 Endpoint → gen+1；旧票据提交必须被拒绝。
	if err := st.SetEndpointEnabled(epID, false); err != nil {
		t.Fatalf("停用 Endpoint: %v", err)
	}
	err = e.commitWithToken(*src, probeOutcome{}, probeRunToken{sourceID: id, round: tk})
	if err == nil || !strings.Contains(err.Error(), "已失效") {
		t.Fatalf("旧票据应被拒绝，得到 err=%v", err)
	}
}

// 同 Node 两个 Endpoint 时，候选 origin 必须解析到各自 Endpoint，不得猜测。
func TestEndpointIdentityTwoEndpointsNoGuess(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "round-ep2.db"))
	if err != nil {
		t.Fatalf("打开库: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.AddSource(store.Source{
		BaseURL: "https://first.example", Name: "two-ep",
		Status: "usable", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatalf("建源: %v", err)
	}
	second, err := st.AddEndpoint(id, "https://second.example", "")
	if err != nil {
		t.Fatalf("加第二 Endpoint: %v", err)
	}
	eps, _ := st.ListEndpoints(id)
	if len(eps) != 2 {
		t.Fatalf("应有 2 个 Endpoint，得到 %d", len(eps))
	}
	// 每个 origin 都能唯一解析；未知 origin 在有多个候选时必须报错。
	for _, ep := range eps {
		got, _, err := st.EndpointIdentity(id, ep.Origin)
		if err != nil || got != ep.ID {
			t.Fatalf("origin %s 解析为 %d,%v，期望 %d", ep.Origin, got, err, ep.ID)
		}
	}
	if _, _, err := st.EndpointIdentity(id, "https://unknown.example"); err == nil {
		t.Fatal("未知 origin 且存在多 Endpoint 时必须报错，不得猜测")
	}
	_ = second
}
