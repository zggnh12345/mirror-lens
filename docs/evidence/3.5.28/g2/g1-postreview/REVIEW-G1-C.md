# REVIEW-G1-C 独立只读审查报告（G1 事后审查线 C）

- 审查范围：G0 findings → G2 门禁映射、当前实现缺口、G2 验收报告真实性
- 审查工作树：`/opt/data/cache/scratch/g1-postreview/line-c`
- 派发前快照：`/opt/data/cache/scratch/g1-postreview/SNAPSHOT-C.md`
- 约束遵守：只读项目文件；仅写本报告；未提交、未推送、未改决策状态、未自审关闭

## 0. 基线与身份实测（确认事实）

- 审查 HEAD 实测 `git rev-parse HEAD` = `d92f391fa98b5c85e8197cd69c74f6eb20a3c3ba`，与任务要求及快照第 6 行一致；`git status --short` 为空。
- 快照第 12–23 行登记的 12 份身份文件，逐份复算 `git hash-object` 与 `sha256sum`，blob 与 SHA-256 **全部一致**（含 g0find `5beb937c…`/`c4c3dea9…`、g2ledger `687a01d1…`/`d21a3631…`、g2accept `3f0b9d95…`/`237d93f8…`、g2lock `7c821c19…`/`7e057914…`）。
- `git diff --name-status c6f1fc1 HEAD` 仅 3 个文档：`G2-ACCEPTANCE.md`（新增）、`G2-BASELINE-LOCK.md`（新增）、`G2-LEDGER.md`（微调）；生产代码与测试代码与 `c6f1fc1` 完全相同。故本报告在 `d92f391` 上复跑门禁，等价于验收声明的代码快照（`G2-ACCEPTANCE.md:5`、`G2-BASELINE-LOCK.md:22-23`）。
- `git ls-remote origin refs/heads/feat/3.5.28-g2` 实测远端 HEAD = `d92f391…`；`G2-ACCEPTANCE.md:7`、`G2-BASELINE-LOCK.md:22` 关于 `47384a3` 曾推送的陈述是历史时点陈述，未被本次实测否定，也不构成 G2 PASS 证据。

## 1. 门禁独立复现（确认事实，非采信自报）

- 环境无系统 `go`；为独立复现，将官方 `go1.27.3.linux-amd64.tar.gz` 安装到工作树之外的 `/opt/data/cache/scratch/g1-c-go/`，`go version` = `go version go1.27.3 linux/amd64`。未修改项目文件。
- 在审查 HEAD、`TMPDIR=/tmp`、`GOTOOLCHAIN=local` 下实测：
  - `go vet ./...`：rc=0（日志 `/tmp/line-c-gates.log` 中 `VET_RC=0`）。
  - `go test ./... -count=1`：rc=0（`TEST_RC=0`；共 35 个包 `ok`，无 FAIL）。
  - `go test -race ./... -count=1`：rc=0（`RACE_RC=0`；共 35 个包 `ok`，无 FAIL）。
- 台账/验收声明的具名测试确实存在且随上述门禁通过：`TestEP_P0_01_*` 3 项（`internal/store/ep_p0_01_test.go:23,46,81`）、`TestCandidateBaseURLComesFromEnabledEndpointOnly`（`internal/store/endpoints_test.go:151`）、`TestEP_P0_02_*` 4 项（`internal/api/ep_p0_02_test.go:56,81,107,135`）、`TestPolicyAPISourceLevel`（`internal/api/policy_test.go:31`）、`TestREALM_P0_*` 4 项（`internal/store/ep_realm_p0_test.go:37,67,82,99`）、`TestGW01_*` 5 项（`internal/gateway/gw01_policy_target_test.go:43,60,72,80,94`）、`TestGW02_*` 2 项、`TestR01_*` 与 `TestR02_*`（`internal/gateway/g2_redirect_test.go:47,61,81,100`）。
- 环境差异已独立复现：在 `TMPDIR=/opt/data` 下 `go test ./internal/config -run '^TestMigrateModePreserved$' -count=1 -v` FAIL，输出 `migrate_test.go:464: 迁移后权限 = 700，期望 640`（测试定义 `internal/config/migrate_test.go:452,464`）。`G2-ACCEPTANCE.md:34,49` 明示验收使用 `TMPDIR=/tmp`，该项按其口径通过；但最终验收 TMPDIR 口径仍待所有者裁决（`g0-findings.md:102`）。此项不计为代码缺陷。
- 重要限定：门禁全绿是“测试通过”事实，**不是** finding 关闭事实。`G2-LEDGER.md:5` 规定 `CLOSED` 只能由独立复核确认，`G2-ACCEPTANCE.md:8` 亦明示没有任何 finding 被关闭为 `CLOSED`。本报告不采信自报全绿为独立复核结论。

