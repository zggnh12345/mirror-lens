# 3.5.28 G0 Endpoint 事务审计（endpoint-transaction-audit）

| 项 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree，分支来源 `3.5.28`） |
| 工作树 | `/opt/data/cache/scratch/g0-baseline` |
| 活动任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`；Git Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`；文件 SHA-256 `c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04` |
| 身份清单 | `docs/drafts/3.5.28-r26/3.5.28-R0.26-身份清单.txt`；Blob `adf187055bbf8c127c64e2865a1cf26135cb2b26`；SHA-256 `c608807358b1f0ffc392d1987fa7cbb6b203c32ba4a787902980724b1e44d6c4` |
| UI 修订稿 | Blob `e591090f2ded6bdb2c9e51752bfec74a8e1748c0`；SHA-256 `fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878` |
| 审查范围 | Endpoint 正式写入入口、Realm 写入、MergeNodes、旧 PATCH 链的事务边界、提交顺序、回滚完整性与提交后副作用 |
| 方法 | 只读 `git rev-parse/status`、逐函数 `read_file`、`search_files`；对照任务书 §2.4/§3.3/§3.8 与代码逐条比对 |
| 限制 | 静态审查；未运行测试/数据库/并发复现；未做 SQLite 锁竞争实测；行号对应 HEAD |
| 生成日期 | 2026-12-06 |
| 作者 | Hermes G0 subagent |

判定口径：`CONFIRMED` 为代码事实符合契约；`CONTRADICTION` 为违反；`UNVERIFIED` 为静态代码无法证明。

## 1. 事务边界总表

| 入口 | 事务 API | 事务范围 | COMMIT 位置 | 契约要求 | 判定 |
|---|---|---|---|---|---|
| `AddSource()` | `s.db.Begin()`（deferred） | 源、Endpoint、Realm、事件、caps | `store.go:690` | `BEGIN IMMEDIATE` + `...Conn` helper（`R0.26:391-393`、`:548-555`） | `CONTRADICTION`（EP-P1-05） |
| `AddEndpoint()` | `s.db.Begin()` | 配额、重复、INSERT、Realm 复制 | `endpoints.go:220` | 同上（`:551`） | `CONTRADICTION`（EP-P1-05） |
| `RetireEndpoint()` | `s.db.Begin()` | 单条 UPDATE | `endpoints.go:244` | 同上（`:552`） | `CONTRADICTION`（EP-P1-05） |
| `SetEndpointPreferred()` | `s.db.Begin()` | 清旧首选 + 设新首选 | `endpoints.go:408` | 同上（`:553`） | `CONTRADICTION`（EP-P1-05） |
| `SetEndpointEnabled()` | `s.db.Exec()` 单语句，无显式事务 | 单条 UPDATE | 隐式 autocommit | 同上（`:554`） | `CONTRADICTION`（EP-P1-05） |
| `BatchUpdateEndpoints()` | 不存在 | 无 | 无 | `PUT` 批量（`:555`） | `CONTRADICTION`（EP-P1-08） |
| Endpoint 级 Realm API | 不存在 | 无 | 无 | `PUT/PATCH/DELETE .../realm-policy`（`:556-558`） | `CONTRADICTION`（端点级 Realm 入口缺失，交叉 EP-P1-09） |
| `ReplaceEndpoint()` | `beginImmediate()` | 读源、插新、复制 Realm、退役旧、写镜像、事件 | `host.go:292` | 遗留入口，仅允许过渡；顺序仍须先退役后插入（`R0.26:326-341`） | `CONTRADICTION`（EP-P0-02、EP-P1-03、EP-P1-04） |
| `Store.ChangeEndpoint()` | `beginImmediate()` | 写镜像、删 Realm、重置 caps、事件、删 checks | `host.go:359` | 生产不可达；不得再直接写 `base_url`（`R0.26:537`） | `CONFIRMED`（不可达）；`CONTRADICTION`（实现仍直接写） |
| `MergeNodes()` | `beginImmediate()` | 校验、迁移 Endpoint/Realm/能力、退役来源 | `merge.go:292` | 特殊迁移事务，须守配额/FakeIP/镜像不变量（`R0.26:562`） | `CONTRADICTION`（EP-P1-02、EP-P1-01、EP-P1-06） |
| `SetRealmPolicy()` | `s.db.Begin()` | 读源、校验、fan-out 全部 Endpoint、caps/health/recovery、事件 | `policy.go:300` | Endpoint 级写入须 `BEGIN IMMEDIATE`，只改目标行（`R0.26:816-824`、`:847-848`） | `CONTRADICTION`（交叉 EP-P1-09） |
| `DeleteRealmPolicy()` | `s.db.Begin()` | 只删策略行 + 事件 | `policy.go:740-741` | 还须 caps/health/recovery 副作用（`R0.26:858`） | `CONTRADICTION`（交叉 EP-P1-09） |
| `SetRepoHost()` | `withSourceLive()` → `s.db.Begin()` | 改 Host 归属、删/升 Realm、seed 策略、caps/recovery/事件 | `host.go:396` | Host/Realm 写入也应统一边界（`R0.26:391`） | `CONTRADICTION`（EP-P1-05、EP-P1-09） |
| `RestoreSource()` → `SetStatusWhy()` | `s.db.Begin()` | archived→pending、全部 Endpoint `policy_gen+1`、清 caps/health/recovery、事件 | `store.go:1021` | 恢复写 Realm 不得命中退役行，且不应另起普通事务 | `CONTRADICTION`（交叉 EP-P1-05、EP-P1-09） |

