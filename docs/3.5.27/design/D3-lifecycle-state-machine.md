# D3 — Node / Endpoint 生命周期与状态机设计（原始 G1-2 产物层级：PROPOSED，Agent B）

- 文档性质：**专项设计文档**。DEC-009（tombstone + 新 Endpoint 身份）已由项目所有者批准，本文件按该定案承载规则与反例；DEC-001=A 亦已批准。本文只提出/记录规则，不自行裁定或批准任何 DEC，未获批准的 OPEN 决策仍须由项目所有者裁定。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（本 worktree HEAD `cd9a6fc…` 以该基线为祖先，未改生产代码/Schema/数据库/G0 证据/冻结任务书）。
- 上游输入：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、b.md、OPEN-ITEMS.md）、`G1-EXECUTION-PLAN.md` §2/§3/§4/§8/§9、`review/architecture-review.md`、`terminology.md`、`decision-register.md`。
- 方案边界：采用 DEC-001 已批准的 A（Node=`sources`，新增 `source_endpoints`）；Endpoint 生命周期采用 DEC-009 已批准的 tombstone + 新 Endpoint 身份（地址变更=旧 Endpoint 退役、新 Endpoint 建立）；DEC-002 已批准的四角色归属按其批准范围同步。DEC-004/005/010 等尚未批准的决策仍保持条件化表述，本文不预选、不补充裁定。

---

## 1. 设计目标

**解决**：把 G0 已核实的单层 Source 生命周期，改造成 Node / Endpoint 两层各自独立、可回滚、可验证的生命周期状态机；使 Endpoint 删除、Endpoint 切换、Node 全部 Endpoint 失效、旧任务迟到返回四类事件在任何 A/B 模型下都有唯一的准入与失效结果，避免"删除 Endpoint 误删 Node 历史"与"旧结果污染新状态"。

**不解决**：
- 不裁定 A/B 数据模型、不裁定 `sources.id` 归属（DEC-001/DEC-002，D1/D2 负责）。
- 不冻结双层健康的取值、聚合函数、持久化位置和反向写回取舍（DEC-010，D5 负责；本文件仅约束生命周期与健康域分离）。
- 不定义 Round 投票/提交权的具体算法（D4/DEC-005）与共识口径（D5/DEC-005）。
- 不写迁移 SQL（D2/DEC-003/DEC-008）、不写认证/缓存/API 规则（D6/D7/D8）。

---

## 2. G0 现状事实

| 编号 | 现状事实 | 证据来源与代码锚点 |
| --- | --- | --- |
| G0-B-04 | 仅单层 `sourceSlot{gen,attempt,inflight,rerun,cancel}`；`roundMember{baseURL,gen}` 只有地址快照 + 单 gen；无 Endpoint ID / Endpoint gen | VERIFY-MATRIX B-04（成立）；b.md §B-04；`internal/runner/coord.go:19-27,135-139,177-185`；`internal/store/schema/canonical.sql` 无 endpoint/node 表 |
| G0-B-08 | `invalidateLocked` 在 `gen++` 同时取消网络、立即 `inflight=false/rerun=false`；槽位所有权即时释放 | VERIFY-MATRIX B-08（部分成立）；b.md §B-08；`coord.go:109-118,194-220` |
| G0-B-07 | `AddSourceHost` 是唯一 `withRound=false` 入口，持 `sl.mu` 提交后 `invalidateLocked()`，不取 barrier、不置 `rd.valid=false` | VERIFY-MATRIX B-07（部分成立）；b.md §B-07；`internal/runner/manage.go:36-39,44-87,194-204`；`internal/store/hostcaps.go:395-460` |
| G0-A-F03 | `ChangeEndpoint` 在单 `BEGIN IMMEDIATE` 内 `UPDATE base_url` + 删 realm policy + 删 checks + 重置 caps，是破坏性替换 | VERIFY-MATRIX A-F03（成立）；`internal/store/host.go:201-258`（:235/:239/:251） |
| G0-A-F06 | `archived` 退役行的清理路径按 `source_id` 处理，尚未区分 Node/Endpoint 归属 | VERIFY-MATRIX A-F06（成立）；b.md 未覆盖；`internal/store/store.go:990/1083` |
| G0-B-01 关联 | `epochSnapshot` 仅持 `sl.mu` 读标量 gen，注释明确"返回值使用瞬间可能过时，不是跨 Source 快照" | VERIFY-MATRIX B-01（部分成立）；b.md §B-01；`coord.go:286-293` |
| G0-B-09 | 现有测试只覆盖单实例生命周期（`TestSlotInvalidateAdvancesGen`、`TestP1_T19_SameGenDifferentAttempt`、`TestP1_T04_T19_FinishTicketABA`），无双层状态机断言 | VERIFY-MATRIX B-09（成立）；b.md §B-09 |
| 单实例假设 | 内存代次只保证单进程内顺序 | `coord.go:16` 注释；b.md §补充 6 |

