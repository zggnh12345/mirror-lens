# U2 第 2 轮独立【证据与验收】复核（5104a03 / cdc1955）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 代码 HEAD（被审）：`5104a03882e968192024a514b8d0a9ee5a0fb3bc`
- 文档 HEAD（被审）：`cdc1955be08a44b64630e3d6ffe07e216c991ed6`（父提交 `5104a03`）
- 方式：只读。仅 `git show/status`、`go test`、`go test -overlay`；所有输出写 `/tmp/u2-r2/`，仓库文件零修改
- 环境：`go1.27.3 linux/amd64`，`GOTOOLCHAIN=local`，`GOFLAGS=-buildvcs=false`
- 复核日期：2026-12-07（CST）
- 结论：**CHANGES_REQUIRED**
- 计数：**P0 = 0，P1 = 1，P2 = 3**

> 代码与测试证据全部成立（日志真实、17/17 重跑通过、4/4 反事实均可杀死对应断言）。本轮 `CHANGES_REQUIRED` **仅因文档台账未闭环**：承接 `210b114` 首轮的文档 P1 仍有 4 处未同步，且第 1 轮部分 P2 只修了一半。

---

## 1. 日志 SHA / HEAD / EXIT

| 日志 | 实测 SHA-256 | 文档声明 | HEAD 行 | 结果 |
|---|---|---|---|---|
| `logs/u2-gate.log` | `3862e0e8127ba570580e761a519d32104240d9c99d94f7811e699279f5566616` | `3862e0e8…6616` | `5104a03…`（首、尾各 1 次） | **一致** |
| `logs/u2-named-tests.log` | `cdec3542cd2c009e1ce41b65877d6dafde7a803b07fa4212321316065916d324` | `cdec3542…d324` | `5104a03…`（首、尾各 1 次） | **一致** |

- gate：恰好 **6** 行 `EXIT: 0`（gofmt / `git diff --check` / build / vet / `go test ./...` / `-race`），无任何非 0 EXIT，全文 0 处 `FAIL`，末行 `DONE HEAD=5104a03…`。
- 具名：5 条命令全部 `EXIT: 0`，顶层 `--- PASS` 恰好 **17** 条，0 `SKIP`、0 `FAIL`，末行 `PASS_COUNT=17`。
- 与 `U2-DECISIONS-AND-IMPLEMENTATION.md` §4 及 `G2-LEDGER.md` batch 32 的 SHA/HEAD/计数逐字一致，未见篡改迹象。

## 2. 独立重跑（输出仅 `/tmp`，未覆盖仓库日志）

| 命令 | 结果 |
|---|---|
| store 5 项（`TestEP_BATCH_MissingCaps…`、`TestEP_BATCH_RejectsHistorical…`、`TestEP_SetPreferredRejects…`、`TestSetSourceTrustedSameHost…`、`TestSetSourceTrustedRecordsHost`） | 5/5 PASS，EXIT 0 |
| `internal/safehttp` `TestGuardCloneCopiesOptionsAndIsolatesState` | 1/1 PASS，EXIT 0 |
| `internal/api` `TestEndpointAddPostDeprecated` | PASS，EXIT 0 |
| `internal/api` `TestT102_(EndpointQuotaAPI400\|DuplicateOriginAPI400)` | 2/2 PASS，EXIT 0 |
| `internal/gateway` 8 项（TokenGuard / R02 / RegistryAuthHopState / GW03 / GW04 / R04×3） | 8/8 PASS，EXIT 0 |
| **合计** | **17/17 PASS，0 SKIP，0 FAIL** |
| `go test ./internal/store ./internal/api -count=1` | 两包 `ok`（22.826s / 20.646s），EXIT 0 |

原始输出：`/tmp/u2-r2/named-{store,safehttp,api1,api2,gateway}.log`、`/tmp/u2-r2/store-api.log`。重跑前后 `git status --porcelain -uall` 均为空。

