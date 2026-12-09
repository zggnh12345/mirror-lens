# G6 3.5.28 性能与可用性实测

generated_at=2026-12-10T05:06:09+08:00
executor=implementation agent (gap-closing pass, 2026-12-10)
code_sha=c4955334cac0bfce49cd7df3326007815028a7d1
document_head_at_start=edbd05b64bab0cf8652497507af833fa66f9223f

## basis

任务书 §11 G6 性能与可用性。Endpoint/UI 要求：批量 1/2/16 Endpoint 耗时、有/无 Realm 行、有历史 tombstone、多请求竞争 BEGIN IMMEDIATE、锁等待与失败率、UI 首屏渲染与接口请求、不得牺牲事务正确性换性能。FakeIP 只形成预期指标与基线计划，不做生产性能承诺。

## environment

code_sha=c4955334cac0bfce49cd7df3326007815028a7d1
go=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go/bin/go (go1.27.3 linux/amd64)
GOTOOLCHAIN=local CGO_ENABLED=0 TMPDIR=/tmp
harness=/opt/data/cache/scratch/ml3528-g6-gapclose-20261210/internal/store/g6_3528_gapclose_test.go
harness_sha256=df5813c8ab75f188717df95e693207c48167eeccee7a861fd586df4a44faf743
harness 只存在于临时 detached worktree（HEAD=c495533），G8 清理时移除，不进入产品代码。

## command_store

$ go test ./internal/store -run TestG6_3528_ -count=1 -v -timeout=15m
exit_code=0
（首次运行暴露两处 harness 断言问题：tag 含下划线被 Host 校验拒、退役计数含 AddSource 初始 Endpoint 共 17 行；均为测试脚手架问题，已修正后重跑全绿，未改动产品代码。）

## result_batch_matrix

    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=no_realm n=1 reps=9 min_us=521 p50_us=535 p95_us=838 max_us=1856 mean_us=721
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=no_realm n=2 reps=9 min_us=651 p50_us=751 p95_us=1248 max_us=2263 mean_us=981
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=no_realm n=16 reps=9 min_us=1431 p50_us=1940 p95_us=2798 max_us=3522 mean_us=2134
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=with_realm n=1 reps=9 min_us=532 p50_us=708 p95_us=1107 max_us=1446 mean_us=823
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=with_realm n=2 reps=9 min_us=579 p50_us=595 p95_us=671 max_us=840 mean_us=630
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=with_realm n=16 reps=9 min_us=1394 p50_us=1462 p95_us=1903 max_us=2258 mean_us=1589
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=tombstone n=1 reps=9 min_us=609 p50_us=642 p95_us=799 max_us=861 mean_us=681
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=tombstone n=2 reps=9 min_us=675 p50_us=718 p95_us=742 max_us=1682 mean_us=814
    g6_3528_gapclose_test.go:132: G6_MATRIX scenario=tombstone n=16 reps=9 min_us=1540 p50_us=1558 p95_us=4318 max_us=8421 mean_us=2672

## result_contention_and_correctness

    g6_3528_gapclose_test.go:198: G6_CONTENTION workers=8 rounds=25 ops=200 errors=0 fail_rate=0.000000 total_ms=71 throughput=2780.9 p50_us=2163 p95_us=5859 max_us=10738
    g6_3528_gapclose_test.go:202: G6_CORRECTNESS nodes_verified=8 gen_increment=25 final_sni_verified=true lost_updates=0 partial_commits=0

## command_ui

$ python3 /opt/data/cache/scratch/ml3528-gapclose-20261210/g6_ui_timing.py
exit_code=0
发布二进制 /opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens-3.5.28-final，端口 18752，3 个源，20 轮 × 6 个首屏请求。按入口默认 IP 5 req/s 令牌补充速度取样（间隔 0.22s）；首轮未节流时 120 请求中 64 个 429（IPBurst=60），属限流而非功能失败，已按令牌速度重测。

## result_ui_api

G6_UI_SETUP sources=3 csrf_len=64 setup_rc=0
G6_UI_API GET / n=20 codes=[200] p50_ms=2.053 p95_ms=3.147 max_ms=3.147
G6_UI_API GET /api/me n=20 codes=[200] p50_ms=2.130 p95_ms=2.406 max_ms=2.406
G6_UI_API GET /api/sources n=20 codes=[200] p50_ms=11.900 p95_ms=45.953 max_ms=45.953
G6_UI_API GET /api/sources/27/endpoints n=20 codes=[200] p50_ms=6.419 p95_ms=20.356 max_ms=20.356
G6_UI_API GET /api/sources/28/endpoints n=20 codes=[200] p50_ms=7.805 p95_ms=11.284 max_ms=11.284
G6_UI_API GET /api/sources/29/endpoints n=20 codes=[200] p50_ms=7.874 p95_ms=10.495 max_ms=10.495
G6_UI_BAD_BODIES []
G6_UI_TOTAL requests=120 failures=0 fail_rate=0.000000 rounds=20
G6_UI_SEQUENCE sum_of_mean_ms=41.915

## result_browser_first_screen

真实浏览器（browser_exec，Chromium）加载 http://127.0.0.1:18756/，标题「设置账号 · Mirror Lens」：
BROWSER_FIRST_SCREEN={"title": "设置账号 · Mirror Lens", "responseEnd_ms": 6.3, "domContentLoaded_ms": 14.3, "loadEnd_ms": 23.5, "paints": [], "resourceCount": 2, "bodyBytes": 1857}
资源 2 个、HTML body 1857 字节；paints 列表为空（无头模式 Paint Timing 未上报），故以 responseEnd/DCL/loadEnd 作为首屏渲染证据，不伪造 FCP 数值。

## fakeip_baseline_plan

FakeIP 前期准备（§11）：不产生生产性能数据。预期指标与基线计划：
- Resolver：单次查询 P50/P95/P99、超时率、FakeIP4/FakeIP6 分类正确率；基线为隔离 DNS 环境下的 mock Resolver，独立授权实施后采集。
- Dial：连接建立 P50/P95、失败率、池复用率；基线按每种 Transport 分开记录，不与公网 Dial 混算。
- 不得把 httptest/隔离模拟结果写成真实环境通过；生产数据必须等独立授权且隔离网络就绪后采集。
- 本次只登记指标定义，不承诺数值、不设性能门禁。

## conclusion

G6_ENDPOINT_UI=PASS：矩阵 9 场景（3 scenario × 1/2/16）全部完成并断言 active 集合与 derived 状态；并发 8×25 共 200 次 BEGIN IMMEDIATE 写，0 错误、失败率 0，逐 Node 校验 gen 增量与最终 SNI，无丢失更新/部分提交。G6_UI=PASS：120 首屏请求全 200、0 失败，真实浏览器 loadEnd 23.5ms。G6_FAKEIP=BASELINE_PLAN_ONLY（符合 §11，非生产 PASS）。性能指标未替代安全测试，事务正确性未被牺牲。

## evidence_identity

log_path=docs/evidence/3.5.28/g6/G6-3528-PERFORMANCE.md
log_sha256_before_self_hash=52c062912784c96284a9554fcb6d257fe5bc297f6ea9e80d2322a64af4b22ebf