**关键代码事实（不可推翻）**：`tryStartTicket` 在 `inflight` 时只做 `rerunTier/rerun` 合并并返回 `false`，调用方不得创建第二个任务（`coord.go:67-82`）。因此"同一 Node 同时只一个探测任务"是本文件必须继承的约束，Endpoint 层的引入不得绕过它。

---

## 3. 目标模型

目标模型为**两层状态机 + 两层代次 + 单一准入点**：

- **Node 层**：承载逻辑身份、共识身份与 Node 级数据；Node 状态域沿用 G0 已观察到的 `pending / usable / dead / blocked / archived` 语义（`host.go:201-258`），其在 A/B 下的具体落表归属由 DEC-001/DEC-002 决定：
  - **若 DEC-002 将 `sources.id` 定为 Node ID（方案 A 倾向）**，则 Node 主键沿用 `sources.id`，Node gen 落在 Node 行；Endpoint 为新增子表。
  - **若 DEC-002 将 `sources.id` 定为 Endpoint ID（方案 B 倾向）**，则 Node 主键为 `logical_nodes.node_id`，Node gen 落在新父表，`sources.id` 为 Endpoint ID。
- **Endpoint 层**：承载具体网络入口、Endpoint 地址快照与 Endpoint gen；生命周期状态为 `registered → active → disabled → retired → deleted`（五态），与"健康状态"正交：健康取值与聚合属 DEC-010（D5），本文件不把健康态塞入生命周期态。
- **双层代次**：Node gen 与 Endpoint gen 独立单调、不可互替（DEC-004，SM-003）。票据必须同时携带两层快照；任一层变化都使旧票据失效。
- **单一准入点**：NodeSlot 是 Node 的唯一任务准入原语；EndpointSlots 只是该 Node 内部被准入任务的选择/隔离槽，**不得**各自独立调用 `tryStartTicket` 产生第二个并发任务（SM-004）。
- **状态机与持久化的关系**：生命周期状态变化必须以管理变更事务成功提交为前态条件；内存失效与事务提交在同一 `sl.mu` 临界区内线性化（SM-013），提交失败不得推进 gen。

---

## 4. 规则定义

