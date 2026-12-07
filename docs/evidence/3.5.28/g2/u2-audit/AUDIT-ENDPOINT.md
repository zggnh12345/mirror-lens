# G2-U2 Endpoint 六项只读审计（3.5.28）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支/HEAD：`feat/3.5.28-g2` / `dc42e63`（生产代码 `ca97e60`；`dc42e63` 仅为 C3 后文档基线）
- 审计范围：`EP-P1-03`、`EP-P1-04`、`EP-P1-05`、`EP-P1-07`、`EP-P1-09`、`EP-P2-05`
- 方式：只读代码/文档审查 + 单包定向测试 + 仓外副本探针（`/tmp/u2repo`），未修改仓库
- 权威契约：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md` §3.1–§3.5（另交叉 §3.6/§3.9）
- 决策依据：`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:24-30`（EP-002/003/006/007/008/009/010 均 `APPROVED`）
- 路径说明：任务书提到的 `docs/evidence/3.5.28/g2/g1-review/` 在仓库中不存在；G1 事后审查实际归档于 `docs/evidence/3.5.28/g2/g1-postreview/`（`REVIEW-G1-A/B/C.md`），本报告按实际路径引用。

## 0. 结论摘要

| ID | 判定 | 生产可达性 | 核心缺口 | Schema/迁移/权限 | 优先级 |
|---|---|---|---|---|---|
| EP-P1-03 | **部分修 / 仍存在（仅遗留方法）** | 生产已由 EP-P0-02 关闭；`ReplaceEndpoint()` 仍可被测试/内部调用 | 先插新行后退役旧行；同址重放也 UNIQUE 冲突 | 无 Schema；无权限变化 | P1（潜在高后果、低成本） |
| EP-P1-04 | **部分修 / 仍存在（仅遗留方法）** | 同上 | 逐旧 ID 向同一新 ID 复制同 Host Realm，主键冲突 | 无 Schema；Realm 归属语义不变 | P1（潜在高后果、低成本） |
| EP-P1-05 | **部分修** | 正式 7 入口均已 `BEGIN IMMEDIATE`；`SetStatusWhy`/归档/恢复仍普通事务 | AddSource 仍走独立 Realm 种子；归档/恢复写退役 Realm；`SetRepoHost` 普通事务（无生产调用） | 无 Schema；无权限变化 | P1（中频、中后果、中成本） |
| EP-P1-07 | **已修** | 生产 PATCH 已改为集合比较并 400 拒绝 | 无服务端缺口；仅 UI 仍调用旧 PATCH 改址 | 无 | P1（已闭环，补证据即可） |
| EP-P1-09 | **仍存在** | `POST /api/sources/{id}/endpoints`（UI 在用）与归档/恢复路径均命中 | AddEndpoint 零 Realm 初始化假象；Realm 生命周期多写退役行；零 caps 行为与 R0.26 冲突 | 无 Schema；Realm 授权语义变化已由 EP-002/006/009 批准 | **P1（最高）** |
| EP-P2-05 | **不成立（G0 误判）/ 已修** | 无生产调用，行为正确 | 比较器自 3.5.27 起即 preferred 优先；注释“升序”误导 | 无 | P2（判伪关闭） |

**关键更正**：`EP-P2-05` 的原始事实描述与代码不符；`NodeEndpoints()` 的比较器在当前基线及 `fe57833` 起均为 `return out[i].Preferred`，即 preferred=true 在前。定向测试与探针均证明 `SelectEndpoint()` 返回 preferred 行（见 §6）。

---

## 1. EP-P1-03：改址先插后退役致 UNIQUE 冲突

### 1.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:70`：“EP-P1-03 改址先插后退役致 UNIQUE 冲突”。
- `docs/evidence/3.5.28/endpoint-quota-audit.md:75`：“旧 PATCH 交换 | `host.go:255-277` | 先 INSERT 新 Origin，后退役旧行；新 Origin 仍被旧行占用 | `CONTRADICTION` | 直接 UNIQUE 冲突，整笔回滚（EP-P1-03）”。
- `docs/evidence/3.5.28/endpoint-transaction-audit.md:128`：“实际顺序：INSERT 新行（255）→ 复制 Realm（267）→ 退役旧行（273）… 地址交换/改到现有 Origin 必冲突”。
- 矩阵：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:27`，状态 `COVERED_BY_P0_POTENTIAL`。
- 验收：`docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:101` 仍列“EP-P1-03/04（导出旧方法潜在缺陷）”。

### 1.2 实际代码现状

- `internal/store/host.go:205` `ReplaceEndpoint()`；`beginImmediate` 于 `:212`。
- 只读 `status/base_url`（`:219-231`），**不读取全部未退役 Endpoint 集合**。
- 只收集 `enabled=1` 的旧 ID（`:232-248`），disabled 未退役行不退役。
- `:255-261` 先 `INSERT` 新 Endpoint；`:266-272` 逐旧 ID 复制 Realm；`:273-276` 才退役旧行。
- `:229-231` 的“同地址不变”仅比较 `origin == sources.base_url`，而 `origin` 已带默认端口（`:111`），`sources.base_url` 可能是不带端口的原始串。
- 生产调用链已关闭：`internal/api/api.go:984-1005` 对地址集合变更返回 `400 endpoint_change_requires_endpoints_api`；`internal/runner/manage.go:91-95` 的 `Engine.ChangeEndpoint` 仅剩测试调用。
- 定向探针（单 Endpoint、同一原始 URL）实测：
  `ReplaceEndpoint(same raw URL) error = 新建 Endpoint: constraint failed: UNIQUE constraint failed: source_endpoints.node_id, source_endpoints.origin (2067)`。
  这证明即使只有一个 Endpoint，同址重放也会因 `:443` 归一化差异走到“先插”而冲突。

### 1.3 判定

**部分修 / 仍存在（仅遗留方法）**。外部生产入口已由 EP-P0-02 关闭，矩阵 `COVERED_BY_P0_POTENTIAL` 对外部风险判断成立；但 `ReplaceEndpoint()` 根因未修，导出方法仍可被测试或未来内部调用触发，不能记 `CLOSED`。

### 1.4 与 R0.26 §3.1–§3.5 的差距

- §3.2 `:535-538` 明确 `ReplaceEndpoint()` 不得作为批量保存实现，且指出“新建 1 个并退役全部 enabled”会压缩集合；当前方法仍保留该语义。
- §3.6 `:726-741`（交叉）要求：旧 PATCH 不再改址；`ReplaceEndpoint()` 保留为 deprecated，但“对活跃 Endpoint 多于 1 的 Node 必须返回错误，不得静默压缩集合”，且必须具备 FakeIP 门禁；均未实现。
- §3.1 `:406-408` 要求退役端点 Realm 行保留、不得迁移/重绑；当前先插后退役在失败时整笔回滚，虽未迁移，但正常路径会把多旧行 Realm 复制进单新 ID，违反“不得复制到另一个既有 Endpoint”的精神（新 ID 是新建，但多源合并仍是压缩）。
- §3.4 配额：`ReplaceEndpoint` 无配额检查（`:255-258`），但当前只退役 enabled，disabled 未退役行可被保留，存在集合/配额偏差；R0.26 §3.4 要求未退役行计数。
- §3.5 FakeIP：`:205-298` 无 `CheckEndpointAdmission`，与 §3.5 `:684-693` 的“旧 PATCH 地址分支/所有写入路径”冲突（交叉 EP-P1-01）。

### 1.5 Schema / 迁移 / 权限 / 身份语义

- **无 Schema 变更**：沿用 `source_endpoints` 的 `UNIQUE(node_id, origin)`（`internal/store/schema/canonical.sql:81`）与 `source_realm_policy` 主键（`:96`）。
- **无迁移**。
- **无权限模型变化**；但若把该遗留方法重新接回生产，会改变“地址变更必须走批量接口”的授权边界，属于回退，不应发生。
- **身份语义**：Endpoint ID 仍新建、不复用；修复只改变退役/插入顺序与多活跃拒绝，不改变 ID 身份规则。

### 1.6 最小 diff 方案

文件：`internal/store/host.go`，函数 `ReplaceEndpoint`，预计 **+35/-15 行**。

1. `NormalizeEndpoint` 后增加 `CheckEndpointAdmission(origin)`（复用 `endpoints.go:168-182`），失败整笔拒绝。
2. 事务内一次性读取全部**未退役**行：
   `SELECT id,origin,enabled,preferred FROM source_endpoints WHERE node_id=? AND instr(origin,'#retired-')=0 ORDER BY id`。
3. 若 `len(rows) > 1`：返回新 sentinel（建议 `ErrEndpointReplaceMulti`，API 不暴露），**不写任何行**；满足 §3.6.3。
4. 若 `len(rows)==1 && rows[0].origin==origin`：直接 `COMMIT` 返回 `Changed=false`（同址幂等，修掉当前 raw base_url/端口差异）。
5. 先 `UPDATE` 退役全部旧行（当前最多 1 行；保留 `origin||'#retired-'||gen` 机制），再 `INSERT` 新行；删除 `:266-277` 的“先插后复制后退役”顺序。
6. Realm 复制只从**单一 preselected 来源**做一次 `INSERT ... SELECT ... WHERE endpoint_id=? ON CONFLICT(endpoint_id,host) DO NOTHING`；多活跃已在步骤 3 拒绝，故不会主键冲突。
7. `allow_plain_http` 保持现有按 scheme 赋值（§3.6.3 表：Replace=HTTP 1/HTTPS 0），不改。
8. `sources.base_url` 同步逻辑保留 `:286`。

### 1.7 具名测试（含需改旧测试）

新增（`internal/store/` 或 `internal/runner/`）：
- `TestEP_P1_03_ReplaceSameAddressIsIdempotent`：`base_url=https://same.example`（无端口），`ReplaceEndpoint(id,"https://same.example")` 必须成功且 `Changed=false`、Endpoint 数不变。**当前会 UNIQUE 失败**（探针已证）。
- `TestEP_P1_03_ReplaceRetiresBeforeInsert`：人为把 `sources.base_url` 改为过期值，使 `origin!=curBase` 且等于唯一活跃 Endpoint 的 origin；必须成功，旧行变墓碑，新行 ID 不同。
- `TestEP_P1_04_ReplaceRejectsMultipleActive`：1 enabled + 1 disabled 未退役；`ReplaceEndpoint` 必须返回多活跃错误，`source_endpoints` 与 `source_realm_policy` 行数、`base_url` 全部不变。
- `TestEP_P1_04_ReplaceSingleSourceCopiesRealmOnce`：单活跃、2 个 Host 策略；新 ID 恰有 2 行，无主键冲突。
- `TestEP_P1_03_ReplaceRejectsFakeIP`：`198.18.0.4`/`[fc00::1]` 必须拒绝（交叉 EP-P1-01）。

