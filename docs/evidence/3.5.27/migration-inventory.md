# 3.5.27 迁移测试台账 UNVERIFIED 补齐 — 14 表矩阵与 T117 判定

> **当前性说明（2026-12-02，HEAD af2ae52）**：本文件记录的是 staging 新库导入时期的 T105/T117 分析。迁移实现此后已改为同库原地单事务 + `VACUUM INTO`；T115 已 PASS、T117 重测 PASS、T119 已补真实进程 SIGKILL 测试。当前迁移形态以 `../transaction-boundary-audit.md` 与台账 `../T01-T120-ledger.md` 为准；本文件的 14 表关系语义仍有效，T117 的“N/A”结论已被后续原地重建测试覆盖。

- 证据批次：`G1-20261201`（`/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/`）
- 生成日期：2026-12-02
- 判定对象：测试台账 `T01-T120-LEDGER.md` 中 4 项 `UNVERIFIED` — **T26 / T27 / T105 / T117**
- 工作区：`/opt/data/cache/scratch/3.5.27-impl`（git HEAD `1e3e9d3342df9d3fdbcf0b2f907ac1fafb4492a4`）
- 真实迁移 fixture：`/opt/data/cache/scratch/rv/mig/`
  - `in3526.db`（构造的带真实数据的 3.5.26 库）、`out3527.db`（已成功迁移的 3.5.27 库）
  - `base3526.sql`（3.5.26 canonical）、`make3526.py`、`check3527.py`（21 断言，已知 FAILS=0）
- `db-migrate` 二进制：由 `golang:1.27` 容器现编译 `go build -o /tmp/dbm ./cmd/db-migrate`，产物 `rv/mig/dbm`
- 断言脚本：`/opt/data/cache/scratch/rv/mig/check3527_unverified.py`（新增；不改生产代码）
- 运行日志：`CHECK3527-UNVERIFIED.stdout.log`（同目录，真实 stdout）

---

## 0. 回源清单（逐字规格 + 代码）

| 来源 | 路径 / 小节 | 用途 |
| --- | --- | --- |
| 任务书 §13.2 T26 | `_taskbook.txt:2243` `- T26：凭据与 AAD 不变；` | T26 逐字规格 |
| 任务书 §13.2 T27 | `_taskbook.txt:2244` `- T27：迁移不复制健康状态到新 Endpoint；` | T27 逐字规格 |
| 任务书 §13.2 T117 | `_taskbook.txt:2248` `- T117：表重建引用恢复——父表重建后子表/视图/触发器引用指向最终表；` | T117 逐字规格 |
| 任务书 §13.9 T105 | `_taskbook.txt:2373` `- T105：14 张关联表迁移矩阵完整性——每张表有 FK、动作、历史归属与回滚结论；` | T105 逐字规格 |
| 任务书 §9.7 | `_taskbook.txt:1952-1980` 14 张 `source_id` 关联表矩阵（9 `ON DELETE CASCADE` / 5 无外键） | T105 冻结基线 |
| 任务书 §25 字段裁定表（G0 必答项 25） | `_taskbook.txt:927`、`:1201-1228` | `sources` 逐字段裁定（`status`=Node 聚合「重算不复制」、`pin_*`→Endpoint） |
| 设计冻结 §25 `sources` 字段迁移裁定表 | `3.5.27-design-freeze.md:118-133` | `status/status_at/status_reason/probe_at`=Node 聚合「重算不复制」 |
| 设计冻结 §4 Node/Endpoint 状态归属 | `3.5.27-design-freeze.md:27-31` | Endpoint 级健康独立；禁止把 Node 聚合健康反向写回 Endpoint |
| 设计冻结 §6 数据迁移 / §22 回滚 | `3.5.27-design-freeze.md:40-46,101-103` | 单事务原地重建冻结模型；回滚「不改凭据文件/AEAD AAD」 |
| 设计冻结 §5 / §13.2 阶段 A | `_taskbook.txt:2125` | 迁移后单 Endpoint 场景「行为等价」；不得提前接入多 Endpoint |
| 任务书 §9.2 / §2.3 / R2-06 | `_taskbook.txt:1786,576,1932` | 迁移必须保持「健康状态」；旧 `checks` 行只映射到迁移时对应的初始 Endpoint |
| `internal/store/schema/canonical.sql` | 3.5.27 Stage A DDL（14 表 + `source_endpoints`；无视图、无触发器） | 结构基线 |
| `base3526.sql` / `canonical.sql`(3.5.26) | `rv/mig/base3526.sql` | 输入结构基线 |
| `cmd/db-migrate/main.go` | `runMigrate` / `copyAll`(:1113) / `backfillEndpoints`(:1186) / `backfillTrustedMappings`(:1267) / `rebuildSequences`(:1621) / `publishNoClobber`(:553) | 迁移实现 |
| `internal/secret/secret.go` | `const aad = "mirror-lens/secret/v1"`(:25)、`KeySize=32`(:22)、`Encrypt/Decrypt`(:132/146) | 设置页 AAD 格式 |
| `internal/secret/creds.go` | `credsVersion=1` / `credsAADPrefix="mirror-lens/registry-creds/v1|"` / `digestPrefix="MLCRED1|"`(:27-31)、`seal/open`(:311/331) | 仓库凭据 AAD 格式 |
| `docs/evidence/3.5.27/sqlite-migration-probe.log` | CASE 6（RENAME 引用改写 / `legacy_alter_table`） | T117 引擎能力证据（非本实现路径） |