| 规则 ID | 规则 | 依赖决策 |
| --- | --- | --- |
| SM-001 | Node 状态域限定为 `pending / usable / dead / blocked / archived`；Node 的删除只表现为 `archived` 逻辑退役，不物理删行；Node 状态迁移只能由 Node 级管理事件触发 | DEC-001/002/003 条件性 |
| SM-002 | Endpoint 状态域限定为 `registered / active / disabled / retired / deleted`，任何时刻一个 Endpoint 只能处于一态；禁止用健康态（如 dead/unhealthy）替代生命周期态 | DEC-009 条件性 |
| SM-003 | Node gen 与 Endpoint gen 分离：Node 级事件只推进 Node gen，Endpoint 级事件只推进 Endpoint gen；禁止用其中一层代次校验另一层的票据；禁止由一层代次推导另一层代次 | DEC-004 |
| SM-004 | 同一 Node 同时最多一个探测任务：`tryStartTicket` 在 `inflight` 时只合并 rerun 并返回 `false`；NodeSlot→EndpointSlots 为从属关系，EndpointSlot 不得绕过 NodeSlot 自行准入；多个 Endpoint 的选择顺序由已准入任务内部串行/受配额调度 | 既定事实，不推翻 |
| SM-005 | Endpoint 创建/启用：新 Endpoint 以 `registered` 落库并分配**全新** Endpoint gen（不得复用退役 Endpoint 的 gen 或地址快照）；转 `active` 前必须通过 NodeSlot 准入校验 | DEC-001/002/009 条件性 |
| SM-006 | Endpoint 切换（A→B）：先在单事务内把 A 置 `retired` 并冻结 A 的 Endpoint gen，再创建/启用 B 并分配新 gen；A 的在途票据必须因 A gen 变化被拒绝，不得把 A 的 baseURL 快照、凭据或断点续传分片带入 B | DEC-009/004；凭据与 .part 分别属 D6/D7 |
| SM-007 | Endpoint 停用/退役/删除：`deleted` 只允许作用于 Endpoint 自身及其有 endpoint 维度的数据；`checks` 表当前无 endpoint 维度（`canonical.sql`），`source_health` / `source_health_scope` / `source_health_archive` / `breaker_state` 的 PK 无 `endpoint_id`（B-05），故禁止以 `source_id=EndpointID` 的 DELETE 触发 CASCADE 清除 Node 级或其它 Endpoint 数据 | DEC-003/010 条件性 |
| SM-008 | Node 全部 Endpoint 失效时，Node 进入"无可用 Endpoint"运行态而非被删除；Node 聚合状态的具体取值由 DEC-010 冻结，本规则不预设；不得用 Endpoint gen 变化自动推进 Node gen | DEC-004/010 条件性 |
| SM-009 | Node `archived`：先将其下全部 Endpoint 置 `retired`，再归档 Node；归档行的历史/审计数据保留（A-F06），禁止 CASCADE 清空 | DEC-003 条件性 |
| SM-010 | 管理变更发生在任务在途期间时，旧票据（含 Node gen、Endpoint gen、attempt）必须失效；旧任务返回时所有写入入口拒绝，且不得消费 rerun 信号 | DEC-004/005 条件性 |
| SM-011 | 取消不等于资源释放：`invalidateLocked` 取消网络阶段并清槽位所有权，但 goroutine 退出与配额释放遵循 D4/CC-014；旧票据的收尾为 no-op（`settler.once` / `finishWithTicket` 语义继承） | DEC-005 条件性 |
| SM-012 | 生命周期态与健康态分离：Endpoint 健康变化不得直接触发 Endpoint `deleted` 或 Node `archived`；Node 健康是否聚合、是否独立持久化、是否允许反向写回全部属 DEC-010，本文件保持中性 | DEC-010 |
| SM-013 | 状态转换通知只在管理变更事务成功后发出；失败回滚不得发通知、不得推进 gen；通知不得作为写入准入依据（`ctx.CancelFunc` 只取消网络） | 既定事实继承 |

---

## 5. 状态转换

下表每行均按"前态 → 事件 → 后态 → 数据变化 → 代次变化 → 任务失效 → 通知"完整给出。`N` 表示 Node，`E` 表示 Endpoint。

