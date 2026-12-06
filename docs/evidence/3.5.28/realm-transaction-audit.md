# 3.5.28 G0 Realm 事务与写入路径专项取证

- 项目：`mirror-lens`
- 版本：`3.5.28`
- G0 ID：`G0-3.5.28-20261206`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- G0 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：任务书 §3.3、§3.4、§3.6-§3.8、§6.5 `:1927-1940`、`:1956-1967`；代码范围 `internal/store/store.go`、`policy.go`、`endpoints.go`、`host.go`、`hostcaps.go`、`merge.go`、`internal/runner/manage.go`、`internal/api/api.go`、`internal/api/policy.go`、`internal/api/endpoints.go`、Schema。
- 方法：只读静态代码审查；逐写入路径核对事务 API、conn 生命周期、Realm 顺序、校验位置、副作用和提交后失效；每条结论给出 `文件:行号`；不把设计文字当实现事实；不把静态审查写成运行时测试通过。未修改生产代码、测试、Schema、配置、CI；未提交、未推送。
- 判定口径：结论表的 `CONFIRMED` 表示该行“审查命题”成立，`CONTRADICTION` 表示命题被代码反证，`UNVERIFIED` 表示静态审查无法证明；发现清单的 `CONTRADICTION` 表示代码与任务书要求冲突。
- 限制：未执行并发事务压力测试；未构造 SQLite `SQLITE_BUSY`；未做运行时故障注入。涉及“是否实际触发锁冲突”的结论只写成静态风险，不写成已复现。行号为 HEAD `d50bbcd...`，`git diff a5be2d4..HEAD -- internal cmd` 为空。
- 生成日期：`2026-12-06`
- 作者：`Hermes G0 subagent`

## 1. 结论总表

