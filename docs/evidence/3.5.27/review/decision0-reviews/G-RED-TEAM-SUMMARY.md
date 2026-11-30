# G 独立反例审查汇总（供决策者验收，非批准、非裁决）

- 授权来源：用户 G 正式裁决的「本轮授权」——仅整理 G 决策记录 + 一次独立反例审查，不实现、不提交推送、不改任何 DEC/G1 状态。
- 编排：3 个独立 worktree（g-red-a/b/c），detached 冻结基线 7a3985ca，互不读对方报告，各自从冻结代码取证，写各自 G-RED-A/B/C.md。
- 主控抽查（不以 Agent 自报验收）：逐条回冻结基线核实要害锚点，结果见 §2。
- 产物：G-DESIGN-RECORD.md（G 决策记录）、G-RED-A.md / G-RED-B.md / G-RED-C.md（三份原始反例审查）、本汇总。均未提交。

## 0. 一句话结论
三个挑战点都暴露真实失败条件，但没有一条推翻 G 选择 C；它们一致指向：C 的成立依赖一组尚未闭合的前置与守卫（DEC-008 序列修复、Commit/Retry 关系 ID 守卫、DEC-005 进程重启 fencing、DEC-003 旧 Recovery 清理/隔离）。用户的裁决已把这些中的多数列为前置或独立未决项，反例审查的作用是确认这些前置不可省略，并新增两处需决策者注意的边界（见 §4）。

## 1. 三挑战点逐项结论
### 挑战点 1：AUTOINCREMENT 序列不复用（RED-A，RED：当前不成立）
- 现行代码在**迁移重建路径**系统性破坏高水位：`rebuildSequences` DELETE FROM sqlite_sequence（main.go:1496）后仅按 max(id) 写入（1508），未采集 seq_old，违反 DEC-008 精确等式 `seq_new=max(seq_old,max(id)_new)`（DEC-008 L71/L127）。普通运行期 DELETE 不回退，但表尾有删除空洞时迁移重建会回退并复用历史 ID。
- seq_old 根本未被采集：buildPlan 跳过 sqlite_sequence（main.go:823）、多余表检查忽略（887）、migrationPlan（773-780）无字段保存。
- 门禁盲区：schema.Hash 明确排除 sqlite_sequence 当前值（schema.go:185-186），结构哈希通过≠序列未被破坏。
- 回滚复用（RED-A 内存 SQLite 实测，非推理）：事务内分配 id=2、回滚后 seq 从 2 回到 1、随后提交插入再次得到 id=2。主控核实 transcript 确有实测命令与输出（task-0.log:48-50）。
- 枚举扩散：rebuildSequences 用 LIKE '%AUTOINCREMENT%'（1474），C 新增关系实例表自动纳入重建范围，序列不天然独立。
- 上限：9223372036854775807 后 INSERT 报 SQLITE_FULL，无换代机制则新建关系永久失败。
- **注意**：回滚复用这一点，用户裁决 §8 已写明「未提交事务分配后回滚的 ID 可被 SQLite 再用……新票据只能在创建事务提交后派发」。RED-A 的实测验证了裁决的前置假设成立，不是推翻 C；它把「票据只在提交后派发」从设计约束升级为不可省略的硬门禁。

### 挑战点 2：删除重建与 Commit/Retry 事务线性化（RED-B，CONDITIONAL PASS）
- 事务边界半边成立：Commit/Retry/Add/Remove 四入口均 BEGIN IMMEDIATE、读写同事务、失败 defer ROLLBACK 整体回滚；只要删建路径同样走写锁事务，就不存在「事务外读 R1→删建 R2→事务内按 R1 写」窗口。
- 关系身份半边完全缺失（代码事实）：基线无 relation_instance_id/relation_gen；Commit 写 Recovery 仅写 `gen=p.Gen`（凭据代次），无关系代次（commit.go:334-345）；删后重建 policy_gen 复位为 1（hostcaps.go:435-441）、Host gen/digest 不变、旧 Commit 三守卫重新匹配即可覆盖新 Recovery；旧 Retry 因无 policy_gen/cred_digest/BaseURL 快照更可直接改新行 retry_failures/next_probe_at（probe_retry.go:129-149 vs commit.go:152-190）——ABA 绕过实证。
- **新发现（主控核实）**：caps 无行被映射为 HostCapsSourceChanged（commit.go:141-147），调用方注释「源已换 Host：下一轮按新归属重新入队」（hostprobe.go:549-551），即触发重排而非裁决要求的「关系不存在必须拒绝、不得提前派发新任务」（裁决 §2.10）。这是裁决语义与现行行为的边界差异，需决策者明确。
- 另：HasPolicyGen=false 时 Commit 完全跳过策略快照校验（commit.go:152-165，生产为 true 但契约留跳过口）；任务快照在事务外生成（host.go:608-644、hostprobe.go:449-460/511-526），无事务内关系 ID 复核则旧快照直达写口。