| 规则 | 前态 | 事件 | 后态 | 数据变化 | 代次变化 | 任务失效 | 通知 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| SM-005 | 无 E | 创建 Endpoint | E=`registered` | 插入 Endpoint 行，分配独立 Endpoint ID（若 DEC-001/002 冻结该列） | Endpoint gen 初始化为新值；Node gen 不变 | 无在途任务 | 发 Endpoint 注册事件 |
| SM-005 | E=`registered` | 启用 | E=`active` | 置 active 标记；baseURL 快照固化 | 两层 gen 均不变 | 无 | 发启用事件 |
| SM-006 | E_A=`active` | Endpoint 切换 A→B（单事务） | E_A=`retired`，E_B=`registered→active` | A 冻结地址快照；B 新建行；不迁移 A 的 checks/凭据/.part | Endpoint gen_A 冻结、Endpoint gen_B 为新值；Node gen 不变 | A 的全部在途票据因 Endpoint gen/地址不匹配被拒 | 事务提交后发切换事件 |
| SM-007 | E=`active/disabled` | 停用/退役/删除 | `disabled/retired/deleted` | 只改 Endpoint 自身及其有 endpoint 维度的数据；禁止按 `source_id` CASCADE 删 Node 数据 | Endpoint gen 递增（删除可标记为终态，不再启用） | 该 Endpoint 在途票据失效 | 提交后发退役事件 |
| SM-008 | N 有 ≥1 active E | 全部 E 失效 | N=`usable→无可用 Endpoint 运行态` | 不改 Node 行；Endpoint 各自的生命周期态按 SM-007 | 仅 Endpoint gen 变化；Node gen 不变（除非 DEC-004 另行冻结） | 全部指向已失效 E 的票据失效 | 发"无可用 Endpoint"事件，供 D4 重调度 |
| SM-009 | N=`usable/dead/blocked/pending` | Node 归档 | N=`archived`，其下 E 全 `retired` | 归档历史保留，禁止 CASCADE 清空 | Node gen 递增；Endpoint gen 按 SM-007 | 该 Node 所有在途票据失效 | 提交后发归档事件 |
| SM-010 / SM-013 | E=`active`，任务在途 | 管理变更成功提交 | E 状态按事件迁移 | 事务内数据变化已落库 | 对应层 gen 在 `sl.mu` 内递增 | `commitIfRoundValid` / `commitIfValid` 因票据不符拒绝；rerun 被清不发 | 仅提交成功后发变更通知 |
| SM-011 | 任务在途 | 取消 | 槽位 `inflight=false`、网络 ctx 取消 | 不改状态行 | gen 递增，attempt 不变 | 旧票据 `finishWithTicket` no-op | 不发成功类通知 |
| SM-012 | E 健康变化 | 探测结果写入 | 生命周期态保持不变 | 健康数据写入位置与键由 DEC-010 决定 | 不因健康变化推进生命周期代次 | 无 | 健康事件按 D5 规则 |

---

## 6. 事务边界

1. **必须原子**：Endpoint 切换（SM-006）、Node 归档（SM-009）、Endpoint 删除（SM-007）在单个 `BEGIN IMMEDIATE` 事务内完成状态行、代次列与有维度数据的全部变更；任一步失败整笔 ROLLBACK，不推进任何 gen、不发通知。
2. **必须同临界区**：事务 COMMIT 成功后，仍在同一 `sl.mu` 临界区内调用 `invalidateLocked`（SM-013）；禁止"先提交、后异步失效"产生可提交窗口。若提交失败，禁止调用失效。
3. **禁止在事务外**：health/breaker/scope 的写入、`checks` 写入、状态通知、rerun 派发——这些只能由 D4 的票据化提交原语在事务内或提交后按 D4 规则执行。
4. **B-07 条件化**：`AddSourceHost` 当前 `withRound=false`（`manage.go:197`），不取 Round 屏障。PROPOSED 规则：失效方与提交方之间必须存在**共享线性化点**——若 DEC-005 维持 C8"不取 Round 共享许可"，则必须证明 `policy_gen` + `BaseURLSnapshot` 对所有写入路径等价覆盖；若不能证明，则该路径不得免除 Round 屏障。**不预设**采用哪一支，交由 DEC-005 联合评审。
5. **迁移边界**：本文件不定义迁移 SQL（D2）；但要求迁移后状态机初态与旧 `archived` 行语义一致（A-F06），且 R-09 序列不变量 `seq_new = max(seq_old, max(id)_new)` 由 D2 保证。

---

## 7. 并发语义

