# REVIEW-G3-C — G2 证据/台账/验收真实性只读复核

- 复核对象：HEAD `6e17cb4`（`feat/3.5.28-g2`），工作树 `/opt/data/cache/scratch/g3-review/line-c`
- 复核范围：`G2-FINDINGS-MATRIX.md`、`G2-LEDGER.md`、`G2-ACCEPTANCE.md`、`decisions/*` 与 27 个提交的实际内容
- 约束：只读；唯一写入本文件；未提交、未推送、未改任何状态
- 裁决：**CHANGES_REQUIRED**（P0=0，P1=4，P2=5）

## 0. 结论摘要

G2 没有把任何 finding 写成 `CLOSED`，验收结论也明确写“未通过 G2 全量验收”，因此不存在“自报 PASS”。但证据链在 HEAD 上不成立：

1. 验收报告与“最终门禁”停在 `c6f1fc1`，其后已有 5 个代码提交、16 个文件、+813/−154 行，验收/矩阵均未覆盖；
2. 矩阵把台账与验收都明确列为“未实施”的 4 个 Realm P1 和 EP-P1-09 写成 `FIXED_PENDING_REVIEW`，属未修却记已修；
3. 验收 §3 的未完成清单漏掉矩阵仍为 `OPEN_G2`/`PARTIAL` 的 GW-03、TP-03、GW-04、R-05，少报 4 项 P1；
4. REALM-GET 的 HTTPS 端口跨版本冲突 `BLOCKED` 只出现在裁定与台账一行，正式验收记录完全没有登记。

正面核实：12 份双顾问报告的 SHA-256 前缀与 6 份裁定登记全部一致；`git ls-remote` 远端 HEAD = `6e17cb4`，与本地一致；7 个 P0 的提交、文件与具名测试均真实存在。

## 1. 独立复现（非采信自报）

环境：`go1.27.3 linux/amd64`，`GOTOOLCHAIN=local`，工作树干净。

| 门禁 | HEAD `6e17cb4` 实测 | 结论 |
|---|---|---|
| `go vet ./...` | rc=0，无输出 | 与自报一致 |
| `go test ./... -count=1` | rc=0，35 包 ok，无 FAIL | 与自报一致（但自报快照是 `c6f1fc1`） |
| `go test -race ./... -count=1` | rc=1：`internal/config` `TestMigrateModePreserved` 失败（`migrate_test.go:464` 迁移后权限 700，期望 640）；其余 34 包 ok | 默认 `TMPDIR` 下并非全绿 |
| 同上，`TMPDIR=/tmp`，仅该用例 | rc=0 PASS | 验收 §4 已披露该环境差异（`G2-ACCEPTANCE.md:49`） |

结论：`G2-ACCEPTANCE.md:29-33` 的“全绿”在其声明的 `TMPDIR=/tmp` 口径下可复现；`G2-LEDGER.md:39` 的“`go test -race ./...` 全绿”没有写该限定，按默认 `TMPDIR` 在 HEAD 上不成立。

## 2. P1（4）

### P1-1 门禁/验收证据不覆盖被复核 HEAD，且“最终门禁”标注失实

- `docs/evidence/3.5.28/g2/G2-LEDGER.md:39`：`最终门禁（HEAD c6f1fc1）... go test ./... 全绿；go test -race ./... 全绿`。实际 HEAD 为 `6e17cb4`，`c6f1fc1..HEAD` 有 5 个代码提交：`4cc5a79`、`7d90eda`、`41c4052`、`beffcc2`、`6e17cb4`；`git diff --stat c6f1fc1..HEAD -- internal/` = 16 files, +813/−154。把 `c6f1fc1` 称为“最终”与事实不符。
- `docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:5`、`:29-33` 同样只声明 `c6f1fc1` 快照；`:10-27` 的“已实施提交”表止于 `c6f1fc1`，完全缺 `4cc5a79`（REALM-GET）、`7d90eda`（EP-TX）、`41c4052`（EP-BATCH）、`beffcc2`（EP-GEN）、`6e17cb4`（TOKEN-GEN）。
- 后果：验收记录无法证明被复核 HEAD 的门禁与修复范围；读者会把 G2 误读为停在 `c6f1fc1`。这是本轮“自报全绿”问题的主体——绿是真的，但绿的是旧快照。

### P1-2 矩阵把未实施项写成 `FIXED_PENDING_REVIEW`（未修记已修）

