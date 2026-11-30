# G0 问题核验矩阵（21 项）

冻结基线：commit `1f72046f272b85e3551765f6a9647d6756d9ab18` / blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / code `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`

| ID | 级别 | 原始来源 | 核心锚点 | 结论 | 分类 | 验证证据 |
| --- | --- | --- | --- | --- | --- | --- |
| A-F01 | P0 | 三线A | canonical.sql:59 UNIQUE(base_url)；store.go:447/523/536 | 成立 | 设计缺口+迁移风险 | a-p0.md；grep+代码 |
| A-F02 | P0 | 三线A | canonical.sql 9×CASCADE；store.go:1245-1253 | 成立 | 设计缺口(迁移风险) | a-p0.md 逐表+实测 |
| A-F03 | P0 | 三线A | host.go:201/235/239/251 | 成立 | 设计缺口 | a-p0.md 完整调用链 |
| A-F04 | P1 | 三线A | cmd/db-migrate staging+ATTACH+publishNoClobber | 成立 | 设计缺口(非生产Bug) | a-rest.md 逐行对照 §9.3.1 |
| A-F05 | P1 | 三线A | 无 legacy_alter_table 处理 | 部分成立 | 设计待冻结 | a-rest.md + sqlite 实测 |
| A-F06 | P1 | 三线A | store.go:990/1083 archived 清理 | 成立 | 设计缺口(候选风险) | a-rest.md |
| A-F07 | P2 | 三线A | sources 26列，13列网络/探测态 | 部分成立 | 设计待冻结 | a-rest.md |
| A-F08 | P2 | 三线A | internal/endpoint.Endpoint 值对象无 DB ID | 成立 | 设计待冻结 | a-rest.md |
| B-01 | P1 | 三线B | runner.go:610-634 consensus len(items)；预筛缩小分母 | 部分成立 | 设计缺口 | b.md + overlay 探针重跑 PASS |
| B-02 | P1 | 三线B | round_lifecycle.go:59 覆盖写 | 成立 | 设计缺口 | b.md + overlay 探针(first→second 覆盖) |
| B-03 | P1 | 三线B | coord.go:247-284 无一次性提交位 | 成立 | 设计缺口 | b.md + overlay 探针(双提交 fn calls=2) |
| B-04 | P1 | 三线B | 单层 source gen + policy_gen | 成立 | 设计缺口 | b.md |
| B-05 | P2 | 三线B | source_health/breaker 结构 | 成立 | 设计缺口(反向写回风险) | b.md |
| B-06 | P2 | 三线B | 三层并发配额不存在 | 成立 | 设计缺口 | b.md |
| B-07 | P2 | 三线B | AddSourceHost 放弃 Round guard | 部分成立 | 设计缺口 | b.md |
| B-08 | P2 | 三线B | 取消/释放回收不完整 | 部分成立 | 设计缺口 | b.md |
| B-09 | P2 | 三线B | 关键竞态测试缺口 | 成立 | 测试缺口 | b.md |
| C-F01 | P2 | 三线C | store.go:458-461/523 origin 无枚举校验 | 成立 | 设计缺口+测试缺口 | c.md；api/store 全 ok |
| C-F02 | P2 | 三线C | stream.go X-ML-Source 停留最初源 | 部分成立 | 设计缺口+测试缺口 | c.md；gateway 全 ok |
| C-F03 | P2 | 三线C | stream.go:1165-1181 合成 digest | 成立 | 设计缺口(有意兼容) | c.md；TestRegistryBlobRangeSynthesizesDigest PASS |
| C-F04 | P2 | 三线C | index.html:1517 confirm；服务端无授权位 | 成立 | 设计缺口+测试缺口 | c.md |

## 统计

- 原始问题总数：21（P0×3 / P1×7 / P2×11）
- 成立：15
- 部分成立：6
- 不成立：0
- 证据不足：0

## 分类汇总

- 设计缺口：绝大多数（A-F01~04/06、B-01~08、C-F01~04），均为"目标模型 vs 现有代码"差异，非 3.5.26 生产 bug
- 设计待冻结：A-F05、A-F07、A-F08（属 G1 待裁定项）
- 测试缺口：B-09、C-F01/C-F02/C-F04 的断言缺失
- 迁移风险：A-F01（唯一约束改动触发表重建与冲突中止）、A-F02（9 张 CASCADE 在方案 B 删旧行时的级联）
