# EP-TX 独立顾问 B 报告（只读）

- 基线 HEAD：`96753a43601f30251e076709de4054a60cb05041`（实测 `git rev-parse HEAD`）
- 工作树：`/opt/data/cache/scratch/3.5.27-impl`，`git status --short` 为空
- 独立性：未读顾问 A 的报告；只读项目文件；仅写本报告；未改项目、未提交
- 契约依据：`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md` §3.1、§3.3、§3.5
- 触发来源：`docs/evidence/3.5.28/g2/g1-postreview/REVIEW-G1-C.md:51-56`

## 裁定意见：三个缺口在 HEAD 均真实存在，建议按下列最小修复执行（RECOMMENDED）

不需要改 schema、不需要改 API 契约、不需要改冻结文档；改动集中在 `AddSource` 一个函数及一个辅助函数。

---

## 1. AddSource 仍用普通 `db.Begin()`

- 契约：R0.28 §3.3:573 把 `AddSource()` 登记为 7 个正式写入入口第 1 项；§3.3:571 要求共用 `BEGIN IMMEDIATE` 与同一 `*sql.Conn` 的 `...Conn` 辅助函数；§3.3:666 明令禁止用普通 `db.Begin()` 代替。
- 根因：`internal/store/store.go:539-543` `tx, err := s.db.Begin()` + `defer tx.Rollback()`；提交在 `store.go:690` `tx.Commit()`。整个函数体（`:539-696`）都跑在普通事务上，未走 `beginImmediate()`（`internal/store/hostcaps.go:157`）。
- 最小修复：
  1. `store.go:539` 改为 `ctx := context.Background(); conn, err := beginImmediate(ctx, s.db)`，随后 `defer conn.Close()` 与 `defer rollbackConn(ctx, conn)`（`hostcaps.go:163`）；`:690` 改为 `conn.ExecContext(ctx, "COMMIT")`。
  2. 函数体内 `tx.Exec`→`conn.ExecContext(ctx, …)`，`tx.QueryRow`→`conn.QueryRowContext(ctx, …)`；全部读写落在同一连接。
  3. 已有 Conn 版辅助可直接复用：`recordPolicyChangeConn`（`internal/store/policy.go:377`）、`upsertHostCapsConn`（`internal/store/store.go:790`）。唯一缺的是 Realm 写入助手（见第 3 项）。
- 注意：`Open()` 在 `store.go:223` 设 `MaxOpenConns(1)`，但 §3.3:669/674 明确它不能作为隔离证明，不能用它代替 `BEGIN IMMEDIATE`；DB 已带 `busy_timeout(5000)`（`store.go:219`），无需改 DSN。

## 2. 初始/附加 Endpoint 未调用 `CheckEndpointAdmission`

- 契约：R0.28 §3.5:697-720 规定 FakeIP4 `198.18.0.0/15`、FakeIP6 `fc00::/18`（先 `Unmap()`）在所有 Endpoint 写入入口 fail-closed，并点名“新建 Source 初始 Endpoint”；§3.3:585 要求迁移入口也遵守；§3.5:717 明确 `NormalizeEndpoint()` 只是结构规范化，不是安全准入。
- 根因：
  - `internal/store/store.go:584` 初始 Endpoint 只调 `NormalizeEndpoint(x.BaseURL)`，`:594` 直接 INSERT；
  - `internal/store/store.go:607` 附加 Endpoint 只调 `NormalizeEndpoint(raw)`，`:629` 直接 INSERT；
  - 统一门禁 `CheckEndpointAdmission` 定义在 `internal/store/endpoints.go:168-182`，全仓仅 `AddEndpoint`（`endpoints.go:198`）与 `BatchUpdateEndpoints`（`internal/store/endpoint_batch.go:152`）调用。
- 最小修复：
  1. 在 `store.go:584` 的 `ne == nil` 分支内、INSERT 前加 `if err := CheckEndpointAdmission(eo); err != nil { return 0, err }`；
  2. 在 `store.go:607` 的 `ne == nil` 之后、INSERT 前加同样检查（变量 `eo`）。
  3. 不改非法 BaseURL + `CreateInitialEndpoint=false` 的零 Endpoint 兼容分支（R0.28 §3.3:608-615 / EP-009），该分支不写 Endpoint 行，不应触发准入。
  4. 错误沿用 `ErrEndpointInvalid`（`endpoints.go:171/179`），与既有测试 `internal/store/ep_p1_test.go:23` 的 `errors.Is` 断言一致。
