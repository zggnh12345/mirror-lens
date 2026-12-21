package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// 最小推平（3.5.36）：seamless_switch 开启且请求通过 qualifyRecovery 时，
// 冷路径必须让行单流 A1（不进 tryParallel），否则并行模式下永不评估交接。
// 彻底的并行内交接统一方案见 docs/3.5.37-parallel-handover-remediation-plan.md。
func TestSeamlessHandoverCandidateGatesParallel(t *testing.T) {
	g, _, up, _, tok := newConsensusFixture(t)
	path := "/v2/library/alpine/blobs/" + up.blobDigest()
	newReq := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
		r.SetBasicAuth("x", tok)
		return r.WithContext(v2auth.WithRegistry(r.Context()))
	}
	r := newReq()
	plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := g.qualifyRecovery(r, plan); !ok {
		t.Fatal("前置条件：合法 blob GET 应通过资格校验")
	}

	// 开关关：不让行（保持原并行行为）。
	g.zeroStallHandover = false
	if g.seamlessHandoverCandidate(r, plan) {
		t.Fatal("开关关闭时不应让行并行")
	}

	// 开关开：让行单流交接，且 tryParallel 一字节不写。
	g.zeroStallHandover = true
	if !g.seamlessHandoverCandidate(r, plan) {
		t.Fatal("开关开启且资格通过时应让行单流交接")
	}
	rec := httptest.NewRecorder()
	if g.tryParallel(rec, r, plan) {
		t.Fatal("让行时 tryParallel 不应接管")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("让行时 tryParallel 不应写任何字节，实际 %d", rec.Body.Len())
	}

	// 客户端 Range：资格失效，恢复并行（谓词不成立）。
	r2 := newReq()
	r2.Header.Set("Range", "bytes=0-10")
	if g.seamlessHandoverCandidate(r2, plan) {
		t.Fatal("带 Range 时不应让行")
	}

	// Plan 被篡改：资格失效。
	bad := *plan
	bad.Repo = "other/repo"
	if g.seamlessHandoverCandidate(r, &bad) {
		t.Fatal("Plan 与 claim 不符时不应让行")
	}
}