`beginImmediate()` 的真实实现为 `db.Conn(ctx)` + `BEGIN IMMEDIATE`，`hostcaps.go:157-167`；`rollbackConn()` 为同连接 `ROLLBACK`，`hostcaps.go:169-171`。

### 1.1 `MaxOpenConns(1)` 与普通 `db.Begin()` 的关系

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 连接池上限 | `store.go:219-223` | `sql.Open("sqlite", ...)` 后 `db.SetMaxOpenConns(1)`，注释“单写者最稳” | `CONFIRMED` | 进程内所有 Store 操作共享 1 个连接，普通 `Begin()` 也被动串行化 |
| 是否等价于 `BEGIN IMMEDIATE` | `store.go:223`、`endpoints.go:169`、`store.go:539` | 单连接防止同进程第二事务并发，但 deferred 事务直到首次写才取写锁；多进程/迁移工具/外部 SQLite 连接不受该 pool 限制 | `CONTRADICTION`（契约） | 不能把 `MaxOpenConns(1)` 当作 `BEGIN IMMEDIATE` 的等价保证；任务书 `R0.26:391` 明确禁止两套写入路径 |
| 是否有代码显式依赖该设置 | `store.go:223`、`hostcaps.go:157-167` | 无注释声明普通 `Begin()` 依赖单连接；`beginImmediate` 仍独立获取同连接并显式 `BEGIN IMMEDIATE` | `UNVERIFIED`（设计意图） | 运行时风险被单连接降低，但语义与多进程安全仍未达标（EP-P1-05） |
| 事务外校验 | `api/endpoints.go:40-63`；`endpoints.go:165`、`:174-196`；`host.go:207`、`:226`；`policy.go:247` | API 先做字段/URL 形态校验；Store 在事务内重做 `NormalizeEndpoint`、Node 退役、配额、重复检查；`ReplaceEndpoint` 的规范化在 `beginImmediate` 前，但为纯函数；未发现仅靠 API 才成立的 Endpoint 写入校验 | `CONFIRMED`（核心校验在 Store/事务内） | 绕过 API 的 `AddSource` 仍复用 Store 校验；批量入口缺失（EP-P1-08） |