| 编号 | 审查命题 | 判定 | 任务书要求 | 代码锚点 |
|---|---|---|---|---|
| RTA-01 | `beginImmediate()` 确实执行 `db.Conn` + `BEGIN IMMEDIATE` | `CONFIRMED` | 事务开始到提交使用同一 `*sql.Conn` | `internal/store/hostcaps.go:157-167` |
| RTA-02 | Realm 写入主路径 `SetRealmPolicy()` 使用普通 `s.db.Begin()` | `CONFIRMED` | 禁止普通 `db.Begin()` | `internal/store/policy.go:240`；任务书 `:643`、`:818` |
| RTA-03 | `DeleteRealmPolicy()` 使用普通 `s.db.Begin()` | `CONFIRMED` | 禁止普通 `db.Begin()` | `internal/store/policy.go:721` |
| RTA-04 | `AddSource()` 使用普通 `s.db.Begin()` | `CONFIRMED` | AddSource 的 Endpoint/Host/Realm 必须统一 helper/`BEGIN IMMEDIATE` | `internal/store/store.go:539`；任务书 `:575`、`:1927` |
| RTA-05 | `AddEndpoint()` 使用普通 `s.db.Begin()` | `CONFIRMED` | Endpoint 创建不得用普通事务 | `internal/store/endpoints.go:169`；任务书 `:643` |
| RTA-06 | `SetRepoHost()` 经 `withSourceLive()` 使用普通 `s.db.Begin()` 删除 Realm | `CONFIRMED` | 所有 Realm 写入必须走正式 `BEGIN IMMEDIATE` 入口 | `internal/store/host.go:79-110`、`:375-397`；任务书 `:548-571` |
| RTA-07 | `SetEndpointPreferred()` / `SetEndpointEnabled()` 不改 Realm，但事务形态不一致 | `CONFIRMED` | Endpoint 生命周期写入共用同一 Node 级 `BEGIN IMMEDIATE` | `internal/store/endpoints.go:386-408`、`:413-428` |
| RTA-08 | `ReplaceEndpoint()` 使用 `beginImmediate()` + 同一 `*sql.Conn` | `CONFIRMED` | 地址变更必须 `BEGIN IMMEDIATE` | `internal/store/host.go:211-217`、`:292` |
| RTA-09 | `MergeNodes()` 使用 `beginImmediate()` + 同一 `*sql.Conn` | `CONFIRMED` | 合并必须 `BEGIN IMMEDIATE` | `internal/store/merge.go:197-208`、`:292` |
| RTA-10 | `AddSourceHost()` 使用 `beginImmediate()`，但 caps 先于 Realm | `CONFIRMED` | 顺序应为 caps → 读 caps → Realm | `internal/store/hostcaps.go:417`、`:445-457`；任务书 `:826-838` |
| RTA-11 | `RemoveSourceHost()` 使用 `beginImmediate()`，删除 Realm 并清健康/恢复 | `CONFIRMED` | Host 删除方向正确 | `internal/store/hostcaps.go:510`、`:538-561` |
| RTA-12 | `SetRealmPolicy()` 的 caps/health/recovery/事件副作用全在普通 `*sql.Tx` 内 | `CONFIRMED` | 必须同一 `*sql.Conn` 事务辅助函数 | `internal/store/policy.go:275-299`；任务书 `:856` |
| RTA-13 | `DeleteRealmPolicy()` 只删策略、写事件，缺 caps/health/recovery | `CONFIRMED` | DELETE 必须补齐全部副作用 | `internal/store/policy.go:726-741`；任务书 `:858` |
| RTA-14 | `SetRealmPolicy()` 在事务内只重读 Node/cap，不复用 handler 的 `GetSourceHost` 结果 | `CONFIRMED` | 事务内重新读取 Node/Endpoint/Host cap | `internal/store/policy.go:247-268`；`internal/api/policy.go:59-67` |
| RTA-15 | `DeleteRealmPolicy()` 事务内不重读 Node/Endpoint/Host cap | `CONFIRMED` | 事务内重验 | `internal/store/policy.go:716-742` |
| RTA-16 | 全仓无 `expected_policy_gen` 校验/CAS | `CONTRADICTION` | Endpoint 级写入必须支持代次冲突 409 | `internal/api/policy.go:81-89`；`internal/store/policy.go:235-300`；搜索 0 命中 |
| RTA-17 | `AddSource()` 的 Realm 写入早于 `source_host_caps` upsert | `CONFIRMED` | 固定顺序 sources → Endpoint → caps → 读 caps → Realm | `internal/store/store.go:649-655`、`:661-688`；任务书 `:826-838` |
| RTA-18 | `AddSource()` 的 Realm Host 集合来自硬编码 + `RepoHost`，不是 `source_host_caps` | `CONFIRMED` | Host 集合唯一来源为 `source_host_caps` | `internal/store/store.go:645-648`；任务书 `:442-454` |
| RTA-19 | 零 Endpoint 时 `setRealmPolicyTx()` 返回 `nil`，调用方仍提交并写事件 | `CONFIRMED` | 必须记录 `skipped_no_endpoint`，不得标记成功 | `internal/store/policy.go:326-328`、`:354-358`；`internal/store/store.go:649-658`；`internal/store/endpoints.go:211-224` |
| RTA-20 | `AddEndpoint()` 的 16 配额 `count(*)` 包含 tombstone | `CONFIRMED` | tombstone 不占配额 | `internal/store/endpoints.go:183-188`；任务书 `:659-663` |
| RTA-21 | `AddSource()` 的附加 Endpoint 配额 `count(*)` 包含 tombstone | `CONFIRMED` | 同上 | `internal/store/store.go:611-617` |
| RTA-22 | `MergeNodes()` 的 `keepCount` 包含 tombstone | `CONFIRMED` | 同上 | `internal/store/merge.go:384-402` |
| RTA-23 | `ReplaceEndpoint()` 复制多个旧 Endpoint 同 Host Realm 会主键冲突 | `CONFIRMED` | 不得静默压缩多 Endpoint；不得触发 PK 冲突 | `internal/store/host.go:232-277`；`internal/store/schema/canonical.sql:89-96`；任务书 `:723-724`、`:739` |
| RTA-24 | `ReplaceEndpoint()` 对活跃 Endpoint 多于 1 的 Node 没有显式错误，直接压缩为单 Endpoint | `CONFIRMED` | 必须返回错误，不得静默压缩 | `internal/store/host.go:232-258`；任务书 `:739` |
| RTA-25 | 旧 PATCH 地址分支仍调 `Engine.ChangeEndpoint()`，再调 `ReplaceEndpoint()` | `CONFIRMED` | 旧 PATCH 不得承担地址修改 | `internal/api/api.go:990-991`；`internal/runner/manage.go:93-99`；`internal/store/host.go:205`；任务书 `:726-739` |
| RTA-26 | `MaxOpenConns(1)` 只是连接池配置，代码注释未把它写成事务隔离证明 | `CONFIRMED`（配置事实）/ 风险成立 | 不得依赖 `MaxOpenConns(1)` 维持正确性 | `internal/store/store.go:219-223`；任务书 `:646`、`:651` |
| RTA-27 | 普通 `db.Begin()` 路径没有显式 `BEGIN IMMEDIATE`，不能证明写锁在事务开始时已取得 | `CONFIRMED`（代码结构） | 必须显式 `BEGIN IMMEDIATE` | `internal/store/policy.go:240`、`:721`；`internal/store/store.go:539`；`internal/store/endpoints.go:169`；任务书 `:625`、`:643` |
| RTA-28 | `AddSource()` 在同一事务写 `registry_host_recovery` 与 `source_events` | `CONFIRMED` | 必须同事务 | `internal/store/store.go:565-575`、`:656-658`、`:690` |
| RTA-29 | `AddSource()` 可在 `CreateInitialEndpoint=false` 且 BaseURL 非法时留下零 Endpoint Node | `CONFIRMED` | 零 Endpoint 必须可识别/不可路由，不得伪造策略成功 | `internal/store/store.go:584-600`、`:645-658`；任务书 `:1934`、`:1967` |
| RTA-30 | `SetRealmPolicy()` 不 bump Endpoint `gen`，也不由 API 调 `InvalidateSource()` | `CONFIRMED` | COMMIT 后失效在途票据/当前 Round | `internal/store/policy.go:269-300`；`internal/api/policy.go:95`；任务书 `:854` |

## 2. 事务原语与连接配置

