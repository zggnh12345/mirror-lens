# REVIEW-C2-EVIDENCE — Mirror Lens 3.5.28 G2-C2

- 复核对象：`feat/3.5.28-g2`，C2「逐跳分类与 snapshot 写回」
- 代码 SHA：`fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- 文档 HEAD：`26c221823f8ab645342091cc6b9e91658d139320`
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 复核方式：只读；仓库内文件零修改；复核探针与日志仅写在仓库外 `/opt/data/cache/scratch/c2-review/`
- 复核时间：2026-12-07（CST）

## 结论

**verdict = CHANGES_REQUIRED**

- P0 = 0
- P1 = 2
- P2 = 4
- 另有 1 项已知、非 C2 范围的 flake 观察（`G2-GATE-FLAKE-01`），不计入上述 C2 finding 数。

**R-03 状态建议：保持 `FIXED_PENDING_REVIEW`，本轮不得转 `CLOSED`。** 代码行为经独立探针验证可用，P0=0；但两项 P1 说明当前提交的具名测试没有真正覆盖 C2 的核心多跳载体与新 no-reauth 分支，尚不满足“具名测试复核通过”的关闭条件。修复 P1（并建议同时修 P2-01）后重跑 17 项与门禁，方可由独立 Reviewer 将 R-03 关闭，且关闭范围只能限 C2。

R-03 可关闭范围（修复后建议）：

- 可覆盖：O/A/Disabled/Retired/Unknown 分类、A 目标 snapshot 写回、O 初始官方 snapshot 恢复、B legacy no-reauth、重定向链共享状态。
- 明确排除：C/External 生产分类、allowlist、ASCII-only 规范化、空表/未命中拒绝；这些属于 R-06 / C3。R-06 继续 `OPEN_G2`。
- 若所有者把“C 类 allowlist”定义为 R-03 的组成部分，则 R-03 不能在本轮关闭，必须等 C3。

---

## 1. 代码/文档绑定与仓库清洁度

命令与结果：

```text
$ cd /opt/data/cache/scratch/3.5.27-impl
$ git rev-parse HEAD
26c221823f8ab645342091cc6b9e91658d139320
$ git rev-parse fe62e21
fe62e21526eed44cef0243d9535bec9ff17e6ef1
$ git status --porcelain | wc -l
0
$ git status --porcelain=v1 -b
## feat/3.5.28-g2
$ git diff fe62e21..HEAD -- internal | wc -c
0
$ git diff --stat fe62e21..HEAD -- internal
（空）
$ git merge-base --is-ancestor fe62e21 HEAD && echo YES
YES
```

`26c2218` 的唯一改动：

```text
$ git show --stat --oneline 26c2218
26c2218 docs(3.5.28): mark C1 scope note as historical after C2
 docs/evidence/3.5.28/g2/C1-D3-IMPLEMENTATION.md | 2 +-
 1 file changed, 1 insertion(+), 1 deletion(-)
```

结论：

- `fe62e21` 后 `internal/` 零改动（0 字节），代码 SHA 与文档绑定一致。
- 文档 HEAD `26c2218` 仅前移 C1 历史时点措辞，不改变 C2 代码或测试。
- 工作区干净；复核未修改仓库文件。

文档中的代码 SHA 绑定逐项一致：

- `C2-HOP-CLASSIFICATION.md:3`：代码提交 `fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- `G2-ACCEPTANCE.md:5`：当前代码/测试 HEAD `fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- `G2-CURRENT-STATE.md:6`：当前代码/测试快照 `fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- `G2-FINDINGS-MATRIX.md:62`：R-03 修复提交 `fe62e21`
- `G2-EXECUTION-QUEUE.md:3`：基线 `fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- `G2-LEDGER.md:51`：batch 23 = `fe62e21`


推送状态实测（只读）：

```text
$ git rev-parse HEAD
26c221823f8ab645342091cc6b9e91658d139320
$ git ls-remote origin refs/heads/feat/3.5.28-g2
60e2e5b504a1b37e0a420d1b7d34a7c9afe94b0a
```

与 `G2-ACCEPTANCE.md:7` 的“远端仍为 `60e2e5b...`、本轮提交未推送”一致。

---

## 2. 归档门禁与具名测试日志

### 2.1 `logs/c2-gate.log`

```text
HEAD=fe62e21526eed44cef0243d9535bec9ff17e6ef1
6 个命令头：gofmt -l . / git diff --check / go build ./... / go vet ./... /
            go test ./... -count=1 / go test -race ./... -count=1
