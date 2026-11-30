# G0 全仓代码取证 — A 线 3 个 P0 深度核实（a-p0.md）

- 任务性质：G0 全仓代码事实取证，**只读**，不是修复/设计冻结。未修改任何文件、未提交、未迁移、未部署。
- worktree：`/opt/data/cache/scratch/3.5.27-review/wt-g0-a-p0`（HEAD `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`，`git status --porcelain` 空，首末两次核验一致）。
- 核验基线：任务书 commit `1f72046f272b85e3551765f6a9647d6756d9ab18` / blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / code `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`；`git rev-parse HEAD` = 期望值，一致后开始。
- 版本常量：`internal/version/version.go:13` = `3.5.26`；Schema 版本 `internal/store/schema/schema.go:19` = `3.5.17`，`CanonicalSchemaHash = bfc7f2f9…4ae`（同文件 :23），`canonical.sql` 33 张 `CREATE TABLE`。
- **Go 工具链说明（与 A 线原报告不同）**：`go` 不在 PATH，但 `/opt/data/cache/tools/go/bin/go` 存在且可用（`go version go1.27.3 linux/amd64`，`go.mod` 要求 `go 1.27.3`）。本线**真实执行**了 Go 测试（用 `-mod=mod`，GOCACHE/GOMODCACHE 在 worktree 外，未写 worktree），并真实执行了 SQLite 3.53.1 实测（Python `sqlite3`，临时库在 `/opt/data/cache/scratch`，非 worktree）。下文所有"执行结果"均为真实输出，无假造。
- 分类口径：任务书 §0.5 明确 3.5.27 处于设计修订阶段。以下三项反映的是**目标设计（Logical Node + 多 Endpoint）与 3.5.26 现状语义的冲突**；3.5.26 现状代码在其自身口径下自洽且有测试支撑。因此统一归类为"设计缺口/迁移风险"，**不把目标设计与现状的差异定性为生产 Bug**。证据状态均为 `CODE_PROVEN`（代码+DDL+真实执行）。

---

## A-F01 — sources.base_url UNIQUE 与"一 Node 多 Endpoint"互斥

**来源**：G0 清单 A-F01 [P0]；A 线原报告 F-01；任务书 §2.3/§5.2.1/§9.7/§2.4 第8条。

### 事实与证据（文件:行号 + 函数）

1. **DDL 唯一约束**：`internal/store/schema/canonical.sql:32-60` 定义 `sources`，26 个业务列；`:59` 为 `UNIQUE(base_url)`。全仓 `UNIQUE` 命中仅 3 处：`canonical.sql:59`（sources.base_url）、`:213`（tokens.hash）、`:378`（trusted_relays.url）。后两者与 Source 网络身份无关（凭据 token 与中继 URL），**不是** base_url 身份键，但列入补充风险 R-03。
2. **以 base_url 为身份/去重的入口（全仓 grep 穷尽）**：
   - `internal/store/store.go:446-456` `Store.ByURL(baseURL)`：`SELECT <srcCols> FROM sources WHERE base_url=?`，事务外单条查询身份反查。
   - `internal/store/store.go:458-537` `Store.AddSource(x)`：`INSERT OR IGNORE INTO sources(base_url,name,…)`（:523），`res.RowsAffected()==0 → ErrExists`（:531-536）；整个插入 + recovery/policy/caps 建行在一个 `s.db.Begin()` 事务内（:518-522）。
   - 上层调用者：`internal/api/api.go:658-668` `addSource`（`ErrExists`→409）、`internal/discover/discover.go:69` `discover`（"https://"+h）、`internal/discover/seed.go:68-87` `Seed`（ErrExists→`ByURL` 合并能力）。
   - 写路径：`internal/store/host.go:201-258` `ChangeEndpoint` 的 `UPDATE sources SET base_url=?`（:235）。
   - 其他读取 base_url 位置（均按 id 取来源，非身份键）：`host.go:85,213`、`hostcaps.go:415`、`policy.go:87,180,512`、`trusted.go:47,115`、`hubcommit.go:152`（快照守卫）、`v2auth/policy.go:36-38`、RUNNER 探测起点 `runner.go:592`。