## 2. AddSource 事务细查

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务开始 | `store.go:537-543` | 注释声明“sources、source_host_caps、source_realm_policy、source_events 必须一起成功/回滚”，随后 `s.db.Begin()` | `CONTRADICTION` | 普通 deferred 事务，未用 `beginImmediate`（EP-P1-05） |
| 源行插入 | `store.go:544-557` | `INSERT OR IGNORE INTO sources(...)`；冲突时回查并返回 `ErrExists` | `CONFIRMED` | 无 |
| 仓库恢复行 | `store.go:562-575` | `INSERT INTO registry_host_recovery` 仅在 `RepoHost != ""` 且非 `ghcr.io`/`docker.io` 时执行 | `CONFIRMED`（现有行为） | 空 RepoHost 时无恢复行，需按 EP-006 判断是否遗漏 |
| 初始 Endpoint | `store.go:583-601` | 直接 INSERT，不经过 `AddEndpoint()`/共享 helper | `CONTRADICTION` | 独立 INSERT，违反统一 helper（EP-P1-05） |
| 附加 Endpoint | `store.go:602-636` | 循环内自行做配额/重复/INSERT | `CONTRADICTION` | 同上 |
| Realm 初始化 | `store.go:645-655` | 独立 `policySeedForSource()` + `setRealmPolicyTx()`，且 caps 尚未写入 | `CONTRADICTION` | 违反固定顺序“caps → 读 Host → 策略”，也保留独立语义分支（EP-P1-05） |
| 策略事件 | `store.go:656-658` | `recordPolicyChangeTx()` 在 Realm 写入后、caps 写入前 | `CONFIRMED`（同事务） | 事件存在，但 caps 失败会整体回滚 |
| Host caps | `store.go:661-688` | 事务内 upsert Docker/GHCR/RepoHost 能力行 | `CONFIRMED`（同事务） | 但晚于 Realm，违反 `R0.26:575` 顺序 |
| COMMIT | `store.go:690` | 六类行全部写完后提交 | `CONFIRMED` | 无部分提交 |
| Commit 后缓存 | `store.go:693-695` | 仅 `AdditionalEndpoints` 时 invalidate；单 Endpoint 不改变模式 | `CONFIRMED` | 见下 |
| 初始 Endpoint 缓存 | `store.go:583-601`、`:693-695`；`sources.go:237-247` | 初始单 Endpoint 不改变全局 `multiEndpointMode()`（仍为单）；附加第 2 个时 `AdditionalEndpoints` 分支 invalidate | `CONFIRMED` | 无 |
| 零 Endpoint Realm | `store.go:650-654`；`policy.go:326-328` | `setRealmPolicyTx` 0 行返回 nil；AddSource 仍写 `policy_change` | `CONTRADICTION` | 初始化成功假象（EP-P1-09） |
| 回滚完整性 | `store.go:539-690` | 所有写入都用同一 `*sql.Tx`，defer Rollback | `CONFIRMED` | 无跨连接混用 |

## 3. 单项 Endpoint 事务细查

### 3.1 AddEndpoint

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `endpoints.go:169` | `s.db.Begin()`，非 IMMEDIATE | `CONTRADICTION` | EP-P1-05 |
| 事务内读 Node 状态 | `endpoints.go:174-182` | 读 `sources.retired` 并拒绝退役 Node | `CONFIRMED` | 无 |
| 配额与重复 | `endpoints.go:184-196` | 同一事务内 `count(*)` 两次 | `CONFIRMED`（原子性）；`CONTRADICTION`（配额口径） | EP-P1-02 |
| INSERT 与 Realm 复制 | `endpoints.go:198-219` | 同一事务；INSERT 后紧接着复制 Realm | `CONFIRMED`（原子性） | Realm 来源不过滤状态（EP-P1-09） |
| 零 Endpoint 首建 Realm | `endpoints.go:198-219` | 复制源子查询无旧行时 `INSERT...SELECT` 0 行；不调用 `policySeedForSource()`，事务仍提交 | `CONTRADICTION` | 新 Endpoint 无策略，EP-009 方案 A 未实现（EP-P1-09） |
| 结果验证 | `endpoints.go:202-219` | 仅检查 INSERT/复制错误；不复核最终集合、preferred、quota | `UNVERIFIED` | 无显式最终校验，依赖前置检查 |
| `base_url` 同步 | `endpoints.go:164-225` | 事务内无 `sources.base_url` 更新 | `CONTRADICTION` | 镜像与集合不同步（EP-P1-06） |
| COMMIT 后缓存 | `endpoints.go:220-223` | 先 Commit，再 invalidate | `CONFIRMED`（顺序正确） | 无 |
| API 审计 | `api/endpoints.go:63-69` | Store 提交后 `InvalidateSource` + `audit`，再响应 | `CONFIRMED` | 审计失败不回滚业务（需审计专项确认） |

