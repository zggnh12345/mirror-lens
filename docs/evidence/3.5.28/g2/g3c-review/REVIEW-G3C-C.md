# REVIEW-G3C-C — G2 证据链独立只读复核（3.5.28）

- 复核对象：`feat/3.5.28-g2`，最终基线 HEAD `7b5f5d03cfa55a42df011e1be7dcc9fb522dc404`，代码快照 `40b838a3e6f061971636b0307d7d2f21bab49593`
- 方式：只读；未修改、未提交、未推送；未读取另外两线本轮报告
- 结论：**CHANGES_REQUIRED（0 P0 / 2 P1 / 3 P2）**
- 核心判断：batch 6-14 的 SHA/文件/残留已基本补齐，验收门禁与日志哈希可核，`CLOSED=0` 被遵守，旧 `6e17cb4` 报告未被当作通过证据；但 batch 12 仍无具名测试，且最终提交把 `R-08/R-09/R-11` 错误并入 TOKEN-GEN，制造了三项 P2 已部分实施的假象。

## 1. 逐项核对

### 1.1 G2-LEDGER batch 6-14 是否逐批绑定真实 SHA / 文件 / 具名测试 / 残留

| 批次 | SHA 真实 | 文件与提交一致 | 具名测试 | 残留 | 判定 |
|---|---|---|---|---|---|
| 6 `4cc5a79` | 是 | 是 | `TestREALM_GET_CrossNodeRejected` | HTTPS 端口语义 BLOCKED | 通过 |
| 7 `7d90eda` | 是 | 是 | `TestAddSourceRejectsFakeIPLiteral` 等 3 项 | 无 | 通过 |
| 8 `41c4052` | 是 | 是 | `TestEP_BATCH_*` 3 项 | 无 | 通过 |
| 9 `beffcc2` | 是 | 是 | `TestEP_GEN_*` 2 项 | 无 | 通过 |
| 10 `075bc72` | 是 | 是（仅 docs） | `—`（无代码，合理） | R-03/06/07/13 BLOCKED | 通过 |
| 11 `6e17cb4` | 是 | 是 | `TestTOKEN_GEN_KeyIncludesGuardTransportGen` | A2/§5.9 等 | 通过 |
| 12 `7b52dab` | 是 | 文件列含“G3 证据”未枚举 | **“G3 P1-A/P1-C/R-02 相关测试”非具名** | 旧 G3 基线说明 | **不通过** |
| 13 `aee15a3` | 是 | 是 | `TestEP_BATCH_GetStateSeparatesRetired`、`TestT13_RetireLastEndpointStateAPI` | GET/PUT 往返未闭合 | 通过 |
| 14 `40b838a` | 是 | 是 | `TestT13_GetPUTRoundTrip`、`TestT13_RetireLastEndpointStateAPI`（已含二次退役） | 待独立复核 | 通过 |

补充核实：

- 9 个短 SHA 均可解析，`git show --stat` 的文件与台账逐批对应（文档表格只列生产/测试文件，可接受）。
- 所列测试函数均在对应提交引入或修改（`git log -S 'func <test>'` 1:1 命中）。
- batch 12 的 `7b52dab` 只改了 `internal/gateway/g2_redirect_test.go` 的两行 `Realms`（服务 R-02）；`internal/store/endpoint_batch.go` 的 P1-A（批前 preferred 快照继承）与 P1-C（无 `source_host_caps` 返回 `ErrRealmPolicyMissing` 并整笔回滚）**没有新增/修改任何测试**，全仓测试也无 `ErrRealmPolicyMissing` / `realm_policy_missing` 断言。

### 1.2 TOKEN-GEN R-08~R-11 是否区分已实现 Guard/Transport 与 A2/§5.9 residual

**不成立。**

