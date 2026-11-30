# G-C 独立只读审查 — 关系代次的持久化载体、初值/递增、FK/级联、清理与存量迁移

> 范围：Mirror Lens 3.5.27，冻结代码 `7a3985ca`、任务书 `1f72046`、Q2 矩阵 `fd8b2bc`、A 记录 `decision0-reviews/A-DESIGN-RECORD.md`。
> 隔离工作区：`/opt/data/cache/scratch/3.5.27-review/consolidated-audit`（HEAD 为 `a920cb1a728523f3dea66ee78d00b6741c71f66f`，仅 docs 增量；本次审查所读三个生产源文件 `canonical.sql` / `hostcaps.go` / `cmd/db-migrate/main.go` 的 blob 哈希与 `7a3985ca` 中对应 blob 逐一相同：`fc4846…`/`3a2a4c…`/`e8f2d2…`）。
> 性质：只读、独立取证，不复制其他 Agent 结论。不预选载体、不替裁决、不推进 G1/DEC。只写本文件。

---

## 0. 证据分层标签（全文通用）

- `[代码事实]`：在冻结代码树中逐行读到的 DDL / SQL / Go 行为，可复核到 `file:line`。
- `[任务书要求]`：任务书冻结文本给出的约束/目标，非既成事实。
- `[已批准 DEC]`：decision-register 已登记 `APPROVED` 的裁决。
- `[技术建议]`：本次审查提出的待裁决输入，未获批准。
- `[待裁决]`：必须交由 G1 联合评审拍板、本文件故意不选边的事项。
- `[独立问题]`：DEC-008 等式不一致，按 A 记录 §10 与任务约束单列，**不混入 G、不混入 G1 结论**。

核心命题（待 G 裁决）：持久化关系代次如何在 Endpoint×Host 关系被"删除—重建"时产生**不同且持久**的新值，且不被 `ON DELETE CASCADE`、物理清理、事务回滚意外破坏。

---

## 1. 代码事实基线

### 1.1 `canonical.sql` 的 14 表 PK/FK/CASCADE（[代码事实]）

冻结树中共 27 张 `CREATE TABLE`（见 `internal/store/schema/canonical.sql:13-389`）。任务书 §9.7（`taskbook-frozen.md:1952-1981`）点名的 14 张引用 `source_id` 的关联表与 DDL 逐项核对：

| 表 | PK（DDL 行） | FK / CASCADE（DDL 行） | §9.7 标记 | 与关系代次议题的相关性 |
| --- | --- | --- | --- | --- |
| `source_realm_policy` | `(source_id,host)` :71 | `source_id → sources(id) ON DELETE CASCADE` :65 | CASCADE | 策略代次 `policy_gen` 在行上，行随关系删而消失 |
| `source_host_caps` | `(source_id,host)` :86 | `ON DELETE CASCADE` :78 | CASCADE | 关系状态权威本身；无 gen 字段 |
| `trusted_source_mappings` | `(registry_host,source_id)` :103 | `ON DELETE CASCADE` :98 | CASCADE | 信任关系，无 gen |
| `trusted_mapping_audit` | `id` :118 | 无 FK（明注"无外键，Source 级联删除后历史保留"）:116 | 无 FK | 追加式历史样例 |
| `checks` | `id` :174 | `ON DELETE CASCADE` :175 | CASCADE | Endpoint 历史 |
| `proxy_speed` | `id` :193 | `ON DELETE CASCADE` :194 | CASCADE | Endpoint 指标 |
| `live_speed` | `id` :202 | `ON DELETE CASCADE` :203 | CASCADE | Endpoint 指标 |
| `source_events` | `id` :248 | 无 FK | 无 FK | 事件历史 |
| `source_health` | `(source_id,family)` :264 | `ON DELETE CASCADE` :259 | CASCADE | 源级/Endpoint 状态 |
| `source_health_archive` | `(source_id,family,batch)` :275 | 无 FK | 无 FK | 归档，只增不改 |
| `source_health_scope` | `(source_id,family,scope,gen)` :286 | `ON DELETE CASCADE` :279 | CASCADE | 有 gen 但 PK 含 gen，`gen DEFAULT 0` :282 |
| `registry_host_recovery` | `(source_id,family,scope)` :302 | **`source_id → sources(id) ON DELETE CASCADE` :290** | CASCADE | Recovery 状态载体；`gen DEFAULT 0` :294 |
| `blob_integrity_failures` | `id` :327 | 无 FK（仅普通 `source_id INTEGER`）:332 | 无 FK | 诊断历史 |
| `breaker_state` | `(source_id,kind)` :388 | 无 FK | 无 FK | 熔断状态 |