EXIT: 0 计数 = 6
^FAIL / --- FAIL: 计数 = 0
SHA-256 = 585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427
```

归档记录一致：

- `C2-HOP-CLASSIFICATION.md:87` 记录同一 SHA-256、6 项 `EXIT: 0`、0 FAIL。
- `G2-ACCEPTANCE.md:5`、`:69` 记录同一 SHA-256。
- 日志绑定 `HEAD=fe62e21`，不是文档 HEAD `26c2218`；因 `fe62e21..26c2218` 的 `internal/` 差异为 0，门禁结果对 C2 代码仍有效。

### 2.2 `logs/c2-named-tests.log`

```text
HEAD=fe62e21526eed44cef0243d9535bec9ff17e6ef1
=== RUN   Test... 顶层计数 = 17
--- PASS: Test... 顶层计数 = 17
PASS_COUNT=17
--- FAIL: / ^FAIL$ 计数 = 0
EXIT: 0 计数 = 17
SHA-256 = ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11
```

说明：宽泛搜索会命中 `PASS_COUNT=0` 文本中的 `FAIL_COUNT=0`，但不是测试失败；按 `^--- FAIL:` 与 `^FAIL$` 精确计数均为 0。

归档记录一致：

- `C2-HOP-CLASSIFICATION.md:87` 记录 17/17 PASS、0 FAIL、同一 SHA-256。
- `G2-ACCEPTANCE.md:5`、`:70` 记录 17/17、同一 SHA-256。

---

## 3. 17 项具名测试：真实存在、归档运行、本次复跑

下表全部来自当前代码树；因 `fe62e21..HEAD -- internal` 为 0 字节，当前文件即 `fe62e21` 的代码/测试内容。归档日志行号为 `logs/c2-named-tests.log` 中的 PASS 行；本次复跑绑定 `26c2218`，全部 PASS。

| # | 测试 | 源码位置 | 归档 PASS 行 | 本地复跑 |
|---:|---|---|---:|---|
| 1 | `TestClassifyEndpointOriginLifecycleStates` | `internal/store/classify_origin_test.go:11` | 5 | PASS |
| 2 | `TestClassifyEndpointOriginUnknownAndScope` | `internal/store/classify_origin_test.go:47` | 11 | PASS |
| 3 | `TestClassifyEndpointOriginNodeIsolation` | `internal/store/classify_origin_test.go:64` | 17 | PASS |
| 4 | `TestClassifyRedirectTargetOfficialOriginWins` | `internal/gateway/redirect_c2_test.go:28` | 23 | PASS |
| 5 | `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN` | `internal/gateway/redirect_c2_test.go:48` | 30 | PASS |
| 6 | `TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot` | `internal/gateway/redirect_c2_test.go:64` | 36 | PASS |
| 7 | `TestClassifyRedirectTargetDisabledAndRetired` | `internal/gateway/redirect_c2_test.go:84` | 44 | PASS |
| 8 | `TestClassifyRedirectTargetUnknownFailsClosed` | `internal/gateway/redirect_c2_test.go:111` | 52 | PASS |
| 9 | `TestOfficialLegacyCDNChainContinuesWithoutPolicy` | `internal/gateway/redirect_c2_test.go:124` | 60 | PASS |
| 10 | `TestRedirectChainHolderSurvivesNextHop` | `internal/gateway/redirect_c2_test.go:141` | 66 | PASS |
| 11 | `TestGW02_CandidateCrossOriginRedirectRejected` | `internal/gateway/g2_redirect_test.go:87` | 73 | PASS |
| 12 | `TestGW02_CandidateSameOriginBindsTargetSnapshot` | `internal/gateway/g2_redirect_test.go:101` | 79 | PASS |
| 13 | `TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth` | `internal/gateway/g2_redirect_test.go:121` | 86 | PASS |
| 14 | `TestR02_NoReauthSkipsTokenFetch` | `internal/gateway/g2_redirect_test.go:149` | 92 | PASS |
| 15 | `TestD3CandidateSameOriginNotCrossOriginDenied` | `internal/gateway/d3_cross_origin_observation_test.go:162` | 98 | PASS |
| 16 | `TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback` | `internal/gateway/d3_cross_origin_observation_test.go:103` | 104 | PASS |
| 17 | `TestRedirectHopStateValidationAndRoundTrip` | `internal/v2auth/c1_identity_state_test.go:181` | 110 | PASS |

本地复跑命令：

```text
HEAD=26c221823f8ab645342091cc6b9e91658d139320
go test ./internal/store ./internal/v2auth ./internal/gateway -count=1 -v \
  -run '^(上述 17 个测试名)$'
