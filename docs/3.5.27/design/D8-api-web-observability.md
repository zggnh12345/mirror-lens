# D8 — API、Web 与运维观测（G1-2 / Agent C）

- 文档性质：**PROPOSED 层专项设计**。本文所有规则与决策均为提案，须经 G1-3 联合评审、反例验证与项目所有者逐项批准后进入 APPROVED；本文不裁定 OPEN 决策。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`；计划书 §2（12 章节模板）、§3（编号 `API-xxx`）、§8（反例）、§9（PASS 标准）。
- 负责领域：API/Web 行为与观测；关联 DEC-006（C-F01/C-F04）、DEC-007（C-F02）的对外契约部分；依赖 DEC-001/002/003/009（A/B 模型、`sources.id`、9 表归属、Endpoint 生命周期）、DEC-010（健康反向写回禁止）、DEC-004/005（代次/提交）。依赖结论一律条件式，不预选 A/B。
- 上游证据：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、c.md、OPEN-ITEMS.md）、`review/architecture-review.md`、`G1-EXECUTION-PLAN.md`。
- 不可推翻的既定事实：API 必须表达 Node 与 Endpoint **双身份**契约；旧 ID 兼容（别名/301/410）；管理操作（合并向导属独立显式操作，非删除路径）；origin 枚举校验（C-F01）；**先冻结产品行为与数据不变量，再定 Web 操作**，不得让数据库迁就界面向导。
- 交叉引用：D6（SC-xxx 凭据/Realm）、D7（CA-xxx 缓存/观测）、D1/D2/D3/D4/D5。

---

## 1. 设计目标

### 1.1 解决什么

1. 冻结 Node/Endpoint 双身份的 REST 资源契约：独立资源、稳定 Endpoint ID、Node 汇总与 Endpoint 独立状态、管理操作清单（任务书 §8.1/§8.2）。
2. 冻结身份冲突响应：重复 Origin、不同 Node 共享 Origin、Endpoint 上限、并发冲突（409/错误码）、旧 ID 兼容（301/410）的行为，且**服务端强制**而非前端限制。
3. 冻结 API 与 UI 状态一致性：状态来源唯一（Node Store / Endpoint Store / 聚合规则），禁止前端自算 Node 状态或三套可用性算法（任务书 §8.4）。
4. 冻结合并向导的产品行为边界：显式、可审计、可回滚；逐项展示冲突（含 Node 字段、Host、Realm、Trusted、凭据、历史），未确认项阻止提交；不藏于普通编辑页（§8.5.4）。
5. 关闭 C-F01 对外契约：origin 枚举值对外可见且越界不回显兜底；关闭 C-F02 对外观测契约：最终 Endpoint 可判定、日志/Metrics 脱敏且 Node/Endpoint 可区分。
6. 给出 A/B 两方案下 API/Web/观测如何落地，不预选。

### 1.2 不解决什么

- 不定义存储表 DDL 与字段归属（D1/D2）；不定义生命周期状态机（D3）、代次/提交权（D4）、健康聚合算法（D5）、缓存键与续传（D7）、Realm/凭据判定（D6）。
- 不实现前端组件、不生成生产代码、不改 Schema/数据库/G0 证据/冻结任务书。
- 不在本文批准 X-ML-Source 新增对外字段（属 DEC-007 + 项目所有者，D7 已提案）；本文只定义"若获批则契约如何"。
- 不把任何 DEC 推进 REVIEWED/APPROVED。

---

## 2. G0 现状事实（引用 G0 证据编号与代码锚点）

| 事实编号 | G0 证据 / 锚点 | 现状结论 |
| --- | --- | --- |
| G0-C-F01（对外部分） | c.md §1；`api.go:658-664` createSource 固定写 manual、请求结构 `:600-605` 白名单 `:617`；`index.html:793` `{seed:'内置',discovered:'发现',manual:'自定义'}[x.origin] || x.origin` | 成立；Web 回显越界兜底，API 不接受客户端 origin；越界值若从 Store 进入可被回显 |
| G0-C-F04（API 部分） | c.md §4；`api.go:633-636` scheme 校验、`:658-664` 无授权位；`index.html:1517` confirm | 成立；API 无授权检查；本文要求 API/Web 同路径校验（D6 SC-006） |
| G0-C-F02（观测部分） | c.md §2；`stream.go:551-557` 头固化、`:722-727` 仅内存改 plan.Source、`:1430-1435` 面板任务固定初始源；任务书 §2.5:651-652、§11:2081 | 部分成立；流式换源后观测停留最初源；观测扩展属 G1 待冻结 |
| 任务书 §8.1/§8.2 | `taskbook-frozen.md:1601-1681` API 能力清单与资源关系；"节点与 Endpoint 是否独立 REST 资源""Endpoint ID 是否稳定暴露""旧 ID 兼容""错误码与并发冲突""endpoint_limit_exceeded/重复 Origin/不同 Node 共享 Origin 裁定" | G1 必须裁定，本文给 PROPOSED 契约 |
| 任务书 §8.3/§8.4 | `taskbook-frozen.md:1682-1731` Web 列表/详情/UI 禁止事项；状态来源唯一、不得三套算法 | Web 行为与状态一致性约束 |
| 任务书 §8.5.5 | `taskbook-frozen.md:1763-1775` `source_id_aliases(old_id,new_node_id,new_endpoint_id,created_at,reason)`；301 或 410 二选一；Web 旧链接可解析；legacy 模式生命周期冻结 | 旧 ID 兼容方向已给出，具体由 DEC-002/D8 定 |
| 任务书 §11 | `taskbook-frozen.md:2050-2090` 日志关联 Node ID/Endpoint ID/Round/task attempt/gen/Origin/拨号 IP；不泄漏 Token/Authorization/密文；最终 Endpoint 反映完成响应 | 观测契约约束 |

现状关键限定：基线单实体 `sources`，无 `endpoints`/`logical_nodes`/`aliases` 表；双身份 API 与合并向导在基线尚未实现，属设计缺口（c.md §0）。

---

## 3. 目标模型

### 3.1 双身份资源契约（PROPOSED）

| 资源 | 路径草案（A/B 通用，具体 ID 随 DEC-002） | 身份来源 | 说明 |
| --- | --- | --- | --- |
| Node | `/api/nodes`、`/api/nodes/{node_id}` | A：`sources.id`（若 DEC-002 定为 Node ID）；B：`logical_nodes.id` | Node 级配置/信任/共识身份；列表一条/节点 |
| Endpoint | `/api/nodes/{node_id}/endpoints`、`/api/endpoints/{endpoint_id}` | A：`source_endpoints.id`；B：`sources.id`（若定为 Endpoint ID） | Endpoint 独立地址、授权、健康、代次 |
| 汇总状态 | `/api/nodes/{node_id}/status` | 由 D5 聚合规则提供 | 服务端计算，前端不得自算 |
| 旧 ID 兼容 | `/api/sources/{old_id}` | `source_id_aliases`（DEC-002/D2） | 301 到新 Node 或 410 带别名信息；二选一由项目所有者定 |

### 3.2 A/B 双轨落地（条件式，不预选）

| 领域 | 方案 A 条件式落地（`sources`=Node + Endpoint 子表） | 方案 B 条件式落地（`logical_nodes` + `sources`=Endpoint） |
| --- | --- | --- |
| Node 身份 API | 若 DEC-002 冻结 `sources.id`=Node ID：`/api/nodes/{id}` 直接映射；旧 `sources` ID 天然为 Node ID，兼容层较薄 | 若 `sources.id`=Endpoint ID：Node ID 来自 `logical_nodes.id`；旧 `sources.id` 需别名表映射到新 Node/Endpoint，兼容层较厚 |
| Endpoint 身份 API | 若 DEC-001 采纳 `source_endpoints`：`endpoint_id` 为子表 ID，稳定暴露 | 若 `sources`=Endpoint：endpoint_id 即旧 `sources.id`（语义变更需兼容说明） |
| 身份冲突响应 | 重复 Origin / 不同 Node 共享 Origin 的裁定依赖 DEC-001/002；若 A 允许同 Node 多 Origin 而禁跨 Node 同 Origin，API 返回相应错误码 | 若 B 以规范化 origin 唯一，API 返回 `duplicate_origin` / `shared_origin_disallowed`；具体由 DEC-001 定 |
| 管理操作 | CreateNode / AddEndpoint / UpdateEndpoint / DeleteEndpoint / Disable/Enable / SelectEndpoint / Merge 等；A 下合并操作改 Node 级行与 Endpoint 子表 | B 下合并操作改 `logical_nodes` 与 `sources(Endpoint)` 的 `node_id`；旧 ID 别名由 D2 落库 |
| 观测身份 | 日志字段 `node_id` 来自 sources.id（A）/logical_nodes.id（B）；`endpoint_id` 来自子表 ID（A）/sources.id（B） | 同左；D8 只要求"两者可区分"，不绑定具体表 |

> 条件式说明：以上均为 PROPOSED，落地取决于 DEC-001/002/003/009；本文不预选 A/B。

### 3.3 管理操作清单（产品行为冻结，先行为后界面）

CreateNode、UpdateNode、DeleteNode、ListNodes、GetNode、AddEndpoint、UpdateEndpoint、DisableEndpoint、EnableEndpoint、DeleteEndpoint、ListEndpoints、GetEndpoint、SelectEndpoint、CommitEndpointProbe、AggregateNodeStatus、MergeNodes（显式合并，独立操作）。每项必须明确：事务边界（D2）、Node/Endpoint generation（D4）、任务取消与旧结果拒绝（D4）、审计事件、失败回滚（本文 §6/§7）。**合并向导的 Web 步骤必须服从这些已冻结行为，不得反向让数据库迁就界面。**

---

## 4. 规则定义（每条唯一编号 `API-xxx`）

| 编号 | 规则 | 允许/禁止 | 依赖 |
| --- | --- | --- | --- |
| API-001 | **双身份资源**：Node 与 Endpoint 为独立 REST 资源，Endpoint ID 稳定暴露给客户端；Node 列表一条/节点、详情含 Endpoint 列表 | 禁止把两 Endpoint 显示为两个 Node、禁止隐藏 Endpoint 独立状态 | 任务书 §8.2/§8.3；DEC-001/002 |
| API-002 | **状态来源唯一**：Node 配置来自 Node Store、Endpoint 配置来自 Endpoint Store、Endpoint 健康来自 Endpoint 级持久化数据、Node 状态来自 D5 聚合规则；前端不得自算 | 禁止 API/Runner/前端三套可用性算法 | 任务书 §8.4；D5 DEC-010 |
| API-003 | **身份冲突响应**：服务端强制返回重复 Origin、不同 Node 共享 Origin、Endpoint 上限（`endpoint_limit_exceeded`）、并发冲突（409 + 冲突字段）；不得只在前端限制 | 禁止静默截断、禁止前端-only 限制 | 任务书 §8.2；DEC-001/005 |
| API-004 | **API-Web 同路径**：HTTP 授权写入、origin 校验走同一服务端校验；Web confirm 仅 UX | 禁止 API 绕过 Web 才有确认的机制 | D6 SC-006/C-F04 |
| API-005 | **origin 对外契约**：API 响应中 origin 为 `seed|discovered|manual` 三值之一；越界不回显兜底；写入侧越界拒绝（D6 SC-008） | 禁止 `|| x.origin` 原样显示越界值 | C-F01；D6 SC-008 |
| API-006 | **旧 ID 兼容**：`source_id_aliases` 记录旧 ID 映射；`/api/sources/{old_id}` 301 到新 Node 或 410 带别名信息（二选一由项目所有者裁定）；Web 旧链接可解析；legacy 模式生命周期冻结 | 禁止无提示 404、禁止别名泄露越权信息 | 任务书 §8.5.5；DEC-002 |
| API-007 | **冲突响应格式（本文必覆盖）**：任何管理操作遇身份/授权/代次/唯一键冲突，返回机器可判定错误码 + 冲突字段 + 当前代次/版本提示 + 规则编号；不返回部分成功 | 禁止 200 部分成功、禁止模糊错误 | 任务书 §8.2；D4/D6 |
| API-008 | **合并操作显式性**：MergeNodes 为独立管理操作，审计与业务变更同事务；凭据文件不纳入事务（D6 SC-011）；不在 active Round 中静默改成员 | 禁止借删除/新增实现合并、禁止藏于普通编辑页 | 任务书 §8.5.2/§8.5.4 |
| API-009 | **观测契约**：日志/Metrics 含 node_id、endpoint_id、Round、attempt、gen、Origin、实际拨号 IP；Node/Endpoint  ID 可区分；不泄漏 Token/Authorization/密文；高基数码谨慎处理 | 禁止用完整 URL/IP/动态错误串作 label | 任务书 §11 |
| API-010 | **最终 Endpoint 观测**：若 X-ML-Source 观测扩展获批（D7 CA-006 + 项目所有者），新字段名/取值/兼容性由本文冻结；未获批则通过日志/Metrics 反映最终完成响应 Endpoint，不得只记初始 | 禁止擅自改既有响应头、禁止只记录初始 Endpoint | C-F02/S-06；D7 CA-006 |
| API-011 | **Web 操作约束**：Web 创建/添加/编辑/禁用/删除 Endpoint、合并向导均调用 API-001~008 的同一契约；Web 不得自动合并两个 IP、不得把 Endpoint TLS 失败显示成 Node 整体 TLS 失败 | 禁止 UI 侧绕过服务端判定 | 任务书 §8.3；D6/D7 |
| API-012 | **健康检查接口与身份**：新增 `/api/health` 或状态接口不改变缓存身份（D7 CA-001），不暴露凭据；与 §11 观测口径一致 | 禁止健康接口反向写回 Endpoint/Node 指标（D5 DEC-010） | 任务书 §11；D5 |

API-001~API-012 为连续编号，无重排、无复用。

### 4.1 冲突响应结构（API-007 细化，本文必覆盖"API 身份与冲突响应"）

```json
{
  "error": "identity_conflict",
  "rule": "API-007",
  "conflicts": [
    {"field": "origin", "node_id": "...", "endpoint_id": "...", "expected": "...", "actual": "..."}
  ],
  "current_generation": {"node": 0, "endpoint": 0},
  "retry": "reload_and_reconfirm"
}
```

- 冲突类型至少包括：重复 Origin、跨 Node 共享 Origin（依 DEC-001 裁定）、并发修改（409）、Endpoint 上限、授权位缺失（D6 SC-006）、代次过期（D4）。
- 响应不得包含凭据、Token、密文（API-009），不得返回部分写入成功。

---

## 5. 状态转换

### 5.1 创建带双身份的 Node（A/B 通用）

- 前态：无 Node。
- 事件：`POST /api/nodes`（含至少一个 Endpoint）。
- 后态：Node 与 Endpoint 在同一事务中创建（D2）；语法校验失败全回滚；健康探测异步。
- 数据变化：Node 行 + Endpoint 行/子表（依 A/B）；审计事件。
- 代次变化：Node/Endpoint generation 初始化（D4）。
- 任务失效：无（新实体）。
- 通知：API 返回新 ID；Web 列表新增一条。

### 5.2 合并操作（API-008）

- 前态：两个独立 Node，各有 Host/Realm/Trusted/凭据。
- 事件：`POST /api/nodes/merge`（显式管理操作，带逐项确认）。
- 后态：冲突全部确认 → 成功；任何未确认 → 拒绝、零写入。
- 数据变化：库内身份/关系/审计同事务；凭据文件不改（D6 SC-003/011）；不并集。
- 代次变化：bump Node/Endpoint generation（D4）。
- 任务失效：旧代次在途任务失效（D4）。
- 通知：发布合并审计事件；提交前不启动新探测。

### 5.3 旧 ID 访问

- 前态：旧 `sources.id` 已被别名记录映射到新 Node/Endpoint。
- 事件：`GET /api/sources/{old_id}`。
- 后态：301 到新 Node（或 410 带别名信息，依项目所有者裁定）；Web 旧链接可解析。
- 数据变化：无。
- 代次/任务失效/通知：无。

### 5.4 origin 越界写入/回显

- 前态：客户端或 Store 提交越界 origin。
- 事件：写入或列表回显。
- 后态：写入被拒（D6 SC-008）；回显只显示三值之一，未知历史值按冻结策略处理（不 `|| x.origin`）。
- 数据变化：无越界值落库。
- 通知：错误含 API-005/SC-008。

---

## 6. 事务边界

1. Node 与 Endpoint 集合在一个事务中创建（任务书 §8.5.3）；超限/语法错误整体回滚。
2. 管理操作（含合并）的事务边界、代次、任务取消、审计、失败回滚必须逐项定义（本文 §5/§7）；合并审计与业务变更同事务。
3. 凭据文件不纳入 SQLite 事务（D6 SC-011）；API 不得承诺原子覆盖凭据文件。
4. 旧 ID 别名写入与旧 ID 退役在同一迁移/管理事务（D2/DEC-002）。
5. 禁止前端发起跨多请求的分步合并并假定一致性；合并为单一 API 操作。

---

## 7. 并发语义

- 两个并发管理操作作用于同一 Node/Endpoint：以乐观并发（generation/版本）+ 409 冲突响应（API-007）裁定；后到者必须重新加载并确认，不得覆盖先到者。
- 并发改址与探测：改址 bump Endpoint generation（D3/D4），旧代次结果拒绝提交；API 返回当前代次提示（API-007）。
- 并发授权变更与带凭据请求：以服务端授权位生效时点为准（D6 SC-006）；竞态不产生"半授权"。
- 旧 ID 与新 ID 并发访问：别名解析只读且稳定；退役后旧 ID 返回 410，不产生身份漂移。
- 胜出规则由 D4 CC-xxx 与本文 409 契约共同裁定；本文冻结"冲突即拒绝、返回可判定响应"的 API 语义。

---

## 8. 失败处理（含 §8 反例场景）

### 8.1 超时 / 崩溃 / 回滚 / 重试

- 管理操作超时：按同事务回滚；客户端重试须带最新代次/版本，否则 409（API-007）。
- 合并中途失败：库内全回滚；凭据文件未被触碰；重试须重新确认冲突（D6 SC-011）。
- 旧 ID 别名查询失败：返回明确错误，不得静默回落到旧 Source 造成身份绕过。
- 观测链路失败：日志/Metrics 写入不得阻塞业务；脱敏规则始终生效（API-009）。

### 8.2 必覆盖反例（计划书 §8，逐项六要素）

#### 反例 A-1：API 身份与冲突响应（本文必覆盖）

- **初始数据**：Node N1 已有 Endpoint E1（Origin `https://a`）；另一请求试图给 N1 添加 Origin 相同但参数不同的 E2，同时另一并发请求修改 E1。
- **操作顺序**：① 并发提交"添加 E2"与"修改 E1"；② 观察响应与最终状态。
- **预期结果**：至少一个请求返回 409/`identity_conflict`，含冲突字段与当前代次；不得两个都 200 且互相覆盖；Node 列表仍一条、Endpoint 独立可见。
- **不变量**：API-001/003/007；冲突拒绝而非默认合并/覆盖。
- **测试方法**：并发 API 集成测试；断言错误 JSON 结构（error/rule/conflicts/current_generation）；断言最终 DB 状态一致。
- **验收条件**：客户端可据响应独立判定冲突并重试；无部分成功。

