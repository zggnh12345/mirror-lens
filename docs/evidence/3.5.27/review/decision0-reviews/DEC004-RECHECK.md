# DEC-004 综合材料独立复核报告（DEC4-RECHECK，只读）

- 复核对象：`dec4-archive/DEC004-DESIGN-SUMMARY.md`（72 行）、`DEC004-DESIGN-RECORD.md`（74 行）、原始 `DEC004-DESIGN-A/B/C.md`、共同输入 `inputs/`。
- 复核基线：独立 worktree `/opt/data/cache/scratch/3.5.27-review/dec4-recheck`，`git rev-parse HEAD = 7a3985cae60f6a3ff9374d0ddcc32224c007e88a`，`git status --porcelain` 为空。
- 复核性质：只读；未改任何文件（本报告除外）、未改 DEC 状态、未写 decision-register、未提交、未推送。
- 依据类型标注：**【代码事实 file:line】**（`git show 7a3985ca:<path>` 现场核实）/ **【记录事实 章节】** / **【设计建议】** / **【待裁决】**。

---

## 1. 任务书约束一致性

| # | 约束 | 核对结论 | 依据 |
|---|---|---|---|
| 1.1 | 七类身份语义隔离（node_gen / endpoint_gen / relation_instance_id / credential_gen / policy_gen / Runner epoch / attempt 不混同） | **一致**。RECORD §3 表格逐项列出七类并各自标注归属：node_gen/endpoint_gen 归 DEC-004、relation_instance_id 标"G 已裁决，不替代"、credential_gen/policy_gen 标"独立语义，不借用"、Runner epoch/attempt 标"DEC-005，不提前裁"。SUMMARY §4.7/§5.3/§7.4 反复申明"双守卫不替代、不合并"，A §5 严禁项表、B §6 双层正交防线、C §1 C3 均保持同口径。任务书冻结 blob `317d566b` L1316–1326 明确"Node generation 与 Endpoint generation 是两层独立身份，不能互相替代"，G 记录 §2.8 明确"Credential、Realm、Node、Endpoint 状态各用独立守卫，不得混为 relation_gen"，综合材料未违反。 | 【记录事实 SUMMARY §4/§5/§7、RECORD §3；代码事实 taskbook 317d566b L1316–1326、G-DESIGN-RECORD §2.8】 |
| 1.2 | 缺失 gen 不默认 0 | **一致（方向正确，但缺可回溯锚点，见 caveat C-2）**。SUMMARY §6.3 明写"缺失 gen 不得默认 0（用户冻结约束）"；RECORD §7 明写"缺失 gen 不作合法 0；须 fail-closed 显式初始化"；两文都把 `COALESCE 0`、`policy_gen=1`、缺凭据行 gen=0 放行列为**不安全先例**而非可复用初值。代码侧这些先例真实存在（详见 §2.3–2.5）。 | 【记录事实 SUMMARY §6.3、RECORD §7；代码事实 hostcaps.go:470-473 / 435-441、commit.go:173-183】 |
| 1.3 | Node 一票语义不被 gen 改变 | **一致**。RECORD §3 末段与 A §3 末段均写"Node 级变化影响该 Node 全部 Endpoint；Endpoint 级变化不得连带增 node_gen；不得改变一 Node 一票"；A §3 明写"gen 不入分母/注册位，Round 成员=Node（TASKBOOK L484-486）"。任务书 L106/147/392、T98/T49 均冻结一票语义，综合材料未把多 Endpoint 变成多投票主体。 | 【记录事实 RECORD §4、A §3/§5；代码事实 taskbook L106/147/392、T98】 |
| 1.4 | 不提前裁决 DEC-003/005/010 | **一致**。SUMMARY §6.4、§7.6 与 RECORD §8 均把下游 DEC 表述为"仅约束、不裁决"；RECORD §6 头声明 DEC-004 OPEN、不提前解决 003/005/010；登记表读回 DEC-003/004/005/010 仍为 OPEN（DEC-001/002/008/009 APPROVED），与综合材料声称的治理状态相符。B §6.2、C §5/§9 也明确不替 005 裁运行模型、不替 003 裁 PK/FK/CASCADE。 | 【记录事实 RECORD 头/§8、SUMMARY §6.4/§7.6/§8；记录事实 DECISION-REGISTER.md §1 行14/16/20】 |
| 1.5 | G=C 与 A 票据契约不被改 | **G=C 一致；A 票据契约存在引用锚点歧义（caveat C-1）**。SUMMARY §7.1/§6.4 与 RECORD §3/§6 均把 relation_instance_id 标为"G 已裁决、不替代"，未重开 G。RECORD §8 写"A 票据契约：唯一 UPSERT 键 (endpoint_id,family,scope) 不变；不改 A 已冻结的键与字段契约"，SUMMARY §7.4 写"A 已冻结票据契约，不得改 A 的 UPSERT 键"——方向上守住了"不改键"，但 DEC4-A 原文 §6 实际把票据字段列为【待裁决】，键 `(endpoint_id,family,scope)` 出自 G-DESIGN-RECORD §3 L37（"A 裁决不变"，指 G 层裁决 A 而非 DEC4-A 生命周期审查报告）。 | 【记录事实 RECORD §8、SUMMARY §7.4；对照 A §6、G-DESIGN-RECORD §3 L37】

