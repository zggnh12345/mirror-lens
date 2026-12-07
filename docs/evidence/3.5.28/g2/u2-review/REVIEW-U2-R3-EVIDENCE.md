# U2 第 3 轮独立【证据与验收】收尾复核（1748804 / c51f21c）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 代码 HEAD：`1748804e2bea3a2bd27c6ed69f3efdb1cc9cc35e`
- 文档 HEAD：`c51f21cd07d258f4e4c81db9377f6650327e9fc6`（父提交 `1748804`）
- 方式：只读。仅 `git log/status/ls-files`、`sha256sum`、`go test`；重跑输出写 `/tmp/u2-r3/`，仓库零修改
- 环境：`go1.27.3 linux/amd64`，`GOTOOLCHAIN=local`，`GOFLAGS=-buildvcs=false`
- 复核日期：2026-12-08（CST）
- 结论：**PASS**
- 计数：**P0 = 0，P1 = 0，P2 = 0**

> 第 2 轮唯一阻断项（文档台账 P1）已闭环；`Allow` 断言、API 409 契约测试、UI 无自动化披露均已落地。残余仅第 2 轮报告列出的文档/测试补齐项，本轮实测全部成立。

---

## 1. 日志 SHA / HEAD / EXIT

| 日志 | 实测 SHA-256 | 任务/U2 文档声明 | HEAD 行 | 结果 |
|---|---|---|---|---|
| `logs/u2-gate.log` | `0f81040378a1cd269bbb5b2082742578e133797d08a310791177a1769db44643` | 同值 | `1748804…`（首、尾各 1 次） | **一致** |
| `logs/u2-named-tests.log` | `60d40c27721ebe156f6fc110ac9f774fad9606f4a3d7041380fc566bf08072a1` | 同值 | `1748804…`（首、尾各 1 次） | **一致** |

- gate：恰好 **6** 行 `EXIT: 0`（gofmt / `git diff --check` / build / vet / `go test ./...` / `-race`），无任何非 0 EXIT，全文 **0** 处 `FAIL`，末行 `DONE HEAD=1748804…`。
- 具名：5 条命令全部 `EXIT: 0`，顶层 `--- PASS` 恰好 **18** 条，`SKIP=0`、`FAIL=0`，末行 `PASS_COUNT=18`。
- 与 `U2-DECISIONS-AND-IMPLEMENTATION.md:71-72` 及 `G2-LEDGER.md` batch 33 的 SHA/HEAD/计数逐字一致，未见篡改迹象。

## 2. 独立重跑具名 18 项（输出仅 `/tmp/u2-r3/`）

| 命令 | 结果 |
|---|---|
| store 5 项（`TestEP_BATCH_MissingCaps…`、`TestEP_BATCH_RejectsHistorical…`、`TestEP_SetPreferredRejects…`、`TestSetSourceTrustedSameHost…`、`TestSetSourceTrustedRecordsHost`） | 5/5 PASS，EXIT 0 |
| `internal/safehttp` `TestGuardCloneCopiesOptionsAndIsolatesState` | 1/1 PASS，EXIT 0 |
| `internal/api` `TestEndpointAddPostDeprecated`、`TestEndpointBatchHistoricalPreferredConflict409` | 2/2 PASS，EXIT 0 |
| `internal/api` `TestT102_(EndpointQuotaAPI400\|DuplicateOriginAPI400)` | 2/2 PASS，EXIT 0 |
| `internal/gateway` 8 项（TokenGuard / R02 / RegistryAuthHopState / GW03 / GW04 / R04×3） | 8/8 PASS，EXIT 0 |
| **合计** | **18/18 PASS，0 SKIP，0 FAIL** |

原始输出：`/tmp/u2-r3/{store,safehttp,api1,api2,gateway}.log`。重跑前后 `git status --porcelain -uall` 均为空（0 行）。

## 3. 文档一致性

| 检查项 | 结论 | 依据 |
|---|---|---|
| `G2-CURRENT-STATE.md` §3 八行 | **一致** | `G0-REALM-P1-11`/`EP-P1-09`/`TP-03`/`R-05`/`GW-03`/`GW-04`/`R-04` 均 `FIXED_PENDING_REVIEW`，`GW-05` 为 `PARTIAL_PENDING_REVIEW`，与矩阵逐项相同 |
| `G2-ACCEPTANCE.md` §3 | **一致** | `GW-05` 仍 PARTIAL；`GW-03/GW-04/TP-03/R-05` 已 FIXED；`R-04` 明确 `FIXED_PENDING_REVIEW`；`EP-P1-09` 已 FIXED；P1-11 已 FIXED |
| 矩阵 `R-05` 行 | **一致** | `G2-FINDINGS-MATRIX.md:64` 已改为 `TestGuardCloneCopiesOptionsAndIsolatesState、TestTokenGuardNilUsesIndependentClone` + 「选项复制不共享；装配层可测」；状态 `FIXED_PENDING_REVIEW` |
| 405 `Allow` 断言 | **已落地** | `internal/api/endpoint_post_deprecated_test.go:23-24` 断言 `Allow` 同时含 `GET`、`PUT` |
| API 409 契约测试 | **已落地** | `TestEndpointBatchHistoricalPreferredConflict409`（同文件 `:67`）断言 409 且 body 含 `realm_preferred_conflict` |
| UI 无自动化披露 | **已落地** | `U2-DECISIONS-AND-IMPLEMENTATION.md:114`「UI 改动仅经批量接口契约测试覆盖，无浏览器级自动化」 |
| `u2-audit` 归档 | **已归档** | 三份均在版本库；SHA 与第 2 轮记录一致：REALM `bae70b2c…09498`、ENDPOINT `45bcac7c…349ac`、GATEWAY `57db7f98…f9cdb` |

