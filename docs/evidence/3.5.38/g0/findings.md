# G0 关键结论与 NOT_VERIFIED（3.5.38，基线 HEAD 2587700 / v3.5.37 55aa964）

只读取证；未修改代码、未 commit、未访问生产容器/数据库、未运行 `go test`（主控基线门禁并行中）。

---

## 1. 关键结论

### F02 认证调用链

1. **唯一认证执行点**：所有 Registry 请求经 `withRegistryPolicy` 写入策略快照/身份/逐跳状态后，由 `g.cli` 上的 `registryAuthTransport.RoundTrip` 统一处理（`gateway.go:316-326`、`gateway.go:932,1076-1086`、`registryprivate.go:206-419`）。并行预检路径为 `parPreflight → probeTarget → rangeReq → rangeReqCand → withRegistryPolicy → cli.Do`（`parallel.go:1149,1213,1331,1342,1804,1815,1842`）。
2. **三条路径确实分离，不能笼统写成“复用现有负缓存”**：
   - **匿名 Bearer（`hasCred=false`）**：`registryprivate.go:296-320`，在 `negCache` 检查（`:324`）之前直接返回，**完全不经过 `negCache`**。Token 获取失败只记 `TokenRefreshError` 并返回原始 401/403（`:299-314`）；Bearer 重发后即使仍 401 也不再检查（`:315-319`）。**候选源（`sourceID>0`）因 `CandidateIdentity` + `policy.Official=false`（`gateway.go:1063-1066`、`store/policy.go:124,191`、`registryprivate.go:478-480`）永远走此路径**。
   - **有凭据 Bearer/Basic（`hasCred=true`）**：仅官方直连（`sourceID=0, Official=true`）+ 私有认证 Host 启用 + `RequireToken=true` 时可达（`registryprivate.go:478-509`）。经过 `negCache`：Bearer/主分支键 `host|mode|CredGen`（`:324`），`directBasic` 键 `host|basic|CredGen`（`:752`）；`blocked` 返回 401 `auth_backoff`（`:325-329,753-757`）；失败写 `neg.fail`（`:347,364,390,402,770`）。403 在 Bearer 分支记 `auth_forbidden` 但**不写负缓存**（`:407-413`）；Basic 分支 401/403 都写负缓存（`:342-349,769-773`）。
   - **Realm 白名单拒绝**：`policy.Allows(ru)`（`registryprivate.go:270-277`）发生在 `authSnapshot`（`:283`）与 `negCache`（`:324`）之前；失败记 `metrics.AuthRealmDenied()` 并返回原始上游响应 + `X-ML-Auth-Error: auth_realm_denied`，**不被任何负缓存抑制，也无绕过白名单的分支**。`Allows` 规则见 `v2auth/policy.go:105-152`（HTTP 窄例外要求 `AllowPlainHTTP` + `SourceOrigin` 全等；HTTPS 同 Host 或白名单按 CanonicalHost+scheme）。
3. **`negCache` 两处键均为 Host-wide，且存在多处生命周期缺口**：
   - 键仅 `normalizeHostKey(LogicalHost)|mode|CredGen` 与 `...|basic|CredGen`（`:324,752`），不含 SourceID、Realm、Service/Scope、repository、PolicyGen、EndpointID/EndpointGen。
   - `negCache` 无容量上限、`blocked` 不清理过期条目（`:89-103`）、`fail` 只增不减（`:105-124`）、无并发合并（同 key 并发请求可同时穿透）、认证成功不清除失败状态（成功路径无 `clear`）、`clear(key)`（`:126-133`）全仓无调用者。唯一失效入口是 `InvalidateCredentialCaches → clearHost`（`registry.go:206-221`，按 `host+"|"` 前缀删除）。
   - **`PolicyGen` 未入 `negKey`**：Realm allowlist 变更只递增 `source_realm_policy.policy_gen` 并做 DB 判定失效（`store/policy.go:419-428,459-483,531-538`），不调用 `InvalidateCredentialCaches`；旧负缓存最长保留 5 分钟。