- `G2-LEDGER.md:38`、`TOKEN-GEN-RULING.md:9-13`、`G2-ACCEPTANCE.md:53` 三处口径正确：`6e17cb4` 只实现 Guard/Transport 装配代际；A2 `authSnapshot`、§5.9 完整配置代际/旧池关闭/负缓存代际是 residual。
- 但 `G2-FINDINGS-MATRIX.md:94-97` 把 R-08、R-09、R-10、R-11 四行写成完全相同的“Guard/Transport 装配代际已实现；A2 authSnapshot 与 §5.9 仍缺”，全部绑定 `6e17cb4` 与 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`，并全部升为 `PARTIAL_PENDING_REVIEW`。
- `docs/evidence/3.5.28/g0-findings.md:81` 的原始口径是：R-08=无外层 10 跳保护（当前不可达）、R-09=目标规范化/匹配流水线缺失、R-10=Token cache key 缺 Guard/Transport 代际、R-11=`VerifyCredential()` plan 缺 `LogicalUpstream`。只有 R-10 与 `6e17cb4` 相关。
- 该错误由最终提交 `7b5f5d0` 引入，替换了原先正确标注 R-08/R-09/R-11 为 `OPEN_G2` 的行；这正是上一轮 G3B-C 建议被机械套用的结果，不能作为三项 P2 的状态证据。

### 1.3 G2-ACCEPTANCE 测试 HEAD 与日志归档

**通过，但有门禁日志缺口。**

- `G2-ACCEPTANCE.md:5` 绑定测试代码 HEAD `40b838a`；`git diff 40b838a..HEAD -- '*.go'` 为空，代码快照一致。
- 日志已归档到 `docs/evidence/3.5.28/g2/logs/`：`g2-final-test.log` SHA-256 `8de4a330e44dda0201f9894177317968dbbad84c426a956efe11680aeff96523`，`g2-final-race.log` SHA-256 `116bf41b9beccb3a53472691ab7681ff3296d6527046d92683cf34bc04a7f1a0`，与验收记录 `:46` 完全一致。
- 两份日志均 `HEAD=40b838a...`、35 个 `ok`、0 个 `FAIL`；文件时间 10:13/10:16 晚于 `40b838a` 的 10:10，时间线成立。
- 缺口：归档日志只有 test/race；验收同时声称 `gofmt`/`build`/`vet` 在同一快照通过，但没有对应日志，日志头也未记录退出码。

### 1.4 CLOSED=0

**遵守。**

- 矩阵共 81 行：`COVERED_BY_P0_POTENTIAL` 9、`FIXED_PENDING_REVIEW` 32、`OPEN_G2` 32、`PARTIAL_PENDING_REVIEW` 8、`CLOSED` 0。
- 验收明确“未通过 G2 全量验收”，未发现把 finding 标 `CLOSED` 或宣称 G2 PASS。

### 1.5 是否仍把旧 6e17cb4 / eff52416 报告误作最终通过证据

**未误用为通过证据。**

- `G2-ACCEPTANCE.md:60` 明确“旧报告基线 `6e17cb4` 不能证明修复后代码通过”。
- `G2-FINDINGS-MATRIX.md:7` 明确 G3（`6e17cb4`）早于最终代码，不能作为通过证据；`g3b-review/CROSS-REVIEW-G3B.md:3,9` 以 `eff5241` 为复核基线、`40b838a` 为修复后代码，也明确旧 G3 不能作为通过证据。
- 但矩阵 `:7` 只登记 G1 与旧 G3，漏记最新一轮 G3B 三线（`eff5241`/`40b838a`），独立复核者记录不完整。

## 2. Findings

### P1

#### C-P1-01 R-08/R-09/R-11 被错误并入 TOKEN-GEN，三项 P2 被虚增为“部分实施”
- id: C-P1-01
- file_line: `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:94-97`
- why: R-08（外层 10 跳保护）、R-09（目标规范化/匹配流水线）、R-11（`VerifyCredential()` 缺 `LogicalUpstream`）与 `6e17cb4` 的 Token 缓存代际无关；只有 R-10 对应 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`。矩阵把四行写成同一实现/同一提交/同一测试并全部标 `PARTIAL_PENDING_REVIEW`，掩盖了三项仍未实施的事实，且与 `g0-findings.md:81`、`G2-LEDGER.md:38`、`TOKEN-GEN-RULING.md:9-13` 互相矛盾。错误由最终证据提交 `7b5f5d0` 引入。
- fix: 拆开四行：R-10 绑定 `6e17cb4` + 具名测试 + “A2/§5.9 residual”；R-08/R-09/R-11 各自绑定真实实现提交或“—”，无实现则维持 `OPEN_G2`，不得复用 TOKEN-GEN 测试与状态。补充每项的独立证据或明确标未实施。