#### 反例 A-2：合并冲突不取并集 / 凭据文件不变

- **初始数据**：N1、N2 对同一 Host 的 trusted/realm/preferred 不同，凭据文件各有记录。
- **操作顺序**：调用 MergeNodes，不带逐项确认。
- **预期结果**：拒绝、零写入；Trusted/Realm/Caps 未并集；凭据文件 hash 不变；`preferred` 不出现两个。
- **不变量**：API-008；D6 SC-003/010/011。
- **测试方法**：合并 API 返回冲突清单；DB 快照对比；文件 hash 对比。
- **验收条件**：未确认项阻止提交；无半合并状态。

#### 反例 A-3：旧 ID 兼容不绕过身份

- **初始数据**：旧 `sources.id=7` 已别名映射到新 Node/Endpoint；该旧 ID 的 HTTP 授权位为 false。
- **操作顺序**：通过 `/api/sources/7` 访问并尝试带凭据请求。
- **预期结果**：301/410 按冻结方向；兼容层映射到新身份后仍执行 D6 四项判定与 HTTP 授权位，不得因旧 ID 绕过。
- **不变量**：API-006；D6 SC-005/006。
- **测试方法**：别名解析单测 + 集成请求断言无凭据复用。
- **验收条件**：旧链接可解析但不扩大权限。