### 2.1 `beginImmediate()`

`internal/store/hostcaps.go:157-167`：

```go
func beginImmediate(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
    conn, err := db.Conn(ctx)
    if err != nil { return nil, err }
    if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
        conn.Close()
        return nil, err
    }
    return conn, nil
}
```

- 从连接池取一条 `*sql.Conn`，在这条连接上执行 `BEGIN IMMEDIATE`。
- 返回 `*sql.Conn`，调用方必须在同一 conn 上 `COMMIT`/`ROLLBACK`；`rollbackConn()` 也在同一 conn 执行 `ROLLBACK`（`internal/store/hostcaps.go:169-171`）。
- 这是任务书 `:625-626` 要求的形态。

### 2.2 普通 `db.Begin()`

`internal/store/policy.go:240`、`:721`，`internal/store/store.go:539`，`internal/store/endpoints.go:169`、`:229`、`:387`、`:442`，`internal/store/host.go:376` 均为：

```go
tx, err := s.db.Begin()
```

- 返回 `*sql.Tx`，由 `database/sql` 的默认 deferred 事务开始；代码没有显式 `BEGIN IMMEDIATE`。
- 任务书 `:643` 明确禁止用普通 `db.Begin()` 代替 `BEGIN IMMEDIATE`。
- 这些路径中，`SetRealmPolicy()`、`DeleteRealmPolicy()`、`AddSource()`、`AddEndpoint()`、`SetRepoHost()` 都直接写 Realm 或删除 Realm，属于违规范围。

### 2.3 `MaxOpenConns(1)` 的定位

`internal/store/store.go:219`：

```go
db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)")
```

`internal/store/store.go:223`：

```go
db.SetMaxOpenConns(1) // modernc/sqlite: 单写者最稳
```

事实：

- 连接池上限为 1，所有操作串行复用一条连接。
- 注释只说明“单写者最稳”，没有把它写成事务隔离证明。
- 但任务书 `:646`、`:651` 明确：`MaxOpenConns(1)` 只能作为连接池配置，不能作为事务隔离证明。普通 `db.Begin()` 路径没有 `BEGIN IMMEDIATE`，因此不能因为池大小为 1 就认为写锁在事务开始时已取得。
- 这不是“代码注释声称它是保证”，而是“代码只配置了池大小，事务原语仍不合规”。判定为 `CONFIRMED`（配置事实）+ `CONTRADICTION`（任务书要求的事务原语）。

## 3. Realm 相关写入路径矩阵

| 写入路径 | 事务形态 | Realm 行为 | caps/health/recovery | 事件/缓存 | 判定 |
|---|---|---|---|---|---|
| `AddSource()` | `s.db.Begin()`（`store.go:539`） | 每个 Host 走 `setRealmPolicyTx(..., false)`（`:649-655`）；Host 集合硬编码（`:645-648`） | recovery 在 Realm 前（`:565-575`）；caps 在 Realm 后（`:661-688`） | 事件在 caps 前（`:656-658`）；commit `:690`；commit 后清多 Endpoint 缓存 `:693-695` | 事务/顺序/Host 来源均违规；P1-06 |
| `SetRealmPolicy()` | `s.db.Begin()`（`policy.go:240`） | Node 下全部 Endpoint fan-out（`:269`、`:307-350`） | caps `enabled=1`、health scope、docker/ghcr health、recovery（`:275-299`） | Node 级事件（`:297`、`:354-358`）；API `Changed()`（`api/policy.go:95`） | 事务/目标/副作用范围均违规；P0-01/P1-03 |
| `DeleteRealmPolicy()` | `s.db.Begin()`（`policy.go:721`） | Node×Host 全删（`:726-727`） | 无 | Node 级事件（`:738`）；API `Changed()`（`:108`） | 事务/范围/副作用均违规；P1-04 |
| `AddEndpoint()` | `s.db.Begin()`（`endpoints.go:169`） | 从任意有策略 Endpoint 复制（`:211-217`）；零 Endpoint 首建 0 行仍成功（`:220-224`） | 无 caps/health/recovery | 无事件；commit 后清缓存（`:223`） | 事务/继承/首建语义违规；P1-05 |
| `SetRepoHost()` | `withSourceLive()` 普通 `db.Begin()`（`host.go:376`） | 删除非保留 Host 的 Realm（`:93-110`） | 删除 scope/recovery（`:97-101`、`:114-119`） | `recordPolicyChangeTx()`（`:103`）；无 Endpoint 事件 | 普通事务删除 Realm；P2-04 |
| `ReplaceEndpoint()` | `beginImmediate()`（`host.go:212`） | 逐个旧 Endpoint 复制到新 ID（`:266-272`） | 无 caps/health/recovery | 事件 `:289`；commit `:292`；commit 后清缓存 `:296` | 事务形态正确，但多 Endpoint/同 Host 冲突；P1-07 |
| `MergeNodes()` | `beginImmediate()`（`merge.go:198`） | 逐来源 enabled Endpoint 复制（`:357-359`、`:415-420`） | 无 | 合并事件 `:285-288`；commit `:292`；清缓存 `:296` | 事务形态正确；配额/冲突检测另计；P2-01/P2-05 |
| `AddSourceHost()` | `beginImmediate()`（`hostcaps.go:417`） | 全部 Endpoint fan-out，含退役行（`:451-457`） | caps `enabled=1`（`:445-448`）；health scope/recovery/docker health（`:462-484`） | Host 事件 `:493`；commit `:496` | 事务正确、fan-out 错误、会复活 Host；P1-06/P0-01 |
| `RemoveSourceHost()` | `beginImmediate()`（`hostcaps.go:510`） | Node×Host 全删（`:553-556`） | 删 health scope/recovery/docker health（`:541-561`） | Host 事件 `:563`；commit `:566` | 方向正确 |
| `SetEndpointPreferred()` | `s.db.Begin()`（`endpoints.go:387`） | 不碰 Realm | 无 | 无事件；commit `:408` | 事务形态不符合统一边界；RTA-07 |
| `SetEndpointEnabled()` | 单条 `s.db.Exec()`（`endpoints.go:420`） | 不碰 Realm | 无 | 无事件；`invalidateMultiEndpointCache()` `:427` | 无事务；RTA-07 |
| `RetireEndpoint()` | `s.db.Begin()`（`endpoints.go:229`） | 不删 Realm（历史保留） | 无 | 无事件 | 退役行保留；事务形态不符 |
| `RetireNode()` | `s.db.Begin()`（`endpoints.go:442`） | 不删 Realm | 无 | 无事件 | 同上 |

