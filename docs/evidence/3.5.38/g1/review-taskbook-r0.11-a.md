VERDICT=PASS

# 第九轮终审报告（线 A）— 任务书 R0.11

- 审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md`
- 仓库/分支：`/opt/data/repos/mirror-lens`，`release/3.5.38`
- 实测身份：`HEAD = 20912e40001ac5be0c11b6e6f02ef597fdb0d899`（commit 20912e4）
- 任务书 SHA-256 实测：`9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee`（与送审声明一致）
- 工作树：`git status --porcelain -- . ':(exclude)docs/evidence'` 空
- 依据：`wish-driven-delivery` SKILL.md + `references/taskbook-freeze-checklist.md`
- 只读审核：未改代码/任务书/commit；未读取本轮另一复审人报告

## 计数

- P0 = 0
- P1 = 0
- P2 = 2（均为新增、非阻断）
- 上一轮（第八轮）P2 四条：**全部已关闭**

## 上一轮 P2 逐条判定

1. [P2·已关闭] §6.2 L670 — 轮次指针已改为「上一轮双审（R0.10）」，不再指向 R0.8。证据：L670 原文「逐条对应上一轮双审（R0.10）的 P0/P1/P2 finding」；diff 显示该行由 R0.10 的「（R0.8）」改为「（R0.10）」，且全文无其它写死旧轮次的残留（L3/L5/L73/L602/L670/L975 的 R0.11/R0.12 指针均自洽）。
2. [P2·已关闭] §6.5 公共前置 L736、L745 — `export` 已补 `EXPECT_RUNS=28`（L736），并新增 `cp` 语句 `[ -f "$G1D/count20.cmd.txt" ] && cp "$G1D/count20.cmd.txt" "$EVD/" || true`（L745），与 §6.5 载入约定（L712）及 G4-06 `source "$EVD/count20.cmd.txt"`（L755）闭环。3.5.39 按参数表改 `EXPECT_RUNS=55`（L730）即可。
3. [P2·已关闭] G4-06 L755 — 顶层 `=== RUN` 计数已给出过滤命令 `grep -cE '^=== RUN   Test[^/]+$'`，候选单轮（== `$EXPECT_RUNS` 28/55）与正式 `-count=20`（== 20×`$EXPECT_RUNS`）两处均已写入，`[^/]+$` 排除 `TestFoo/sub` 子测试，超计风险关闭。
4. [P2·已关闭] G4-04 L753 — `-json` 逐例计数已补命令：顶层通过数 `grep '"Action":"pass"' "$EVD/test.log" | grep -cE '"Test":"[^/\"]+"'`（`[^/"]+` 排除子测试），`FAIL==0` 用 `grep -c '"Action":"fail"'` 为 0；机械判据可执行。

## 新发现（非阻断）

- [P2·新发现] §6.5 公共前置 L745 — 在 G4 阶段 `[ -f … ] && cp … || true` 对 `count20.cmd.txt` 缺失/复制失败静默放过（`|| true` 同时吞掉 `cp` 失败）。不影响放行结论（G4-06 的 `source "$EVD/count20.cmd.txt"` 会立刻失败，不会假绿），但会丢失早期诊断。修法（如需）：写成 `if [ -f "$G1D/count20.cmd.txt" ]; then cp "$G1D/count20.cmd.txt" "$EVD/" || exit 1; fi`，仅在 G1 生成前允许缺席。
- [P2·新发现] G4-04 L753 — 顶层通过数只给了计数命令，未给期望值/比对式（「逐包计数」亦为定性描述）；`FAIL==0` 已可机械判。修法（如需）：补「顶层 pass 计数 == `go test -list '^Test' ./... | grep -c '^Test'` 去重数」或登记为逐包明细写入 `test-summary.txt`。

## 其它核对（无新 P0/P1）

- 差异范围：`diff -u R0.10 R0.11` 仅含版本指针（R0.10→R0.11/R0.12）、§5.7 的 `TASK=`、§6.5 公共前置与 G4-04/G4-06 判据、§8.2 冻结记录路径、§11 状态行；无门槛放宽、无测试数/benchmark 数改动。
- 计数自洽：具名 24+27=51（L89/L567）、`NAMED_RE` 51+4=55 成员 / 54 个 `|`（L716/L719/L730）、benchmark 23/25（L91/L788-789）与 §6.7 一致。
- 冻结纪律：§0.1/§0.4/§6.2 均指向外置 `g1/PLAN-FREEZE-R0.11.txt`，正文不回填 SHA；`docs/evidence/3.5.38/g1/` 下尚无 `review-taskbook-r0.11-a.md`（本报告为新写入），符合流程。
- 结构门：G0–G8 固定编号齐全（L18/L599-609），G6 仍为性能对照（§6.7），未被借位。

## 已核实

- commit 20912e4、任务书 SHA-256 `9717c95a…5df2ee`、工作树干净（实测）。
- 第八轮四条 P2 的关闭位置与行号（L670、L736/L745、L753、L755）。
- R0.10→R0.11 差异范围与 §0.5/§5.7/§6.5/§6.7/§8 内部计数一致性。
- 未读取本轮另一复审人报告。

## NOT_VERIFIED

- 未实跑 §5.7 抽取命令与 §6.5 公共前置（需 G1 产物与候选树，本轮只读任务书；`n38==24 && n39==27` 仅按文本点数，未执行）。
- 未实跑 G4-04/G4-06 的 `grep` 命令于真实 `-json`/`-v` 日志（无候选树日志）；正则语义按 Go 测试输出格式静态判读。
- 任务书引用的代码行号（如 `registryprivate.go:324/752`、`scheduler.go:136-139/1401-1414`、`metrics.go:1124-1127` 等）属 G0 取证范围，本轮未回源。