两张关键相邻表：

- `trusted_mapping_generation`：`registry_host TEXT PRIMARY KEY, generation INTEGER NOT NULL DEFAULT 1 CHECK(generation>=1)`（:111-114）。**这是"不随关系删除消失的独立生命周期计数"的现成代码原型**——键是 host，不是 `(source_id,host)`，没有指向 `sources` 的 FK。
- `registry_host_gen`：`host TEXT PRIMARY KEY, gen INTEGER NOT NULL DEFAULT 0, cred_digest, updated_at`（:305-310）。**独立主机级代次，无 FK**，写入口在 `internal/store/credwrite.go:127/132`（`gen=1` 起）与 `internal/store/commit.go:180`（`INSERT OR IGNORE … gen=0`）。

**`source_id_aliases` 是否存在：不存在。** [代码事实] 在 `canonical.sql`、`cmd/db-migrate/main.go`、`internal/store/*.go` 全树 grep `source_id_aliases` 命中 0；14 表清单中也没有该表。它是 DEC-003 未决项之一（`decision-register.md:140`），属 `[待裁决]` 的新表设计，不是既有物理约束。任何"别名表唯一约束会拦住重建"的说法目前没有代码载体支撑，只能作为设计约束提出。

### 1.2 删除—重建路径（`internal/store/hostcaps.go`，[代码事实]）

- `AddSourceHost`（:429-484）：`BEGIN IMMEDIATE` 事务内 `INSERT source_host_caps … ON CONFLICT DO UPDATE SET enabled=1`（:429-432）→ `INSERT source_realm_policy … policy_gen=policy_gen+1`（:435-441）→ 清空 caps 状态（:446-450）→ `DELETE source_health_scope`（:451-454）→ `UPDATE registry_host_recovery SET state='initial', rec_failures=0…`（:455-459）→ 对 Foreign Host `INSERT registry_host_recovery … gen=COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0) … ON CONFLICT DO NOTHING`（:470-475）→ 事件 → `COMMIT`（:480-482）。有 `defer rollbackConn` 守卫（:500-504 / 之类）。
- `RemoveSourceHost`（:488-554）：同事务内依次 `DELETE source_host_caps`（:522）、`DELETE source_health`（docker/ghcr，:527-536）、`DELETE source_realm_policy`（:537-539）、`DELETE source_health_scope`（:540-542）、**`DELETE registry_host_recovery WHERE source_id=? AND family='registry' AND scope=?`（:543-545）**、事件 → `COMMIT`（:549-552）。

**关键事实：当前删除—重建不是幂等复位，而是物理删除关系行后重新插入。** `registry_host_recovery.gen` 在重建时被重新初始化为 `registry_host_gen` 的当前 gen（:472），**并不随关系实例递增**。因此在同一主机代次下"删掉 Host 再加回"，Recovery 行的 gen 会回到与删除前相同的值——这正是本次审查要解决的核心风险（ABA）。另外 `ChangeEndpoint` 路径也做 `DELETE FROM registry_host_recovery … scope NOT IN ('docker.io','ghcr.io')`（`internal/store/host.go:98/114`）。

### 1.3 gen 的比较语义（[代码事实]）