需改旧测试：
- `internal/runner/t3527_gap_b_test.go:748-780` `TestT3527_T113_AddressChangeCreatesNewEndpointNotReuse` 仍应通过（单活跃）；若该测试依赖“同址也 Changed=true”，需改为显式不同地址。
- `internal/runner/p0_1_*_test.go` 中所有 `Engine.ChangeEndpoint` 调用均为单活跃场景，预期不受影响；实现后跑 `internal/runner -run 'TestT3527_T113|TestP0_1|TestT40'` 复核。

### 1.8 优先级与并发/事务/隐私风险

- 频率：生产 **0**（入口已 400）；潜在调用频率低。后果：一旦接回，整笔事务失败或集合被压缩，后果高。修复成本：低（单函数，无 Schema）。综合：**潜在高后果/低成本，排在 P1-09 之后、可与 P1-04 合并一次提交**。
- 并发/事务：已在 `beginImmediate` 内；修复不新增事务层。多活跃检查必须在同一事务内读取，不能事务外预检。
- 隐私：Realm 复制会把旧 Endpoint 的认证 Realm 带到新 Endpoint；单源复制降低“错误 Realm 扩散”，但仍是同一 Node 内授权继承，无跨 Node 泄露。

---

## 2. EP-P1-04：多旧 Endpoint 同 Host Realm 复制主键冲突

### 2.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:70`：“EP-P1-04 多旧 Endpoint 同 Host Realm 复制主键冲突”。
- `docs/evidence/3.5.28/endpoint-quota-audit.md:85-86`：“对每个旧 ID 执行 `INSERT ... SELECT ... WHERE endpoint_id=?` 到同一 `newID`… 第二个旧行同 Host 即主键冲突（EP-P1-04）… 无 `ON CONFLICT`、无按 Host 去重、无 preselected 单一来源”。
- `docs/evidence/3.5.28/endpoint-transaction-audit.md:127`：“遍历旧 ID 复制，未固定‘当前 preferred=1 AND enabled=1’单一来源；零旧行时不 seed”。
- 矩阵：`G2-FINDINGS-MATRIX.md:28`；验收：`G2-ACCEPTANCE.md:101`。

### 2.2 实际代码现状

- `internal/store/host.go:266-272`：`for _, oid := range oldIDs` 逐行 `INSERT INTO source_realm_policy ... SELECT ... WHERE endpoint_id=?`，无 `ON CONFLICT`、无 Host 去重。
- `oldIDs` 来自 `:233` `WHERE node_id=? AND enabled=1`，多 Endpoint Node 通常每个 Endpoint 都有 docker.io/ghcr.io 两行，必然碰撞。
- 主键：`internal/store/schema/canonical.sql:96` `PRIMARY KEY(endpoint_id, host)`。
- 定向探针实测（2 个 active，各 2 个 Realm Host）：
  `ReplaceEndpoint(multi) error = 复制 Realm 策略: constraint failed: UNIQUE constraint failed: source_realm_policy.endpoint_id, source_realm_policy.host (1555)`；
  失败后 Endpoint 数仍为 2（事务回滚正确，但功能不可用）。

### 2.3 判定

**部分修 / 仍存在（仅遗留方法）**。与 EP-P1-03 同根因：生产入口已关闭，方法本身仍会在多 Endpoint Node 必失败。不能因 `COVERED_BY_P0_POTENTIAL` 记 `CLOSED`。

### 2.4 与 R0.26 §3.1–§3.5 的差距

- §3.1 `:412-415`：Realm 快照来源只允许当前 `preferred=1 AND enabled=1` 的 Endpoint；原行不移动/不删除/不共享。当前从每个 enabled 旧行复制，来源不唯一。
- §3.1 `:466`：继承保留源 `policy_gen`，但必须是“新 Endpoint ID 下的独立行”；当前多行复制到同一 `(newID,host)` 违反唯一性。
- §3.2 `:536` 明确点名“多个旧 Endpoint 同 Host 的 Realm 复制到同一新 ID 还可能主键冲突”，要求不得作为批量实现。
- §3.5：同样缺 FakeIP 门禁。

### 2.5 Schema / 迁移 / 权限 / 身份语义

- 无 Schema 变更；不改主键。
- 无迁移。
- 无权限模型变化；Realm 归属仍是同 Node 内的 Endpoint 级行。
- 身份语义：不改 Endpoint ID 规则；修复后新 Endpoint 的 Realm 来源唯一，符合 EP-002 的“快照”而非“合并”。

### 2.6 最小 diff 方案

与 EP-P1-03 同一函数、同一改动集，建议合并提交；EP-P1-04 的独立最小点是：

文件：`internal/store/host.go`，`ReplaceEndpoint`，预计 **+15/-8 行**（在 EP-P1-03 改动之上）：
1. 多活跃直接拒绝（避免多源复制）。
2. 单活跃时只复制该一个 `endpoint_id` 的策略；`ON CONFLICT(endpoint_id,host) DO NOTHING` 作为防御（理论上不会命中）。
3. 若来源非 `preferred=1 AND enabled=1`：按 EP-002 不继承，改走 `initializeEndpointRealms` 的默认策略路径或直接不 seed（遗留方法建议最小化：只复制 preferred；无 preferred 则不复制，不新增默认语义）。**不要**继续遍历所有旧行。
4. 退役旧行先行，确保 Realm 行仍在旧 ID 下保留（`RetireEndpoint` 只改 Endpoint 行，不删 Realm）。