## 4. `SetRealmPolicy()` 事务内校验与副作用

### 4.1 校验位置

`internal/store/policy.go:247-268`：

1. `SELECT 1,status,base_url FROM sources WHERE id=?`（`:247`）——事务内重读 Node。
2. `status=="archived"` 拒绝（`:260-262`）——不检查 `retired`。
3. `SELECT 1 FROM source_host_caps WHERE source_id=? AND host=?`（`:263`）——事务内重读 Host cap 存在性；不读 `enabled`。
4. 没有 Endpoint 查询；没有 `endpoint_id` 参数（`:235`）。
5. 没有策略行查询；没有 `expected_policy_gen`（`:235`）。

handler 的前置校验：

`internal/api/policy.go:59-67`：

```go
if r.Method != http.MethodGet {
    if _, serr := s.st.GetSource(id); serr != nil { 404 }
    if _, herr := s.st.GetSourceHost(id, host); herr != nil { 400 }
}
```

- 这两个查询在事务外（`:60`、`:64`），Store 不再复用其结果，而是在事务内重新查 `sources` 与 `source_host_caps`（`policy.go:247`、`:263`）。
- 因此不存在“完全复用事务外校验”的问题，但存在“事务外先拒绝、事务内只重验部分对象”的问题：Endpoint 归属/退役、`expected_policy_gen` 从未在事务内校验。
- 任务书 `:820`、`:645` 要求事务内重新读取 Endpoint 归属、Node 未退役、Host cap；当前只重读 Node/cap。

### 4.2 副作用

`internal/store/policy.go:269-299`：

- `setRealmPolicyTx()`：写 Node 下全部 Endpoint 行（`:269`、`:307-350`）。
- caps：`UPDATE source_host_caps SET enabled=1, effective_status=?, registry_path_mode=''`（`:275-277`）。
- health scope：`DELETE FROM source_health_scope WHERE source_id=? AND family='registry' AND scope=?`（`:279-282`）。
- docker/ghcr health：`DELETE FROM source_health WHERE source_id=? AND family=?`（`:283-291`）。
- recovery：`UPDATE registry_host_recovery SET state='initial', next_probe_at=?, rec_failures=0, retry_failures=0, last_error='', updated_at=?`（`:292-296`）。
- event：`recordPolicyChangeTx(tx, sourceID)`（`:297`）→ `INSERT INTO source_events(...)`（`:354-358`）。
- commit：`tx.Commit()`（`:300`）。

与任务书 §3.8.4 对照：

- caps 的 `effective_status`/`registry_path_mode` 方向正确；`enabled=1` 错误（`:275`，任务书 `:848` 要求保持原值）。
- health scope / docker-ghcr health / recovery 的 SQL 与任务书 `:849-851` 基本一致；但作用域是 Node×Host，符合 §3.8.5 的粗粒度要求。
- 事件是 Node 级，缺 Endpoint ID；任务书 `:852` 要求 API 审计明细带 Endpoint ID，事件本身可 Node 级。
- 所有写入在同一 `*sql.Tx`，不是同一 `*sql.Conn`；任务书 `:856` 明确禁止混用 `*sql.Tx`。

### 4.3 提交后失效

- `SetRealmPolicy()` 本身没有调用 `Engine.InvalidateSource()`。
- API handler 在 Store 返回后调用 `s.eng.Changed()`（`internal/api/policy.go:95`）。
- `Changed()` 只触发 `onChange` 回调（`internal/runner/runner.go:126-130`），不失效 slot/activeRound。
- `InvalidateSource()` 才会 `slots.get(id).invalidate()` 并 `activeRound.invalidate()`（`internal/runner/runner.go:135-145`）。
- 因此任务书 `:854` 的“COMMIT 后调用 `Engine.InvalidateSource(node_id)`”未满足。

