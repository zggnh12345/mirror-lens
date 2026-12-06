# EP-TX 独立顾问 A 决策报告

- 基线 HEAD：`96753a43601f30251e076709de4054a60cb05041`（工作树 `/opt/data/cache/scratch/3.5.27-impl`）
- 依据：R0.28 任务书 `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md` §3.3（:563-676）、§3.9（:718-722）、§2.4（:264、:416）；G0 取证 `docs/evidence/3.5.28/endpoint-entry-inventory.md:43-47`、`endpoint-transaction-audit.md:2`、`g2/g1-postreview/REVIEW-G1-C.md:52-56`
- 立场：**三项缺口均成立，建议按“同一 `BEGIN IMMEDIATE` 连接 + 准入 + 顺序”一次性最小修补 AddSource**；不接受“MaxOpenConns(1) 已等价”“API 层 probe.CheckURL 已挡 FakeIP”“当前 caps 集合恰好等于 policyHosts 所以无影响”三种反驳。

## 1. 根因（file:line）

1. **普通 Begin，非统一 IMMEDIATE 连接边界**：`internal/store/store.go:539` `tx, err := s.db.Begin()`，`:543` `defer tx.Rollback()`，`:690` `tx.Commit()`。违反 §3.3 `:571`“共用同一 `BEGIN IMMEDIATE` 和 `...Conn` 辅助函数”、`:648-649`、禁止项 `:666`；`internal/store/hostcaps.go:157-167` 已有 `beginImmediate()` 却未复用。`MaxOpenConns(1)`（`store.go:223`）按 `:669`、`:674` 不得作为隔离证明。
2. **初始/附加 Endpoint 未走统一准入**：`internal/store/store.go:584` 与 `:607` 只调用 `NormalizeEndpoint`，`:594-597`、`:629-632` 直接 INSERT；`CheckEndpointAdmission()` 定义在 `internal/store/endpoints.go:168-182`，全仓仅在 `endpoints.go:198`（`AddEndpoint`）和 `endpoint_batch.go:152`（`BatchUpdateEndpoints`）调用。违反 §3.9 `:718-722`（Normalize 不是安全准入，Store 写入边界必须二次检查）。API 入口 `internal/api/api.go:684-689` 的 `probe.CheckURL` 只能算缓解，不能替代 Store 边界（REVIEW-G1-C `:54-56`）。
3. **Realm 先于 host caps，且 Host 集合硬编码**：`internal/store/store.go:645-655` 先 `policyHosts := map[string]bool{"docker.io":true,"ghcr.io":true}` 加 `x.RepoHost`，调 `policySeedForSource()` + `setRealmPolicyTx()`；`:661-688` 才 upsert `source_host_caps`。§3.3 `:598` 固定顺序为 `sources → 初始 Endpoint → caps → 读 caps.host → 逐 Host 解析种子 → 逐 Endpoint 写 Realm → 最终校验 → COMMIT`；`:656` 要求 Host 集合在事务内从 caps 读取。当前函数完全不读 caps，`:645-648` 是独立语义分支，违反 `:500`（不得保留 `policySeedForSource()` 独立分支）与 EP-006。

附带事实：`TestAddSourceAdditionalEndpointRollback`（`internal/store/add_source_endpoints_test.go:9-31`）只断言 `ListSources` 数量，未覆盖 §3.3 `:606` 要求的六表回滚。

## 2. 最小修复方案

1. `internal/store/store.go:539` 用 `beginImmediate(ctx, s.db)` 替换 `s.db.Begin()`：同一 `*sql.Conn` 贯穿到 `:690` 的 `COMMIT`；`defer conn.Close()` + `committed` 标志 + `rollbackConn(ctx, conn)`（模式参照 `hostcaps.go:411-427`）。`:544-688` 的所有 `tx.Exec/tx.QueryRow` 改为 `ExecContext/QueryRowContext(ctx, ...)`；锁冲突/Begin 失败直接返回，禁止降级（§3.3 `:676`）。`INSERT OR IGNORE` 的 `RowsAffected()==0 → ErrExists`（`:552-558`）与 `:693-695` 提交后缓存失效保持原样。
2. `internal/store/store.go:584`、`:607` 在 `NormalizeEndpoint` 成功后立刻 `if err := CheckEndpointAdmission(eo); err != nil { return 0, err }`，与 `endpoints.go:198-200` 同语义（返回 `ErrEndpointInvalid`）。零 Endpoint 兼容分支（`:585-589`，`ne != nil && !CreateInitialEndpoint`）保持不变，不得借机新增 EP-009 禁止的强制校验。
3. `internal/store/store.go:659-688` 的 caps 块**整体前移**到 `:637` Realm 块之前；把 `:645-648` 的硬编码 `policyHosts` 换成同连接读取 `source_host_caps.host`（复用 `internal/store/hubcommit.go:261` `readHostsConn`，或 `SELECT DISTINCT host ... WHERE source_id=?`；必须含 disabled Host，EP-006）。每个 Host 只调一次 `policySeedForSource(x.BaseURL, host, true)`（`:650`），再由 `setRealmPolicyConn` 对每个 enabled 未退役 Endpoint 写一行 `(endpoint_id, host)`；`recordPolicyChangeConn`（`internal/store/policy.go:374`）仍在 Realm 写入之后、COMMIT 之前。新增最终校验：有 Endpoint 时每个 caps Host 都有 Realm 行，零 Endpoint 记为 `skipped_no_endpoint`（EP-009 :625）。
4. 辅助改动（不改行为）：给 `internal/store/policy.go:319` `setRealmPolicyTx`、`:366` `recordPolicyChangeTx`、`internal/store/hostcaps.go:123` `upsertHostCapsTx` 增加接受 `ExecContext/QueryContext/QueryRowContext` 的 `*sql.Conn` 版（或改为二者共用的小接口，参照 `internal/store/credwrite.go:18-22` `credExec`），使 AddSource 无需自开事务；优先新增 `...Conn` 包装以缩小对 `SetRealmPolicy`/`AddSourceHost` 等现有调用方的影响面。