### 2.7 具名测试

- `TestEP_P1_04_ReplaceMultiSharedHostRealm`：2 个 active、同 Host 策略，多活跃必须拒绝（当前是主键冲突失败；修复后是明确多活跃错误）。
- `TestEP_P1_04_ReplaceSinglePreferredRealmSnapshot`：单 active preferred 有 2 Host；新 ID 2 行，旧 ID 2 行保留，`policy_gen` 原值保留。
- `TestEP_P1_04_ReplaceNoPreferredDoesNotGuess`：单 active 但 preferred=0；不得从该行复制，按约定的遗留语义返回/不 seed（需在实现前冻结此语义）。
- 旧测试：`internal/runner/t3527_gap_b_test.go:755` 单 active 场景保持；新增多 active 反向用例。

### 2.8 优先级与风险

- 与 EP-P1-03 合并评级：生产 0 频率、高后果、低成本。并发/事务：同一 `beginImmediate`；多活跃判断必须在事务内。隐私：单源快照避免把多个 Endpoint 的 Realm 混合到新身份，降低凭据发往错误 Realm 的面。

---

## 3. EP-P1-05：正式写入未统一 BEGIN IMMEDIATE / ...Conn（PARTIAL）

### 3.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:70`：“EP-P1-05 正式写入未统一 `BEGIN IMMEDIATE`/`...Conn` 且 AddSource 独立实现”。
- `docs/evidence/3.5.28/endpoint-transaction-audit.md:193`：列明 `AddSource`、`AddEndpoint`、`RetireEndpoint`、`SetEndpointPreferred` 用普通 `db.Begin()`；`SetEndpointEnabled` 为单语句 autocommit；`AddSource` 保留独立 Endpoint INSERT、独立 `policySeedForSource()`，Realm 先于 Host caps；`SetRepoHost()`、`RestoreSource()/SetStatusWhy()` 也在普通 `Begin()` 中写 Realm 策略/gen。
- `docs/evidence/3.5.28/g2/g1-postreview/REVIEW-G1-C.md:53-55`：`store.go:539` 仍 `s.db.Begin()`；初始/附加 Endpoint 未调用 `CheckEndpointAdmission()`；并指出 `G2-LEDGER.md:25` 声称已修与代码矛盾。
- `REVIEW-G1-C.md:61-63`：批量 Realm 初始化缺口（交叉 EP-P1-09）。
- 矩阵：`G2-FINDINGS-MATRIX.md:29`，状态 `PARTIAL_PENDING_REVIEW`；台账：`G2-LEDGER.md:25`（batch 1）、`:34`（batch 7）。

### 3.2 实际代码现状（正式 7 入口）

| 入口 | 现状 | 代码 |
|---|---|---|
| `AddSource()` | `beginImmediate` + 同一 `*sql.Conn`；插入 sources→Endpoint→caps→读 caps hosts→seed→Realm；零 Endpoint 不写 policy_change | `internal/store/store.go:540`、`:551-606`、`:645-712` |
| `AddEndpoint()` | `beginImmediate` + 同一 conn | `internal/store/endpoints.go:206` |
| `RetireEndpoint()` | 同上 | `endpoints.go:290` |
| `SetEndpointPreferred()` | 同上；幂等已修（EP-007） | `endpoints.go:494`、`:514-519` |
| `SetEndpointEnabled()` | 同上；退役不可启用 | `endpoints.go:548`、`:564-579` |
| `BatchUpdateEndpoints()` | 同上；先退役后插入；显式 enabled/preferred | `internal/store/endpoint_batch.go:111`、`:224-250` |
| Endpoint 级 Realm PUT/PATCH/DELETE | 同上；只改目标行；副作用同事务 | `internal/store/endpoint_realm.go:67`、`:157` |

结论：**正式 7 入口的“统一 BEGIN IMMEDIATE + 同连接”已达标**，G1-C 的旧代码事实已被 `ce21441`/`7d90eda` 修复。

### 3.3 残留缺口（仍为 PARTIAL 的原因）

1. **AddSource 仍是独立 Realm 语义分支**：`store.go:697-706` 调 `policySeedForSource(x.BaseURL, ph, true)` + `setRealmPolicyConn`，未调用批量/新增共用的 `initializeEndpointRealms`（`endpoint_batch.go:369-457`）。R0.26 §3.1 `:477` 明确“AddSource() 也必须调用同一个 Realm 初始化 helper；现有 policySeedForSource() 不得作为新路径的独立语义分支保留”。
2. **AddSource 无最终“每个 caps Host 都有 Realm 行”校验**：`store.go:697-706` 对 `ok=false` 的 Host 静默跳过；R0.26 §3.3 `:575-583`、EP-006 要求逐 Host 解析并最终校验。
3. **归档/恢复路径仍是普通事务**：`Store.SetStatusWhy()` 用 `s.db.Begin()`（`store.go:994`），由 `Engine.RestoreSource`（`internal/runner/manage.go:143-149`）和归档（`:133`）生产调用；它写 `source_realm_policy.policy_gen`（`store.go:1014-1016`），但未过滤退役行。
4. **`SetRepoHost()` 仍普通事务**：`withSourceLive` → `s.db.Begin()`（`host.go:375-397`）；`host.go:143-146` 对全部 Endpoint（含退役）递增 `policy_gen`。当前全仓无生产调用（grep 仅测试/定义），属导出遗留方法。
5. **Node 级 `SetRealmPolicy()`/`DeleteRealmPolicy()` 仍普通事务**（`policy.go:353`、`:858`），且 `SetRealmPolicy` 会把 `source_host_caps.enabled=1`（`:388`，复活 disabled Host）。API 已在 `internal/api/policy.go:58-66` 统一 409 `legacy_policy_endpoint_required`，生产不可达；但导出方法未标 deprecated/未移除。
6. **批量/新增事务内的“一次计算、逐 Endpoint 写行”**：批量已满足（`endpoint_batch.go:369-457`）；AddSource 仍是“逐 Host 调 `policySeedForSource`”，未统一计算，但当前每个 Host 只算一次，未出现同一 Host 多种子（结构风险大于当前行为风险）。

### 3.4 判定

**部分修**。正式入口事务边界已闭环；残留集中在 AddSource 的 Realm 语义统一、归档/恢复的普通事务与退役行写入、以及不可达的 Node 级遗留方法。矩阵 `PARTIAL_PENDING_REVIEW` 准确。

### 3.5 与 R0.26 §3.1–§3.5 的差距

- §3.1 `:477`：AddSource 未共用 Realm 初始化 helper；`policySeedForSource` 仍为独立分支。
- §3.1 `:467`：所有策略验证、Endpoint 插入、Realm 写入同一 `BEGIN IMMEDIATE`——AddSource 已同事务，但语义未共用。
- §3.3 `:548-558`：正式 7 入口共用同一串行化边界——已达成；`:575-583` 的 AddSource 顺序与六表回滚——顺序已达成，最终校验仍缺。
- §3.3 `:643-653`：禁止普通 `db.Begin()` 代替 `BEGIN IMMEDIATE`——`SetStatusWhy`/`SetRepoHost`/Node 级 Realm 方法仍违反（其中后两者生产不可达）。
- §3.5 `:684-693`：所有 Endpoint 写入口 FakeIP 门禁——AddSource/AddEndpoint 已加；`ReplaceEndpoint` 未加（交叉 EP-P1-03）；Node 级遗留方法不写 Endpoint，不适用。

### 3.6 Schema / 迁移 / 权限 / 身份语义

- **无 Schema 变更、无迁移**。
- 无权限模型变化；事务边界属于并发正确性，不改变 API 授权。
- 身份语义不变（Endpoint ID/Origin 规则不动）。
- 若把 `SetStatusWhy` 改为 `BEGIN IMMEDIATE`，只改变锁获取时机；失败会显式返回，不会降级为普通事务（符合 §3.3 `:653`）。

### 3.7 最小 diff 方案