3. **规范化 Origin 无索引**：`canonical.sql` 中除 `:59 UNIQUE(base_url)` 外，没有任何 `origin`/规范化列或索引（索引列表 `:391-402` 仅 12 个普通索引，无 base_url/origin 相关）。规范化发生在**应用层调用点**，且不一致：
   - `internal/api/api.go:683-713` `normalizeURL`：仅做 trim/补 scheme/去尾 `/`/`endpoint.Parse` 合法性校验，返回原始字符串 `v`（`:712`），**不做**默认端口补齐或大小写归一（注释 :702-703 明确"不套用 registry 的纯域名 Normalize 规则"）。
   - `internal/api/api.go:643` `addSource`：用 `ep.Origin()`（`internal/endpoint/endpoint.go:77-82`，始终带显式端口，如 `https://host:443`）。
   - `internal/discover/discover.go:69`、`internal/discover/seed.go:56`：`BaseURL: "https://" + h`（**不带端口**）。
   - 结论：同一 Origin 可能以 `https://host` 与 `https://host:443` 两种字符串入库，`UNIQUE(base_url)` 只约束原始文本，拦不住；任务书 §5.2.1 第6条"规范化 Origin 去重"目前**无索引、无列、无统一写入口径**。

### 状态转换与事务边界

- `AddSource`：`BEGIN` → `INSERT OR IGNORE` → 命中 UNIQUE 则 `RowsAffected=0` → 返回 `ErrExists`（defer Rollback）→ 上层 409/合并。
- 当前语义：**一个 base_url = 一个 Source = 一个投票者**。3.5.27 要求一个 Logical Node 下并存两个不同 base_url（IPv4/IPv6），直接违反该 UNIQUE。

### 触发条件与影响范围

- 触发：向同一 Node 添加第二个不同地址的 Endpoint（无论 A 方案子表还是 B 方案多 Source 行）。
- 影响：所有以 base_url 为身份/去重的入口（addSource、Seed、discover、ByURL、ChangeEndpoint）与 SQLite 约束；A/B 都必须涉及 `sources` 表重建或新表设计（§9.3.1 单事务原地重建）。

### A/B 各自需要改什么

- **方案 A（sources=Node）**：地址迁到 `source_endpoints`，删除 `sources.base_url UNIQUE`（需按 §9.3.1 表重建：建新表→复制→删旧→RENAME→恢复索引/触发器/视图→foreign_key_check+integrity_check，单 `BEGIN IMMEDIATE`）；`AddSource`/`ByURL` 改为按 Node 身份 + Endpoint 集合操作；`ChangeEndpoint` 必须重定义为 Endpoint 级原语（见 A-F03）；`Seed`/`discover` 的去重键改为规范化 Origin 且落到 Endpoint 表。
- **方案 B（sources=Endpoint）**：可为每个地址保留一行（放宽或移除 `UNIQUE(base_url)`，或改为规范化 origin 唯一），新增 `logical_nodes` 父表与 `node_id` FK；必须决定旧 `sources.id` 是 Endpoint ID 还是新 Node ID（§24.5 未预绑定）；`ByURL` 语义改为定位 Endpoint；可信映射/共识/审计按 Node×Host 重新挂接。
- 两方案共同前置：G1 先冻结 `sources.id` 归属与"跨 Node 相同 Origin 是否允许"（§5.2.1 第7条 TO_VERIFY）；唯一约束不得留在"Node 表 + base_url"上。

### 测试与真实执行结果

- 真实执行（SQLite 3.53.1，直接 `executescript(canonical.sql)`）：`PRAGMA foreign_keys` 读回 1；插入两条 base_url 仅字符串不同的行命中 UNIQUE 约束；无规范化 origin 列/索引可被查询（DDL 解析确认 33 表、索引 12 个，均无 origin/base_url）。
- Go 测试未直接覆盖 UNIQUE 删除（3.5.26 现状即如此）；相关 `AddSource`/`ByURL` 用例见 `internal/api/add_source_test.go`、`internal/store/sources_test.go`（未逐项跑，不属于本 P0 的判定依据）。

