# G3 最终独立审查报告（第二轮） — Mirror Lens 3.5.28

- 审查者：独立 Reviewer（未参与实施）
- 审查时间：2026-12-09（CST）
- 最终 HEAD：`06336f2cbd7a623924951d01232209a931e11f02`
- 绑定代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 非 docs 差异：`git diff --name-only 22c2205..HEAD -- . ':(exclude)docs' | wc -l` = **0**
- 工作树：本轮核对开始时干净；本报告与 final 日志为新增 untracked，未改任何 tracked 文件
- **总体结论：G3_PASS**

> 首轮 2 项阻断（DOC-01/DOC-02）均已修复并有真实测试支撑；6 项 P1 全部维持 PASS；§3.9 与 R29 维持 PASS；81 项终态为 78 CLOSED + 3 DEFERRED。仍有 3 处非阻断文档瑕疵，见 §6。

## 1. 代码身份

```
$ git rev-parse HEAD
06336f2cbd7a623924951d01232209a931e11f02
$ git diff --name-only 22c22050be17b6ac9b8fcdb5080cc039d7592e93..HEAD -- . ':(exclude)docs' | wc -l
0
```

原始记录：`logs/g3-final-verification.log`、`logs/g4-final-identity.log`。`22c2205..HEAD` 仅 docs 变更（裁决/关闭包、matrix、manifest、首轮报告与日志），代码 SHA 未变。

## 2. 首轮缺陷修复逐项核验

| 缺陷 | 核验结果 | 证据 |
|---|---|---|
| DOC-01（OB-02 引用不存在测试） | **PASS**。关闭包 OB-02 行已改为 4 个真实测试；4 个函数在最终 SHA 各存在 1 处；`go test -list` 精确列出 4 个；gateway 具名集 18 PASS。 | `G3-CLOSURE-PACKET.md:26`；`redirect_policy_test.go:208/258`；`redirect_c2_test.go:58/135`；`logs/g4-final-06-named-gateway.log`；`logs/g4-final-08-gateway-list.log` |
| DOC-02（§3.9 引用不存在测试） | **PASS**。裁决已改为 `TestMigrate3526To3527EndToEnd`（`main_3526_test.go`）；`TestMigrate346EndToEnd`、`TestMigrate355Fidelity`、两条 `TestEP_P2_03_*` 均真实存在；db-migrate 具名集 15 PASS。 | `OWNER-ADJUDICATION-3.9.md:26-29`；`cmd/db-migrate/main_3526_test.go:79`；`logs/g4-final-07-named-dbmigrate.log` |
| DOC-03（R-10 口径） | **PASS（状态值统一）**。关闭包、台账、matrix 第 96 行状态均为 `DEFERRED_BY_OWNER_SCOPE`；台账计数 63 ACCEPTED + 9 CLOSED + 6 PENDING + 3 DEFERRED = 81。matrix 行内仍有历史措辞“维持 PARTIAL”，见 §6 非阻断瑕疵。 | `G3-CLOSURE-PACKET.md:34-36`；`81-FINAL-LEDGER-PROPOSED.csv:75`；`G2-FINDINGS-MATRIX.md:96` |
| DOC-04（manifest 缺 OB-02 测试） | **PASS（4 个新增名均可精确匹配）**。manifest 共 207 行、4 行注释、203 条数据；第 204–207 行为 4 个新增条目；`-list` 精确命中 4 个。存在一条重复行，见 §6。 | `test-manifest-3.5.28.txt:204-207`；`logs/g4-final-08-gateway-list.log`；`logs/g3-final-verification.log` |
| DOC-05（措辞不精确） | **PASS**。关闭包已改为“只认唯一且 `enabled=1` 的活跃 Endpoint”，与 `policy.go:434-437` 的查询条件一致。 | `G3-CLOSURE-PACKET.md:23`；`internal/store/policy.go:434-458` |
| ENV-01（CGO=0 与 -race 冲突） | **PASS**。§4 已把 race 行单独设为 `CGO_ENABLED=1`，其余保持 `CGO_ENABLED=0`；race 四包 rc=0。 | `G3-CLOSURE-PACKET.md:45/54`；`logs/g4-final-10-rebind-race.log` |

## 3. 六项 P1 逐项 verdict