## 2. 代码锚点抽查（回冻结基线 `git show` 现场核实）

| # | SUMMARY §2/§4 断言 | 复核结果 | 依据 |
|---|---|---|---|
| 2.1 | node_gen/endpoint_gen 全树 0 命中 | **属实**。`git grep -n -i -E 'node_gen\|endpoint_gen\|NodeGen\|EndpointGen' 7a3985ca -- '*.go' | wc -l` = 0。 | 【代码事实 git grep @ 7a3985ca】 |
| 2.2 | `AddSourceHost` policy_gen=1 | **属实（含 ON CONFLICT +1）**。`VALUES(?,?,?,?,1,?)`，`ON CONFLICT ... policy_gen=source_realm_policy.policy_gen+1`。 | 【代码事实 internal/store/hostcaps.go:435-441】 |
| 2.3 | recovery gen `COALESCE(...,0)` | **属实**。`VALUES(..., 'initial', COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0), ...) ON CONFLICT DO NOTHING`。 | 【代码事实 internal/store/hostcaps.go:470-473】 |
| 2.4 | HasPolicyGen=false 旁路 | **属实**。`if p.HasPolicyGen { ... }` 包裹整段 policy_gen 校验；字段注释明写"HasPolicyGen=false 时跳过校验（兼容历史测试/调用方）"。 | 【代码事实 internal/store/commit.go:56-59、152-165】 |
| 2.5 | 缺凭据行 gen=0 放行并 INSERT OR IGNORE gen=0 | **属实**。`ErrNoRows` 分支：`if p.HasCredential || p.Gen != 0 { StaleSnapshot }`，否则 `INSERT OR IGNORE ... VALUES(?,0,'',?)`。 | 【代码事实 internal/store/commit.go:173-183】 |
| 2.6 | Commit 守卫集合 | **属实**：sources.status 非 archived(129-140) → caps 存在且 enabled(141-151) → policy_gen 快照(152-165，旁路如 2.4) → Host gen+digest 三态(167-190) → UPSERT recovery(334-346)，校验与写入同 `BEGIN IMMEDIATE`。SUMMARY §4.3 描述准确。 | 【代码事实 internal/store/commit.go:102-120、123-190、334-346】 |
| 2.7 | Retry 守卫集合（弱于 Commit） | **属实**：`BEGIN IMMEDIATE`(94) → `gen=?`(133/145) + `EXISTS(registry_host_gen g.gen=?)`(136-137/147) + sources/caps 存在(138-149)；**无 policy_gen、无 CredDigest**，写集合仅 `next_probe_at/retry_failures/updated_at`。SUMMARY §4.3"二者不等价"成立。 | 【代码事实 internal/store/probe_retry.go:94-149】 |
| 2.8 | 其它 §4 辅助锚点 | `sourceSlot{mu,gen,attempt,...}` 与"内存代次只保证单进程顺序"属实（coord.go:16/19-27）；`commitIfValid` 持锁校验 gen（coord.go:225-235）；缺行按 0 属实（recovery_expire.go:117-118、recovery.go:81-82）；Retry 缺行按 -1 属实（probe_retry.go:173-175）；`rebuildSequences` 丢 `seq_old` 属实（main.go:1496 DELETE、1508 仅按 max(id) 插入）。 | 【代码事实 internal/runner/coord.go:16/19-27/225-235、internal/store/recovery_expire.go:117-118、internal/store/recovery.go:81-82、internal/store/probe_retry.go:173-175、cmd/db-migrate/main.go:1496/1508】 |

