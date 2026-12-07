# REVIEW-C2-EVIDENCE-R3 — Mirror Lens 3.5.28 G2-C2 第三轮独立证据与验收复核

- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 代码 SHA：`e2789f655d8ef466ca41d01f8819953bca5075af`（R2-P1-01 修复提交）
- 文档 HEAD：`77e31fae340e79d9367e09d8bea81cabd53c45ba`（仅 docs；工作区实测 HEAD）
- 方式：只读；仓库零修改、无 commit/push/tag；独立复跑日志与报告只写仓库外 `/opt/data/cache/scratch/c2-review-r3/`
- 环境：`PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`、`TMPDIR=/tmp`
- 复核日期：2026-12-07（CST）
- 复核对象：仅 R2-P1-01（链测试夹具未按生产形态预置 Initial hop，导致“每跳新建链”退化仍全 PASS）；不扩大到 C3/C/External allowlist

## 结论

**verdict = PASS**

- P0 = 0
- P1 = 0
- P2 = 0
- 非阻塞观察 O-R3-01：`C2-HOP-CLASSIFICATION.md:4` 页首仍把 `91573b7` 写作“当前代码/测试基线”，而同文件 §3.2（`:110-117`）已记录 `e2789f6` 为第二轮修复；属历史页首未同步，不影响 R2-P1-01 闭环与 R-03 判定（处理方式参照 O-R2-01，不计 finding）。

**R2-P1-01 判定：已实质闭环。** `e2789f6` 只改两个测试文件（+25/−5，零生产代码），按 `withRegistryPolicy` 生产形态预置 `Initial`/hop 0/Policy+Snapshot，并在两处链测试的第二跳 `applyRedirectPolicy` **之前**用 `RedirectChainStateFromContext` 断言读回首跳 `Redirect`/hop 1 状态；独立重跑“每跳新建链”反事实后，两项测试均 FAIL、进程非零退出，而仓库未被修改。

**R-03 建议：可在 C2 范围转 `CLOSED`。** 关闭范围仅含 O/A/disabled/retired/Unknown 分类、A 目标快照写回、O 初始官方快照恢复、B legacy no-reauth/cleared 与失败关闭；C/External allowlist 仍归 `R-06`/C3，`R-06` 保持 `OPEN_G2`，不新增 R-03a/b。本次复核本身不修改任何状态文件，状态登记由主控在复核后按流程更新。

---

## 1. 提交边界：e2789f6 零生产代码，77e31fa 仅 docs

```text
$ git show --stat e2789f6
e2789f655d8ef466ca41d01f8819953bca5075af
 internal/gateway/g2_redirect_test.go | 14 +++++++++++---
 internal/gateway/redirect_c2_test.go | 16 ++++++++++++++--
 2 files changed, 25 insertions(+), 5 deletions(-)

$ git diff --name-status e2789f6^ e2789f6
M  internal/gateway/g2_redirect_test.go
M  internal/gateway/redirect_c2_test.go

$ git diff e2789f6 77e31fa --stat
 13 files changed, 749 insertions(+), 29 deletions(-)   # 全部 docs/evidence/3.5.28/g2/**
$ git diff --name-only e2789f6 77e31fa | grep -v '^docs/' | wc -l
0
```

- `e2789f6` 仅动 `internal/gateway/g2_redirect_test.go`、`internal/gateway/redirect_c2_test.go`，零生产代码。
- `77e31fa` 仅动 docs（含本轮 R2 报告与 r3 三份日志），未动 `internal/**`。
- `git merge-base --is-ancestor e2789f6 HEAD` → YES；`git rev-parse HEAD`=`77e31fa…`；`git status --porcelain | wc -l`=0（复核前后均为 0）。
- 提交时间 `2026-12-07 21:20:22 +0800`，与三份日志日期（21:20:49 / 21:21:02 / 21:21:30）顺序一致。

## 2. 夹具与断言审计：生产形态一致且具判别力

### 2.1 夹具按生产形态写入 Initial hop

生产端 `internal/gateway/gateway.go:1008-1011`：

```go
hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
    WithPolicy(p).
    WithSnapshot(p)
return v2auth.WithRedirectHopState(ctx, hop), nil
```

测试辅助 `internal/gateway/g2_redirect_test.go:77-82`：

