# REVIEW-U2-R3-SECURITY — 3.5.28 G2 U2 第 3 轮安全与契约收尾复核

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`；分支 `feat/3.5.28-g2`
- 代码 HEAD：`1748804`（修复提交；父 `5104a03`）
- 文档 HEAD：`c51f21c`（`git diff 1748804 c51f21c -- internal` 为空，代码与 1748804 一致）
- 第 2 轮报告：`/opt/data/cache/scratch/u2-review/r2-security/REVIEW-U2-R2-SECURITY.md`
- 方式：只读。主仓库零写入（`git status --porcelain` 为空）；变异/探针仅在仓库外副本
  `/opt/data/cache/scratch/u2-review/r3-security/work-mut/` 执行
- 复核时间：2026-12-08 00:54 CST

## 结论

**verdict = CHANGES_REQUIRED**

- P0 = 0
- P1 = 0
- P2 = 1
- P3 = 0

任务指定的两项变异均已被杀死，`SetSourceTrusted` 的 pin 读改写已进入同一
`BEGIN IMMEDIATE` 事务；范围、依赖、Schema 与全部门禁均通过。仍阻塞 TP-03 关闭的是
**新增用例的状态选错**：任务要求覆盖 `pin_state=pending` 的旧 IP，实际新增的是
`needs_reconfirmation`。M1（删除 `confirmed` 判定）确实 FAIL，但“仅豁免
`pending`/`stale` 重勾清空”的变异仍全量 PASS，而 `pending`/`stale` 带 IP 正是
`pinUsable` 会判为可拨的状态（`gateway/pin.go:68-80`）。

## 1. TP-03：M1 变异与事务

### 1.1 M1（删除 confirmed 判定）— 已杀死

- 变异：`internal/store/trusted.go:172` 删除 `&& state == "confirmed" && confirmedAt != 0`。
- 基线：`TestSetSourceTrustedSameHostRecheckClearsPin` **PASS**。
- 变异后：**FAIL**，`relay_pin_test.go:130` 报
  `pending 旧 IP 必须被重勾清空，得到 {... PinIPv4:3.3.3.3 PinState:needs_reconfirmation ...}`。
- 结论：任务点 1 的“删除 confirmed 判定”变异可被杀死，**PASS**。

### 1.2 SELECT + UPDATE 同事务 — 已闭合

- `trusted.go:150` 调 `beginImmediate`；`internal/store/hostcaps.go:157-167` 实为
  `db.Conn(ctx)` + `BEGIN IMMEDIATE`。
- `trusted.go:161` 的 `SELECT` 与 `:179`/`:183` 的 `UPDATE` 均走同一个 `conn`；
  `:191` 在同一 `conn` 上 `COMMIT`；`:155` 的 `defer ROLLBACK` 仅用于未提交路径。
- 无事务外的 pin `SELECT`/`UPDATE`；`SourceRouteOrigin`（`:141`）是写前只读的 origin
  预取，不属于 pin 读改写，且 `ListTrustedRelays` 会对 Host 漂移做 fail-closed 纠正。
- 结论：任务点 1 的事务要求 **PASS**。

### 1.3 P2-02A（残留，证据）— 新增用例不是 pending

- 位置：`internal/store/relay_pin_test.go:120-122`
- 事实：新增块写的是
  `pin_state='needs_reconfirmation', pin_ipv4='3.3.3.3', pin_confirmed_at=0`，
  不是任务要求的 `pin_state='pending'`（也未覆盖 `stale`）。失败信息 `:130` 却称
  “pending 旧 IP”，与实测状态不符。
- 为什么仍重要：`pinUsable`（`internal/gateway/pin.go:68-80`）明确拒绝
  `needs_reconfirmation`/`expired`/`source_not_routable`/空状态，**不拒绝**
  `pending`/`stale`；后两者带非空 IP 时返回 `pinned=true`。因此
  `needs_reconfirmation` 用例即使保留旧 IP 也不会被拨号，测试并未锁住真正可利用的状态。
- 反事实实测：在 work-mut 中把 `trusted.go:172` 改为
  `... && (state == "confirmed" && confirmedAt != 0 || state == "pending" || state == "stale")`
  后：
  - `go test ./internal/store -count=1` **全 PASS（26.3s）**，目标用例仍 PASS；
  - 探针“同 Host + `pending` + `3.3.3.3` 重勾”**FAIL**：
    `PinState:pending PinIPv4:3.3.3.3` 被保留；
  - 该状态下 `pinUsable` 返回 `pinned=true`，直接违反 TP-03“同 Host 重勾清空旧 IP”。
- 影响：当前代码行为正确（见 1.4 探针），故非 P1；但第 2 轮 P2-02A 所要求的
  `pending` 证据仍未建立，存在未被任何测试拦截的 pending/stale 回归路径。
- 修复（最小）：
  1. 将 `relay_pin_test.go:122` 的状态改为 `pin_state='pending'`，断言
     `PinIPv4==""` 且 `PinState=="needs_reconfirmation"`；如需保留
     `needs_reconfirmation` 场景，可另加一个子用例，不要二选一代替。
  2. 建议同时加 `stale` 子用例（同一断言），因为 `pinUsable` 对 `stale` 同样放行。
  3. 如保留现用例，修正 `:130` 的 “pending” 文案或说明其为
     `needs_reconfirmation`。

### 1.4 现行代码 pending 探针（证明非功能缺陷）

- 现行代码：同 Host、`pin_state='pending'`、`pin_ipv4='3.3.3.3'`、`confirmed_at=0`
  重勾后为 `pin_state='needs_reconfirmation'`、`pin_ipv4=''` → **PASS**（fail-closed）。
- M1 变异后：保留 `pending` + `3.3.3.3` → **FAIL**（暴露回归）。
- 结论：功能已修，缺口仅在测试状态覆盖。

## 2. R-05 / Gateway Guard Clone 装配

- `Gateway` 已保存字段：`internal/gateway/gateway.go:56`（`tokenGuard *safehttp.Guard`）、
  `:353`（`tokenGuard: tokenGuard`）。
- 装配：`:288` `tokenGuard := resolveTokenGuard(guard, o.TokenGuard)`；
  `:289` `tokenRT := tokenGuard.Client().Transport`。
- 变异 M7：`gateway.go:288` 改为 `tokenGuard := guard`（绕过助手）。
  - `go test ./internal/gateway -count=1 -run TestTokenGuardNilUsesIndependentClone`
    **FAIL**，`tokenguard_test.go:33`：“New 必须装配独立 Token Guard”。
  - 基线同测试 **PASS**（含 `CheckIP(10.1.1.3)` 保留 `AllowPrivate`）。
- 结论：任务点 2 **PASS**；`tokenGuard` 实际装配已有判别测试，M7 可杀死。

## 3. 范围、依赖、Schema 与门禁

### 3.1 变更范围

`git diff --name-status 5104a03 1748804` 共 10 个文件：

```text
M internal/api/endpoint_post_deprecated_test.go   # 405 Allow + 历史重复 409 证据
M internal/gateway/gateway.go                    # tokenGuard 字段/装配
M internal/gateway/tokenguard_test.go            # New 装配断言
M internal/store/relay_pin_test.go               # TP-03 新用例
M internal/store/trusted.go                      # 事务化
M docs/evidence/3.5.28/g2/G2-CURRENT-STATE.md
M docs/evidence/3.5.28/g2/G2-LEDGER.md
M docs/evidence/3.5.28/g2/U2-DECISIONS-AND-IMPLEMENTATION.md
M docs/evidence/3.5.28/g2/logs/u2-gate.log
M docs/evidence/3.5.28/g2/logs/u2-named-tests.log
```

- 非 `internal/`、非 `docs/` 路径：**0**。
- `internal/api/endpoint_post_deprecated_test.go` 的改动是 405 `Allow: GET, PUT`
  断言（`:23-24`）与 `TestEndpointBatchHistoricalPreferredConflict409`（`:67`），
  对应 EP-P1-09 与 P2-01 的证据加固，属预期范围。
- 无 `go.mod`/`go.sum`；无 `*.sql`/迁移/Schema/`*.yaml`/`*.yml`/`*.toml`/`*.json`
  变更；`trusted.go` 仅新增标准库 `context` 导入。

### 3.2 门禁实测（work-mut = c51f21c，internal 与 1748804 一致）

```text
$ git diff 5104a03 1748804 --check
EXIT 0
$ gofmt -l internal/
(empty)
$ go build ./...
EXIT 0
$ go vet ./...
EXIT 0
$ go test ./... -count=1
EXIT 0（api 22.6s，gateway 117.5s，store 37.9s）
$ go test -race ./internal/store -run 'TestEP_BATCH_RejectsHistoricalMultiplePreferred|TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite|TestSetSourceTrustedSameHostRecheckClearsPin|TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus'
EXIT 0
$ go test -race ./internal/safehttp ./internal/gateway -run 'TestGuardCloneCopiesOptionsAndIsolatesState|TestTokenGuardNilUsesIndependentClone'
EXIT 0
$ go test ./internal/api -run 'TestEndpointBatchHistoricalPreferredConflict409|TestEndpointAddPostDeprecated'
EXIT 0
```

- 文档 HEAD `c51f21c` 相对 `1748804` 仅改 docs；`git diff 1748804 c51f21c -- internal` 为空。

## 4. 变异 / 探针矩阵（仓库外 work-mut）

| # | 变异 | 预期 | 实测 |
|---|---|---|---|
| M1 | `trusted.go:172` 删除 `state=="confirmed" && confirmedAt!=0` | 目标用例 FAIL | **FAIL（已杀死）**，`relay_pin_test.go:130`，旧 IP 3.3.3.3 残留 |
| M1b | 同上条件追加 `|| state=="pending" || state=="stale"` | 目标用例应 FAIL | **PASS（未杀死）**；全 `internal/store` 26.3s EXIT 0；pending+3.3.3.3 探针 FAIL |
| M7 | `gateway.go:288` 改为 `tokenGuard := guard` | 装配测试 FAIL | **FAIL（已杀死）**，`tokenguard_test.go:33` |
| 基线 | 无变异 | 全部 PASS | 目标用例 PASS；全量 `go test ./...` EXIT 0 |
| P-pending | 现行代码：同 Host + pending + 3.3.3.3 重勾 | 清空 | **PASS**：needs_reconfirmation / 空 IP |
| P-M1 | M1 后同探针 | 保留旧 IP | **FAIL**：pending / 3.3.3.3 保留 |

## 5. 可关闭 / 保持

| 项 | 建议 | 说明 |
|---|---|---|
| G0-REALM-P1-11（P1-11） | **可关闭** | 本次未改 `endpoint_batch.go`；第 2 轮写前检测/事务/400/409 结论沿用，全量测试通过 |
| EP-P1-09（5a + 零 caps） | **可关闭** | 405 补 `Allow: GET, PUT` 有新断言（`endpoint_post_deprecated_test.go:23-24`）并通过；零 caps 语义未变 |
| TP-03 | **保持 FIXED_PENDING_REVIEW（不可关闭）** | M1 与事务已闭合，但新增用例是 `needs_reconfirmation` 而非 `pending`；pending/stale 豁免变异未被杀死（P2-02A 残留） |
| R-05 | **可关闭** | `Gateway.tokenGuard` 已保存；M7 实测 FAIL；显式 TokenGuard 与 `AllowPrivate` 均覆盖 |
| GW-03 / GW-04 / R-04 | **可关闭** | 本次未改；全量测试与命名测试均通过（沿用 `210b114` 证据） |
| GW-05 | **仍 PARTIAL_PENDING_REVIEW** | 本次未改；缺失逐跳状态仍回落 `PolicyFromContext`，fail-closed 未做，文档如实标 PARTIAL |

## 6. 复现

```bash
cd /opt/data/cache/scratch/3.5.27-impl
git diff --name-status 5104a03 1748804
git diff 5104a03 1748804 --check
gofmt -l internal/ && go build ./... && go vet ./... && go test ./... -count=1
go test ./internal/store -count=1 -run TestSetSourceTrustedSameHostRecheckClearsPin -v
go test ./internal/gateway -count=1 -run TestTokenGuardNilUsesIndependentClone -v
# 变异/探针副本：
cd /opt/data/cache/scratch/u2-review/r3-security/work-mut
# M1：删除 trusted.go:172 的 confirmed 条件
# M1b：条件追加 || state=="pending" || state=="stale"
# M7：gateway.go:288 改为 tokenGuard := guard
```