--- PASS 顶层计数 = 17
EXIT=0
```

日志：`/opt/data/cache/scratch/c2-review/evidence/local-named-tests.log`
SHA-256：`604b9d5c897d80371c9173f71aef9a4d39f5ca5c6f0a0459a31cb607d8284d5a`

结论：17 项不是只写在文档里；源码存在，归档日志真实运行，本次也在 `26c2218` 全部通过。

---

## 4. 独立复跑与复核探针

### 4.1 包级测试

```text
HEAD=26c221823f8ab645342091cc6b9e91658d139320
go test ./internal/store ./internal/v2auth ./internal/gateway -count=1
ok internal/store   27.531s
ok internal/v2auth   0.005s
ok internal/gateway 114.713s
EXIT=0
```

日志：`/opt/data/cache/scratch/c2-review/evidence/local-pkg-tests.log`
SHA-256：`c7f1d2af1b54bd04ca7851003d780f9e1244548d9203c2c179044d665cd3631f`

### 4.2 全量测试

```text
HEAD=26c221823f8ab645342091cc6b9e91658d139320
go test ./... -count=1
全部包 ok；EXIT=0
```

日志：`/opt/data/cache/scratch/c2-review/evidence/local-full-tests.log`
SHA-256：`ce8ea6a99d242e9ffe7ee68a9313b7c733cb1fbd893633658dea273046a86859`

### 4.3 只读 overlay 探针（不修改仓库）

为验证具名测试未覆盖的真实 `net/http` 初始 context 行为与 B/C transport 行为，使用 `go test -overlay` 将仓库外测试文件映射到不存在的仓库路径；仓库工作区仍为 0 改动。5 项探针全部 PASS：

```text
TestProbeC2BtoBInitialContext             PASS  # 第二跳使用初始 ctx，仅共享链提供 B 状态
TestProbeC2BtoORestoresInitialSnapshot    PASS  # B→O 恢复初始官方 snapshot，而非当前 ctx policy
TestProbeC2OFirstHopPrefersInitialSnapshot PASS  # 首跳 O 使用初始 snapshot
TestProbeC2AtoAInitialContext             PASS  # 第二跳使用初始 ctx，仅共享链提供 A snapshot
TestProbeC2TransportHopStateNoReauth      PASS  # hop-state B 状态：一次透传、不取 Token、清认证头/Cookie
EXIT=0
```

日志：`/opt/data/cache/scratch/c2-review/evidence/local-probes.log`
SHA-256：`988f93cbab56733e5e5356b4cfdd8ac8875d452879223a87c6d393961f01f76f`

探针结论：当前代码行为正确；第 6 节的 P1/P2 是**已提交测试证据不足**，不是已证实生产缺陷。

### 4.4 Flake 观察（非 C2）

```text
go test ./internal/unified -run '^TestT52ReserveRCommitRace$' -count=200
4 次 --- FAIL: TestT52ReserveRCommitRace (0.00s)
    budget_test.go:52: 成功预留 = 18, want 16
    budget_test.go:52: 成功预留 = 17, want 16
