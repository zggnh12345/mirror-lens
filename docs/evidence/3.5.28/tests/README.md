# tests/ — 具名测试清单与运行日志（§13.1）

- 规范清单：`../g2/test-manifest-3.5.28.txt`（202 条数据，代码基线 `22c22050…`）
- 全仓测试/竞态日志：`../g4-full/g4-full-complete.log`（`TEST_RC=0`、`RACE_RC=0`）
- G3/G4 具名日志：`../g3/logs/`
- 真机接口步骤日志：`../real-environment/backend-logs/`

要求：清单与日志必须绑定同一 FINAL_CODE_SHA；增删测试须同步清单并记录差异。