---

## 1. 执行结果（真实运行，非推断）

```
$ python3 /opt/data/cache/scratch/rv/mig/check3527_unverified.py
...
判定汇总：PASS=120 COVERED=2 N_A=4 UNVERIFIED=0 FAIL=0  (断言总数=126)
FAILS= 0 []
```

- 基线脚本 `check3527.py` 同步复跑：`FAILS= 0 []`（21 断言，未改动）。
- `db-migrate verify --db out3527.db`：`ok schema_version=3.5.27 baseline=3.5.26 hash=75bfb6…394d`。
- 生产代码未改：`git diff HEAD -- cmd/db-migrate/main.go internal/store/schema/canonical.sql internal/secret/*.go internal/store/schema/schema.go` 输出为空。
- 脚本内含 `chk()` 自检：故意传 `cond=False` 验证其被强制降为 `FAIL` 并计入 `FAILS`，防止「标签掩盖假断言」。（开发期一次真实自检曾暴露 1 条写错的条件并被修复，最终运行 0 FAIL。）

### 逐条建议（严格口径，与 `T01-T120-LEDGER.md` 判定口径一致）

| 项 | 台账原状态 | **建议状态** | 依据 | 残留缺口 |
| --- | --- | --- | --- | --- |
| **T26 凭据与 AAD 不变** | UNVERIFIED | **PASS** | 真实 `db-migrate migrate` 前后 `secret.key` / `registry_creds.enc` / `config.yaml`(`token_enc`) 逐字节 SHA-256 不变；迁移后仍按 v1 AAD 解密成功；`main.go` 全文无凭据文件/密钥/`secret` 包/AAD/加解密引用；AAD 常量相对 git HEAD 无改动；凭据相关表逐列字节等价 | 无（凭据文件是外部文件系统对象，本证据用真实 triad + 真实二进制覆盖；生产环境须随库备份同对 `secret.key`/`registry_creds.enc` 做同口径校验） |
| **T27 迁移不复制健康状态到新 Endpoint** | UNVERIFIED | **COVERED**（**不判 PASS**） | 4 张 Endpoint 级历史/健康表行数 `pre==post`、非派生列逐列等价、`endpoint_id` 仅指向本 Node 初始 Endpoint、`checks` 无跨 Node/非初始端点复制行、`source_endpoints` 无健康列、`backfillEndpoints` 只 INSERT `source_endpoints` 且只 `UPDATE … SET endpoint_id=?` | 「新增第二 Endpoint 后健康为空/Unknown」的严格形式需 Stage B 多端点用例；本 Stage A 单 Endpoint 场景不存在第二个端点承载复制（§12.2 行为等价 + §9.2 必须保持健康状态），故只判 COVERED，缺口明列 |
| **T105 14 张关联表迁移矩阵** | UNVERIFIED | **PASS** | 14 表逐表：FK 动作（9 CASCADE / 5 无 FK，PRAGMA 实读）、行数保真、归属逐列等价、动作语义、派生 `endpoint_id` 归属、主键不变与逐表回滚结论；`foreign_key_check` 无孤儿、`integrity_check=ok` | 无（矩阵见 §2；本 fixture 有数据的表为 checks/source_health_scope/source_host_caps/trusted_source_mappings/tokens/blobs/cache_entries，其余空表按「行数 0→0 + 逐列等价 + FK/PK 核对」验证，属合法空集证明） |
| **T117 表重建引用恢复** | UNVERIFIED | **N_A** | 本实现是 staging 新库导入（`ATTACH mode=ro` + `EnsureFresh` 建全新库 + `INSERT INTO main.… SELECT … FROM src.…` + `os.Link` 发布），**不存在 `ALTER TABLE` / `RENAME TO` / `DROP TABLE` 表重建**；3.5.27 canonical 与 PRE/POST 实库均无视图、无触发器；附「FK/索引指向最终表、无 `*_new` 残留、`foreign_key_check` 干净」等价替代证据 | 与任务书 §9.3.1「单轨/单库/单事务/原地重建」冻结模型**形态不符**，属设计裁定项（同 T115/T118/T119/T120 一类），不是测试缺口；若实现改回原地重建，T117 必须按 CASE 6 探针重测，本 N/A 不覆盖该路径 |

