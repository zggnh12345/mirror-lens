# D1 — Node / Endpoint 数据模型（原始 G1-2 产物层级：PROPOSED，Agent A）

- 文档性质：**专项设计文档**。DEC-001 已由项目所有者批准采用 A（`sources.id` 保留为 Logical Node，新增 `source_endpoints`）；本文件按该定案承载方案与依据。本文只提出/记录方案，不自行裁定或批准任何 DEC，未获批准的 DEC 仍须由项目所有者裁定。
- 冻结基线：任务书 commit `1f72046f272b85e3551765f6a9647d6756d9ab18` / blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` / Schema 唯一权威 `internal/store/schema/canonical.sql`（基线 SHA `7a3985ca…` 版本）。
- 输入依据：`G1-EXECUTION-PLAN.md` §2/§3/§4/§5.3/§7/§8/§9；`review/architecture-review.md`（G1-1 中立结论）；G0 `VERIFY-MATRIX.md`、`OPEN-ITEMS.md`、`a-p0.md`、`a-rest.md`、`b.md`；冻结任务书 §4.1/§4.2/§4.5/§5.6/§9.4/§9.5/§9.7/§24.5。
- 规则前缀：本文规则统一使用 `DM-xxx`（数据模型域），不使用 `DB-`/`SC-`/`CO-`/`AC-` 等其它域前缀。迁移执行规则见 `D2-database-schema-migration.md`（`DB-xxx`）。
- 中立性声明：本文对方案 A（§4.1 保留 `sources` 为 Node、新增 Endpoint 子表）与方案 B（§4.2 `sources` 转 Endpoint、新增 Logical Node 父表）给出**对等的双轨映射**；"先列 A 再列 B"只是书写顺序，不构成推荐或预绑定。

---

## 1. 设计目标

**解决什么**

1. 把当前"一个 Source = 一个地址 = 一个投票者"的单层身份，改造成**四层模型**：Logical Node（逻辑/共识身份）/ Registry Host（Realm、能力、信任映射、Host 代次）/ Endpoint（网络入口，带独立 ID 与代次）/ 代次与状态维度（node_gen、endpoint_gen、policy_gen、host_gen、Round/Ticket）。`G0 A-F08`（`a-rest.md §3.3`）已证 `internal/endpoint.Endpoint` 是仅含 scheme/host/port 的值对象、无 DB ID，不能直接当持久化实体。
2. 回答 `sources.id` 同时承担的四种角色在目标模型中各归谁：共识投票身份、并发任务槽位、可信映射归属、健康历史归属（DM-002~DM-005，§3.2）。
3. 给出 `sources` 全部 26 个物理列的逐字段归类（Node 级 / Endpoint 级 / 投影），并冻结 `base_url UNIQUE` 的替代唯一键与"不同 Node 能否共享同一 Origin"的裁定（DM-007~DM-010，§3.4/§3.5）。
4. 冻结第一裁定项：**同一 Node 的两个 Endpoint 面对同一 Registry Host 时，Realm 策略 / 能力 / 可信映射是共用一行还是各一行**（DM-006，§3.3）。
5. 为 D2 的 14 表迁移、D3/D4 的状态机与并发、D6/D7/D8 的安全与缓存提供唯一身份语义。

**不解决什么**

- DEC-001 已批准方案 A；本文不重新裁定该项已批准选择。
- 不定义 Node/Endpoint 生命周期状态机细节（D3）、Round 投票分母与提交权算法（D4/D5）、HTTP 授权与缓存键实现（D6/D7/D8）、迁移 SQL 序列与故障注入（D2）。
- 不修改生产代码、Schema、数据库、G0 证据、冻结任务书与 G1 计划书。
- 不提供"运行时双轨兼容期"：本文的别名/投影是永久映射数据，不是可写双轨（与计划书 §9.3.1 双轨三定义一致）。

---

## 2. G0 现状事实（证据编号 + 代码锚点）

| 事实 | G0 证据编号 | 代码/Schema 锚点 | 结论 |
| --- | --- | --- | --- |
| `sources` 有 26 个业务列，`base_url UNIQUE`；同一 Origin 的 `https://h` 与 `https://h:443` 可同时入库 | A-F01（P0，成立） | `canonical.sql:32-60`（`:59 UNIQUE(base_url)`）；`store.go:446-456 ByURL`、`458-537 AddSource`（`INSERT OR IGNORE`+`RowsAffected==0→ErrExists`）；`api.go:643/683-713 normalizeURL`（不补默认端口、不归一大小写）；`discover.go:69`/`seed.go:56`（`"https://"+host`）；`a-p0.md §A-F01` | 唯一约束拦不住规范化等价；无 origin 列/索引 |
| `sources.id` 同时被投票、槽位、信任映射、健康历史引用 | A-F01/A-F02/A-F07，B-02/B-03/B-04/B-05 | `round_lifecycle.go:45-66 members[sourceID]`（B-02 覆盖写）；`coord.go:247-284 commitIfRoundValid`、`289-293 epochSnapshot`；`store.go:1245-1254 sourceDeleteSQL`；`canonical.sql:64-105/258-303/381-389`；`b.md §B-02~B-05` | 四角色耦合在一个整数列上，拆层必须逐项归属 |
| 9 张 `source_id` 表带 `ON DELETE CASCADE`，5 张无 FK；删 `sources` 行 9 张全丢、5 张保留 | A-F02（P0，成立） | `canonical.sql:64/77/96/173/192/201/258/278/289`（CASCADE）与 `:117/247/267/326/381`（无 FK）；`store.go:1245-1254`；`a-p0.md §A-F02` 实测输出（9 lost / 5 retained） | 迁移中"先改挂再删旧行"是硬顺序 |
| `ChangeEndpoint` 是破坏性替换（改地址 + 删全部 Realm 策略 + 删全部 checks + 重置 caps） | A-F03（P0，成立） | `host.go:201-258`（`:235 UPDATE base_url`、`:239 DELETE policy`、`:251 DELETE checks`）；`manage.go:44-112`；`hubcommit.go:152-153 BaseURLSnapshot`；`a-p0.md §A-F03` | 不能直接包装成 `UpdateEndpoint` |
| 15 列带网络/探测语义；任务书 §5.6 要求逐字段裁定；`srcCols` 仅读 17 列 | A-F07（部分成立） | `canonical.sql:32-60`；`store.go:238 srcCols`；`a-rest.md §3.2`；任务书 §5.6（1199-1238） | 状态类必须重算、不得复制 |
| `Endpoint` 值对象无 ID/代次/健康/生命周期，`checks` 无 `endpoint_id` | A-F08（成立） | `endpoint.go:1-10/45-51/63-108`；`canonical.sql:173-190`；`a-rest.md §3.3`；任务书 §9.4 R1-06（1932） | 持久化实体必须另建并显式持有 ID/generation/health/lifecycle |
| 双层代次不存在；Round 成员按 sourceID 覆盖；提交权无一次性位 | B-02/B-03/B-04（成立） | `round_lifecycle.go:59`；`coord.go:247-293`；`b.md` | 身份模型必须给 Node/Endpoint 两个代次载体 |
| ARCH review 中立结论：A/B 都能解决身份冲突，落点不同；未预选 | G1-1 | `review/architecture-review.md §3.1~§3.5/§5/§7` | 本文沿用中立比较，不把 A 或 B 写成既定答案 |