- `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:39-45`：`G0-REALM-P1-05/06/07/09/10/11` 全部标 `FIXED_PENDING_REVIEW`。
  同一批 ID 在 `G2-LEDGER.md:38` 与 `G2-ACCEPTANCE.md:38` 均写“仍未实施/未闭合：REALM-P1-05/06/10/11”。矩阵未给出任何修复提交或具名测试，无法支持“已修”。
- `G2-FINDINGS-MATRIX.md:33`：`EP-P1-09` 标 `FIXED_PENDING_REVIEW`，`G2-LEDGER.md:38` 明确列为“未实施/未闭合”。
  代码侧也只部分成立：`internal/store/endpoints.go:247-257` 的单条 `AddEndpoint` 在零 Endpoint 时仍复制 0 行、不 seed；`internal/store/policy.go:354-356` 的 `setRealmPolicyOn` 在 0 行时仍静默 `return nil`（初始化成功假象未消除）。
- `G2-FINDINGS-MATRIX.md:29`：`EP-P1-05` 标 `FIXED_PENDING_REVIEW`，但该 finding 覆盖的写入路径仍用普通 `s.db.Begin()`：`internal/store/host.go:376`（`SetRepoHost`）、`internal/store/store.go:994`（`SetStatusWhy`/恢复）、`internal/store/policy.go:252`（`SetRealmPolicy`）。矩阵引用的提交 `ce21441/367150a/dfbb4f3` 均未触及这些路径（实际只改了 `AddSource`，见 `7d90eda`，矩阵未登记）。
- 影响：`CLOSED=0` 的自述仍成立，但 `FIXED_PENDING_REVIEW` 被当成“已修待复核”使用；对上述 ID，复核者会去复核不存在的修复。

### P1-3 验收 §3 少报 4 项矩阵仍开放/部分的 P1

`docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:38-44` 的未完成清单 vs 矩阵：

| ID | 矩阵状态（file:line） | 验收 §3 |
|---|---|---|
| GW-03 | `OPEN_G2`，`G2-FINDINGS-MATRIX.md:46` | 未列 |
| TP-03 | `OPEN_G2`，`G2-FINDINGS-MATRIX.md:52` | 未列 |
| GW-04 | `PARTIAL_PENDING_REVIEW`，`G2-FINDINGS-MATRIX.md:48` | 未列 |
| R-05 | `PARTIAL_PENDING_REVIEW`，`G2-FINDINGS-MATRIX.md:64` | 未列（`:41` 的 TOKEN 代际指 R-08～R-11，不是 R-05） |

验收 §3 自称“未完成项（阻断 G2 PASS）”，却比矩阵少 4 项；同一份证据包内“开放项”口径不一致，属未关闭项未如实记录。

### P1-4 REALM-GET 的 `BLOCKED` 未进入验收/矩阵

- `docs/evidence/3.5.28/g2/decisions/REALM-GET-RULING.md:13-14`：HTTPS Realm 完整 Origin/端口语义因 EP-006 与 3.5.24 冻结裁定②冲突，**BLOCKED，不自行改**，待所有者裁决。
- 仅 `G2-LEDGER.md:31` 用一行提到“HTTPS 端口完整 Origin 语义因跨版本裁定冲突 BLOCKED”；`G2-ACCEPTANCE.md:36-49`（未完成项/未验证）与 `G2-FINDINGS-MATRIX.md` 全文均无该阻断项，也没有对应 finding ID。
- 同类问题较轻的一项：`decisions/REDIRECT-RULING.md:7-19` 的 D1-D4 四项 BLOCKED，验收 `:40` 只把 R-03/06/07/13 写成“未完成”，未记录“因 D1-D4 未裁决而 BLOCKED”，只有台账 `:35` 记了。
- 影响：正式验收记录无法让所有者看到“哪些不是没做，而是等裁决”。

## 3. P2（5）