- **准入竞争**：同一 Node 的 `tryStartTicket` 调用在 `sl.mu` 内串行；先到者置 `inflight=true` 并 `attempt++`，后到者只置 `rerun=true`（取最高 tier）并返回 `false`（SM-004，继承 `coord.go:67-82`）。**不允许**通过新增 EndpointSlot 为同一 Node 开启第二个并发任务。
- **失效 vs 提交**：失效方持 `sl.mu` 递增 gen；提交方持同一 `sl.mu` 校验 gen 后写入，二者严格排序；票据不符者整笔拒绝。
- **Endpoint 切换竞争**：A→B 切换事务提交与 A 的旧任务提交竞争时，若旧任务先提交则其票据在切换前合法；若切换先提交则旧任务 gen 不符被拒。两种顺序均不产生"旧结果落在新 Endpoint"。
- **全部 Endpoint 失效竞争**：并发失效多个 Endpoint 时，每个 Endpoint 独立递增自己的 gen；Node 层只记录"无可用 Endpoint"事件，不因并发失效产生多个 Node gen 值。
- **配额**：三层并发配额的仲裁属 D4/CC-003；本文件只保证状态机不给配额之外的新任务发准入。

---

## 8. 失败处理

- **管理事务失败**：ROLLBACK 后 gen 不变、状态不变、通知不发；在途任务票据仍有效，允许其按原快照提交。
- **失效方崩溃**（COMMIT 已成功、内存 `invalidateLocked` 未执行）：PROPOSED 规则要求重启恢复时以持久化 gen 为准重建槽位代次，宁可多失效不可少失效；恢复算法须由 DEC-004/DEC-005 与 D2 联合冻结，本文件不预设实现细节但禁止"忽略持久化 gen 直接复用旧票据"。
- **网络超时/取消**：`cancel()` 仅终止网络阶段；旧 goroutine 生命周期与配额回收按 D4/CC-014；迟到结果由 gen 校验拒绝。
- **重复通知/重复事件**：通知不得改变状态；消费者必须幂等，禁止在通知处理函数中推进 gen。
- **旧票据返回**：`setCancelWithTicket`/`finishWithTicket`/`commitIfRoundValid` 三处票据校验任一不符即 no-op；禁止降级为不带票据的写路径。

---

## 9. 兼容策略

- **A 分支（若 DEC-002 定 `sources.id` 为 Node ID）**：旧 `sources.status` 直接映射 Node 状态；旧 `base_url` 迁至 Endpoint 子表；外部 API 以旧 `sources.id` 作为 Node ID 保持兼容。Endpoint 维度数据须由 D2 迁移，本文件只要求状态初态一致。
- **B 分支（若 DEC-002 定 `sources.id` 为 Endpoint ID）**：新增 `logical_nodes` 并分配 Node ID；旧 `sources.status` 映射 Endpoint 状态，Node 初态由 D1/D2 冻结的映射给出；旧 API 的 Source ID 必须显式标注为 Endpoint ID，禁止静默当作 Node ID 投票。
- **旧缓存与断点续传**：Endpoint 切换后旧 baseURL 的缓存键与 `.part` 必须隔离（D7），本文件只规定"不得复用 A 的地址快照作为 B 的身份"。
- **旧 `archived` 行**：保留且不再启用；其历史数据不得因状态机改造被 CASCADE 清理（SM-009）。

---

## 10. 测试规格

- 测试规格与验收矩阵编号由 G1-4 `acceptance/` 产出分配；本文件不预占 `AC-xxx` 编号，仅给出场景 ID `CX-D3-01..03`，详见"附录 A"。G1-4 须把每个 `CX-D3-xx` 映射到具体验收矩阵条目与执行结果。
- 必测断言：
  1. 双层代次独立性：只推进 Endpoint gen 时 Node gen 不变，反之亦然（对应 DEC-004，B-04）。
  2. Endpoint 删除后 `checks` / `source_health*` / `breaker_state` 中属于 Node 或其它 Endpoint 的行数不变（对应 B-05/A-F02）。
  3. Node 全部 Endpoint 失效后 Node 未被删除，聚合结果符合 DEC-010 冻结分支。
  4. 切换 A→B 后旧票据在三处写入口均返回 no-op。
  5. 单 Node 单任务：并发 `tryStartTicket` 只有一个 `started=true`，其余返回 `false` 且只置 rerun。