分两批，均无 Schema：

**A. 低风险过滤（可与 EP-P1-09 合并）**
- `internal/store/store.go:1014-1016`、`:1177-1178`、`:1274-1275`、`:772-773`；`internal/store/host.go:143-146`、`:663-665`；`internal/store/hostcaps.go:369-371`、`:615-617`：在 `endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=? ...)` 子查询加 `AND instr(origin,'#retired-')=0`（是否再加 `enabled=1` 按 G2-LEDGER batch 5 的“只写 enabled”口径；最小修先只排除退役，避免改变 disabled 行的现有行为）。
- `policy.go:863-864` `DeleteRealmPolicy` 同样加退役过滤；`policy.go:388` 删除 `enabled=1` 复活副作用或对 disabled Host 返回明确错误。
- 预计 **+9/-2 行**（8 处 `policy_gen` 子查询过滤 + 1 处 `DeleteRealmPolicy` 过滤 + 1 处 `SetRealmPolicy` 副作用）。

**B. 事务边界与共享 helper**
- `store.go:993-1046` `SetStatusWhy`：`s.db.Begin()` → `beginImmediate` + `*sql.Conn`；`recordPolicyChangeTx` → `recordPolicyChangeConn`；预计 **+12/-8 行**。
- `host.go:375-397` 新增 `withSourceLiveConn`（或把 `withSourceLive` 改为接受 `func(*sql.Conn)`），`SetRepoHost` 内 `*sql.Tx` 调用改 `upsertHostCapsConn`/`setRealmPolicyConn`/`recordPolicyChangeConn`；预计 **+25/-20 行**。
- `store.go:479-721` AddSource：收集初始+附加 Endpoint ID，调用 `initializeEndpointRealms`（增加 `allowUnknown bool` 参数以保留 EP-006 的 BaseURL 语义），删除 `:697-706` 的独立 seed 循环；预计 **+30/-15 行**。
- Node 级 `SetRealmPolicy`/`DeleteRealmPolicy`：最小处置是加 `// Deprecated:` + 静态守卫（禁止生产调用），不强行改造；若要求统一事务，再按 `beginImmediate` 改写（不属正式 7 入口，优先级低）。

### 3.8 具名测试（含需改旧测试）

- `TestEP_P1_05_AddSourceUsesSharedRealmInitializer`：构造未知 Host（`DefaultRealmsFor` 为空）的 AddSource，断言与 `initializeEndpointRealms` 相同的 `policy_initialization`/Realm 行；若保留 `allowUnknown=true`，断言 BaseURL Realm 仍为 primary。
- `TestEP_P1_05_AddSourceValidatesEveryCapsHost`：删除某 Host 的策略种子能力/制造 `ok=false`，AddSource 必须整笔回滚（不是静默跳过）。
- `TestEP_P1_09_ArchiveRestoreSkipsRetiredPolicyGen`：归档/恢复后退役 Endpoint 的 `policy_gen` 不变（当前探针证明会 +1）。
- `TestEP_P1_09_SetRepoHostSkipsRetiredPolicyGen`：同 Host 重入 `SetRepoHost`，退役行 gen 不变（当前探针证明会 +1）。
- `TestEP_P1_05_SetStatusWhyUsesBeginImmediate`：静态守卫（参照 `TestAddSourceUsesBeginImmediate`）或并发写探针；需改 `internal/store/add_source_endpoints_test.go:69-93`，把相同断言扩展到 `SetStatusWhy`/`SetRepoHost`。
- 旧测试：`TestAddSourceUsesBeginImmediate` 保留；`TestAddSourceRealmHostsFromCaps` 保留；`TestEP_BATCH_MissingCapsRollsBack` 见 §5 BLOCKED，暂不改。

### 3.9 优先级与风险

- 频率：AddSource 每次建源；归档/恢复中频；`SetRepoHost` 生产 0。后果：普通事务在多进程/多连接下可能 `SQLITE_BUSY` 失败；退役行 `policy_gen` 被改只是审计污染，不改变路由（读路径已过滤退役）。修复成本：中。
- 并发/事务：`MaxOpenConns(1)`（`store.go:223`）在当前单进程内掩盖了普通事务的隔离差异；R0.26 §3.3 `:651` 明确它不能作为隔离证明。`BEGIN IMMEDIATE` 失败必须显式返回，不得降级。
- 隐私：无直接泄露；Realm 行保留是审计需要，过滤退役写入避免历史被篡改。

---

## 4. EP-P1-07：旧 PATCH 仅与单个 base_url 比较

### 4.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:70`：“EP-P1-07 旧 PATCH 经 `normalizeURL`（去尾斜杠、地址校验，但未归一大小写）后仅与单个 `cur.BaseURL` 比较，未与未退役 Endpoint 集合比较”。
- `docs/evidence/3.5.28/endpoint-entry-inventory.md:169`：“未返回 `400 endpoint_change_requires_endpoints_api`”，证据 `api.go:980-991`；任务书 `:992-996`。
- 矩阵：`G2-FINDINGS-MATRIX.md:31`，状态 `COVERED_BY_P0_POTENTIAL`；验收：`G2-ACCEPTANCE.md:101`。

### 4.2 实际代码现状

- `internal/api/api.go:984-1005`：PATCH 的 `endpoint` 分支已改为：
  1. `parseEndpointAddress(scheme,address)` 规范化（`internal/api/strict_fields.go:91-101` → `endpoint.ParseOrigin`，域名小写、默认端口显式、IPv6 压缩）；
  2. `s.st.ActiveEndpointOrigins(id)` 读取**全部未退役** Endpoint 的 origin（`internal/store/endpoints.go:336-352`）；
  3. 精确匹配；命中则幂等继续，未命中返回 `400 endpoint_change_requires_endpoints_api`；
  4. 不调用 `Engine.ChangeEndpoint`/`ReplaceEndpoint`。
- `firstLegacyField` 仍拒绝 `base_url`/`repo_host`/`scheme`/`port` 旧字段（`api.go:952`），避免旁路。
- 测试：`internal/api/ep_p0_02_test.go:56-78`（多 Endpoint 改址 400、集合/base_url 不变）、`:81-104`（disabled 未退役地址幂等且不复活）、`:107-132`（退役地址不可复活）、`:135-151`（元数据/别名）。
- 定向测试：`go test ./internal/api -run TestEP_P0_02 -count=1` → `ok 0.918s`。

### 4.3 判定

**已修（服务端）**。原缺陷的两个要点均满足：与未退役集合比较、未命中返回 400、不重建 Endpoint。矩阵 `COVERED_BY_P0_POTENTIAL` 低估了完成度；应在独立复核后转 `CLOSED`。

### 4.4 与 R0.26 §3.1–§3.5 的差距

- §3.6 `:726-733`（交叉）：已按方案 A 关闭地址修改；§3.9 `:990-996`：已改为集合比较并 400。
- §3.1–§3.5 本身无额外差距；本项是 §3.6/§3.9 的实现。
- 残余：**UI 仍以 PATCH 提交地址** `internal/api/web/index.html:1718-1724`，服务端会返回 400；批量 `PUT /api/sources/{id}/endpoints` 在 UI 中未接线（全文件无 `method:'PUT'` 到该路径）。这是 EP-P0-02 的 UX 集成缺口，不是 EP-P1-07 服务端缺陷，但会让用户误以为“改址坏了”。建议另立 UI 工作项或归入 EP-P0-02 的验收尾项。

### 4.5 Schema / 迁移 / 权限 / 身份语义

- 无 Schema、无迁移、无权限变化。地址比较使用既有 `origin` 列。
- 身份语义：规范化后按 Origin 全等比较，保留 Endpoint ID 不复用规则；不改授权。

### 4.6 最小 diff 方案

服务端 **0 行**。若要把 400 分支做得更可诊断，可在 `api.go:1000-1004` 的 JSON 中补充当前 `active_origins`（不含敏感信息）——非必需，不建议扩大。

### 4.7 具名测试（含需改旧测试）

