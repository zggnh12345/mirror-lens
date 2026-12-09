# G3 全量独立审查 · 关闭包（提交给未参与实施者）

绑定代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`（下文简称 FINAL）
基线：`aa76ee5aeec7bc34fedee18f753262fee67c5da5`（上一轮 FINAL_ACCEPTED 代码 `cce2958` + docs 校正）
本包由实施方主控编写，**不构成验收结论**；关闭资格只能由未参与实施的 Reviewer 在 FINAL 上复核后给出。

## 1. 本轮唯一代码变更（`git diff aa76ee5..FINAL --stat` 见 G4 日志）

| 文件 | 变更 |
|---|---|
| `cmd/db-migrate/migrate_inplace.go` | §3.9：回填后 `UPDATE sources SET base_url=origin`；新增 `refreshTableContentHashTx` 重算 sources 内容 hash（不标 Mutated） |
| `cmd/db-migrate/{main,main_3526,main_migrate_legacy,ep_p2_03}_test.go` | 迁移等价性改为“业务列一致 + `sources.base_url == source_endpoints.origin`”，期望值显式默认端口 |
| `internal/store/host.go` | `ReplaceEndpoint` 读取旧行 `tls_server_name` 并写入新 Endpoint（SN-05） |
| `internal/store/policy.go` | `SetRealmPolicy`/`DeleteRealmPolicy` 改 `BEGIN IMMEDIATE`；HTTP Realm 窄例外取活跃 Endpoint Origin（多 Endpoint fail-closed）；删除时失效 caps/health/recovery |
| `internal/store/p1_closure_test.go` | 新增 SN-05、P1-03、P1-04 三个具名测试 |
| `internal/store/t3527_gap_a_test.go` | T01 期望 base_url 规范化为 `https://old-node.example:443` |

## 2. 六项 P1 关闭包

| Finding | 当前实现 | 具名测试（FINAL 实跑命令见 §4） | 判别力证据 |
|---|---|---|---|
| EP-P1-07 旧 PATCH 只比 base_url | `internal/api/api.go` PATCH 用 `ActiveEndpointOrigins` 全集合幂等判断；地址变更被拒绝并指向 BatchUpdateEndpoints | `internal/api TestEP_P1_07_PatchComparesWholeOriginSet`、`TestEP_P0_02_PatchRejectsAddressChangeMultiEndpoint` | 测试要求次要 Endpoint 幂等 200 且集合不变；去掉集合比较即改址→集合变化 |
| G0-REALM-P1-03 普通事务/base_url 授权 HTTP Realm | `store/policy.go SetRealmPolicy`：`beginImmediate`；`endpointPlainOrigin` 只认**唯一**且 `enabled=1` 的活跃 Endpoint 的 Origin，多 Endpoint 或无启用 Endpoint 一律拒绝 HTTP Realm；仍失效 caps/health/recovery | `internal/store TestREALM_P1_03_HTTPRealmUsesEndpointOrigin` | 变异：改回 `sourcePlainOrigin(base_url)` → 测试 FAIL（实测 2026-12-09） |
| G0-REALM-P1-04 删除副作用缺失 | `DeleteRealmPolicy`：`beginImmediate` + `invalidateRealmVerdictsConn`（caps→Unknown、删 scoped health、recovery→initial、记事件） | `internal/store TestREALM_P1_04_DeleteInvalidatesVerdicts` | 变异：`invalidateRealmVerdictsConn` 立即 return → caps 仍 Supported，测试 FAIL |
| SN-05 改址静默清空 SNI | `ReplaceEndpoint` 复制旧行 `tls_server_name` 到新行；旧行退役保留 | `internal/store TestSN05_AddressChangePreservesSNI` | 变异：INSERT 回 `''` → 测试 FAIL |
| OB-02 Blob 预判 CDN | `gateway.applyRedirectPolicyWithTrust` 已忽略 `isBlobPlan` 布尔（签名 `_ bool`），逐跳按目标 Origin + trust 表分类；`isBlobPlan` 仅旧夹具引用 | `internal/gateway TestOpenUpstreamCDN302`、`TestRedirectCDN302FixtureFailsClosed`（未 allowlist 的官方身份目标 IP → fail-closed）、`TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist`、`TestOfficialAllowlistedCDNChainContinuesWithoutPolicy` | 目标不在 allowlist → ErrPolicyMissing；CDN 规则仅在目标命中 trust 时生效 |
| G0-CANCEL-01 取消被包装为策略缺失 | `withRegistryPolicy` 三出口先 `errors.Is(Canceled/DeadlineExceeded)` 原样返回，不计数；入口与两阶段前均有 `ctx.Err()` 检查 | `internal/gateway TestGW01_CanceledContextSkipsResolution`、`TestGW01_OfficialResolveCancellationPreserved`、`TestGW01_OfficialTargetCancellationPreserved`、`TestGW01_CandidateTargetCancellationPreserved`、`TestGW01_OfficialCanceledAfterResolveSkipsTarget`、`TestGW01_NonCancellationErrorsRemainPolicyMissing` | 取消用例要求原对象相等 + `AuthPolicyMissing` 增量 0 + target/resolve 调用次数精确 |