### 挑战点 3：重启 fencing / family 共享 / 旧 Recovery 读取（RED-C）
- G-T7 不成立（现行代码）：attempt 是进程内 uint64、重启归零重放（coord.go:22/80/35-48、runner.go:140，主控已核实）；`invalidateLocked` 只 gen++ 不递增 attempt（coord.go:109-118，主控已核实），重启后 gen 亦归零；Host Recovery 管线甚至无 attempt（jobKey 仅 host|sourceID、claim 进程内、派发无票据，hostprobe.go:362-390/440-554/511-526）。relation ID 标识关系而非执行，纯重启关系未删建时恒定，不足以拒旧票据。必须 DEC-005 提供持久化执行 epoch、启动即 bump、写入同事务校验、relation ID+epoch 双守卫、覆盖 Engine 与 Host 两管线，并明确多实例下 epoch 是否全局。
- family 共享 ID：无现行反例——registry_host_recovery 实际只有 family='registry' 落地，无按 family 分配关系 ID 的落点。但载体有风险：Recovery 主键含 family（canonical.sql:302），若把 relation ID 塞进 Recovery 行会按 family 分裂；docker/ghcr 的 source_health 无 scope（canonical.sql:258-265）。需 DEC-003/关系载体裁决明确 ID 存活动关系实体、所有 family 共享、禁止按 family 分裂。
- 旧 Recovery 被新关系错误读取：反例成立——Recovery 唯一键 (source_id,family,scope) 不含关系身份；删关系靠显式 DELETE（hostcaps.go:543）而非 CASCADE；AddSourceHost 的 ON CONFLICT DO NOTHING（hostcaps.go:470-473）会原样复用残留旧行的 rec_failures/retry_failures/next_probe_at/last_error 等；全部活动读路径只按三元组（ListDueHostProbes host.go:621-628、DeriveState recovery.go:104-141、Retry CAS probe_retry.go:107-149、MaterializeExpired recovery_expire.go:85-126、CountRetryPending probe_retry.go:198-207），其 gen 是凭据代次非关系身份。必须 DEC-003 保证同事务清理/隔离、物理保留须带非键关系身份并在所有读路径过滤。

## 2. 主控抽查记录（实际执行，非自报）
| 断言 | 抽查方式 | 结果 |
|---|---|---|
| rebuildSequences 未采集 seq_old、delete 后仅按 max(id) 写 | `git show 7a3985ca:cmd/db-migrate/main.go` 1470-1512 | 属实，代码事实 |
| schema.Hash 排除 sqlite_sequence | `git show 7a3985ca:internal/store/schema.go` 185-186 | 属实，代码事实 |
| attempt 进程内 uint64、invalidateLocked 只 gen++ | `git show 7a3985ca:internal/runner/coord.go` 18-50/105-118 | 属实，代码事实 |
| RED-A 回滚复用是实测非推理 | 查 deleg_98525511/task-0.log:48-50 | 属实，有内存 SQLite 探针命令与输出 |
| caps 无行→SourceChanged→触发重排 | `git show 7a3985ca:internal/store/commit.go` 141-151 + hostprobe.go 543-555 | 属实，代码事实 |
| 裁决已预见回滚复用 | G-DESIGN-RECORD.md §8 | 属实，裁决 §8 明确「新票据只能在创建事务提交后派发」 |

三份报告均落盘、各自 worktree 仍在冻结基线、前序 worktree 未碰。