- 新增 `TestEP_P1_07_PatchAddressSetComparisonCasePort`：`address:"P02.EXAMPLE"`（大写）与 `address:"p02.example:443"` 均视为同址，返回 200 `endpoint_changed:false`，不新建 Endpoint。
- 新增 `TestEP_P1_07_PatchAddressTrailingDot`：`p02.example.` 归一后同址；当前 `ParseOrigin` 会去尾点，预期 200。
- 复用/重命名 `TestEP_P0_02_*` 四项作为关闭证据；无需改旧逻辑。
- 若 UI 改批量：新增 `TestEP_P1_07_UI...` 不适用（Go 测试不覆盖）。

### 4.8 优先级与风险

- 频率：高（UI 编辑源仍走它），但服务端行为已安全；后果：用户可见 400，非数据风险；成本：0（服务端）。并发/事务：无。隐私：拒绝覆盖 `base_url`，防止多 Endpoint 被单值压缩，安全正向。

---

## 5. EP-P1-09：Realm 生命周期未过滤退役 + 初始化成功假象

### 5.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:70`：“EP-P1-09 Realm 生命周期未过滤退役并存在初始化成功假象”。
- `docs/evidence/3.5.28/endpoint-quota-audit.md:98`：“无旧行可复制时 Realm 0 行，不调用 `policySeedForSource()` | `CONTRADICTION` | 首个 Endpoint 无可路由策略”。
- `endpoint-quota-audit.md:101`：“`setRealmPolicyTx` 0 行返回 nil；AddSource 仍写 `policy_change` | 初始化成功假象”。
- `docs/evidence/3.5.28/endpoint-transaction-audit.md:77`：“复制源子查询无旧行时 `INSERT...SELECT` 0 行；不调用 `policySeedForSource()`，事务仍提交”。
- `endpoint-transaction-audit.md:167-168`：“零 Endpoint 也产生成功副作用”“Delete 只删策略行 + 写事件；不重置 caps/health/recovery”。
- 矩阵：`G2-FINDINGS-MATRIX.md:33`，状态 `OPEN_G2`；台账：`G2-LEDGER.md:29/34` 声称 batch 4/5 相关但未列 EP-P1-09 关闭。

### 5.2 实际代码现状

**已修部分（读路径与批量初始化）**
- `Resolve()` 只读当前 `preferred` 的 enabled 未退役 Endpoint，缺策略即 `ErrPolicyMissing`，不回退其他行：`internal/store/policy.go:69-80`。
- `GetRealmPolicy()`/`ListRealmPolicies()`/`GetEndpointRealmPolicy()` 均过滤 enabled+非退役：`policy.go:326-330`、`:773-784`；`endpoint_realm.go:26-53`。
- `setRealmPolicyOn()` 只对 enabled 未退役 Endpoint 写行：`policy.go:437-480`。
- 批量 `initializeEndpointRealms()`：Host 集合来自 `source_host_caps`（含 disabled），只从当前 preferred 继承，缺策略走 `v2auth.DefaultRealmsFor`/MCR 特例，仍缺则 `ErrRealmPolicyMissing` 整笔回滚：`endpoint_batch.go:369-457`；`TestEP_BATCH_NewPreferredInheritsPolicy` 覆盖继承。
- Endpoint 级 Realm PUT/PATCH/DELETE 已拒绝退役/跨 Node，且副作用（caps/health/recovery/event）同事务：`endpoint_realm.go:77-187`、`:218-242`。

**仍存在部分（生产可达）**
1. **AddEndpoint 零 Endpoint 首建无 Realm，且仍返回成功**：
   `internal/store/endpoints.go:247-257` 的 `INSERT ... SELECT` 从“同 Node 任一 enabled 未退役行（`ORDER BY preferred DESC,id LIMIT 1`）”复制；没有旧行时 0 行，不调用默认策略 provider，事务照常 COMMIT（`:258-265`）。
   `AddEndpoint` 在 `n==0` 时把新行设为 `preferred=1`（`:236-239`），`POST /api/sources/{id}/endpoints` 由 UI“添加 Endpoint”直接使用（`internal/api/web/index.html:1324`）。
   定向探针：零 Endpoint Node 首建 `realm_rows=0`、`policy_change_events=0`，POST 返回成功。**这是 EP-P1-09 的核心未修项。**
2. **Realm 生命周期多处在写退役行**：
   - `internal/store/host.go:143-146` `SetRepoHost` 对 `node_id` 全部 Endpoint 递增 `policy_gen`（含退役）。
   - `internal/store/store.go:772-773` `UpdateSource` 启用/停用切换对全部 Endpoint 递增。
   - `internal/store/store.go:1014-1016` `SetStatusWhy` 归档/恢复对全部 Endpoint 递增。
   - `internal/store/store.go:1177-1178` `ArchiveStaleSourceTx`、`:1274-1275` `ArchiveStale` 对全部 Endpoint 递增。
   - `internal/store/host.go:663-665` `ResetHostCaps`、`internal/store/hostcaps.go:369-371`/`:615-617` 对全部 Endpoint 递增。
   这些读路径不会消费退役行，但违反 §3.1 `:406` “退役 Realm 行保留为历史/审计数据”，并让“退役后不再变更”的审计预期失效。探针实测：`SetRepoHost` 重入使退役 Endpoint `policy_gen 1 -> 2`；归档使退役行 `1 -> 2`。
3. **Node 级遗留 `DeleteRealmPolicy` 删除含退役行**：`policy.go:863-864` 无退役过滤；`SetRealmPolicy` 复活 disabled Host：`policy.go:388`。API 已 409（`api/policy.go:60-66`），生产不可达。
4. **零 caps 行为与 R0.26 冲突**：批量初始化在 `len(hosts)==0` 时返回 `ErrRealmPolicyMissing`（`endpoint_batch.go:393-395`），而 R0.26 §3.1 `:454` 说“如果该 Node 没有任何 `source_host_caps` 行，则新 Endpoint 不创建 Realm 策略行”（即允许 0 行）。现有测试 `TestEP_BATCH_MissingCapsRollsBack`（`internal/store/ep_batch_contract_test.go:187-204`）把“失败回滚”固化。见 §8 BLOCKED B1。

### 5.3 判定

**仍存在**。批量路径和读路径已大幅修复，但 `POST /api/sources/{id}/endpoints`（UI 生产路径）在零 Endpoint/无可继承策略时仍会“成功但无 Realm”，且生命周期多处写退役行。矩阵 `OPEN_G2` 准确。

### 5.4 与 R0.26 §3.1–§3.5 的差距

- §3.1 `:410-415`：新 Endpoint 的首选来源必须是当前 `preferred=1 AND enabled=1`；`AddEndpoint` 仍取“任一 enabled”，且无默认；**差距成立**。
- §3.1 `:438-454`：Host 集合唯一来源 `source_host_caps`（含 disabled）；无策略时按 `DefaultRealmsFor`，仍无则整笔失败；无 caps 行则不建 Realm 行。`AddEndpoint` 完全不读 `source_host_caps`；**差距成立**。
- §3.1 `:466-467`：新行独立、策略验证/Endpoint 插入/Realm 同事务；AddEndpoint 同事务但无初始化校验；**部分差距**。
- §3.2 `:533`：响应包含 `policy_initialization`；POST 单条接口不返回该字段（R0.26 只对批量 PUT 要求；POST 若保留，应至少不宣称“已初始化”）；**接口契约缺口**。
- §3.3 `:619-621`：一次计算、逐 Endpoint 写行；AddEndpoint 单 Endpoint 场景可复用同一 helper；**结构差距**。
- §3.4：Realm 生命周期与配额无直接关系；本项无配额改动。
- §3.5：AddEndpoint 已有 `CheckEndpointAdmission`（`endpoints.go:198-200`），FakeIP 门禁已达成；Realm 初始化不涉及地址准入。

### 5.5 Schema / 迁移 / 权限 / 身份语义