---

## 3. 目标模型

### 3.1 四层结构（不是两层）

| 层 | 承载物（逻辑名，非最终 Schema 定案） | 权威键（提案） | 主要职责 | 相关规则 |
| --- | --- | --- | --- | --- |
| L1 Logical Node | A：`sources` 行（去 `base_url UNIQUE` 后）；B：新增 `logical_nodes` 行 | `node_id` | 共识投票单位、管理身份、用户可见名称、Node 聚合状态（投影） | DM-001/002/011 |
| L2 Registry Host | `source_realm_policy` / `source_host_caps` / `trusted_source_mappings` / `trusted_mapping_generation` / `registry_host_gen` / `registry_host_recovery` | `(node_id, host)` + `host` 级代次表 | Realm、能力、信任映射、Host 恢复代次；**同一 Node 多 Endpoint 共享** | DM-006/012/013 |
| L3 Endpoint（持久化实体，非值对象） | A：新增 `source_endpoints`；B：`sources` 复用为 Endpoint + 新增 `logical_nodes` | `endpoint_id`，业务唯一键 `(node_id, normalized_origin, endpoint_variant)` | 网络入口、pin 系字段、Endpoint 代次/健康/探测历史 | DM-007/008/014 |
| L4 代次与状态维度 | Node/Endpoint generation、policy_gen、host_gen、Round/Ticket/attempt | `(node_id,node_gen)`、`(endpoint_id,endpoint_gen)`、`(node_id,host,policy_gen)`、`(host,gen)` | 失效判定、一次性提交、旧任务拒绝 | DM-015/016；细节交 D3/D4 |

`internal/endpoint.Endpoint` 继续作为**地址值对象**仅做解析/规范化；持久化实体在代码中另命名（`SourceEndpoint`/`EndpointRow`），不得把值对象直接写库（DM-014，依据 A-F08、任务书 §3.5）。

### 3.2 `sources.id` 四角色的归属（第一必答题，A/B 分别回答）

| 角色 | 方案 A（保留 `sources` 为 Node） | 方案 B（`sources` 转 Endpoint + 新父表） | 共同不变量 | 规则 |
| --- | --- | --- | --- | --- |
| ① 共识投票身份 | `node_id := sources.id`（旧 ID 直接作为稳定投票键）；投票键永不取 `endpoint_id` | `node_id := logical_nodes.id`（新分配）；旧 `sources.id` 只作 `legacy_source_id`/Endpoint ID，**不得**作投票键；须按 `node_id` 聚合保证一 Node 一票（任务书 §4.2:877） | 一个 Node 每 Round 至多一票；Endpoint 数增加不改变分母 | DM-002 |
| ② 并发任务槽位 | Node 配额槽 = `sources.id`；网络尝试子槽 = `endpoint_id`；票据绑定 `(node_id,endpoint_id,node_gen,endpoint_gen,round_id)` | Node 配额槽 = `logical_nodes.id`；网络尝试子槽 = 旧 `sources.id` 转成的 `endpoint_id`；票据同样绑定双 ID 双代次 | 槽位所有权在 Node 层；取消/失效由 D3/D4 定义；不得以 Endpoint 代次校验 Node 级提交 | DM-003 |
| ③ 可信映射归属 | 权威归属 `(node_id, host)` = `(sources.id, host)`；旧 `trusted_source_mappings` 行不删不并集 | 权威归属 `(node_id, host)` = `(logical_nodes.id, host)`；旧 `(source_id,host)` 行先改挂到 `node_id`，旧 ID 留 `legacy_source_id` 审计列 | 禁止把多 Endpoint 的信任简单 OR；冲突中止迁移；Host 级代次独立 | DM-004/006 |
| ④ 健康历史归属 | Endpoint 健康行以 `endpoint_id` 为归属；Node 健康是**投影**（由 D5 聚合重算，不反向写回）；归档/事件/审计保留不可变 `legacy_source_id` | 同左；旧 `sources.id` 成为 Endpoint 身份，历史行归属初始 Endpoint，不复制到后加 Endpoint | 历史原始主体不被改写；禁止把旧成功样本复制给无真实探测的新 Endpoint（任务书 §9.4） | DM-005 |

**永久身份别名**： proposal 为增加 `source_id_aliases(legacy_source_id, node_id, endpoint_id, kind, created_at)`（可唯一索引 `legacy_source_id`），A 下 `legacy_source_id == node_id`、B 下 `legacy_source_id == endpoint_id` 且 `node_id` 为新父表 ID。别名表是迁移产出的**永久身份映射数据**，供旧 API ID 解析与审计查询，不构成可写兼容层（DM-017）。该表是否独立建表/合并进各实体表仍是 OPEN（联合评审拍板）。

### 3.3 第一裁定项：同 Node 两 Endpoint × 同一 Host（提案）