### 结论与分类

- **结论：成立**（`UNIQUE(base_url)` 确实与一 Node 多 Endpoint 互斥；A/B 均须改唯一约束；规范化 Origin 无索引属实）。
- **分类：设计缺口 + 迁移风险**（目标设计冲突与表重建义务；非 3.5.26 生产代码缺陷）。

---

## A-F02 — 9 张 CASCADE 表：方案 B 删旧行 / M1 archived 清理的级联后果

**来源**：G0 清单 A-F02 [P0]；A 线原报告 F-02；任务书 §9.7（9 CASCADE / 5 无 FK）、§4.5 D1、§24.7.1。

### 逐表事实（canonical.sql 权威，行号=表定义起始；PK / FK / ON DELETE）

| # | 表名 | 行号 | 主键 | FK → sources(id) | ON DELETE | `sourceDeleteSQL` 显式删? |
|---|---|---|---|---|---|---|
| 1 | `source_realm_policy` | 64 | `(source_id, host)` | `:65` | CASCADE | 是（store.go:1247） |
| 2 | `source_host_caps` | 77 | `(source_id, host)` | `:78` | CASCADE | 否（依赖级联） |
| 3 | `trusted_source_mappings` | 96 | `(registry_host, source_id)` | `:98` | CASCADE | 否（依赖级联） |
| 4 | `checks` | 173 | `id` | `:175` | CASCADE | 是（store.go:1249） |
| 5 | `proxy_speed` | 192 | `id` | `:194` | CASCADE | 否（依赖级联） |
| 6 | `live_speed` | 201 | `id` | `:203` | CASCADE | 否（依赖级联） |
| 7 | `source_health` | 258 | `(source_id, family)` | `:259` | CASCADE | 是（store.go:1250） |
| 8 | `source_health_scope` | 278 | `(source_id, family, scope, gen)` | `:279` | CASCADE | 否（依赖级联） |
| 9 | `registry_host_recovery` | 289 | `(source_id, family, scope)` | `:290` | CASCADE | 否（依赖级联） |

无 FK 的 5 张（对照）：`trusted_mapping_audit`（:117，PK id）、`source_events`（:247，PK id）、`source_health_archive`（:267，PK `(source_id,family,batch)`）、`blob_integrity_failures`（:326，PK id，`source_id INTEGER` 唯一可 NULL 列 :332）、`breaker_state`（:381，PK `(source_id,kind)`）。脚本解析 14 张含 `source_id` 表的结果与任务书 §9.7 完全一致（9 CASCADE / 5 无 FK）。

### 完整调用链

- `Store.Open`：`store.go:198` DSN `_pragma=foreign_keys(1)`（注释 :196-197 明确"否则 checks 的 ON DELETE CASCADE 失效"）；`SetMaxOpenConns(1)`（:202）。— 级联默认开启。
- `sourceDeleteSQL`（`store.go:1245-1254`）**8 条**：显式删除 `source_events`、`source_realm_policy`、`breaker_state`、`checks`、`source_health`、`source_health_archive`、`blob_integrity_failures`，最后 `DELETE FROM sources`。注释 :1242-1244 说明：无 FK 表须显式删；`checks` 有 CASCADE 但"老库可能没开 foreign_keys"也一并清。
- `deleteSourceRows(tx, id)`（:1257-1264）/ `deleteSourceRowsConn(ctx, conn, id)`（:1267-1274）：循环执行上述 8 条；调用方：`Store.DeleteSource`（:1227-1237）、`CleanupArchivedSourceTx`（:1110）、`CleanupArchived`（:1216）。

### 方案 B 删旧行的级联后果（真实实测）

真实 SQLite 实验（`executescript(canonical.sql)`，`PRAGMA foreign_keys=ON` 读回 1，插入 1 个 Source + 14 张表各 1 行，`DELETE FROM sources WHERE id=1`）：