抽查结论：SUMMARY §2 五项、§4 七组断言**全部与冻结基线一致，未发现虚构锚点或语义夸大**（一项限定见 caveat C-1）。

## 3. 三方分歧核对（SUMMARY §6 是否如实列出、未被主控预消解）

| 分歧 | A/B/C 原始立场 | SUMMARY §6 记录 | 判定 |
|---|---|---|---|
| 载体 C1/C2/C3 | C §1 提 C1（实体整数列+删除后高水位）/ C2（独立 generation 表，删实体行留高水位）/ C3（relation_instance_id 派生关系维度，三维正交），并明写"均待裁决、不确认 Schema"。 | §5.1 三候选逐条列出并标"三者均待裁决，不写 decision-register"；§6.1 再列"载体分歧……主控不预选，待裁决"。 | **如实列出，未预消解**。【记录事实 C §1、SUMMARY §5.1/§6.1】 |
| 递增粒度 | A §1 事件矩阵 E01–E24 + §2 归总（E03–E10 增 node_gen、E11–E14 增 endpoint_gen、E15–E24 不增）；B §5 指出 Host 级代次对 Endpoint 证据粒度错配、过宽/过窄双向风险。 | §5.2 列 A 事件原则、§6.2 明写"A 主张严格区分 Node/Endpoint 事件……B 发现 Host 级代次对 Endpoint 证据粒度错配；需裁决事件→gen 映射的精确集合"，且 §7.2 把精确集合列回待裁决。 | **如实列出，未预消解**。【记录事实 A §1/§2、B §5、SUMMARY §5.2/§6.2/§7.2】 |
| 初始化口径 | C §2/§8 列 10 类不安全初始化案例，主张 fail-closed 显式初始化、缺值拒绝不默认 0；与代码中的 COALESCE 0 / policy_gen=1 先例直接冲突。 | §6.3 明写"C 列出 10 类无法安全推导案例，主张 fail-closed 显式初始化；与现行 COALESCE 0 / policy_gen=1 先例冲突；缺失 gen 不得默认 0（用户冻结约束）"，§7.3 列为待裁决。 | **如实列出，未预消解**。【记录事实 C §2/§8、SUMMARY §6.3/§7.3】 |
| 是否夹带下游裁决 | B §6/§8、C §9 均把 attempt/fencing 归 DEC-005、pk/fk 归 DEC-003、序列归 DEC-008。 | §6.4、§7.5–7.6 明确"不得借 DEC-004 提前裁决""依赖表达为约束而非裁决"。 | **未预消解**。【记录事实 SUMMARY §6.4/§7.5/§7.6】 |

三份原始报告只读保留：A/B/C 的 SHA-256 现场取值为 `6089604e…`、`46d2db3b…`、`460eb0d2…`（完整值见复核附录），文件未出现在任何写入操作；SUMMARY §8 与 RECORD §10 均声明"原始报告只读保留、未改代码/测试/Schema/DB/任务书/decision-register/三份状态文件、未提交推送"。【记录事实 SUMMARY §8、RECORD §10】

## 4. 综合记录质量