**提案：共用一行（Node×Host 级），不是每 Endpoint 一行。** 具体：

- Realm 策略 `source_realm_policy`：唯一键由 `(source_id,host)` → `(node_id,host)`；同 Node 两 Endpoint 对 `ghcr.io` 只有一行 `primary_realm/extra_realms/policy_gen`。
- 能力 `source_host_caps`：唯一键 `(node_id,host)`；能力是 Registry Host 判定，不是某个网络入口的判定（依据 3.5.14c 注释、`a-p0.md §A-F02`）。
- 可信映射 `trusted_source_mappings`：主键 `(registry_host,node_id)`；Host 可对应多个 Node，禁止跨 Endpoint 并集。
- A 下旧行 `(old_source_id,host)` 直接改名为 `(node_id,host)`，天然共用；B 下若两个旧 Source 行归属同一 `node_id` 且同一 `host`：**内容一致才折叠为一行**（在 `source_id_aliases` 保留两个旧 ID 的溯源），内容冲突（不同 `primary_realm`/`enabled`/`priority`）则**事务中止**，不得任选其一或并集。

拒绝"每 Endpoint 一行"的理由：会让同 Node 两 Endpoint 各自持有独立 Realm/信任，破坏"一 Node 一票、一 Node 一授权主体"并使 D6 的凭据隔离边界与 Node 级授权冲突；且 `ChangeEndpoint`（A-F03）当前删除 Node 全部策略的缺陷无法在 Endpoint 级表中被修正。此项仍属 DEC-001/DEC-003 的联合评审范围。

### 3.4 `sources` 26 列逐字段归类表（Node 级 / Endpoint 级 / 投影）

类别定义：**Node**=权威值存于 Node 实体；**Endpoint**=权威值存于 Endpoint 实体；**投影**=由其它权威行重算/派生，**不作为权威写入、不反向写回**。迁移旧值的处理见 D2 §3.4 与 §5。

| # | 旧列 | 类别 A | 类别 B | 目标落点（A/B 共同语义） | 依据/说明 |
| --- | --- | --- | --- | --- | --- |
| 1 | `id` | Node | Endpoint | A：`node_id=sources.id`；B：`endpoint_id=旧 sources.id`，新 `node_id` 来自 `logical_nodes`；另建 `source_id_aliases` | 四角色映射见 §3.2；任务书 §5.6 `id` 行、§24.5 未预绑定 |
| 2 | `base_url` | Endpoint | Endpoint | 规范化为 `normalized_origin` + `endpoint_variant` 落到初始 Endpoint；`name` 另存 Node 展示名；Node 不持有地址 | A-F01；任务书 §9.5"不得把 base_url 当 Node 身份" |
| 3 | `name` | Node | Node | Node 展示名（冲突时用户确认，不自动拼合） | §5.6 |
| 4 | `site_name` | Node | Node | Node 站点名 | §5.6 |
| 5 | `origin` | Node | Node | `node.provenance`，**不是** Endpoint Origin，不参与唯一键 | §5.6 明确 Source Provenance；C-F01 枚举校验交 D6 |
| 6 | `enabled` | Node（Endpoint 有效态为投影） | Node（Endpoint 有效态为投影） | Node 权威开关；Endpoint 有效态 = Node.enabled ∧ Endpoint.enabled，由 D3 投影 | §5.6"Node+Endpoint"；避免两个独立开关互相覆盖 |
| 7 | `status` | 投影 | 投影 | Node 状态由 D5 聚合重算；旧值不复制；Endpoint 状态独立存于 Endpoint 实体 | §5.6；A-F07；DEC-010 反向写回禁止 |
| 8 | `note` | Node | Node | Node 备注 | §5.6 |
| 9 | `github_cap` | Node | Node | Node 默认能力；运行时 Host 能力以 `source_host_caps` 为权威（旧值不写回 Host 表） | §5.6"Node 或 Host"；3.5.14c |
| 10 | `git_cap` | Node | Node | 同 #9 | 同上 |
| 11 | `status_at` | 投影 | 投影 | 随 Node 聚合状态重算 | §5.6 |
| 12 | `status_reason` | 投影 | 投影 | 随 Node 聚合状态重算 | §5.6 |
| 13 | `probe_at` | 投影 | 投影 | Node 最近探测时间由 Endpoint 探测历史派生；Endpoint 侧另存自身 `probe_at` | §5.6；`pin_at` 才是 Endpoint 权威时间戳 |
| 14 | `created_at` | Node | Node | 取最早创建时间 | §5.6 |
| 15 | `group_id` | Node | Node | Node 分组（冲突用户选择） | §5.6 |
| 16 | `preferred` | Node | Node | 一个 Node 至多一个 preferred；冲突中止/用户选择，不得双首选 | §5.6 硬规则 |
| 17 | `trusted` | 投影 | 投影 | 由 `trusted_source_mappings`（Node×Host）派生；旧 `sources.trusted` 不迁移为新权威位、禁止 OR 合并 | §5.6 硬规则；任务书 §9.7 规则 1 |
| 18 | `range_at` | Endpoint | Endpoint | 探测入口产生的范围时间戳存初始 Endpoint；Node 只投影最近值 | §5.6 待裁定项，本文 PROPOSED 归 Endpoint，联合评审可推翻 |
| 19 | `range_cap` | Endpoint | Endpoint | 同 #18，冲突逐 Endpoint 确认 | 同上 |
| 20 | `pin_state` | Endpoint | Endpoint | 迁到对应 Endpoint | §5.6 / a-rest.md §3.2 |
| 21 | `pin_ipv4` | Endpoint | Endpoint | 迁到对应 Endpoint；参与 `endpoint_variant` 计算 | 同上 |
| 22 | `pin_host` | Endpoint | Endpoint | 迁到对应 Endpoint；参与 `endpoint_variant` 计算 | 同上 |
| 23 | `pin_confirmed_at` | Endpoint | Endpoint | 迁到对应 Endpoint | 同上 |
| 24 | `pin_grace_until` | Endpoint | Endpoint | 迁到对应 Endpoint | 同上 |
| 25 | `pin_ipv6` | Endpoint | Endpoint | 迁到对应 Endpoint；参与 `endpoint_variant` 计算 | 同上 |
| 26 | `pin_at` | Endpoint | Endpoint | 迁到对应 Endpoint | 同上 |