- `internal/store/recovery.go:117-140` 的 `DeriveState`：`recCurrent = HasRecovery && RecoveryGen==CurrentGen && LastProbeAt>0`，`scopedCurrent = HasScoped && ScopedGen==CurrentGen`；旧代次证据一律不参与派生。
- `internal/store/commit.go:266-348`：提交时读旧 recovery 行（可不存在，:277-282），`DeriveInput` 用 `RecoveryGen=p.Gen`、`ScopedGen=p.Gen`、`CurrentGen=p.Gen`（:298-311），然后 `INSERT … ON CONFLICT DO UPDATE SET gen=excluded.gen…`（:334-345）。
- `internal/store/credwrite.go:77-99`：凭据写入按 `registry_host_gen` 当前 gen/digest 做 CAS，`ExpectedGen` 不匹配即 `ErrCredGenConflict`；内容未变则幂等不递增；`applyCredChangeSQL` 递增 gen 并同事务把**所有** `source_host_caps` 对应 recovery 行重置为 `state='initial', gen=newGen`（:146-157）。
- `internal/store/hostcaps.go:616` / `internal/store/policy.go:225` / `internal/store/recovery_expire.go` 等维持 gen 与状态。
- `registry_host_gen` **是 Host 级**，不区分 `(source_id,host)` 关系实例；A 记录 §2/§5（`A-DESIGN-RECORD.md:49/83`）已明确：Host 级 credential generation 只能作新鲜度输入，**不得单独保护 Endpoint×Host Recovery**，relation_gen 是独立的正交代次。

### 1.4 迁移链事实（`cmd/db-migrate/main.go`，[代码事实]）

- 主链（:257-331）：`buildPlan` → `plan.validate` → `copyAll` → `backfillHostCaps`/`backfillPolicies`（仅 baseline≠3.5.14）→ `backfillTrustedMappings` → `rebuildSequences` → `PRAGMA foreign_keys=ON` → `checkIntegrity` → `schema.Hash` → `requireCanonicalOutputHash` → `finalizeTargetMeta` → `schema.Verify` → `removeSQLiteSidecars` → `publishNoClobber`。
- `copyAll`（:1060-1106）：**单事务** `db.Begin()`/`defer tx.Rollback()`/`tx.Commit()`；逐表 `INSERT … SELECT`、行数对照、内容 hash 对照；`copyAllHook` 在提交前（:1100-1103）；任一失败整笔回滚。
- `buildPlan`（:815-884）：逐表显式列映射，缺列/多余列/无主键/主键列未映射均报错拒绝；`schema_meta`/`sqlite_sequence` 被跳过（:823-825）。
- `rebuildSequences`（:1470-1512）：`DELETE FROM sqlite_sequence`（:1496）→ 仅按各表 `max(id)` 插入（:1499-1510），空表（`!max.Valid`）跳过（:1505-1507），**完全不读取/保留 `seq_old`**，单事务提交（:1512）。
- `publishNoClobber`（:541-568）：`syncFile(tmp)` → `os.Link(tmp,out)`（目标已存在则 EEXIST 拒绝覆盖）→ `os.Remove(tmp)` → `syncDir`；带 `targetPublishHook`。
- 与任务书 §9.3.1 的关系：任务书冻结的是**单轨/单库/单事务/原地重建**（`taskbook-frozen.md:1838-1857`），明确"禁止 staging 数据库作为迁移执行模型、禁止跨库 ATTACH 复制、禁止文件系统原子发布替代数据库事务"。当前代码是"staging 库 + ATTACH src + copyAll 单事务 + publishNoClobber 硬链接发布"。这是**既有实现与 G1 冻结目标模型之间的张力**，属 `[任务书要求]` 待 G1 处理，本审查不裁决采用哪种；但无论采用哪种，关系代次的耐久性问题都必须独立解决。

---

## 2. 三种（及以上）候选持久化载体比较矩阵

**前置声明：** [代码事实] 当前 14 表里有 `gen` 字段的只有 `source_health_scope.gen` (:282) 与 `registry_host_recovery.gen` (:294)，另有 `source_realm_policy.policy_gen` (:69)、`registry_host_gen.gen` (:307)、两张 `trusted_*_generation.generation` (:113/:154)。**"有 gen 字段" ≠ 安全**：这两个关系级 `gen` 都随关系行 CASCADE 删除而消失，重建时被按外部 Host gen 重新初始化为旧值，**不构成持久化的关系身份记忆**。下表任一方案都必须显式解决"删除后新值与旧值不同且可证明"。

