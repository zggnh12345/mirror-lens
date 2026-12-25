VERDICT=PASS
P0=0 P1=0 P2=2（2 条均为新发现 P2；上一轮 3 条 finding 全部已关闭）

# 第八轮独立复审报告（线 B）

- 审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.10.md`
- 提交：`cc00b36`（复核时 `git rev-parse HEAD` = `cc00b36f5b22ed8dd0a1581f517212571f7e7489`）
- SHA-256：`264463572bbad72e64caee09bcc793977a001133b3ad2b44b67e9011e421ce5f`（实测，与派发简报一致）
- 审核人：未参与起草的独立复审人 B（第八轮），只读；未读取本轮另一复审人报告，未读取 R0.9 报告以外的新增内容（旧稿仅用于确认取代关系）。
- 实测均在 `/opt/data/cache/scratch/r0.10-b/` 的仓库副本与影子树（`git archive HEAD | tar -x`）上执行，未向仓库 `docs/evidence/` 写入任何非报告文件。

## 一、上一轮（第七轮）finding 逐条裁定

### [已关闭][P1] §6.5 G4-06 行 L754 — 命令缺 `-v`/`-json` 但判据按 `=== RUN` 计数

- 结论：已关闭。R0.10 的 G4-06 正式命令与候选单轮命令都加了 `-v`：
  - L754 正式：`"$GO" test -p 1 -run "$NAMED_RE" -count=20 -v -timeout "${T}s" ./internal/gateway ./internal/scheduler ./internal/store ./internal/metrics ./internal/api ./internal/runner ./internal/version`
  - L754 候选单轮：`... -run "$NAMED_RE" -count=1 -v ./internal/...`
- 证据（本轮实跑）：在基线树（无 24 个新增测试）按同一 argv 的 `-count=1 -v` 形态执行，`rc=0`，`=== RUN` 行 4 条、顶层 `=== RUN   Test<无斜杠>` 4 条，正是 4 个既有测试（`TestPrivateAuthWrongPasswordNegativeCache`、`TestStaleEventLedgerBounded`、`TestCrossRunClosedLabels`、`TestSourceCandidatesHistogram`）。即：`-v` 能产出判据所依赖的 `=== RUN`；且当只有 4 个既有测试命中时 RUN 计数为 4 ≠ `$EXPECT_RUNS`（28/55），假绿会被判 FAIL，判别性成立。
- 4 个既有测试均落在命令列出的 7 个包内（实测 `grep -rn 'func Test…'`：`internal/gateway/privateauth_test.go:355`、`internal/scheduler/g3_fix_test.go:243`、`internal/metrics/crossrun_test.go:9`、`internal/metrics/p0_test.go:40`），因此 `EXPECT_RUNS=28/55` 的分母构成成立（24+4 / 27+24+4）。
- 残留小项见新发现 P2-2（顶层 RUN 的 grep 命令未写死），不影响本条关闭。

### [已关闭][P2] §6.5 载入约定 L712 / 公共前置 L736–L744 / §5.7 L571 — G1 产物写 `$EVD`（g4）而 `NAMED_RE` 读 `g1/`

- 结论：已关闭。R0.10 统一为「G1 生成到 `$G1D`、G4 复制到 `$EVD`」：
  - L736 前置显式赋值 `G1D=docs/evidence/3.5.38/g1`、`EVD=docs/evidence/3.5.38/g4`；
  - L741 `mkdir -p "$G1D" "$EVD"`；L742–L743 awk 产物落 `"$G1D/named-38.tsv"` / `"$G1D/named-39.tsv"`；L744 `cp "$G1D/named-38.tsv" "$G1D/named-39.tsv" "$EVD/"`；
  - L715 `NAMED_RE` 读 `"$G1D/named-38.tsv"`（与产物路径一致）；L712 载入约定写明「G1 先执行 §6.5 公共前置（`G1D=docs/evidence/$VER/g1`，产物落 `$G1D/named-38.tsv`、`$G1D/named-39.tsv`）」；
  - L740 注释「G1 生成到 `$G1D`，G4 复制到 `$EVD`；`NAMED_RE` 生成与 G4-07 共用」；§5.7 L571 的依赖说明「`$EVD/named-38.tsv` 与 named-39.tsv 已生成」与 L744 的复制一致。
- 证据（本轮实跑公共前置，`G1D/EVD` 重定向到 scratch）：抽取得 24 行 / 27 行，去重后 `u38=24 u39=27`；`NAMED_RE` 的 `|` 计数 = 54（= 55 成员，L716 断言成立）；`cp` 后 `$EVD` 内两份 tsv 齐备。

### [已关闭][P2] §6.5 G4-07 行 L755 — `source g4-07.sh` 未定义落盘步骤

- 结论：已关闭。L755 改为「把 §5.7 代码块落盘为 `$EVD/g4-07.sh`（首行 `set -o pipefail`）；父壳 `set -o pipefail` 后 `bash "$EVD/g4-07.sh" 2>&1 | tee "$EVD/named-tests.log"; rc=${PIPESTATUS[0]}; test "$rc" -eq 0`」，落盘对象、首行约束与执行方式均已定义；§5.7 代码块（L570–L588）首行实测确为 `set -o pipefail`。
- 证据（本轮实跑）：把 L570–L588 原样落盘为 `$EVD/g4-07.sh` 后在影子树（`git archive HEAD`）执行，父壳 `set -o pipefail` + `PIPESTATUS[0]`：
  - 退出码 `G4-07_RC=1`，日志首行 `FAIL missing-38`，随后列出 24 个尚未实现的具名测试——基线树按预期 fail-closed，不是假绿；
  - `n38==24 && n39==27 && n38+n39==51` 断言在脚本内通过（否则会先打 `FAIL named-count`）；
  - `"$GO" test -list '^Test' ./...` 在影子树产出 2543 个测试名，`comm -23` 比对正常；产物 `named-38.tsv/named-39.tsv/named-38.names.txt/named-39.names.txt/test-names.txt/missing-38.txt/named-tests.log` 均落 `$EVD`；
  - 以 `VER=3.5.39` 走 L585 分支同样 `rc=1`（保留 24 项断言生效）。

## 二、新发现

### [P2] §6.2 L670 — 轮次引用写死为「上一轮双审（R0.8）」，与实际上一轮 R0.9 不符

- 位置：L670「逐条给『已关闭 / 未关闭 / 新发现』+ 行号（逐条对应上一轮双审（**R0.8**）的 P0/P1/P2 finding）」。
- 事实：R0.10 的上一轮是 R0.9（L3/L5/L974 均写 R0.9 为第七轮，本稿为第八轮）；R0.8 是第六轮，其 2 条 P1 在 R0.9 已关闭。
- 影响：任务书是冻结契约文本，按字面执行的复核线会去核 R0.8 的 finding 清单，从而漏掉第七轮（R0.9）的 1 条 P1 + 2 条 P2——正是本轮要逐条关闭的那三条；与 §0.4 第 8 条「逐条列出上一轮 finding」的纪律不符（skill 冻结清单 §1「轮次引用不要写死上一轮版本号」高发项）。
- 修法（二选一）：R0.11 改 `R0.8` → `R0.9`；或若不在本轮改字节，则在 `g1/PLAN-FREEZE-R0.10.txt` 的 errata 段写明「L670 的『上一轮双审（R0.8）』应为 R0.9，本轮实际依据为 R0.9 的 1 P1 + 2 P2」，并附本轮双审报告路径。因属 P2 且不影响可执行门禁，不阻断冻结。

### [P2] §6.5 L754 — G4-06 判据写「顶层 `=== RUN` 计数」但未给出过滤命令，子测试会污染计数

- 位置：L754 判据列「候选单轮 `-count=1 -v` 顶层 `=== RUN` 计数 == `$EXPECT_RUNS`（28/55）」「正式 RC=0 且顶层 RUN 计数 == 20×`$EXPECT_RUNS`」。
- 事实：§5 L482 明确允许「父子断言用 `t.Run` 子测试」，`go test -v` 对子测试同样打印 `=== RUN   TestX/sub`。若执行者用 `grep -c '^=== RUN'`，计数会大于 `20×EXPECT_RUNS` 造成假红；任务书未给可直接复制的过滤式。
- 证据（本轮实跑）：`grep -cE '^=== RUN   Test[^/]+$'` 在基线单轮输出得 4（= 仅 4 个既有测试），与 `grep -c '^=== RUN'` 同值（本轮无子测试）；一旦新增 24 个测试带 `t.Run` 子断言，两式即分叉。
- 修法：在 L754 判据补一条确切命令，例如 `grep -cE '^=== RUN   Test[^/]+$' "$EVD/count20.log"`，并写明「子测试行含 `/`，不计入顶层」；或改判据为「`--- PASS:` 顶层行计数 == 20×`$EXPECT_RUNS`」。

## 三、本轮实测记录（原始输出摘要）

| 项 | 命令/做法 | 结果 |
| --- | --- | --- |
| 工具链 | L737–L739 原样 | `go version go1.27.3 linux/amd64`；`/opt/data/tools/go/bin/gofmt` 可执行；`toolchain_rc=0` |
| 抽取 | L742–L743 awk（读 R0.10 任务书） | named-38.tsv 24 行、named-39.tsv 27 行；去重 24/27；首行 `T38-01	TestAuthFailChallengeNotFinalFailure`，末行 `T39-27	TestCandidateCountLegacyCompat` |
| NAMED_RE | L715 原样 | `|` 计数 54（55 成员），L716 断言通过 |
| 既有 4 测试 | `grep -rn 'func Test…' --include='*_test.go'` | gateway/privateauth_test.go:355、scheduler/g3_fix_test.go:243、metrics/crossrun_test.go:9、metrics/p0_test.go:40 —— 均在 7 个被测包内 |
| G4-06 单轮 | `"$GO" test -p 1 -run "$NAMED_RE" -count=1 -v <7 包>` | rc=0；`=== RUN` 4 行；顶层 4 行；store/api/runner/version 打印 `[no tests to run]` |
| G4-07 | 落盘 L570–L588 为 `$EVD/g4-07.sh`，父壳 pipefail 执行 | `G4-07_RC=1`，`FAIL missing-38` 列出 24 项（基线未实现，符合预期）；产物 8 个文件落 `$EVD`；`VER=3.5.39` 分支 rc=1 |
| go test -list | `"$GO" test -list '^Test' ./... 2>/dev/null \| grep '^Test' \| sort -u` | 2543 行，可正常产出比对集 |

## 四、已核实 / NOT_VERIFIED

**已核实（本轮实跑或逐行比对）**

- 任务书 SHA-256 `26446357…ce5f`、HEAD `cc00b36`、取代关系（L3/L5）与 R0.9 归档报告存在。
- §6.5 公共前置（L736–L744）整体可执行：export/mkdir/awk/cp 全部成功，`$G1D` 与 `$EVD` 两份 tsv 一致。
- §5.7 抽取与计数断言（24/27/51）成立；`NAMED_RE` 55 成员；4 个既有测试存在于被测 7 包内。
- G4-06 命令形态（`-v`、`-run "$NAMED_RE"`、`-count`、`-timeout "${T}s"` 变量引用）与判据口径自洽；基线单轮可复现「4 个 RUN」的假绿拦截值。
- G4-07 落盘→执行→`PIPESTATUS[0]`→`test "$rc" -eq 0` 全链路可跑，失败时 fail-closed。
- §6.2 十一项清单（L656–L668）项数与 L602「十一项齐备」一致；§0.5 具名计数 24/27/51 与抽取结果一致。

**NOT_VERIFIED（本轮无法实测，非缺陷）**

- 24 个新增具名测试在 7 个包内的实际分布与 `EXPECT_RUNS=28`（3.5.38）/`55`（3.5.39）的最终实跑值——测试尚未实现，需 G2 后复核。
- `g1/count20.cmd.txt` 的 `T` 与 `NAMED_RE` 冻结值：G1 未开始，G4-06 的 `-timeout "${T}s"` 无法实测（本轮仅验证其语法与变量来源约定）。
- G4-06 正式轮 `20×EXPECT_RUNS`（560 / 1100）行 RUN 计数：需候选树与 `T`，未执行。
- `-count=20` 实际墙钟与 `T = ceil5(20×ELAPSED + 600)` 的不等式：需 G0 实测 ELAPSED，未执行。
