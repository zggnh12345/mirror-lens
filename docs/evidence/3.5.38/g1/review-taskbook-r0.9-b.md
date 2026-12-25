VERDICT=CHANGES_REQUIRED
P0: 0 项 / P1: 1 项 / P2: 2 项

# 任务书 R0.9 第七轮独立复审报告（线 B）

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.9.md`
提交：`48e885aa4b77359261b029e31b28bb77edb9e6b0`（`release/3.5.38`）
SHA-256：`8307d993449961a4f2648a0bf10500c24233905232191c92737fa7091eeb52f5`
方式：只读复审；未读取本轮另一复审人报告；未改代码/任务书/commit。

## 第六轮 finding 逐条裁定

- [P2·已关闭] L602（§6 G1 总览行）— 已由「十项齐备」改为「两份计划 §6.2 十一项齐备」；实测 §6.2 L658-668 编号项计数为 11。与 §6.2 一致。
- [P2·已关闭] L5（历史版本行）— 已改为「R0.7（commit 950dc01…第五轮 0 P0 / 1 P1 / 5 P2）」，旧的「1 P1 / 4 P2」不再出现；与第六轮要求一致（R0.7-a 报告头 0/0/4、R0.7-b 报告头 0/1/3，合并去重口径 5 P2）。
- [P1·已关闭] L754（§6.5 G4-07）+ L570（§5.7 块）— 已改为父壳 `set -o pipefail` 后执行 `{ bash -c 'set -o pipefail; source g4-07.sh'; } 2>&1 | tee "$EVD/named-tests.log"; rc=${PIPESTATUS[0]}; test "$rc" -eq 0`，并明示禁止只在 `{ }` 内设 pipefail。实测三种桩脚本：管道内 `grep` 无匹配 → `PIPESTATUS[0]=1`、wrapper `test` rc=1；正常 → 0/0；`exit 1` → 1/1。`tee` 不再吞退出码，`bash -c` 也隔离了 `exit` 不退出父壳。
- [P1·已关闭] L712、L716（§6.5 NAMED_RE 生成）+ L753（G4-06）— 已规定 G1 先执行 §6.5 公共前置的具名清单抽取（从任务书 awk 生成，G1 时点可存在），再生成 `NAMED_RE`；L716 增加 `54` 个 `|` 断言（55 个成员）。实测：从 R0.9 抽取 `named-38.tsv` 24 行/24 唯一、`named-39.tsv` 27 行/27 唯一；L715 命令在 `g1/` 下有 TSV 时输出 **54 个 `|`**（55 成员 = 51 具名 + 4 既有），与断言一致。G4-06 判据已由「`=== RUN` > 0」改为 `== $EXPECT_RUNS`（28/55）与正式 `== 20×$EXPECT_RUNS`。核心假绿路径已关闭；正式命令缺 `-v` 见新 P1，G1 路径不一致见新 P2。
- [P2·已关闭] L738（§6.5 公共前置）— 已改为 `GO=$(command -v go); GOFMT=$(dirname "$GO")/gofmt; export GO GOFMT`；L737 同时 `export PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`。跨脚本/子壳可继承。
- [P2·已关闭] L670（§6.2）— 已改为「逐条对应上一轮双审（R0.8）的 P0/P1/P2 finding」，可机械定位到 `g1/review-taskbook-r0.8-{a,b}.md`（0 P0 / 2 P1 / 3 P2）。

## 新发现

- [P1] L753（§6.5 G4-06 行）— 结论：正式 `-count=20` 命令与候选单轮 `-count=1` 命令均未带 `-v`/`-json`，但 PASS 判据要求「候选单轮 `-count=1 -v` 顶层 `=== RUN` 计数 == `$EXPECT_RUNS`」「正式 RC=0 且顶层 RUN 计数 == 20×`$EXPECT_RUNS`」。`go test` 不带 `-v` 不输出 `=== RUN` 行，正式判据按冻结命令不可满足；操作者自行补 `-v` 又会偏离日志头 argv。证据：L753 全文仅判据文字出现 1 次 `-v`，两条命令 argv 均无 `-v`/`-json`。修法：两条命令显式加 `-v`（或 `-json` 并给出 JSON 事件计数命令），并给出顶层计数过滤式（如 `grep -E '^=== RUN   Test[^/]+$'` 排除子测试），同步日志头完整 argv。
- [P2] L712、L715 与 L736、L740-743（§6.5 载入约定/公共前置）— 结论：载入约定称 G1 产物落 `g1/named-38.tsv`、NAMED_RE 读相对路径 `g1/named-38.tsv`，但公共前置实际写 `$EVD/named-38.tsv` 且 L736 固定 `EVD=docs/evidence/3.5.38/g4`；仓库根无 `g1/`（实测 `test -e g1/named-38.tsv` 失败）。按字面从仓库根执行 G1 步骤，`cut` 读不到 TSV，只剩 4 个既有测试名，因 L716 断言 54 个 `|` 而 fail-closed（非假绿）。修法：G1 显式 `EVD=docs/evidence/$VER/g1`，L715 改 `cut -f2 "$EVD/named-38.tsv"` / `named-39.tsv`（或明确在 `docs/evidence/$VER` 下执行），并同步 L740 注释。
- [P2] L754（§6.5 G4-07）— 结论：命令 `source g4-07.sh` 引用的文件名在任务书中未定义落盘步骤；§5.7 只有无标题代码块，未说明将其原样写入 `g4-07.sh` 及路径。按字面 source 失败 → `bash -c` RC=1 → fail-closed，但 G4 可执行性依赖未成文约定。修法：G4-07 行写明「将 §5.7 代码块原样落盘为 `$EVD/g4-07.sh`（或仓库根 `g4-07.sh`）后再 source」，或直接给出落盘命令。

## 实测证据（本次执行）

- `git log -1`：`48e885a…`；`sha256sum`：`8307d993…`；分支 `release/3.5.38`。
- §6.2 编号项计数：`awk` 统计 = 11。
- 具名抽取：`named-38.tsv` 24 行/24 唯一；`named-39.tsv` 27 行/27 唯一。
- NAMED_RE：L715 命令输出 54 个 `|`（55 成员）。
- G4-07 外层管道：fail → `PIPESTATUS[0]=1` / wrapper rc=1；ok → 0/0；`exit 1` → 1/1。
- G4-06：L753 中 `-v` 仅出现在判据文字，正式与单轮命令 argv 均无 `-v`/`-json`。
- 仓库根 `g1/named-38.tsv` 不存在（`test -e` 失败）。

## 已核实

- R0.9 提交/SHA-256 与审核对象一致。
- 第六轮 6 条 finding 的关闭位置与行号（L5、L602、L670、L712/716、L738、L754）。
- §6.2 共 11 项。
- NAMED_RE 54 个 `|`（55 成员）。
- G4-07 外层管道退出码传播（fail/ok/exit1 三场景）。
- R0.8-b 报告头 `P0=0 P1=2 P2=3`；R0.7-a/b 报告头计数已核对。

## NOT_VERIFIED

- 4 个既有测试名在当前基线树的存在性（本轮未重 grep；R0.8-b 报告称均存在）。
- R0.7 合并去重后 5 P2 的逐条归并（仅核对报告头计数）。
- `go test -v` 子测试 `=== RUN` 行格式与顶层过滤计数（未实跑 `go test`）。
- 修正路径后的 G1 实跑（本轮只读，未在证据目录生成 TSV）。