统计校验（按 26 行字段表逐行计数，A/B 分列）：
- 类别 A：Node 11 列（#1/3/4/5/6/8/9/10/14/15/16）、Endpoint 10 列（#2/18/19 + 7 个 pin_* 字段 #20~26）、投影 5 列（#7/11/12/13/17），合计 26。
- 类别 B：Node 10 列（#1 `id` 归 Endpoint）、Endpoint 11 列（#2/18/19 + 7 个 pin_* + #1）、投影 5 列（#7/11/12/13/17），合计 26。
- `id` 在 A 归 Node、在 B 归 Endpoint；投影列不含 #1B。两类计数均以表内每行类别 A/B 两列为准，不存在"待定义"单元格。#18/#19 的归属为本文 PROPOSED，仍列作 OPEN 分歧点交联合评审。

### 3.5 `base_url UNIQUE` 替代与跨 Node 同 Origin 裁定（提案）

**提案：允许不同 Node 共享同一规范化 Origin；禁止同一 Node 内重复 variant。** 唯一键改为

```
UNIQUE (node_id, normalized_origin, endpoint_variant)
```

- `normalized_origin`：scheme 小写、host 小写、显式端口（`https://h` ≡ `https://h:443`）、去尾 `/`、路径按协议规则保留；与 `api.normalizeURL` 的展示字符串分离（A-F01 证据：当前两写法可同时入库）。
- `endpoint_variant`：由 pin 系字段导出的入口变体（`ipv4` / `ipv6` / `host` / `default`），使同 Node 的 IPv4/IPv6 两个 Endpoint 即使 Origin 相同也能并存。
- 跨 Node 相同 Origin 合法：查询入口（如 `ByURL`）必须返回**候选集合**并要求 Node 上下文，不再把 URL 当全局身份；`UNIQUE(base_url)` 必须删除并通过 §9.3.1 单事务原地重建（D2 DB-007）。
- 拒绝"全局 `UNIQUE(normalized_origin)`"：会禁止不同用户/不同 Node 指向同一公开 Registry，且 `discover`/`Seed` 的去重语义无法表达；拒绝"把唯一约束直接下移到 `source_endpoints.base_url`"：同 Node 两 Endpoint 仍被原始文本唯一键挡住（architecture-review §3.1 反例）。

### 3.6 代次维度（模型侧，算法交 D3/D4）

| 代次 | 归属 | 触发递增（模型侧） | 消费方 |
| --- | --- | --- | --- |
| `node_gen` | Node | Node 级身份/授权关系变化、Endpoint 集合结构性变化（具体由 D3 冻结） | Node 槽位失效、Node 提交守卫 |
| `endpoint_gen` | Endpoint | Endpoint 地址/pin 变更、Endpoint 删除/重建 | 旧网络任务失效、D7 `.part` 隔离 |
| `policy_gen` | `(node_id,host)` | Realm/能力/信任映射变化（同事务递增） | 票据 Host 层校验 |
| `host_gen` | `host` | `trusted_mapping_generation` / `registry_host_gen` 变化 | 跨 Node Host 级失效 |
| Round/Ticket/attempt | 运行时 | D4/D5 | 一次性提交权 `CommitCount(Round,Node)≤1` |

两套代次不可互替：只用 `endpoint_gen` 校验 Node 提交会放行"Node 整体状态变化后的旧结果"，只用 `node_gen` 会放行"改址 Endpoint 的迟到结果"（b.md B-04 结论）。

---

## 4. 规则定义

| 编号 | 规则 | 依据 | A/B 适用性 |
| --- | --- | --- | --- |
| DM-001 | 目标系统只存在四层：Logical Node / Registry Host / Endpoint / 代次状态维度；禁止把 Node 与 Endpoint 压成同一层。 | 任务书 §0.1/§0.2/§3.5；A-F08 | 两者 |
| DM-002 | 共识投票身份 = `node_id`；任何投票/分母/提交权实现不得以 `endpoint_id` 或旧 Endpoint 身份为键。 | A-F01/B-02；任务书 §4.2:877 | A：`sources.id`；B：`logical_nodes.id` |
| DM-003 | 并发任务槽位以 Node 为单位持有，Endpoint 仅作网络尝试子槽；票据必须同时绑定双 ID 与双代次。 | B-03/B-04/B-06；`coord.go` | 两者 |
| DM-004 | 可信映射归属 `(node_id, host)`；多 Endpoint 不各自持有映射，禁止并集/OR。 | A-F02；任务书 §9.7 规则 1 | 两者 |
| DM-005 | 健康历史归属初始 Endpoint；Node 健康为投影、不反向写回；归档/审计保留不可变 `legacy_source_id`。 | B-05；任务书 §9.4；DEC-010 边界 | 两者 |
| DM-006 | 同 Node 两 Endpoint 对同一 Host 的 Realm/能力/信任映射共用一行 `(node_id,host)`；内容冲突中止，不合并。 | A-F02；§3.3 提案 | 两者 |
| DM-007 | 端点业务唯一键为 `(node_id, normalized_origin, endpoint_variant)`；`base_url UNIQUE` 必须删除。 | A-F01；§3.5 提案 | 两者 |
| DM-008 | 不同 Node 允许共享同一规范化 Origin；按 URL 反查必须返回候选集合并要求 Node 上下文。 | §3.5 提案；A-F01/R-01 | 两者 |
| DM-009 | `internal/endpoint.Endpoint` 永远只是地址值对象，禁止为其增加 DB ID/健康/生命周期。 | A-F08；任务书 §3.5 | 两者 |
| DM-010 | 持久化 Endpoint 实体必须显式持有 `endpoint_id`、`endpoint_gen`、健康状态和生命周期。 | A-F08；任务书 §9.4 R1-06 | 两者 |
| DM-011 | `sources.id` 的四角色按 §3.2 逐项映射；任何表/函数不得继续把单一 `source_id` 同时当四种身份使用。 | A-F07/DEC-002 | A：Node；B：Endpoint+新 Node |
| DM-012 | Host 级表（`trusted_mapping_generation`/`registry_host_gen`）按 Host 维护代次，不随 Node/Endpoint 数量复制。 | canonical.sql:111/152；A-F02 | 两者 |
| DM-013 | `ChangeEndpoint` 的破坏性语义不得平移为新模型 Endpoint 更新；地址变更必须按 D3（DEC-009）重新定义。 | A-F03；`host.go:201-258` | 两者 |
| DM-014 | `sources` 26 列按 §3.4 逐字段归类；投影列禁止作为权威写入或回填源。 | A-F07；任务书 §5.6/§9.5 | 两者 |
| DM-015 | `status/status_at/status_reason/probe_at/trusted` 必须重算，不得从旧行复制成新权威值。 | §3.4；任务书 §5.6 | 两者 |
| DM-016 | `pin_*` 七列与 `range_at/range_cap` 归 Endpoint；`origin` 归 Node 且不是 Endpoint Origin。 | §3.4；a-rest.md §3.2 | 两者（range 仍 OPEN） |
| DM-017 | 旧 ID 通过 `source_id_aliases` 永久映射到 Node/Endpoint；别名不是可写兼容层，迁移后无双轨。 | 任务书 §4.5 M2/§9.3.1 双轨定义 | 两者 |
| DM-018 | Endpoint 切换 A→B 时不得复用 A 的凭据、健康、探测历史或 `.part`；必须新建 Endpoint 身份并使旧票据失效。 | A-F03；C-F02/C-F03 交 D6/D7 | 两者 |