## 5. `DeleteRealmPolicy()` 事务解剖

`internal/store/policy.go:716-742`：

```go
tx, err := s.db.Begin()
...
res, err := tx.Exec(`DELETE FROM source_realm_policy
    WHERE host=? AND endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`, host, sourceID)
...
if n == 0 { return v2auth.ErrPolicyMissing }
if err := recordPolicyChangeTx(tx, sourceID); err != nil { return err }
return tx.Commit()
```

事实：

- 普通 `db.Begin()`（`:721`），不是 `BEGIN IMMEDIATE`。
- 不读 `sources`；不校验 Node 存在、archived、retired。
- 不读 `source_endpoints` 的归属/退役状态；只按 `node_id` 子查询删除全部行。
- 不读 `source_host_caps`；不存在 `enabled` 校验。
- 不读当前策略行；没有 `expected_policy_gen`。
- 删除后只写 Node 级 `policy_change` 事件（`:738`）。
- 没有 caps/health/recovery/gen/cache 副作用。

与任务书 `:858` 逐字对应：基线 `DeleteRealmPolicy()` 只删策略和写事件；Endpoint 级 DELETE 必须补齐，不能复用该旧方法。

## 6. `AddSource()` 的事务顺序

`internal/store/store.go:539` 开普通事务，`defer tx.Rollback()`（`:543`）。

实际顺序：

1. `INSERT OR IGNORE INTO sources`（`:544-546`）。
2. `registry_host_recovery` 初始化（`:565-575`）。
3. 初始 Endpoint（`:583-600`）。
4. 附加 Endpoint（`:602-635`）。
5. Realm：`policyHosts := map[string]bool{"docker.io": true, "ghcr.io": true}` + `x.RepoHost`（`:645-648`）；逐个 `policySeedForSource` + `setRealmPolicyTx(..., false)`（`:649-655`）。
6. `recordPolicyChangeTx`（`:656-658`）。
7. `source_host_caps` upsert（`:661-688`）。
8. `tx.Commit()`（`:690`）。

任务书 `:575` 的固定顺序是 sources → Endpoint → caps → 读 caps → Realm。基线的顺序是 sources → recovery → Endpoint → Realm → 事件 → caps，Realm 在 caps 之前，且 Host 集合不是从 caps 读取。判定 `CONTRADICTION`。

补充：

- `policyHosts` 硬编码 `docker.io`/`ghcr.io`，加 `RepoHost`（`:645-648`），不是 `SELECT host FROM source_host_caps`。
- `policySeedForSource()` 对未知 Host 使用 BaseURL origin（`internal/store/policy.go:379-412`）；不是“按 caps 枚举 + 首选快照”的统一 helper。
- `setRealmPolicyTx()` 在 0 Endpoint 时返回 nil（`:326-328`）；`recordPolicyChangeTx()` 仍写事件（`store.go:656-658`）；`AddSource()` 仍提交（`:690`）。零 Endpoint 的 Realm 初始化被当作成功。
- `AddSource()` 在 `CreateInitialEndpoint=false` 且 BaseURL 非法时，只跳过初始 Endpoint（`:584-600`），不阻止后续 Realm/事件/caps；形成零 Endpoint Node（`:1934`）。

## 7. `AddEndpoint()` 的事务与继承

`internal/store/endpoints.go:169` 开普通事务。

- 事务内读 `sources.retired`（`:174-181`），退役 Node 拒绝。
- `SELECT count(*) FROM source_endpoints WHERE node_id=?`（`:183-188`）统计全部历史行，含 tombstone。
- `INSERT` 新 Endpoint（`:198-201`），不含 `allow_plain_http`，取 Schema 默认 0。
- 继承：`INSERT ... SELECT ... FROM source_realm_policy WHERE endpoint_id=(SELECT id ... ORDER BY preferred DESC,id LIMIT 1)`（`:211-217`）。
  - 子查询从策略表开始，只会在“有策略行”的 Endpoint 中选；
  - 无 `enabled=1`/退役过滤；
  - 不调用 `v2auth.DefaultRealmsFor()`，不读 `source_host_caps`。
- 零 Endpoint Node 首建：子查询无行，`INSERT ... SELECT` 写 0 行，但 `tx.Commit()` 仍成功，返回新 ID（`:220-224`）。
- 提交后 `invalidateMultiEndpointCache()`（`:223`），无 `InvalidateSource()`。

判定：事务形态普通、继承来源错误、零 Endpoint 首建策略缺失仍成功、配额含 tombstone。P1-05。

## 8. `ReplaceEndpoint()` 的事务与多 Endpoint 缺陷

`internal/store/host.go:205-298`：

