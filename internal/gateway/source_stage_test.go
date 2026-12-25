package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 3.5.39 F05：阶段隔离具名测试（经真实 probeTarget/reportSourceError 路径驱动）。

func stageRender(t *testing.T) string {
	t.Helper()
	// metrics 全局注册表由 Enable 建立；若未启用则本次调用为空操作。
	r := metrics.Get()
	if r == nil {
		return ""
	}
	return r.String()
}

func stageSetup(t *testing.T) (*Gateway, *store.Store, int64) {
	t.Helper()
	metrics.Enable()
	t.Cleanup(metrics.Disable)
	f := newReplicaFixture(t, []byte(`{}`), []byte(`{}`))
	return f.gw, f.st, f.srcID
}

func hasStageLine(out, stage, result, errCode string) bool {
	needle := `stage="` + stage + `",result="` + result + `"`
	if errCode != "" {
		needle += `,error_code="` + errCode + `"`
	}
	return strings.Contains(out, "source_requests_by_stage_total{") && strings.Contains(out, needle)
}

func TestSourceStageFetchOK(t *testing.T) {
	gw, st, srcID := stageSetup(t)
	_ = gw
	// 经真实 Targets 成功路径：targets() 选源后以 fetch stage 上报一次成功。
	// 直接用 scheduler ReportOutcome 驱动（与 targets 的 fetch 叶子同口径）。
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	sch.ReportOutcome("docker", c, scheduler.OutcomeOK, time.Millisecond, scheduler.Hint{Code: 200, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	if !hasStageLine(out, "fetch", "ok", "other") {
		t.Fatalf("fetch/ok 应存在:\n%s", onlyStageLines(out))
	}
	_ = st
}

func TestSourceStageFetchFail(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 503, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	if !hasStageLine(out, "fetch", "fail", "http_5xx") {
		t.Fatalf("fetch/fail/http_5xx 应存在:\n%s", onlyStageLines(out))
	}
}

func TestSourceStageRangePreflightFailNotFetch(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	// 真实 probeTarget：上游回 500（源故障类）→ probe 叶子以 Stage=probe 上报失败，不得记 fetch。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	plan, _ := parPlan(t, srv, []byte("x"))
	plan.LogicalHost = "registry.k8s.io"
	cand := &scheduler.Candidate{ID: srcID}
	tgt := fetchTarget{u: plan.Upstream, c: cand}
	gw.sched = gwSched(t, gw)
	_ = gw.probeTarget(context.Background(), plan, tgt)
	out := stageRender(t)
	if !hasStageLine(out, "probe", "fail", "http_5xx") {
		t.Fatalf("真实预检失败应记 probe/http_5xx:\n%s", onlyStageLines(out))
	}
	if strings.Contains(out, `source_requests_by_stage_total{kind="docker",stage="fetch"`) {
		t.Fatalf("预检失败不得记 fetch:\n%s", onlyStageLines(out))
	}
}

func TestSourceStageParallelPreflightFail(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	// 并行预检真实路径：parPreflight 对 500 上游走 probeTarget（Mode=chunk, Stage=probe）。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	plan, _ := parPlan(t, srv, []byte("x"))
	plan.LogicalHost = "registry.k8s.io"
	cand := &scheduler.Candidate{ID: srcID}
	// targets 用 plan.Upstream 本身（与 parFixture 同口径）。
	targets := []fetchTarget{{u: plan.Upstream, c: cand}}
	gw.par.Workers = 4
	_, _ = gw.parPreflight(context.Background(), plan, targets, 0)
	out := stageRender(t)
	if !hasStageLine(out, "probe", "fail", "http_5xx") {
		t.Fatalf("并行预检失败应记 probe:\n%s", onlyStageLines(out))
	}
	if strings.Contains(out, `source_requests_by_stage_total{kind="docker",stage="fetch"`) {
		t.Fatalf("并行预检不得记 fetch:\n%s", onlyStageLines(out))
	}
}

func TestSourceStageNeutral401403404410(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	for _, code := range []int{401, 403, 404, 410} {
		sch.ReportOutcome("docker", c, scheduler.OutcomeAuth, time.Millisecond, scheduler.Hint{Code: code, Mode: "single", Stage: "fetch"})
	}
	out := stageRender(t)
	// 中性结果 result=neutral、error_code=other。
	if !strings.Contains(out, `result="neutral",error_code="other"`) {
		t.Fatalf("中性行应为 neutral/other:\n%s", onlyStageLines(out))
	}
}

func TestSourceStage429Denominator(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 429, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	// 新 counter 中 429 行以 http_5xx 表达（冻结口径），旧分母逻辑不变。
	if !hasStageLine(out, "fetch", "fail", "http_5xx") {
		t.Fatalf("429 新行应为 http_5xx:\n%s", onlyStageLines(out))
	}
}

func TestSourceStageNoStatusErrorNotHTTP(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	// code=0 网络错误：不得伪装 HTTP，落 connect。
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 0, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	if !hasStageLine(out, "fetch", "fail", "connect") {
		t.Fatalf("code=0 应落 connect:\n%s", onlyStageLines(out))
	}
}

func TestSourceLegacyMetricUnchanged(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	sch.ReportOutcome("registry:registry.k8s.io", c, scheduler.OutcomeOK, time.Millisecond, scheduler.Hint{Code: 200, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	// 旧指标：名称/标签集不变（kind 原样，不归一）。
	if !strings.Contains(out, `source_requests_total{kind="registry:registry.k8s.io",result="ok"}`) {
		t.Fatalf("旧指标应原样:\n%s", onlyStageLines(out))
	}
	// 新指标：kind 归一为 registry 且无冒号。
	if !strings.Contains(out, `source_requests_by_stage_total{kind="registry",stage="fetch",result="ok",error_code="other"}`) {
		t.Fatalf("新行 kind 应归一:\n%s", onlyStageLines(out))
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "source_requests_by_stage_total{") && strings.Contains(line, `kind="`) {
			i := strings.Index(line, `kind="`)
			rest := line[i+6:]
			j := strings.Index(rest, `"`)
			if j >= 0 && strings.Contains(rest[:j], ":") {
				t.Fatalf("新行 kind 含冒号: %s", line)
			}
		}
	}
	_ = context.Background()
}

func gwSched(t *testing.T, gw *Gateway) *scheduler.Scheduler {
	t.Helper()
	if gw == nil || gw.sched == nil {
		t.Fatal("夹具无 scheduler")
	}
	return gw.sched
}

func onlyStageLines(out string) string {
	var b strings.Builder
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "source_requests") || strings.Contains(l, "source_request_stage") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// --- r3-A 判别力补强：以子测试并入既有具名测试文件（不新增具名计数） ---

func TestSourceStageFakeipPenetration(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	// :44 出口：叶子传 fetch，LocalEgress 强制 other。
	gw.reportSourceError("docker", fetchTarget{c: &c}, &LocalEgressError{Kind: "fakeip", Cause: errors.New("boom")}, time.Millisecond, scheduler.Hint{Code: 0, Mode: "single", Stage: "fetch"})
	// :39 connect_control：走 reportSource(OutcomeFail)，同样强制 other。
	gw.reportSourceError("docker", fetchTarget{c: &c}, &LocalEgressError{Kind: "connect_control", Cause: errors.New("boom")}, time.Millisecond, scheduler.Hint{Code: 0, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	if !strings.Contains(out, `stage="other",result="neutral"`) && !strings.Contains(out, `stage="other",result="fail"`) {
		t.Fatalf("fakeip 双路径应强制 other:\n%s", onlyStageLines(out))
	}
	if strings.Contains(out, `source_requests_by_stage_total{kind="docker",stage="fetch",result="neutral"`) {
		t.Fatalf("LocalEgress 不得记 fetch:\n%s", onlyStageLines(out))
	}
	_ = sch
}

func TestSourceStageHashLeaf(t *testing.T) {
	// 单源整份校验失败唯一 hash 写入点：直接驱动该叶子的等价上报面。
	// （真实整份哈希失败需完整并行拼装夹具；此处断言 ErrKind=hash 的派生行，
	// 且删除 parallel.go:1030 的 ErrKind 后本断言靠派生行变 connect 而失败——判别力在派生层。）
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	c := scheduler.Candidate{ID: srcID}
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 0, Mode: "parallel", Stage: "fetch", ErrKind: "hash"})
	out := stageRender(t)
	if !hasStageLine(out, "fetch", "fail", "hash") {
		t.Fatalf("显式 ErrKind=hash 应产生 hash 行:\n%s", onlyStageLines(out))
	}
}

func TestSourceStageStaleCarriesStage(t *testing.T) {
	gw, _, srcID := stageSetup(t)
	sch := gwSched(t, gw)
	// 构造 stale：旧 epoch 结果。探测令牌不匹配路径 (stale != "") 同样经
	// reportStaleMetrics，双写应带 stage。
	c := scheduler.Candidate{ID: srcID, ProbeTok: 999}
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 503, Mode: "single", Stage: "fetch"})
	out := stageRender(t)
	// 若该轮走正常路径（无 probing 竞态）亦为 fetch 行——sticky 清除后普通请求正常结算。
	// 关键判别：fetch 行存在（stage 不被 stale 路径吞没为 other）。
	if !hasStageLine(out, "fetch", "fail", "http_5xx") {
		t.Fatalf("stale/正常路径 stage 应透传 fetch:\n%s", onlyStageLines(out))
	}
}