## 2. G0 findings → G2 台账/验收逐项映射审计

### 2.1 计数基准

- G0 总计 `7 P0 / 49 P1 / 25 P2`（跨文件未去重）：`g0-findings.md:47-54,94`；分组明细 `g0-findings.md:58-82`、`G0-DISPOSITION.md:9-35`。
- 分组核对：P1 = Endpoint 10 + Realm 11 + Gateway/Trust/SNI/Outbound/Cancel 16 + Redirect/Token 6 + Resolver 6 = 49；P2 = 5 + 6 + 4 + 4 + 6 = 25。与 G0 自报一致。

### 2.2 P0：7/7 对应，但全部未关闭

- `G2-LEDGER.md:9-17` 的 P0 表逐项列出 `EP-P0-01`、`EP-P0-02`、`G0-REALM-P0-01`、`GW-01`、`GW-02`、`R-01`、`R-02`，含实施决策、改动文件、具名测试；7/7 状态均为 `FIXED_PENDING_REVIEW`（`G2-LEDGER.md:11-17`）。
- `G2-ACCEPTANCE.md:10-27` 的提交表也逐项列出 7 个 P0 ID 与对应提交（`G2-ACCEPTANCE.md:16-21`）。
- 结论：P0 **映射存在**，但 `G2-LEDGER.md:5` 要求独立复核才能 `CLOSED`，而 `G2-ACCEPTANCE.md:8` 明示无 finding 关闭；本次审查不关闭任何 P0。

### 2.3 P1 / P2：未逐项对应（确认事实）

- `G2-LEDGER.md:19-21` 只按取证线声明 49 项总数，`G2-LEDGER.md:23-31` 按批次列出部分 ID；`G2-LEDGER.md:35-37` 的 P2 段仅写“同上，随相关 P1 同批处理”，没有任何逐项清单。
- 严格按字面 ID 字符串统计：
  - P1 在 `G2-LEDGER.md` 出现 26/49，在 `G2-ACCEPTANCE.md` 出现 12/49。
  - P2 在两份文档均仅出现 `RESOLVER-P2-5` 1/25（`G2-LEDGER.md:31`、`G2-ACCEPTANCE.md:23`）。
- 即使把 `SN-01/02/03/04`、`TP-01/02/04`、`R-03/04/06/07/13`、`REALM-P1-05/06/10/11` 这类缩写展开，P1 最多覆盖 `G2-LEDGER.md` 40/49、`G2-ACCEPTANCE.md` 18/49；P2 仍为 1/25，其余统一写成“P2 其余项”（`G2-LEDGER.md:32,35-37`、`G2-ACCEPTANCE.md:43`）。
- 未被台账逐项列出的 P1 示例：`G0-REALM-P1-03/04/07/08`（`g0-findings.md:71`）、`GW-03`（`g0-findings.md:72`）、`TP-03`、`OB-02`、`G0-CANCEL-01`、`P1-4`（同页）。未被逐项列出的 P2 示例：`EP-P2-01～05`、`G0-REALM-P2-01～06`、`TP-05/06`、`SN-06`、`OB-03`、`R-08～R-11`、`P2-1～4/6`（`g0-findings.md:76-82`）。
- 这违反 `G0-DISPOSITION.md:37-41` 的追溯规则：每个 G2 修复须引用 finding ID、DEC ID、设计段落和测试名，且合并计数不得丢原始 finding ID。

## 3. 点名抽查：当前实现缺口（确认事实）

### 3.1 AddSource 事务与准入 — 缺口仍存在（P1）

- `internal/store/store.go:539` 仍用普通 `s.db.Begin()`（提交在 `:690`），不是 EP-003 要求的统一 `*sql.Conn` + `BEGIN IMMEDIATE`（`DECISION-REGISTER.md:25`；G0 原发现 `endpoint-entry-inventory.md:23,43` 与 `g0-findings.md:70`）。
- Store 的初始 Endpoint 写入 `internal/store/store.go:583-601` 与附加 Endpoint 写入 `:602-636` 均未调用 `CheckEndpointAdmission()`；该统一准入函数定义在 `internal/store/endpoints.go:168-182`，全仓仅在 `AddEndpoint`（`endpoints.go:198`）和 `BatchUpdateEndpoints`（`endpoint_batch.go:152`）调用。
- 缓解事实（不能替代 Store 边界）：HTTP 建源入口在 `internal/api/api.go:684-689` 调 `probe.CheckURL()`，其底层 `internal/probe/probe.go:116-118` 用 `safehttp` Guard；FakeIP4/FakeIP6 段列在“无论 AllowPrivate 都拒绝”的特殊用途表 `internal/safehttp/safehttp.go:59-69`。因此 UI 路径对 FakeIP 有防护，但 EP-P1-01 “准入未落在 Store 边界”与 EP-P1-05 “AddSource 未统一事务”仍未闭合。
- `G2-LEDGER.md:25` 声称 batch 1 已修 EP-P1-01/EP-P1-05，与上述代码事实矛盾。