#### C-P1-02 batch 12 未绑定具名测试，P1-A/P1-C 行为改动无测试证据
- id: C-P1-02
- file_line: `docs/evidence/3.5.28/g2/G2-LEDGER.md:39`；`internal/store/endpoint_batch.go`（`7b52dab` 的 preferredBefore/ErrRealmPolicyMissing 改动）
- why: batch 12 的测试列写“G3 P1-A/P1-C/R-02 相关测试”，不是具名测试。`7b52dab` 实际只改了两行 R-02 测试；P1-A 的批前 preferred 快照继承和 P1-C 的无 `source_host_caps` 整笔回滚没有新增/修改测试，全仓也没有 `ErrRealmPolicyMissing` / `realm_policy_missing` 断言。现有 `TestEP_BATCH_ResultDerivedFields` 只覆盖 `completed` 与 `skipped_no_endpoint`，不能证明这两处行为。该批因此不满足“逐批绑定具名测试”的验收口径。
- fix: 在台账中写出真实测试名（至少 `TestR02_NoReauthSkipsTokenFetch`）；为 P1-A 增加“批前 preferred 继承”测试、为 P1-C 增加“无 host caps → `realm_policy_missing` + 整笔回滚”测试并绑定 `7b52dab`。若暂不补测，须在残留列显式登记“P1-A/P1-C 无具名测试”，不得以“相关测试”代替。

### P2

#### C-P2-01 验收门禁的 gofmt/build/vet 无归档日志，日志无退出码
- id: C-P2-01
- file_line: `docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:37-46`
- why: 已归档并哈希匹配的只有 `go test` 与 `go test -race`；验收同时声称 `gofmt -l .` 为空、`go build ./...` 与 `go vet ./...` 通过，但没有对应原始输出。两份日志头只有 `GO/HEAD/TMPDIR`，没有命令与退出码，验收“退出码均为 0”无法从归档证据直接复核。
- fix: 归档 gofmt/build/vet 输出，或在合并门禁日志中记录每条命令、退出码与时间；在验收中明确“仅 test/race 已归档，其余为现场记录”。

#### C-P2-02 矩阵独立复核者说明漏记最新 G3B 三线
- id: C-P2-02
- file_line: `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:7`
- why: 只登记 G1 与旧 G3（`6e17cb4`），未登记已在 `7b5f5d0` 归档的 G3B 三线（复核基线 `eff5241`、修复后代码 `40b838a`）。G3B-C 的结论正是本报告 C-P1-01 所纠正的错误建议来源；漏记使“独立 Reviewer”证据链停在过期基线。
- fix: 补记 G3B 三线已归档、基线 `eff5241`/代码 `40b838a`、三线均 `CHANGES_REQUIRED`，并注明其 C 线关于 R-08~R-11 的建议被本轮纠正；保持 `CLOSED=0`。

#### C-P2-03 TOKEN-GEN 具名测试只验证 key 函数，未覆盖生产装配代际
- id: C-P2-03
- file_line: `internal/gateway/token_gen_test.go:9-22`；`internal/gateway/gateway.go:181-184,272,297-298`
- why: 测试仅用字面量 1/2 调用 `tokenCacheKeyWithGen`，证明 key 包含两个代际；但没有断言 `gateway.New` 递增 `tokenAssemblyGeneration`、把非零且不同的代际写入 `registryAuthTransport`。台账/验收把该测试当作“Guard/Transport 装配代际已实现”的完整证据，覆盖范围被夸大。
- fix: 增加构造两个 Gateway（或调用 `New` 两次）的测试，断言 `guardGen/transportGen` 非零且互异、同请求在不同装配代际下 token key 不同；或在台账注明该测试只覆盖 key 函数，生产装配由代码走查确认。

## 3. 已核实为真

- 分支 `feat/3.5.28-g2`，HEAD `7b5f5d0`；工作树干净；`40b838a..HEAD` 无 Go 代码差异。
- batch 6-14 的 9 个 SHA 全部真实，文件清单与 `git show --stat` 一致（batch 12 文档列描述性除外）。
- 台账列出的具名测试均在对应提交存在；batch 14 的 `TestT13_RetireLastEndpointStateAPI` 确实覆盖二次退役 404 且墓碑 origin/gen 不变。
- 两份归档日志的 SHA-256 与验收记录完全一致；`HEAD=40b838a`、35 `ok`、0 `FAIL`。
- `CLOSED=0`：81 行无 `CLOSED`，无 G2 PASS 声明。
- 未发现把旧 `6e17cb4` 报告直接当作最终通过证据；验收与交叉复核均明确排除旧基线。

## 4. 复核限制

- 只读审查；未重跑全量 `go test ./...` / `go test -race ./...`。定向复跑 `internal/api`（T13/T102）与 `internal/gateway`（TOKEN_GEN/R02）均 `ok`，`internal/store`（EP_BATCH/EP_P1_08/AddSource）`ok`。
- 未核验远端 CI 或真实网络/TLS 行为；未读取另外两线本轮报告。
- 未修改、未提交、未推送仓库。