```
table                        before after
source_realm_policy             1     0
source_host_caps                1     0
trusted_source_mappings         1     0
checks                          1     0
proxy_speed                     1     0
live_speed                      1     0
source_health                   1     0
source_health_scope             1     0
registry_host_recovery          1     0
trusted_mapping_audit           1     1
source_events                   1     1
source_health_archive           1     1
blob_integrity_failures         1     1
breaker_state                   1     1
CASCADE lost 9: [全部 9 张]
NOFK retained 5: [全部 5 张]
```

结论：删旧 Source 行 → 9 张 CASCADE 子表**立即全部丢失**（策略、能力、信任映射、探测历史、速度样本、健康、scope 健康、恢复状态），5 张无 FK 表保留。**仅给 `checks` 加 `endpoint_id` 不足**：只要旧 `sources.id` 仍是 FK 目标，删行就级联清掉 checks（任务书 §9.7 规则 4）。迁移必须"先改挂 `source_id` 到新 Node/Endpoint 或调整 FK，再删旧行"。

### M1 archived 清理触发级联（真实代码 + 真实测试）

- 候选查询：`CleanupArchivedCandidates`（`store.go:990-1009`）`SELECT id FROM sources WHERE status='archived' AND status_at>0 AND status_at<=?`；`CleanupArchived`（:1178-1196）同条件。
- 归档写入：`ArchiveStaleSourceTx`（`store.go:1016-1076`）`UPDATE sources SET status='archived', status_at=?`（:1049-1050），同事务 policy_gen+1 + 审计事件；`SetStatusWhy(id,"archived",…)` 亦可写 archived（API :934 调用）。
- 清理：`CleanupArchivedSourceTx`（`store.go:1083-1114`）事务内复核 `status='archived' AND status_at>0 AND status_at<=before`（:1107）→ `deleteSourceRowsConn`（:1110）→ CASCADE 9 张；`CleanupArchived`（:1213-1219）事务内复核后 `deleteSourceRows`（:1216）。
- **M1 陷阱**：若合并后"保留的退役旧 Source"复用 `status='archived'`，后台清理按 `status_at <= before` 选中并物理删除，同样触发上述级联，使"保留旧 ID 便于追溯"被静默撤销。必须用独立状态（如 `retired`）或显式排除退役 ID（任务书 §4.5 D1、§24.7.1 点名）。
- 真实执行：`go test ./internal/store -run 'TestDeleteSourceCleansEverything|TestCleanupArchivedSourceTxRechecksStatusAndStatusAt|TestCleanupArchivedDeletesOnlyArchived|TestCommitHubProbeBaseURLChanged' -count=1 -v` → 4 个测试全部 `--- PASS`，`ok …/internal/store 0.449s`，EXIT=0。

### 触发条件与影响范围

- 触发：方案 B 删除旧 Source 行；或 M1 退役行写成 archived 且过保留期。
- 影响：全部 9 张 CASCADE 表的历史/策略/信任/健康；审计可追溯性。`blob_integrity_failures.source_id`（可 NULL）迁移需特殊处理。

### 结论与分类

- **结论：成立**（9 张 CASCADE 表清单、PK/FK/DELETE 行为逐表核实；删旧行级联后果与 M1 archived 清理触发路径均代码+实测证实）。
- **分类：设计缺口 + 迁移风险**（方案 B/M1 的迁移顺序与退役身份设计义务；3.5.26 现状级联行为符合设计）。

---

## A-F03 — ChangeEndpoint 破坏性身份替换（完整调用链）

**来源**：G0 清单 A-F03 [P0]；A 线原报告 F-03；任务书 §24.7.1 X09、§6.8、§9.4、§5.2.1 第8条。

### 完整调用链（API PATCH → Engine → Store 事务 → 回到 coordinateSource）