4. **`tokenCache` 结构完整，可作为 F02 键设计参照**：
   - `tokenKey` 全字段：`SourceID, EndpointID, EndpointGen, Host, Realm, Service, Scope, CredGen, PolicyGen, GuardGen, TransportGen`（`registryauth.go:30-42`，构造 `registryprivate.go:190-204`）；`Realm` 规范化保留 path（`:617-623`），`Scope` 排序去重（`:626-643`）；`GuardGen/TransportGen` 来自进程装配代次 `tokenAssemblyGeneration.Add(1)`（`gateway.go:294,324-325`），生产恒相等。
   - TTL：`expires_in` 秒，`<=0` 默认 60s，`>45s` 提前 30s 过期（`registryauth.go:308-316`），写入 `now+ttl`（`:171`），命中判 `now.Before(exp)`（`:127`）。
   - 并发：per-key singleflight `flights`（`:60-65,124-180`）；leader 用 `WithoutCancel + 30s timeout`（`:155`），调用方取消通过 `AfterFunc` 传播，存活 follower 可重新竞争（`:143-145,156-163`）。
   - 容量：默认 1024（`:67-77`）；`pruneLocked` 在 `len>=max` 时先删过期、仍超限则按到期时间保留 `max*3/4`（`:81-119`）。失效：`invalidate(key)`（`:183-188`，401 刷新 `registryprivate.go:379`）、`invalidateHost`（`:191-205`，`registry.go:216`）；`clear()`（`:208-213`）无生产调用者。
5. **凭据/策略代次识别已核实**：
   - `CredGen` 来自 `registry_host_gen.gen`（`store/policy.go:104-107,171-174,319-330`）；凭据侧 `CredentialView.Generation`（`registryprivate.go:523-535`）；门禁 `AuthorizeCredentialWithPolicy` 要求 `CredGenKnown` 且 `snap.Generation == policy.CredGen`，否则 `ErrCredentialStale`（`v2auth/identity.go:300-332`）；`authSnapshot` 遇 stale 只重解析一次（`registryprivate.go:437-470`）。
   - 凭据变更：管理 API 写/删成功后调用 `gw.InvalidateCredentialCaches(host)`（`api/credentials.go:213-215,251-253`），同时清 token 与 neg；`CredGen` 变化也使旧键自然失效。
   - `PolicyGen` 来自 `source_realm_policy.policy_gen`，`SetRealmPolicy` 原子 +1（`store/policy.go:419-428,531-538`）；已入 `tokenKey`，未入 `negKey`。
6. **401/403 分类**：`preflightStatusIsSourceFailure` 对 401/403 返回 false（`parallel.go:1124-1140`）；`probeTarget` 对 401/403 不调用 `reportSource`、不写源故障事件（`:1357-1383`）；`reportSource` 将 401/403 归 `OutcomeAuth` 中性（`:1521-1540`）。因此 F02 抑制必须独立于源健康度与 RangeCap，不能改变既有中性语义（现有测试 `miss_test.go:112`、`neutral_outcome_test.go:49`、`parallel_test.go:586,634` 已锁定）。

### F03 Source Events 清理

7. **`PruneSourceEvents` 定义在 `internal/store/sources.go:1177-1181`**，无返回值，`_, _ = s.db.Exec("DELETE FROM source_events WHERE ts < ?", cut)` 丢弃错误，cutoff 为 `time.Now().AddDate(0,0,-7).Unix()`。`internal/discover/sources.go` 是内置 feeds 列表，与清理无关。
8. **全仓无任何调用者**（`*.go` 检索仅定义/注释；测试也无引用）。
9. **Runner 每日清理块（`runner.go:756-762`，任务书写 756-761，实际闭括号在 762）未调用 `PruneSourceEvents`**；已有清理中 `Prune` 与 `PruneBlobFailures` 的错误被 `_ =` 丢弃（`:758,761`），`PruneSessions` 无返回值且内部丢弃错误（`store.go:1611-1613`）。`runner.go` 已导入 `logging` 并已有 `logging.Errorf("runner: ...: %v", err)` 风格（`:771,777`），可直接用于清理失败记录。
10. **修复点**：`store/sources.go:1178` 改为返回 `error`；`runner.go:756-762` 块内调用并用 `logging.Errorf` 记录失败；保持 7 天窗口与单表 `source_events` 删除，不中断其它清理/下载服务；重复执行幂等。注意 `lastPrune` 初始化为启动时刻（`:732`），首次清理在启动 24h 后。

