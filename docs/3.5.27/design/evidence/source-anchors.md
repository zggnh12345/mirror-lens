# G0 问题 → 证据锚点索引（G1-0 产出）

- 性质：把 21 项 G0 问题映射到已有报告、代码文件、函数或行号锚点；**只引用 G0 已核实的证据，不重新裁定结论**。
- 结论与分类以 `docs/evidence/3.5.27/g0/VERIFY-MATRIX.md` 为准；本表不修改任何结论，也不新增 G0 未记录的事实。
- 冻结基线：code `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`。

## P0

| ID | 报告 | 代码锚点（现状事实） | G0 结论 |
| --- | --- | --- | --- |
| A-F01 | `a-p0.md`；G0-REPORT | `internal/store/schema/canonical.sql:59` `UNIQUE(base_url)`；`internal/store/store.go:446-456` `ByURL`、`:458-537` `AddSource`（`:523` INSERT、`:531-536` ErrExists）；`internal/api/api.go:683-713` `normalizeURL`；调用者 `api.go:658-668`、`discover.go:69`、`seed.go:68-87` | 成立（设计缺口+迁移风险） |
| A-F02 | `a-p0.md`（逐表+SQLite 实测） | `canonical.sql` 9 张 `ON DELETE CASCADE` 表（含 `source_realm_policy:64`、`checks:173`、`source_health:258`）；`store.go:1245-1254` `sourceDeleteSQL`（8 条显式删）；`store.go:198` `_pragma=foreign_keys(1)` | 成立（设计缺口+迁移风险） |
| A-F03 | `a-p0.md`（完整调用链） | `internal/store/host.go:201-258` `ChangeEndpoint`，`UPDATE sources SET base_url=?`（`:235`），删除 realm policy / checks、重置 host caps（`:239/251`） | 成立（设计缺口） |

## P1

| ID | 报告 | 代码锚点（现状事实） | G0 结论 |
| --- | --- | --- | --- |
| A-F04 | `a-rest.md`（逐行对照 §9.3.1） | `cmd/db-migrate/main.go`：旧库只读 `:187`、staging `:229-241`、`foreign_keys=OFF` `:243`、`EnsureFresh` `:247` 独立事务、`ATTACH` `:251`、`copyAll` `:1060-1106`、回填 `:1134/:1232`、`publishNoClobber` `:331/:546-568`；对照任务书 §9.3.1（行 1836-1914） | 成立（设计缺口，非生产 Bug） |
| A-F05 | `a-rest.md` + sqlite 实测 | `grep -R 'legacy_alter_table'` 生产代码与测试无匹配；`main.go` 仅两处 `PRAGMA foreign_keys`（`:243` OFF、`:299` ON）；sqlite 实测两库对照 | 部分成立（设计待冻结） |
| A-F06 | `a-rest.md` | `store.go:990/1083` archived 清理触发级联 | 成立（设计缺口，候选风险） |
| B-01 | `b.md` + `probe-rerun.log` | `internal/runner/runner.go:610-634` `consensus`（分母 `len(items)`，空票只 continue）；`:375-385` `Engine.Run` 预筛；`coord.go:289-293` `epochSnapshot`；`round_lifecycle.go:18-38` `candidates`；证据强度限定为函数组合探针 + 静态调用点，非端到端 | 部分成立（设计缺口） |
| B-02 | `b.md` + overlay 探针 | `internal/runner/round_lifecycle.go:45-66` `roundRegister`，覆盖写点 `:59` `rd.members[id]=...`；探针 first→second 覆盖 PASS | 成立（设计缺口） |
| B-03 | `b.md` + overlay 探针 | `internal/runner/coord.go:247-284` `commitIfRoundValid`，无一次性提交位；探针双提交 `fn calls=2` | 成立（设计缺口） |
| B-04 | `b.md` | 单层 source generation + policy generation；`coord.go:289-293` `epochSnapshot` | 成立（设计缺口） |

## P2

| ID | 报告 | 代码锚点（现状事实） | G0 结论 |
| --- | --- | --- | --- |
| A-F07 | `a-rest.md` | `sources` 26 列，其中 13 列网络/探测态；字段归属待冻结 | 部分成立（设计待冻结） |
| A-F08 | `a-rest.md` | `internal/endpoint.Endpoint` 值对象，无 DB ID | 成立（设计待冻结） |
| B-05 | `b.md` | `source_health` / `source_health_scope` / `source_health_archive` / `breaker_state` 结构（source 维度） | 成立（设计缺口，反向写回风险） |
| B-06 | `b.md` | 三层并发配额不存在 | 成立（设计缺口） |
| B-07 | `b.md` | `AddSourceHost` 放弃 Round guard | 部分成立（设计缺口） |
| B-08 | `b.md` | 取消/释放回收不完整 | 部分成立（设计缺口） |
| B-09 | `b.md` | 关键竞态测试缺口 | 成立（测试缺口） |
| C-F01 | `c.md` | `internal/store/store.go:34` `Source.Origin` 取值域注释；`:458-461` `AddSource` 仅判空、`:523` 落库；`:242-247` `scanSource` 读回无校验；`canonical.sql:37` 无 CHECK；`api.go:658-664` 固定写 manual | 成立（设计缺口+测试缺口） |
| C-F02 | `c.md` | `stream.go` X-ML-Source 停留最初源；`gateway` 测试全 ok | 部分成立（设计缺口+测试缺口） |
| C-F03 | `c.md` | `internal/gateway/stream.go:1165-1181` 合成 digest；`TestRegistryBlobRangeSynthesizesDigest` PASS | 成立（设计缺口，有意兼容） |
| C-F04 | `c.md` | `internal/api/web/index.html:1517` confirm；服务端无授权位 | 成立（设计缺口+测试缺口） |

## 补充证据

- AUTOINCREMENT 历史序列（R-09，纳入 DEC-008）：`cmd/db-migrate/main.go:1470-1509` `rebuildSequences`（`DELETE FROM sqlite_sequence` 后按 `max(id)` 重建）；`canonical.sql:117-125` `trusted_mapping_audit`（AUTOINCREMENT + source_id + 无 FK）；`sourceDeleteSQL` 不删审计表。见 `a-rest.md` 与 G0 审阅修正记录。
- 测试日志：`test-run3.log`（7 核心包全绿）；overlay 探针：`g0_overlay.json` / `g0_overlay_container.json` / `g0_probe_test.go` / `probe-rerun.log`。

## 边界声明

本索引只指向 G0 已有证据，不重新裁定任何 G0 结论，也不裁定任何 G1 OPEN 决策。