---

## 5. 状态转换（模型侧；完整状态机见 D3）

每行格式：前态 → 事件 → 后态 → 数据变化 → 代次变化 → 任务失效 → 通知。

| 前态 | 事件 | 后态 | 数据变化 | 代次变化 | 任务失效 | 通知 |
| --- | --- | --- | --- | --- | --- | --- |
| （无 Node） | 创建 Node + 初始 Endpoint（迁移或新增） | Node active / Endpoint pending | 建 `node_id`、`endpoint_id`、`source_id_aliases`；`base_url` 归一化为 `normalized_origin`/variant；`pin_*` 落 Endpoint；投影列初始化为派生值 | `node_gen=1`、`endpoint_gen=1` | 无旧任务 | D8 资源创建事件 |
| Node active / Endpoint usable | 新增同 Origin 的另一 variant Endpoint | Node 不变 / 新 Endpoint pending | 只加 Endpoint 行；Node×Host 的 Realm/能力/信任映射**不新增行**（DM-006） | `endpoint_gen=1`；`node_gen` 是否递增由 D3 定义（OPEN） | 旧票据仍按绑定 Endpoint 判定；新 Endpoint 独立探测 | D8 Endpoint 列表更新 |
| Endpoint usable | Endpoint 删除 | Node 保留 / Endpoint tombstone 或删除（D3 定） | Endpoint 健康/历史随 Endpoint 归属处理；Node×Host 映射行**不得**被级联删除 | `endpoint_gen++`（或 tombstone），Node 侧投影重算 | 绑定该 Endpoint 的票据失效；Node 投票权不变 | D8 删除事件 |
| Endpoint usable | Endpoint A 切换到 B（地址或 variant 变化） | Endpoint A retired + Endpoint B pending（提案） | 新建 B 身份与历史空壳；A 的凭据/历史/`.part` 不迁移；Node×Host 授权保持 | A.gen 失效，B.gen=1；Node 侧不变 | A 的在途任务按 `(endpoint_id,endpoint_gen)` 拒绝；D5 不把 A 健康复制到 B | D8 切换事件 |
| Node active | Host 绑定/Realm/信任变更 | Node active | `(node_id,host)` 单行更新；审计只增不改 | `policy_gen++` 与/或 `host_gen++` 同事务 | 携带旧 `policy_gen` 的票据失效 | D6/D8 授权变更 |
| 迁移前旧库 | 单事务迁移提交（D2） | 迁移后目标库 | 按 §3.2/§3.4/§3.5 映射；无中间态 | 新 ID 从 1 起但遵守 R-09（见 D2） | 迁移窗口停服，无在途任务 | 解除维护状态后才允许启动服务 |

---

## 6. 事务边界

1. **模型不变量必须同事务落地**：Node 身份创建、`source_id_aliases`、Endpoint 初始行、26 列字段拆分、Node×Host 映射改挂、R-09 序列恢复、`schema_meta` 更新属于 D2 定义的**同一个 `BEGIN IMMEDIATE` 事务**；拆分到多事务即违反计划书 §9.3.1。
2. **运行时 Endpoint 新增/删除/切换**：Endpoint 行、其代次、其健康行、`source_id_aliases`（如新增）、审计事件必须在同一事务；**禁止**先删 Endpoint 行再异步清映射或先清映射再删行。
3. **Node×Host 映射与代次同事务**：Realm/能力/信任任一变更与 `policy_gen`/`host_gen` 递增同事务，避免票据用旧代次提交。
4. **投影禁止事务外写**：`status/status_at/status_reason/probe_at/trusted` 只能由聚合逻辑在事务内重算；任何写路径直接写这些列为权威值都违反 DM-015。
5. **无兼容期**：迁移事务提交后不存在"旧 `sources.id` 既是 Node 又是 Endpoint"的双解释；别名表只读用于解析。
6. **禁止在迁移事务外**执行任何 DDL、回填、`PRAGMA foreign_keys` 切换、schema_hash/Verify（具体见 D2 DB-011~DB-014）。

---

## 7. 并发语义（模型侧）