1. `beginImmediate(ctx, s.db)`（`:212`），返回 `conn`。
2. 事务内读 `sources.status,base_url`（`:220`），拒绝 archived（`:226-228`）。
3. `origin == curBase` 直接返回（`:229-231`）——按 `sources.base_url` 判断，不按 Endpoint 集合判断。
4. `SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 ORDER BY id`（`:233`）——读取所有 enabled 旧 Endpoint；无“多于 1 个返回错误”的检查。
5. 新建一个 Endpoint（`:255-258`），`preferred=1`。
6. 对每个旧 ID 执行 `INSERT INTO source_realm_policy ... SELECT ... WHERE endpoint_id=?`（`:266-272`），目标都是同一个 `newID`。
7. 退役旧 ID：`enabled=0, preferred=0, gen=gen+1, origin=origin||'#retired-'||gen`（`:273-276`）。
8. 更新 `sources.base_url`（`:286`），写事件（`:289`），`COMMIT`（`:292`），清缓存（`:296`）。

缺陷：

- 多 Endpoint Node：`oldIDs` 有 N 个，但只新建 1 个 Endpoint，旧 N 个全部退役，集合被压缩为 1 个（`:232-277`）。任务书 `:723`、`:739` 要求对活跃 Endpoint 多于 1 的 Node 返回错误，不得静默压缩。
- 同 Host 冲突：第一个旧 ID 的策略行插入 `newID` 后，第二个旧 ID 若对同一 Host 也有行，再次插入同一 `(newID, host)`，触发 `PRIMARY KEY(endpoint_id, host)` 冲突（`internal/store/schema/canonical.sql:89-96`），整笔 `Return` 错误并由 `defer rollbackConn` 回滚（`host.go:217`）。
- 旧 PATCH 仍可达：`internal/api/api.go:990-991` 比较 `newBase != cur.BaseURL` 后调用 `s.eng.ChangeEndpoint()`；`internal/runner/manage.go:93-99` 调 `e.st.ReplaceEndpoint(id, baseURL)`。因此旧 PATCH 改址仍会触发上述压缩/冲突（任务书 `:726-739` 要求关闭）。
- `ReplaceEndpoint()` 内没有 FakeIP literal 门禁（任务书 `:739`）；本次未展开 FakeIP 审计，但在该函数体可见范围内没有 `198.18.0.0/15`/`fc00::/18` 检查。

## 9. `MergeNodes()` 的事务与 Realm 复制

`internal/store/merge.go:197-208` 使用 `beginImmediate()` + `*sql.Conn`；`:292` 在同一 conn 上 `COMMIT`。

Realm 相关：

- `mergeReadEndpoints()` 只读 `enabled=1` Endpoint（`:357-359`），不读退役行。
- 新 Endpoint `preferred=0`（`:404-407`），保留目标 preferred。
- 复制来源 Realm 到新 ID（`:415-420`）。
- `keepCount` 用 `SELECT count(*) FROM source_endpoints WHERE node_id=?`（`:384-386`），含 tombstone；任务书 `:759` 要求排除。
- 冲突检测 `readHostVerdicts()` 在 `:87-102` 按 Host/Endpoint 读取 Realm；本次未展开其覆盖缺陷（见 P2-01），但事务边界本身正确。

判定：事务形态符合；配额与冲突检测不符合。P2-01/P2-05。

## 10. `AddSourceHost()` / `RemoveSourceHost()` 的 Realm 顺序

### 10.1 `AddSourceHost()`

`internal/store/hostcaps.go:417` `beginImmediate()`；`conn` 全程使用。

顺序：

1. 读 `sources.status,base_url`（`:431`），拒绝 archived（`:437`）。
2. `sourcePlainOrigin(baseURL)` + `normalizePolicyRealms`（`:440-442`）——HTTP 例外仍取 Node 级 baseURL。
3. `INSERT/UPDATE source_host_caps ... enabled=1`（`:445-448`）。
4. `INSERT ... SELECT id ... FROM source_endpoints WHERE node_id=?` 写全部 Endpoint Realm（`:451-457`），无 enabled/退役过滤。
5. caps `effective_status=Unknown, registry_path_mode=''`（`:462-464`）。
6. 删 health scope（`:467-470`），重置 recovery（`:471-475`），删 docker/ghcr health（`:476-484`）。
7. Host 事件（`:493`），COMMIT（`:496`）。

问题：

- caps 在 Realm 之前，符合“caps → Realm”方向；但 Realm fan-out 到全部 Endpoint（含退役行），不是目标行。
- `enabled=1` 会复活 disabled Host（`:445-448`）。
- HTTP 例外取 Node 级 baseURL（`:440`），不是目标 Endpoint。
- 事务形态正确，但业务范围错误。

### 10.2 `RemoveSourceHost()`

`internal/store/hostcaps.go:510` `beginImmediate()`；`:538-561` 删除 caps、docker/ghcr health、Realm、health scope、recovery；`:563` 写 Host 事件；`:566` COMMIT。

方向正确：Host 关系删除时按 Node×Host 清理 Realm 和健康/恢复。该路径不是 Endpoint 级 Realm CRUD，不能替代 §3.8。

## 11. 16 配额与 tombstone

任务书 `:659-663`：每个 Node 最多 16 条未退役 Endpoint；tombstone 不占名额；不得用 `count(*) FROM source_endpoints WHERE node_id=?` 统计全部历史。

代码：