## 3. 涉及文件

- 必改：`internal/store/store.go`（事务、准入、顺序）、`internal/store/endpoints.go`（仅复用既有 `CheckEndpointAdmission`，无需改定义）
- 支撑：`internal/store/policy.go`、`internal/store/hostcaps.go`、`internal/store/hubcommit.go`（Conn 版 helper）
- 测试：`internal/store/add_source_endpoints_test.go`（扩写）、可复用 `internal/store/ep_p1_test.go:28-38` 的 FakeIP 断言模式

## 4. 测试建议（具名）

在 `internal/store/add_source_endpoints_test.go` 增加：
- `TestAddSourceRejectsFakeIPInitialEndpoint`：`http://198.18.0.4/`、`https://[fc00::1]/`、`http://[::ffff:198.18.0.4]/` 配 `CreateInitialEndpoint=true`，断言 `errors.Is(err, store.ErrEndpointInvalid)` 且六表无残留。
- `TestAddSourceRejectsFakeIPAdditionalEndpoint`：合法初始 + FakeIP 附加，断言拒绝且六表回滚（补齐现有测试只看 `ListSources` 的缺口）。
- `TestAddSourceRealmHostsFromCaps`：多 Host（docker.io + ghcr.io + 自定义 `RepoHost`）与多 Endpoint，断言 Realm 行集合 == caps Host 集合 × enabled 未退役 Endpoint，且每个 Host 只有一份种子解析结果。
- `TestAddSourceUsesBeginImmediate`：测试钩子记录首个语句为 `BEGIN IMMEDIATE`，或用第二连接持写锁时断言 AddSource 明确失败且无行；证明不降级（§3.3 `:648`、`:676`）。
- `TestAddSourceRollsBackAllSixTables`：在 caps/Realm 写入点注入失败，断言 `sources`、`source_endpoints`、`source_host_caps`、`source_realm_policy`、`registry_host_recovery`、`source_events` 全空（§3.3 `:606`）。

## 5. 风险与边界

- **并发语义变化**：`BEGIN IMMEDIATE` 在首个写之前就取写锁，并发建源/批量编辑可能新增 `database is locked`；必须按 §3.3 `:676` 失败关闭，不得重试/降级；需回归并发建源与批量 Endpoint 用例。
- **准入行为变化**：直接 Store 调用方若用 FakeIP 字面量作 BaseURL 将被拒绝；R0.28 `:722` 规定例外必须另立 DEC 并由所有者批准，不得用 `AllowPrivate` 覆盖。UI 路径已被 `probe.CheckURL`/safehttp 拦截，预期无 UI 回归。
- **顺序变更的语义风险**：`readHostsConn` 会读到 disabled caps 行，符合 EP-006，但须断言不会给不在 caps 中的 Host 建策略、也不漏 `ghcr.io`/自定义 Host；`registry_host_recovery`、`policy_gen`、`recordPolicyChange` 副作用不得因前移丢失。
- **helper 抽象风险**：把 `*sql.Tx` helper 改接口会波及多个调用方；采用新增 `...Conn` 包装较稳，但“所有入口共用同一 helper”只能算部分闭合，需在裁定中如实记录。
- **不在本次最小修补内**：§2.4 `:264`、`:416` 要求的“AddSource 初始 Endpoint INSERT 也复用 `AddEndpoint`/批量共享 helper”仍未闭合；不得用本补丁宣布 EP-003/EP-P1-05 全量通过。

## 6. 未执行/未授权

只读审查；未运行 `go test`/`go build`/`go vet`/`-race`，未改项目代码、未提交、未接触生产。建议在实施分支执行 `go test ./internal/store -run 'TestAddSource|TestEP_P1_01' -count=1 && go build ./... && go vet ./... && go test -race ./internal/store`。
