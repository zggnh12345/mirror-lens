# G7 baseline（3.5.27）

> 本文为 G0 基线取证时点（2026-12-02）快照，属历史记录；最终发布提交为 `0f5aad11cda67123a65c9308903eb5fce09ea913`，当前发布状态见 `release-readiness-audit.md`。

- 证据编号：G7-BASELINE-20261202
- 来源：`/opt/data/cache/scratch/3.5.27-impl` 工作树；任务书与设计冻结副本
- 生成时间：2026-12-02T10:42:45Z
- 复核人：主控（Hermes）

## 原始命令与输出

```text
$ git rev-parse HEAD
af2ae527460a45306696486659c07fb5ee2c486e

$ git merge-base HEAD 7a3985cae60f6a3ff9374d0ddcc32224c007e88a
7a3985cae60f6a3ff9374d0ddcc32224c007e88a

$ git branch --show-current
feat/3.5.27-impl

$ git log --oneline -3
af2ae52 test(3.5.27): add real process-kill recovery test for in-place migration (T119)
1b2ba6c test(3.5.27): add G6 round lifecycle benchmark and finalize performance report
00358a2 fix(3.5.27): keep IPv6 brackets in canonical Realm and match legacy values (G5)
```

退出码：0。

## 关键基线

- 代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- G0 时点实现 HEAD：`af2ae527460a45306696486659c07fb5ee2c486e`（历史；最终发布提交 `0f5aad11cda67123a65c9308903eb5fce09ea913`）
- 分支：`feat/3.5.27-impl`（不推 main）
- CanonicalSchemaHash：`75687cb9ab847d2303df59e373a5c6bdd3a27cf726ea71b5b7936b6494a47814`
  - 来源：`internal/store/schema/schema.go:25`
- 任务书 commit：`9f54e9a1d2b88a4d34df1cc53221d93c9b9014d0`；blob `a13ff547bfed53b19675ee8faa952fef51e248b0`
- 设计冻结：`docs/3.5.27-design-freeze.md`

## 结论

基线明确、可复算；实现提交均在 `feat/3.5.27-impl`，未改动 main、生产 Schema 或生产数据库。G8 的“工作树干净”需在提交 G7 文档后复核。