## 3. 裁决与延期处置

- §3.9：见 `OWNER-ADJUDICATION-3.9.md`，`RATIFIED_IMPLEMENTED_PENDING_G3`。
- R29 双链：见 `OWNER-ADJUDICATION-R29.md`，A 链为唯一发布规范，B 链历史草案；不采纳 B 独有的 C1→C2 包迁移。
- P2-4（Gateway FakeIP 配置键）/ P2-6（§5.9 配置/代际切换）：`DEFERRED_BY_OWNER_SCOPE`（终态，不是 CLOSED）。理由：A 链明确排除 FakeIP 生产实现与配置开关；无生产配置可验证，硬写等于未经验证的扩围。守卫仍在：Endpoint 写入口拒绝 FakeIP 字面量，运行时无 FakeIP 配置键。
- R-10（Token cache key 缺 Guard/Transport generation）：终态 `DEFERRED_BY_OWNER_SCOPE`（P2）。
  依据 `TOKEN-GEN-RULING` 的 A2/§5.9 排除项，随 P2-4/P2-6 一并延期；matrix 的
  `PARTIAL_PENDING_REVIEW` 与台账 `ACCEPTED` 均按本条**统一改为 DEFERRED**，三处口径以本文件为准。
  不阻断发布（P2），但必须在发布说明中披露。

## 4. Reviewer 必须执行的命令（FINAL 工作树）

```bash
export GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go
export GOTOOLCHAIN=local GOPATH=/opt/data/cache/scratch/g0-gopath
export GOCACHE=/opt/data/cache/scratch/g0-gocache TMPDIR=/tmp
# build/vet/test 用 CGO_ENABLED=0；-race 需要 cgo，race 那一行单独 CGO_ENABLED=1
CGO_ENABLED=0; export CGO_ENABLED
git rev-parse HEAD   # HEAD 为 docs-only 提交链；硬条件：git diff --name-only 22c2205..HEAD -- . ':(exclude)docs' 输出 0 行（代码 SHA=22c22050be17b6ac9b8fcdb5080cc039d7592e93）
$GOROOT/bin/gofmt -l .
$GOROOT/bin/go vet ./...
$GOROOT/bin/go build ./...
$GOROOT/bin/go test -p 1 ./internal/store ./internal/api ./internal/gateway \
  ./internal/v2auth ./internal/probe ./internal/safehttp ./internal/redirecttrust \
  ./internal/discover ./cmd/db-migrate -count=1 -timeout=60m
CGO_ENABLED=1 $GOROOT/bin/go test -race -p 1 ./internal/store ./internal/api ./internal/gateway ./internal/discover -count=1 -timeout=60m
CGO_ENABLED=0; export CGO_ENABLED
# 具名关闭集
$GOROOT/bin/go test ./internal/store -run 'TestSN05_AddressChangePreservesSNI|TestREALM_P1_03_HTTPRealmUsesEndpointOrigin|TestREALM_P1_04_DeleteInvalidatesVerdicts' -count=1 -v
$GOROOT/bin/go test ./internal/api -run 'TestEP_P1_07_|TestREALM_P1_04_|TestEP_P0_02_' -count=1 -v
$GOROOT/bin/go test ./internal/gateway -run 'TestGW01_|TestOpenUpstream|TestRedirectCDN302|TestClassifyRedirectTarget|TestOfficialAllowlistedCDNChain' -count=1 -v
$GOROOT/bin/go test ./cmd/db-migrate -run 'TestMigrate|TestEP_P2_03' -count=1 -v
```

## 5. Reviewer 输出要求

写入 `docs/evidence/3.5.28/g3/`：
- `G3-REPORT.md`：逐项 verdict（六项 P1 + §3.9 + R29 裁决 + 81 台账抽查），总体 `G3_PASS|G3_FAIL`，列出任何 overclaim。
- `G4-REPORT.md`：上述命令的原始退出码、耗时、日志路径、`FINAL` SHA，总体 `G4_PASS|G4_FAIL`。
- 不修改任何生产代码/测试；只新增报告与原始日志。