- 反例独立判定标准见附录 A 每项"验收条件"；测试方法须能独立判定实现是否合格，不依赖"测试全绿"作为缺少断言场景的通过证据（B-09）。

---

## 11. 决策记录

| 决策 ID | 本文规则要点 | 拒绝的其它方案与理由 | 状态 |
| --- | --- | --- | --- |
| DEC-004 | 双层代次独立单调、不可互替；Node 事件只推 Node gen，Endpoint 事件只推 Endpoint gen；票据同时携带两层快照 | 拒绝"共用单 gen"：B-04 证明只查一层会放行另一层迟到结果；拒绝"由地址字符串派生 gen"：`BaseURLSnapshot` 无法区分删后重加的同址 Endpoint | OPEN（未批准；本文保留 G1-2 提案内容，未改变登记状态） |
| DEC-009 | **已定案（APPROVED）**：Endpoint 切换 = 旧 Endpoint 退役（tombstone，保留身份/历史）、新 Endpoint 建立并取得全新的 Endpoint ID；其 generation 的初始化、递增及票据校验规则由 DEC-004 定案，本文不预设；新 Endpoint 不继承健康/探测/`.part`；退役不触发 Node 或其它 Endpoint 级联；生命周期态与健康态分离 | 拒绝"原地 UPDATE base_url 保留 checks/策略"：A-F03 证明现有 `ChangeEndpoint` 是破坏性替换，会误删历史 | APPROVED |
| DEC-003（关联） | Endpoint 删除不得触发按 `source_id` 的 CASCADE 清除 Node 级数据 | 拒绝"直接物理删 Endpoint 行"：B-05 的 health/PK 无 endpoint 维度，无法区分归属 | OPEN（关联，主责 D2；本文保留 G1-2 提案内容，未改变登记状态） |
| DEC-010（关联） | 本文件不冻结 Node 聚合/独立持久化/反向写回；两种分支均给出完整状态机约束，留给 D5 条件化展开 | 拒绝"先把 Node 健康等同于 Source 健康"：B-05 证明会污染另一 Endpoint | OPEN（关联，主责 D5；本文保留 G1-2 提案内容，未改变登记状态） |

---

## 12. 交叉约束