## 3. 反事实实测（overlay，仓库零改动）

`go test -overlay` 指向仓库外副本，未触碰工作树；结束后 `git status` 仍为空。

| # | 变异 | 目标测试 | 期望 | 实测 | 关键输出 |
|---|---|---|---|---|---|
| a | 删除 `BatchUpdateEndpoints` 写前 `ensureSinglePreferred` | `TestEP_BATCH_RejectsHistoricalMultiplePreferred` | FAIL | **FAIL（EXIT 1）** | `ep_batch_contract_test.go:237: 库内历史重复 preferred 必须明确报错，得到 <nil>` |
| b | `SetSourceTrusted` 恢复旧幂等条件与 `if cur != ""` 分支 | `TestSetSourceTrustedSameHostRecheckClearsPin` | FAIL | **FAIL（EXIT 1）** | `relay_pin_test.go:118: pin_host 为空的遗留行重勾必须清空旧 IP…PinIPv4:2.2.2.2` |
| c | `resolveTokenGuard` 改为直接 `return guard` | `TestTokenGuardNilUsesIndependentClone` | FAIL | **FAIL（EXIT 1）** | `tokenguard_test.go:16: TokenGuard 为空时必须返回独立 Clone…` |
| d | 删除 TP-03「已信任 + Host 未变 + confirmed」早返回 | `TestSetSourceTrustedSameHostRecheckClearsPin` | FAIL | **FAIL（EXIT 1）** | `relay_pin_test.go:107: 幂等调用不得清空已确认 pin…PinState:needs_reconfirmation` |

四项全部达到「变异即杀死」，超过任务要求的 a/c 最低线；b/d 均命中预期断言。日志：`/tmp/u2-r2/cf-{a,b,c,d}.log`。

## 4. 台账与归档

程序化解析 `G2-FINDINGS-MATRIX.md`：**81** 个数据行、**81** 个唯一 ID、无重复。

| 状态 | 实测 | 文档声明 |
|---|---:|---:|
| OPEN_G2 | 22 | 22 |
| FIXED_PENDING_REVIEW | 39 | 39 |
| PARTIAL_PENDING_REVIEW | 3 | 3 |
| COVERED_BY_P0_POTENTIAL | 9 | 9 |
| CLOSED | 8 | 8 |
| **合计** | **81** | **81** |

- 分节 7 / 49 / 25 = 81，与表头 `P0（7）/P1（49）/P2（25）` 一致；`CLOSED=8` 仍为 `EP-P2-01`～`04`、`R-03`、`R-06`、`R-07`、`R-13`，无 U2 项混入。
- 矩阵内 `GW-03`、`GW-04`、`R-04` 三行仍为 `FIXED_PENDING_REVIEW`，未提前关闭。
- `G2-CURRENT-STATE.md` 总览 22/39/3/9/8；子系统表十行逐列求和 **22/3/39/9/8**、总计 **81**；快照已更新为 `5104a03`。
- `u2-audit/` 三份审计已纳入版本库，SHA-256 与 U2 文档声明一致：`AUDIT-REALM.md bae70b2c…09498`、`AUDIT-ENDPOINT.md 45bcac7c…349ac`、`AUDIT-GATEWAY.md 57db7f98…f9cdb`。

**但**：`G2-CURRENT-STATE.md` §3 与 `G2-ACCEPTANCE.md` §3 仍是旧状态，见 P1-01。

## 5. 第 1 轮问题闭合情况

### 5.1 `REVIEW-U2-EVIDENCE.md`（P1=2 / P2=4）

