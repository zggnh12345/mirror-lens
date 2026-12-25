VERDICT=PASS

P0=0 / P1=0 / P2=3

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.10.md`（commit `cc00b36`，sha256 `264463572bbad72e64caee09bcc793977a001133b3ad2b44b67e9011e421ce5f`，997 行）。
复审线 A（第八轮，未参与起草，只读）。除本报告外未改动任何文件；未读取本轮另一复审人报告。

---

## 一、第七轮 finding 逐条裁定

- **[P1·已关闭] L754（§6.5 G4-06 行）** — 第七轮 B 的 P1（正式/单轮命令缺 `-v`/`-json` 而判据统计 `=== RUN`）主体已关闭：正式命令 `"$GO" test -p 1 -run "$NAMED_RE" -count=20 -v -timeout "${T}s" …` 与候选单轮 `"$GO" test -p 1 -run "$NAMED_RE" -count=1 -v …` 均显式带 `-v`，判据与 argv 一致；`EXPECT_RUNS` 28（24+4）/55（27+24+4，L730）与 §5.7 冻结数 24/27/51 自洽，`NAMED_RE` 55 成员 / 54 个 `|`（L716/L719）自洽。**残留见 N3**：判据「顶层 `=== RUN` 计数」仍未给计数命令（R0.9-b L22 的修法点名的过滤式未落地），按 P2 记，不阻断（只会超计成假 FAIL，不产生假绿）。

- **[P2·已关闭] L712、L740-744 与 §5.7 L571/L573-575** — 第七轮 B 的 P2（G1 产物写 `$EVD`(g4) 而 NAMED_RE 读 `g1/`）已关闭：L712 写明 G1 先执行 §6.5 公共前置，产物落 `$G1D/named-38.tsv`、`$G1D/named-39.tsv`，`NAMED_RE` 从 `$G1D` 生成；L740-744 公共前置（`mkdir -p "$G1D" "$EVD"` + 两次 awk + `cp` 到 `$EVD`）为唯一生成点；§5.7 L573-575 写 `$EVD` 供 G4-07 使用，L571 注释指向公共前置。g1/ 与 g4/ 两份 TSV 同源同字节，路径语义一致。

- **[P2·已关闭] L755（G4-07）** — 第七轮 B 的 P2（`source g4-07.sh` 未定义落盘步骤）已关闭：L755 明写「把 §5.7 代码块落盘为 `$EVD/g4-07.sh`（首行 `set -o pipefail`）」，并给出父壳 `set -o pipefail` + `bash "$EVD/g4-07.sh" 2>&1 | tee "$EVD/named-tests.log"` + `rc=${PIPESTATUS[0]}` + `test "$rc" -eq 0`；与 §5.7 块首行 `set -o pipefail`（L570）一致，不再出现子壳内设 pipefail 的写法。

- **[P2·已关闭] L712 / L740-744** — 第七轮 A 的 P2（G1 抽取与 G4 复制路径需一致）同上，由公共前置统一生成 + 复制解决。

## 二、新发现

- **[P2] L670（§6.2）** — 结论：轮次引用落后一版，「逐条对应上一轮双审（R0.8）的 P0/P1/P2 finding」应为 **R0.9**（第七轮，B 0 P0 / 1 P1 / 2 P2，报告 `g1/review-taskbook-r0.9-{a,b}.md`）。证据：全文 `grep -n 'R0\.8'` 仅 L3/L5（历史行，正确）与 L670；L5 历史行已写「R0.9（commit 48e885a，第七轮 A PASS / B 0 P0 / 1 P1）」，与 L670 自相矛盾；这正是 `references/taskbook-freeze-checklist.md` §1「轮次引用不要写死上一轮版本号」。修法：改为「上一轮双审（R0.9）」或不写死版本号。

- **[P2] L736（公共前置 `export` 行）对 L730、L754** — 结论：参数表定义了 `EXPECT_RUNS`（28/55，L730），G4-06 判据引用 `== $EXPECT_RUNS`，但 L736 的 `export VER=… OLDVER=… BASE=… IMAGE_TAG=… G1D=… EVD=…` 未赋 `EXPECT_RUNS`；L712 要求的 `cp "$G1D/count20.cmd.txt" "$EVD/"` 也不在公共前置或 G4-06 命令里（只有散文「G4 复制到」）。证据：全文 `grep -n 'EXPECT_RUNS'` 仅 L730、L754 两处命中，赋值处缺失；照 L736 逐字执行时 `test <n> -eq ""` 报错（fail-closed，不产生假绿，但门禁命令不可原样执行）。修法：L736 增 `EXPECT_RUNS=28`（3.5.39 用 55），并把 count20.cmd.txt 的 `cp` 写进公共前置或 G4-06 命令。

- **[P2] L754（G4-06 判据）、L752（G4-04 判据）** — 结论：两条判据都要求「计数」，但未给计数命令。`-v` 下子测试的 `=== RUN   TestX/sub` 行不缩进，`grep -c '=== RUN'` 会把子测试计入 → 顶层计数超计、门禁假 FAIL（`-count=20` 下放大 20 倍），第七轮 B 的修法已点名要过滤式。L752 的「`-json` 逐包计数与逐例 PASS/FAIL/SKIP 核对」同类，也无命令。修法：G4-06 判据补 `grep -cE '^=== RUN   Test[A-Za-z0-9_]+$'`（或 `-json` 后按 `Action=run` 且 `Test` 不含 `/` 计数）并写明「日志 = `$EVD/count20.log`」；G4-04 补 `jq`/awk 计数命令（如按 `Action` 与 `Package` 聚合，`FAIL==0`、条件跳过逐条登记）。附带（同处）：候选单轮命令未带 `-timeout`，依赖默认 10m，建议补 `-timeout 10m` 与正式命令对齐。

## 三、其他抽查（无 finding）

- 具名计数自洽：T38-01..24 = 24（F02 17 + F03 7），T39-01..27 = 27（F04 6 + F05 8 + F06 7 + F07 6），合计 51，与 L89、L567、L577 断言一致。
- `NAMED_RE` 加数成立：4 个既有测试在 `v3.5.37` 实测存在（见下），故 3.5.38 树 `28`、3.5.39 树 `55` 与 L730 一致；`-run` 对不存在的成员不报错，3.5.38 树按 28 计合理。
- 固定门编号 G0–G8 齐全，G6 仍为性能对照（§6.7 L781-794），未被证据收尾占用。
- 冻结记录外置（L3/L38/L73/L670），正文不回填任务书 SHA/commit；版本负例基线按版写死（L88：3.5.38 拒 3.5.37，3.5.39 拒 3.5.38）。
- 授权终点与禁止项一致（L16、L250、L265-268、L985）；停止条件 L270-278 未把内部可控门列为等授权。
- 结论措辞纪律：PASS/FAIL/NOT_VERIFIED/INCONCLUSIVE 不得改写（L78、L995-997）；G5 BLOCKED 路径与 `CANDIDATE_READY=false` 已写死（L606、L779）。

## 已核实（本轮实跑/实读）

- `git log --oneline -3`：HEAD = `cc00b36`（docs: 任务书 R0.10…）；`sha256sum` = `26446357…ce5f`；`wc -l` = 997。
- 4 个既有测试名在 `v3.5.37` 存在（`git grep`）：`internal/gateway/privateauth_test.go:355`、`internal/metrics/crossrun_test.go:9`、`internal/metrics/p0_test.go:40`、`internal/scheduler/g3_fix_test.go:243`。
- `docs/evidence/3.5.38/g1/` 下 `review-taskbook-r0.9-{a,b}.md` 存在；已读 r0.9-b 的 P1 行（L22）原文，与 R0.10 L754 逐项比对。
- 全文 `grep -n 'R0\.8'`、`grep -n 'EXPECT_RUNS'` 命中位置（L3/L5/L670；L730/L754）与上述判定一致。
- R0.10 表格行格式与 §5.7 awk 抽取式匹配（L484-563 的 `| T38-NN |` / `| T39-NN |` 行存在）。

## NOT_VERIFIED

- 未在 R0.10 上实跑 §5.7 抽取命令与 L715 `NAMED_RE` 生成（只读复审，未向 `g1/`、`g4/` 落盘 TSV）；24/27 与 54 个 `|` 引自已归档的 r0.9-b 报告，本轮未复跑。
- 未核验 G4-08 `scripts/check-version.sh --ref-type branch` 的参数解析行为、G4-09/G4-10 的本机工具与镜像可构建性（超出任务书文本审核范围，属 G0/G4 执行期证据）。
- 未读取本轮另一复审人（线 B）的报告（按约束不读）。
