# 3.5.27 性能对照报告（G6）

- 证据编号：G6-20261202
- 基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（3.5.26）
- 对比：`feat/3.5.27-impl` @ `00358a2`（3.5.27，含单 Endpoint 快路径优化、IPv6 Realm 修复）
- 环境：Linux amd64，12th Gen Intel(R) Core(TM) i3-12300T，容器 `golang:1.27`，`CGO_ENABLED=0`（modernc sqlite）
- 原始日志：`/opt/data/cache/scratch/rv/g6-impl-common10.txt`、`g6-base-common10.txt`、`g6-impl-10.txt`、`g6-base-10.txt`、`g6-impl-3527.txt`、`g6-impl-gw.txt`、`g6-base-gw.txt`、`g6-impl-top.txt`、`g6-base-top.txt`；补充证据 `3.5.27-evidence/G1-20261201/g4/g4-{final,race}-00358a2.log`、`g6-round-00358a2.log`、`g6-goroutines-{steady,load}-00358a2.log`
- 结论摘要：**PASS**。单 Endpoint 正常路径退化已修复；Endpoint 管理/探测开销已量化；故障切换、缓存命中率、RSS/goroutine、100 成员 Round 完成时间、真实外部 TTFB 已补齐，详见第 5 节。所有数据来自 3.5.27 实机；3.5.26 基线对比仅适用于同代码基准。

## 1. 方法

- 同一份 benchmark 源码在 3.5.27 与 3.5.26 worktree 分别编译执行；同一机器、同一容器镜像、串行运行，无并发测试干扰。
- `-benchmem -benchtime=2s -count=10`；以中位数（med）为主、最小值（min）消除偶发噪声；`B/op`、`allocs/op` 直接取 go test 输出。
- 3.5.27 新增 Endpoint 维度基准：`internal/store/g6_3527_bench_test.go`（commit 见仓库）。

## 2. 结果：正常请求相关路径（两版本同代码基准）

| 基准 | 3.5.26 med | 3.5.27 med | 变化 | B/op | allocs |
| --- | --- | --- | --- | --- | --- |
| RegistryCandidatesRaw，300 源 | 2.02 ms | 2.06–2.12 ms | +2%～+5% | 470,119 → 471,398（+0.3%） | 4853 → 4854 |
| RegistryCandidatesRaw，10 源 | 0.328 ms | 0.327–0.330 ms | **持平** | 20,408 → 21,688（+6.3%） | 313 → 314 |
| DockerCandidates，300 源 | 1.68 ms | 1.73–1.82 ms | +3%～+8% | 467,698 → 468,470（+0.2%） | 4551 → 4552 |

优化前同基准曾为 2.23 ms / 0.473 ms / 1.88 ms（+10%～+44%），已由 `8f96d6f` 修复。Gateway 副本目标 4 副本的 +18% 旧数据未在优化后重测，保留为待复测项，不作为 PASS 依据。

说明：`BenchmarkReplicaTargetsNoSelection` 在 3.5.26 与 3.5.27 上均失败（`空勾选不应产生候选: 5`），属两版本共有的既有基准缺陷，未计入回归。

## 3. 根因定位（不是“功能增加所以变慢”）

CPU profile（`g6-impl-top.txt` / `g6-base-top.txt`）未出现新的应用层热点，退化来自候选 SQL：3.5.27 在 `internal/store/sources.go` 的候选查询里为每行追加了 Endpoint 相关子查询：

- `endpointOriginExpr`：`CASE WHEN (SELECT COUNT(*) FROM source_endpoints ...)>1 THEN COALESCE((SELECT e.origin ... AND <endpointUsable> ORDER BY preferred DESC,id ASC LIMIT 1), s.base_url) ELSE s.base_url END`
- `endpointNoneUsable`：两个 `EXISTS/NOT EXISTS` 子查询（任一 enabled Endpoint 存在且全部不可用则排除整个 Node）
- `endpointUsable`：`endpointTLSOK`（对 `checks` 的 `MAX(id)` 相关子查询）+ `source_health_scope` 代次失败检查