| # | 检查项 | 结论 | 依据 |
|---|---|---|---|
| 4.1 | SUMMARY 区分已证实事实/候选方案/冲突/待裁决 | **区分清楚**：§4 已证实事实（代码事实，7 条，逐条带 file:line）、§5 候选方案（设计建议，均未确认）、§6 冲突与分歧（4 条）、§7 待裁决问题（交用户，6 条），四类互斥、无混写。 | 【记录事实 SUMMARY §4–§7】 |
| 4.2 | RECORD 未标 APPROVED | **未标**：标题"拟议设计记录（待裁决，非批准）"、头行"不构成 DEC-004 批准、不解除 G1-5 阻断、不授权实现"、状态行"DEC-004 = OPEN"、§10"不标 APPROVED"。全文无一处把 DEC-004 写成 APPROVED / REVIEWED。登记表读回 DEC-004 仍 OPEN。 | 【记录事实 RECORD 头/§10、DECISION-REGISTER.md §1 行14】 |
| 4.3 | RECORD 未写 decision-register | **未写**：§6/§10 明确"不写 decision-register、不改任何 DEC/G1 状态"；归档 `inputs/DECISION-REGISTER.md` 读回 DEC-004 行仍为 OPEN、B-04 仍"待 G1-2/G1-4 填充"，未见 DEC-004 登记条目。 | 【记录事实 RECORD §6/§10、DECISION-REGISTER.md §1–§2】 |
| 4.4 | RECORD 未提前裁决下游 DEC | **未提前裁决**：§8 只写依赖约束（DEC-003 归属/FK/CASCADE、DEC-005 epoch/fencing、DEC-008 迁移、A 键契约保持）；§9 六项全部为"交用户逐项裁定"。【记录事实 RECORD §8/§9】 | 【记录事实 RECORD §8/§9】 |
| 4.5 | 原始 A/B/C 只读保留 | **保留**：三份文件内容完整（121/226/120 行），无覆盖痕；SUMMARY §3 与 §8、RECORD §5 等只引用不改写。 | 【记录事实 SUMMARY §3/§8、文件行数与 sha256】 |

### Caveats（记录瑕疵，不构成实质不实，但影响独立可复核性）

- **C-1【记录事实 SUMMARY §7.4 / RECORD §8；待补锚点】**："A 已冻结票据契约 / 不得改 A 的 UPSERT 键"中的"A"存在归属歧义。DEC4-A 报告 §6 明写票据字段为【待裁决】；`(endpoint_id,family,scope)` 唯一键实际出自 G-DESIGN-RECORD §3 L37 的"A 裁决不变"（指 G 层裁决 A）。综合材料守住了"不改键"的结论方向，但把 G 层裁决 A 的键契约表述成 DEC4-A 已冻结契约，锚点不精确，建议后续版本明确写成"G 裁决 A 冻结的 Recovery 唯一键"。**【记录事实 + 待裁决】**
- **C-2【记录事实 SUMMARY 头行；待补证据】**：归档 `inputs/TASKBOOK.md` 为节选快照（88,326 B），与 SUMMARY 头行声明的冻结 blob `317d566b`（155,607 B）**内容不一致**——git 计算其 blob 为 `4a4cd771…`，缺失 §6.4/§6.5 正文；G/Q2 快照与 `c58fddaf`/`3e943618` 仅差文件末换行符（内容一致）。这属于归档快照与声明锚点的证据链瑕疵：独立复核无法仅凭归档复现主控的"五份 SHA 已核验有效"。关键语义（双层代次不可互替 L1316–1326、一票 L106/147/392）在完整 blob 与节选快照中均可核对，故不影响四项任务的实质结论。**【记录事实】**
- **C-3【记录事实 SUMMARY §6.3 / RECORD §2/§7；待补锚点】**："用户冻结约束：缺失 generation 不得默认 0"在归档 TASKBOOK 快照与冻结 blob `317d566b` 中均未找到逐字条款锚点。综合材料的处置方向（把 COALESCE 0 / policy_gen=1 列为不安全先例、要求 fail-closed）与 G §8"整数上限失败关闭不回绕"一致，但该约束本身的记录来源目前只有综合材料的自述，建议补一条用户裁决/任务书行号作为可回溯依据。**【记录事实 + 待裁决】**

