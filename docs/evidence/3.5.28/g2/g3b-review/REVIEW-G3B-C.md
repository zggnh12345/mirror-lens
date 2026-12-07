# REVIEW-G3B-C — G2 证据链独立只读复核（3.5.28）

- 复核对象：`eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`（`feat/3.5.28-g2`）
- 复核基线：仅 `eff52416`；上一轮 G3 的 `6e17cb4` 报告不作为本轮通过证据
- 方式：只读；未修改、未提交、未推送；未读取另外两线本轮报告
- 结论：**CHANGES_REQUIRED**（0 P0 / 4 P1 / 4 P2）
- 核心判断：`CLOSED=0` 被遵守，验收也未自报 PASS；但 batch 13 未绑定 SHA，batch 6-12 未逐批绑定文件/测试/残留，TOKEN-GEN 的 matrix 行与代码/台账互相矛盾，台账最终门禁仍停在 `c6f1fc1`。证据链不足以支撑“final P1-B snapshot 已绑定”的表述。

## 1. 逐项核对

### 1.1 G2-LEDGER batch 6-13 是否逐批绑定 SHA / 文件 / 测试 / 残留

台账（`docs/evidence/3.5.28/g2/G2-LEDGER.md:31-38`）实际内容：

| 批次 | 台账登记的 SHA | 台账登记的文件 | 台账登记的具名测试 | 台账登记的残留 | 判定 |
|---|---|---|---|---|---|
| 6 `4cc5a79` | 有 | 无 | 无 | HTTPS 端口语义 BLOCKED | 部分 |
| 7 `7d90eda` | 有 | 无 | 无 | 无 | 部分 |
| 8 `41c4052` | 有 | 无 | 无 | 无 | 部分 |
| 9 `beffcc2` | 有 | 无 | 无 | 无 | 部分 |
| 10 `075bc72` | 有（docs/BLOCKED） | 无 | 无 | R-03/06/07/13 未裁决 | 部分 |
| 11 `6e17cb4` | 有 | 无 | 无 | A2 authSnapshot / §5.9 | 部分 |
| 12 `7b52dab` | 有 | 无 | 无 | 无 | 部分 |
| 13（本批） | **无** | **无** | **无** | **无** | **不成立** |

补充事实：这些提交内确实存在文件与测试，例如 `4cc5a79` 的 `TestREALM_GET_CrossNodeRejected`、`7d90eda` 的 `TestAddSourceUsesBeginImmediate`、`41c4052` 的 `TestEP_BATCH_*`、`beffcc2` 的 `TestEP_GEN_*`、`6e17cb4` 的 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`、`aee15a3` 的 `TestEP_BATCH_GetStateSeparatesRetired`；但台账没有把它们逐批绑定，读者只能自行从提交历史反推。batch 13 甚至连真实提交 SHA 都没有，实际代码提交是 `aee15a3`，`eff5241` 只是其后的文档提交（`git diff --stat aee15a3..eff5241` 仅 `G2-ACCEPTANCE.md`，13+/4-）。

结论：**不满足“逐批绑定真实 Commit SHA、文件、测试、残留”**。batch 6-12 只有 SHA 和一句话摘要；batch 13 完全未绑定。

### 1.2 G2-FINDINGS-MATRIX 的 TOKEN-GEN R-08~R-11 是否区分已实现与 residual

不区分，且内容已过时：

- `G2-FINDINGS-MATRIX.md:94-97` 四行 R-08/R-09/R-10/R-11 全部写“R-10 部分（tokenKey 现有代际），Guard/Transport 代际未实施”，修复提交全部指向 `e8bfdf1`，具名测试为 `—`。
- 实际 `6e17cb4` 已增加 `tokenKey.GuardGen/TransportGen`、`registryAuthTransport` 两代际字段、`gateway.New` 装配代际分配、`tokenCacheKeyWithGen` 生产路径，并新增 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`（`internal/gateway/registryauth.go:30-41`、`registryprivate.go:178-194/258-260`、`gateway.go:181-184/272`、`token_gen_test.go:9-22`）。
- 台账 `G2-LEDGER.md:36` 与验收 `G2-ACCEPTANCE.md:48` 都写明：Guard/Transport 装配代际已实施，只有 A2 `authSnapshot` 与 §5.9 完整配置代际是 residual。
- 因此 matrix 既没有把“Guard/Transport 已实现”写出来，也没有把 residual 精确收窄到“A2 authSnapshot / §5.9”，反而把已实施项写成“未实施”。R-08/09/11 维持 `OPEN_G2`、R-10 单独 `PARTIAL_PENDING_REVIEW` 的差异也没有给出依据。