### 3.2 RetireEndpoint

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `endpoints.go:229` | 普通 `Begin()` | `CONTRADICTION` | EP-P1-05 |
| 退役 UPDATE | `endpoints.go:236-237` | 单条 SQL 同时改 enabled/preferred/gen/origin | `CONFIRMED`（原子） | 无 |
| 行存在性 | `endpoints.go:241-243` | `RowsAffected != 1` 返回 NotFound | `CONFIRMED` | 无 |
| 退役前读取 | `endpoints.go:228-237` | 不读取 Node 状态/集合；不校验 archived | `CONTRADICTION` | 可退役 archived Node 的行（需 API 层是否拦截） |
| 最终集合校验 | `endpoints.go:228-249` | 无；允许 0 enabled，符合 EP-009 拟定 | `CONFIRMED` | 但无不可路由派生状态（EP-P0-01） |
| `base_url` 同步 | `endpoints.go:228-249` | 无 | `CONTRADICTION` | EP-P1-06 |
| COMMIT 后缓存 | `endpoints.go:244-247` | 先 Commit，再 invalidate | `CONFIRMED` | 无 |

### 3.3 SetEndpointPreferred

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `endpoints.go:387` | 普通 `Begin()` | `CONTRADICTION` | EP-P1-05 |
| 清旧首选 | `endpoints.go:393-398` | `UPDATE ... WHERE node_id=(SELECT node_id ... WHERE id=?) AND id<>? AND preferred=1`；无 enabled 过滤，但 disable 已清 preferred | `CONFIRMED` | 无 |
| 设新首选 | `endpoints.go:400-407` | `WHERE id=? AND enabled=1`；`RowsAffected` 必须 1 | `CONFIRMED` | 退役/禁用行不能被设为 preferred |
| 幂等/gen | `endpoints.go:400-401` | 即使值未变也 `gen=gen+1` | `CONTRADICTION`（相对 §2.5 第 12 条“只对实际变化递增”；待 EP-007） | 无谓代次失效 |
| 最终集合校验 | `endpoints.go:386-408` | 无；依赖应用层 | `UNVERIFIED` | 无 DB 唯一约束兜底 |
| `base_url` 同步 | `endpoints.go:386-408` | 无 | `CONTRADICTION` | 多 Endpoint 下首选变化本应触发镜像重算（EP-P1-06） |
| COMMIT 后缓存 | `endpoints.go:408` | 无 invalidate（仅 gen 变化） | `UNVERIFIED` | 依赖读取方按 gen 失效 |

### 3.4 SetEndpointEnabled

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `endpoints.go:413-420` | 单条 `s.db.Exec`，autocommit，不进入 BEGIN IMMEDIATE | `CONTRADICTION` | EP-P1-05 |
| 退役行保护 | `endpoints.go:415-416` | `enabled=true` 分支只按 id，无 `#retired-`/状态判断 | `CONTRADICTION` | 可复活退役行（EP-P1-10） |
| 清 preferred | `endpoints.go:418` | 停用同时清 preferred | `CONFIRMED` | 无 |
| 最终集合校验 | `endpoints.go:413-429` | 无；允许 0 enabled | `CONFIRMED`（EP-009 拟定） | 无不可路由派生（EP-P0-01） |
| `base_url` 同步 | `endpoints.go:413-429` | 无 | `CONTRADICTION` | 0/1 enabled 切换后镜像过期（EP-P1-06） |
| 缓存 | `endpoints.go:427` | 成功后 invalidate | `CONFIRMED` | 无 |