符号：初值确定=重建后第一值是否由持久化状态唯一确定；删除保留=关系行被删后载体是否仍在；重建不同=同一关系重建是否必然产生与旧值不同的新值；原子=与关系状态变更同事务；CASCADE=是否被 `ON DELETE CASCADE` 抹掉；物理清理=显式 DELETE 后是否仍有记忆；重启=进程重启后是否仍有效；ABA=是否可能旧任务携带旧 gen 在新关系上被接受；DEC-008=与 `seq_new=max(seq_old,max(id)_new)` 单调性约束的关系。

### 候选 A：保留删除墓碑的关系记录（tombstone）— 关系行自身携带并在删除时保留 [技术建议]

| 维度 | 判定 | 依据/说明 |
| --- | --- | --- |
| 初值确定 | 可行：新建关系分配 `gen = 前一条墓碑 gen + 1`（或由独立序列给定），须冻结空历史时的初值（建议 1，与 `policy_gen DEFAULT 1` 一致） | 现 DDL `registry_host_recovery.gen DEFAULT 0` 与 `source_health_scope.gen DEFAULT 0` 需改默认语义 |
| 删除保留 | **否（当前代码）**：`RemoveSourceHost` :543 物理 DELETE recovery 行；`ChangeEndpoint` `host.go:98/114` 亦 DELETE。需改为 `UPDATE state='retired'` 而非 DELETE | 已批准 DEC-009 明确"退役≠物理删除，生命周期状态与健康状态分离"（`decision-register.md:116-119`） |
| 重建严格产生不同新值 | 可行但需额外约束：必须禁止复用 `(source_id,family,scope)` 唯一键上的旧 gen；PK 需改为含 gen 或 tombstone 不占唯一键 | `registry_host_recovery` PK `(source_id,family,scope)` :302 只允许一行，墓碑+活跃不能共存于同一 PK |
| 与关系状态变更原子 | 可行：现 `RemoveSourceHost`/`AddSourceHost` 已是 `BEGIN IMMEDIATE` + 单事务 + rollback 守卫（:493-504/480-483） | 可直接承载 |
| FK CASCADE 是否意外抹掉 | **高危**：`registry_host_recovery.source_id → sources(id) ON DELETE CASCADE` :290；Source 删除仍会抹掉所有墓碑。须把墓碑改为无 FK 表或让 Node 删除走显式转移 | DEC-003 未决项要求"退役不触发按 source_id 的 CASCADE 误删"（`decision-register.md:118/139`） |
| 物理清理如何执行 | 必须定义"墓碑何时可物理清除"：只有在确认无任何在途旧任务/票据引用该 gen 后才可删；清理本身必须不改变"新 gen > 所有已发 gen"的保证 | 否则清理后重建可能回到小 gen（ABA） |
| 进程重启有效 | 是（SQLite 持久化） | — |
| ABA | 若墓碑保留且递增单调，否；若墓碑被清理后 gen 回退，是 | 需冻结清理前置条件 |
| 与 DEC-008 关系 | 若 gen 放在 AUTOINCREMENT 表，受 `seq_new` 单调等式约束；但关系 gen 的"不同"依赖 tombstone 保留而非仅 sqlite_sequence | `[独立问题]` DEC-008 等式不一致（见 §5）不因本方案而关闭 |

### 候选 B：不随关系删除消失的独立生命周期计数记录 — host/关系维度专用计数表 [技术建议]