| 竞争场景 | 胜出/失效规则 | 模型载体 |
| --- | --- | --- |
| 同 Node 两 Endpoint 同时提交结果 | 至多一票胜出；按 `node_id` 去重（DM-002），第二票不得增加分母或写入 | Node 投票键 + D4 `CommitCount(Round,Node)≤1` |
| 同票据重复提交 | 第二次写入被拒（一次性提交权由 D4 冻结），模型只保证票据绑定双 ID 双代次 | `(node_id,endpoint_id,node_gen,endpoint_gen,round_id)` |
| Node 参与集合中途变化 | 分母按 Round 冻结快照；模型不提供"按当前 Endpoint 集合动态算分母"的字段 | Round snapshot（D4/D5） |
| Endpoint 修改期间旧任务返回 | 旧票据因 `endpoint_gen` 不匹配失效；Node 级提交仍校验 `node_gen`，二者不可互替（DM-003/DM-016） | 双代次 |
| Endpoint 删除与 Node×Host 映射更新竞争 | 删除 Endpoint 不得删除共享映射行；映射更新以 `(node_id,host)` 为锁粒度 | DM-006 单行共享 |
| Node 全部 Endpoint 失效 | Node 聚合状态由 D5 按冻结规则计算；模型禁止把"无 Endpoint"写回为某个 Endpoint 状态 | DM-005 投影 |

---

## 8. 失败处理与反例场景

### 8.0 失败处理（模型视角）

模型视角的失败处理原则；具体事务序列与故障注入见 D2 §6/§5.2/§8.2~8.4，运行时代次失效与重试仲裁见 D3/D4。

| 失败类型 | 模型侧处理 | 不变量 | 依据 |
| --- | --- | --- | --- |
| 超时（运行时 Endpoint 探测/切换） | 旧票据因 `endpoint_gen` 失配失效；超时不写权威投影列（`status/trusted` 等），由 D5 聚合逻辑按冻结规则重算 | 投影只读、不产生双权威 | DM-015、DM-016；D5 |
| 崩溃（进程中途终止） | 运行时的身份/映射变更必须已在同一事务提交；崩溃点前后只允许"全有/全无"，禁止半建 Endpoint/半改映射 | 无中间态、无孤儿映射行 | D2 DB-013；本文件 §6 |
| 回滚（迁移或运行事务失败） | 迁移事务整笔回滚到迁移前库；运行时 Endpoint 新增/删除/切换整笔回滚，`source_id_aliases` 与 Endpoint 行同生共死 | 不变量 §6.1~6.6 全部保持 | D2 §5.2；R-09 失败分支 |
| 重试 | 重试必须重新读取双代次 `(node_gen,endpoint_gen)`；旧代次票据重试一律拒绝，不做幂等吞掉 | 代次单调递增、一次性提交权 | D4 CC 一次性仲裁；DM-003 |

### 8.1~8.6 反例场景（每项均含：初始数据 / 操作顺序 / 预期结果 / 不变量 / 测试方法 / 验收条件）

### 8.1 删旧行级联（数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 方案 B 下两个旧 Source 行 `s1,s2` 归属同一 `node_id=N`；9 张 CASCADE 表各有 `s1` 的历史/策略/健康行；5 张无 FK 表各有 `s1` 审计行。 |
| 操作顺序 | 迁移时为建立父表先 `DELETE FROM sources WHERE id=s1`，期望保留 `s2` 作为 Endpoint。 |
| 预期结果 | 该操作被模型禁止（DM-004/DM-005/DM-011）：必须先把 9 张表 `source_id` 改挂到 `node_id=N`/`endpoint_id`，再处理旧行；若有无法映射行则中止迁移。 |
| 必须保持的不变量 | 历史原始主体不丢失；9 张表行数只增不无故减少；`source_id_aliases` 覆盖每个旧 ID。 |
| 测试方法 | 在副本库按 G0 `a-p0.md §A-F02` 的 14 表桩数据执行"错误顺序"与"正确顺序"两组，逐表比对迁移前后行数/主键。 |
| 验收条件 | 错误顺序在提交前被外键/行数校验拦住并整笔回滚；正确顺序下 9 张表无丢失、5 张无 FK 表无改写；用例登记到 `acceptance/migration-failure-matrix.md`（编号由 G1-4 分配）。 |

### 8.2 迁移中途 SQL 失败（数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 一个 Node + 两个 Endpoint 的合法旧库；26 列均有代表性取值（含两写法同 Origin）。 |
| 操作顺序 | 在同一事务内执行字段拆分；在 `trusted_source_mappings` 改挂步骤注入 SQL 错误。 |
| 预期结果 | 整笔回滚，旧库仍是迁移前完整版本；不存在"Node 已建、Endpoint 未建"的可观察状态。 |
| 必须保持的不变量 | DM-001/DM-011/DM-014 的模型不变量要么全部成立，要么全部未生效；别名表不出现半映射。 |
| 测试方法 | 故障注入点"主键映射校验失败/索引创建失败"（任务书 §9.3.1:1888）后重开库按 §2 锚点逐表断言。 |
| 验收条件 | 回滚后 `schema_meta` 仍为旧版本，模型关系与迁移前逐字节一致；无残留新表/新列。 |

### 8.3 迁移进程被杀（数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 同 8.2，含 `source_id_aliases` 待写入行。 |
| 操作顺序 | 迁移事务进行到"Endpoint 初始行复制中途"用 `SIGKILL` 终止进程，重启后重新打开库。 |
| 预期结果 | 数据库恢复到完整旧版本；重启后的应用不会看到半拆分的 Node/Endpoint 模型。 |
| 必须保持的不变量 | 四层模型无中间态；别名映射原子；旧库可正常启动（schema 三重校验通过）。 |
| 测试方法 | 真实杀进程（非主动 `ROLLBACK` 模拟），重复 3 次，检查 `schema_meta` 与 26 列旧值。 |
| 验收条件 | 三次均读到旧版本且无新表残留；G0 R-03 场景 (a) 通过；证据写入 `acceptance/migration-failure-matrix.md`。 |