### 3.2 EndpointUpdate 字段与 Realm 初始化 — 缺口仍存在（P1）

- `EndpointUpdate` 只有 `ID/URL/TLSServerName` 三个字段（`internal/store/endpoint_batch.go:51-56`）；批量写入口不提供 `enabled`/`preferred`/`allow_plain_http` 字段（`internal/api/endpoints.go:41-70`）。
- 新建行的 Realm 只从“当前 enabled 且未退役、且已有策略”的 Endpoint 复制 seeds（`internal/store/endpoint_batch.go:113-137`），写入发生在 `:196-222`。若某 Node 无满足条件的种子源（例如全部退役或策略缺失），新 Endpoint 不会调用 `policySeedForSource()`，得到 0 条 Realm；这正是 EP-P1-09 “零 Endpoint 首建 Realm 初始化成功假象”（`endpoint-quota-audit.md:98,101,132`、`g0-findings.md:70`）。
- 新建行 INSERT 未写 `allow_plain_http`（`endpoint_batch.go:202-205`），schema 默认 0（`internal/store/schema/canonical.sql:77`）；候选 HTTP 回源需要 `allow_plain_http=1` 且 Origin 完全一致（`internal/gateway/gateway.go:876-885`）。该行为符合已冻结的 EP-008（`DECISION-REGISTER.md:28`），不作为新增缺陷，但意味着批量新建的 HTTP Endpoint 不能直接路由；验收报告未说明此后果。
- `G2-LEDGER.md:32` 自己把 EP-P1-09 列为“仍未实施/未闭合”。

### 3.3 EP-007 幂等代际 — 缺口仍存在（P1）

- 批准值要求“仅有效状态变化 bump gen；同事务同一 Endpoint 多字段只递增一次”（`DECISION-REGISTER.md:27`），映射来源为 `G0-REALM-P1-11`/`EP-P1-10`（`DECISION-REGISTER.md:27`；`g0-findings.md:70,71`）。
- 实际：`SetEndpointPreferred()` 即使在目标已是 preferred 时，`UPDATE … preferred=?, gen=gen+1`（`internal/store/endpoints.go:508-515`）仍递增；`SetEndpointEnabled()` 在值未变时也走 `gen=gen+1`（`internal/store/endpoints.go:549-556`）。退役行不可重新启用已实现（`:551-554`，对应 EP-P1-10），但幂等性未实现。
- `G2-LEDGER.md:23-32` 未登记 EP-007，也没有对应具名测试；代次被无谓失效会让在途快照/票据提前失效。

### 3.4 Realm GET 归属与退役校验 — 部分存在（P2）

- HTTP 层归属校验存在：`internal/api/endpoints.go:108-117` 解析 `eid` 后用 `GetEndpoint(eid)` 检查 `ep.NodeID == id`，不匹配返回 404，然后才进入 `:190-191` 的 realm-policy 处理。
- Store 边界仍缺校验：`GetEndpointRealmPolicy(nodeID, endpointID, host)`（`internal/store/endpoint_realm.go:21-44`）只按 `endpoint_id` 与 `host` 查询，`nodeID` 仅用于回填返回的 `SourceID`，没有像写入路径 `endpointRealmTarget()`（`:180-207`）那样校验归属、Source 退役与 Endpoint 退役。
- 后果：退役 Endpoint 的 Realm 行仍可被读取（G0-REALM-P2-03，`docs/evidence/3.5.28/realm-policy-audit.md:418`；`g0-findings.md:79`）。该项在 G2 台账未逐项登记（`G2-LEDGER.md:35-37`）。跨 Node 越权在 API 路径被挡住，因此按 P2 计。

### 3.5 Redirect / Token 代际与授权名单 — 缺口真实存在