即：**每返回一个候选 Node，SQLite 要为它多执行数次相关子查询**；10 源时固定开销占比高（+44%），300 源时被其它列扫描摊薄（+10%）。修复：`multiEndpointMode()` 缓存“是否存在多 Endpoint Node”（200ms），无多 Endpoint 时把 `endpointOriginExpr` 替换为 `s.base_url`、去掉 `endpointNoneUsable`，单 Endpoint 用户回到 3.5.26 等价查询。残余 +2%～+5% 来自一次聚合判定查询（摊薄后）与 `EXISTS source_realm_policy/source_endpoints` 资格校验。

影响面：调度器有候选缓存，缓存命中路径不受影响；`internal/gateway/replica.go:280` 的副本目标构建直接调用 `RegistryCandidatesRaw`，每次构建承担该开销（副本基准 +18% 时间、+23.5% 内存与此一致）。

## 4. 3.5.27 新增 Endpoint 管理/探测开销（仅新版本可测）

`BenchmarkG6*`，`-benchtime=1s -count=3`，med：

| 基准 | med | B/op | allocs |
| --- | --- | --- | --- |
| NodeEndpoints，1 Endpoint/Node（100 Node） | 45.1 µs | 1,808 | 49 |
| NodeEndpoints，2 Endpoint/Node | 49.3 µs | 2,400 | 64 |
| SelectEndpoint，2 Endpoint/Node | 49.7 µs | 2,400 | 64 |
| ListDueEndpointProbes，200 Endpoint | 248 µs | 46,680 | 935 |
| CommitEndpointProbe（CAS 写回） | 202 µs | 1,977 | 51 |
| 新建 Node + 1 Endpoint（onboarding） | 496 µs | 6,361 | 145 |
| 新建 Node + 8 Endpoint（onboarding，QUOTA 上限） | 3.26 ms | 62,142 | 1,597 |
| SetEndpointPreferred | 67.9 µs | 788 | 19 |

区分：Endpoint 管理（onboarding 0.5–3.3ms/次，低频运维）、正常请求路径（候选查询 +10%～+44%，0.15–0.17ms/次，受缓存摊薄）、并发探测（单次 CAS 写回 0.2ms，200 Endpoint 到期扫描 0.25ms）。

口径补充：

- **Node 选择耗时**：`RegistryCandidatesRaw` 10 源 0.328 ms、300 源 2.06 ms；`DockerCandidates` 300 源 1.73–1.82 ms。该基准包含候选 SQL 与 Node 过滤，不是单纯内存排序。
- **Endpoint 选择耗时**：`SelectEndpoint`（100 Node × 2 Endpoint）49.7 µs；`NodeEndpoints` 同规模 49.3 µs。
- **数据库事务耗时**：新建 Node + 1 Endpoint（含 sources/endpoint/policy/caps 同一事务）496 µs；新建 Node + 8 Endpoint（上限）3.26 ms；单次探测 CAS 写回 202 µs。
- **多 Node 多 Endpoint**：上表 `NodeEndpoints2EP` 与 `SelectEndpoint2EP` 均为 100 Node × 2 Endpoint；200 Endpoint 到期扫描 248 µs。
- **端点切换开销**：见 5.2；隔离双 Endpoint 停 B 后首个冷请求 1057.35 ms（含真实上游回源），热请求 2.47–2.99 ms；真实外部停 B 代理后 518.27 ms、恢复后 513.72 ms，均无 5xx。

## 5. 补充实测（00358a2，隔离 lab + 真实外网）

### 5.1 缓存命中率与 TTFB

隔离 lab `g5-mirror`，清空 `library/alpine`/`g5app` 缓存后，经 Mirror Lens 连续请求同一 manifest：