#### 反例 A-4：origin 越界回显

- **初始数据**：历史库含一条越界 origin（若存在）。
- **操作顺序**：列表 API 返回该条；Web 渲染。
- **预期结果**：只显示合法三值之一或冻结的"未知"处理，不 `|| x.origin` 原样显示；写入侧拒绝新越界值。
- **不变量**：API-005；D6 SC-008。
- **测试方法**：API 注入 + Web DOM 断言；Store 单测。
- **验收条件**：越界值不对外伪装为合法 provenance。

#### 反例 A-5：观测脱敏与最终 Endpoint（C-F02 对外部分）

- **初始数据**：一次带凭据流式请求 A→B 换源完成。
- **操作顺序**：采集日志/Metrics/（若获批）新观测字段。
- **预期结果**：日志含 node_id/endpoint_id/Round/attempt/gen/Origin/拨号 IP 且两者可区分；无 Token/Authorization/密文；最终 Endpoint 记录为 B（若扩展获批则新字段为 B，否则日志为 B）。
- **不变量**：API-009/010；D7 CA-006。
- **测试方法**：日志断言脚本 + 脱敏 grep；补流式换源最终 Endpoint 断言（C-F02 测试缺口）。
- **验收条件**：不泄漏敏感数据；最终 Endpoint 可独立判定；既有头未被擅改。