| 维度 | 判定 | 依据/说明 |
| --- | --- | --- |
| 初值确定 | 可行：`INSERT … (key,generation) VALUES(?,1)`，类 `trusted_mapping_generation DEFAULT 1` :113 | 需冻结 key 的粒度：`host` 还是 `(node_id,host)` 或 `(endpoint_id,host)` |
| 删除保留 | **是**：新表不以 `source_id` 为 FK，参考 `registry_host_gen` :305-310 / `trusted_mapping_generation` :111-114 的无 FK 设计 | 与 `registry_host_recovery` :290 的 CASCADE 形成对比 |
| 重建严格产生不同新值 | 可行且最干净：重建时 `UPDATE generation=generation+1` 同事务读取该值写入新关系行；旧任务带旧 generation 必然失配 | 需防并发：用 `BEGIN IMMEDIATE` + 条件 UPDATE 或 UPSERT |
| 与关系状态变更原子 | 可行：把计数 UPDATE 放进 `AddSourceHost`/`RemoveSourceHost` 的既有事务（:493-504） | 迁移/初始化路径也要同事务 |
| FK CASCADE 是否意外抹掉 | **否**：新表无 `source_id` FK；关系表 CASCADE 删除不触及计数 | 这是本方案的核心优势 |
| 物理清理如何执行 | 计数行原则上不清理；若清理 key（如 Host 永久移除），必须记录"已发 gen 上限"于别处，否则重建从 1 起会 ABA | 需冻结清理策略 |
| 进程重启有效 | 是 | — |
| ABA | 否（只要计数行不被清且严格递增） | 与 credential gen 的正交性由 A 记录 §5 :78-84 要求 |
| 与 DEC-008 关系 | 若计数表自身无 AUTOINCREMENT，与 DEC-008 无关；若新增 AUTOINCREMENT 表，必须遵守等式 | 新增表触发 Schema hash/迁移指纹变更，属 `[待裁决]` 爆炸半径 |

### 候选 C：独立分配的关系实例身份/递增序列（每次重建分配全新 instance ID）[技术建议]

| 维度 | 判定 | 依据/说明 |
| --- | --- | --- |
| 初值确定 | 可行："新实例"=新 PK 值，来自 AUTOINCREMENT/序列 | 需冻结首值与空表边界 |
| 删除保留 | 是：旧实例 ID 作为历史/墓碑保留（或进审计表），新实例用新 ID | 类似 `trusted_mapping_audit` :117-126 无 FK 追加式 |
| 重建严格产生不同新值 | **是（结构性强）**：同一关系身份被重建必然是新 instance ID，不可能与旧 ID 相同 | 但 gen 作为"守卫字段"仍需单独定义：若 gen 仍从 0 起，票据携带 `(instanceID,gen)` 才安全 |
| 与关系状态变更原子 | 可行：ID 分配与关系行 INSERT 同事务 | — |
| FK CASCADE 是否意外抹掉 | 旧实例若仍挂在 `sources` FK 上会被 CASCADE；历史实例应放无 FK 审计表 | — |
| 物理清理如何执行 | 历史实例表可归档但必须保留"曾分配的最大 ID"用于单调证明 | 与 DEC-008 的 `max(id)_new` 直接相关 |
| 进程重启有效 | 是 | — |
| ABA | 否（ID 不复用）；但若仍用单独 gen 且 gen 复用，票据判定须以 ID 为准 | 需 A 记录 §5 四种代次正交：node_gen/endpoint_gen/relation_gen/credential_gen 不互替 |
| 与 DEC-008 关系 | **最紧密**：新表的 AUTOINCREMENT 序列必须满足 `seq_new = max(seq_old, max(id)_new)` | A 记录 §10 :118-121 已把实现不一致单列 |

### 候选 D（补充）：Recovery 自身 gen 当记忆的反例 [代码事实 + 技术建议]

**命题：把 `registry_host_recovery.gen` 当作"关系代次记忆"是不安全的。** 逐条反例：

1. `RemoveSourceHost` :543 物理 `DELETE FROM registry_host_recovery WHERE source_id=? AND family='registry' AND scope=?`。删除后该关系没有任何本地 gen 痕迹。
2. `AddSourceHost` :470-475 重建时 `gen=COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0)`，而 `registry_host_gen` 是 **Host 级**、在 `credwrite.go` 仅在凭据内容变化时递增（:92-99 幂等不递增）。凭据未变的"删 Host—加回 Host"产生的 gen 与删除前**完全相同**。
3. 因此携带旧 gen 的迟到任务/票据在新关系行上可通过 `DeriveState` 的 `RecoveryGen==CurrentGen` 比较（`recovery.go:119`）——**ABA 成立**。
4. `ChangeEndpoint` 也 DELETE recovery 行（`host.go:98/114`），同理。
5. A 记录 §2/§5（`A-DESIGN-RECORD.md:49/83`）已明确 relation_gen 是正交代次、载体归 G；本反例是"不得把有 gen 字段等同于安全"的实证。