- 说明：HTTP 建源入口 `internal/api/api.go:684-689` 经 `probe.CheckURL()`/`safehttp` 已能挡 FakeIP，但 §3.5:717 要求 Store 边界再执行，API 层防护不能替代。

## 3. Realm 策略先于 host caps 写入，且 Host 集合来源错误

- 契约：R0.28 §3.3:598 规定 AddSource 同一事务固定顺序：`sources` → 初始 Endpoint → `source_host_caps` → 读 `source_host_caps.host` → 解析策略种子 → 写 Realm 行 → 最终校验 → COMMIT，“不得先于 Host 能力行初始化 Realm”；§3.1:463-477 规定新 Endpoint 的 Realm Host 集合唯一来源为 `SELECT host FROM source_host_caps WHERE source_id = ? ORDER BY host`，且包含 `enabled=0` 的行；§3.3:642-644 要求“一次计算、逐 Endpoint 写行”。
- 根因：
  - `internal/store/store.go:645-655` 先由硬编码 `policyHosts := map[string]bool{"docker.io": true, "ghcr.io": true} + x.RepoHost` 调 `policySeedForSource` 与 `setRealmPolicyTx` 写 Realm；
  - `internal/store/store.go:659-688` 才用 `upsertHostCapsTx` 写 `source_host_caps`；
  - `recordPolicyChangeTx` 位于二者之间（`store.go:656`）。
  - 因此顺序与 §3.3:598 相反，Host 集合也不是从 `source_host_caps` 读取（§3.1:465）。
- 最小修复：
  1. 把 `store.go:659-688` 的 caps 写入整体上移到 Realm 块之前；迁移到 Conn 版时用 `upsertHostCapsConn(ctx, conn, …)`。
  2. 把硬编码 `policyHosts` 替换为同事务内 `conn.QueryRowContext` 查询 `SELECT host FROM source_host_caps WHERE source_id=? AND host<>'' ORDER BY host`（不加 `enabled` 过滤，符合 §3.1:473），逐 Host 先算一次 `policySeedForSource(x.BaseURL, h, true)`，再调新增的 `setRealmPolicyConn` 写行。
  3. `setRealmPolicyConn(ctx, conn, sourceID, host, primary, extra, bump)`：在 `internal/store/policy.go:319` 的 `setRealmPolicyTx` 旁新增 Conn 版，SQL 与循环逐 Endpoint 写行逻辑保持一致；`bump=false`（`policy_gen=1`），`setRealmPolicyTx` 的其它调用点（`host.go:154`、`policy.go:281`）不动。
  4. `recordPolicyChangeTx` → `recordPolicyChangeConn`，放在 Realm 写行之后、COMMIT 之前；`registry_host_recovery` 初始行（`store.go:560-575`）保持原位，符合 §3.3:602 的“保留基线副作用”。
- 兼容性说明：AddSource 新建的 caps 行目前均为 `enabled=1`（`store.go:675/685` 传 1），所以改为从 DB 读取后 Host 集合与现行为一致；改动是契约对齐与防未来漂移，不改变现有种子值。EP-006 的 BaseURL Realm 语义（`policySeedForSource(..., allowUnknown=true)`）保持。

---

## 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/store/store.go` | AddSource（`:479-697`）：普通 Begin→`beginImmediate`+Conn 助手（`:539-543,690`）；初始/附加 Endpoint 加 `CheckEndpointAdmission`（`:584,607`）；caps 块（`:659-688`）前移到 Realm 块（`:645-655`）之前；Realm Host 集合改为同事务查 `source_host_caps` |
| `internal/store/policy.go` | 新增 `setRealmPolicyConn`（邻近 `:319`），SQL 与 `setRealmPolicyTx` 等价；复用已有 `recordPolicyChangeConn`（`:377`） |
| `internal/store/add_source_endpoints_test.go` | 扩展/新增回滚与准入测试 |
| `internal/store/ep_p1_test.go` | 新增 AddSource FakeIP 准入测试（与 `TestEP_P1_01_*` 同风格） |

无需改：`internal/store/endpoints.go`（`CheckEndpointAdmission` 已存在）、`internal/store/endpoint_batch.go`（已调用门禁）、schema、API、任务书。

## 测试建议