### 既有测试与版本影响

11. 相关现有测试覆盖了 Token 缓存键隔离/TTL/单飞/容量、Realm 白名单放行与拒绝、私有认证负缓存（`TestPrivateAuthWrongPasswordNegativeCache`，Basic/directBasic 路径）、凭据变更失效、401/403 中性语义与预检分类；**没有** `negCache` 容量/过期清理/成功清除/跨仓库隔离/PolicyGen 失效测试，也没有任何 `PruneSourceEvents` 或 Runner 每日清理测试（详见 `test-inventory.md`）。
12. 受版本更新影响的既有测试：`internal/version/release_target_test.go` 当前为 `TestReleaseTarget3535`（期望 3.5.37）与 `TestReleaseTargetRejectsBaseline3530`（拒绝 3.5.30）；`main_r4_test.go:9-13` `TestR4ProductionVersion` 期望 3.5.37；按 G2 需改名/改期望值并走 test-only 归档。

---

## 2. NOT_VERIFIED（本轮无法核实）

- **线上 401 重复预检现象**：无生产访问、无生产日志/指标副本，无法核实实际频率、Host/仓库分布与是否由匿名 Bearer、有凭据还是 realm 白名单拒绝引起（任务书 §1.1 已标 NOT_VERIFIED）。
- **线上 Realm 拒绝的实际 Realm URL、allowlist 配置来源与生产 `source_realm_policy` 内容**：未读生产数据库/配置/容器（`mirror-lens.db*`、`config.yaml` 副本均未访问）。
- **生产 `source_events` 表规模、实际清理压力、SQLite 锁竞争表现**：无生产数据库访问，未测量；T38-22 锁竞争需在受控测试中构造。
- **生产 `negCache`/`tokenCache` 运行指标值**（命中/拦截/条目数/容量）：无生产 `/metrics` 或进程访问。
- **基线门禁与测试实跑结果**：按任务约束未运行 `go test`/`go test -race`/`go vet`/`go build`，未验证当前分支测试全绿；主控基线日志见 `g0/{build,vet,gofmt,test-default}.txt`（本文件不重复引用其结果）。`g0/race.txt` 与 `g0/count20-baseline.txt` 未在本次取证中核对。
- **版本改动后测试影响的全量集合**：仅核对了任务书点名的 `release_target_test.go`、`main_r4_test.go`；未全仓执行 grep 版本字面量（G2 要求执行，本 G0 未改版本）。
- **`Store` 是否已有可复用测试时钟用于 `PruneSourceEvents` 边界测试**：仅确认 `registryCandidatesRaw` 使用 `s.nowTime()`（`store/sources.go:402`），未进一步核对 `nowTime` 注入入口与可测试性；G1 需冻结 T38-18 的时钟策略。

---

## 3. 文档/任务书引用差异记录

- 任务书 §1.2/§6.1 引用 `runner.go:756-761`，实际每日清理块为 `756-762`（`761` 为 `PruneBlobFailures` 行，`762` 为闭括号）；不影响修复点。
- 任务书 §1.1/§3.1 引用 `registryprivate.go:324` 与 `:752`，与源码完全一致。
- 任务书 §5.2 引用 `PruneSourceEvents` 在 `internal/store/sources.go:1178`，与源码一致（不是 `internal/discover/sources.go`）。
