# REVIEW-U2-R2-SECURITY — 3.5.28 G2 U2 修复提交第 2 轮安全与契约独立复核

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`；分支 `feat/3.5.28-g2`
- 代码提交：`5104a03`（修复提交；其父 `3c4de45` 为文档）
- 文档 HEAD：`cdc1955`（`git diff 5104a03 cdc1955 -- internal` 为空，代码与 5104a03 一致）
- 第 1 轮报告：`/opt/data/cache/scratch/u2-review/security/REVIEW-U2-SECURITY.md`（P1=2 / P2=4）
- 方式：只读。仓库内零写入、零 commit/push；变异与探针仅在仓库外副本
  `/opt/data/cache/scratch/u2-review/r2-security/work-mut/` 执行
- 复核日期：2026-12-07（CST）

## 结论

**verdict = CHANGES_REQUIRED**

- P0 = 0
- P1 = 0
- P2 = 3

第 1 轮两个 P1 的**主体行为均已修复**：TP-03 的遗留空 `pin_host` 行重勾会清空旧 IP；
P1-11 的批量历史重复检测已移到任何写入之前，合法 payload 不再静默归一，payload>1 仍为
400、库内历史重复为 409。阻塞关闭的是**证据强度与事务完整性**：TP-03 新测试仍不能杀死
“删除 `confirmed` 判定”的变异（全 `store` + `api` 套件实测仍 PASS）；`SetSourceTrusted`
的读改写仍不在同一事务；R-05 只测了 `resolveTokenGuard` 助手，绕过助手直接装配仍无测试
失败。

## 1. 八项逐项结论

| # | 核查项 | 结论 | 依据 |
|---|---|---|---|
| 1a | P1-01 幂等条件为 confirmed+confirmed_at | **PASS（行为）** | `trusted.go:164` 条件含 `state=="confirmed" && confirmedAt!=0` |
| 1b | P1-01 空 `pin_host` + 旧 IP confirmed 的遗留行重勾清空旧 IP | **PASS** | 测试 `relay_pin_test.go:109-119`；旧缺陷变异 M3 实测 FAIL |
| 1c | P1-01 测试能杀死“删 confirmed 判定” | **FAIL（P2-02A）** | 变异 M1 后全 `internal/store` 与 `internal/api` 均 PASS；补充探针显示 pending 旧 IP 被保留 |
| 1d | P1-01 测试能杀死“删 hasPin 分支” | **PASS** | 变异 M2 实测 FAIL（`1.1.1.1`/confirmed 残留） |
| 2a | P1-02 写前 `ensureSinglePreferred` | **PASS** | `endpoint_batch.go:211-215` 在 `now`/首个 UPDATE `:216-225` 之前；同一 `beginImmediate` conn `:109-116` |
| 2b | P1-02 payload>1 仍 400、历史重复 409 | **PASS** | `:205-206` 先返 `ErrEndpointMultiplePreferred`；API `endpoints.go:357`→400；`:361`→409 |
| 2c | P1-02 历史重复测试 payload 只 1 个 preferred | **PASS** | `ep_batch_contract_test.go:232-235`：一 false 一 true |
| 2d | P1-02 删检测变异 FAIL | **PASS** | 变异 M4 实测 FAIL：`得到 <nil>` |
| 3 | P2-01 合法 payload 不静默归一历史重复 | **PASS** | 写前 409；测试 `:236-244` 断言 `preferred==2` 未被改写 |
| 4 | P2-02 幂等断言真（删幂等早返回应 FAIL） | **PASS** | 变异 M5 实测 FAIL（被清为 `needs_reconfirmation`） |
| 4b | P2-02 `SELECT`+`UPDATE` 同事务 | **FAIL（P2-02B）** | `trusted.go:153-154` 与 `:170-171` 仍是两条独立 `s.db` 语句，无 `beginImmediate` |
| 5 | P2-03 `resolveTokenGuard` 测试，改 `return guard` 应 FAIL | **PASS** | 变异 M6 实测 FAIL（`tg == g`） |
| 5b | P2-03 网关实际装配有判别测试 | **FAIL（P2-03A）** | 测试只调 `resolveTokenGuard`；变异 M7 让 `New` 绕过助手，`go test ./internal/gateway` 全 PASS（110.9s） |
| 6 | P2-04 `skipped_no_caps` 结构化日志 | **PASS** | `api/endpoints.go:105-109` 输出 `source_id/status/hosts` 键值 |
| 6b | P2-04 GET 不回放如实记录 | **PASS** | 文档 `U2-DECISIONS-AND-IMPLEMENTATION.md:33` 明示 GET 仍 `not_applicable`；`endpoint_batch.go:367` |
| 7 | 回归：diff 范围/依赖/Schema/门禁 | **PASS** | 见 §4；无 go.mod/go.sum、无 SQL/迁移/配置变更；build/vet/gofmt/全量测试/关键 race 全 0 |
| 8 | GW-05 是否仍 PARTIAL | **是（PARTIAL）** | 旧 `IsNoReauth` 兼容已删；缺失逐跳状态仍回落 `PolicyFromContext`，fail-closed 未做；文档 `:51` 如实标 `PARTIAL_PENDING_REVIEW` |

## 2. 残留 Findings

### P2-02A — TP-03 幂等测试仍不能杀死“删 confirmed 判定”

- 位置：`internal/store/relay_pin_test.go:98-108`；被测条件 `internal/store/trusted.go:164`
- 事实：新测试在 `UpdateRelayPin` 后调用 `SetSourceTrusted(true)`，此时 `pin_host` 已等于
  `want` 且 `trusted=1`。把条件退化为
  `trusted != 0 && EqualFold(cur,want)`（删掉 `state=="confirmed" && confirmedAt!=0`）
  后，该调用仍走早返回，测试断言依然满足，**PASS**。
- 实测：M1 变异后 `go test ./internal/store -count=1` EXIT 0（25.5s），
  `go test ./internal/api -count=1` 亦 EXIT 0。仓库外补充探针
  `TestR2ProbePendingSameHostRetainsPin`：
  - 现行代码：重勾后 `state="needs_reconfirmation" ipv4="" confirmed_at=0`，PASS；
  - M1 变异：重勾后 `state="pending" ipv4="3.3.3.3"`，FAIL。
- 影响：当前代码行为正确；但该变异会使“同 Host、pending/stale 且带 IP”的行重勾后保留
  旧 IP。`pinUsable`（`gateway/pin.go:66-79`）对 `pending`/`stale` 不拒绝，带 IP 时返回
  `pinned=true`，直接违反 TP-03“同 Host 重勾清空旧 IP”的裁决，且现有套件无法阻止回归。
- 修复：在 `relay_pin_test.go` 增加“同 Host + `pin_state=pending` + 非空 IP 重勾”用例，
  断言 IP 清空/`needs_reconfirmation`；或把该行纳入 `TestSetSourceTrustedSameHostRecheckClearsPin`。

### P2-02B — `SetSourceTrusted` 的读改写仍未事务化

- 位置：`internal/store/trusted.go:153-154`（`SELECT`）与 `:170-171`（`UPDATE`）
- 事实：第 1 轮 P2-02 的第二部分（`SELECT`+`UPDATE` 不在同一事务）未修；两语句分别在
  `s.db` 上执行，无 `beginImmediate`/`*sql.Conn`。`grep beginImmediate trusted.go` 为空。
- 影响：并发 `SetRelayPin(confirmed)` 落在读与写之间时，重勾会清掉刚确认的 pin（方向为
  fail-closed，故非 P1）；并发取消/勾选则可能 last-write-wins。裁决要求的“原子清空”只由
  单条 UPDATE 保证，幂等判定仍基于可能过期的读。
- 修复：把该函数读改写包进 `beginImmediate` 的同一 `*sql.Conn`，或把幂等判定并入条件
  `UPDATE ... WHERE id=? AND trusted=1 AND pin_host=? AND pin_state='confirmed' AND pin_confirmed_at<>0`
  再回查影响行数。

### P2-03A — R-05 只测助手，未测 `New` 的实际装配

- 位置：`internal/gateway/tokenguard_test.go:12-28`；装配点 `internal/gateway/gateway.go:287`
- 事实：测试直接调用 `resolveTokenGuard`，未构造 `Gateway` 检查 `tokenGuard != guard` 或
  `tokenRT != cli.Transport`。变异 M7 把 `:287` 改为 `tokenGuard := guard`（完全绕过助手）
  后，`go test ./internal/gateway -count=1` **全 PASS（110.9s）**。
- 影响：第 1 轮 P2-03 的“网关装配无判别测试”仍成立；当前功能正确，但未来把装配改回共享
  Guard 不会被任何测试拦截。任务指定的 `return guard` 变异（M6）确实 FAIL，故此项按“证据
  缺口”而非功能缺陷计。
- 修复：在 `gateway` 包增加经 `New`/装配路径的断言，例如
  `g.tokenGuard != g.guard`、`g.tokenGuard.Client().Transport != cli.Transport`，或把
  `resolveTokenGuard` 的测试改为通过 `New` 观察。

### P3（不计入 P2，仅记录）

- `internal/gateway/gateway.go:207` 注释仍写“TokenGuard 为空时退回 Guard”，与 `:253`
  的 `Clone()` 行为矛盾；`internal/store/endpoint_batch.go:512-513` 仍写“写入后复检”，
  但写后复检已删除（现为写前检测）。两处陈旧注释易误导后续维护。
- 历史重复的运维修复路径仍未写入文档：`SetEndpointPreferred(id,false)` 在重复状态下也会
  在 `endpoints.go:516` 返回 409，批量同样被写前检测拦截；当前只能 DELETE 其中一行或直接
  改库。建议在实施记录中写明该 runbook。

## 3. 已核查成立、可据以关闭的部分

- **P1-11 / G0-REALM-P1-11 机制**：`BatchUpdateEndpoints` 在 `beginImmediate`（`endpoint_batch.go:109-116`）
  的同一 `*sql.Conn` 上先读 `active`，随后在 `:211-215` 写前检测；三处入口
  `AddEndpoint`（`endpoints.go:206-228`）、`SetEndpointPreferred`（`:495-518`）、批量
  （`:211-215`）均在写前检测。无事务外预检查，`BEGIN IMMEDIATE` 串行化。
- **P1-02 / P2-01**：payload>1 在 `:205` 先返 `ErrEndpointMultiplePreferred`（API 400），
  历史重复在写前 `ensureSinglePreferred`（`:213`）返回 `ErrRealmPreferredConflict`
  （API 409）；合法 payload 不会进入写循环，测试断言历史两行 `preferred=2` 未被改写。
- **P1-01 行为**：幂等条件为 `trusted=1 && Host 未变 && state=confirmed && confirmed_at!=0`
  （`trusted.go:164`）；`hasPin` 覆盖空 `pin_host` 的 `state/IP/confirmed_at/grace` 组合
  （`:167-172`），单条 UPDATE 同时清 IP/置 `needs_reconfirmation`。M2/M3 变异均 FAIL。
- **P2-04**：`skipped_no_caps` 有结构化 `slog.Info`（`api/endpoints.go:105-109`），不含
  能力已获准语义；GET 仍固定 `not_applicable`（`endpoint_batch.go:367`），文档 `:33`
  如实写明“不回放”。按第 1 轮允许的“source 级日志”口径可接受。
- **5a POST**：`/endpoints` POST 405 + `Allow: GET, PUT`（`api/endpoints.go:116-122`）；
  `AddEndpoint` 无生产调用；UI 仅 GET+PUT；批量仍强制显式布尔/重复 origin/配额。
- **5b GW-05**：`internal/v2auth/hop.go` 已删除；包级 `IsNoReauth` 残留 0；hop-state 主路径
  仍写 `WithNoReauth()`（`redirect_classify.go:141`，这是 `RedirectHopState` 方法，不是
  已删的包级符号）；无 hop-state 时仍 503 失败关闭。文档如实 `PARTIAL_PENDING_REVIEW`。
- **5c R-05**：`Clone()` 为 `New(g.o)` 值拷贝，Options 全保留；`resolveTokenGuard` 显式
  Guard 优先、否则 Clone。M6 变异 FAIL。

## 4. 回归与范围

```text
$ git diff --stat 5104a03 cdc1955 -- internal
(empty：代码与文档 HEAD 一致)