结论：**TOKEN-GEN 的 matrix 行与代码、台账、验收三方矛盾**，不能作为 R-08~R-11 的最终状态证据。

### 1.3 G2-ACCEPTANCE 的测试 HEAD 是否与实际最终代码一致

一致，但提交表不完整：

- `G2-ACCEPTANCE.md:5` 声明测试代码 HEAD 为 `aee15a3`。
- 提交图为 `eff5241 -> aee15a3 -> 7b52dab -> 6e17cb4 ...`；`aee15a3` 是最后一个含生产代码的提交，`eff5241` 仅改 `G2-ACCEPTANCE.md`。所以“测试 HEAD = `aee15a3`”与实际最终代码一致。
- 门禁日志可核：`/tmp/g2-final-test.log` SHA-256 = `f7317d5f...a8535`，`/tmp/g2-final-race.log` SHA-256 = `8de501cc...88165`，与 `G2-ACCEPTANCE.md:41` 完全一致；两份日志均 35 个 `ok`、0 个 `FAIL`，时间戳为 09:27:58 / 09:31:24，晚于 `aee15a3` 的 09:19:36。门禁声明本身可验证。
- 但 `G2-ACCEPTANCE.md:12-30` 的“已实施提交”表漏掉 `4cc5a79`、`7d90eda`、`beffcc2`、`6e17cb4` 四个代码提交，导致 `aee15a3` 无法沿该表回溯到 batch 6/7/9/11。

结论：**测试 HEAD 正确；提交清单不完整**。

### 1.4 CLOSED=0 是否被遵守

遵守：

- matrix 共 81 行（P0 7 / P1 49 / P2 25，脚本计数与去重均通过），没有一行状态为 `CLOSED`。
- P0 7 行全部 `FIXED_PENDING_REVIEW`；P1 有 `FIXED_PENDING_REVIEW` / `PARTIAL_PENDING_REVIEW` / `OPEN_G2` / `COVERED_BY_P0_POTENTIAL`；P2 仅 P2-5 `FIXED_PENDING_REVIEW`，其余 `OPEN_G2`。
- `G2-ACCEPTANCE.md:8`、`:53` 与 `G2-FINDINGS-MATRIX.md:4`、`:7` 均明确 `CLOSED=0`；未发现把 finding 标成 `CLOSED` 或宣称 G2 PASS。

### 1.5 是否误把旧 6e17cb4 报告当最终 HEAD 通过证据

没有直接把 `6e17cb4` 报告当作最终通过证据：

- `G2-ACCEPTANCE.md:51` 明确写“G3 三线复核仍待以 `aee15a3` 为新基线重跑；旧报告基线 `6e17cb4` 不能证明修复后代码通过”。
- 未发现验收或矩阵以 `6e17cb4` 报告作为 `aee15a3` 之后的 PASS 证据。

但存在同类陈旧绑定：`G2-LEDGER.md:41` 仍把“最终门禁”写成 `HEAD c6f1fc1`。`c6f1fc1..HEAD` 有 9 个提交、18 个 `internal/` 文件变更（+883/−164），`c6f1fc1` 早于 batch 6-13，不能称最终。该行与 `G2-ACCEPTANCE.md:5` 的 `aee15a3` 冲突，属于同一类“旧 HEAD 当最终”的问题。

## 2. Findings

### P1