- **D1/D2（DEC-001/002/003/008）**：本文件的 Node/Endpoint 主键落表、状态列归属、迁移初态必须与 D1 字段归属表、D2 单事务迁移一致；R-09 `seq_new = max(seq_old, max(id)_new)` 覆盖所有 AUTOINCREMENT 表含空表，属 D2 硬约束。
- **D4（DEC-004/005）**：SM-004 的单 Node 单任务约束由 CC-001/CC-002 继承；SM-006/SM-010 的旧票据失效由 CC-009/CC-012 的提交守卫执行；SM-011 的配额回收由 CC-014 定义。
- **D5（DEC-010）**：SM-008 的"无可用 Endpoint"是 D5/CO-008 的聚合输入之一；SM-012 保证生命周期态与健康态不互相污染。
- **D6/D7**：SM-006 明确禁止复用 A 的凭据与 `.part`，具体隔离规则由 D6/D7 冻结。
- **D8/API**：状态对外呈现必须区分生命周期态与健康态，避免旧 `sources.status` 一字段承载两层语义（A-F07）。
- **cross-module-contracts.md / acceptance/**：本文件规则编号 `SM-xxx` 全局唯一；反例 `CX-D3-xx` 须进入 `acceptance/concurrency-counterexamples.md` 或相应验收矩阵。

---

## 附录 A：计划书 §8 反例场景规格（D3）

### CX-D3-01 Endpoint 删除

- **初始数据**：Node N1（若 A 则 `sources.id=N1`，若 B 则 `logical_nodes.node_id=N1`）下有两个 Endpoint E1、E2；`checks` 表有 E1、E2 各一条探测结果（该表无 endpoint 维度，只能按 `source_id` 区分）；`source_health` / `source_health_scope` / `breaker_state` 各有 N1 维度记录。
- **操作顺序**：① 对 E1 执行删除；② 在删除事务提交时并发让 E2 的在途任务进入提交入口；③ 检查删除后的所有表行数。
- **预期结果**：E1 置 `deleted`，E2 保持 `active`；E2 的任务可正常提交（若其票据有效）；N1 的 Node 级数据、E2 的数据均未被删除。
- **必须保持的不变量**：SM-007（禁止按 `source_id` CASCADE 误删）；SM-003（Endpoint gen 变化不推进 Node gen）；一 Node 一身份不因删 Endpoint 而消失。
- **测试方法**：单事务删除后逐表计数对比；用 `go test -race` 并发跑删除与 E2 提交；断言 E2 票据提交成功。
- **验收条件**：`checks`/`source_health*`/`breaker_state` 中 N1 与 E2 对应行数不变；若行数减少则判失败；不得依赖"当前测试全绿"作为通过证据。

### CX-D3-02 Node 全部 Endpoint 失效

- **初始数据**：Node N1 下 E1、E2 均 `active`，各自 Endpoint gen 为 g1、g2，Node gen 为 G0。
- **操作顺序**：① 先后（或并发）使 E1、E2 失效/退役；② 观察 N1 的状态与代次；③ 让两个 Endpoint 的旧探测结果迟到返回。
- **预期结果**：N1 进入"无可用 Endpoint"运行态，未被物理删除；Node gen 不因 Endpoint gen 变化而变化（除非 DEC-004 另有冻结）；旧结果全部被拒绝。
- **必须保持的不变量**：SM-008、SM-003、SM-010；Node 聚合状态取值由 DEC-010 决定，本反例只检验"不被删除 + 不被旧结果污染"。
- **测试方法**：断言状态行仍存在且非物理删除；断言 `commitIfRoundValid`/`commitIfValid` 对两张旧票据均返回未提交；若 DEC-010 已冻结聚合规则，再断言聚合值符合该规则。
- **验收条件**：Node 行存在、旧结果写入数为 0、Node gen 未被 Endpoint 事件改动；任一不满足判失败。

### CX-D3-03 Endpoint 切换（A → B）

- **初始数据**：E_A=`active`，baseURL=URL_A，Endpoint gen=g_A；E_A 有在途任务票据 tk_A（含 Node gen、Endpoint gen、attempt、baseURL 快照）。
- **操作顺序**：① 在单事务内退役 E_A、创建 E_B 并分配 g_B（g_B≠g_A）；② 事务提交后让 tk_A 的探测结果返回并尝试写入；③ 以 E_B 启动新任务并尝试提交。
- **预期结果**：tk_A 被拒绝（Endpoint gen/baseURL 不匹配），不产生任何写入；E_B 的新任务可正常提交；E_B 未继承 E_A 的凭据或 `.part`。
- **必须保持的不变量**：SM-006、SM-003、SM-010；D6/D7 的凭据与分片隔离在 D3 层只体现为"不复用 A 快照"。
- **测试方法**：断言旧票据 `committed=false` 且写入计数为 0；断言 E_B 新票据提交成功；检查缓存/凭据键不含 URL_A（联合 D6/D7 验收）。
- **验收条件**：旧写入计数为 0 且 E_B 状态为 `active`；若旧任务仍写入或 E_B 沿用 A 快照则判失败。

---

## 文末声明（当前 DEC 状态）

本文件为 G1-2 专项设计产物，状态按 `decision-register.md` 实际记录：DEC-009（tombstone + 新 Endpoint 身份）、DEC-001（A）、DEC-002（四角色拆分）、DEC-008（R-09 精确等式）已由项目所有者批准进入 **APPROVED**；DEC-003 处理意见为暂缓、状态保持 **OPEN**；DEC-004/005/010 等其余决策保持 **OPEN**，相关表述仍为条件化，本文不预选、不补充裁定。本文不自行裁定任何未获批准的 DEC，不构成 G2 实施依据。
