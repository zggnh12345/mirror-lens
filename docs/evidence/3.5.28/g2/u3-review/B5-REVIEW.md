# U3 批 5 独立复核报告（B5-REVIEW）

- 复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.28-g2`，**固定快照 `51493f62a80940758f705e3259db8078f0da6c98`**（tree `3120bd83f3924b5c2b91fa37d3dce970b6a7d460`，提交说明 `fix(3.5.28): U3 batch 5 registry hop state fail closed`）。
- 复核性质：只读。未提交、未推送、未改仓库代码；全部测试与变异在仓库外副本 `u3-review/snapshot-51493f6`、`u3-review/mutant-51493f6`、`u3-review/mutant-literal-51493f6` 中进行（由 `git archive 51493f6` 生成）。
- 快照隔离：初始 `git status --short` 显示后续未提交改动 `M internal/store/{endpoint_batch,endpoints,host,hostcaps,merge,policy,store}.go`、`?? internal/store/realm_p2_05_test.go`。这些改动**未计入**本次复核；干净快照由 `git archive` 从指定提交导出，不受工作树污染。复核收尾时仓库 HEAD 被并发推进到 `0add1cf`（U3 批 6，以 `51493f6` 为父），工作树另有一批 `internal/api`/`internal/store` 未提交改动；本复核仍固定于 `51493f6` 的归档快照，未受影响。
- 范围：GW-05（`registryAuthTransport.RoundTrip` 逐跳状态 fail-closed、Initial 空 Policy/Snapshot、no-reauth 短路）、25 处旧测试夹具迁移、台账状态与计数。
- 证据基线：`u3-audit/AUDIT-GATEWAY-BATCH.md` §1（SHA-256 `efba2669f071914795f2c1c02ddfdfefb2bfdaa97691d94759b9cfbd3b8e8f35`）；快照内 `G2-FINDINGS-MATRIX.md`（`2316514584a373ca0340856ed864a851a833150c0e14ec4d2fd20301d93b191c`）、`G2-CURRENT-STATE.md`（`74a7a76aad5dab95665761c9339f2380c15bf0ed8360b3d306a06ab7d05115a3`）。

## 1. 结论

**Verdict：PASS（P0=0 / P1=0 / P2=0）**

五项核验全部满足：①diff 生产改动仅在 `registryprivate.go`，测试改动仅补 Initial 逐跳状态；②整包 `go test ./internal/gateway -count=1` 与 GW-05 两条具名测试实跑 PASS；③复核人自建反事实变异使 `TestGW05_MissingHopStateFailsClosed` FAIL；④R02 no-reauth 测试仍 PASS 且短路顺序未变；⑤台账状态与计数逐行重算一致。建议由所有者/主控按治理流程将 `GW-05` 转 `CLOSED`（清单见 §8）。

## 2. 核验 ①：diff 范围

`git diff --numstat 51493f6^ 51493f6`：14 文件，+140/−40。

| 类别 | 文件 | 性质 |
|---|---|---|
| 生产（唯一） | `internal/gateway/registryprivate.go`（+22/−7） | 仅收紧 `RoundTrip` 入口 |
| 测试（新增） | `internal/gateway/gw05_test.go`（+84） | `withInitialHopStateForTest` helper + 两条具名测试 |
| 测试（夹具） | `d3_cross_origin_observation_test.go`(3)、`g2_redirect_test.go`(3)、`gw04_binding_test.go`(1)、`privateauth_test.go`(3)、`redirect_c2_test.go`(1)、`redirect_policy_test.go`(5)、`registryauth_test.go`(7)、`tokencache_reuse_test.go`(2) | **8 文件共 25 处** `v2auth.WithPolicy(...)` → `withInitialHopStateForTest(...)`，仅补 Initial 状态，无断言放宽/删除 |
| 文档 | `G2-ACCEPTANCE.md`、`G2-CURRENT-STATE.md`、`G2-FINDINGS-MATRIX.md`、`G2-LEDGER.md` | 状态、计数、批次登记 |

生产改动的具体语义（`registryprivate.go:197-231`）：`IsRegistryRequest` 之后，`RedirectHopStateFromContext` 缺失 → `metrics.AuthIdentityMissing()` + 503 `auth_policy_missing`；`st.Validate()` 失败同样 503；`Stage()==Initial` 时追加 `Policy()`/`Snapshot()` 必须均存在，否则 503；`st.NoReauth()` 短路仍位于 `v2auth.PolicyFromContext()` **之前**。未改 Context key、分类/allowlist、事务、装配、no-reauth 语义、Redirect D1–D4，未改 `v2auth.WithPolicy` 生产语义。生产路径 `ServeRegistry` 虽先打 `WithRegistry` 标记，但全部 7 处上游打开点均经 `withRegistryPolicy`（`gateway.go:1045-1055`）写入带 Policy+Snapshot 的 Initial 状态，无生产侧 503 回归。

## 3. 核验 ②：整包与具名测试实跑

环境：Go `go1.27.3 linux/amd64`，`GOMODCACHE=/opt/data/cache/scratch/g0-gopath/pkg/mod`，`GOFLAGS=-buildvcs=false`；全部在干净快照内执行。

| 命令 | 结果 | 日志 SHA-256 |
|---|---|---|
| `go test ./internal/gateway -count=1` | `ok ... 115.491s`，RC=0 | `1feaf2eb4c7aca769e9c230c08d17700fd467cc98e456928c4e048e169511094` |
| `go test ./internal/gateway -run '^TestGW05_' -count=1 -v` | 2/2 PASS：`TestGW05_MissingHopStateFailsClosed`、`TestGW05_InitialWithoutPolicyFailsClosed`，RC=0 | `1099c592c6c57e228c19e2e976fb53f5e8ffb6b02b39421e6244837f04dcdec1` |

具名测试断言：缺状态场景返回 503 + `X-ML-Auth-Error: auth_policy_missing`，且 `up.lastAuthRead()/tokenAuthRead()` 为空（未取 Token）；Initial 无 Policy/Snapshot 场景即使旧 `WithPolicy` 有策略仍 503。测试文件 SHA-256 `7f876ee62aec3913f369ba7961bb8ea531f4b4e653103a6d22d2506d2feb052a`，生产文件 SHA-256 `fcdf1babd9a58a71af5478a31b4cdbab5ac969bb91f9ea479ad2c5e78bd82b3f`。

## 4. 核验 ③：复核人反向变异

副本 `mutant-51493f6`：将 `RoundTrip` 恢复为修复前语义——删除“缺状态即拒绝”分支，并把 `st.Validate()` 与 Initial 策略检查包进 `if ok`，使缺状态回落到 `PolicyFromContext()`（与审计 §② 描述的旧行为一致）。

| 命令 | 结果 | 日志 SHA-256 |
|---|---|---|
| `go test ./internal/gateway -run '^TestGW05_' -count=1 -v` | **`TestGW05_MissingHopStateFailsClosed` FAIL**（`gw05_test.go:57: tls: first record does not look like a TLS handshake`，RC=1）；`TestGW05_InitialWithoutPolicyFailsClosed` 仍 PASS | `cac70698c78101a9fa7de3843f8e4975c5e01d0eff3cc2bba4afbe179c8b6769` |
| `go test ./internal/gateway -run '^TestGW05_MissingHopStateFailsClosed$' -count=1` | FAIL，RC=1 | `a0bf75817a4f4692243f0393c824f5b016af27575bd6486d61ef93e0d1b15612` |

结论：删除缺状态拒绝语义后具名测试**必须 FAIL** 的要求成立，分支为 load-bearing。补充口径：若仅字面删掉 `if !ok { return 503 }` 而保留无条件的 `st.Validate()`（`mutant-literal-51493f6`），测试仍 PASS（日志 `e7b4e0d89248640b265b030b344d80bef5b0fb502aabbc8edce85f72a65b510a`），因为零值 `RedirectHopState{}` 的 `Validate()` 返回“未知重定向阶段”，同样 503；这是纵深防御，不算缺陷，也不削弱上述反事实结论。

## 5. 核验 ④：R02 no-reauth 短路

| 命令 | 结果 | 日志 SHA-256 |
|---|---|---|
| `go test ./internal/gateway -run '^TestR02_NoReauthSkipsTokenFetch$' -count=1 -v` | PASS，RC=0 | `1dca340b653191a4dc6407fe1d05d6d77eead03c1d117081f5ad8f798670158b` |
| `go test ./internal/gateway -run 'NoReauth' -count=1 -v` | 3/3 PASS：`TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`、`TestR02_NoReauthSkipsTokenFetch`、`TestPrivateAuthNoReauthAfterCrossHostRedirect` | `7dd485adb3cddf7f917d423051a5337db4092e58e813239aa547794f3f6e21ca` |

代码顺序确认：`st.NoReauth()` 分支在 `v2auth.PolicyFromContext()` 之前；R02 夹具用 Redirect/CDN 状态（`WithNoReauth().WithCleared().WithBasis(legacyCDN)`），断言仅一次匿名上游请求、不取 Token、Token 缓存 0 条，收紧后仍成立。

## 6. 核验 ⑤：台账状态与计数一致

脚本逐行重算快照内 `G2-FINDINGS-MATRIX.md` 三张表，与 `G2-CURRENT-STATE.md` §2 完全一致：

| 状态 | 矩阵实算 | §2 |
|---|---:|---:|
| OPEN_G2 | 15 | 15 |
| FIXED_PENDING_REVIEW | 42 | 42 |
| PARTIAL_PENDING_REVIEW | 2 | 2 |
| COVERED_BY_P0_POTENTIAL | 7 | 7 |
| CLOSED | 15 | 15 |
| 合计 | 81 | 81 |

子系统逐行一致：Gateway策略 `0/0/3/0/2`（GW-01/02/05 为 FIXED，GW-03/04 为 CLOSED）。`GW-05` 在矩阵与 §3 均为 `FIXED_PENDING_REVIEW`、修复提交 `e299109`、具名测试三条已列、标注“待独立复核”；`G2-ACCEPTANCE.md` §3 改为“已在 U3 批 5 修复，待独立复核”；`G2-LEDGER.md` 新增第 40 行登记本批（含 25 处夹具迁移、变异 FAIL）。`G2-LEDGER.md` 第 35 行“22/32/3/9/15”经核对为 U2 关闭时点 `2a4d601` 的历史计数，非陈旧不一致。关闭后应改为 FIXED 41 / CLOSED 16（总数 81），本次只读未改。

## 7. 观察（非 finding）

1. 台账所列修复提交 `e299109` 与本次固定快照 `51493f6` 是同父（`4d8feb0`）兄弟提交，代码树完全相同；仅 2 个文档文件不同（`e299109` 中写“本次待生成”，`51493f6` 回填为 `e299109`）。台账哈希引用准确，复核以任务指定的 `51493f6` 为准。
2. 字面删除单个 `if !ok` 块仍 PASS（见 §4），因零值 `Validate()` 提供同等 503 兜底；属纵深防御，不是测试漏检。
3. 未跑全仓门禁、`-race`、容器构建；未验证远端推送状态；未复核其它 finding 的实质实现。

## 8. 可关闭清单

1. **`GW-05`** —— `RoundTrip` 缺逐跳状态 / Initial 空 Policy 或 Snapshot 均 503 `auth_policy_missing` fail-closed；no-reauth 短路仍在 `PolicyFromContext()` 之前；两条具名测试 PASS；反事实变异 FAIL；25 处旧夹具已补 Initial 状态；台账一致。

关闭前置：由所有者/主控按治理流程把 `GW-05` 状态从 `FIXED_PENDING_REVIEW` 转 `CLOSED`，并把计数 FIXED 42→41、CLOSED 15→16（总数 81 不变）。无需代码返工。本清单不外溢为其它 finding 关闭。

## 9. 报告哈希

报告 SHA-256 见同目录 `B5-REVIEW.sha256`（按文件二进制字节计算）。证据日志见 `u3-review/logs/B5-*.log`。