| 项 | 结论 | 依据 |
|---|---|---|
| P1-01 批路径 preferred 检查不可达、测试假阳性 | **已闭合** | 检测移到任何写入之前；payload 改为仅 1 个 preferred；反事实 a 删除写前检测后测试 FAIL |
| P1-02 Guard Clone 指针断言无判别力 | **代码/测试已闭合，文档未闭合** | 测试已改为 `Options` 值拷贝 + 状态隔离，装配层新增 `TestTokenGuardNilUsesIndependentClone`；反事实 c FAIL。但矩阵 R-05 仍写旧测试名与「Transport 隔离」，见 P2-01 |
| P2-01 TP-03「幂等不清空」断言空转 | **已闭合** | 改为「确认后再勾选仍 confirmed 且 IP 保留」；反事实 d 删除早返回后在该断言 FAIL |
| P2-02 同一历史重复 400/409 口径 | **口径已闭合，测试未闭合** | 文档明确 payload>1=400、库内历史重复=409；`endpointErrStatus` 已将 `ErrRealmPreferredConflict` 映射 409；但无 API 级 409 契约测试（见 P2-02） |
| P2-03 405 缺 `Allow`、UI 无自动化 | **部分闭合** | `sourceEndpoints` 已设 `Allow: GET, PUT`，但 `TestEndpointAddPostDeprecated` 未断言该头；UI 改动仍无自动化测试且未在文档披露（见 P2-03） |
| P2-04 状态快照滞后 | **已闭合** | `G2-CURRENT-STATE.md` 首行快照已为 `5104a03` |

### 5.2 承接 `210b114` 首轮文档 P1

该 P1 要求同步 `G2-CURRENT-STATE.md` §3、`G2-ACCEPTANCE.md` §3 并把 Gateway 子系统行改为 `1/0/4/0/0`。本轮核查：

- Gateway 子系统行 **已改为 `0/1/4/0/0`**（合计 5，含 GW-05 PARTIAL），子系统总和 81；计数部分已修。
- `G2-CURRENT-STATE.md` §3 仍是旧值：`EP-P1-09`/`G0-REALM-P1-11`/`TP-03`/`GW-03`/`GW-05` 写 `OPEN_G2`，`GW-04`/`R-04`/`R-05` 写 `PARTIAL_PENDING_REVIEW`，与矩阵/§2 直接矛盾。
- `G2-ACCEPTANCE.md:99` 仍写 `R-04 为 PARTIAL_PENDING_REVIEW`，而矩阵为 `FIXED_PENDING_REVIEW`；`:98` 仍未给出 GW-03/GW-04/TP-03/R-05 的 `FIXED_PENDING_REVIEW` 状态。

→ **该文档 P1 未完全闭合**（详见 P1-01）。

## 6. Findings

### P1-01（文档，承接 210b114 首轮）现状文档状态表仍与矩阵矛盾

- 位置：`G2-CURRENT-STATE.md:71/75/76/77/78/79/81/82`；`G2-ACCEPTANCE.md:95-99`。
- 事实：§3 表头写「未关闭/待复核项（矩阵原样）」，但内容并非矩阵原样——U2 六项及 GW-03/GW-04/R-04/R-05 的状态均落后一轮。尤其矩阵 `GW-03`/`GW-04`/`R-04` 已为 `FIXED_PENDING_REVIEW`，现状表仍为 `OPEN_G2`/`PARTIAL`/`PARTIAL`。
- 影响：总计数（22/39/3/9/8）虽正确，但读者按 §3 或验收 §3 无法得到与矩阵一致的结论；第 2 轮关闭评审缺少可信的状态表。
- 修复：只改文档——把 §3 与验收 §3 的 U2 八行状态、关联提交、具名测试同步为矩阵值；`R-04` 改为 `FIXED_PENDING_REVIEW`，`GW-05` 保持 `PARTIAL_PENDING_REVIEW`。无需改代码。

### P2-01 矩阵 R-05 行仍引用已删除测试名与已被否定的「Transport 隔离」措辞