---

## 5. 总体结论

1. **任务书约束一致性：通过（附 C-1/C-3 记录锚点瑕疵）**。七类身份隔离、缺 gen 不默认 0、Node 一票、不提前裁决下游 DEC、G=C 与键契约不改，五项语义在 SUMMARY/RECORD 中与任务书冻结条款及既有裁决保持一致，未发现越权裁决或语义混同。
2. **代码锚点抽查：通过**。SUMMARY §2 五项断言与 §4 七组断言全部回 `git show 7a3985ca` 复核属实；node_gen/endpoint_gen 0 命中、policy_gen=1、recovery COALESCE 0、HasPolicyGen 旁路、缺凭据行 gen=0、Commit/Retry 守卫集合及不等价结论均无误。
3. **三方分歧核对：通过**。C1/C2/C3 载体、递增粒度、初始化口径三项实质分歧在 SUMMARY §6 如实列出且未被主控预消解，三份原始报告只读保留。
4. **综合记录质量：通过（附 C-2 归档快照瑕疵）**。SUMMARY 四类信息分区清晰；RECORD 未标 APPROVED、未写 decision-register、未提前裁决下游 DEC。
5. **治理状态未变**：DEC-003/004/005/010 仍 OPEN，DEC-008 设计闭合 PASS（S1–S8 NOT RUN）、DEC-009 APPROVED、G1-5 BLOCKED、G1 未 PASS，无 G2/生产/Schema/DB 授权。本轮复核未改任何 DEC 状态，未构成批准。

（报告结束。本轮仅创建 `DEC004-RECHECK.md` 一个文件；复核 worktree `git status --porcelain` 为空。）

## 附：主控对 RECHECK 瑕疵的处置（归档补记，不改上方复核原文）
1. **C-2 TASKBOOK 快照截断（属实，已修复）**：RECHECK 报 `dec4-archive/inputs/TASKBOOK.md` 为 88KB 节选、与 317d566b（155607B）不符。根因是主控导出时工具输出截断。已用 `git show 1f72046f:docs/3.5.27-unattended-delivery.md` 完整 blob 重写归档及四个 worktree 的 TASKBOOK.md 快照，现各为 155607B、sha256 `eb2717335ae11adfa…`，与 317d566b 内容一致。此前依赖该快照的复核结论不受影响（RECHECK 直接回冻结版本 git show 核验锚点，未依赖快照全文）。
2. **C-1 A 票据契约锚点（措辞精确化，结论不变）**：SUMMARY §7.4/RECORD §8 称 `(endpoint_id,family,scope)` 为"A 已冻结票据契约"。经核 A-DESIGN-RECORD §1.1 确实冻结该唯一 UPSERT 键，G-DESIGN-RECORD §3:37 只是重申"A 裁决不变"。故"A 已冻结"表述成立；为消除歧义，SUMMARY §7.4/RECORD §8 已补锚点：A-DESIGN-RECORD §1.1 冻结、G §3:37 重申。DEC4-A 原文 §6 把票据字段列待裁决不影响该键已冻结的事实。
3. **C-3 缺失 gen 不默认 0 的逐字锚点（来源说明）**：该约束来自用户 DEC-004 授权规格"语义隔离"节（"缺失 generation 不得未经证明默认为 0"）与 G-DESIGN-RECORD §8（凭据三态 fail-closed 范式），SUMMARY §6.3/RECORD §2 已补此来源说明；它不是任务书某单行的逐字原文，而是用户授权规格的冻结约束，措辞已据此校正。
- 三份原始 A/B/C 报告未改动；三处处置只落在 SUMMARY/RECORD 的措辞与快照文件，不动复核原文。