#### C-P1-01 batch 13 未绑定 Commit SHA、文件、测试与残留
- file_line: `docs/evidence/3.5.28/g2/G2-LEDGER.md:38`
- why: 台账只写“batch 13（本批）：P1-B 活动集合/退役历史分离、GET/PUT 同 DTO、retired_endpoint_ids 全量升序”，没有 SHA、文件、测试、残留。实际代码提交是 `aee15a3`（`internal/api/endpoints.go`、`internal/store/endpoint_batch.go`、`internal/api/t3527_gap_c_test.go`、`internal/store/ep_batch_contract_test.go`，具名测试含 `TestEP_BATCH_GetStateSeparatesRetired`），其后 `eff5241` 仅文档。没有 SHA 就无法判定“本批”对应哪个快照，也无法核验测试是否随该批执行。
- fix: 将 batch 13 改为显式 `aee15a3`，逐项列出改动文件、具名测试（至少 `TestEP_BATCH_GetStateSeparatesRetired`、`TestT102_*`、`TestT13_*`）、残留（无/已知项）和 `eff5241` 仅文档的说明。

#### C-P1-02 batch 6-12 只绑定 SHA，未绑定文件、测试、残留
- file_line: `docs/evidence/3.5.28/g2/G2-LEDGER.md:31-37`
- why: 7 个批次条目均为“`SHA` + 一句话”，没有文件清单、具名测试、残留字段。P1 引言说“明细见实施提交与 `G2-ACCEPTANCE.md`”，但验收表本身漏掉 4 个提交且没有逐批文件/测试；读者只能去翻提交历史。任务要求的是逐批证据链，不是可反推的线索。
- fix: 在台账增加 batch 6-12 的逐批表：commit / 生产文件 / 具名测试 / residual / 状态；测试名可直接取各提交新增测试与对应 RULING 的“具名测试”段。至少补齐 `4cc5a79`、`7d90eda`、`41c4052`、`beffcc2`、`6e17cb4`、`7b52dab`。