### 8.4 WAL 模式迁移（数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 旧库 `journal_mode=WAL`，含未 checkpoint 的 WAL 帧。 |
| 操作顺序 | 停服后按 D2 的 `VACUUM INTO` 备份，再单事务迁移；迁移中不切换 journal_mode。 |
| 预期结果 | 备份可打开且包含完整 26 列数据；迁移后模型映射完整，原 WAL 未被当作第二数据轨道。 |
| 必须保持的不变量 | 禁止 staging/ATTACH/文件原子发布替代事务；备份只作灾难恢复，不是模型来源。 |
| 测试方法 | 备份文件独立打开做 `PRAGMA integrity_check` + 逐表行数比对；迁移后按 §3.4 抽样字段断言。 |
| 验收条件 | 备份校验通过；迁移后无 WAL 残留导致的"旧模型读缓存"；G0 CASE 10 结论被遵循。 |

### 8.5 最大 ID 被删除后迁移（R-09，数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 旧库曾分配 `sources.id=100`，该行已删除，当前 `max(id)=99`；`trusted_mapping_audit` 等 AUTOINCREMENT 表各有历史 ID。 |
| 操作顺序 | 执行迁移（含 D2 DB-016 序列恢复），迁移后新增一个 Node/Endpoint。 |
| 预期结果 | 新记录不得复用 ID 100；历史审计 `legacy_source_id=100` 仍可解析到别名映射。 |
| 必须保持的不变量 | `seq_new = max(seq_old, max(id)_new)` 覆盖所有 AUTOINCREMENT 表含空表；禁止 SQL NULL 参与。 |
| 测试方法 | 按 D2 §5.2 的序列算法逐表读回 `sqlite_sequence`，再插入新行比对 ID；重点验 `trusted_mapping_audit`。 |
| 验收条件 | 全部 AUTOINCREMENT 表读回值等于等式右值；新增 ID > 100 且无身份混淆。 |

### 8.6 Endpoint A 切换到 B（数据模型视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | Node `N` 有 Endpoint A（`pin_ipv4`、`normalized_origin=O`、`endpoint_gen=1`），已有 checks/健康/凭据/`.part`；同 Node 已有 Host `ghcr.io` 的共享策略行。 |
| 操作顺序 | 将 A 的 `pin_ipv6` 改为新增 Endpoint B 并切换流量；旧 A 在途任务迟到返回。 |
| 预期结果 | B 是独立 Endpoint 身份（新 `endpoint_id`、新 gen、空历史）；A 的凭据/健康/`.part` 不被 B 复用；Node×Host 共享策略行保持单行；旧任务按 `endpoint_gen` 被拒。 |
| 必须保持的不变量 | DM-006/DM-010/DM-018；Node 投票身份不变；D7 缓存键仍由协议身份决定（不直接换 Node/Endpoint ID）。 |
| 测试方法 | 构造 A→B 切换 + 旧票据返回，断言 checks 写入目标、历史归属、策略行数与凭据读取路径。 |
| 验收条件 | B 无 A 的历史健康假象；旧票据零写入；凭据/.part 不串用；D6/D7 联审确认。 |

---

## 9. 兼容策略

1. **老数据**：通过 `source_id_aliases` 永久保留旧 `sources.id` → Node/Endpoint 映射。A 下旧 ID 即 Node ID；B 下旧 ID 即 Endpoint ID 且新 Node ID 可反查。审计/事件/归档中的 `legacy_source_id` 原样保留，不改写历史主体（DM-005/DM-017）。
2. **老 API**：旧 `source` 资源 ID 解析规则为：先查 `source_id_aliases` → 得 `node_id`；对地址级操作再取 `endpoint_id`。不接受"把旧 ID 同时解释为 Node 和 Endpoint"的动态双轨；API 具体状态码/重定向由 D8 定。
3. **旧缓存**：Manifest Cache Key、Blob Digest、RegistryIdentity 保持协议身份，不以 Node/Endpoint ID 替换（任务书 §10.1）；`.part` 隔离由 D7 处理，本文只保证 Endpoint 身份与代次不复用（DM-018）。
4. **无兼容期**：迁移事务提交后只有目标模型可写；不存在新旧 Schema 双读双写窗口。别名表是数据映射，不是运行时兼容层。
5. **退役行**：若采用 M1 保留退役行，必须使用独立状态（如 `retired`）并排除 `CleanupArchived*` 候选（`store.go:990/1083/1178`）；不得复用 `status='archived'`，否则保留期后被删并触发 9 表级联（A-F06）。M1/M2 取舍仍 OPEN（DEC-009 联合）。

---

## 10. 测试规格（引用验收矩阵编号；编号由 G1-4 分配）

| 测试目标 | 对应规则 | 预期验收文件/编号 | 判定方法 |
| --- | --- | --- | --- |
| 四层模型与 `sources.id` 四角色映射 | DM-001/002/003/004/005/011 | `acceptance/compatibility-matrix.md`（旧 ID 解析用例） | 对 A/B 两套映射各建一组断言：投票键、槽位键、信任归属、健康归属逐项核对 |
| 26 列归类无"待定义" | DM-014/015/016 | `acceptance/compatibility-matrix.md`（字段映射用例） | 表内 26 行逐行比对目标落点与类别；投影列无写路径 |
| 同 Node 多 Endpoint 共享 Host 行 | DM-006 | `acceptance/concurrency-counterexamples.md`（两 Endpoint 同时提交） | 建两个 Endpoint+同一 Host，断言策略/能力/信任各仅 1 行；冲突数据必须中止 |
| 跨 Node 同 Origin 合法 | DM-007/008 | `acceptance/compatibility-matrix.md`（Origin 用例） | 两个 Node 用 `https://h` 与 `https://h:443` 同时入库；同 Node 同 variant 重复被拒 |
| 地址变更身份/历史不复用 | DM-013/018 | `acceptance/concurrency-counterexamples.md`（旧任务返回） | 旧票据零写入；B 无 A 历史健康 |
| 删旧行级联防护 | DM-004/005 | `acceptance/migration-failure-matrix.md`（级联用例） | 14 表逐表行数对照；错误顺序被拦 |
| R-09（模型侧 ID 不重用） | DM-017 | `acceptance/migration-failure-matrix.md`（最大 ID 删除用例） | 见 §8.5；覆盖所有 AUTOINCREMENT 表含空表 |
| 与 D2/D3/D5/D6/D7/D8 一致性 | DM-003/005/009/012/015 | `review/cross-module-review.md`（G1-3） | 交叉引用本文 §3.2/§3.3 与 D2 §3 的逐表动作逐条核对 |