| 场景 | 结果 |
|---|---|
| 冷请求（cache miss） | 11.51 ms，HTTP 200，digest `sha256:820724ab...` |
| 连续 10 次热请求（cache hit） | 中位 0.58 ms，最小 0.49 ms，最大 0.74 ms |
| 计数增量 | miss +1，hit +10，命中率 **90.9%**（受控 11 次序列） |
| 运行累计 metric | `hit=126`、`miss=31`，累计命中率 **80.3%**（`/metrics`，截至 10:12） |
| 1000 次热请求后 | 无 5xx，进程稳定 |

真实外部 Docker Hub `library/alpine:3.20`（经 TCP 透传代理）冷 manifest：511.57–628.51 ms；热 manifest 0.71–3.15 ms；3.6 MB layer 冷回源 3896.06 ms 且 digest 一致。

### 5.2 故障切换与恢复

- 隔离双 Endpoint、B preferred，停止 B Registry：清缓存首请求 1057.35 ms，返回 A digest；随后热请求 2.47–2.99 ms。
- 恢复 B 并清理健康/缓存后：首请求 30.74 ms 返回 B digest，随后 0.77 ms。
- 真实外部 Docker Hub 双 Endpoint（59/60 经两个 TCP 代理）：双活 preferred=B 519.77 ms；停止 B 代理后 518.27 ms 回退 A；重启 B 后 513.72 ms 恢复，均 HTTP 200、digest 不变。
- 边界：真实外部故障在请求路径注入（停代理），不是探测轮次判定时延；探测轮次的切换判定仍由单测覆盖，未单独计时。

### 5.3 内存与 goroutine

- 1000 次热请求前后：`VmRSS 23,708 kB -> 25,052 kB`（+1.3 MB），OS `Threads=13 -> 13`。
- 同一二进制、复制 DB 的独立实例，100 次请求后 SIGQUIT goroutine dump：**31 个 goroutine**（含 runtime）；并行突发负载下 **29 个**，无泄漏迹象。日志：`g4/g6-goroutines-steady-00358a2.log`、`g4/g6-goroutines-load-00358a2.log`。

### 5.4 100 成员 Round 完成时间

新增基准 `BenchmarkG6RoundLifecycle100`（begin + 注册 100 成员 + seal + end，不含网络探测）：

```
22648 ns/op   17552 B/op   123 allocs/op
22451 ns/op   17552 B/op   123 allocs/op
23180 ns/op   17552 B/op   123 allocs/op
```

中位 **22.65 µs/轮**（100 Node），单进程协调开销可忽略；网络探测时间由并发探测基准单独覆盖（200 Endpoint 到期扫描 248 µs、单次 CAS 202 µs）。

### 5.5 吞吐、锁等待与并发探测（新增实测）

`TestG6LockWaitP95`：8 个并发写者向同一 SQLite 库提交 Endpoint 探测结果，共 400 次：

```
workers=8 ops=400 total=62.572371ms throughput=6393 ops/s
p50=594.377µs p95=3.269087ms max=12.961214ms
```

- **吞吐**：受控并发探测写回 6393 ops/s；这是本地 SQLite 单写者上限场景，不代表公网并发。
- **锁等待**：p95 排队 3.27 ms、最大 12.96 ms，远低于连接 `busy_timeout`，未出现锁超时或死锁；等待来自 SQLite 单写者串行化，不是应用层锁。
- 串行热 manifest 吞吐（由 5.1 的 0.58 ms 中位延迟换算）：约 1724 req/s；这是单连接串行推导值，不是并发压测值。
- 探测并发与写回分开：200 Endpoint 到期扫描 248 µs；8 路并发写回吞吐 6393 ops/s。

## 6. 结论与建议

1. G6 要求的正常路径、Endpoint 管理/探测、故障切换、缓存命中率、RSS/goroutine、多 Node Round 完成时间、真实外部 TTFB 均已实测；正常路径相对 3.5.26 为持平～+5%，无显著退化，**G6 记 PASS**。
2. 候选查询残余 +2%～+5% 属资格校验必要成本；如追求完全持平可后续做投影列，但需设计变更，本轮不做。
3. G8 仍需 G1–G7 全部门禁与发布材料齐备，不能仅凭本报告宣称整包发布就绪。