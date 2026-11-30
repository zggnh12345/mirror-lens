# G0 证据索引

## 冻结基线
- `g0/../FREEZE-RECORD.md`：冻结记录（R2.3-18、三 SHA、仅固定审查输入）
- `g0/../TASK-REGISTRY.md`：三线任务登记（§21.6）
- `g0/../taskbook-frozen.md`：冻结任务书只读快照（blob 317d566b）

## G0 核验清单与报告
- `g0/VERIFY-CHECKLIST.md`：21 项统一核验清单（P0×3/P1×7/P2×11）
- `g0/VERIFY-MATRIX.md`：问题核验矩阵（逐项锚点/结论/分类/证据 + 统计）
- `g0/G0-REPORT.md`：完整 G0 取证报告 + 验收结论
- `g0/OPEN-ITEMS.md`：未决事项清单（G1 决策/测试缺口/迁移前置/证据不足）

## 四份分线取证报告
- `g0/a-p0.md`：A 线 3 个 P0 深挖（24KB，含逐表 CASCADE、完整调用链、8 条补充风险）
- `g0/a-rest.md`：A 线 F04-F08 + 迁移深挖（34KB，含 12 条风险 R-01~R-12）
- `g0/b.md`：B 线 9 项（29KB，含真实执行结果总表 + 6 条补充风险）
- `g0/c.md`：C 线 4 项 + 补充（27KB，含 6 条正向核验 + 汇总表）

## 原始测试证据
- `g0/test-run.log`：第一次测试（路径错误，setup failed，保留作失败记录）
- `g0/test-run2.log`：第二次（go 1.24 版本不足，TEST_RC=1，保留）
- `g0/test-run3.log`：**最终有效** — go1.27.4，7 包全 ok，TEST_RC=0
- `g0/g0_probe_test.go` / `g0/g0_overlay.json`：B 线 overlay 探针（虚拟注入，不落 worktree）
- `g0/g0_overlay_container.json`：主控重跑用容器路径版 overlay
- `g0/probe-rerun.log`：主控独立重跑探针，RC=0，4 探针全 PASS

## 前序输入（三线报告，已在 GitHub 证据分支）
- `docs/evidence/3.5.27/review/line-A-report.md`、`line-B-report.md`、`line-C-report.md`、`TRI-LINE-ACCEPTANCE.md`