- **无 Schema 变更**：使用既有 `source_realm_policy` 列与 `source_host_caps` 行。
- **无迁移**：修复只改变新建行的初始化行为。
- **权限/授权语义**：从“任意 enabled Endpoint 的 Realm”改为“preferred+enabled 或默认策略”，会改变新 Endpoint 的凭据 Realm 集合——这是 Realm 授权边界变化，但 **EP-002/EP-006/EP-009 已 `APPROVED`**（`DECISION-REGISTER.md:24-30`），不属于未决阻塞。
- **身份语义**：Realm 归属键仍是 `(endpoint_id,host)`；不改变 Endpoint ID/Origin 规则。
- **兼容性**：POST 可能从“200 成功”变为“400 `realm_policy_missing`”（当 caps Host 无默认策略）。这是预期的 fail-closed，但需在发布说明中标注；生产库若存在无默认策略的 Host，需先盘点。

### 5.6 最小 diff 方案

文件/函数：

1. `internal/store/endpoints.go` `AddEndpoint()`：删除 `:247-257` 的复制 SQL，改为：
   ```go
   var hostCount int
   if err := conn.QueryRowContext(ctx,
       `SELECT count(*) FROM source_host_caps WHERE source_id=?`, nodeID).Scan(&hostCount); err != nil {
       return 0, err
   }
   if hostCount > 0 {
       if _, err := initializeEndpointRealms(ctx, conn, nodeID, []int64{id}, []string{origin}, 0); err != nil {
           return 0, err
       }
   }
   ```
   预计 **+10/-11 行**。`hostCount==0` 时按 R0.26 §3.1 `:454` 不建 Realm 行且成功；有 caps 时走 helper 的 preferred/默认/fail-closed 路径。这样 W1 不依赖 B1 的批量零 caps 裁决。
   说明：`initializeEndpointRealms` 已包含 preferred 查询、caps Host 枚举、默认策略、MCR 特例、fail closed；`preferredBefore=0` 时会读取事务内当前 preferred（新行若 n==0 已 preferred=1，但无策略行，走默认）。若担心新行被选为 seed，可在 INSERT 前记录 `preferredBefore`（同 `BatchUpdateEndpoints` 的 `:151-153`）。
2. 退役过滤（8 处，见 §3.7 A）：`host.go:143-146`、`host.go:663-665`、`store.go:772-773`、`:1014-1016`、`:1177-1178`、`:1274-1275`、`hostcaps.go:369-371`、`:615-617`；`policy.go:863-864`。预计 **+9/-0 行**。
3. `policy.go:388` 删除 `enabled=1` 复活副作用（或对 disabled Host 返回 `ErrHostCapsDisabled`）；遗留方法加 `Deprecated` 注释。预计 **+3/-2 行**。
4. 若裁定 B1 方案 A：`endpoint_batch.go:393-395` 的 `len(hosts)==0` 改为返回 `PolicyInitialization{Status:"skipped_no_caps"}` 成功，并同步改 `TestEP_BATCH_MissingCapsRollsBack`；预计 **+5/-2 行**（需裁决后）。

### 5.7 具名测试（含需改旧测试）

新增：
- `TestEP_P1_09_FirstEndpointSeedsDefaultRealm`：零 Endpoint Node → `AddEndpoint` 成功；对每个 `source_host_caps.host` 恰有 1 行 Realm，默认 gen=1。批量路径当前不写 `policy_change`，本测试不强制该事件；若产品要求审计，另立事件项。
- `TestEP_P1_09_FirstEndpointMissingDefaultRollsBack`：构造 caps Host 无 `DefaultRealmsFor`/无 BaseURL 可用的 Node；`AddEndpoint` 返回 `ErrRealmPolicyMissing`，`source_endpoints` 不新增。
- `TestEP_P1_09_FirstEndpointNoCapsSucceedsWithoutRealm`：删除全部 `source_host_caps` 后 `AddEndpoint` 成功、0 Realm 行（R0.26 §3.1:454），不得报“初始化成功”以外的派生状态。
- `TestEP_P1_09_AddEndpointUsesPreferredNotAnyEnabled`：preferred 有 Host A 策略、非 preferred 有 Host B 策略；新 Endpoint 只继承 A，B 走默认/缺失失败，绝不继承 B。
- `TestEP_P1_09_ArchiveRestoreSkipsRetiredPolicyGen`、`TestEP_P1_09_SetRepoHostSkipsRetiredPolicyGen`：退役行 gen/updated_at 不变（§3.7 探针已证明当前会变）。
- `TestEP_P1_09_DeleteRealmPolicySkipsRetired`：遗留 Delete 不删除退役行策略（若保留方法）。
- `TestEP_P1_09_SetRealmPolicyDoesNotReviveDisabledHost`：遗留方法不得把 `source_host_caps.enabled` 置 1。

需改旧测试：
- `TestEP_BATCH_MissingCapsRollsBack`：若 B1 选 A（R0.26 口径），改为 `TestEP_BATCH_NoCapsSkipsInitialization`，断言成功 + `skipped_no_caps` + 0 Realm 行；若选 B（保持 fail-closed），保留但需在矩阵登记“与 R0.26 §3.1:454 的已裁定偏差”。
- `TestEP_BATCH_NewPreferredInheritsPolicy` 保持；新增“非 preferred 不继承”反向断言。
- `TestEP_P1_01_EndpointRejectsFakeIPLiteral` 不受影响。

### 5.8 优先级与并发/事务/隐私风险

- 频率：**高**（UI 添加 Endpoint 走 POST；每次新增都可能复制错误来源）；后果：**高**（新 Endpoint 无 Realm 不可路由；或继承非首选 Realm，凭据可能发往错误 Realm）；成本：**低**（复用已有 helper）。
- 并发/事务：`AddEndpoint` 已 `beginImmediate`；调用 helper 在同一 conn 内，满足 §3.3。退役过滤只是 SQL 条件，不新增事务。
- 隐私：Realm 是认证目标白名单；从非 preferred/退役来源继承会把凭据暴露给不该接收的 Realm。此项是六项中隐私相关性最高者。

---

## 6. EP-P2-05：SelectEndpoint 排序反向（G0 误判）

### 6.1 原始缺陷原文

- `docs/evidence/3.5.28/g0-findings.md:78`：“Endpoint：EP-P2-01～05（…、`SelectEndpoint()` 排序反向）”。
- `docs/evidence/3.5.28/endpoint-entry-inventory.md:176`：“`NodeEndpoints()` 按 `Preferred` 升序排序，`SelectEndpoint()` 取第一条，导致非 preferred 行优先；与函数注释“人工首选优先”及其他 SQL `ORDER BY preferred DESC` 相反。当前生产无 `SelectEndpoint()`/`NodeEndpoints()` 调用点，属潜在缺陷”。
- `docs/evidence/3.5.28/endpoint-lifecycle-audit.md:52`、`:160` 同。
- 矩阵：`G2-FINDINGS-MATRIX.md:83`，状态 `OPEN_G2`；验收：`G2-ACCEPTANCE.md:111`。

### 6.2 实际代码现状

- `internal/store/endpoints.go:437-442`：
  ```go
  sort.SliceStable(out, func(i, j int) bool {
      if out[i].Preferred != out[j].Preferred {
          return out[i].Preferred   // true 在前
      }
      return out[i].ID < out[j].ID
  })
  ```
  这是 **preferred 降序语义（true 优先）**，不是升序。
- `:421` 注释“按 preferred 升序、id 升序”是错误措辞，导致 G0 误读。
- `:479-488` `SelectEndpoint()` 取 `eps[0]`，即 preferred 优先。
- `git show fe57833:internal/store/endpoints.go` 与基线 `988e80b` 的同一比较器均为 `return out[i].Preferred`；不是 G2 引入。
- 定向测试：`internal/store/endpoints_test.go:286`（恢复后选 e1 preferred）、`:327`（T61 failover 后选 e2）、`:342`（恢复后选 e1）均断言 preferred/首选优先；`go test ./internal/store -run 'TestT61|TestT64'` → `ok`。
- 探针：`NodeEndpoints first=2 preferred=true; SelectEndpoint=2`（e2 为 preferred）。
- 生产调用点：`NodeEndpoints`/`SelectEndpoint` 仅测试调用（grep 无生产调用），所以即使有缺陷也无生产影响；但事实本身不成立。