## 4. 旧链与特殊迁移事务

### 4.1 ReplaceEndpoint（旧 PATCH 实际落点）

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `host.go:212` | `beginImmediate` | `CONFIRMED`（边界本身） | 无 |
| 读取阶段 | `host.go:219-231` | 只读 `status/base_url`，不读全部 Endpoint、不读 preferred/Realm 来源 | `CONTRADICTION` | 违反 §2.4“读取全部未退役 Endpoint”（EP-P1-03） |
| 变更计划 | `host.go:232-258` | 只收集 enabled 旧 ID，直接 INSERT 新行 | `CONTRADICTION` | 无计划、无校验、先插后退役（EP-P1-03） |
| 固定 Realm 来源 | `host.go:266-272` | 遍历旧 ID 复制，未固定“当前 preferred=1 AND enabled=1”单一来源；零旧行时不 seed | `CONTRADICTION` | 主键冲突/来源不确定/首建无 Realm（EP-P1-04、EP-P1-09） |
| 先退役后插入 | `host.go:255-277` | 实际顺序：INSERT 新行（255）→ 复制 Realm（267）→ 退役旧行（273） | `CONTRADICTION` | 地址交换/改到现有 Origin 必冲突（EP-P1-03） |
| 结果验证 | `host.go:279-292` | 无最终配额/唯一性/preferred/不可路由校验 | `CONTRADICTION` | 集合可被压缩为 1（EP-P0-02） |
| `base_url` 同步 | `host.go:279-288` | 同一事务内更新 | `CONFIRMED` | 仅该遗留路径正确 |
| 事件与 COMMIT | `host.go:289-292` | 事件写入后 COMMIT | `CONFIRMED` | 无 |
| 提交后副作用 | `host.go:292-297` | invalidate；Runner 协调层在成功后按 `PersistedPending` 通知（`manage.go:107-110`） | `CONFIRMED` | 无 |
| FakeIP | `host.go:205-298` | 无 literal 检查 | `CONTRADICTION` | EP-P1-01 |

### 4.2 Store.ChangeEndpoint / SetBaseURL

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 生产可达性 | 全仓检索；`host.go:368-371` 仅委托 | 无生产调用；`SetBaseURL` 仅测试调用 | `CONFIRMED` | 无生产风险 |
| 事务边界 | `host.go:308` | `beginImmediate` | `CONFIRMED` | 无 |
| Endpoint 集合 | `host.go:338-358` | 完全不 INSERT/UPDATE `source_endpoints`，只改 `base_url`、删全部 Realm、重置 caps、删 checks | `CONTRADICTION`（若被误用） | 会留下 Endpoint 与镜像不一致；任务书要求停止该写法（EP-P2-01） |
| Realm 删除范围 | `host.go:342-345` | 删除该 Node 全部 Endpoint 的 Realm（含退役） | `CONTRADICTION` | 历史审计数据被删除 |
| COMMIT | `host.go:359-364` | COMMIT 后 invalidate | `CONFIRMED` | 无 |

### 4.3 MergeNodes

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `merge.go:198-208` | `beginImmediate` + 同连接；失败 rollback | `CONFIRMED` | 无 |
| 事务内校验 | `merge.go:210-259` | 事务内读取两个 Node、检测 Host 冲突 | `CONFIRMED` | 无 |
| Endpoint 迁移 | `merge.go:391-420` | 逐来源 enabled 行 INSERT 新 ID，复制 Realm | `CONFIRMED`（原子） | 无 FakeIP 门禁（EP-P1-01） |
| 配额检查 | `merge.go:384-403` | `COUNT(*)` 含 tombstone | `CONTRADICTION` | EP-P1-02 |
| `base_url` 同步 | `merge.go:178-292` | 事务内无重算 | `CONTRADICTION` | EP-P1-06 |
| 来源退役 | `merge.go:261-268` | 同一事务内 `retired=1/merged_into/generation+1` | `CONFIRMED` | 无 |
| COMMIT | `merge.go:292-295` | 成功后 `committed=true` | `CONFIRMED` | 无 |
| 并发占用 | `merge.go:184-195` | 进程内 `mergeBusy` 防同 mergeID 并发，先于 DB 事务 | `CONFIRMED` | 多进程/多实例语义未验证 |