#### C-P1-03 TOKEN-GEN R-08~R-11 未区分“Guard/Transport 已实现”与“A2/§5.9 residual”
- file_line: `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:94-97`
- why: 四行仍写“Guard/Transport 代际未实施”，修复提交指向 `e8bfdf1`，测试为 `—`。实际 `6e17cb4` 已实现 `GuardGen/TransportGen` 并有 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`；台账 batch 11 与验收 §3 均只把 A2 `authSnapshot`、§5.9 完整配置代际列为 residual。matrix 把已实现项写成未实施，且没有 residual 的精确表述；R-08/09/11 的 `OPEN_G2` 与 R-10 的 `PARTIAL_PENDING_REVIEW` 差异也无依据。
- fix: 将 R-08~R-11 的修复提交更新为 `6e17cb4`，写明 Guard/Transport 装配代际已实现、具名测试、状态（建议 R-10 及受影响行 `FIXED_PENDING_REVIEW` 或 `PARTIAL_PENDING_REVIEW`），并把 residual 精确写成“A2 authSnapshot 未改 ResolveTarget；§5.9 完整配置代际/旧池关闭/负缓存代际未实施”。

#### C-P1-04 台账全局状态与“最终门禁”HEAD 仍停留在旧快照
- file_line: `docs/evidence/3.5.28/g2/G2-LEDGER.md:40-41`
- why: `:40` 仍把“TOKEN-P1 的 Guard/Transport 代际失效”列入“仍未实施/未闭合”，与 batch 11（`:36`）及 `6e17cb4` 代码矛盾；`:41` 写“最终门禁（HEAD `c6f1fc1`）”，但 `c6f1fc1` 之后已有 9 个提交、18 个 `internal/` 文件变更，最终代码是 `aee15a3`，验收声明的门禁也是 `aee15a3`。这条会让复核者把旧门禁当最终门禁。
- fix: 从 `:40` 删除 TOKEN-P1 Guard/Transport 代际失效（仅保留 A2/§5.9 residual）；把 `:41` 改为 `aee15a3`，并注明普通/race 日志 SHA-256、执行时间与日志归档路径；若确实只在 `c6f1fc1` 跑过，必须明确写“该门禁不覆盖 batch 6-13”。

### P2

#### C-P2-01 验收“已实施提交”表漏掉 4 个代码提交
- file_line: `docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:12-30`
- why: 表中有 `41c4052`、`7b52dab`、`aee15a3`，但漏掉 `4cc5a79`（REALM-GET）、`7d90eda`（EP-TX）、`beffcc2`（EP-GEN）、`6e17cb4`（TOKEN-GEN）。因此 `aee15a3` 的测试快照无法沿该表回溯到 batch 6/7/9/11。
- fix: 补齐四个提交的行，写明内容与对应具名测试；或明确声明该表只列“部分代表提交”，并指向逐批台账。

#### C-P2-02 门禁日志只存在 `/tmp`，未归档进证据
- file_line: `docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:41`
- why: 两个 SHA-256 与 `/tmp/g2-final-test.log`、`/tmp/g2-final-race.log` 当前完全匹配（35 ok / 0 FAIL），但日志未复制到 `docs/evidence/`，`/tmp` 是易失目录；验收只写哈希不写路径，后续审计无法复现。当前可核不等于证据已固化。
- fix: 将两份日志（或压缩包）归档到 `docs/evidence/3.5.28/g2/logs/`，记录命令、`HEAD=aee15a3`、`TMPDIR`、退出码、SHA-256 与归档文件路径。

#### C-P2-03 matrix 的独立复核者说明仍只写 G1
- file_line: `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:7`
- why: 写“目前仅 G1 事后三线审查；任何 finding 均未被独立复核关闭”，但 `7b52dab` 已归档 G3 三线报告（基线 `6e17cb4`）。事实是“G1 事后审查 + G3（旧基线）均已存在，均未关闭任何 finding，均不能证明 `aee15a3`”。现表述既漏记 G3，也掩盖了旧报告基线已过期。
- fix: 改为“G1 事后三线 + G3 三线（`6e17cb4`）均已归档；两者均未关闭 finding，且 G3 基线早于 `aee15a3`，不得作为最终代码通过证据；当前 `CLOSED=0`”。

#### C-P2-04 matrix 的 P1 修复提交列仍限定在 batch 1/4/5
- file_line: `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:32`
- why: 例如 EP-P1-08 行仍只写 `ce21441/367150a/dfbb4f3`，未列 batch 8 的 `41c4052` 与 batch 13 的 `aee15a3`；同段多行写“见 G2-LEDGER P1 batch 1/4/5”，把 batch 6-13 排除在逐 finding 追溯之外。实际 EP-BATCH 的批量契约与 GET/PUT DTO 在 `41c4052`/`aee15a3`。
- fix: 对受 batch 6-13 影响的 P1 行补齐 commit 与具名测试；至少 EP-P1-05（EP-TX `7d90eda`）、EP-P1-08（EP-BATCH `41c4052`/`aee15a3`）、EP-P1-10（P1-B `aee15a3`），并把“batch 1/4/5”改为“batch 1/4/5/6-13 相关项”。

## 3. 已核实为真

- 分支与 HEAD：`feat/3.5.28-g2` = `eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`；工作树干净。
- `eff5241` 仅改 `G2-ACCEPTANCE.md`；最终代码提交是 `aee15a3`。
- 验收声明的测试/race 日志 SHA-256 与 `/tmp` 实际日志一致；35 个包 `ok`，0 `FAIL`。
- `CLOSED=0`：81 行无 `CLOSED`；无自报 G2 PASS。
- 未把 `6e17cb4` 报告直接当作 `aee15a3` 之后的通过证据；验收明确排除了它。

## 4. 复核限制

- 只读审查，未重跑 `go test`/`go test -race`；门禁结论基于日志哈希、时间戳与提交图核对，不替代独立重跑。
- 未读取另外两线本轮报告；未使用 `g3-review/REVIEW-G3-A.md`、`REVIEW-G3-B.md` 的结论。
- 未修改、未提交、未推送仓库。