## 3. 三份审查一致点与差异
- 一致点：C 的载体逻辑成立，但 C 的**实施**依赖 DEC-008 序列修复（三份都点名 main.go:1470-1512）、关系 ID 守卫进两写口、DEC-003 旧 Recovery 清理、DEC-005 重启 fencing。这些与用户裁决 §8 的「强制前置」和 §10 的「DEC-003/004/005 仍 OPEN」一致。
- 差异/新增（裁决未逐字写、需决策者注意）：
  1. schema.Hash 对序列回退的门禁盲区（RED-A F-3）——裁决只说「逐表读回验证」，未点明结构哈希无法覆盖序列。
  2. caps 无行→SourceChanged→重排 与「关系不存在必须拒绝、不得提前派发」的语义张力（RED-B F8）。
  3. HasPolicyGen=false 跳过策略校验的契约口子（RED-B F6）。
  4. 多实例/滚动升级下 epoch 是否全局持久化（RED-C F7）——裁决 §2.11 只说进程启动撤销旧 attempt，未展开多实例。
  5. docker/ghcr 的 source_health 无 scope，未来 Recovery family 键归属（RED-C F10）——裁决未涉及。

## 4. 需决策者验收/裁决的事项
1. 是否接受「G-T7 依赖 DEC-005 持久化 epoch、relation ID+epoch 双守卫」作为 G 的既定边界（裁决已写明，反例审查确认不可省）。
2. 是否将 RED-A 的 8 项门禁（G-1~G-8，尤其 seq_old 采集、独立序列门禁、哨兵回归测试、回滚复用门禁）纳入 DEC-008 修复的验收范围。
3. 上述 §3 的 5 处新增边界是否作为 G 的补充冻结约束，还是留待 DEC-003/004/005 各自裁决时处理。
4. 本轮产物（G 决策记录 + 三份反例审查 + 本汇总）是否验收通过，是否授权提交推送到活动分支供远端审阅（当前均未提交、未推送）。

## 5. 边界声明与治理状态（未变）
- 本汇总只是反例审查整理，不构成批准、不推进任何 DEC/G1 状态、不进入实现。
- G 选择 C 不解释为 DEC-003/004/005 已 APPROVED；Recovery=Endpoint×Host、A 票据裁决沿用不变。
- DEC-003/004/005/010 OPEN；DEC-008 APPROVED 但实现不一致待修复；DEC-009 APPROVED；G1-5 BLOCKED；G1 未 PASS；G2/生产/Schema/DB 未授权。
- 未改生产代码/测试/Schema/DB/任务书/decision-register/三份状态文件；未提交、未推送。
- 收尾清理：本轮 3 个临时 worktree（g-red-a/b/c）按约定在决策者验收后删除；前序 worktree 不动。

## 6. 用户验收裁决后的归属更新（随九份证据文件冻结，不推翻原审查发现）
### 6.1 G-T7
接受为强制依赖：relation_gen + 持久化 Runner epoch/fencing token 双守卫，两维正交不可替代。多实例不得简单递增全局 epoch；DEC-005 先裁运行模型（单活/多实例/主备切换各列保护要求）。G 冻结"双守卫"要求，不替 DEC-005 选方案。

### 6.2 RED-A 八项门禁 S1–S8
全部纳入 DEC-008 强制修复验收范围。已提交 ID 不得复用、回滚 ID 可复用；关系实例 ID 仅在创建事务提交后发布；sqlite_sequence 用独立完整性检查，不混入 schema.Hash。

### 6.3 五处边界归属
schema.Hash 未覆盖 sqlite_sequence → DEC-008 独立序列检查；SourceChanged 重排 → G + DEC-005（管理事务提交后才重读当前关系，关系不存在不得派发）；HasPolicyGen=false 跳过 → A 已冻结、Realm 规则由 Q3 承接（禁止旁路，Absent 参与快照比较）；多实例 epoch → DEC-005；Docker/GHCR 无 scope → DEC-003 及 Host/Registry scope 规则（不得虚构空/哨兵 scope 或绕过关系身份守卫）。

### 6.4 两份特别裁定
- SourceChanged 重排：关系缺失是当前任务失效而非普通探测失败；仅管理事务提交后允许重规划；重规划须重读 Endpoint/Host 关系与地址快照；关系仍不存在不派发；已重建则生成新关系 ID 与新票据；旧票据不得经 rerun/Retry/去重恢复有效性。
- Docker/GHCR scope：不假设官方入口无需关系身份；scope 是 Recovery 逻辑身份组成部分；空字符串、固定伪值、免检分支不得加入；family 适用范围与官方入口 Host scope 表达须对照任务书与 DEC-003，无明确定义前不创建缺乏逻辑身份的 Recovery 记录。

### 6.5 产物处置
九份文件单独暂存提交推送；三份原始 G-RED-A/B/C 内容不改；三个临时 worktree（g-red-a/b/c）在推送核验后清理，前序 worktree 不动。