**结论（技术建议）：Recovery 行内 gen 不能单独承担关系记忆；必须至少配合候选 B 的独立计数或候选 C 的实例身份。**

---

## 3. 存量迁移要求

### 3.1 旧 Source → 初始 Endpoint 唯一映射 [任务书要求 + 代码事实]

- 任务书 §9.3（:1820-1823）：每个旧 Source 至少产生一个可访问的初始 Endpoint，不得因迁移产生额外投票者；迁移重复执行不产生重复 Endpoint；§9.5（:1938）`base_url` 映射到初始 Endpoint 的 `origin`，不得把 `base_url` 当 Node 身份。
- 代码事实：`sources` 有 `UNIQUE(base_url)`（`canonical.sql:59`），但**当前 DDL 无 `source_endpoints` 表**，映射是新设计；`[待裁决]` 其唯一键应保证"一个旧 Source ↔ 一个初始 Endpoint"且幂等。
- 建议（技术建议）：迁移以旧 `sources.id` 为 Node 键（DEC-001=A 已批，`decision-register.md:95`），同一事务插入 Endpoint 行并记录 `old_source_id → node_id → endpoint_id` 映射；重复执行靠唯一键冲突幂等返回既有 Endpoint，而非新建。

### 3.2 关系代次初始化 [技术建议 + 待裁决]

- 必须冻结：初值（建议 1）、每个存量 `(source_id,host)` 关系初始化时写入的 gen 来源（统一从独立计数/实例 ID 取得）、以及"迁移本身是否算一次关系重建"（建议算，使迁移后 gen 至少比迁移前任何已发 gen 大）。
- 当前代码 `registry_host_recovery.gen DEFAULT 0`（:294）、`source_health_scope.gen DEFAULT 0`（:282）、`trusted_mapping_generation DEFAULT 1`（:113）三种初值并存，需统一语义。

### 3.3 冲突整笔回滚 [任务书要求 + 代码事实]

- 任务书 §9.6（:1950）：表重建、回填、索引/FK、schema_meta 全部同一事务；失败整体回滚；§9.3.1（:1847-1851）唯一 `BEGIN IMMEDIATE`、提交前校验、失败 `ROLLBACK`。
- 代码事实：`copyAll` 单事务 + 行数/hash 对照 + `defer tx.Rollback()`（:1060-1106）；`buildPlan` 对缺列/无主键/隐式默认值一律报错（:836/852/858/871/876/879）；`plan.validate`（:262-264）。
- 建议（技术建议）：关系代次初始化、计数表写入、Endpoint 映射必须放入同一事务，冲突（唯一键/计数不匹配/gen 倒退）即整笔回滚，不允许部分写入。

### 3.4 `source_id_aliases` 物理约束 [待裁决]

- `[代码事实]` 该表在冻结代码树中不存在（§1.1）。DEC-003 未决项明确"唯一约束、引用关系与生命周期未完全定案"（`decision-register.md:140`）。
- 结论：目前**没有物理约束**可依赖；任何 alias 唯一性/防重建复用的保证只能作为 `[待裁决]` 设计提出，不能写成既有代码事实。

### 3.5 DEC-008 不一致 — 独立问题 [独立问题]

- 已批等式 `seq_new = max(seq_old, max(id)_new)`（`decision-register.md:71/127`）。
- 冻结实现 `rebuildSequences`（`cmd/db-migrate/main.go:1496-1510`）：`DELETE sqlite_sequence` → 仅按 `max(id)` 插入 → 空表跳过 → **不保留 `seq_old`**。
- A 记录 §10（`A-DESIGN-RECORD.md:118-121`）已确认这是独立一致性问题。
- 本文件按约束**不混入 G、不裁决、不提出修复代码**：仅记录"关系代次方案若依赖 AUTOINCREMENT，必须意识到该等式当前实现不满足，且该问题须由独立渠道关闭"。

---

## 4. 证明持久化代次不被 CASCADE / 物理清理 / 事务回滚破坏（代码事实路径）

以下均为 `[代码事实]` 路径，说明"当前代码提供了哪些可用于承载保护的机制"，并明确指出**当前关系 gen 并未满足**：