- `AddEndpoint()`：`SELECT count(*) FROM source_endpoints WHERE node_id=?`（`internal/store/endpoints.go:184`）→ 含 tombstone。
- `AddSource()` 附加 Endpoint：同样 `count(*)`（`internal/store/store.go:612`）→ 含 tombstone。
- `MergeNodes()` `keepCount`：`count(*)`（`internal/store/merge.go:386`）→ 含 tombstone。
- `ReplaceEndpoint()`：不查配额，直接新建/退役（`internal/store/host.go:232-258`）。

判定：`CONFIRMED` 全部使用 `count(*)`，与任务书矛盾。P1-05/P2-05。

## 12. 普通事务与 `BEGIN IMMEDIATE` 的行为差异

静态事实：

- `beginImmediate()` 在事务开始前执行 `BEGIN IMMEDIATE`（`internal/store/hostcaps.go:162`）。
- 普通 `s.db.Begin()` 没有执行该语句；`database/sql` 的 `Begin` 对 SQLite 驱动是默认 deferred 事务。
- 因此普通路径在第一次写之前只持有读锁/无写锁；并发写者可能在升级锁时遇到 `SQLITE_BUSY`，而不是在 `Begin` 时排队。
- `busy_timeout(5000)` 只影响等待时长（`internal/store/store.go:219`），不改变事务原语。

任务书要求：

- `:625` 明确执行 `BEGIN IMMEDIATE`；
- `:643` 禁止普通 `db.Begin()`；
- `:646` 不得依赖 `MaxOpenConns(1)`；
- `:651` `MaxOpenConns(1)` 只能作为连接池配置；
- `:653` `BEGIN IMMEDIATE` 失败或锁冲突必须返回失败，不得降级。

结论：`CONFIRMED` 普通路径未使用 `BEGIN IMMEDIATE`；是否在实际并发下产生 `SQLITE_BUSY` 未做运行时验证（`UNVERIFIED`），但事务原语不合规本身已构成 `CONTRADICTION`。

## 13. §6.5 事务相关必答项

| 任务书行 | 问题 | 结论 | 证据 |
|---|---|---|---|
| `:1957` | 是否存在绕过 API 的 Store 写入 | `CONFIRMED`：存在；`SetRealmPolicy()`/`DeleteRealmPolicy()` 由 handler 调，但 Store 方法本身是公开的；`AddSourceHost()`/`RemoveSourceHost()` 等也由 Store 直接写 Realm | `internal/store/policy.go:235`、`:716`；`internal/store/hostcaps.go:411`、`:504` |
| `:1959` | 是否存在事务外校验 | `CONFIRMED`：handler 的 `GetSource()`/`GetSourceHost()` 在事务外（`internal/api/policy.go:60-67`）；Store 只重验 Node/cap，不重验 Endpoint | `internal/api/policy.go:59-67`；`internal/store/policy.go:247-268` |
| `:1960` | 是否存在普通 `db.Begin()` | `CONFIRMED`：`SetRealmPolicy()`、`DeleteRealmPolicy()`、`AddSource()`、`AddEndpoint()`、`SetRepoHost()` 等 | `internal/store/policy.go:240`、`:721`；`internal/store/store.go:539`；`internal/store/endpoints.go:169`；`internal/store/host.go:376` |
| `:1961` | 是否将 `MaxOpenConns(1)` 当成事务保证 | 配置存在；代码注释只写“单写者最稳”，未声明隔离证明；但普通 `Begin` 路径事实上只靠池串行化，不能替代 `BEGIN IMMEDIATE` | `internal/store/store.go:219-223`；任务书 `:646`、`:651` |
| `:1962` | 退役行是否参与 16 上限 | `CONFIRMED`：是；三处 `count(*)` 均含 tombstone | `internal/store/endpoints.go:184`；`internal/store/store.go:612`；`internal/store/merge.go:386` |
| `:1964` | 多 Endpoint Node 经旧 PATCH 是否被压缩 | `CONFIRMED`：是；`ReplaceEndpoint()` 新建 1 个、退役全部旧 enabled | `internal/store/host.go:232-277`；`internal/api/api.go:990-991`；`internal/runner/manage.go:93-99` |
| `:1965` | `ReplaceEndpoint()` 复制多个旧 Endpoint 同 Host Realm 是否触发主键冲突 | `CONFIRMED`：会；同一 `newID` 逐旧 ID 插入，PK `(endpoint_id,host)` | `internal/store/host.go:266-272`；`internal/store/schema/canonical.sql:89-96` |
| `:1967` | 零 Endpoint Node 的第一个 Endpoint 创建时 Realm 初始化是否被错误标记为成功 | `CONFIRMED`：是；`AddEndpoint()` 的 `INSERT ... SELECT` 写 0 行仍 `Commit` 返回 ID | `internal/store/endpoints.go:211-224` |
| `:1927` | AddSource 初始 Endpoint/Host/Realm 是否汇入统一 helper 和 `BEGIN IMMEDIATE` | `CONTRADICTION`：普通 `db.Begin()`，Realm 在 caps 前，Host 集合硬编码 | `internal/store/store.go:539`、`:645-688` |
| `:1928` | `policySeedForSource()` 是否仍被新路径独立调用 | `CONFIRMED`：`AddSource()` 直接调用 | `internal/store/store.go:650`；`internal/store/policy.go:375-412` |
| `:1933` | AddSource 是否在同一事务写 recovery 与 events | `CONFIRMED`：是 | `internal/store/store.go:565-575`、`:656-658`、`:690` |
| `:1934` | `CreateInitialEndpoint=false` 且 BaseURL 非法时是否仍允许零 Endpoint Node | `CONFIRMED`：是；只跳过初始 Endpoint，后续 Realm 0 行仍提交 | `internal/store/store.go:584-600`、`:645-658`、`:690` |
| `:1963` | 地址互换是否会触发 UNIQUE 冲突 | `UNVERIFIED`：本次未构造；`ReplaceEndpoint()` 的新建/退役顺序不涉及原地 origin 互换，但旧 `Store.ChangeEndpoint()` 路径未展开 | `internal/store/host.go:205-298` |
| `:1966` | 零 enabled Endpoint 的 Node 是否仍会通过 `base_url` 进入候选 | `UNVERIFIED`：不属于本次 Realm 事务取证；需另查 `sources.go`/`endpointOriginExpr` | — |