> 计划书 §8 其余反例归口：投票/分母/代次归 D4，迁移/WAL/R-09 归 D2，凭据复用归 D6，`.part` 隔离归 D7；联合评审交叉核对。

---

## 9. 兼容策略

1. **旧 API**：`/api/sources/{old_id}` 通过别名兼容（301 或 410，二选一由项目所有者裁定）；legacy 模式生命周期冻结（只读/隐藏/删除条件由 D3+D8 联合定）。
2. **旧字段**：不保留无明确用途的 alias 或双轨接口（任务书 §8.2）；`sources.origin` 三值沿用，越界不兜底。
3. **旧 Web 链接**：必须可解析；合并后旧 ID 不直接 404。
4. **A/B 迁移期**：API 身份映射随 DEC-002 变化，兼容层隐藏表结构差异；客户端看到稳定的 Node/Endpoint 资源语义。
5. **观测字段**：既有 `X-ML-Source` 不改；新增字段须经项目所有者批准并由本文 §4 API-010 冻结后才对外承诺。

---

## 10. 测试规格（引用验收矩阵编号；矩阵详情待 G1-4 填充）

| 测试 ID | 覆盖规则 | 方法 | 引用验收矩阵（待 G1-4 落实） |
| --- | --- | --- | --- |
| T-API-01 | API-001/002 | 双身份资源 CRUD + 状态来源唯一断言 | `acceptance/compatibility-matrix.md`（待建） |
| T-API-02 | API-003/007 | 并发身份冲突 409 + 错误结构断言 | `acceptance/compatibility-matrix.md`（待建） |
| T-API-03 | API-004/005 | API 直连 HTTP 源无授权位拒绝 + origin 三值回显 | `acceptance/security-test-matrix.md`（待建） |
| T-API-04 | API-006 | 别名 301/410 + 不绕过身份 | `acceptance/compatibility-matrix.md`（待建） |
| T-API-05 | API-008 | 合并冲突拒绝 + 凭据文件 hash 不变 | `acceptance/security-test-matrix.md`（待建） |
| T-API-06 | API-009/010 | 观测脱敏 + 最终 Endpoint 断言 | `acceptance/compatibility-matrix.md`（待建） |

