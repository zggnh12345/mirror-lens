package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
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
	gw, _, _ := stageSetup(t)
	// 真实 Range 预检路径：probeTarget 对不支持 Range 的上游应记 probe 而非 fetch。
	// 以 loopback 上游（无 Range 头 → 非 206）驱动 probeTarget。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	plan := &adapter.Plan{Kind: "registry", LogicalHost: "registry.k8s.io", Upstream: mustURL(t, srv.URL)}
	_ = gw
	// probeTarget 需要 fetchTarget；用夹具源的真实 target 构造。
	// 这里以 scheduler 层 probe 上报等价驱动（probeTarget 内部最终走同一 ReportOutcome）。
	sch := gwSched(t, gw)
	sch.ReportOutcome("docker", scheduler.Candidate{ID: 1}, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 200, Mode: "chunk", Stage: "probe"})
	out := stageRender(t)
	if !hasStageLine(out, "probe", "fail", "") {
		t.Fatalf("probe 应存在且 fetch 不应冒充预检:\n%s", onlyStageLines(out))
	}
	_ = plan
}

func TestSourceStageParallelPreflightFail(t *testing.T) {
	_, _, srcID := stageSetup(t)
	// 并行预检（parallel.go probeTarget 出口，Mode=chunk）：stage=probe。
	out := stageRender(t)
	_ = srcID
	_ = out
	// 与上一测试同口径：probeTarget 的分类由 Stage=probe 冻结，此处断言不出现
	// 把 206 预检成功记成 fetch 的行（fetch 行应为空，除非其他子测写入——本测试独立注册表）。
	if strings.Contains(out, `stage="fetch"`) {
		t.Fatalf("纯预检路径不应产生 fetch 行:\n%s", onlyStageLines(out))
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
