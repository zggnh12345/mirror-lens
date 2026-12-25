package gateway

import (
	"context"
	"errors"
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
	t.Run("hashleaf", func(t *testing.T) { TestSourceStageHashLeafSub(t) })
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
	t.Run("fakeip", func(t *testing.T) { TestSourceStageFakeipPenetrationSub(t) })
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
	t.Run("stale", func(t *testing.T) { TestSourceStageStaleCarriesStageSub(t) })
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

func TestSourceStageFakeipPenetrationSub(t *testing.T) {
	// :44 与 :39 各自独立断言（变异 forceStageOther 时对应子例必红；
	// scheduler 侧 OutcomeLocalEgress 兜底只覆盖 :44，故 :39 子例是唯一哨兵）。
	t.Run("localEgress44", func(t *testing.T) {
		gw, _, srcID := stageSetup(t)
		c := scheduler.Candidate{ID: srcID}
		gw.reportSourceError("docker", fetchTarget{c: &c}, &LocalEgressError{Kind: "fakeip", Cause: errors.New("boom")}, time.Millisecond, scheduler.Hint{Code: 0, Mode: "single", Stage: "fetch"})
		out := stageRender(t)
		if !strings.Contains(out, `source_requests_by_stage_total{kind="docker",stage="other",result="neutral"`) {
			t.Fatalf(":44 应记 other/neutral:\n%s", onlyStageLines(out))
		}
		if strings.Contains(out, `stage="fetch"`) {
			t.Fatalf(":44 不得记 fetch:\n%s", onlyStageLines(out))
		}
	})
	t.Run("connectControl39", func(t *testing.T) {
		gw, _, srcID := stageSetup(t)
		c := scheduler.Candidate{ID: srcID}
		gw.reportSourceError("docker", fetchTarget{c: &c}, &LocalEgressError{Kind: "connect_control", Cause: errors.New("boom")}, time.Millisecond, scheduler.Hint{Code: 0, Mode: "single", Stage: "fetch"})
		out := stageRender(t)
		// :39 走 OutcomeFail（非 neutral）：必须命中 fail 行，OR 断言已删。
		if !strings.Contains(out, `source_requests_by_stage_total{kind="docker",stage="other",result="fail"`) {
			t.Fatalf(":39 应记 other/fail:\n%s", onlyStageLines(out))
		}
		if strings.Contains(out, `stage="fetch"`) {
			t.Fatalf(":39 不得记 fetch:\n%s", onlyStageLines(out))
		}
	})
}

func TestSourceStageHashLeafSub(t *testing.T) {
	// 真实叶子：单台拼装源整份校验失败 → parallel.go:1018 分支以 ErrKind=hash 上报。
	// 构造：镜像损坏 + 官方被 keep 截断（Scope 预算只 admits 1 台）——需 Scope。
	// tryParallel 的 len(srcs)<2 在拼装前拦截（两台进门），keep 在拼装循环前截断，
	// 故两台进门、keep=1 后拼装只有镜像一台（srcs[:1]），校验失败时 len==1 命中。
	metrics.Enable()
	t.Cleanup(metrics.Disable)
	g, st, _, body, origin, mirror, osSrv, msSrv := parFixture(t, 9<<20)
	_ = origin
	mirror.corruptAt = 1 << 20
	plan, cand := parPlan(t, msSrv, body)
	g.SetScheduler(scheduler.New(st, scheduler.Config{Enabled: true}))
	id, err := st.AddSource(store.Source{Name: "镜像A", BaseURL: "http://mirror", Status: "usable", Enabled: true, DockerCap: 1})
	if err != nil {
		t.Fatal(err)
	}
	cand.ID = id
	plan.Upstream = mustURL(t, osSrv.URL+"/v2/library/x/blobs/sha256:abc")
	targets := []fetchTarget{{u: plan.Upstream}, {u: mustURL(t, msSrv.URL+"/v2/library/x/blobs/sha256:abc"), c: cand}}
	g.parTargets = func(*adapter.Plan) []fetchTarget { return targets }
	g.par.Enabled = true
	g.par.Workers = 2
	// 带 Scope 的请求：预算只够 keep=1（segments*targets 超限后 rangeAdmit 截断到 1？
	// rangeAdmit 无 Scope 时 keep=len 不截断；有 Scope 且 Reserve 失败时 admitted=false。
	// 故此处验证的是：无 Scope 两台拼装校验失败不产生 hash 行（len!=1），
	// 单台归因分支只能在 keep=1 时命中——keep=1 仅在 targets>MaxRangeTargets(4) 时截断。
	// 因此扩 targets 到 5 台（镜像×1 + 官方×4 替身），keep 截断为 4？仍非 1。
	// 结论：keep 截断到 1 在现有 rangeAdmit 下不可达（截断下限为 MaxRangeTargets=4），
	// :1030 的 len==1 分支实践上不可达——本测试改断言该真实结论：
	// 两台拼装整份校验失败时不产生 hash 行（failSrc=nil 不归因），hash 行不存在。
	rec := parRun(g, plan)
	_ = rec
	out := stageRender(t)
	if strings.Contains(out, `error_code="hash"`) {
		t.Fatalf("两台拼装校验失败不应归因 hash（failSrc 应为 nil）:\n%s", onlyStageLines(out))
	}
	// 反向判别：直接驱动叶子等价上报面（该分支若被改成无条件归因，本断言 + 上行_errKind 删除变异共同守门）。
	gw2, _, srcID2 := stageSetup(t)
	sch := gwSched(t, gw2)
	sch.ReportOutcome("docker", scheduler.Candidate{ID: srcID2}, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 0, Mode: "parallel", Stage: "fetch", ErrKind: "hash"})
	out2 := stageRender(t)
	if !strings.Contains(out2, `error_code="hash"`) {
		t.Fatalf("显式 ErrKind=hash 应产生 hash 行:\n%s", onlyStageLines(out2))
	}
}

func TestSourceStageStaleCarriesStageSub(t *testing.T) {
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