1. **矩阵对 TOKEN-GEN 已过时**：`G2-FINDINGS-MATRIX.md:94-97` 仍写 `R-08～R-11` 为 `OPEN_G2`、理由“Guard/Transport 代际未实施”；`6e17cb4` 已加 `GuardGen/TransportGen`（`internal/gateway/registryauth.go:30-41`、`registryprivate.go:178-192`、`gateway.go:181-184,272`），裁定见 `TOKEN-GEN-RULING.md:9-13`。同处 `G2-LEDGER.md:36` 又写“batch 11（阶段3，**待提交**）”，但该批已是 `6e17cb4`。
2. **EP-BATCH 裁定与实现不一致**：`decisions/EP-BATCH-RULING.md:13` 要求 `PUT/GET` 都返回 `retired_endpoint_ids` 等派生字段；`internal/api/endpoints.go:35-42` 的 GET 只返回 `endpoints/routable/base_url_mirror/policy_initialization`，缺 `retired_endpoint_ids`。
3. **台账批次可追溯性不足**：`G2-LEDGER.md:25-30` 的 batch 1-5 有提交号，`:31-35` 的 batch 6-10 没有任何提交号；`:23` 统一写“状态均为 `FIXED_PENDING_REVIEW`”，与 `:35` 的 batch 10 BLOCKED、矩阵 `:48/:64` 的 GW-04/R-05 `PARTIAL` 冲突。
4. **台账 race 结论缺环境限定**：`G2-LEDGER.md:39` 写 `go test -race ./... 全绿`；HEAD 默认 `TMPDIR` 下 `internal/config` 的 `TestMigrateModePreserved` 实测失败（`internal/config/migrate_test.go:464`），仅 `TMPDIR=/tmp` 通过。验收 `:49` 已披露，台账未披露。
5. **REALM-GET 裁定对顾问共识的表述过强**：`REALM-GET-RULING.md:3` 称“两项独立意见一致：…HTTPS 端口存在跨版本裁定冲突”；`REALM-GET-A.md:11,75` 明确要求所有者覆盖冻结裁定②后才改，但 `REALM-GET-B.md:18,24-26` 直接给出两端修复方案与测试清单，未提 3.5.24 冻结冲突。裁定结论（BLOCKED）可以成立，但“两位顾问均指出冲突”不被 B 报告支持。

## 4. 逐项核对通过的部分（不计缺陷）

- **计数**：矩阵 7/49/25=81 行，无重复 ID；P0 7 行全 `FIXED_PENDING_REVIEW`，P1 30 固定/9 covered/7 open/3 partial，P2 24 open/1 fixed；`CLOSED=0` 与全文一致。
- **P0 真实性**：7 个 P0 的提交均存在且触及声明文件：`054c61f`、`3282506`、`aa9a0fd`、`28a34b4`、`6416d27`；具名测试计数与矩阵一致：`TestEP_P0_01_*`=3、`TestEP_P0_02_*`=4、`TestREALM_P0_*`=4、`TestGW01_*`=5、`TestGW02_*`=2、`TestR01_*`=1、`TestR02_*`=1、`TestPolicyAPISourceLevel`=1。
- **裁定完整性**：12 份顾问报告 SHA-256 前缀与 6 份裁定登记逐份一致（如 `EP-BATCH-A c4efb1e7`、`REDIRECT-B 071e9b34`、`TOKEN-GEN-B ad5d587e`）；裁定中的“未闭合/residual”声明与对应提交基本一致（TOKEN-GEN 的 A2/§5.9 未做、EP-BATCH 的 API 级 JSON 测试未补均已如实写明）。
- **推送**：`git ls-remote origin refs/heads/feat/3.5.28-g2` = `6e17cb41d2e882b5446978c58778a09ab19e1d16`，与本地 HEAD 一致；`G2-ACCEPTANCE.md:3,7` 的推送陈述成立（`47384a3` 为其祖先）。
- **没有假 PASS / 假 CLOSED**：`G2-ACCEPTANCE.md:8` 明确“未通过 G2 全量验收”，矩阵 `:4,:7` 明确 `CLOSED=0`；未发现把 finding 写成 `CLOSED` 或宣称 G2 PASS 的语句。

## 5. 裁决与整改要求

**CHANGES_REQUIRED**。最小整改：

1. 把 `G2-ACCEPTANCE.md` 的测试快照与提交表更新到 `6e17cb4`（或明确标注“本记录仅覆盖 `c6f1fc1`，其后 5 个代码提交未验收”），并重跑 `vet/test/race`（`TMPDIR=/tmp`）落盘；
2. 以台账为准修正矩阵 `:29,:33,:39-45` 的状态，或在矩阵中给出对应修复提交与具名测试，二者取一；
3. 把 GW-03、TP-03、GW-04、R-05 补进验收 §3；
4. 把 REALM-GET 的 HTTPS 端口 `BLOCKED`（及 REDIRECT D1-D4）作为独立阻断项写进验收，注明“待所有者裁决”，不要只留在裁定文件；
5. 台账补 batch 6-11 的提交号，删除“待提交”，并给 race 结论加 `TMPDIR=/tmp` 限定。

在上述 1-4 完成前，G2 证据包不能作为任何 finding 关闭或阶段通过的依据。