### 6.3 判定

**不成立（G0 误判）/ 已修**。代码行为正确；仅注释错误。矩阵应改为 `CLOSED`（需独立复核确认“判伪”），不应进入实现队列。

### 6.4 与 R0.26 §3.1–§3.5 的差距

- 无契约差距；§3.1 `:413` 的“preferred 优先”与当前行为一致。
- “按 preferred 升序”的注释与 §3.1 语义冲突，属文档缺陷（1 行）。

### 6.5 Schema / 迁移 / 权限 / 身份语义

- 无 Schema、无迁移、无权限、无身份语义变化。

### 6.6 最小 diff 方案

- 代码 **0 行**（行为已正确）。
- 可选可读性改动：`internal/store/endpoints.go:421` 注释改为“preferred 优先（true 在前）、同优先级按 id 升序”；比较器可写成 `return out[i].Preferred && !out[j].Preferred`（语义等价，1 行）。
- 若维护者坚持“升序”字面，则必须同时改 `SelectEndpoint` 选择最后一个，**不要**只改排序，否则会真正引入缺陷。

### 6.7 具名测试

- 新增 `TestEP_P2_05_NodeEndpointsPrefersPreferred`：新建 e2、设 preferred，断言 `NodeEndpoints()[0].ID==e2` 且 `SelectEndpoint().ID==e2`。
- 复用 `TestT61_EndpointHealthFailover`、`TestT64_...` 作为行为证据；无需改旧测试。
- 判伪记录：在矩阵/验收中附 `git show fe57833` 与 `endpoints_test.go:286-342` 证据，标记 `CLOSED (INVALID)`。

### 6.8 优先级与风险

- 频率 0、后果 0、成本 0；仅文档/状态清理。并发/事务/隐私无。

---

## 7. 建议实施顺序

按“生产风险 × 修复成本 × 依赖”排序：

1. **EP-P1-09（AddEndpoint 共享 Realm 初始化）** — 唯一仍在生产 UI 路径上的高隐私/高后果缺口；复用 `initializeEndpointRealms`，改动小。先做此项，可为 EP-P1-05 的 AddSource 统一提供 helper。
2. **EP-P1-09 退役过滤 + EP-P1-05 过滤器** — 同一组 SQL 条件（8 处 `policy_gen` + `DeleteRealmPolicy`），与第 1 项同批最省审查成本；先做只排除退役的保守版本。
3. **EP-P1-05 事务边界（`SetStatusWhy`/`SetRepoHost`/AddSource 共享 helper）** — 归档/恢复为生产路径；`SetRepoHost` 无生产调用但导出，顺带 deprecated。
4. **EP-P1-03/04（`ReplaceEndpoint` 多活跃守卫 + 先退役后插入 + FakeIP）** — 生产不可达，但修复成本低、潜在后果高；与第 1–3 项无依赖，可并行。若人力紧张，可只加“多活跃拒绝”一行守卫先封住 EP-P1-04。
5. **EP-P1-07（补大小写/端口回归测试并关闭）** — 服务端 0 行；同时登记 UI 仍走 PATCH 的集成缺口。
6. **EP-P2-05（判伪关闭 + 注释修正）** — 0 行代码；先改矩阵/验收状态，再改注释。

> 若只能做一项：做 **EP-P1-09 AddEndpoint**。

---

## 8. BLOCKED / 需裁决

### B1. 零 `source_host_caps` 的批量初始化语义（EP-P1-09 子项）

- 冲突：
  - R0.26 §3.1 `:454`：“如果该 Node 没有任何 `source_host_caps` 行，则新 Endpoint 不创建 Realm 策略行。”
  - 当前 `internal/store/endpoint_batch.go:393-395` 返回 `ErrRealmPolicyMissing`；`internal/store/ep_batch_contract_test.go:187-204` 固化“失败回滚”。
- 选项：
  - **A（按 R0.26）**：0 caps → 成功、0 Realm 行、`policy_initialization.status="skipped_no_caps"`；改测试为成功断言。风险：与现有“缺 caps 必须回滚”的防御口径相反，需确认生产库无“误删 caps”的 Node。
  - **B（保持 fail-closed）**：维持 `ErrRealmPolicyMissing`；在 R0.26 出 errata 或在矩阵登记“有意加严”。风险：R0.26 契约不一致，验收会被质疑。
- 影响：无 Schema；仅行为/兼容性。建议先盘点生产 `source_host_caps` 为 0 的 Node，再选 A；若无法盘点，暂按 B 并登记偏差。
- 状态：**BLOCKED（需所有者裁决，非代码阻塞）**。

### B2. HTTPS Realm 非默认端口的身份语义（EP-P1-09 初始化路径继承）

- 现状：`defaultRealmSeed`（`endpoint_batch.go:462-483`）与 `policySeedForSource`（`policy.go:512-545`）最终经 `httpsRealmOrigin(host)`（`policy.go:672-681`，调用点 `:706`、`:729`）**丢弃非默认端口**。
- 冲突：EP-006（`DECISION-REGISTER.md:26`）要求 Realm 保留 scheme/host/非默认端口完整 Origin；3.5.24 冻结裁定②要求 Realm 按 CanonicalHost 去端口比较（`docs/3.5.24-design-freeze.md:63/68/250-251`，见 `decisions/REALM-GET-A.md:51-58`）。
- 选项：
  - **A（维持冻结②）**：Realm 继续 host-only；在 EP-006 验收中登记“端口语义不适用”。无迁移。
  - **B（按 EP-006 覆盖冻结②）**：`normalizeRealm`/`httpsRealmOrigin` 保留端口；需重写既有 `source_realm_policy` 的 `primary_realm`/`extra_realms` 数据（**数据迁移，非 Schema**），并同步 `v2auth.PolicySnapshot.Allows` 比较；影响所有 Realm 读写与已存策略。
- 影响：身份/授权语义；B 涉及数据迁移与回滚方案，必须所有者批准。
- 状态：**BLOCKED（跨版本冻结冲突，本六项不扩大处理；EP-P1-09 最小修可沿用现状 A，不触碰端口）**。

### B3. 非阻塞但需登记的语义变化

- EP-P1-09 把 AddEndpoint 的 Realm 来源从“任意 enabled”改为“preferred+enabled 或默认”，属授权语义变化；EP-002/006/009 已 `APPROVED`，**不标 BLOCKED**，但发布说明需写明 POST 可能新增 `realm_policy_missing` 400。
- EP-P1-05 把 `SetStatusWhy` 改为 `BEGIN IMMEDIATE` 不改变 API 语义；若并发下锁冲突，按 §3.3 必须显式失败，不降级。
- EP-P1-03/04 若保留遗留方法，建议加 `Deprecated` 并在 `internal/runner` 测试外禁止调用；若未来删除，需同步 `t3527_gap_b_test.go`。

### Schema / 迁移 / 权限总表

| 项 | Schema | 迁移 | 权限模型 | 身份/授权语义 |
|---|---|---|---|---|
| EP-P1-03/04 | 无 | 无 | 无 | Endpoint ID 不变；仅退役顺序/多活跃拒绝 |
| EP-P1-05 | 无 | 无 | 无 | 无 |
| EP-P1-07 | 无 | 无 | 无 | 地址比较规范化，无授权变化 |
| EP-P1-09 | 无 | B2 选项 B 才需数据迁移 | 无 | Realm 来源改为 preferred/默认（EP-002 已批） |
| EP-P2-05 | 无 | 无 | 无 | 无 |

---

## 9. 可立即实施的白名单

以下均**不需要 Schema/迁移/权限裁决**，可在本轮 G2 直接做：