1. **CASCADE 的作用边界**：`registry_host_recovery` 的 FK 指向 `sources(id)`（`canonical.sql:290`），级联只由**Source/Node 行删除**触发；`RemoveSourceHost`（`hostcaps.go:522-545`）是通过显式 `DELETE` 逐表删除，并非 FK CASCADE。因此保护代次的第一条代码路径是：**把代次载体放在无 `source_id` FK 的表**（`registry_host_gen :305-310`、`trusted_mapping_generation :111-114` 已是无 FK 原型）。
2. **物理清理的显式性**：所有关系删除都是显式 SQL（`hostcaps.go:522/537/540/543`、`host.go:98/114`），没有隐式清理器扫描 gen。因此只要代次载体不在这些 DELETE 列表里，物理清理不会抹掉它——候选 B 的计数表满足此条件。
3. **事务原子性**：`AddSourceHost`（`hostcaps.go:494-504/480-483`）与 `RemoveSourceHost`（:493-504/549-552）用 `BEGIN IMMEDIATE` + `defer rollbackConn` + 单 `COMMIT`；`copyAll`（`main.go:1060-1106`）用 `Begin`/`defer Rollback`/`Commit`。把计数递增与关系变更放进同一事务，即可保证"要么关系与代次一起变，要么都不变"。
4. **提交守卫的现有比较点**：`DeriveState`（`recovery.go:117-140`）与 `commit.go:298-345` 已用整数相等比较 gen；A 记录 §11 第 5 项（`A-DESIGN-RECORD.md:128`）要求 relation_gen 缺失或不匹配时拒绝。这些是比较机制，但**比较的 gen 来自哪里（候选 A/B/C）仍是 `[待裁决]`**。
5. **当前不满足的证明**：`RemoveSourceHost :543` 删除 recovery 行 + `AddSourceHost :470-475` 按 Host 级 gen 重建 → 同一凭据代次下 gen 不变（§2 候选 D）→ 旧任务可 ABA。故"当前代码已证明安全"不成立；只能证明"存在可承载安全的代码机制"。

---

## 5. 分级清单与待裁决项

- `[代码事实]`：14 表 PK/FK/CASCADE 如 §1.1；`source_id_aliases` 不存在；删除重建路径与 gen 初值如 §1.2；生成比较如 §1.3；迁移链与 `rebuildSequences` 未保留 `seq_old` 如 §1.4。
- `[任务书要求]`：§9.3 初始 Endpoint 唯一映射、§9.5 映射与幂等、§9.6/§9.3.1 单事务与回滚、§9.7 14 表迁移规则。
- `[已批准 DEC]`：DEC-001=A（Node 键取 `sources.id`）、DEC-002 四角色拆分、DEC-009 tombstone+新身份（退役≠物理删除）、DEC-008 精确等式；DEC-003 OPEN。
- `[技术建议]`：候选 A/B/C/D 矩阵；推荐方向为"无 FK 的独立计数表（候选 B）或实例身份（候选 C）+ 显式禁止 CASCADE 抹除 + 单事务递增"，但**不预选**。
- `[待裁决]`（必须 G1 拍板，本文件不选边）：
  1. 载体选 A/B/C 中哪一种（或组合），以及 gen 字段的确切语义与初值；
  2. 计数的 key 粒度（`host` / `(node_id,host)` / `(endpoint_id,host)`）与 DEC-002 四角色归属的一致性；
  3. tombstone 的物理清理前置条件与 alias 表（DEC-003）最终约束；
  4. 迁移目标模型（任务书单轨原地 vs 现代码 staging+硬链接）与关系代次在同一事务中的落点；
  5. 关系 gen 与 credential_gen / policy_gen / node_gen / endpoint_gen 的正交边界细则（A 记录 §5 已列四种，关系代次载体归 G）。
- `[独立问题]`：DEC-008 等式与 `rebuildSequences` 实现不一致，单列、不混入 G、不裁决。

---

## 6. 边界声明

本审查只读，未修改任何生产代码、测试、Schema、DB、DEC、任务书或状态文件；未提交、未推送；未推进 G1/DEC-003；未预先选定载体；只写本文件 `/opt/data/cache/scratch/3.5.27-review/decision0-reviews/G-DESIGN-C.md`。