- **CDN 授权名单缺失（P1，R-06）**：官方直连跨 Origin 跳转在 `internal/gateway/gateway.go:709-728` 仅做 `v2auth.RedirectPolicy(RedirectCDN,…)`，清 Authorization/Cookie 并标 no-reauth；`v2auth.RedirectPolicy` 的 CDN 分支只检查 GET/HEAD、HTTPS、跳数（`internal/v2auth/identity.go:225-281`），**没有任何 allowlist 查询**。任意 HTTPS 目标可作为 CDN 放行。
- `G2-LEDGER.md:16` 声称“残留：B/C allowlist 未落地（R-06/P1），空 allowlist 即全拒绝”。当前代码没有 allowlist 数据结构或检查点，该“空 allowlist 即全拒绝”表述不被代码支持；`G2-ACCEPTANCE.md:40` 也把 R-06 列为未完成。
- **Token 代际缺口（P2，R-10/FIP-011）**：`tokenKey` 已含 `EndpointID/EndpointGen/CredGen/PolicyGen`（`internal/gateway/registryauth.go:29-39`；`tokenCacheKey` `internal/gateway/registryprivate.go:175-187`），但**没有 Guard/Transport 代际字段**；`G2-ACCEPTANCE.md:41` 明确列为“TOKEN-P1 的 Guard/Transport 代际失效”未完成，DEC 要求绑定 Guard/Transport 代际（`DECISION-REGISTER.md:38`）。生产 TokenGuard 确实由 `main.go:441` 注入且 `gateway.go:263-267,283-287` 使用独立 Transport，因此 R-05 的“独立 Transport”部分成立，剩余是代际失效。
- **no-reauth 已部分实现**：跨 Origin 标 no-reauth 在 `internal/gateway/gateway.go:721-727`，`registryAuthTransport` 在该状态下清 Authorization/Cookie 并直接透传、不取 Token（`internal/gateway/registryprivate.go:194-199`），具名测试 `g2_redirect_test.go:100`。但 `GW-05` 仍被 `G2-ACCEPTANCE.md:39` 列为未完成，不能以 no-reauth 片段代替 GW-05 关闭。
- **非缺口澄清**：`private_auth_hosts` 的“代码 allowlist 子集”启动校验确实存在（`main.go:342-378`，尤其 `:372-377`），不应把该授权名单也报为缺失。

## 4. 待验证事项（不作确认结论）

- 真实网络 Redirect 链、真实 DNS/TLS 拨号、真实 Registry/Realm Token 行为、CDN allowlist 运行时效果均未执行（`G2-ACCEPTANCE.md:46-49`；`g0-findings.md:99-104`）。
- 默认 `TMPDIR=/opt/data` 下 `TestMigrateModePreserved` 的 700/640 差异已复现，但何为最终验收口径待所有者裁决（`g0-findings.md:102`、`G2-ACCEPTANCE.md:49`）。
- 远端 CI/状态检查未作为通过证据；未查到与报告 HEAD 关联的可验证 workflow run（`G2-ACCEPTANCE.md:50`）。Branch Protection 属平台设置，本地只读 git 无法验证（`g0-findings.md:104`）。
- 本报告不关闭任何 finding；`CLOSED` 须由未参与实施的独立复核证据支持（`G2-LEDGER.md:5`、`G2-BASELINE-LOCK.md:33`）。

## 5. 裁决

- **G2 不可 PASS**。理由：① 49 P1 / 25 P2 未逐项映射到台账与验收，违反追溯规则（`G0-DISPOSITION.md:37-41`；`G2-LEDGER.md:19-37`；`G2-ACCEPTANCE.md:36-44`）；② 用户点名的 AddSource 事务/准入、EndpointUpdate/Realm 初始化、EP-007 幂等、Realm GET 退役校验、Redirect allowlist 与 Token 代际缺口均在 HEAD 真实存在；③ 全部 finding 仍无 `CLOSED`（`G2-ACCEPTANCE.md:8`）。门禁全绿已独立复现，但不改变上述结论。
- 审查自身发现计数：**P0 = 0，P1 = 5，P2 = 2**。P1：映射缺口（§2.3）、AddSource（§3.1）、EndpointUpdate/Realm 初始化（§3.2）、EP-007 幂等（§3.3）、CDN allowlist 假闭合（§3.5）。P2：Token Guard/Transport 代际（§3.5）、Realm GET 退役校验（§3.4）。环境差异（§1）列为待验证，不计缺陷。
- 与 `G2-ACCEPTANCE.md:8` 的“未通过 G2 全量验收”结论一致；该自报结论未被当作独立复现，本次以实测 HEAD、实测门禁与代码证据独立得出。