1. **W1（EP-P1-09）** `AddEndpoint` 改为：caps 行数为 0 时按 R0.26 §3.1:454 成功且不建 Realm；否则调用 `initializeEndpointRealms`，删除旧复制 SQL。文件：`internal/store/endpoints.go:247-257`。测试：`TestEP_P1_09_FirstEndpointSeedsDefaultRealm`、`TestEP_P1_09_AddEndpointUsesPreferredNotAnyEnabled`、`TestEP_P1_09_FirstEndpointMissingDefaultRollsBack`。
2. **W2（EP-P1-09/05）** 8 处 `policy_gen` 子查询 + `DeleteRealmPolicy` 加 `instr(origin,'#retired-')=0` 过滤；`SetRealmPolicy` 去掉 `enabled=1` 复活。文件见 §3.7 A、§5.6。测试：`TestEP_P1_09_ArchiveRestoreSkipsRetiredPolicyGen`、`TestEP_P1_09_SetRepoHostSkipsRetiredPolicyGen`。
3. **W3（EP-P1-05）** `SetStatusWhy` 改 `beginImmediate` + `*sql.Conn`，`recordPolicyChangeConn`；`SetRepoHost` 改 `withSourceLiveConn` + `...Conn` helpers。文件：`internal/store/store.go:993-1046`、`internal/store/host.go:375-397`。测试：静态守卫扩展 + 归档/恢复行为测试。
4. **W4（EP-P1-05）** AddSource 调共享 `initializeEndpointRealms`（增加 `allowUnknown` 参数保留 EP-006 BaseURL 语义），删除 `store.go:697-706` 独立 seed。测试：`TestEP_P1_05_AddSourceUsesSharedRealmInitializer`、`TestEP_P1_05_AddSourceValidatesEveryCapsHost`。
5. **W5（EP-P1-03/04）** `ReplaceEndpoint` 加 FakeIP、读取全部未退役、>1 拒绝、同址幂等、先退役后插入、单源 Realm 复制 + `ON CONFLICT DO NOTHING`。测试见 §1.7/§2.7。
6. **W6（EP-P1-07）** 仅加回归测试 `TestEP_P1_07_PatchAddressSetComparisonCasePort`（可含尾点）；服务端 0 行。
7. **W7（EP-P2-05）** 仅改注释 `endpoints.go:421` + 新增 `TestEP_P2_05_NodeEndpointsPrefersPreferred`；矩阵/验收改 `CLOSED (INVALID)`。

**不进入白名单**：
- B1 零 caps 语义（需裁决）。
- B2 非默认端口 Realm（需所有者覆盖冻结②）。
- UI 改址接线（`index.html:1718-1724` 改用批量 PUT）——属 UI 工作项，且需要设计确认交互；不是本六项的服务端代码。

---

## 10. 证据与复现

### 10.1 定向测试（仓库内，未改代码）

```text
$ TMPDIR=/tmp GOTOOLCHAIN=local go test ./internal/store \
  -run 'TestEP_BATCH|TestEP_P1_0[1238]|TestT61|TestT64|TestREALM_P1_02' -count=1
ok  github.com/zggnh12345/mirror-lens/internal/store  0.565s

$ TMPDIR=/tmp GOTOOLCHAIN=local go test ./internal/api -run 'TestEP_P0_02' -count=1
ok  github.com/zggnh12345/mirror-lens/internal/api  0.918s
```

日志：`/tmp/u2-store.log`、`/tmp/u2-api.log`。

### 10.2 仓外副本探针

为保持仓库只读，复制到 `/tmp/u2repo` 后加入 `internal/store/u2probe_test.go` 运行；原仓库 `git status` 未变。

```text
$ cd /tmp/u2repo && go test ./internal/store -run 'TestU2Probe' -count=1 -v
--- PASS: TestU2Probe_ReplaceSameAddressConflicts
    ReplaceEndpoint(same raw URL) error = 新建 Endpoint: constraint failed:
      UNIQUE constraint failed: source_endpoints.node_id, source_endpoints.origin (2067)
--- PASS: TestU2Probe_ReplaceMultiRealmConflicts
    endpoint 1 realm rows = 2 / endpoint 2 realm rows = 2
    ReplaceEndpoint(multi) error = 复制 Realm 策略: constraint failed:
      UNIQUE constraint failed: source_realm_policy.endpoint_id, source_realm_policy.host (1555)
--- PASS: TestU2Probe_FirstEndpointNoRealm
    first endpoint id=1 realm_rows=0 policy_change_events=0
--- FAIL: TestU2Probe_SetRepoHostBumpsRetired
    endpoint 1 policy_gen 1 -> 2 / endpoint 2 policy_gen 1 -> 2
    retired endpoint 2 policy_gen bumped 1 -> 2
--- FAIL: TestU2Probe_RestoreBumpsRetired
    retired endpoint 2 policy_gen before=1 archived=2
--- PASS: TestU2Probe_SelectPreferredFirst
    NodeEndpoints first=2 preferred=true; SelectEndpoint=2
```

说明：两个 `FAIL` 是“缺陷存在”断言（测试在发现缺陷时故意失败），不是修复后代码失败；四个 `PASS` 同样证明缺陷/事实。完整日志 `/tmp/u2-probe.log`。

### 10.3 文档证据索引

- 原始清单：`docs/evidence/3.5.28/g0-findings.md:70`、`:78`。
- 配额/地址：`docs/evidence/3.5.28/endpoint-quota-audit.md:75`、`:85-86`、`:98`、`:101`、`:128-129`、`:132`。
- 事务：`docs/evidence/3.5.28/endpoint-transaction-audit.md:73`、`:77`、`:87`、`:99`、`:111`、`:125-128`、`:162-173`、`:193`。
- 入口/选择：`docs/evidence/3.5.28/endpoint-entry-inventory.md:69-70`、`:82`、`:169`、`:176`。
- G1 复核：`docs/evidence/3.5.28/g2/g1-postreview/REVIEW-G1-C.md:53-55`、`:61-63`。
- G3C 范围：`docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-A.md:15-21` 仅覆盖 P1-B，不含本六项；`REVIEW-G3C-C.md:21-22` 仅批 13/14。
- 验收：`G2-ACCEPTANCE.md:101`、`:111`。
- 矩阵：`G2-FINDINGS-MATRIX.md:27-33`、`:83`。
- 台账：`G2-LEDGER.md:25`、`:34`、`:42`、`:43`。
- 决策：`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:24-30`。

### 10.4 未验证 / 边界

- 未跑全量 `go test ./...`/`-race`；仅定向单包，结论不替代 G2 门禁。
- 未验证生产库实际的 `source_host_caps` 为 0 的 Node 数量、未知 Host 的 Realm 策略存量（影响 B1/B2 选项）。
- 未验证多进程部署下普通事务的 `SQLITE_BUSY` 复现；结论基于 `MaxOpenConns(1)` 非隔离证明的契约判断。
- UI 改址/添加 Endpoint 的端到端交互未跑浏览器；仅静态读 `internal/api/web/index.html`。
- `EP-P1-03/04` 的外部可达性基于当前 HEAD 的 grep；若未来有代码重新调用 `Engine.ChangeEndpoint`，风险立即恢复。

---

## 11. 最终判定表

| ID | 判定 | 是否 BLOCKED | 是否可立即实施 | 关闭条件 |
|---|---|---|---|---|
| EP-P1-03 | 部分修（遗留方法仍存在） | 否（B1/B2 不适用） | 是（W5） | 多活跃拒绝 + 同址幂等 + 先退役后插入 + FakeIP；具名测试通过 |
| EP-P1-04 | 部分修（遗留方法仍存在） | 否 | 是（W5） | 单源 Realm 快照，多活跃拒绝；具名测试通过 |
| EP-P1-05 | 部分修 | 否（B1 仅影响零 caps 子项） | 是（W3/W4） | 正式 7 入口保持；SetStatusWhy/SetRepoHost 统一；AddSource 共享 helper；测试通过 |
| EP-P1-07 | 已修 | 否 | 是（仅测试，W6） | 补大小写/端口回归测试；独立复核 `CLOSED` |
| EP-P1-09 | 仍存在 | 子项 B1/B2（非本项全部） | 是（W1/W2） | AddEndpoint 共享初始化 + 退役过滤；B1/B2 另行裁决 |
| EP-P2-05 | 不成立/已修 | 否 | 是（W7 注释/测试） | 矩阵改 `CLOSED (INVALID)`；行为测试佐证 |