| Finding | verdict | 关键实现 | 具名测试 | 本轮结果 |
|---|---|---|---|---|
| EP-P1-07 | **PASS** | `internal/api/api.go:986-1005` 用 `ActiveEndpointOrigins` 全集合判幂等；改址 400 指向 BatchUpdateEndpoints | `TestEP_P1_07_PatchComparesWholeOriginSet`、`TestEP_P0_02_PatchRejectsAddressChangeMultiEndpoint` 等 | api 9 PASS，rc=0 |
| G0-REALM-P1-03 | **PASS** | `internal/store/policy.go:385` `beginImmediate`；`:434-458` 唯一且启用 Endpoint 的 Origin；多 Endpoint/无启用拒绝 HTTP Realm | `TestREALM_P1_03_HTTPRealmUsesEndpointOrigin` | store 3 PASS，rc=0；首轮变异 FAIL→还原 PASS（代码未变） |
| G0-REALM-P1-04 | **PASS** | `internal/store/policy.go:936-965` `DeleteRealmPolicy` + `invalidateRealmVerdictsConn`（`:960-962`） | `TestREALM_P1_04_DeleteInvalidatesVerdicts` | store 3 PASS，rc=0；首轮精确删除 `:960-962` 变异 FAIL→还原 PASS |
| SN-05 | **PASS** | `internal/store/host.go:242/290` 读取旧 `tls_server_name` 并写入新 Endpoint | `TestSN05_AddressChangePreservesSNI` | store 3 PASS，rc=0；首轮变异 FAIL→还原 PASS |
| OB-02 | **PASS** | `internal/gateway/gateway.go:719-841` 忽略 `isBlobPlan`，逐跳按 Origin/trust 分类 | `TestOpenUpstreamCDN302`、`TestRedirectCDN302FixtureFailsClosed`、`TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist`、`TestOfficialAllowlistedCDNChainContinuesWithoutPolicy` | gateway 18 PASS，rc=0；4 个测试均被 `-list` 精确命中 |
| G0-CANCEL-01 | **PASS** | `internal/gateway/gateway.go:938-998` 三出口 `errors.Is` 原样返回且不计数；入口/两阶段前 `ctx.Err()` | `TestGW01_*` 六个取消/错误用例 | gateway 18 PASS，rc=0 |

**六项 P1 全部可关闭；无代码阻断项。**

## 4. §3.9 与 R29

- **§3.9 PASS**：代码未变；`migrate_inplace.go:823` 同事务回写 `sources.base_url`，`:339` 回填后 `refreshTableContentHashTx`，`:1227` 用 `EquivCols` 重算而非标 Mutated。本轮 `TestMigrate3526To3527EndToEnd`（`main_3526_test.go:79`，镜像断言 `:123-131`）与 `TestMigrate355Fidelity`、`TestMigrate346EndToEnd`、两条 `TestEP_P2_03_*` 均 PASS（db-migrate 15 PASS，rc=0）。裁决书测试名已修正。
- **R29 PASS**：代码零差异，首轮已核验 A/B 提交互不为祖先、blob 存在、无 `v2auth→gateway` 反向依赖、C1→C2 包迁移未采纳、无 B 链专属放宽；本轮代码身份证明使这些结论继续成立。范围差异“不采纳 B 的 C1→C2 包迁移”仍成立（`internal/v2auth/redirect_state.go:30/92/107`；`internal/gateway/redirectstate.go` 不存在）。

## 5. 81 项终态

- 分母：**7 P0 / 49 P1 / 25 P2 = 81**（matrix 口径行）。
- 台账：82 行 = 1 行表头 + **81 行数据**；ID 与 matrix 一致。
- 处置计数：`ACCEPTED=63`（note 均为 CLOSED）、`CLOSED=9`、`CLOSED_PENDING_G3=6`、`DEFERRED_BY_OWNER_SCOPE=3`。
- 6 项 PENDING：`EP-P1-07`、`G0-REALM-P1-03`、`G0-REALM-P1-04`、`SN-05`、`OB-02`、`G0-CANCEL-01` —— 本轮裁决**全部升级 CLOSED**。
- 3 项 DEFERRED：`R-10`、`P2-4`、`P2-6`。
- **终态：78 CLOSED + 3 DEFERRED = 81**。计算：63 + 9 + 6 = 78；78 + 3 = 81。无计数不符。
- 严重度分布不变：7/49/25。

## 6. 仍存在但不阻断的缺陷

| ID | 位置 | 事实 | 影响 |
|---|---|---|---|
| R-01 | `G3-CLOSURE-PACKET.md:47` | 命令注释仍写 `git rev-parse HEAD # 必须等于 22c2205...`；实际 HEAD 为 docs-only `06336f2`，代码 SHA 才是 `22c2205`。 | 若机械照抄该行会误判身份；本轮已按用户明确口径（HEAD 可 docs-only，非 docs diff=0）核验，故不阻断。建议改为“HEAD 可为 docs-only；代码 SHA 必须为 22c2205；非 docs diff 0”。 |
| R-02 | `G2-FINDINGS-MATRIX.md:96`、`:4` | 第 96 行状态列已是 `DEFERRED_BY_OWNER_SCOPE`，但同行说明仍保留“维持 PARTIAL”；口径行仍保留历史 `CLOSED=71 ... PARTIAL 1`，同时加了 G3 改记 DEFERRED 的说明。 | 状态值/终态分布正确，属历史措辞未清理；不改变 78+3 结论。 |
| R-03 | `test-manifest-3.5.28.txt:49` 与 `:206` | `TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist` 重复出现两次；manifest 203 条数据但唯一测试名 202 个。 | 4 个新增名均可 `-list` 精确匹配，无覆盖缺失；仅清单卫生问题。建议删一条使 203→202 或补一条真正的新测试并保持 203。 |

未发现新的代码缺陷、未发现“测试通过=关闭”的越权表述、未发现把 3 项 DEFERRED 写成 CLOSED、未发现把窄范围复核写成全量 PASS。

## 7. 结论

**G3_PASS**。六项 P1 全部维持关闭资格；§3.9、R29、81 项终态均通过；首轮 DOC-01/DOC-02 阻断已消除。R-01/R-02/R-03 为非阻断文档瑕疵，建议随发布说明一并修正，不影响 3.5.28 交付。