> 状态口径提醒：T117 的 `N_A` 只否定「表重建引用恢复」在本实现中的**适用性**，不等于「迁移实现符合 §9.3.1 冻结模型」。二者必须分开记录，不得用 N/A 掩盖实现形态差异。

---

## 2. T105 — 14 张 `source_id` 关联表迁移矩阵（逐表）

数据来自 `in3526.db → out3527.db` 真实逐表/逐列断言（`check3527_unverified.py` T105 段）。
`pre/post` 为行数；「归属保真」= 两库共享非派生列的全量有序行比较；「动作」来自 `cmd/db-migrate/main.go`。
回滚列统一为：**旧库以 `mode=ro&query_only(1)` 打开且 ATTACH 亦 `mode=ro`（main.go:189,199,253），迁移失败丢弃 staging（main.go:237-243），成功经 `publishNoClobber`(`os.Link`) 原子发布；回退 = 恢复 `in3526.db`（含 `-wal`/`-shm` 与配对的 `secret.key`/`registry_creds.enc`）**。

| # | 表 | 主键 | FK / ON DELETE | 迁移动作 | `endpoint_id` | pre→post 行数 | 历史归属语义 | 归属保真 | 回滚结论 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `source_realm_policy` | `(source_id,host)` | `source_id→sources.id` **CASCADE** | `copyAll` 原样搬迁（3.5.26 与 3.5.17 Canonical 同构，本版不重建策略） | 无 | 0→0 | Node×Host 授权主体，保留原授权主体 | ✅ 逐列等价 | 旧表仍可读、PK 不变、整体恢复 |
| 2 | `source_host_caps` | `(source_id,host)` | **CASCADE** | `copyAll` 原样搬迁（已是权威数据，`runMigrate` 对 3.5.26 跳过 `backfillHostCaps`） | 无 | 3→3 | Node×Host 能力判定，保留原判定 | ✅ 逐列等价 | 同上 |
| 3 | `trusted_source_mappings` | `(registry_host,source_id)` | **CASCADE** | `copyAll` 原样搬迁；`generation` 另由 `backfillTrustedMappings` 建行（不臆造映射） | 无 | 4→4 | Node×Host 信任关系，保留原信任关系 | ✅ 逐列等价 | 同上 |
| 4 | `trusted_mapping_audit` | `id` | **无 FK** | `copyAll` 原样搬迁；无级联、不推断 | 无 | 0→0 | 追加式审计，只增不改 | ✅ 逐列等价 | 同上（无 FK 表不依赖级联，显式搬迁） |
| 5 | `checks` | `id` | **CASCADE** | `copyAll` 原样搬迁 + `backfillEndpoints` 回填 `endpoint_id`=初始 Endpoint | **派生**（pre 无 / post 有） | 8→8 | Endpoint 探测历史，保留原 Endpoint 归属（§2.3/R2-06 旧行只映射初始 Endpoint） | ✅ 非派生 16 列逐列等价；`endpoint_id`∈{1,2,3,4} 且 = Node→初始 Endpoint | 同上 |
| 6 | `proxy_speed` | `id` | **CASCADE** | `copyAll` 原样搬迁（Stage A 未加 `endpoint_id`） | 无 | 0→0 | Endpoint 指标，保留原归属 | ✅ 逐列等价 | 同上 |
| 7 | `live_speed` | `id` | **CASCADE** | `copyAll` 原样搬迁（Stage A 未加 `endpoint_id`） | 无 | 0→0 | Endpoint 指标，保留原归属 | ✅ 逐列等价 | 同上 |
| 8 | `source_events` | `id` | **无 FK** | `copyAll` 原样搬迁，保留原 `source_id` | 无 | 0→0 | 历史/事件，只增不改，保留事件发生时身份 | ✅ 逐列等价 | 同上（无 FK 不级联，显式处理） |
| 9 | `source_health` | `(source_id,family)` | **CASCADE** | `copyAll` 原样搬迁 + 回填 `endpoint_id`；**不新建行** | **派生** | 0→0 | Endpoint 健康状态，保留原状态 | ✅ 逐列等价 | 同上 |
| 10 | `source_health_archive` | `(source_id,family,batch)` | **无 FK** | `copyAll` 原样搬迁 | 无 | 0→0 | 健康历史归档，只增不改，不改变原始归属 | ✅ 逐列等价 | 同上 |
| 11 | `source_health_scope` | `(source_id,family,scope,gen)` | **CASCADE** | `copyAll` 原样搬迁 + 回填 `endpoint_id`；**不新建行** | **派生** | 4→4 | Endpoint scope 健康，保留 scope 语义与 `fails/gen` | ✅ 非派生 7 列逐列等价；`endpoint_id`∈{1,2,3,4} | 同上 |
| 12 | `registry_host_recovery` | `(source_id,family,scope)` | **CASCADE** | `copyAll` 原样搬迁，保留恢复代次 | 无 | 0→0 | Host×Endpoint 恢复代次 | ✅ 逐列等价 | 同上 |
| 13 | `blob_integrity_failures` | `id` | **无 FK** | `copyAll` 原样搬迁，保留原 `source_id` | 无 | 0→0 | 故障时归属诊断，只增不改 | ✅ 逐列等价 | 同上 |
| 14 | `breaker_state` | `(source_id,kind)` | **无 FK** | `copyAll` 原样搬迁 + 回填 `endpoint_id`；**不新建行** | **派生** | 0→0 | Endpoint 熔断状态 | ✅ 逐列等价 | 同上 |