每条测试独立可判定；G1-4 主控汇总矩阵，本文不创建验收文件。

---

## 11. 决策记录

### 11.1 本文在 DEC-006/DEC-007 中的对外契约部分（PROPOSED）

- **DEC-006 对外部分（C-F01/C-F04）**：PROPOSED = API-004/005（API/Web 同路径、origin 三值对外、越界不兜底）；拒绝"仅前端 confirm"与"API 可绕过"（理由：服务端边界缺失，C-F04 未关闭）。
- **DEC-007 对外部分（C-F02）**：PROPOSED = API-010（最终 Endpoint 必须可判定观测；既有 X-ML-Source 不擅改；新字段须批准）；拒绝"直接改写既有响应头"（理由：HTTP 头不可变且属 G1 待冻结项）。
- **影响**：API 路由/错误码/资源契约、Web 表单与合并向导、日志/Metrics；依赖 D1/D2/D3/D4/D5/D6/D7。
- **相关 G0 证据**：C-F01/C-F02/C-F04、任务书 §8/§11。
- **依赖**：DEC-001/002/003/004/005/006/007/009/010（条件式）。
- **最终批准状态**：**PROPOSED**（未 REVIEWED/APPROVED）。

### 11.2 关键裁定留待项目所有者

- 旧 ID 兼容方向：301 vs 410（任务书 §8.5.5 二选一）——本文不预选。
- X-ML-Source 是否新增对外字段——依赖 DEC-007 + D8 联合，未获批不改。
- Node/Endpoint 是否独立 REST 资源、Endpoint ID 是否稳定暴露——本文 PROPOSED 为"是"，须项目所有者批准。

