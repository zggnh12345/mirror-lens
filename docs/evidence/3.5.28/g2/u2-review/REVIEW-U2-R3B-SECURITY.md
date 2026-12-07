# REVIEW-U2-R3B-SECURITY — 3.5.28 G2 U2 第 3b 轮定向安全复核

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`；分支 `feat/3.5.28-g2`
- 代码 HEAD：`7214b5f`（`test(3.5.28): cover pending/stale pin recheck states`）
- 文档 HEAD：`b741dbe`（`docs(3.5.28): record U2 round-3 fixes and evidence`）
- 上轮报告：`/opt/data/cache/scratch/u2-review/r3-security/REVIEW-U2-R3-SECURITY.md`
- 方式：只读。主仓库零写入（复核前后 `git status --porcelain` 均为空）；
  变异在仓库外 `git clone --local` 副本
  `/opt/data/cache/scratch/u2-review/r3b-security/work-mut/` 执行，输出写 `/tmp`。
- 复核时间：2026-12-08（CST）

## 结论

**verdict = PASS**

- P0 = 0
- P1 = 0
- P2 = 0
- P3 = 0

上轮唯一阻塞项 TP-03（新用例写成 `needs_reconfirmation` 而非 `pending`）已在
`7214b5f` 闭合：用例现循环覆盖 `pending` / `stale` / `needs_reconfirmation`，断言
旧 IP 清空且状态转为 `needs_reconfirmation`；指定的“删除 confirmed 判定”变异
可稳定杀死。门禁与具名日志的 HEAD、条数、SHA-256 均与任务给定值一致。

## 1. 差异范围与用例内容

### 1.1 范围

`git diff --name-status 1748804 7214b5f`：

```text
M internal/store/relay_pin_test.go
M docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md
M docs/evidence/3.5.28/g2/G2-CURRENT-STATE.md
M docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md
M docs/evidence/3.5.28/g2/G2-LEDGER.md
M docs/evidence/3.5.28/g2/U2-DECISIONS-AND-IMPLEMENTATION.md
M docs/evidence/3.5.28/g2/logs/u2-gate.log
M docs/evidence/3.5.28/g2/logs/u2-named-tests.log
```

- `internal/` 下仅 `internal/store/relay_pin_test.go` 一个文件，**生产代码 0 改动**；
  任务所述“仅改测试”在代码层面成立，该提交同时更新了证据文档与日志（非阻塞）。
- `git diff 7214b5f b741dbe -- internal/` 为空：文档 HEAD `b741dbe` 的代码与
  `7214b5f` 完全一致，本轮日志声称的 HEAD=`7214b5f` 与实际代码一致。

### 1.2 用例覆盖 pending 与 stale

`internal/store/relay_pin_test.go:120-134`：

```go
for _, state := range []string{"pending", "stale", "needs_reconfirmation"} {
    ... UPDATE sources SET pin_ipv4='3.3.3.3', pin_confirmed_at=0, pin_state=? ...
    if ok, err := st.SetSourceTrusted(id, true); err != nil || !ok { ... }
    list, _ = st.ListTrustedRelays()
    if list[0].PinIPv4 != "" || list[0].PinState != "needs_reconfirmation" {
        t.Fatalf("%s 旧 IP 必须被重勾清空，得到 %+v", state, list[0])
    }
}
```

- 三状态循环，含任务缺失的 `pending` 与 `stale`；断言 `PinIPv4 == ""` 且
  `PinState == "needs_reconfirmation"`。
- 失败信息用 `%s` 带入当前状态，不再出现“pending 文案 / needs_reconfirmation 实测”
  的不一致（上轮 P2 的文案问题一并消除）。

## 2. 变异验证

副本：`/opt/data/cache/scratch/u2-review/r3b-security/work-mut`（HEAD `7214b5f`）。

- 基线（未变异）：
  `go test ./internal/store -run '^TestSetSourceTrustedSameHostRecheckClearsPin$' -v`
  **EXIT 0，PASS**（`/tmp/r3b-baseline.log`）。
- 变异：`internal/store/trusted.go:172` 删除
  ` && state == "confirmed" && confirmedAt != 0`，条件变为
  `if trusted != 0 && strings.EqualFold(cur, want) {`。
- 变异后：**EXIT 1，FAIL（已杀死）**（`/tmp/r3b-mut.log`）：

```text
--- FAIL: TestSetSourceTrustedSameHostRecheckClearsPin (0.03s)
    relay_pin_test.go:132: pending 旧 IP 必须被重勾清空，得到
    {... PinIPv4:3.3.3.3 PinState:pending PinConfirmedAt:0 ...}
```

失败发生在循环首个状态 `pending`，说明该用例直接锁住了 `pinUsable` 会放行的
`pending`/`stale` 路径（`internal/gateway/pin.go:68-80`），上轮 P2-02A 的
“豁免 pending/stale 变异无法杀死”缺口已消除。

- 还原：`git checkout -- internal/store/trusted.go`；副本
  `git status --porcelain` 为空，HEAD 仍为 `7214b5f`。
- 主仓库 `/opt/data/cache/scratch/3.5.27-impl` 复核前后 `git status --porcelain`
  均为空（零写入）。

## 3. 日志与哈希

`docs/evidence/3.5.28/g2/logs/`（文档 HEAD `b741dbe`）：

| 日志 | HEAD | 结果 | SHA-256 |
|---|---|---|---|
| `u2-gate.log` | `7214b5fa93e79e727f7a73bca253abc9924df85c` | 6 项 `EXIT: 0`，0 个 FAIL | `7988a5d1d84a2385bcac64f083f49a1c4313c59affcaccb43422ccac514d78b7` |
| `u2-named-tests.log` | `7214b5fa93e79e727f7a73bca253abc9924df85c` | 18/18 PASS（`PASS_COUNT=18`），0 个 FAIL | `5fde1f5c58effb499f99ed6978718df6a0cff033769419dd4221f4834819196a` |

- 两个 SHA-256 与任务给定值逐字符一致。
- 门禁 6 项：`gofmt -l .`、`git diff --check`、`go build ./...`、`go vet ./...`、
  `go test ./... -count=1`、`go test ./internal/store ./internal/safehttp
  ./internal/redirecttrust -race -count=1`，均为 `EXIT: 0`。
- 具名 18 项均为顶层测试 PASS（`TestGW04_*` 的 5 个子项另计，不计入 18）；
  含 `TestSetSourceTrustedSameHostRecheckClearsPin`、`TestTokenGuardNilUsesIndependentClone`、
  `TestEndpointAddPostDeprecated`、`TestEndpointBatchHistoricalPreferredConflict409`、
  `TestGW03_*`、`TestGW04_*`、`TestR04_*`。

## 4. 可关闭清单

本轮仅测试与证据变化，生产代码与 `1748804` 完全一致；上轮对其余各项的实测结论
（变异可杀死、具名测试通过、范围无 Schema/依赖变更）继续有效。

| 项 | 建议 | 依据 |
|---|---|---|
| G0-REALM-P1-11 | **可关闭** | 写前唯一性检测/事务/409 未改动；全量门禁 EXIT 0 |
| EP-P1-09 | **可关闭** | 405 `Allow: GET, PUT` 断言与零 caps 语义未改动，具名通过 |
| TP-03 | **可关闭** | 本报告 §1–§2：pending/stale/needs_reconfirmation 覆盖，M1 变异 FAIL |
| R-05 | **可关闭** | `Gateway.tokenGuard` 装配未改动；`TestTokenGuardNilUsesIndependentClone` PASS |
| GW-03 | **可关闭** | 未改动；`TestGW03_CandidateHTTPSResolverCapabilityFailsClosed` PASS |
| GW-04 | **可关闭** | 未改动；`TestGW04_*`（含 5 子项）PASS |
| R-04 | **可关闭** | 未改动；`TestR04_*` 3 项 PASS |
| GW-05 | **维持 PARTIAL** | 缺失逐跳状态仍回落 `PolicyFromContext`，fail-closed 未实施；文档如实标 PARTIAL |

建议随关闭动作将上述 7 项在 `G2-LEDGER.md` / `G2-CURRENT-STATE.md` /
`G2-FINDINGS-MATRIX.md` 由 `FIXED_PENDING_REVIEW` 更新为 `CLOSED`；GW-05 保持
`PARTIAL_PENDING_REVIEW`。本次为只读复核，未改任何文件。

## 5. 复现

```bash
cd /opt/data/cache/scratch/3.5.27-impl
git diff --name-status 1748804 7214b5f
git diff --name-status 7214b5f b741dbe -- internal/   # 空
sed -n '120,134p' internal/store/relay_pin_test.go
sha256sum docs/evidence/3.5.28/g2/logs/u2-gate.log \
          docs/evidence/3.5.28/g2/logs/u2-named-tests.log
grep -c '^EXIT: 0' docs/evidence/3.5.28/g2/logs/u2-gate.log   # 6
grep '^PASS_COUNT=' docs/evidence/3.5.28/g2/logs/u2-named-tests.log  # 18

# 变异（仓库外副本）
cd /opt/data/cache/scratch/u2-review/r3b-security/work-mut
go test ./internal/store -count=1 -run '^TestSetSourceTrustedSameHostRecheckClearsPin$' -v  # PASS
# 删除 internal/store/trusted.go:172 的 ' && state == "confirmed" && confirmedAt != 0'
go test ./internal/store -count=1 -run '^TestSetSourceTrustedSameHostRecheckClearsPin$' -v  # FAIL
git checkout -- internal/store/trusted.go && git status --porcelain  # 空
```