**矩阵核对**：14 张表，9 张 `ON DELETE CASCADE`（#1,2,3,5,6,7,9,11,12）、5 张无外键（#4,8,10,13,14）——与任务书 §9.7 冻结矩阵逐表一致（PRAGMA `foreign_key_list` 实读 `on_delete` 值核对，非仅凭 DDL 文本）。

**§9.7 规则逐条对应**：
1. 「不得把所有旧 `source_id` 改成保留 Node ID」→ 14 表 `source_id` 逐列等价，`source_id` 未被改写。
2. 「历史可查询性与历史原始身份分开」→ 追加式审计表（#4,#8,#10,#13）只增不改，原 `source_id` 保留。
3. 「CASCADE 表必须先迁移再删除；无 FK 表必须显式处理」→ 本实现**不删除任何旧表/行**（staging 新库导入），CASCADE 表随 `copyAll` 搬迁；5 张无 FK 表同样逐表 `INSERT … SELECT`，不依赖级联。
4. 「`checks` 仅加 `endpoint_id` 不够；删除旧 Source 会 CASCADE 删行」→ 本实现无删除路径，`source_id` 的 CASCADE 不触发；`endpoint_id` 由 `backfillEndpoints` 回填，且 `source_id` 原值保留。
5. 「`source_health_archive`/`source_events`/`trusted_mapping_audit`/`blob_integrity_failures` 只增不改」→ 4 张表逐列等价、行数 `pre==post`。
6. 「每张表必须有迁移前后行数、主键、外键、唯一性对照」→ 脚本逐表断言行数、PK（`table_info` 实读）、FK 动作、逐列等价；POST 新增 `idx_checks_endpoint` / `idx_source_endpoints_node` / `idx_sources_base_url_active` 与 canonical.sql 一致。

**附加全局断言**：`PRAGMA foreign_key_check` 返回 0 行、`PRAGMA integrity_check='ok'`（迁移工具 `checkIntegrity` 同样要求，main.go:1706）。