```go
func withInitialRedirectHop(ctx context.Context, p v2auth.PolicySnapshot) context.Context {
    st := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
        WithPolicy(p).
        WithSnapshot(p)
    return v2auth.WithRedirectHopState(ctx, st)
}
```

- `redirect_c2_test.go:14-27` `officialRedirectFixture` 在 `WithPolicy`/`WithInitialOfficialSnapshot` 之后调用 `withInitialRedirectHop(ctx, p)`；`g2_redirect_test.go:84-93` `candidateCtx` 同样在 `WithPolicy` 之后调用。二者与 `withRegistryPolicy` 的 Initial 形态一致（stage/hop/class/Policy/Snapshot），官方夹具额外保留 `WithInitialOfficialSnapshot`，无缺失。
- `internal/v2auth/redirect_state.go:237-249` `WithRedirectHopState` 在 context 已含同一 `*redirectChain` 时原地 `setState` 并复用链；`:259-264` `RedirectChainStateFromContext` 读取该共享链。`bindRedirectTarget`（`internal/gateway/redirect_classify.go:136-137`）通过 `*r = *r.WithContext(ctx)` 写回，首跳更新会落在初始 context 保存的同一链指针上——这正是测试所依赖的生产语义。

### 2.2 两处链测试在第二跳 apply 前断言共享链

- `redirect_c2_test.go:146-150`（`TestOfficialLegacyCDNChainContinuesWithoutPolicy`）：`second` 用 `initialCtx` 构造后、`applyRedirectPolicy(second, …)` 之前断言 `RedirectChainStateFromContext(second.Context())` 为 `Redirect`/hop 1/`CDN` 且 `NoReauth() && Cleared()`；apply 后再断言 hop 2（`:154-157`）。
- `redirect_c2_test.go:192-196`（`TestRedirectChainHolderSurvivesNextHop`）：同样在第二跳 apply 前断言共享链为 `Redirect`/hop 1/`Candidate`；随后 `:197-200` 还从共享链读回 A 的 snapshot（`EndpointGen=2/SourceID=1`），apply 后断言 hop 2（`:204-207`）。
- disabled/retired：`redirect_c2_test.go:114-117` 改断言 `RedirectChainStateFromContext` 仍为 `Initial`/hop 0（失败关闭未推进链）；该断言在 `candidateCtx` 预置 Initial 链后才有意义，与修复目标一致。
- `rg 't\.Skip|Skip\(' internal/gateway/g2_redirect_test.go internal/gateway/redirect_c2_test.go` 无命中；两文件无空转分支，失败路径均为 `t.Fatalf`。

### 2.3 判别力说明

修复前 `initialCtx` 内无链，`WithRedirectHopState` 首次调用只能在 `first` 的新 context 上建链，故“每跳新建链”退化仍全 PASS。修复后初始 context 已持有链指针：若退化，首跳更新落在另一条新链上，`initialCtx` 仍读到 `Initial`/hop 0，上述 apply 前断言必然失败。第 4 节反事实实测证实这一点。

## 3. 21 项具名测试独立重跑：21/21 PASS，非空转

按 `/opt/data/cache/scratch/run-c2-r3-named-tests.sh:20-40` 的 21 条 `go test` 命令逐条独立重跑；为遵守只读，未使用脚本内的仓库内 `LOG=`，输出写到 `/tmp/c2-r3-named-tests.log`（另存证据副本）。

```text
HEAD=77e31fae340e79d9367e09d8bea81cabd53c45ba   # 代码等价 e2789f6（非 docs 差异=0）
--- PASS 计数：21
--- FAIL 计数：0
=== RUN 计数：23（21 顶层 + 2 子测试）
EXIT: 0 计数：21；非零 EXIT：0；SKIP：0
PASS_COUNT=21
FAIL_COUNT=0
DONE HEAD=77e31fae340e79d9367e09d8bea81cabd53c45ba
```

- 独立日志：`/opt/data/cache/scratch/c2-review-r3/evidence/c2-r3-named-tests.log`
- SHA-256：`7f84d6808c33052d648f9f6b86023f3acb1ac55c4db045f3c85db657b7e8c814`（因 HEAD/日期行不同，与仓库归档值不同属预期）
- 结论：21/21 PASS，所有命令 `EXIT: 0`，无 SKIP/空转；非仅引用归档日志。

## 4. 独立反事实：每跳新建链 → 两项测试 FAIL，进程非零

