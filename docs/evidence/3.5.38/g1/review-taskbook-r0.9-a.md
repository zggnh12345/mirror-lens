VERDICT=PASS
P0=0 P1=0 P2=4

# 任务书 R0.9 第七轮独立复审报告（线 A）

- 审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.9.md`（commit `48e885a`，sha256 `8307d993449961a4f2648a0bf10500c24233905232191c92737fa7091eeb52f5`，996 行，与派发口径一致）。
- 复审身份：未参与起草的独立复审人 A（第七轮）。只读审核；未改代码/任务书/commit；未读取本轮另一位复审人报告（`review-taskbook-r0.9-b.md` 未访问）。旧稿 R0.8 与历轮报告（含 `review-taskbook-r0.8-a.md`、`-b.md`）只读参照。
- 依据：`/opt/data/skills/software-development/wish-driven-delivery/SKILL.md` §1/§4/§6 及 `references/taskbook-freeze-checklist.md` §2/§9。
- 裁定口径：原第六轮 6 条 finding 中 5 条已关闭，第 ④ 条主缺陷（成员数断言、精确 RUN 计数）已关闭但残留 G1 输入路径不一致（P2）；本轮新发现/遗留 P2 共 3 条。全部 P2 均为 fail-closed 或可执行性缺陷，不构成假绿，不阻断 G1 冻结；P0/P1=0，故判 PASS。

---

## 一、第六轮 6 条 finding 逐条裁定（带 R0.9 行号）

1. **[已关闭] ① §6 G1 行「§6.2 十项齐备」与 §6.2 实有 11 项矛盾** — L602 已改为「两份计划 §6.2 十一项齐备」，§6.2 清单 L658-668 实为 1..11 共 11 项（第 11 项 `g1/count20.cmd.txt`），L672 PASS 判据同步。证据：`grep -n '十一项' R0.9` 仅 L602。
2. **[已关闭] ② 历史行「第五轮 0 P0 / 1 P1 / 4 P2」应为 5 P2** — L5 已写「R0.7（commit 950dc01，sha256 2edf77f8…，第五轮 0 P0 / 1 P1 / 5 P2）」，与 `r0.7-a.md`（0/0/4）+ `r0.7-b.md`（0/1/3）去重后的 1 P1 + 5 P2 一致；L973 的第六轮自述「A PASS / B 0 P0 / 2 P1」与 `r0.8-b.md` L2 一致。
3. **[已关闭] ③ G4-07 的 `set -o pipefail` 只在 `{ }` 内、外层 `| tee` 吞退出码** — L754 已改为「父壳先 `set -o pipefail`，再 `{ bash -c 'set -o pipefail; source g4-07.sh'; } 2>&1 \| tee "$EVD/named-tests.log"; rc=${PIPESTATUS[0]}; test "$rc" -eq 0`，禁止只在 `{ }` 内设 pipefail」。父壳 pipefail + `PIPESTATUS[0]` 使左端 `bash -c` 的失败真实传出，不再取 `tee` 的 0。
4. **[未关闭（部分关闭，仅余 P2 路径不一致）] ④ NAMED_RE 读 G4 目录 tsv（G1 时不存在）且无成员数断言；G4-06 仅 `=== RUN > 0`，4 个既有测试可假绿** — 假绿面已关闭：L712-719 改为 G1 生成 `g1/named-38.tsv`/`g1/named-39.tsv` 后生成 `NAMED_RE`，L715 读取 `g1/` 下 tsv，L716 增 `test "$(printf '%s' "$NAMED_RE" | tr -cd '|' | wc -c)" -eq 54`（55 成员）断言，L719 复述；L730 冻结 `EXPECT_RUNS`=28/55，L753 把判据收紧为候选单轮 `-count=1 -v` 顶层 `=== RUN` 计数 == `$EXPECT_RUNS`（28/55）且正式计数 == 20×`$EXPECT_RUNS`，4 个既有测试假绿已不可能。残留见 P2-1：L736 硬编码 `EVD=docs/evidence/3.5.38/g4`、L742-743 写 `"$EVD/named-*.tsv"`，与 L712/L715/L740 要求的 `g1/named-*.tsv` 不一致。
5. **[已关闭] ⑤ GO/GOFMT 未 export** — L738 已写 `GO=$(command -v go); GOFMT=$(dirname "$GO")/gofmt; export GO GOFMT`；L737 `export PATH=/opt/data/tools/go/bin:$PATH ...`；§0.2 L39 与 §5.7 L571「GO 已导出」口径一致。
6. **[已关闭] ⑥ §6.2「上一轮」不可机械核对** — L670 已改为「逐条对应上一轮双审（R0.8）的 P0/P1/P2 finding」，并点名 `g1/review-taskbook-r0.9-a.md` / `-b.md`，可直接对 `review-taskbook-r0.8-{a,b}.md` 逐条核对（对应本报告第一节）。

---

## 二、本轮新发现与残留（均 P2）

- **[P2-1] L712、L715、L736、L740-743（§6.5 载入约定 / 公共前置）— G1 具名 tsv 的产出路径与读取路径不一致** — 结论：L712 要求「G1 先执行 §6.5 公共前置的具名清单抽取（产物落 `g1/named-38.tsv`、`g1/named-39.tsv`）」，L740 注释亦写「G1 生成到 g1/」，L715 读 `g1/named-38.tsv` 与 `g1/named-39.tsv`；但唯一的抽取命令 L736 硬编码 `export ... EVD=docs/evidence/3.5.38/g4`，L742-743 写 `"$EVD/named-38.tsv"` 与 `"$EVD/named-39.tsv"`。G1 按字面执行时 `g1/` 下 tsv 仍不存在，L715 退化为仅 4 个既有测试，L716 的 54 管道断言随即失败（fail-closed，不假绿，但 G1 无法按字面冻结 `g1/count20.cmd.txt`）。证据：L712/L715/L736/L740/L742-743 逐行对照。修法：在 L712 显式写「G1 执行公共前置前先将 `EVD` 设为 `docs/evidence/$VER/g1`」，或让 L715 直接从任务书矩阵 awk 现算 tsv（不依赖 `$EVD`）。
- **[P2-2] L753（§6.5 G4-06）— 正式 `-count=20` 命令未带 `-v`，顶层 `=== RUN` 计数判据无法从正式日志核对** — 结论：候选单轮判据写明「`-count=1 -v` 顶层 `=== RUN` 计数 == `$EXPECT_RUNS`」，但正式命令 `"$GO" test -p 1 -run "$NAMED_RE" -count=20 -timeout "${T}s" ...` 无 `-v`；`go test` 无 `-v` 时不输出 `=== RUN` 行，故「正式 RC=0 且顶层 RUN 计数 == 20×`$EXPECT_RUNS`」在 `$EVD/count20.log` 中恒为 0，判据不可执行（fail-closed）。证据：L753 命令与判据同格并存，`-v` 仅出现在单轮判据中。修法：正式命令补 `-v`，并写明计数方式（如 `grep -Ec '^=== RUN   Test' "$EVD/count20.log"` == 20×`$EXPECT_RUNS`）。
- **[P2-3] L754（§6.5 G4-07）— `source g4-07.sh` 引用的脚本文件在任务书中无生成/落盘命令** — 结论：全文 `g4-07.sh` 仅命中 L754；§5.7（L569-589）只给出脚本体，未规定将其保存为 `g4-07.sh` 及所在目录，且 `bash -c 'source g4-07.sh'` 按相对路径解析。按字面执行会因文件不存在而 RC≠0（fail-closed）。证据：`grep -n 'g4-07.sh' R0.9` 仅 L754。修法：在 §5.7 或 L754 明写「将 §5.7 块保存为 `$EVD/g4-07.sh` 并按绝对路径 `source "$EVD/g4-07.sh"`」，或改为内联执行。
- **[P2-4] L735-736（§6.5 公共前置，历轮 P2 遗留未修）— 3.5.39 的 `BASE` 无机械读取命令，前置硬编码 3.5.38 五变量且无 `test -n` 防护** — 结论：L735 注释「BASE 从 g1/PLAN-FREEZE-R0.9.txt 读取」未给取值命令；L736 仍写死 `VER=3.5.38 OLDVER=3.5.37 BASE=v3.5.37 IMAGE_TAG=mirror-lens:3.5.38-cand EVD=docs/evidence/3.5.38/g4`，无 `test -n`/版本一致性断言。照抄跑 3.5.39 会在 G4-08 因版本常量不匹配而失败（可发现的误配，非假绿），与 `r0.8-b.md` P2-5 同源。修法：补 `BASE=$(awk '/^base_commit=/{print $2}' g1/PLAN-FREEZE-R0.9.txt)` 与 `test -n "$BASE" && test "$VER" = "$(basename "$(dirname "$EVD")")" || exit 1`。

---

## 三、已核实 / NOT_VERIFIED

**已核实**：R0.9 身份（commit `48e885a`、sha256 `8307d993…b52f5`、996 行）；第六轮 6 条 finding 在 R0.9 的精确落点与关闭状态（5 已关闭、1 部分关闭）；§6.2 条目数 11 与 L602「十一项」一致；§5 具名矩阵抽取计数（T38 24 行、T39 27 行，合计 51，与 §0.5 L89/L90、§5.7 L567/L577 一致）；L738 `export GO GOFMT`；L670 版本锚点 R0.8 与报告路径；L754 父壳 pipefail + `PIPESTATUS[0]` 写法；L715-716 的 54 管道断言与 L730/L753 的 28/55 精确 RUN 判据；`scripts/check-version.sh` 确有 `--ref-type` 参数解析（L17），`--ref-type branch` 为只读常量模式（L6）；全文 `g4-07.sh` 仅 L754 命中；`r0.8-a.md`/`r0.8-b.md` 第六轮计数与去重结论（1 P1 + 5 P2、2 P1 + 3 P2）。

**NOT_VERIFIED**：§5.7/G4-06/G4-07 在真实 3.5.38/3.5.39 候选树上的端到端实跑（51 个新增具名测试尚未实现，`go test -list` 以 §5 矩阵为准）；G0 单轮 `ELAPSED` 与 `T = ceil5(20×ELAPSED+600)` 不等式；`bash -c` 包装下 `source g4-07.sh` 的真实退出码传播（按 bash 管道子壳语义判读，未实跑该行）；`/opt/data/tools/go/bin` 工具链实机存在性与 `go1.27.3` 回读；`scripts/check-version.sh --ref-type branch` 在本机实跑；R0.8→R0.9 逐字节 diff（仅按节抽查，未做全量 diff）；远端引用、生产容器/DB/配置（只读范围外）；本轮另一位复审人报告（按约束未读取）。