---

## 11. 决策记录（DEC-001/002/008/009 已 APPROVED；其余按各 DEC 实际状态）

| DEC | 本文方案要点 | 拒绝/保留的其它方案与理由 | 未决分歧点 |
| --- | --- | --- | --- |
| DEC-001（A/B 数据模型） | **已定案：A（APPROVED）**——`sources.id` 保留为 Logical Node 身份，新增独立 ID 的 `source_endpoints`；B（新增 `logical_nodes`、旧 `sources.id` 转 Endpoint）为未采用的历史备选，保留供审计。 | 拒绝 C1（JSON 多地址列）与 C2（无 Node）依 `review/architecture-review.md §4` 硬约束排除；C3 属范围/成本排除，不在本文另立；B 未被采用见批准记录。 | 无（已批准） |
| DEC-002（`sources.id` 归属） | **已定案（APPROVED，以 DEC-001=A 为前提）**：四角色逐项归属：投票=Logical Node(`sources.id`)；槽位=Node 主槽 + Endpoint 子槽；信任=`(node_id,host)`；健康=Endpoint 历史 + Node 聚合投影；旧 ID 进 `source_id_aliases`，仅追溯/旧 API 兼容，不形成双写双读权威身份。 | 拒绝"单一 `source_id` 继续承担四角色"（A-F07 根因）；拒绝"用 Endpoint ID 作投票键"（一 Node 多票）。 | `source_id_aliases` 独立建表 vs 内嵌（属未决实现设计，不推翻 DEC-002 已批准的四角色归属；其唯一约束、引用关系与生命周期仍受 DEC-003 约束） |
| DEC-003（9 张 CASCADE 表归属） | 同 Node 两 Endpoint 的 Realm/能力/信任映射共用 `(node_id,host)` 一行；历史/指标/健康按 Endpoint 或初始 Endpoint 归属；冲突中止不合并。 | 拒绝"每 Endpoint 一行映射"（破坏 Node 级授权与一 Node 一票）；拒绝"全部改挂 Node ID"（破坏审计原始主体，任务书 §9.7 规则 1）；多旧行折叠同一 `(node_id,host)` 的判定属 B 方案历史备选场景，DEC-001 已选 A，不纳入当前方案。 | `source_health*/breaker_state` 等表 PK 是否加 `endpoint_id` 由 D2 与联合评审定（DEC-003 仍 OPEN） |
| DEC-008（R-09） | 在模型层要求所有 AUTOINCREMENT 表新 ID 不重用历史最大 ID；审计/别名中的 `legacy_source_id` 不随 ID 重用而混淆（精确算法在 D2）。 | 拒绝 `rebuildSequences` 现行的 `DELETE sqlite_sequence` + `max(id)` 重建（A-F05/R-09 证据）。 | 无（已批准）；实施验收按规格验证 |
| DEC-009（关联，非本文主责） | 已定案（APPROVED，关联项，主责 D3）：地址变更 = 旧 Endpoint 退役（tombstone，保留身份/历史）+ 新建独立 ID 的全新 Endpoint；新 Endpoint 不继承健康/探测/`.part`；退役不触发 Node 或其他 Endpoint 级联；Node 身份保持不变；Node×Host 授权继续遵循 DEC-002，按 `(node_id, host)` 独立判定，不作为 Endpoint 属性继承；新 Endpoint 的 Host 不同时，按新 Host 的映射独立判定。 | 拒绝把 `ChangeEndpoint`（A-F03）原样包装为 `UpdateEndpoint`（会删光 Node 策略/checks）；退役行不得用 `archived`。 | 无（身份规则已批准）；generation 归 DEC-004，关联表迁移归 DEC-003（均 OPEN，本文不预设） |

---

## 12. 交叉约束（显式交叉引用）

- **D2**：本文 §3.2/§3.3/§3.4/§3.5 是 D2 逐表迁移动作与 `source_id_aliases`/`endpoint_id`/`node_id` 分布的唯一输入；D2 的 `DB-xxx` 不得给出与本文角色映射冲突的落点；R-09 算法见 D2 §5.2。
- **D3/D4**：Node/Endpoint generation 的载体来自本文 §3.6；本文 §5 的状态转换只是模型侧骨架，具体状态机/锁序/一次性提交由 D3/D4 冻结，须保证 DM-002/003/016 不被推翻。
- **D5**：Node 健康是投影、Endpoint 健康是权威（DM-005），禁止反向写回；聚合分母按 Node 集合（DM-002）。
- **D6**：Realm/凭据隔离以 `(node_id,host)` 共享映射为前提（DM-006）；Endpoint 切换不得复用凭据（DM-018）。
- **D7**：缓存/`.part` 身份不得换成 Node/Endpoint ID；Endpoint 身份与代次用于隔离（DM-018）。
- **D8**：旧 ID 解析走 `source_id_aliases`（DM-017）；按 URL 反查返回候选集合（DM-008）。
- **terminology.md / decision-register.md / G1-EXECUTION-PLAN.md**：术语边界以 `terminology.md` 为准；DEC 状态以 `decision-register.md` 为准；模板/编号/反例/PASS 以计划书 §2/§3/§8/§9 为准。
- **review/architecture-review.md**：A/B 中立比较结论保持不变；本文未引用其 §9.1 映射图示作预绑定（符合任务书 R2-02）。

---

**文件层级声明**：本文件为 G1-2 专项设计产物，状态按 `decision-register.md` 实际记录：DEC-001（A）、DEC-002（四角色拆分）、DEC-008（R-09 精确等式）、DEC-009（tombstone + 新 Endpoint 身份）已由项目所有者批准进入 **APPROVED**；DEC-003 处理意见为暂缓、状态保持 **OPEN**；其余 DEC（004/005/006/007/010/011）按登记表保持 **OPEN**。本文不自行裁定任何未获批准的 DEC，不替代联合评审与项目所有者批准，不构成 G2 实施依据，也未修改任何生产代码、Schema 或数据库。