FAIL github.com/zggnh12345/mirror-lens/internal/unified
EXIT=1
```

日志：`/opt/data/cache/scratch/c2-review/evidence/local-flake.log`
SHA-256：`41c54e3c09db08b2928eac3da8834c22d211c9988f44f31f97193703cd2225f1`

这是文档已登记的 `G2-GATE-FLAKE-01`，归属 `internal/unified/budget.go` 的既有竞态，不在 C2 范围；不得据此修改 R-03 状态。但它说明归档门禁是单次通过，不能当作全量稳定证明。

---

## 5. 代码与 C2/C3 边界审查

### 5.1 关键实现

- Store 生命周期分类：`internal/store/policy.go` 的 `ClassifyEndpointOrigin`，Active > Disabled > Retired > Unknown；`internal/store/classify_origin_test.go` 覆盖生命周期、Unknown、Node 隔离。
- 官方分类：`internal/gateway/redirect_classify.go:41-59`。`rid.Valid()`、`SourceID==0`；目标 Origin 精确等于 `rid.OfficialOrigin()` 才 O，并从 `InitialOfficialSnapshot` 读回；否则返回 `RedirectTargetCDN` + `RedirectBasisLegacyCDN`，不是 allowlist。
- 候选分类：`internal/gateway/redirect_classify.go:61-108`。要求权威身份与逐跳 `p.SourceID` 一致；Disabled/Retired/Unknown fail closed；Active 才 `ResolveTarget`，并校验分类与解析的 `EndpointID/EndpointGen` 一致。
- 状态写回：`internal/gateway/redirect_classify.go:111-140`。O/A 必须同时带 Policy+Snapshot；B/C 必须 NoReauth+Cleared+Basis，且不得带策略/快照；Disabled/Retired 不写状态。
- 每跳应用：`internal/gateway/gateway.go:694-758`。官方 O 恢复初始 snapshot；官方非 O 走 CDN 安全规则并清认证/Cookie；候选跨 Origin 维持拒绝，仅只读分类观测；候选同 Origin Active 才写目标 snapshot。
- 链共享：`internal/v2auth/redirect_state.go` 的 `redirectChain` 与 `WithRedirectHopState`；`internal/v2auth/policy.go:217-236` 在 Redirect 阶段以链上最新状态为唯一权威，B/C 无策略时返回 false，不回退父 context。
- transport：`internal/gateway/registryprivate.go:202-210`。有 hop state 时先 `Validate`，`NoReauth` 则删 Authorization/Cookie 后直接 `base.RoundTrip`，不取 Token；无 hop state 才走旧 `IsNoReauth` 兼容分支。

### 5.2 C2/C3 边界

- C2 未实现 allowlist、ASCII-only 规范化、空表/未命中拒绝、C/External 生产分类。
- C2 的官方跨 Origin 仍是 `provisional legacy CDN (B)`，不是 allowlist 命中。归档日志样例：

```text
INFO 官方跨 Origin 按 legacy CDN 放行 ...
 matched_rule=legacy.cdn.official basis=legacy_cdn