---

## 12. 交叉约束（显式交叉引用）

- **D1（DM-xxx）**：Node/Endpoint 身份与 `sources.id` 归属（DEC-001/002）决定 API-001/006 的资源路径与 ID 映射；本文不自建身份模型。
- **D2（DB-xxx）**：别名表 `source_id_aliases` 与旧 ID 退役须随单事务迁移落地（DEC-002）；R-09 ID 不重用与别名兼容不冲突。
- **D3（SM-xxx）**：Endpoint 生命周期状态机决定 API 管理操作的合法转换；本文只冻结 API 契约与冲突响应。
- **D4（CC-xxx）**：并发冲突 409/代次过期提示（API-007）依赖 D4 的代次/提交权；本文冻结"冲突即拒绝"。
- **D5（CO-xxx）**：API-002 状态来源唯一与 API-012 健康检查不反向写回，依赖 DEC-010 双层健康与反向写回禁止。
- **D6（SC-xxx）**：API-004/005 与 D6 SC-006/008 同路径；合并 API-008 与 D6 SC-011 凭据文件边界一致；API-007 冲突响应承载 D6 的授权缺失冲突。
- **D7（CA-xxx）**：API-010 观测契约与 D7 CA-006 一致；合成 digest 的 `X-ML-Digest: request`（C-F03）不由 D8 消费为验证结果。
- **联合评审分歧点**（需主控组织 A/B/C 与项目所有者拍板）：
  1. 旧 ID 兼容 301 vs 410（DEC-002）——影响 D2 迁移与 Web 旧链接。
  2. X-ML-Source 新增字段与否、字段名与兼容性（DEC-007）——影响 D7/D8 对外契约。
  3. Node/Endpoint 资源切分与 ID 暴露粒度（DEC-001/002）——影响全部 API 路径与冲突响应字段。
  4. 合并向导的"逐项确认"在 UI 上如何呈现，但必须服从 D6/D8 已冻结的冲突拒绝行为（先行为后界面）。

### 文档末尾状态声明

- 本文为 **PROPOSED 层产物**：API-001~API-012 与本文涉及的 DEC-006/DEC-007 对外契约部分均为提案。
- 相关 DEC（DEC-001/002/003/004/005/006/007/009/010）保持 **OPEN 或 PROPOSED**，未经联合评审与项目所有者逐项批准不得进入 REVIEWED/APPROVED。
- **未裁定批准**：本文不含任何已批准设计结论；不得作为 G2 实施依据。
