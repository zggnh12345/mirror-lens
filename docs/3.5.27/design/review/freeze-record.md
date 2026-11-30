# 3.5.27 G1 决策批准冻结留痕（freeze-record）

- 性质：计划书 §4.3 规定的 APPROVED 决策留痕。**不是设计冻结宣告**，也不代表 G1-5 门禁通过。
- 生成时间：2026-11-30（CST）。
- 授权来源：项目所有者消息「选择 (a)：授权新建 docs/3.5.27/design/review/freeze-record.md……为 DEC-001、002、008、009 分别记录 DEC ID、方案版本、批准依据和绑定设计 SHA」。
- 冻结三 SHA：任务书 commit `1f72046f272b85e3551765f6a9647d6756d9ab18` / 任务书 blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`。
- 当前分支 HEAD：`94f18157a8ebeb72af5591d75cfc01a3f181fce3`（此值仅为分支时点，不作绑定 SHA 使用）。

## 绑定口径（SHA 纪律）

- 下列 SHA 均为当前分支实际文件的 git blob SHA（`git hash-object <path>`），**不是提交 SHA**。
- 绑定分两个维度，不可混同：
  - **批准依据载体**：承载批准结论与方案版本的正式记录，即 `decision-register.md` 第 5 节；四项共用该载体 blob。
  - **设计文档绑定**：承载该方案内容的设计文件 blob。仅当设计文件已把该方案写为定案时，才算完整绑定；若设计文件仍为 PROPOSED/A-B 并列、未同步定案标注，则如实记"内容载体已定位、定案标注待同步"，不视为完整冻结留痕。

实测 blob（当前分支）：

| 文件 | Blob SHA |
| --- | --- |
| `docs/3.5.27/design/decision-register.md`（批准依据载体，第 5 节） | `3ab38384f743d59f2f9449ccfe94d9add8170096` |
| `docs/3.5.27/design/D1-node-endpoint-model.md` | `750e1d1178324101e31f55c60d37bc25f5485873` |
| `docs/3.5.27/design/D2-database-schema-migration.md` | `64c0a8ceb231d06084a676f376893ac4ddb4b349` |
| `docs/3.5.27/design/D3-lifecycle-state-machine.md` | `1d172ab57304e1fac1223d3c2aeecd73b8b437da` |
| `docs/3.5.27/design/G1-EXECUTION-PLAN.md`（§5.3 NC-001 精确等式） | `1610056e46ab69b22054ff3f4a29f6dff0b4c801` |

> 注：`decision-register.md` 在写入本留痕文件后 blob 仍是 `3ab38384…`（本留痕为独立新文件，未回改登记表），若后续登记表再变更须重新取 SHA。

## 1. DEC-001 — APPROVED

- **方案版本**：A —— 保留 `sources.id` 为 Logical Node，新增 `source_endpoints` Endpoint 实体及独立 ID；不采用 B。
- **批准依据**：项目所有者明确批准「DEC-001 批准 A / 选择 A」；载体 `decision-register.md` §5 DEC-001 条（blob `3ab38384…`）。
- **绑定设计 SHA**：`D1-node-endpoint-model.md` blob `750e1d1178324101e31f55c60d37bc25f5485873`。
- **留痕完整性**：**完整**——D1 文首、§11、文末及"不解决什么"小节均已同步 DEC-001=A 为定案（APPROVED），全文无与已批准结论冲突的状态断言；绑定 SHA 为修订后实际文件 blob（旧值 `325f3af3…` 已失效）。

## 2. DEC-002 — APPROVED

- **方案版本**：以 DEC-001=A 为前提的四角色拆分——投票=Logical Node(`sources.id`)；槽位=Node 主槽 + Endpoint 网络尝试子槽；可信映射=`(node_id,host)`；健康=Endpoint 历史 + Node 聚合投影；旧 ID 别名仅追溯/旧 API 兼容，不形成双写双读权威身份。
- **批准依据**：项目所有者明确批准「DEC-002 批准 A 对应的四角色拆分」；载体 `decision-register.md` §5 DEC-002 条（blob `3ab38384…`）。
- **绑定设计 SHA**：`D1-node-endpoint-model.md` blob `750e1d1178324101e31f55c60d37bc25f5485873`（四角色在 §3.2/§11）。
- **留痕完整性**：**完整**——D1 §11 DEC-002 已标 APPROVED（以 DEC-001=A 为前提的四角色拆分），文首/文末一致；绑定 SHA 为修订后实际文件 blob。

## 3. DEC-008 — APPROVED

- **方案版本**：NC-001 精确等式 `seq_new = max(seq_old, max(id)_new)`；边界：空表 `max(id)_new=0`、无 `sqlite_sequence` 记录 `seq_old=0`、禁 NULL、覆盖全部 AUTOINCREMENT 表、单事务逐表读回验证；不采用 `>=`。
- **批准依据**：项目所有者明确批准「DEC-008 批准既定精确等式 / 选择 NC-001 已确定的精确等式」；载体 `decision-register.md` §5 DEC-008 条（blob `3ab38384…`）。该公式原先已由 NC-001（授权 A）确定，计划书 §5.3（blob `1610056e…`）与 D2 均已承载。
- **绑定设计 SHA**：`D2-database-schema-migration.md` blob `64c0a8ceb231d06084a676f376893ac4ddb4b349`；辅助锚点 `G1-EXECUTION-PLAN.md` blob `1610056e46ab69b22054ff3f4a29f6dff0b4c801`（§5.3）。
- **留痕完整性**：**完整**——D2 已把精确等式写成确定规则（非 A/B 并列 PROPOSED），计划书 §5.3 与 NC-001 CLOSED 一致。

## 4. DEC-009 — APPROVED

- **方案版本**：tombstone + 新 Endpoint 身份——地址变化=退役旧 Endpoint（保留身份/历史）+新建全新 Endpoint ID；新 Endpoint 不继承健康/探测/`.part`；退役不触发 Node 或其它 Endpoint 级联；物理删除与逻辑退役分开定义。
- **批准依据**：项目所有者明确批准「DEC-009 批准 tombstone + 新 Endpoint 身份」；载体 `decision-register.md` §5 DEC-009 条（blob `3ab38384…`）。
- **绑定设计 SHA**：`D3-lifecycle-state-machine.md` blob `1d172ab57304e1fac1223d3c2aeecd73b8b437da`（退役/新身份在 §11）。
- **留痕完整性**：**完整**——D3 文首、方案边界、§11、文末均已同步 DEC-009 tombstone + 新 Endpoint 身份为定案（APPROVED），全文无冲突断言；绑定 SHA 为修订后实际文件 blob（旧值 `ea904f8f…` 已失效）。

## 5. 非批准项说明

- **DEC-003**：保持 `OPEN`，处理意见"暂缓"。三项未决（健康/熔断四表 Endpoint 主键与唯一约束、`registry_host_recovery` 的 Node×Host 归属、`source_id_aliases` 唯一性/引用/生命周期）见 `decision-register.md` §5；原列"多旧 Source 合并冲突字段规则"属 B 方案场景，DEC-001 已批准 A，已从当前未决事项中排除。**未列为批准决策**，无批准留痕，不得通过其它 DEC 绕过。
- **DEC-004/005/006/007/010/011**：保持 `OPEN`，本留痕不涉及。

## 6. 边界声明

- 创建本留痕文件的操作仅新增 `docs/3.5.27/design/review/freeze-record.md`；该操作本身未修改 D1/D2/D3、计划书、`decision-register.md` 或任何设计方案/生产代码。同一累计未提交工作树中的 D1/D3 状态同步与 `decision-register.md` 修订属于另行授权的文档操作，不在本留痕文件创建操作范围内。
- 四项均已在 `decision-register.md` 登记为 APPROVED；DEC-001/002/008/009 的设计文档绑定均已完成，并在本文件第 1–4 节逐项记录批准依据、方案版本及实际 Blob SHA。DEC-001/002 绑定 D1，DEC-008 绑定 D2 并以计划书 §5.3 为辅助锚点，DEC-009 绑定 D3。本留痕不改变任何 DEC 状态，不代表 G1-5 门禁通过，也不构成 G2 授权。
- DEC 尚未全部 APPROVED（APPROVED=4、OPEN=7），G1-5 保持 BLOCKED，未获 G1 PASS；本留痕不构成 G2 授权。
- 未提交、未推送（除另行授权）。