## 14. 发现清单

本文件不新增独立编号；以下为跨文件汇总时使用的既有编号及本文件证据。

### P0

#### G0-REALM-P0-01 旧 Node 级写入口仍生产可达，fan-out 覆盖独立策略并复活 disabled Host

- 本文件证据：`SetRealmPolicy()` 普通事务（`internal/store/policy.go:240`），Node 下全部 Endpoint fan-out（`:269`、`:308-345`），caps `enabled=1`（`:275-277`），API 仍调用（`internal/api/policy.go:91`），UI 仍调用（`internal/api/web/settings.html:530-533`、`:544`）。
- 任务书：`:406-408`、`:766`、`:809`、`:848`、`:892-894`。
- 判定：`CONTRADICTION`；P0。

### P1

#### G0-REALM-P1-03 `SetRealmPolicy()` 普通事务、HTTP 例外取 Node 级 baseURL、提交后不失效在途票据

- 证据：`internal/store/policy.go:240`、`:247-256`、`:269-300`；`internal/api/policy.go:95`；`internal/runner/runner.go:126-145`。
- 任务书：`:643`、`:818-824`、`:871-887`、`:854`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-05 `AddEndpoint()` 普通事务、继承来源任意、零 Endpoint 首建无策略仍成功、配额含 tombstone

- 证据：`internal/store/endpoints.go:169`、`:183-188`、`:211-224`。
- 任务书：`:412-415`、`:456-467`、`:601-603`、`:659-670`、`:1967`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-06 `AddSource()` 普通事务、Realm 先于 caps、Host 集合硬编码

- 证据：`internal/store/store.go:539`、`:565-575`、`:645-688`、`:690`。
- 任务书：`:575`、`:442-454`、`:602`、`:1927`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-07 `ReplaceEndpoint()` 多 Endpoint 压缩 + 同 Host PK 冲突，旧 PATCH 仍可达

- 证据：`internal/store/host.go:232-277`；`internal/store/schema/canonical.sql:89-96`；`internal/api/api.go:990-991`；`internal/runner/manage.go:93-99`。
- 任务书：`:723-724`、`:726-739`、`:1964-1965`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-04 `DeleteRealmPolicy()` 普通事务、Node×Host 全删、缺 caps/health/recovery

- 证据：`internal/store/policy.go:721-741`。
- 任务书：`:858`、`:1938`。
- 判定：`CONTRADICTION`；P1。

### P2

#### G0-REALM-P2-04 `SetRepoHost()` 经 `withSourceLive()` 普通事务删除 Realm

- 证据：`internal/store/host.go:79-110`、`:375-397`。
- 任务书：`:548-571`、`:1960`。
- 判定：`CONTRADICTION`；P2。

#### G0-REALM-P2-05 无统一 tombstone/active 谓词，配额与 Realm 读取各自为政

- 证据：`internal/store/endpoints.go:184`；`internal/store/store.go:612`；`internal/store/merge.go:386`；`internal/store/policy.go:308`；`internal/store/schema/canonical.sql:66-85`。
- 任务书：`:659-663`、`:956`。
- 判定：`CONTRADICTION`；P2。

## 15. 未决/未验证

- `UNVERIFIED`：普通 `db.Begin()` 在 `MaxOpenConns(1)` 下是否实际产生跨请求锁冲突；未做并发测试，只按任务书 `:643`、`:646`、`:651` 判定事务原语不合规。
- `UNVERIFIED`：`ReplaceEndpoint()` 在旧 PATCH 下是否实际触发 PK 冲突；静态 SQL/PK 已确定会冲突，未运行 HTTP 请求复现。
- `UNVERIFIED`：`AddSource()` 的硬编码 Host 集合是否在旧数据中与 `source_host_caps` 完全一致；未做数据迁移/旧库对照。
- `UNVERIFIED`：`SetRealmPolicy()` 的 `enabled=1` 是否在实际调度中立即复活 disabled Host；SQL 明确写 1，未做运行时调度验证。