- 位置：`G2-FINDINGS-MATRIX.md:64`；相关注释 `internal/safehttp/safehttp.go:285-287`。
- 事实：矩阵仍写 `TestGuardCloneIsolatesClientAndKeepsPolicy`（`5104a03` 已重命名为 `TestGuardCloneCopiesOptionsAndIsolatesState`），说明仍为「Transport 隔离」；第 1 轮 P1-02 已判定该表述与实现不符（`Client()` 每次新建 Transport，指针断言恒真）。`safehttp.go` 注释也仍称「独立连接池」。
- 影响：关闭 R-05 时引用的证据名在仓库中不存在；措辞会再次误导后续复核。
- 修复：更新矩阵 R-05 的测试名与描述（改为「独立 Guard 实例 + Options 值拷贝 + 策略保留」），同步注释。

### P2-02 `Allow` 头与 409 映射缺少契约断言

- 位置：`internal/api/endpoint_post_deprecated_test.go:19-21`；`internal/api/endpoints.go:119`、`:361-362`。
- 事实：405 响应已带 `Allow: GET, PUT`，但测试仅断言状态码与错误码；`ErrRealmPreferredConflict → 409` 只有 Store 层测试，无 API 级请求断言。
- 影响：第 1 轮 P2-03「补 Allow 头与断言」只完成一半；400/409 口径虽有文档与代码，缺少端到端守护。
- 修复：在 `TestEndpointAddPostDeprecated` 增加 `rec.Header().Get("Allow")` 断言；补一条历史重复 preferred 的 API 409 用例（可复用 `TestEP_BATCH_RejectsHistoricalMultiplePreferred` 的建库步骤）。

### P2-03 UI 改动无自动化测试且未在文档披露

- 位置：`internal/api/web/index.html`（`86d47fc` 的 GET→追加→PUT 改造）；`U2-DECISIONS-AND-IMPLEMENTATION.md:41-45`。
- 事实：文档只写「UI：…」与「测试：`TestEndpointAddPostDeprecated`」，该测试覆盖服务端 405 与 API 批量 PUT，不覆盖浏览器端 JS；全部 U2 文档均未出现「UI 无自动化测试/仅代码审阅/待手工验收」的披露。
- 影响：读者会误以为 UI 改造已被测试覆盖；与第 1 轮报告的补充观察不符。
- 修复：在 U2 文档 §2.4 或 §3「未验证」如实注明「UI 改动无自动化测试，未做浏览器验收」，或补一次手工验收记录。

## 7. 可关闭清单建议（供两路合议）

| Finding | 建议 | 条件 |
|---|---|---|
| `G0-REALM-P1-11` | **可关闭** | 写前检测 + 409 + 反事实 a 成立；关闭记录引用 `5104a03` 与 `u2-named-tests.log` |
| `EP-P1-09` | **可关闭** | 零 caps 三断言、POST 405 + 批量 PUT、17 项重跑通过 |
| `TP-03` | **可关闭** | 同 Host 清 pin 与遗留空 `pin_host` 均被反事实 b/d 杀死 |
| `R-05` | **可关闭（先修 P2-01 文档）** | 装配测试 + 反事实 c 成立；矩阵测试名需同步 |
| `GW-03` / `GW-04` / `R-04` | **可关闭（先修 P1-01 文档）** | 本轮 8 项 gateway 具名复跑 PASS；首轮反事实未被推翻；矩阵行已 FIXED |
| `GW-05` | **不可关闭，维持 `PARTIAL_PENDING_REVIEW`** | 缺失逐跳状态仍回退 `PolicyFromContext`，fail-closed 未做 |

建议先做一个**纯文档补丁**（P1-01 + P2-01 + P2-02 断言 + P2-03 披露），再重跑 17 项具名测试即可归档；无需改生产代码。若按此关闭，预期计数为 `CLOSED=15`、`FIXED_PENDING_REVIEW=32`、`PARTIAL_PENDING_REVIEW=3`、`OPEN_G2=22`、`COVERED=9`（合计 81）——但**本轮不代替合议做状态流转**。

## 8. 附录

### 8.1 复现命令

