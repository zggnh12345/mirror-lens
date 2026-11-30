# DEC-004 Node/Endpoint generation 三方审查综合汇总（供裁决，非批准）

- 冻结输入：代码 7a3985ca；任务书 1f72046f/blob 317d566b；设计文档 61c1fa4；G 记录 blob c58fddaf；Q2 矩阵 blob 3e943618。五份 SHA 已核验有效，代码树=基线，三 worktree 共同输入哈希一致。
- 编排：3 个独立 worktree（dec4-a/b/c），detached 代码基线，互不读报告。主控抽查要害锚点（见 §2），不以自报为验收。
- 原始报告归档：dec4-archive/DEC004-DESIGN-A/B/C.md（SHA 复制前后一致）。共同输入快照在 dec4-archive/inputs/。
- 边界：只做设计审查与记录；未改代码/测试/Schema/DB、未改 DEC/G1 状态、未提交推送。DEC-003/005/010 保持 OPEN。

## 1. 一句话结论
冻结代码中 `node_gen`/`endpoint_gen` 全树 0 命中（主控 git grep 核实），两者是**待新增的 DB 身份层守卫**，不是现状能力。三方一致：必须建立与 relation_instance_id/credential_gen/policy_gen/Runner epoch 正交的两层 generation；当前 ABA 防御依赖进程内 slot.gen/attempt（重启失效）与 Host 级代次（粒度错配），无法覆盖 Endpoint 级证据。无任何一条发现要求重开 G 或改 DEC-001/002/009。

## 2. 主控抽查（实际执行）
| 断言 | 方式 | 结果 |
|---|---|---|
| node_gen/endpoint_gen 全树 0 命中 | `git grep -n -i 'node_gen\|endpoint_gen\|NodeGen\|EndpointGen' 7a3985ca -- '*.go' \| wc -l` | 0，属实 |
| AddSourceHost policy_gen=1 + recovery gen COALESCE 0 | `git show 7a3985ca:internal/store/hostcaps.go` 433-475 | 属实（VALUES ...1；ON CONFLICT policy_gen+1；recovery gen COALESCE(...,0)；ON CONFLICT DO NOTHING） |
| HasPolicyGen=false 跳过策略校验 | `git show ...commit.go` 56-59/152-165 | 属实 |
| 缺 registry_host_gen 行且 gen=0 放行并 INSERT OR IGNORE gen=0 | `git show ...commit.go` 171-184 | 属实 |
| 三份报告落盘、SHA 一致、worktree 仍在基线 | ls + sha256 + git rev-parse | 属实 |

## 3. 三方交付
| Agent | 报告 | 核心 |
|---|---|---|
| A 生命周期 | DEC004-DESIGN-A.md（20KB） | 24 条事件矩阵 E01–E24；明确增 gen/禁增 gen 边界；Node 级影响全部 Endpoint、Endpoint 级不连带 node_gen、不改 Round 一 Node 一票 |
| B 并发 ABA | DEC004-DESIGN-B.md（25KB） | 5 组交错时序；删除重建/停用恢复/Endpoint 退役重建 ABA；双守卫（DB 身份层 + 执行所有权层） |
| C 持久化兼容 | DEC004-DESIGN-C.md（20KB） | C1/C2/C3 载体候选；缺值默认 0 风险；10 类无法安全推导/不安全初始化案例；不确认 Schema |

## 4. 已证实事实（代码事实，冻结基线）
1. 无 node_gen/endpoint_gen 字段、无 Node/Endpoint 独立实体表（主控 git grep 0 命中；C 报告）。
2. 现有三类代次：Host 级凭据代次 `registry_host_gen`、Source×Host 策略代次 `source_realm_policy.policy_gen`、进程内 `sourceSlot.gen`/`attempt`（coord.go:19-22/225-284）与 Scheduler `s.gen[id]`（scheduler.go:316-360）。
3. Commit 守卫：caps 存在性（commit.go:141-147）、policy_gen（:152-165，HasPolicyGen=false 时整项跳过）、Host gen+digest（:167-190）；Retry 守卫更弱（probe_retry.go:129-149，无 policy_gen/摘要）。二者不等价（B）。
4. 现有 ABA 路径（均有代码依据）：删除后未重建被 caps 存在性挡住（安全）；删除后同 Host 重建 policy_gen=1、gen/digest 不变 → 旧 Commit 写新 Recovery（hostcaps.go:437 + commit.go:152-190/334-346）；旧 Retry 无 policy_gen → 改新行 retry_failures/next_probe_at（probe_retry.go:129-149）；停用再启用 enabled 读当前值、gen 不变 → 旧票据恢复写入权；Endpoint 退役重建票据无 endpoint_id/BaseURL 快照（commit.go:42-64 + hostprobe.go:511-526）。
5. 缺值默认 0 的不安全先例：recovery gen COALESCE 0（hostcaps.go:470-473）、policy_gen=1 复位（:435-441）、commit 缺凭据行 gen=0 放行并 INSERT（commit.go:173-183）、Registry gen 缺行 recovery_expire.go:117-118/recovery.go:81-82 按 0、probe_retry.go:175 按 -1。
6. 可复用的 fail-closed 范式：CredGenKnown/commit 三态、`gen` 不等即拒绝、HasCredential||Gen!=0 时缺行即 StaleSnapshot（C 报告，commit.go:171-183）。
7. DEC-008 `rebuildSequences` 丢 seq_old（main.go:1496/1508），若 AUTOINCREMENT 承载 gen 载体身份须先按 §9.3.1 单事务修复（既有裁决，不重开）。