1. `TestAddSourceUsesBeginImmediate`（白盒，静态源码守卫，仿 `internal/store/commit_paths_test.go:12-54`）：扫描 `AddSource` 函数体，断言包含 `beginImmediate(` 且不含 `s.db.Begin()`。原因：`Open()` 设 `MaxOpenConns(1)`（`store.go:223`），用第二连接持锁做行为测试会自锁；静态守卫是可靠且便宜的证据。
2. `TestAddSourceRejectsFakeIPLiteral`：表驱动 `http://198.18.0.1:8080`、`http://[fc00::1]:8080`、`http://[fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff]:8080`、`http://[::ffff:198.18.0.1]:8080`；分别覆盖初始 Endpoint（`CreateInitialEndpoint=true`）与 `AdditionalEndpoints`；断言 `errors.Is(err, store.ErrEndpointInvalid)` 且 `sources`/`source_endpoints` 无残留；再加一条合法域名成功用例。
3. `TestAddSourceZeroEndpointCompatPreserved`：非法 BaseURL + `CreateInitialEndpoint=false` 仍成功建 Node 且 Endpoint 数为 0（R0.28 §3.3:608-615 / EP-009）。
4. `TestAddSourceRealmAfterHostCaps`：在 `source_realm_policy` 上建 `BEFORE INSERT` 触发器，若同事务 `source_host_caps` 尚无该 `host` 行则 `RAISE(ABORT)`；断言 AddSource 成功，且 Realm 行 host 集合与 `SELECT host FROM source_host_caps WHERE source_id=?` 完全一致（含 docker.io/ghcr.io/自定义 RepoHost）。
5. `TestAddSourceRollbackSixTables`（扩展 `TestAddSourceAdditionalEndpointRollback`，落实 R0.28 §3.3:606）：注入 Realm 写失败，断言 `sources`、`source_endpoints`、`source_host_caps`、`source_realm_policy`、`registry_host_recovery`、`source_events` 六表均无该 Node 的残留行。
6. 回归门禁：`go test ./internal/store/... -count=1`、`go test -race ./internal/store/... -count=1`、`go vet ./...`、`go test ./... -count=1`（按既有验收口径 `TMPDIR=/tmp`）。

## 风险与残余

- 事务模型迁移需把 AddSource 内每个 `tx.Exec/QueryRow` 改为 Conn 版，遗漏会编译失败（低风险）；真正风险是漏掉基线副作用（`registry_host_recovery`、`source_events`、caps），用测试 5 兜底。
- `setRealmPolicyConn` 与 `setRealmPolicyTx` 存在 SQL 重复，未来可能漂移；缓解：两段 SQL 保持逐字一致并加“必须与 Tx 版同步”注释，或后续抽公共接口（本次不做）。
- 新增 FakeIP 准入会让“直接调 Store API 建 FakeIP 字面量源”的调用方从成功变失败——这正是 §3.5 的 fail-closed 意图；HTTP 路径已被 `safehttp` 拦截（`api.go:684-689`、`probe.go:116-118`、`safehttp.go:59-69`），预计无生产回归。
- Host 集合改为读 `source_host_caps` 后，`enabled=0` 的 Host 也会初始化 Realm（§3.1:473）；当前 AddSource 只建 enabled=1 行，故无行为变化，但需在评审中明确这是契约要求而非新增授权。
- `BEGIN IMMEDIATE` 会把并发 AddSource 串行化；DB 已有 `busy_timeout(5000)`，但高并发下可能出现锁等待/超时，属预期语义，不得降级为普通事务（§3.3:676）。
- **残余（不在本次最小修复内）**：R0.28 §3.1:499-500 要求 `AddSource()`、`AddEndpoint()`、`BatchUpdateEndpoints()` 共用同一个 Realm 初始化 helper、弃用 `policySeedForSource()` 独立分支；本次只做顺序与来源对齐，helper 统一应另立决策，不能借 EP-TX 扩大授权范围。同理 §3.3:606 的六表回滚测试若现存测试未覆盖，需在本次补齐。

## 结论

建议主控裁定为“缺口成立，按最小修复执行”：三项分别对应 `store.go:539`、`store.go:584/607`、`store.go:645-655 ↔ 659-688`，改动限于 `internal/store/store.go` + `internal/store/policy.go` 及测试；完成后须由独立复核按上述测试 1-6 验证，不得由实施方自签 PASS。