按 `/opt/data/cache/scratch/run-c2-r3-counterfactual.sh:19-38` 的变异逻辑，在仓库外 `/tmp/c2-r3-cf/` 生成 overlay（替换 `internal/v2auth/redirect_state.go` 中“复用已有链”分支，使 `WithRedirectHopState` 每跳新建链），仓库文件未改。

```text
ANCHOR_PRESENT= True
overlay ready
--- FAIL: TestOfficialLegacyCDNChainContinuesWithoutPolicy (0.00s)
--- FAIL: TestRedirectChainHolderSurvivesNextHop (0.00s)
FAIL
FAIL  github.com/zggnh12345/mirror-lens/internal/gateway  0.002s
EXIT: 1
rc=1
repo status count = 0
```

- 变异锚点（`redirect_state.go:242-246` 的 `if ch, ok := ...; ok { ch.setState(s); return ctx }` 段）在 `e2789f6` 仍存在，脚本 `assert old in src` 通过。
- 两项测试均 FAIL，`go test` 退出码 1；符合 `COUNTERFACTUAL_RESULT=EXPECTED_FAIL` 语义。若仍全 PASS，脚本会以 `UNEXPECTED_PASS` 退出 1（本次未触发）。
- 独立日志：`/opt/data/cache/scratch/c2-review-r3/evidence/c2-r3-counterfactual-perhop-chain.log`
- SHA-256：`42b1109ecb1dad8776b13da0b339ce52245b85ff55528e868b94a87f4891a996`
- 复跑前后 `git status --porcelain | wc -l` 均为 0，未覆盖仓库内日志。

## 5. 归档日志 SHA 与 HEAD 绑定：全部一致

```text
$ sha256sum docs/evidence/3.5.28/g2/logs/c2-r3-{named-tests,gate,counterfactual-perhop-chain}.log
7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7  …/c2-r3-named-tests.log
a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57  …/c2-r3-gate.log
1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e  …/c2-r3-counterfactual-perhop-chain.log
```

- 三份日志首末行均为 `HEAD=e2789f6…` / `DONE HEAD=e2789f6…`，与任务给定期望 SHA 逐字节一致。
- 日期/耗时合理：gate `2026-12-07T21:20:49+08:00`、named `2026-12-07T21:21:02+08:00`、counterfactual `2026-12-07T21:21:30+08:00`，均在提交 `21:20:22` 之后。
- gate 日志实测 `EXIT: 0`=6、非零 EXIT=0、`--- FAIL`=0。
- 文档引用一致：`C2-HOP-CLASSIFICATION.md:117`、`G2-ACCEPTANCE.md:5`、`G2-CURRENT-STATE.md:80`、`G2-LEDGER.md:55` 均引用上述三个 SHA；`C2-HOP-CLASSIFICATION.md:111-112` 引用的 R2 两报告 SHA（`adde97dc…`、`5d5e14dd…`）与现存报告一致。
- 说明：独立复跑日志 HEAD 为 `77e31fa`（当前检出），但 `e2789f6..77e31fa` 非 docs 差异为 0，测试二进制代码等价；归档日志 HEAD=`e2789f6` 属生成时点，二者不矛盾。

## 6. 口径一致性

- `G2-FINDINGS-MATRIX.md`：实测 81 个 finding 数据行；状态分布 `FIXED_PENDING_REVIEW=33`、`OPEN_G2=28`、`COVERED_BY_P0_POTENTIAL=9`、`PARTIAL_PENDING_REVIEW=5`、`CLOSED=6`，合计 81；`CLOSED=6` 与页首声明一致（`EP-P2-01`～`04` + `R-07` + `R-13`）。R-03 行（`:62`）末列为 `FIXED_PENDING_REVIEW`、状态列“未关闭”，证据列已指向 r3 三份日志。
- `R-03` 仍 `FIXED_PENDING_REVIEW`：`G2-FINDINGS-MATRIX.md:62`、`G2-CURRENT-STATE.md:80,134`、`G2-ACCEPTANCE.md:10,95`、`G2-LEDGER.md:55`、`G2-EXECUTION-QUEUE.md:45` 一致；未发现“R-03=CLOSED”提前写入（仅历史复核建议/条件句出现 CLOSED 字样）。
- `R-06` 仍 `OPEN_G2`：`G2-FINDINGS-MATRIX.md:65`、`G2-CURRENT-STATE.md:135`、`G2-ACCEPTANCE.md:9-10,95` 一致。
- C3 未启动：`G2-ACCEPTANCE.md:9-10`、`G2-CURRENT-STATE.md:135`、`G2-EXECUTION-QUEUE.md:46` 明确“C3 未启动/须等 C2 复核 PASS”。
- O-R2-01 已闭合：`decisions/REDIRECT-OWNER-DECISION-PACK.md:3` 已改为“状态（生成时快照）：`WAITING_OWNER_DECISION`；已由 §11 所有者回执更新为 `DECIDED`”，`:5` 标“代码快照（生成时）”。
- 观察 O-R3-01（不计 finding）：`C2-HOP-CLASSIFICATION.md:4` 仍写 `91573b7`“当前代码/测试基线”，而 `:110-117` §3.2 已记录 `e2789f6`；建议将该页首标注为“首轮修复时点”或更新，避免误读。R-03 状态与 R2-P1-01 证据不受影响。

