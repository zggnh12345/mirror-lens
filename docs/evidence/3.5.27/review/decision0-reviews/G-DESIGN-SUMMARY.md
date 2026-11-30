# G 关系生命周期代次设计审查汇总（供决策者裁决 G，非裁决本身）

- 冻结基线：代码 7a3985ca；任务书 1f72046/blob 317d566b；Q2 矩阵 fd8b2bc；A 记录 decision0-reviews/A-DESIGN-RECORD.md。
- 三方独立审查：deleg_3d52397c（G-A 语义 / G-B 并发线性化 / G-C 持久化迁移），各自独立取证、只写各自交付文件。
- 汇总方抽查（不以 Agent 自报 PASS 验收）：已逐项回冻结代码核实下列要害断言——
  - Retry 确有 BEGIN IMMEDIATE（probe_retry.go:94），G-B 的更正成立；缺口在守卫弱于 Commit，不是事务外写。
  - Recovery UPSERT 写 p.Gen=Host 凭据代次、无关系代次（commit.go:334-346），属盲目写。
  - RemoveSourceHost 物理 DELETE caps/realm_policy/health_scope/recovery（hostcaps.go:522 等），recovery FK ON DELETE CASCADE（canonical.sql:290），关系行随删而失，无独立记忆。
  - AddSourceHost 重建 policy_gen=1（hostcaps.go:437）、recovery.gen 取 registry_host_gen 当前值（hostcaps.go:470-476），ABA 根因成立。
  - G-T1..T14 全在 G-B 交付中；G-C 四候选齐全；三份均做证据分层。

## 0. 一句话现状
冻结代码**不具备** ABA-1 保证：同一 Endpoint ID 下删除再建相同 Host 关系时，policy_gen 复位为 1、recovery.gen 沿用未变的 Host 凭据代次、关系行被物理删除后无跨删除记忆，旧任务无法被关系维度区分。这是三方一致、且经汇总方回码核实的事实。

## 1. 三种（实为四）代次载体实质比较（G 裁决重点①）
> 候选均来自 G-C，汇总方不预选、不写成已冻结设计。符号：初值/删除保留/重建不同/原子/CASCADE/清理/重启/ABA/DEC-008。

| 候选 | 删除后记忆 | 重建产生不同新值 | 主要失败条件与真实反例 | 与 DEC-008 单调性 |
|---|---|---|---|---|
| A 墓碑关系记录（关系行自身带 gen，删除留 tombstone） | 墓碑行保留旧 gen | `gen=前墓碑 gen+1`，须冻结空历史初值 | **高危反例**：registry_host_recovery.source_id→sources(id) ON DELETE CASCADE（canonical.sql:290），Source 删除抹掉全部墓碑；且 PK(source_id,family,scope):302 只允许一行，墓碑与活跃不能共存于同一 PK，须改 PK 或拆表；清理墓碑后若 gen 回退即 ABA | 须保证 gen 单调递增不回退，清理前置条件须证明无在途旧票据 |
| B 独立生命周期计数记录（不随关系删除消失，参考 registry_host_gen 的无 FK 设计） | 独立计数表保留，不以 source_id 为 FK | 重建时计数+1，与关系状态变更同事务 | 反例：若计数表误加 source_id FK 或随关系级联，等价于候选 A 失败；计数行需定义何时可物理清理而不回退；须证明读计数+比较+写 Recovery 在同一事务 | 天然契合单调性；但仍须防重建重置为旧值 |
| C 独立关系实例身份/递增序列（每次重建分配全新的关系实例 ID） | 实例 ID 持久，旧实例不复用 | 新实例 ID≠任何旧实例 | 反例：若实例 ID 从可用池回收复用（如仅在活跃关系内取 max+1）即 ABA；须全局单调分配或复用 DEC-008 的 seq 语义；与现有票据须携带该实例 ID 并全程校验 | 与 DEC-008 seq_new=max(seq_old,max(id)_new) 单调性直接相关；须防 seq 回退 |
| D Recovery 自身 gen 当永久记忆（禁止捷径，反例） | 无：recovery 行被 CASCADE 删除即失忆 | 重建 gen 取自 registry_host_gen 当前值（hostcaps.go:470-476），凭据未轮换则与旧值相同 | **反例已实证**：同一 Host 删再加回，recovery.gen 回到删除前同值，旧票据全守卫通过（ABA-1 必然复现）；候选 D 不合格 | 与 DEC-008 无关；不可作为关系代次 |