1. **API 入口**：`internal/api/api.go:844-1006` `sourceItem`，`http.MethodPatch`（:859）。请求体 `endpoint:{scheme,address}`（:867-870）；拒绝 legacy 字段（:878-881）；`parseEndpointAddress`（:901）→ `ep.Origin()`（:906 `normalizeURL`）→ `newBase`；`GetSource(id)`（:911）；`if newBase != cur.BaseURL`（:916）→ `s.eng.ChangeEndpoint(id, newBase)`（:917）；返回 `endpoint_changed`（:1006）。
2. **Engine 协调**：`internal/runner/manage.go:91-112` `Engine.ChangeEndpoint` → `e.coordinateSource(id, true, false, false, fn)`（:93）。`coordinateSource`（:44-87）：`tryLockSlot(sl, 5s)`（:51-55）→ `acquireRoundGuard(id, deadline)`（:59，withRound=true，顺序 slot→gate→barrier）→ `fn()` = `e.st.ChangeEndpoint`（:95）→ 仅 `changed && err==nil` 时 `sl.invalidateLocked()`（:75）+ `guard.commit()`（:77）→ 解锁 → notify 由 Engine 层按 `PersistedPending` 决定（:108-110，coordinateSource 的 notify=false）。
3. **Store 事务（全部 DELETE/UPDATE）**：`internal/store/host.go:201-259` `Store.ChangeEndpoint`，单一 `beginImmediate`（`BEGIN IMMEDIATE`，:204）：
   - 读 `status, base_url`（:213）；`archived → ErrArchived`（:219-221）；`curBase==baseURL → 无操作返回`（:222-224）。
   - 状态分流 `nextStatus`（:226-232）：`blocked→blocked`（保留封禁），其余 pending/usable/dead→pending（记 `PersistedPending=true`）。
   - `UPDATE sources SET base_url=?, probe_at=0, status=? WHERE id=?`（:235）。
   - **`DELETE FROM source_realm_policy WHERE source_id=?`（:239）— 删除全部 Host 的 Realm 策略**。
   - `UPDATE source_host_caps SET effective_status='Unknown', registry_path_mode='', registry_prefix=0 WHERE source_id=? AND effective_status<>'Mismatch'`（:243-246）— 重置非 Mismatch 能力。
   - `recordPolicyChangeConn`（:248；`policy.go:266-270` 插 `source_events`）。
   - **`DELETE FROM checks WHERE source_id=?`（:251）— 删除全部探测历史**。
   - `COMMIT`（:254）；`res.Changed=true`（:257）。任一步失败 defer `rollbackConn` 整笔回滚。
4. **回到 coordinateSource 的 invalidate / Round guard.commit**：`sl.invalidateLocked()`（manage.go:75，推进 gen/取消旧网络），`guard.commit()`（:77；`round_invalidate.go:71-74`：barrier 写锁内置 `rd.valid=false` → 释放 barrier/gate）；`changed=false/err!=nil` 时 `guard.abort()`（:68）。
5. **BaseURLSnapshot 守卫位置**：**不在 ChangeEndpoint 调用链内**，而在探测结果写回路径 `internal/store/hubcommit.go:104-155` `Store.CommitHubProbe`：事务内重读 `cur`（:127）→ archived（:137）/enabled=0（:144）→ **`:152-153` `if in.BaseURLSnapshot != "" && cur.BaseURL != in.BaseURLSnapshot { out.Reason="base_url_changed"; return out }`** → 之后才做 Tampered 归一化（:160）与能力/health 写入。快照来源：`runner.go:586-592` 探测起点捕获 `s.BaseURL`；`runner/p0_1_pipeline.go:236` `token.baseURL`。即"改地址后，旧任务的迟到结果被 `base_url_changed` 整笔拒绝"，是 ChangeEndpoint 失效语义的写侧配套守卫，**不是** ChangeEndpoint 自身步骤。

### 状态转换汇总

`usable/dead/pending --(PATCH endpoint)--> pending（probe_at=0）+ base_url 替换 + policy 全删 + caps 重置（除 Mismatch）+ checks 全删 + policy_change 事件 → COMMIT → gen++ / 旧票据失效 / Round valid=false`。`blocked` 保留 blocked 且不唤醒；`archived` 拒绝。

### 触发条件与影响范围