```

- C2 代码 diff 中仅注释提到 allowlist/C3，没有 allowlist 运行时逻辑；没有新增 Schema、配置或依赖。`git diff --name-only fe62e21^ fe62e21` 的 12 个文件全在 `internal/`，无 `go.mod`/`go.sum`。
- 安全残余：C2 对“官方源跳转到任意非官方 HTTPS Origin”仍按 legacy CDN 放行，这是文档明确承认的 C3 前过渡风险，归 R-06；不能把 C2 通过当作 R-06 或 allowlist 通过。

---

## 6. Findings

### P1-01：多跳测试使用上一跳 Context，未验证标准库的“初始 context + 共享链”路径

证据：

- `internal/gateway/redirect_c2_test.go:131`
  `second := httptest.NewRequest(..., nil).WithContext(first.Context())`
- `internal/gateway/redirect_c2_test.go:148-150`
  注释写“标准库构造下一跳时使用初始请求 context；这里只取共享链，不带当前跳本地状态”，但实际 `chainCtx := first.Context()`，而 `applyRedirectPolicy(first, ...)` 已把第一跳的本地 `RedirectHopState` 写进 `first` 的 context（`bindRedirectTarget` 执行 `*r = *r.WithContext(ctx)`）。
- 标准库实际行为：`/opt/data/cache/scratch/toolchains/go/src/net/http/client.go:684` 对新重定向请求使用 `ctx: ireq.ctx`，即初始请求 context，不带上一跳本地状态。

影响：

- 这两个测试把第二跳直接种在上一跳的完整 context 上，无法区分“共享链 holder”与“每跳新建链”实现；若链 holder 退化为每请求新建，测试仍可能通过，而生产环境的下一跳（初始 context）会丢失分类/策略。
- 当前代码经 4.3 的 `TestProbeC2BtoBInitialContext` / `TestProbeC2AtoAInitialContext` 用真正初始 ctx 验证为 PASS，所以这是**测试证据缺陷**，不是当前生产行为缺陷。

要求：

- 在首次 `applyRedirectPolicy` 前保存原始 `ctx`，第二跳用该原始 `ctx` 构造请求（而不是 `first.Context()`）。
- 修正 `redirect_c2_test.go:148` 的错误注释。
- 重跑 17 项具名测试与 C2 门禁。

### P1-02：`TestR02_NoReauthSkipsTokenFetch` 只测旧 `IsNoReauth`，未测 C2 新增的 hop-state no-reauth 分支

证据：

- 新分支：`internal/gateway/registryprivate.go:202-210`
  `if st, ok := v2auth.RedirectHopStateFromContext(req.Context()); ok { ... if st.NoReauth() { ... return t.base.RoundTrip(req) } }`
- 具名测试：`internal/gateway/g2_redirect_test.go:149-174`，在 `:163` 使用
  `v2auth.WithNoReauth(v2auth.WithRegistry(ctx))`，命中的是 `registryprivate.go:213` 的旧兼容分支，不是 `:202` 的 hop-state 分支。
- `internal/v2auth/c1_identity_state_test.go:181-207` 只验证 initial 与 O 状态，没有验证 B/C 的 `NoReauth+Cleared+Basis` 约束，也没有走 transport。

影响：

- C2 文档 `C2-HOP-CLASSIFICATION.md:47` 声称“有 hop state 时先校验并执行 B/C 无认证短路”，但提交的具名测试没有覆盖该生产路径。若该分支回归为“继续取 Token/回放凭据”，17 项测试仍可能全绿。
- 当前代码经 4.3 的 `TestProbeC2TransportHopStateNoReauth` 验证为 PASS（一次透传、无 Token、清认证/Cookie），所以是测试证据缺陷。

要求：

- 新增/改造测试：构造 B 状态请求（经 `applyRedirectPolicy` 或 `WithRedirectHopState`），让 fake base 返回 401 + Bearer Challenge，断言 base 只被调用一次、无 token 端点调用、Authorization/Cookie 被清除且直接透传 401。
- 建议同时补 `RedirectHopState.Validate` 对 B/C 非法组合（带 Policy/Snapshot、缺 NoReauth/Cleared/Basis）的拒绝测试。
- 重跑 17 项具名测试与 C2 门禁。

### P2-01：`TestClassifyRedirectTargetOfficialOriginWins` 无法区分 O 读的是初始 snapshot 还是当前 ctx policy

证据：

- `internal/gateway/redirect_c2_test.go:16-22`：fixture 把同一个 `p` 同时写入 `WithPolicy` 与 `WithInitialOfficialSnapshot`。
- `internal/gateway/redirect_c2_test.go:39-42`：只断言 `snap.Official` 与 `SourceID==0`，没有断言 `CredGen`/`Realms` 等来自“初始”快照。

影响：

- 若实现误用当前 ctx policy 而非 `InitialOfficialSnapshot`，该测试仍通过；`TestInitialOfficialSnapshotIsImmutable` 只测不可变性，不测 O 的选择来源。当前代码在 `redirect_classify.go:48` 正确读取初始 snapshot，探针 `TestProbeC2OFirstHopPrefersInitialSnapshot` 用不同 `CredGen/Realms` 验证 PASS。

要求：让 initial snapshot 与当前 ctx policy 的 `CredGen`/`Realms` 明显不同，断言 O 状态携带的是 initial 值。

### P2-02：`G2-FINDINGS-MATRIX.md` 6 个 CLOSED 行只有 8 列，状态列错位

证据：

- 表头 `G2-FINDINGS-MATRIX.md:10` 有 9 列：`ID | 组 | DEC/设计落点 | 当前实现文件 | 修复提交 | 具名测试 | 原始日志 | 独立 Reviewer | 状态`。
- `G2-FINDINGS-MATRIX.md:66-67`（`R-07`、`R-13`）与 `:79-82`（`EP-P2-01`～`04`）均为 8 个单元格，最后的 `CLOSED` 落在“独立 Reviewer”列，真正的“状态”列为空。
- 这是格式问题，不是计数矛盾：表内共 81 行（P0 7 / P1 49 / P2 25）；状态仍为 `OPEN_G2=28`、`FIXED_PENDING_REVIEW=33`、`PARTIAL_PENDING_REVIEW=5`、`COVERED_BY_P0_POTENTIAL=9`、`CLOSED=6`，合计 81。此前若用“必须 9 列”的解析器会得到 75 行，是漏掉 6 个 CLOSED 行导致。
- `git blame` 显示这些行来自 `63529de`/`ef6e9a60`，不是 C2 引入；但当前 HEAD 仍应修正，避免验收表渲染错误。

要求：给这 6 行补齐缺失单元格，或把“独立 Reviewer/状态”合并为明确列；修正后重新核对 81/81。

### P2-03：`G2-ACCEPTANCE.md:77` 仍写 `R-04/R-06 仍 OPEN`，与 R-04 的 `PARTIAL_PENDING_REVIEW` 不一致

证据：

- `G2-ACCEPTANCE.md:77`：“R-04/R-06 仍 OPEN（R-06 含空 allowlist fail-closed；C 类 allowlist 随 C3）”。
- `G2-CURRENT-STATE.md:76`：`R-04 | Redirect/Token | PARTIAL_PENDING_REVIEW`。
- `G2-FINDINGS-MATRIX.md` R-04 行为 `PARTIAL_PENDING_REVIEW`。

影响：属于旧口径残留；不影响 R-03，但会让验收状态表与总表不一致。

要求：改为“R-04 `PARTIAL_PENDING_REVIEW`；R-06 `OPEN_G2`”。

### P2-04：`C2-HOP-CLASSIFICATION.md:56` / 矩阵 R-03 行的“C 类 allowlist 随 C3”措辞与 R-03 关闭范围有歧义

证据：

- `C2-HOP-CLASSIFICATION.md:56`：“R-03 的 C 类 allowlist 语义随 C3。”
- `G2-FINDINGS-MATRIX.md:62` R-03 行日志列：“C 类 allowlist 随 C3”。
- 本轮任务边界与 `G2-EXECUTION-QUEUE.md:45-46` 明确：C2=逐跳分类/snapshot 写回（R-03），C3=allowlist/规范化/拒绝（R-06）。

影响：字面上把“C 类 allowlist”挂在 R-03 上，会推出“R-03 必须等 C3 才能关闭”；而文档又把 R-03 作为 C2 可关闭项。两种读法不能同时成立。

要求：改写为“C/External allowlist 属 R-06/C3，不属于 R-03 关闭范围；R-03 仅在 C2 范围关闭”。若所有者坚持 R-03 包含 C 类，则 R-03 不得在 C3 前关闭。

### 观察 O-01（不计入 C2 finding）：`TestT52ReserveRCommitRace` flake

- 本次 `-count=200` 复现 4 次失败，日志见 4.4。
- 文档 `G2-CURRENT-STATE.md:133` 起已登记 `G2-GATE-FLAKE-01`，归属 `internal/unified/budget.go:133-146/163-164`，`git blame` 指向 `cd69a87`（3.5.17），非 C2 引入。
- 结论：记录而不改 R-03 状态；但 G2 最终验收前须单独修复，单次 `c2-gate.log` 通过不等于全量稳定。

---

## 7. 文档口径一致性核对

### 7.1 计数

| 来源 | 结果 |
|---|---|
| `G2-FINDINGS-MATRIX.md:4` | 7 P0 / 49 P1 / 25 P2 = 81；CLOSED=6 |
| 矩阵实际行 | 81 行（P0 7 / P1 49 / P2 25） |
| `G2-CURRENT-STATE.md:33-42` | OPEN 28 + FIXED 33 + PARTIAL 5 + COVERED 9 + CLOSED 6 = 81 |
| 子系统表 | Endpoint 17 + Gateway 5 + Realm 18 + Redirect/Token 12 + Resolver/IP 12 + SNI 5 + Trust/Pin 4 + Trust/SNI/出站 4 + 出站 2 + 取消 2 = 81 |

结论：计数一致；P2-02 只是 6 行渲染错位，不是 75/81 矛盾。

### 7.2 R-03 / R-06 / C2 / C3

- `G2-ACCEPTANCE.md:8-9`：R-03 `FIXED_PENDING_REVIEW`，R-06 `OPEN_G2`，C3 未启动，G2 未全量通过。
- `G2-CURRENT-STATE.md:75`：R-03 `FIXED_PENDING_REVIEW`，绑定 `fe62e21`；`:78` R-06 `OPEN_G2`；`:129-130` 明确 R-03 未独立复核不得 CLOSED，R-06/C3 未启动。
- `G2-EXECUTION-QUEUE.md:45-46`：C2 代码 DONE、R-03 pending、C3 未启动且必须等 C2 独立复核 PASS。
- `G2-LEDGER.md:51`：batch 23 = `fe62e21`，R-03 pending。
- `G2-FINDINGS-MATRIX.md:62`：R-03 `FIXED_PENDING_REVIEW`；`:65` R-06 `OPEN_G2`。
- `C2-HOP-CLASSIFICATION.md:5-6,52,55-57`：C2 不做 allowlist/ASCII-only/空表拒绝/C 类；官方跨 Origin 是 provisional legacy CDN，不是 allowlist。

结论：没有把 R-03 提前写成 `CLOSED`；没有把 R-06/C3 提前标完成；没有把 legacy CDN 写成 allowlist 命中。唯一口径问题是 P2-03/P2-04。

### 7.3 旧 OPEN 残留

- `G2-ACCEPTANCE.md:77` 的 `R-04/R-06 仍 OPEN` 是唯一明显的旧状态措辞（P2-03）。
- `G2-FINDINGS-MATRIX.md` R-03 的“未关闭”是独立 Reviewer 列的正常表述，不是旧 OPEN 状态。
- 未发现其他 `R-03=OPEN` 或 `R-06=CLOSED` 的残留。

---

## 8. 未验证/边界

本轮未覆盖，不能作为通过证据：

- 真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为、CDN allowlist 运行时效果。
- `26c2218` 下未重跑 `go test -race ./...`；归档 race 绑定 `fe62e21`，因 `internal/` 零差异仍适用于 C2 代码，但未在文档 HEAD 重新生成。
- `TestT52ReserveRCommitRace` 的稳定性问题仍存在（O-01）。
- 生产容器切换、生产 DB/image 未触碰。

---

## 9. 证据文件 SHA-256

| 文件 | SHA-256 |
|---|---|
| `logs/c2-gate.log` | `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427` |
| `logs/c2-named-tests.log` | `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11` |
| `C2-HOP-CLASSIFICATION.md` | `507c2196e04d7c50650a1c84786ca5ab98bad08fc0683c1ba863cc06f0db0eed` |
| `G2-ACCEPTANCE.md` | `9b67d71ef16e00b6c41c6f9ad5c6f7315a538f61c31a0f35ba77220cd7394499` |
| `G2-FINDINGS-MATRIX.md` | `ee9a914ac88fd3eea10e9181f442ff87ae983dbc4dee30fbd5fbf7eff2b97e49` |
| `G2-CURRENT-STATE.md` | `d46a7fd122ed71179c3d1fbcc79a1167391b6af53b45b4f4f836cab9aa0ac51b` |
| `G2-EXECUTION-QUEUE.md` | `06e249d87a9c1ae15e5bf9999904c9550b45e5669dd60685f5082e5ccc14de4f` |
| `G2-LEDGER.md` | `efb19ecb1fe62ef24470a1c9a4474a8daf25f20a67b4d3ec11ce204950569ec3` |
| 本地 17 项复跑 | `604b9d5c897d80371c9173f71aef9a4d39f5ca5c6f0a0459a31cb607d8284d5a` |
| 本地包级复跑 | `c7f1d2af1b54bd04ca7851003d780f9e1244548d9203c2c179044d665cd3631f` |
| 本地全量复跑 | `ce8ea6a99d242e9ffe7ee68a9313b7c733cb1fbd893633658dea273046a86859` |
| 本地 flake | `41c54e3c09db08b2928eac3da8834c22d211c9988f44f31f97193703cd2225f1` |
| 本地探针 | `988f93cbab56733e5e5356b4cfdd8ac8875d452879223a87c6d393961f01f76f` |