结论形态：A/B/C 都可行但各有硬性失败条件，D 已由代码事实证伪。三者共同底线——代次必须在删除关系后仍持久、重建严格产生不同新值、读取比较与 Recovery 写入在同一事务线性化、进程重启后有效、物理清理不导致回退。汇总方不替决策者选 A/B/C。

## 2. 删除重建时旧 Commit / 旧 Retry 是否在事务边界内失败关闭（G 裁决重点②）
### 2.1 现有写入路径（代码事实）
- 正常提交：CommitHostProbe(hostcaps/commit.go:102 BEGIN IMMEDIATE)→commitHostProbeTx→caps 存在性(141-146)→policy_gen(152-165)→Host gen/digest 三态(167-190)→UPSERT(334-346)→COMMIT(116)/ROLLBACK(105-110)。
- Retry：ScheduleHostProbeRetryClassified 有 BEGIN IMMEDIATE(probe_retry.go:94)，UPDATE(129-149) 仅校验 Host gen、registry_host_gen.gen、next_probe_at、state<>hard-excluded、sources enabled、caps.enabled；**无 policy_gen、无 cred_digest、无关系代次**。汇总方核实 G-B 的更正成立：Retry 并非事务外写，缺口是守卫弱于 Commit。
- 关系删除：RemoveSourceHost 单事务 DELETE caps/policy/health_scope/recovery（hostcaps.go:522-545）。
- 关系重建：AddSourceHost policy_gen=1、recovery 置 initial 且 gen=Host 当前 gen（hostcaps.go:429-476）。

### 2.2 线性化结论
- 已线性化的字段只有现有三类：caps 存在性、policy_gen、Host gen/digest。关系代次字段全部缺失；commit.go:344 的 UPSERT 把 Host 凭据代次当 gen 写入，属盲目写。
- 单纯删除（G-T2）：两顺序线性化正确——旧 Commit 重读 caps 不存在返回 HostCapsSourceChanged(commit.go:145-146)；旧 Retry SELECT recovery 无行返回 RetryRejectSourceUnavailable(probe_retry.go:107-113)。汇总方确认该保护存在。
- 删除后重建（G-T3/G-T4）：旧 Commit 与旧 Retry **均挡不住**——policy_gen=1 重新匹配旧快照、Host gen/digest 未变、Retry 无 policy_gen 校验，旧票据写回新关系。这是 G 必须关闭的核心缺口。

### 2.3 G-T1..T14 判定（G-B 逐场景给了代码时序/事务依据，非仅预期）
满足：G-T1 正常创建、G-T4（无重建场景）、G-T5 删除与 Commit 竞争两顺序、G-T8 事务失败回滚、G-T10 凭据分离。
部分满足：G-T6 旧新任务并发 attempt（HostProbe 写路径未接 coord.go attempt 原语）、G-T7 进程重启（无持久关系代次）、G-T13 Host 规范化等价。
不满足：G-T2 单纯删除（按 G-B 判不满足是因为要证明"关系代次维度"的保护，现有是靠 caps 存在性间接挡住，非关系代次机制）、G-T3 同 Endpoint 同 Host 重建、G-T4 旧 Retry 跨重建、G-T14 多 family 关系代次共同保护。
（注：G-T2 汇总方回码认为现有 caps 存在性检查已能挡住写回，G-B 的"不满足"是从"关系代次机制"角度判；两者不矛盾——G 目标要求的是持久关系代次保证，而非依赖关系行暂时不存在。）