- 触发：API PATCH 带 `endpoint` 且规范化后地址与原 `base_url` 不同。
- 影响：**整 Node 级** Realm policy 与 checks 被清空、Host 能力被重置；这与"新增/编辑单个 Endpoint 不应影响同 Node 其它 Endpoint 的历史与授权"的目标相反。方案 A 若把 `ChangeEndpoint` 包装成 `UpdateEndpoint`，会清掉整个 Node 的策略/checks；方案 B 下旧 `sources.id` 变 Endpoint ID 时，旧 Source 的地址编辑更不能复用为 Node 级更新。
- 补充：其他清 policy 的路径见补充风险 R-04（SetRepoHost / DeleteSourceHost / hostcaps policy 删除）。

### 测试与真实执行结果

- `TestG3F1ChangeEndpointRollsBackAllWrites`（`internal/store/g3_evidence_test.go:163`）：通过 BEFORE INSERT 触发器注入 `source_events` 写入失败，断言 `base_url/probe_at/status/checks/policy/caps/events` 全部未变 → 真实执行 `--- PASS (0.04s)`。
- `TestCommitHubProbeBaseURLChanged`（`internal/store/hubcommit_test.go:133`）：旧快照 → `base_url_changed` 拒绝 → 真实执行 `--- PASS (0.03s)`。
- `TestP1_T16a_InvalidationBarrier`（`internal/runner/p0_1_configchange_test.go:19`，探测在途注入 ChangeEndpoint 使旧 gen 失效、`commitIfValid` 拒绝）→ `--- PASS (0.10s)`。
- `TestP1_T16c_PersistedState`（:167，usable/pending/dead/blocked 状态矩阵）→ `--- PASS (0.58s)`。
- `TestP1_T40_FinalStateAdmissionMatrix`（`p0_1_coord_transition_test.go:417`）→ `--- PASS (0.19s)`。
- `TestP1_T41_AddSourceHostF1Race`（`p0_1_round_host_test.go:129`，AddSourceHost 与 ChangeEndpoint 竞争 slot）→ `--- PASS (0.07s)`。
- 汇总命令：`go test ./internal/store -run … -count=1 -v` 与 `go test ./internal/runner -run 'TestP1_T16a_InvalidationBarrier|TestP1_T16c_PersistedState|TestP1_T40_FinalStateAdmissionMatrix|TestP1_T41_AddSourceHostF1Race' -count=1 -v`，全部 PASS，EXIT=0。说明 3.5.26 现状的破坏性语义是**有意设计且有测试固化**，不是偶发缺陷。

### 结论与分类

- **结论：成立**（完整调用链、事务内全部 DELETE/UPDATE、invalidate/Round guard.commit、BaseURLSnapshot 守卫位置均逐行核实；删除 policy/checks/重置 caps 属实）。
- **分类：设计缺口**（3.5.27 若复用为 Endpoint 级更新会破坏独立历史/Host 授权；现状 3.5.26 语义正确且有测试，非生产 Bug）。

---

## 补充风险（关联三 P0 但原报告未单列，共 8 条）