---

## 3. T26 — 凭据与 AAD 不变（证据细节）

### 3.1 凭据/AAD 格式常量（回源 `internal/secret`）

| 常量 | 值 | 位置 | 校验 |
| --- | --- | --- | --- |
| `aad` | `mirror-lens/secret/v1` | `secret.go:25` | 正则匹配源码字面值 |
| `KeySize` | `32`（AES-256-GCM） | `secret.go:22` | 同上 |
| `credsVersion` | `1` | `creds.go:28` | 同上 |
| `credsAADPrefix` | `mirror-lens/registry-creds/v1|` | `creds.go:29` | 同上（per-host AAD：`prefix+host`） |
| `digestPrefix` | `MLCRED1|` | `creds.go:30` | 同上（`recordDigest` 输入前缀） |

`git diff HEAD -- internal/secret/secret.go internal/secret/creds.go` 为空 → **迁移未改写任何 AAD/格式常量**。

### 3.2 迁移代码不触碰凭据（回源 `cmd/db-migrate/main.go`）

- `main.go` 全文不含 `registry_creds.enc` / `secret.key` / `internal/secret` / `credsAADPrefix` / `mirror-lens/secret` / `Encrypt(` / `Decrypt(` / `LoadOrCreateKey` / `NewCredStore`；import 闭包只有 `registryhost`/`store`/`store/schema`/`modernc.org/sqlite`。
- 文件写入仅 2 处：`os.Create(dst)`（`copyFile`，staging 副本，main.go:472）与 `os.WriteFile(tmp,data)`（`writePolicyReport`，报告临时文件，main.go:538），**均不指向凭据文件**；`os.Rename` 仅报告文件原子写（main.go:541），不是表重建。
- 旧库 `mode=ro&_pragma=query_only(1)` + `PRAGMA query_only=ON`（main.go:189,199），ATTACH 亦 `mode=ro`（main.go:253）。
- `backfillEndpoints` 只 `INSERT INTO source_endpoints`、`UPDATE "<4 张历史表>" SET endpoint_id=?`，函数体无 `cred`/`secret` 字样。

### 3.3 真实 db-migrate 运行前后字节等价（triad 证据）

按 `secret` 包 v1 格式在临时目录造真实 triad，并把凭据 DB 侧代次写入 fixture 副本：

| 文件 | 格式 | 迁移前 SHA-256(前16) | 迁移后 SHA-256(前16) | 结论 |
| --- | --- | --- | --- | --- |
| `secret.key` | `base64(32-byte key)+"\n"`，0600 | 与迁移后相同 | 相同 | 字节不变 |
| `registry_creds.enc` | `credsDoc{version:1,hosts:{quay.io:{nonce,ct}},revoked}`，AES-256-GCM AAD=`mirror-lens/registry-creds/v1|quay.io` | 与迁移后相同 | 相同 | 字节不变；迁移后仍按 v1 AAD 解密出 `username=svc` |
| `config.yaml` 的 `token_enc` | `base64(nonce‖ct)`，AAD=`mirror-lens/secret/v1` | 与迁移后相同 | 相同 | 字节不变；迁移后仍按 secret/v1 AAD 解密出 `ghp_exampletoken` |

> 说明：triad 每次运行用 `os.urandom` 生成新 nonce/新 key，因此**跨运行**的文件 SHA-256 值不同；断言的语义是「**同一次 `db-migrate migrate` 运行前后**该文件的字节 SHA-256 不变」（脚本 `before`/`after` 字典逐项比较），并用解密成功证明密文与 AAD 格式未被改写。`CHECK3527-UNVERIFIED.stdout.log` 中打印的哈希前 16 位仅为该次运行的实例值，不作为可复现的固定常量。

`./dbm migrate --in src.db --out out.db --baseline 3.5.26` 真实 `exit=0`；DB 侧 `registry_host_gen(host='quay.io',gen=7,cred_digest=MLCRED1|…,updated_at=1700000000)` 逐列保真。

### 3.4 凭据相关 DB 表逐列字节等价

`tokens`(1→1)、`registry_host_gen`(0→0)、`trusted_source_mappings`(4→4)、`trusted_mapping_audit`(0→0) 共享列全量有序行相等。`trusted_mapping_generation` 由 `backfillTrustedMappings` 从源库 `source_host_caps` 既有 Host 集合**仅新增** `generation=1` 行（pre=0 → post=`[('registry-1.docker.io',1)]`），不改写任何既有行、不属凭据改写。