## 5. 候选方案（设计建议，均未确认）
### 5.1 物理载体（C）
- C1：在 sources/新 Endpoint 实体加 node_gen/endpoint_gen 整数列，随实体生命周期持久化并保留删除后高水位。
- C2：独立 `node_generation(node_id,gen)` / `endpoint_generation(endpoint_id,gen)` 表，类比 trusted_mapping_generation，实体删行但高水位行保留。
- C3：从 relation_instance_id 关系维度派生守卫，node/endpoint gen 仍独立表示实体维度，三维正交互不替代。
- 三者均待裁决，不写 decision-register，不确认为已批准 Schema；DEC-003 对表归属/FK/CASCADE 的职责保留。

### 5.2 语义边界（A 事件矩阵，24 条摘要）
- 必须增 node_gen：Node(Logical Node) 级身份/配置实质变化、影响全部 Endpoint 的管理变更。
- 必须增 endpoint_gen：单 Endpoint 身份/地址/状态实质变化（含 DEC-009 退役旧 Endpoint 的 gen 终值）。
- 不应增 gen：健康观测、探测结果、吞吐量变化；普通探测调度；关系增删（由 relation_instance_id 承担）。
- DEC-009 衔接：改址=旧 Endpoint 退役（endpoint_gen 达终值、不复用）+ 新 Endpoint ID；node_gen 不变。
- 范围：Node 级变化影响该 Node 全部 Endpoint；Endpoint 级变化不得连带增 node_gen，不得改变"一 Node 一票"Round 身份。

### 5.3 并发守卫（B 交错时序，5 组）
- 线性化：Commit/Retry 各自 BEGIN IMMEDIATE 覆盖校验到 UPSERT，事务边界正确；谓词不完备（缺 node/endpoint gen、缺 Retry 的 policy_gen/摘要）。
- 交错场景：删除未重建（安全）；删除重建旧 Commit 写新 Recovery（ABA）；旧 Retry 污染新 Recovery 退避（ABA）；凭据轮换 CAS（安全）；进程内 slot gen/attempt（同进程安全、重启失效）。
- 双守卫：DB 身份层（relation_instance_id + node_gen + endpoint_gen + credential/policy 快照）+ 执行所有权层（attempt + DEC-005 fencing）。DEC-005 仍未裁。

## 6. 冲突与分歧
1. **载体分歧**：C1（实体列）vs C2（独立计代表）vs C3（关系维度派生）——主控不预选，待裁决。
2. **递增粒度**：A 主张严格区分 Node/Endpoint 事件（关系增删不增 gen）；B 发现 Host 级代次对 Endpoint 证据粒度错配；需裁决事件→gen 映射的精确集合。
3. **初始化口径**：C 列出 10 类无法安全推导案例，主张 fail-closed 显式初始化；与现行 COALESCE 0 / policy_gen=1 先例冲突。"缺失 gen 不得默认 0"来自用户 DEC-004 授权规格"语义隔离"节与 G-DESIGN-RECORD §8 的 fail-closed 范式，不是任务书单行逐字原文（RECHECK C-3）。
4. **待裁决范围**：A/B/C 均指出进程重启 attempt fencing 归 DEC-005、存储归属归 DEC-003、迁移归 DEC-008；不得借 DEC-004 提前裁决。

## 7. 待裁决问题（交用户）
1. 载体选 C1/C2/C3 或组合；是否引入独立 Endpoint 实体表（涉及 DEC-001 边界，sources.id=Logical Node、Endpoint 独立子实体、不引入 logical_nodes）。
2. 事件→gen 映射的精确集合：哪些管理操作必须增 node_gen、哪些必须增 endpoint_gen，尤其禁用/恢复/归档/恢复是否增 gen。
3. 初始值策略：缺失 gen 如何 fail-closed 初始化；是否设 gen=0 为"未知/未初始化"而非合法值；现有数据哪些可安全推导。
4. node_gen/endpoint_gen 与 relation_instance_id 的校验顺序、事务边界和票据字段契约（A-DESIGN-RECORD §1.1 已冻结唯一 UPSERT 键 (endpoint_id,family,scope)，G-DESIGN-RECORD §3:37 重申不变；不得改该键与字段契约）。
5. 是否需要独立于 DEC-005 的最小 fencing 约定（当前只能指向 DEC-005，不能提前裁）。
6. DEC-003/005/010 的接口依赖如何表达为"约束"而非"裁决"。

## 8. 边界声明
- SUMMARY 只综合三方证据，不选择载体、不形成 DEC 批准、不进入实现。
- A/B/C 原始报告只读保留；未改代码/测试/Schema/DB/任务书/decision-register/三份状态文件；未提交推送。
- 治理状态：DEC-003/004/005/010 OPEN；DEC-008 设计闭合 PASS（S1–S8 执行 NOT RUN、代码未授权）；DEC-009 APPROVED；G=C 已验收；G1-5 BLOCKED；G1 未 PASS；G2/生产/测试/Schema/DB 未授权。