- **R-01**（关联 A-F01）：**规范化 Origin 写入口径不一致**。`api.addSource` 用 `ep.Origin()`（带显式端口，如 `https://h:443`，`api.go:643`/`endpoint.go:77-82`），`discover`/`Seed` 用 `"https://"+host`（不带端口，`discover.go:69`/`seed.go:56`）。`UNIQUE(base_url)` 只约束原始文本，同一 Origin 可存两种字符串形成重复 Source；`ByURL` 按精确字符串反查，查不到另一种形式。分类：设计缺口。
- **R-02**（关联 A-F01）：**`AddSource` 的 `INSERT OR IGNORE` 掩盖其他约束冲突**（`store.go:523-536`）。未来若在 `sources` 增加 CHECK 或 NOT NULL 约束，`INSERT OR IGNORE` 会静默忽略并返回 `RowsAffected=0`，被上层误判为 `ErrExists`（"地址已存在"），真实错误不可见。分类：设计缺口/迁移风险。
- **R-03**（关联 A-F01）：**其他 URL/身份唯一键**：`tokens.hash TEXT UNIQUE`（`canonical.sql:213`）、`trusted_relays.url TEXT UNIQUE`（`:378`），以及历史 schema `cmd/db-migrate/canonical_3.5.5.sql:54`、`canonical_3.5.7.sql:66` 也有 `UNIQUE(base_url)`。它们不是 Source 网络身份，但 3.5.27 若改 base_url 唯一模型，需明确旧 schema fixture 与这些唯一键是否同步更新，避免迁移回退时出现"唯一键语义不一致"。分类：迁移风险。
- **R-04**（关联 A-F03）：**其他清 policy 的生产路径**。`SetRepoHost`（`host.go:78-130`，`DELETE source_realm_policy :92/:106`、`source_health_scope :95/:111`、`registry_host_recovery :98/:114`）、`DeleteSourceHost`（`hostcaps.go:522-543`，`:537/:540/:543`）、`policy.go:593`、`hostcaps.go:360/451/602` 等多处按 host 清策略/健康。3.5.27 的 Node×Host 授权若沿用这些路径，可能误伤同 Node 其它 Endpoint 的 Host 授权；须逐路径冻结粒度。分类：设计缺口。
- **R-05**（关联 A-F02/A-F03）：**`sourceDeleteSQL` 对 CASCADE 的覆盖不完整**。`store.go:1245-1254` 只显式删 3 张 CASCADE 表（`source_realm_policy`/`checks`/`source_health`）；其余 6 张（`proxy_speed`/`live_speed`/`source_health_scope`/`registry_host_recovery`/`source_host_caps`/`trusted_source_mappings`）**完全依赖 `foreign_keys=ON`**。代码注释（:1243-1244）只为 `checks` 补了"老库未开外键"的兜底；若任何连接以 `foreign_keys=OFF` 执行删源（如离线迁移工具按 §9.3.1 事务外设 OFF），这 6 张表会留孤儿。分类：生产代码健壮性缺口（现状 3.5.26 在 `Open` 固定开启外键时自洽，非 Bug）。
- **R-06**（关联 A-F02）：**`Store.Prune` 按时间全库清 checks**（`store.go:1411-1415` `DELETE FROM checks WHERE ts < ?`），不区分 source/endpoint、无 CASCADE 保护。3.5.27 后若旧 checks 被回填为某 Endpoint 历史，Prune 可能在新 Endpoint 无真实探测前删掉其历史；需与保留期/Endpoint 维度一起冻结。分类：设计缺口。
- **R-07**（关联 A-F03）：**`Store.ChangeEndpoint` 与 `SetBaseURL`、`SetRepoHost` 的旧签名并存**。`SetBaseURL`（`host.go:261-265`）委托 `ChangeEndpoint`；`SetRepoHost`（`host.go:78`）无调用者（生产 grep 仅定义处）。这些遗留入口若被 3.5.27 误用为 Node 级更新，会绕过 Endpoint 身份规则。分类：设计缺口/兼容性风险。
- **R-08**（关联 A-F02）：**`trusted_mapping_audit` 在 `sourceDeleteSQL` 中不被删除**（`canonical.sql:117-126` 设计上"删除前后快照都写这里；无外键，Source 级联删除后历史保留"）。方案 B 删旧 Source 后，该审计表仍保留旧 `source_id`，必须有稳定映射才能查询（§9.1/§9.7 规则 5"只增不改"）。分类：迁移风险。

---

## 收尾核验

- worktree：`git -C <wt-g0-a-p0> status --porcelain` 空（首末两次），HEAD 仍为 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`。报告写入路径 `/opt/data/cache/scratch/3.5.27-review/g0/a-p0.md`，**不在 worktree 内**。
- 真实执行汇总：Go 测试（store 4 项 + G3 回滚 1 项 + runner 4 项）全部 PASS；Python SQLite 3.53.1 直接跑 canonical.sql 的 CASCADE/UNIQUE 实测输出已记录于上文。
- 未能核实/不猜测：任务书 §9.3.1 引用的 `docs/evidence/3.5.27/` SQLite 实测归档不在冻结基线；真实生产数据的重复 Origin/孤儿行数需单独授权；A/B、M1/M2、跨 Node 共享 Origin 仍 G1 待冻结，本报告不裁定。