## 4. 台账计数

程序化解析 `G2-FINDINGS-MATRIX.md` 末列：**81** 个数据行、**81** 个唯一 ID。

| 状态 | 实测 | 文档声明 |
|---|---:|---:|
| OPEN_G2 | 22 | 22 |
| FIXED_PENDING_REVIEW | 39 | 39 |
| PARTIAL_PENDING_REVIEW | 3 | 3 |
| COVERED_BY_P0_POTENTIAL | 9 | 9 |
| CLOSED | 8 | 8 |
| **合计** | **81** | **81** |

- 分节 7 / 49 / 25 = 81，与表头 `P0（7）/P1（49）/P2（25）` 一致。
- `CLOSED=8` 仍为 `EP-P2-01`～`04`、`R-03`、`R-06`、`R-07`、`R-13`，无 U2 七项混入。
- 待关闭七项（`P1-11`、`EP-P1-09`、`TP-03`、`R-05`、`GW-03`、`GW-04`、`R-04`）均为 `FIXED_PENDING_REVIEW`，**未提前 CLOSED**；`GW-05` 维持 `PARTIAL_PENDING_REVIEW`。

## 5. 可关闭清单

| Finding | 建议 | 依据 |
|---|---|---|
| `G0-REALM-P1-11`（P1-11） | **可关闭** | 写前唯一性检测 + 历史重复 409；API 409 契约测试本轮 PASS |
| `EP-P1-09` | **可关闭** | 零 caps `skipped_no_caps`；POST 405 `Allow: GET, PUT` 有断言；批量 PUT 用例 PASS |
| `TP-03` | **可关闭** | 同 Host/遗留空 `pin_host` 清 pin 断言；`TestSetSourceTrustedSameHostRecheckClearsPin` 本轮 PASS |
| `R-05` | **可关闭** | 选项拷贝/状态隔离 + nil 装配测试 PASS；矩阵测试名已同步 |
| `GW-03` | **可关闭** | `TestGW03_CandidateHTTPSResolverCapabilityFailsClosed` 本轮 PASS |
| `GW-04` | **可关闭** | `TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP`（5 子项）本轮 PASS |
| `R-04` | **可关闭** | 三条跨 Origin 清 Cookie 测试本轮 PASS |
| `GW-05` | **维持 `PARTIAL_PENDING_REVIEW`** | 缺失逐跳状态仍回退 `PolicyFromContext`，fail-closed 未做 |

## 6. 附录：复现命令

```bash
cd /opt/data/cache/scratch/3.5.27-impl
export PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH
export GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache
export GOTOOLCHAIN=local GOFLAGS=-buildvcs=false

sha256sum docs/evidence/3.5.28/g2/logs/u2-{gate,named-tests}.log
git status --porcelain -uall

go test ./internal/store -run '^(TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus|TestEP_BATCH_RejectsHistoricalMultiplePreferred|TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite|TestSetSourceTrustedSameHostRecheckClearsPin|TestSetSourceTrustedRecordsHost)$' -count=1 -v
go test ./internal/safehttp -run '^TestGuardCloneCopiesOptionsAndIsolatesState$' -count=1 -v
go test ./internal/api -run '^TestEndpoint(AddPostDeprecated|BatchHistoricalPreferredConflict409)$' -count=1 -v
go test ./internal/api -run '^TestT102_(EndpointQuotaAPI400|DuplicateOriginAPI400)$' -count=1 -v
go test ./internal/gateway -run '^(TestTokenGuardNilUsesIndependentClone|TestR02_NoReauthSkipsTokenFetch|TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch|TestGW03_CandidateHTTPSResolverCapabilityFailsClosed|TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP|TestR04_OfficialToCDNStripsCookie|TestR04_BackToOfficialStripsCookie|TestR04_TokenCrossOriginRedirectRejected)$' -count=1 -v
```

本轮重跑日志 SHA-256：

| 文件 | SHA-256 |
|---|---|
| `/tmp/u2-r3/store.log` | `62951f716689309295a96a3775c9f68e7263b0b92cbc374ed73eabf07a4d34d5` |
| `/tmp/u2-r3/safehttp.log` | `23e2ec1e351f8934ef2947e472a3fcd54b0f34e9dbb503f97910cb6820bd9ca5` |
| `/tmp/u2-r3/api1.log` | `19e262e6492e8d491b6c0c4662c10ca88588c2f79f9ffdfa33c7a0dc50a1b40e` |
| `/tmp/u2-r3/api2.log` | `e2f232b1769350f0fe34eead96fbe0b91ce6c93ac9c7eb3a11ae27f9cb0b1f55` |
| `/tmp/u2-r3/gateway.log` | `aaf10efc01054ced8e6e1471b8b1ed6aa5b231a6aed18d1f9420dd161d52f182` |

仓库未新增/修改任何文件；复核前后工作树 `git status --porcelain -uall` 为空。