### 2.4 六条禁止捷径核查（G-B 逐条）
endpoint_gen 单独替代 relation_gen、Host registry_host_gen 保护 Endpoint×Host Recovery、policy_gen 替代（重建从 1 开始）、Recovery 自身 gen 当永久记忆、仅靠 context cancellation/进程内 map/slot 删除、只保护 Commit 放过 Retry —— 六条均被代码事实例证为无效或不充分。

## 3. 关系生命周期状态转换（G-A）
G-A 交付 9 场景转换表（首次创建、删除 Host 关系、同 Endpoint 同 Host 重建、Endpoint 禁用启用、Node 禁用启用、Endpoint 改址、Endpoint 物理删除、凭据轮换、Realm policy 修改），逐项带 path:line 与任务书行号。关键结论：
- 必须严格区分两种 ABA：**ABA-1 = 同 Endpoint ID 下删除重建相同 Host 关系**（Endpoint 身份未变，只能靠关系生命周期维度解决）；**ABA-2 = 旧 Endpoint 退役后相同 Origin 新 Endpoint ID**（由 DEC-009 tombstone+新身份 / endpoint_id+endpoint_gen 解决）。两者不得合并为一个代次（G-A:42-52）。
- relation_gen 与 node_gen/endpoint_gen/credential_gen/policy_gen 正交：ABA-1 中 endpoint_gen 不变、credential/policy 也不变，只有 relation_gen 能区分旧新关系（G-A:63）。
- 失败条件：任何在关系终止时删除代次载体的路径（RemoveSourceHost、Endpoint 物理删除触发的 ON DELETE CASCADE）都会使 ABA-1 复现（G-A:78）。

## 4. 任务书/DEC 边界一致性（决策者门槛）
- 与 DEC-009：退役≠物理删除、新 Endpoint 不继承旧状态——ABA-2 由身份层解决，关系代次不得违背（decision-register.md:114-123）。
- 与 DEC-008：seq_new=max(seq_old,max(id)_new) 单调性——候选 B/C 须对齐；G-C 复证 rebuildSequences 未保留 seq_old（main.go:1496-1508），独立一致性问题，未混入 G。
- 与 DEC-004/005：node_gen/endpoint_gen 定义、attempt 编号与单飞仍 OPEN；G 不得把关系代次与这些混同。
- 与 A 记录：唯一 UPSERT 键 (endpoint_id,family,scope) 与票据字段契约不被 G 改变；relation_gen 在 A 仅为必需守卫字段，载体/初值/递增由 G 裁决后仍需对应 DEC 落地。

## 5. 未决问题（供 G 裁决时明确作答）
1. 选 A/B/C 哪种关系代次载体（或组合）；各自失败条件是否可接受。
2. 关系代次初值、递增规则、与关系状态变更的原子事务边界。
3. 墓碑/计数/实例身份的物理清理前置条件——如何证明清理后不回退、不 ABA。
4. 关系删除与 Commit/Retry 竞争时，关系代次读取比较与 Recovery 写入的线性化点（不能事务外检查再事务内盲写）。
5. Retry 如何补齐与 Commit 相同的守卫（policy_gen/cred_digest/关系代次/Endpoint 身份）。
6. 多 family 是否共享同一关系代次（G-T14）。
7. Host 规范化等价输入是否映射到同一关系身份（G-T13）。
8. relation_gen 持久化落 DEC-004/005 还是独立 DEC；DEC-008 不一致何时关闭。

## 6. 汇总方边界声明
- 本汇总只整理三方证据与代码核实，不选择载体、不形成 DEC 批准、不进入实现。
- 所有候选均为待裁决方案，**G 正式裁决前不接受任何候选被描述为已冻结设计**。
- 治理状态不变：DEC-003/004/005/010 OPEN，G1-5 BLOCKED，G1 未 PASS，无 G2/生产授权。
- 未改生产代码/测试/Schema/DB/任务书/decision-register/A 记录/三份状态文件；未提交推送。