## 7. Findings 汇总

| 级别 | 数量 | 证据 |
|---|---:|---|
| P0 | 0 | 无 |
| P1 | 0 | R2-P1-01 已闭环：`withInitialRedirectHop`（`g2_redirect_test.go:77-82`）按 `gateway.go:1008-1011` 预置 Initial；apply 前断言见 `redirect_c2_test.go:146-150,192-196`；反事实两项 FAIL、`EXIT: 1` |
| P2 | 0 | 无阻断项；O-R3-01 为不计 finding 的历史页首观察 |

**R2-P1-01：CLOSED（证据口径）。** 判别力已由独立反事实证明：退化后 2 项测试失败、非零退出；修复后 21/21 PASS、0 FAIL、0 SKIP。

## 8. R-03 关闭建议（C2 范围）

- **可在 C2 范围转 `CLOSED`**，前提/范围按既有裁决：仅 O/A/disabled/retired/Unknown 分类、A 目标快照写回、O 初始官方快照恢复、B legacy `no-reauth/cleared` 与失败关闭路径。
- **不包含** C/External allowlist、ASCII-only 规范化、空表/未命中拒绝：这些属 `R-06`/C3，`R-06` 继续 `OPEN_G2`，C3 未启动；不新增 R-03a/b。
- 本次复核只读，不更新任何状态文件；建议主控在采用本 PASS 后将 R-03 登记为 `CLOSED`（仅 C2 范围），并保留本报告与三份日志 SHA。

## 9. 未验证/边界

- 未跑真实网络重定向链、真实 DNS/TLS、真实凭据/Token、allowlist 运行时效果。
- 未重跑 `-race ./...` 全量；本轮聚焦 R2-P1-01 的具名测试判别力与反事实，gate 归档日志另行核验为 6 项 EXIT 0 / 0 FAIL。
- 独立日志使用当前检出 `77e31fa`（docs-only commit），已用 `git diff --name-only e2789f6 77e31fa | grep -v '^docs/'`=0 证明测试代码等价于 `e2789f6`。
- 生产容器、数据库、镜像、远端均未触碰；`git status --porcelain` 复核前后为 0。

## 10. 证据文件 SHA-256

| 文件 | SHA-256 |
|---|---|
| `docs/evidence/3.5.28/g2/logs/c2-r3-named-tests.log`（仓库内） | `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7` |
| `docs/evidence/3.5.28/g2/logs/c2-r3-gate.log`（仓库内） | `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57` |
| `docs/evidence/3.5.28/g2/logs/c2-r3-counterfactual-perhop-chain.log`（仓库内） | `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e` |
| `c2-review-r3/evidence/c2-r3-named-tests.log`（独立复跑） | `7f84d6808c33052d648f9f6b86023f3acb1ac55c4db045f3c85db657b7e8c814` |
| `c2-review-r3/evidence/c2-r3-counterfactual-perhop-chain.log`（独立复跑） | `42b1109ecb1dad8776b13da0b339ce52245b85ff55528e868b94a87f4891a996` |
| `c2-review/REVIEW-C2-EVIDENCE-R2.md`（仓库内） | `5d5e14dd65d21122db3504160436f2fc755cce0f60c5fb40cce2765833bb1438` |
| `c2-review/REVIEW-C2-SECURITY-R2.md`（仓库内） | `adde97dce6749654c010cfe34efbc6afad9f9264d90250163312de131f5e7844` |
