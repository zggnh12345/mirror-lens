# DEC-005 综合材料独立复核报告（DEC5-RECHECK）

> 性质：独立只读复核。复核人未参与 A/B/C 三方审查及主控汇总。除本报告外未改任何文件、未提交、未改 DEC 状态、未改 decision-register。
> 冻结基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`，独立 worktree `/opt/data/cache/scratch/3.5.27-review/dec5-recheck`，detached HEAD 实测一致，`git status --porcelain` 为空。
> 复核方法：所有代码断言一律 `git show <基线>:<path>` 回源，`git grep` 全树计数，SHA-256 逐份比对；不采信报告自报行号。
> 依据类型标注：**代码事实 file:line** / **记录事实 章节** / **设计建议** / **待裁决**。

---

## 0. 结论摘要

四项任务逐条核对结果：**约束一致性通过、代码锚点全部属实、三方分歧如实列出未被预消解、综合记录质量合格**。未发现会把 owner 命中误写成 0 的错误（SUMMARY 精确区分了"Runner 执行所有权 0"与"Gateway 调度层 owner 有命中"）。发现 2 处轻微记录措辞瑕疵（见 §4.5、§2.2 注），均不影响实质结论。DEC 状态、decision-register、A/B/C 原件均未改动。

---

## 1. 任务书约束一致性

### 1.1 正交隔离（Runner epoch/fencing/attempt 与 node_gen/endpoint_gen/relation_instance_id/credential_gen/policy_gen 不混同）

- **通过。记录事实。** SUMMARY §5.2 L47「epoch 与 Node/Endpoint gen、relation_instance_id 互不触发、互不替代，提交守卫同时全覆盖」；RECORD §3 用 7 行表格逐项分列归属（Runner epoch / fencing token / attempt 归 DEC-005；node_gen/endpoint_gen 归 DEC-004；relation_instance_id 归 G；credential_gen/policy_gen 为独立语义），L29「各维度互不触发、互不替代」。
- **记录事实。** A 报告 §5 正交矩阵（7 维逐维列出变化是否触发 epoch / 是否触发实体 gen）；B 报告 §2.1 五维票据、§4.4 共同底线第 3 条；C 报告 §0 维度表。**四份材料口径一致，无一维被另一维替代的表述。**
- **代码事实支撑（证明"混同"未被写入材料）。** `coord.go:22` attempt 注释自述「与 gen 正交」；冻结 Schema 无 relation_instance_id 列（C §4 引 `canonical.sql:305-310`）；四类新代次 token 在代码中 0 命中（见 §2.2）。
- 与上级裁决一致：G §12.1（G 记录 L97「两维正交，不互相替代」）、DEC-004 A5（DEC004 记录 L144「两类守卫必须同时存在、不互相替代」）均被逐字引用，未改写。

### 1.2 禁止"每进程启动递增全局 epoch"

- **通过。记录事实 / 待裁决。** SUMMARY §5.1 L43「禁止『每进程启动全局 +1』（G §12.1 / DEC-004 A5）」、§7.2 列为待裁决；RECORD §4 L37 明确禁止并注明出处；A §3 整节论证三点根因、B §2.2 末、B §4.2 fence 推进规则、C §6.4 均复述禁令。
- **权威依据核对（记录事实）。** G 记录 L98「不得让每个进程启动时递增同一个全局 epoch——多合法实例共享数据库时，后启动实例会误废止先启动实例的有效任务」；DEC-004 记录 L148 同义禁令。SUMMARY/RECORD 的转述与权威原文一致，未被弱化为建议。
- **待裁决。** 三份报告一致把"全局单调 vs 每实例+租约"列为未决（SUMMARY §6.2、RECORD §8.2、A §6 待裁决 2、B §7），未出现主控替用户选定任一形状。

### 1.3 不提前指定物理表

- **通过。记录事实。** RECORD §1 L8「不得提前指定物理表结构；先比较所有权与 fencing 模型，再裁定载体与线性化点」；SUMMARY §6.6 L60「物理载体……本轮不指定表结构」；A §4 节首「只给逻辑线性化点，不指定物理表/列/DDL（载体归 DEC-003）」；B 报告头 L6「不指定物理表/列名（载体归 DEC-003）」；C §4 待裁决 1「物理载体……归 DEC-003/DEC-004 后续层；本审查不预选」。
- **任务书侧佐证（记录事实）。** TASKBOOK L2920「当前不应直接开始写 `source_endpoints` 表」。材料未越界到 DDL/列名层级；RECORD §4 L36 仅把"若用 AUTOINCREMENT 须纳入序列门禁"写成约束，未指定表。

### 1.4 不提前裁决 DEC-003 / DEC-010

- **通过。记录事实。** RECORD 头 L5「不得提前裁决 DEC-003/010（DEC-004 已裁决 PASS 但状态文件未改）」、L8「不解除 G1-5」、§9 L71「不标 APPROVED、不写 decision-register、不改 DEC/G1 状态」；SUMMARY 头 L6「DEC-003/004/010 保持 OPEN」、§8 L77 治理状态逐项列出。
- **与 DEC-004 裁决一致（记录事实）。** DEC004 记录 L153/L155 明确「DEC-003：具体 DDL/外键/CASCADE/清理/数据映射/迁移结构归 DEC-003」「DEC-010：聚合算法/健康状态归属/状态权重/调度策略归 DEC-010」；SUMMARY §7.10、RECORD §8.10 把它们列为"表达为约束而非裁决"的待裁决项，没有代入任何 DEC-003/010 取值。
- **未预裁决下游 DEC 的反向验证。** 材料未给 DEC-003 的表归属、未给 DEC-010 的健康聚合算法；对 DEC-008 仅引用"S1–S8 NOT RUN"的既有事实，未推进状态。

---

## 2. 代码锚点抽查（SUMMARY §2/§4 关键断言回源）

### 2.1 逐锚点核验表

| # | SUMMARY 断言 | 回源实测（代码事实） | 判定 |
|---|---|---|---|
| 1 | 进程内状态 + 单实例假设 | `coord.go:16` 原文「单实例部署假设：内存代次只保证单进程内顺序」。`:19-27` sourceSlot 含 mu/gen/attempt/inflight/rerun/rerunTier/cancel，均为内存字段、无落库路径。`runner.go:78-80` roundGate/activeRound/roundSeq 内存；`p0_1_engine.go:16-60` lease/acquireLease/Close 内存；`hostprobe.go:105-112` probeState.running 内存（注释自述"只是进程内的执行互斥标记"） | **属实** |
| 2 | fencing/node_gen/endpoint_gen/relation_instance_id 在 Runner 写路径 0 命中 | `git grep` 基线：`node_gen`/`endpoint_gen`/`relation_instance_id`/`fencing_token`/`owner_epoch` 全树各 **0** 命中；`fencing` 全树 1 命中但位于 `docs/3.5.2-a2-design.md:262`（设计文档描述"多实例需要……fencing token"），`internal/runner/` 内 0 命中 | **属实**（见 §2.2 精度注） |
| 3 | owner 命中属 Gateway 调度层，非 Runner 执行所有权 | `internal/scheduler/lease.go:176/207/215-216` Owner/租约注释；`internal/unified/claim.go:50/74/93/101/106/113/140/153/182` `owner string` 字段与比较；均为 Gateway 请求级调度/命名空间，非 Runner 持久化执行所有权 | **属实** |
| 4 | commitIfValid 只校验 gen，commitIfRoundValid 校验 gen+attempt | `coord.go:225-235`：`if sl.gen != gen { return false,nil }`——**只有 gen**；`coord.go:247-255`：`if sl.gen != gen || sl.attempt != attempt`——**gen+attempt 双维** | **属实**（两路径守卫不一致） |
| 5 | roundRegister 覆盖式赋值 | `round_lifecycle.go:59` `rd.members[id] = roundMember{baseURL: baseURL, gen: gen}`——map 直接赋值、无"已存在则返回 false"分支；`:56` 检查 `rd.sealed \|\| !rd.valid` | **属实** |
| 6 | sealed vs valid 职责分离 | `round_lifecycle.go:70-79` roundSeal 只置 `sealed=true`、不改 members/valid；`:85-99` roundEnd 置 `valid=false`。`coord.go:247-284` commitIfRoundValid 全文只读 `rd.valid`（:267）不读 `sealed` | **属实** |
| 7 | hosts.go 直写 Store 绕过协调器 | `api/hosts.go:88` AddSourceHost、`:115` RemoveSourceHost、`:145` SetSourceHostEnabled，其后 `:96/:123/:153` 仅 `s.eng.Changed()`；不增 gen、不使 Round 失效 | **属实** |
| 8 | Retry 守卫缺口 + 两 gen 同源 | `probe_retry.go:94` BEGIN IMMEDIATE；`:129-149` UPDATE 谓词含 `gen=?`、`registry_host_gen.gen=?`、enabled/caps，**无** policy_gen/digest/endpoint/relation/attempt；`:145/:147` 两处均传 `r.Gen`，同源 | **属实** |
| 9 | 三写点分离 | `p0_1_pipeline.go:211` AddCheck（独立 SQL）、`:231` TouchProbe（独立 SQL）、`:246` CommitHubProbe（自身单事务）；仅后者开 BEGIN IMMEDIATE；外围 `sl.mu` 不能替代 DB 守卫 | **属实** |

### 2.2 精度注（非实质性）

- **【代码事实】+【记录事实】** SUMMARY §2 表格写「`git grep fencing/node_gen/endpoint_gen/relation_instance_id` 全树 → 0 命中」。严格按全树裸 grep，`fencing` 实为 **1 命中**（`docs/3.5.2-a2-design.md:262`），其余四 token 为 0。SUMMARY §1 的措辞「在 Runner 写路径全树 0 命中」是准确的（该命中在 docs/ 设计文档、非 Runner 代码）；§2 表格省略了"代码/Runner 路径"限定，属轻微措辞不严谨，不影响"Runner 写路径无持久化 fencing"的实质结论。**建议**（设计建议）：§2 表格把 grep 范围写成"代码树/internal/runner"或注明"fencing 唯一命中在历史设计文档"。
- **【代码事实】** `git grep` 8-hex 前缀 `ee23c410`/`ab157043`（SUMMARY 头称"blob"）实际是 G 记录与 DEC-004 记录的 **SHA-256 内容前缀**（实测 `sha256sum inputs/G-DESIGN-RECORD.md = ee23c4100be0…`、`inputs/DEC004-DESIGN-RECORD.md = ab15704319e7…`），并非 git blob SHA（其 git hash-object 分别是 `c58fddaf…`/`08d28ae4…`）。TASKBOOK 的 `317d566b` 才是真 git blob、`eb271733` 是真 SHA-256，标注正确。属轻微标签误用，不影响可追溯性（SHA-256 可核）。**建议**（设计建议）：把 G/DEC-004 的 `ee23c410`/`ab157043` 标注改为"sha256 前缀"以免与 git blob 混淆。

---

## 3. 三方分歧核对（SUMMARY §6 是否如实列出、是否被主控预消解）

五项实质分歧逐条核对：

| 分歧 | A/B/C 原始立场 | SUMMARY §6 | 是否被预消解 |
|---|---|---|---|
| 运行模型单活/多实例/主备 | A §2.4/§6 待裁决 1；B §4 三模型并列、§7 待裁决；C §6.4 待裁决 | §6.1 列出，§5.1「三选一，主控不预选」 | **否**。RECORD §6 三选一并列、§8.1 待裁决；A/B/C 均未替用户选 |
| fence 全局 vs 每实例+租约 | A §3 反"全局启动+1"但不自定形状；B §4.2 每实例+租约并列、§4.4 待裁决；C §6.4 待裁决 | §6.2 列出，§5.1 三模型均列 | **否**。SUMMARY §7.2 列为待裁决 |
| `>=` vs `>` 幂等 | B §2.3 用 `>=`、§5.2 末明确"用 >= 还是 > 待裁决"；A 未定；C 未定 | §6.3 列出，§5.3「`>=` vs `>` 幂等语义待裁决」 | **否**。RECORD §5 同义待裁决 |
| 三写点合并 vs 独立 | B §6 末明确"本审查不预选"；A §1.4/§4 L3 只给线性化要求；C §5 按 Retry 独立路径 | §6.4 列出，§5.3/§7.4 待裁决 | **否**。SUMMARY §7.4 列为待裁决 |
| commitIfValid attempt 缺口 | C §1 代码事实+"建议补 attempt"但 §1 待裁决 2 明列；A 未提该路径差异；B §1.3 记录差异不裁决 | §6.5 列出（代码事实+是否统一双维待裁决），§7.5 待裁决 | **否**。RECORD §7 同义待裁决 |

- **记录事实。** SUMMARY §6 六条中，前五条与上表一一对应，第六条（物理载体）为下游 DEC 边界；§7 「待裁决问题（交用户）」共 10 条，逐条覆盖上述五项并扩展。RECORD §8 待裁决清单同样 10 条，与 SUMMARY §7 对齐。
- **主控未预消解的证据（记录事实）。** 三份报告的"设计建议"均带"候选语义，需逐项裁决"限定（A §7 边界、B §8 边界、C §8 边界），SUMMARY §5 标题即「候选模型（设计建议，均未确认）」，§8 L75「SUMMARY 只综合三方证据，不选择运行模型、不形成 DEC 批准、不进入实现」。
- **独立性说明（记录事实）。** SUMMARY 头 L4 声明三 worktree 互不读报告、主控抽查要害锚点（§2 已执行并逐条给出结果）。TASKBOOK §21.5/§24.6.6 要求主控"独立核验、不得只做文字汇总"——本复核 §2 的回源结果证明主控抽查确为实做而非自报。

---

## 4. 综合记录质量

### 4.1 事实 / 候选 / 冲突 / 待裁决的区分

- **通过。记录事实。** SUMMARY 四段结构清晰：§4「已证实事实（代码事实，冻结基线）」、§5「候选模型（设计建议，均未确认）」、§6「冲突与分歧」、§7「待裁决问题（交用户）」。§4 每条带 file:line，§5 每条标"待裁决/候选"。
- RECORD 同样区分：§2「已证实基线（代码事实）」、§3「拟议语义隔离（待裁决，不批准）」、§4–§7 均标"待裁决"、§8「待裁决清单」。
- 三份原始报告各自按 `【代码事实 file:line】/【设计建议】/【待裁决】/【任务书约束】/【G 记录】/【DEC-004 记录】` 六类标注（A 头 L5、B 头 L6、C 头 L7），分类粒度高于 SUMMARY。

### 4.2 RECORD 未标 APPROVED / 未写 decision-register / 未提前裁决下游 DEC

- **通过。记录事实。** RECORD 标题即「拟议设计记录（待裁决，非批准）」；头 L3「不构成 DEC-005 批准、不解除 G1-5、不授权实现」；L5「状态：DEC-005 = OPEN」；§9 L71「不标 APPROVED、不写 decision-register、不改 DEC/G1 状态、不进入实现」。
- **文件级核对（代码事实/记录事实）。** 复核 worktree `git status --porcelain` 为空，未产生 decision-register 写入；RECORD 与 SUMMARY 均无 APPROVED 字样指向 DEC-005/003/010（DEC-009 APPROVED 为引用既有治理事实，非本轮写入）。

### 4.3 三份原始 A/B/C 是否只读保留

- **通过。记录事实/文件校验。** 原件哈希与归档副本逐份一致：
  - A：`fe60b941…f0676196`（`dec5-a/DEC005-DESIGN-A.md` == `dec5-archive/DEC005-DESIGN-A.md`）
  - B：`cad2249a…d16fb5f`（`dec5-b/…B.md` == `dec5-archive/…B.md`）
  - C：`4b41105e…a924a`（`dec5-c/…C.md` == `dec5-archive/…C.md`）
- 共同输入快照 TASKBOOK SHA-256 `eb271733…` 与 git blob `317d566b` 内容实测一致；G/DEC-004 快照 SHA-256 与 SUMMARY 所列前缀一致。三份原件未被归档动作覆盖。

### 4.4 特别核实：SUMMARY 是否把 owner 命中误写成 0

- **未误写，判定精确。记录事实 + 代码事实。**
  - SUMMARY §1：「fencing/node_gen/endpoint_gen/relation_instance_id 在 Runner 写路径全树 0 命中（**owner 一词有命中但属 Gateway 调度层 lease/claim，与 Runner 执行所有权不是同一概念**）」。
  - SUMMARY §2 表格：「持久化执行所有权守卫 0 命中……属实（0 命中）；**owner 命中属 Gateway 层（scheduler/lease、unified/claim），非 Runner 执行所有权**」。
  - SUMMARY §4.3：「……在 Runner 写路径 0 命中；**owner 命中为 Gateway 调度层**」。
  - RECORD §2 同义精确表述（L12）。
  - 代码实测：`owner` 全树确有命中，`internal/scheduler/lease.go` 与 `internal/unified/claim.go` 为 Gateway 请求级调度/命名空间；四 token（fencing/node_gen/endpoint_gen/relation_instance_id）在 Runner 代码为 0。**SUMMARY 没有把 owner 写成 0，而是明确区分"Runner 执行所有权 0"与"Gateway 调度层 owner 有命中"——与任务要求完全一致。**

### 4.5 记录质量瑕疵汇总（不影响实质结论）

1. **【设计建议】** §2 表格 "全树 0 命中" 未限定代码/Runner 路径，`fencing` 全树 1 命中在历史设计文档（见 §2.2 注 1）。
2. **【设计建议】** SUMMARY/RECORD 头把 `ee23c410`/`ab157043` 标为 "blob"，实为 SHA-256 前缀（见 §2.2 注 2）。

---

## 5. 复核结论

| 任务 | 结论 |
|---|---|
| 1 任务书约束一致性 | **通过**：正交隔离、禁全局 epoch 启动递增、不指定物理表、不提前裁决 DEC-003/010 四项均与任务书/G/DEC-004 一致 |
| 2 代码锚点抽查 | **通过**：9 项断言全部回源属实；2 处措辞瑕疵见 §2.2/§4.5 |
| 3 三方分歧核对 | **通过**：5 项实质分歧在 SUMMARY §6 如实列出，§5/§7 与 RECORD §6/§8 均未预消解 |
| 4 综合记录质量 | **通过**：事实/候选/冲突/待裁决分列；RECORD 未标 APPROVED/未写 decision-register/未裁决下游；A/B/C 只读保留；owner 命中未被误写成 0 |

**总体判定：DEC-005 综合材料（SUMMARY + RECORD）可作为交用户逐项裁决的审阅材料。** 本复核为证据与一致性判定，不推进任何 DEC 状态、不构成批准或实现授权（**待裁决**）。发现的两处瑕疵均为措辞/标签层面，建议主控在下一轮汇总时按 §2.2 修正，但不要求重做三方报告、不回改 A/B/C 原件。

---

## 6. 边界声明

- 本报告仅写入 `/opt/data/cache/scratch/3.5.27-review/dec5-recheck/DEC005-RECHECK.md`，是本次复核唯一写入的文件。
- 未改代码/测试/Schema/DB/任务书/decision-register/任何治理状态文件；未改 A/B/C 原件与归档；未提交、未推送。
- 复核 worktree 保持 detached 在冻结基线 `7a3985ca`，HEAD 与 `git status` 在写完本报告后除该未跟踪报告外无变化。

## 附：主控对 RECHECK 瑕疵的处置（归档补记，不改上方复核原文）
1. **fencing 全树命中范围（已修正措辞）**：RECHECK 指出 SUMMARY §2 表格"全树 0 命中"在裸 grep 下有 1 命中（docs/3.5.2-a2-design.md:262 历史设计文档、非 Runner 代码）。主控回源核实属实。已将 SUMMARY §1/§2 表格精确化为"Runner 写路径 0 命中；裸 fencing 全树 1 命中在历史设计文档"。"Runner 写路径无持久化 fencing"结论不变。
2. **G/DEC-004 哈希标签（已修正）**：RECHECK 指出 SUMMARY 头把 `ee23c410`/`ab157043` 标为 blob，实为 SHA-256 前缀（git blob 分别 c58fddaf/08d28ae4）。主控用 git rev-parse + sha256 核实属实，已在 SUMMARY 头行改为同时标注 git blob 与 sha256 前缀。TASKBOOK 的 317d566b（git blob）/eb271733（sha256）标注正确，未动。
- 三处修正只落在 SUMMARY 的措辞与标签；A/B/C 原始报告、RECHECK 复核原文未改。