---

## 4. T27 — 迁移不复制健康状态到新 Endpoint（语义裁定）

**规格张力**：§13.2 T27 要求「不复制健康状态到新 Endpoint」，但 §9.2 要求「迁移必须保持健康状态」、§12.2 阶段 A 要求「单 Endpoint 行为等价」、§2.3/R2-06 要求「旧 `checks` 行只映射到迁移时对应的初始 Endpoint」。本实现（方案 A，`sources` 为 Node）在单 Endpoint 阶段把 4 张 Endpoint 级历史/健康表**整体保留并回填归属**到每 Node 唯一的初始 Endpoint，而不是删除/复制。

**「不复制」的可观察判定（脚本逐表断言）**：

| 断言 | 结果 |
| --- | --- |
| 每 Node 恰 1 个初始 Endpoint（4 Node→4 Endpoint） | PASS |
| `checks` / `source_health` / `source_health_scope` / `breaker_state` 行数 `pre==post`（8/0/4/0） | PASS（无新建健康行） |
| 4 表非派生列逐列等价（`fails`/`ok_at`/`last_at`/`gen` 等健康值未被改写或重算） | PASS |
| `endpoint_id` 每行仅指向本 Node 初始 Endpoint；无跨 Node / 非初始 Endpoint 行 | PASS（违规行=0） |
| `source_endpoints` 无 `fails`/`status`/健康列 | PASS |
| `backfillEndpoints` 函数体只 `INSERT source_endpoints`、只 `UPDATE … SET endpoint_id=?`（不写健康值） | PASS |

**为何判 COVERED 而非 PASS**：fixture 是 Stage A 单 Endpoint 场景，不存在「第二个新 Endpoint」可供复制；严格形式「新增第二 Endpoint 后其健康为空/Unknown」（设计冻结 §4：Endpoint 健康独立、禁止把 Node 聚合反向写回 Endpoint）需 Stage B 多端点用例（生产 `AddEndpoint`（`internal/store/endpoints.go:143`）确实不写任何健康表，属代码侧旁证，但本证据链未跑该路径的迁移后断言）。按台账口径「有相关测试但只间接/部分覆盖，缺口列明」→ **COVERED**，不冒充 PASS。

---

## 5. T117 — 表重建引用恢复的 N/A 判定与理由

### 5.1 逐字规格

§13.2 T117：「**表重建引用恢复——父表重建后子表/视图/触发器引用指向最终表**」；§9.3.1 冻结「单轨、单数据库、单事务、**原地重建**」并明确表重建算法（CREATE 新表 → 复制 → DROP 旧表 → `RENAME` → 恢复索引/触发器/视图 → 检查 FK 引用 → `foreign_key_check`/`integrity_check`），CASE 6 探针证明 `legacy_alter_table=OFF` 时 `RENAME` 会把子表 FK/视图/触发器引用改写成 `"parent_new"`。

### 5.2 本实现形态（回源 `cmd/db-migrate/main.go`）

```
runMigrate:
  src   = sql.Open("file:<in>?mode=ro&_pragma=query_only(1)")   # 旧库只读 (:189)
  tmp   = "<out>.tmp-<pid>"                                     # staging 新库 (:231)
  target= sql.Open("file:<tmp>?mode=rwc")
  schema.EnsureFresh(target, baseline)                          # 全新库建 Canonical DDL (:249)
  ATTACH DATABASE '<in>' AS src (mode=ro)                      # 只读挂载旧库 (:253)
  copyAll: INSERT INTO main."<t>" (...) SELECT ... FROM src."<t>"   (:1113-1173)
  backfillEndpoints / backfillTrustedMappings / rebuildSequences
  checkIntegrity (foreign_key_check + integrity_check)         (:1706)
  publishNoClobber(tmp, out)  → os.Link(tmp,out) + os.Remove(tmp)  (:553)
```