```bash
cd /opt/data/cache/scratch/3.5.27-impl
export PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH
export GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache
export GOTOOLCHAIN=local GOFLAGS=-buildvcs=false

sha256sum docs/evidence/3.5.28/g2/logs/u2-{gate,named-tests}.log
git status --porcelain -uall

go test ./internal/store -run '^(TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus|TestEP_BATCH_RejectsHistoricalMultiplePreferred|TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite|TestSetSourceTrustedSameHostRecheckClearsPin|TestSetSourceTrustedRecordsHost)$' -count=1 -v
go test ./internal/safehttp -run '^TestGuardCloneCopiesOptionsAndIsolatesState$' -count=1 -v
go test ./internal/api -run '^TestEndpointAddPostDeprecated$' -count=1 -v
go test ./internal/api -run '^TestT102_(EndpointQuotaAPI400|DuplicateOriginAPI400)$' -count=1 -v
go test ./internal/gateway -run '^(TestTokenGuardNilUsesIndependentClone|TestR02_NoReauthSkipsTokenFetch|TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch|TestGW03_CandidateHTTPSResolverCapabilityFailsClosed|TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP|TestR04_OfficialToCDNStripsCookie|TestR04_BackToOfficialStripsCookie|TestR04_TokenCrossOriginRedirectRejected)$' -count=1 -v
go test ./internal/store ./internal/api -count=1

go test -overlay /tmp/u2-r2/cf/overlay-a_preferred.json ./internal/store -run '^TestEP_BATCH_RejectsHistoricalMultiplePreferred$' -count=1 -v
go test -overlay /tmp/u2-r2/cf/overlay-b_tp03.json ./internal/store -run '^TestSetSourceTrustedSameHostRecheckClearsPin$' -count=1 -v
go test -overlay /tmp/u2-r2/cf/overlay-c_guard.json ./internal/gateway -run '^TestTokenGuardNilUsesIndependentClone$' -count=1 -v
go test -overlay /tmp/u2-r2/cf/overlay-d_idem.json ./internal/store -run '^TestSetSourceTrustedSameHostRecheckClearsPin$' -count=1 -v
```

### 8.2 本轮产物 SHA-256

| 文件 | SHA-256 |
|---|---|
| `/tmp/u2-r2/named-store.log` | `f9147c9628ae6721e8f72928eb4977f8f12e848234ead336cefdbc4558943abb` |
| `/tmp/u2-r2/named-safehttp.log` | `23e2ec1e351f8934ef2947e472a3fcd54b0f34e9dbb503f97910cb6820bd9ca5` |
| `/tmp/u2-r2/named-api1.log` | `5ab956d18991e19b72071f250277ba494f4d84d90bd69dd08102db0dbf8407ae` |
| `/tmp/u2-r2/named-api2.log` | `1a8fe3a6b47244449a23324a7f75edf55ad7c5fd119df075ec6fbec821d8d046` |
| `/tmp/u2-r2/named-gateway.log` | `71a9637bbf144f6c7890cbd0b078a910028f1ff804c04deb4cba4588dace73ac` |
| `/tmp/u2-r2/store-api.log` | `37b3619ca507e0264843923b81a79ddd747b807d8cc717dd397a7010510710d6` |
| `/tmp/u2-r2/cf-a.log` | `1103defc4e2fc3c8975043966293bd2c177cb2dabc85fbeb5fac4fd2fa1ee4f6` |
| `/tmp/u2-r2/cf-b.log` | `f52dc46b95b52a7c725b76080cac7df0ca1eac717bb6801e3a848ff63ae83d72` |
| `/tmp/u2-r2/cf-c.log` | `9562433955ee987e0e85e6b1d45bdfa0b0d13a185f1c67d70e480cc0e9f7ceb4` |
| `/tmp/u2-r2/cf-d.log` | `b5773b2b3455275f963daffe8c22a469ea9584f960cf3769cdaa6962a7ce62f5` |

仓库未新增/修改任何文件；复核前后 HEAD 均为 `cdc1955`，`git status --porcelain -uall` 为空。