### 4.4 SetRealmPolicy / DeleteRealmPolicy

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 事务边界 | `policy.go:240` | `SetRealmPolicy()` 普通 `s.db.Begin()` | `CONTRADICTION` | EP-P1-05（正式 Realm 写入要求 IMMEDIATE） |
| 目标粒度 | `policy.go:307-350` | 按 Node fan-out 到全部 Endpoint，不分目标 endpoint_id | `CONTRADICTION` | 端点级 Realm 编辑缺失，退役行也被写（EP-P1-09） |
| caps 保护 | `policy.go:275-278` | `enabled=1` 强制置 1 | `CONTRADICTION` | 编辑 Realm 复活 Host 能力，任务书 `R0.26:848` 明确禁止 |
| 健康/恢复副作用 | `policy.go:279-296` | 删除 health_scope、条件删 health、重置 recovery | `CONFIRMED`（Node×Host 粒度） | 无 |
| 事件/COMMIT | `policy.go:297-300` | 事件与策略同事务 | `CONFIRMED` | 无 |
| 零 Endpoint | `policy.go:326-328` | 返回 nil，caps 已被置 enabled=1，事件仍写 | `CONTRADICTION` | 零 Endpoint 也产生成功副作用（EP-P1-09） |
| Delete 副作用 | `policy.go:716-742` | 只删策略行 + 写事件；不重置 caps/health/recovery | `CONTRADICTION` | 与 `R0.26:858` 冲突（EP-P1-09） |
| Delete 事务边界 | `policy.go:721` | 普通 Begin | `CONTRADICTION` | EP-P1-05 |
| `SetRepoHost()` 事务边界 | `host.go:375-397` | `withSourceLive()` 普通 Begin，成功 `Commit` | `CONTRADICTION` | EP-P1-05 |
| `SetRepoHost()` 过滤 | `host.go:143-146`、`:108-109` | 对 `node_id` 全部 Endpoint 更新策略，不排除退役/禁用行 | `CONTRADICTION` | EP-P1-09 |
| `RestoreSource()` 事务边界 | `store.go:969-1021` | `SetStatusWhy()` 普通 Begin，成功 `Commit` | `CONTRADICTION` | EP-P1-05 |
| `RestoreSource()` 过滤 | `store.go:989-994` | 对 `node_id` 全部 Endpoint（含退役）执行 `policy_gen+1` | `CONTRADICTION` | EP-P1-09 |

## 5. 提交顺序与提交后副作用

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| AddSource COMMIT 前写事件 | `store.go:656-658`、`:690` | 事件在事务内 | `CONFIRMED` | 无 |
| AddSource caps 晚于 Realm | `store.go:645-655`、`:661-688` | Realm 先写、caps 后写 | `CONTRADICTION` | 违反 `R0.26:575` 顺序（EP-P1-05） |
| AddSource 单 Endpoint 缓存 | `store.go:583-601`、`:693-695`、`sources.go:237-247` | 初始单 Endpoint 不改变全局 `multiEndpointMode()`，无需 invalidate；第 2 个附加行才触发 | `CONFIRMED` | 无 200ms 旧模式窗口 |
| AddEndpoint 缓存 | `endpoints.go:220-223` | COMMIT 后 invalidate | `CONFIRMED` | 无 |
| Retire/Preferred/Enabled 缓存 | `endpoints.go:247`、`:408`、`:427` | Retire/Enabled invalidate；Preferred 只 bump gen，但不改变 enabled 计数，`multiEndpointMode()` 无需失效 | `CONFIRMED` | 无 |
| Replace 事件/缓存 | `host.go:289-296` | 事件在事务内，COMMIT 后 invalidate | `CONFIRMED` | 无 |
| Change 事件/缓存 | `host.go:353-363` | 事件在事务内，COMMIT 后 invalidate | `CONFIRMED` | 无 |
| Merge 事件/缓存 | `merge.go:285-297` | COMMIT 后 `invalidateMultiEndpointCache()` | `CONFIRMED` | 无 |
| API 审计晚于 COMMIT | `api/endpoints.go:68-69` | 业务提交后才 `audit` | `CONFIRMED` | 审计失败不会回滚业务；是否符合审计契约待专项 |