- **没有 `CREATE TABLE …_new` / `DROP TABLE` / `ALTER TABLE … RENAME TO`**：脚本对 `main.go` 全文做 SQL 级正则（`\bALTER\s+TABLE\b`、`\bRENAME\s+TO\b`、`\bDROP\s+TABLE\b`）实读，三者均为空。`os.Rename`(main.go:541) 是报告文件的原子写、注释中的 "rename" 是文字，均非表重建。
- **没有视图、没有触发器**：`canonical.sql`（3.5.27）只含表与索引；PRE/POST 实库 `sqlite_master` 的 `type='view'`/`type='trigger'` 均为 `[]`。T117 所要求「恢复」的对象在本实现中根本不存在。
- **引用从一开始就指向最终表**：所有表由 `EnsureFresh` 一次性按最终表名创建，`copyAll` 直接写入最终表；14 张 `source_id` 关联表的 FK 均 `REFERENCES sources(id)`，`source_endpoints.node_id` 亦 `REFERENCES sources(id)`。

### 5.3 N/A 判定

> **T117 = N/A（不适用）**：本实现是「staging 新库导入」而非「原地表重建」，规格所定义的「父表重建后子表/视图/触发器引用被 RENAME 改写、须恢复指向最终表」的场景不发生。因此 T117 既不是 PASS（没有该路径可测），也不是 FAIL（没有产生错误引用），按台账口径应记为 **N/A 并附理由**，而非继续挂 UNVERIFIED 或补一个与本实现无关的重建测试。

### 5.4 等价替代证据（不冒充 T117 的 PASS）

| 断言 | 结果 |
| --- | --- |
| POST 全部 FK 引用目标表均真实存在于最终库（`bad_refs=[]`） | PASS |
| POST 无 `*_new` / 临时表残留，表清单与 canonical.sql 一致 | PASS |
| `PRAGMA foreign_key_check` 返回 0 行、`integrity_check=ok` | PASS |
| CASE 6 探针（`sqlite-migration-probe.log`）已归档：`legacy_alter_table=0` 时 RENAME 改写引用、`=1` 时保留 | COVERED（引擎能力证据，不适用于本实现；**若改为原地重建，必须据此重测 T117**） |

### 5.5 必须同时记录的设计裁定事项（不得被 N/A 掩盖）

任务书 §9.3.1 明确「**禁止 staging 数据库作为迁移执行模型**、禁止跨库 ATTACH 复制、禁止以 `publishNoClobber` 替代数据库事务」，而本实现恰好采用这三条被禁止的形态。这与台账「关键口径说明 #3：T115 不是缺测试，而是实现形态不符」同源，属**设计/实现偏离裁定**，需由 G1/发布门禁单独裁定（同 T115/T118/T119/T120）。本证据文档只解决「T117 该判什么」，不宣称迁移实现符合 §9.3.1。

---

## 6. 新增/修改文件清单

| 文件 | 类型 | 说明 |
| --- | --- | --- |
| `/opt/data/cache/scratch/rv/mig/check3527_unverified.py` | **新增 check 脚本** | 126 条断言，覆盖 T26/T27/T105/T117；含 `chk()` 自检、真实 triad、真实 `db-migrate` 实跑 |
| `/opt/data/cache/scratch/rv/mig/dbm` | 编译产物 | `golang:1.27` 容器内 `go build -o /tmp/dbm ./cmd/db-migrate` 后 `docker cp` 取出（非生产代码） |
| `/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/CHECK3527-UNVERIFIED.stdout.log` | **证据日志** | 最终运行真实 stdout（PASS=120 COVERED=2 N_A=4 UNVERIFIED=0 FAIL=0，FAILS=0） |
| `/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/MIGRATION-TABLE-MATRIX.md` | **证据文档** | 本文件（14 表矩阵 + T117 N/A 判定） |

**未改动**：`check3527.py`（21 断言，复跑 FAILS=0）、所有生产代码（`cmd/db-migrate/main.go`、`internal/store/schema/canonical.sql`、`internal/secret/*.go` 等相对 git HEAD 无 diff）。

---

## 7. 复跑命令

```bash
cd /opt/data/cache/scratch/rv/mig
python3 check3527.py                    # 基线：FAILS= 0 []
python3 check3527_unverified.py         # 本次：PASS=120 COVERED=2 N_A=4 UNVERIFIED=0 FAIL=0 / FAILS= 0 []
./dbm verify --db out3527.db            # ok schema_version=3.5.27 hash=75bfb6…394d
cd /opt/data/cache/scratch/3.5.27-impl && git diff HEAD --stat   # 生产代码无改动
```