$ git diff --stat 86d47fc 5104a03
18 files changed, 1844 insertions(+), 37 deletions(-)
  非 docs 文件仅 8 个：
  internal/api/endpoints.go
  internal/gateway/gateway.go / tokenguard_test.go
  internal/safehttp/clone_test.go
  internal/store/endpoint_batch.go / ep_batch_contract_test.go
  internal/store/relay_pin_test.go / trusted.go

$ git diff 86d47fc 5104a03 -- go.mod go.sum '*.sql' '*.yaml' '*.yml' '*.toml'
(empty)

$ gofmt -l internal/
(empty)
$ go build ./...
BUILD_OK
$ go vet ./...
VET_OK
$ go test ./... -count=1
EXIT 0（gateway 116.4s，store 38.0s，api 22.3s）
$ go test -race ./internal/store -run 'TestEP_BATCH_RejectsHistoricalMultiplePreferred|TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite|TestSetSourceTrustedSameHostRecheckClearsPin|TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus'
EXIT 0
$ go test -race ./internal/safehttp ./internal/gateway -run 'TestGuardCloneCopiesOptionsAndIsolatesState|TestTokenGuardNilUsesIndependentClone'
EXIT 0
```

- 无新依赖、无 Schema/迁移/配置键变更；变更文件全部在 `internal/` 与 `docs/evidence/` 预期范围内。

## 5. 变异 / 探针矩阵（仓库外 `work-mut/`）

| # | 变异 | 预期 | 实测 |
|---|---|---|---|
| M1 | `trusted.go:164` 删除 `state=="confirmed" && confirmedAt!=0` | TP-03 用例应 FAIL | **PASS（未杀死）**；全 store 25.5s、全 api 18.4s 均 EXIT 0 |
| M2 | `trusted.go:168` `if hasPin` → `if hasPin && false` | 用例应 FAIL | **FAIL（已杀死）**，残留 `1.1.1.1`/confirmed |
| M3 | 恢复旧逻辑（`cur!=""` 判幂等/清空） | 用例应 FAIL | **FAIL（已杀死）**，遗留空 host 行残留 `2.2.2.2` |
| M4 | `endpoint_batch.go:213` 忽略 `ensureSinglePreferred` 错误 | 历史重复用例应 FAIL | **FAIL（已杀死）**，`得到 <nil>` |
| M5 | `trusted.go:164` 幂等早返回改为恒 false | 幂等用例应 FAIL | **FAIL（已杀死）**，被清为 `needs_reconfirmation` |
| M6 | `resolveTokenGuard` `return guard.Clone()` → `return guard` | 用例应 FAIL | **FAIL（已杀死）**，`tg == g` |
| M7 | `gateway.go:287` 改为 `tokenGuard := guard`（绕过助手） | 网关测试应 FAIL | **全 PASS（未杀死，110.9s）** |
| P1 | 现行代码：同 Host、`pending`、IP=`3.3.3.3` 后重勾 | 必须清空 | **PASS**：`needs_reconfirmation`/空 IP |
| P2 | M1 变异后再跑同探针 | 应保留旧 IP（暴露回归） | **FAIL**：`pending`/`3.3.3.3` 保留 |

## 6. 可关闭 / 保持

| 项 | 建议 | 说明 |
|---|---|---|
| G0-REALM-P1-11（P1-11） | **可关闭** | 写前检测、串行化事务、400/409 语义、M4 反事实均成立；P2-01 已消除 |
| EP-P1-09（5a + 零 caps） | **可关闭** | POST 全路径 405+Allow，首个 Endpoint 走批量，零 caps 不写 Realm 行，`skipped_no_caps` 有日志且 GET 不回放已如实记录 |
| TP-03 | **保持 FIXED_PENDING_REVIEW** | P1-01 行为已修（M2/M3 可杀死），但 P2-02A（M1 未杀死）与 P2-02B（读改写非事务）未闭合 |
| R-05 | **可关闭**（P2-03A 作为独立证据项保留） | 配置完整、`return guard` 变异 M6 可杀死；仅缺 `New` 级装配断言，按第 1 轮口径非阻塞 |
| GW-03 / GW-04 / R-04 | **可关闭** | 本轮无改动，全量测试与具名测试通过；沿用 `210b114` 证据 |
| GW-05 | **仍 PARTIAL_PENDING_REVIEW** | 旧兼容已删；缺失逐跳状态仍回落 `PolicyFromContext`，fail-closed 未做，文档如实标 PARTIAL |

## 7. 复现

```bash
cd /opt/data/cache/scratch/3.5.27-impl
git diff --stat 86d47fc 5104a03
gofmt -l internal/ && go build ./... && go vet ./... && go test ./... -count=1
go test -race ./internal/store -run 'TestEP_BATCH_RejectsHistoricalMultiplePreferred|TestSetSourceTrustedSameHostRecheckClearsPin'
# 变异：python3 /opt/data/cache/scratch/u2-review/r2-security/mutate.py
# 探针：python3 /opt/data/cache/scratch/u2-review/r2-security/probe_pending.py
```