## 6. 发现清单（本文件主责）

| ID | 级别 | 发现 | 关键证据 |
|---|---|---|---|
| EP-P1-05 | P1 | 正式 Endpoint 写入未统一 `BEGIN IMMEDIATE`/`...Conn` 边界：AddSource、AddEndpoint、RetireEndpoint、SetEndpointPreferred 用普通 `db.Begin()`；SetEndpointEnabled 为单语句 autocommit；批量入口不存在。AddSource 还保留独立 Endpoint INSERT、独立 `policySeedForSource()`，且 Realm 先于 Host caps；`SetRepoHost()` 与 `RestoreSource()/SetStatusWhy()` 也在普通 `Begin()` 中写 Realm 策略/gen | `store.go:539`、`:583-655`、`:661-690`、`:969-1021`；`endpoints.go:169`、`:229`、`:387`、`:413-420`；`host.go:153`、`:375-397`；`hostcaps.go:157-167`；任务书 `R0.26:391-393`、`:548-556`、`:575` |

### 关联发现（主责在其他文件）

| ID | 级别 | 关系 |
|---|---|---|
| EP-P0-02 | P0 | 旧 PATCH→Engine.ChangeEndpoint→ReplaceEndpoint 仍是生产改址事务，且先插后退役、压缩多 Endpoint |
| EP-P1-01 | P1 | Replace、Merge、AddEndpoint 事务内均无 FakeIP literal 门禁 |
| EP-P1-02 | P1 | AddEndpoint/Merge 的 `count(*)` 含 tombstone，事务内配额误判 |
| EP-P1-03 | P1 | Replace 事务顺序违反“先退役全部旧行，再插入新行”，地址互换触发 UNIQUE |
| EP-P1-04 | P1 | Replace 逐旧行复制 Realm 到同一新 ID，触发 `(endpoint_id,host)` 主键冲突 |
| EP-P1-06 | P1 | AddEndpoint/Retire/Preferred/Enabled/Merge 事务均不重算 `sources.base_url` |
| EP-P1-08 | P1 | `PUT /api/sources/{id}/endpoints` 与 `BatchUpdateEndpoints()` 缺失，无正式集合事务 |
| EP-P1-09 | P1 | Realm 写入未按目标 Endpoint、未过滤退役；零 Endpoint 返回 nil 仍记成功；`host caps` 被置 enabled=1 |
| EP-P2-03 | P2 | 迁移回填在自身事务内直接 INSERT，不复用规范化/门禁 helper |

## 7. 结论

- 五个正式单项/建源入口均未使用任务书要求的 `BEGIN IMMEDIATE` + 同连接 helper；AddSource 还是独立实现，事务契约整体未落地（P1）。
- `ReplaceEndpoint()` 虽使用 `beginImmediate`，但事务内的写入顺序、Realm 来源和最终校验全部不符合 §2.4，且该路径仍是生产旧 PATCH 的实际落点（P0）。
- Realm 的 Node 级 fan-out 与 `host caps` 复活不属于 Endpoint 目标事务，且零 Endpoint 时仍产生成功副作用（交叉 P1）。
- 各入口的 COMMIT 后缓存失效基本在提交后执行，未见“提交前发通知”；Merge 在 COMMIT 后调用 `invalidateMultiEndpointCache()`（`merge.go:292-296`）。
- 本文件为 HEAD 静态审查，未运行任何构建、测试、SQLite 并发或运行时验证。
