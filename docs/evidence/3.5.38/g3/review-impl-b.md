VERDICT=CHANGES_REQUIRED
P0=0  P1=6  P2=12
审查人：独立审查 B（未参与 3.5.38 实施）
绑定 SHA：HEAD = 02238987785dad4b144fd0a32f6edb98334d7ee9（release/3.5.38，af4e38a/679c0b5/7f76948/0223898 四提交）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034（与 docs/3.5.38-plan.md §0 一致，已实测）
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6.3/§6.4、docs/3.5.38-plan.md、docs/evidence/3.5.38/g0/test-inventory.md

====================================================================
一、P0（0 条）
====================================================================
无。未发现越权放行、绕过 allowlist、凭据落盘、清理失败静默或下载行为回归。

====================================================================
二、P1（6 条）
====================================================================

[P1-1] internal/gateway/gateway.go:322（提交 af4e38a） — C1 提交含白名单外文件，违反任务书 §6.3「每个提交只包含其冻结白名单内文件」与 G4-11 机械判据 — 证据：`git show --stat af4e38a` 列出 gateway.go（+1 行 `authFail: newAuthFailCache()`）；计划 §4 C1 白名单仅 `authfail.go`(新)/`registryprivate.go`/`metrics/auth.go`/`auth_suppression_test.go`，不含 gateway.go。修法：① 该行是必要接线，应走 G1 errata/计划修订把 gateway.go 补入 C1 白名单并重封 PLAN-FREEZE；或 ② 把 `authFail` 字段初始化改为 `registryprivate.go` 内 `newRegistryAuthTransport` 路径/惰性初始化，使 C1 文件集与冻结白名单逐字一致。不处置则 G4-11 必红。

[P1-2] internal/version/release_target_test.go:9,19（提交 0223898） — 版本身份测试函数名不符冻结名：任务书 §6.3 L682 要求正例改名 `TestReleaseTarget`、负例改名 `TestReleaseTargetRejectsBaseline`；实测改为 `TestReleaseTarget3538` / `TestReleaseTargetRejectsBaseline3537`，G4-08 判据写明「测试函数名按 §6.3 改」 — 证据：`grep -n 'func TestReleaseTarget' internal/version/release_target_test.go` 输出两行非冻结名；§5 前言「测试名一经冻结不得改名」。断言本身正确（正例 `Version != "3.5.38"`→Fatal 且 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")`；负例拒 `3.5.37` 且 `Info()` 不含 `3.5.37`），仅名不符。修法：改名为冻结名（test-only 例外按 §6.3 归档原件到 `g4/test-only-orig/`）。

[P1-3] internal/gateway/registryprivate.go:823（directBasic negKey） — 收窄后的 directBasic 负缓存键缺 realm，与计划 §3.1 冻结键 `normalizeHostKey(host)|basic|realm|scope|pg<PolicyGen>|cg<CredGen>` 不一致，且不满足任务书 §3.1 第 3 条/第 13 条（抑制键必须含 realm、不得保留任何 Host 维度负缓存）与计划 §5 不变量 7（「authFailCache 与 negCache 两处键均含 realm」） — 证据：`negKey := fmt.Sprintf("%s|basic|%s|pg%d|cg%d", host, scopeFromPath(...), PolicyGen, CredGen)`，无 realm 分量（主路径 negKey 已含 `normalizeRealmKey(ch.Realm)`）。影响：同 Host+同 scope+同 pg/cg 但不同 Basic realm 的凭据失败会互相抑制（跨 realm 污染），且计划 §7 要求 T38-16 断言「两处键均含 realm」落空。修法：在 directBasic 解析出 Basic Challenge 后把其 realm 参数（`ch.Realm`/`parseChallenge` 结果）并入 negKey；若判定 Basic realm 无语义，须走 G1 计划修订并登记，不能与冻结文本静默背离。

[P1-4] internal/gateway/auth_suppression_test.go:169-182,185-206（T38-04/T38-05） — 任务书 §3.1 第 13 条明确要求 negCache 键收窄这一行为变化「由 T38-04/T38-05/T38-16 覆盖」，实测三项对 negCache 零覆盖，T38-04 的「bearer/basic 两路径」是空壳 — 证据：① `grep -n 'neg\b\|negCache' internal/gateway/auth_suppression_test.go` 无任何命中；全仓 `*_test.go` 仅此文件命中 negCache 字样（实为 0 命中）；② T38-04 的 `for _, mode := range []string{"bearer","basic"}` 循环两次调用同一个 `newPrivFixture(t, up, view, ...)`，`mode` 仅用于报错串，未驱动 Bearer/directBasic 任一路径；③ 循环体仅 `tr.authFail.fail(keyA, …)` 后断言 `!tr.authFail.suppressed(keyB)`，是「对 A 写、查 B」的同义反复，与传输层真实 negKey 无关；④ negCache 本次新增的 cap=256（registryprivate.go:87,128-141）、过期条目清理、成功 `clear(negKey)`（:418,:483,:845）全部无断言。修法：T38-04/05 改为走真实 401+Basic/Bearer 传输路径并断言 `tr.neg.blocked(真实 negKey)`（同 Host 不同 repo/不同 CredGen/不同 realm 互不命中），并补 negCache 容量上限与成功清除的断言；否则「Host 维度负缓存已收窄」在证据上不可判定。

[P1-5] internal/gateway/auth_suppression_test.go:385-406（T38-16） — 任务书 §5.1 T38-16 要求断言 `auth_realm_denied_total` 计数口径「不双计不吞计」，实测只断言 `AuthFailSuppressedCounts()["realm_denied"]`，未断言 realm 拒绝计数；且 metrics 未提供该计数器的可读快照（internal/metrics/auth.go:29,98,188 仅有原子变量与 /metrics 文本） — 证据：测试断言仅 `mid == before` 与 `after == mid+1`；`AuthRealmDenied` 无 queryable 访问器。修法：在 metrics/auth.go 加只读快照（如 `AuthRealmDeniedCount()`），T38-16 断言首次拒绝 +1、抑制命中不再 +1（不双计）、原计数未被吞（≥1）。另：T38-16 计划 §7 要求的「跨 realm 隔离（两处键）」同 P1-3/P1-4，未断言。

[P1-6] internal/gateway/auth_suppression_test.go:342-361（T38-14 RangeCap） — 断言恒真（空壳）：测试新建 source `cap-src` 并置 `range_cap=1`，随后发出的请求由 `registryadapter.New(host,…)` + `denyRealmPolicy` 服务，路径上不存在该 source 行，任何实现都无法改写它；因此「认证失败不改写 Range 能力记录」未被验证 — 证据：newDenyFixture（:53-100）不创建 source 记录，`f.do` 只走 `ServeRegistry`；断言 `SELECT range_cap FROM sources WHERE id=<cap-src>` 恒为 1。修法：把该 source 与请求实际绑定的 Host/SourceID 对齐（例如用 store 建源并让 adapter/策略指向它），或在请求前后断言 `sources` 表 `range_cap`/`range_at` 列无 UPDATE（含 rowversion/修改时间），并同时断言未写 `SourceEvents` fail 事件（401 中性）。

====================================================================
三、P2（12 条）
====================================================================

[P2-1] internal/gateway/auth_suppression_test.go:116-128（T38-01） — 断言不能区分「Challenge 路径未写状态」与「写了又清除」：fixture 首次即认证成功，`len()==0` 在 clear() 已实现的实现下恒成立 — 修法：在 Challenge 协商后、clear 前抓取 `authFail.len()`，或注入计数/断言 `fail()` 未被调用（可用受控 now + 检查 `idx`/`m` 在 401 阶段为空）。

[P2-2] internal/gateway/auth_suppression_test.go:130-141,208-219,408-416（T38-02/06/17） — 三项只做 `newAuthFailCache()` 的 fail→clear/suppressed 单元断言，不经过 `registryAuthTransport`，因此「生产路径在认证成功后确实调用 clear(scopeKey)」「CredGen/PolicyGen 变化后真实请求重新认证」未被覆盖 — 修法：补一条传输级用例（先制造一次 realm 拒绝→变更 CredGen/PolicyGen→断言再次发出上游请求；以及成功响应后 `authFail.len()==0` 且无残留 idx）。

[P2-3] internal/gateway/auth_suppression_test.go:258-262,264-270（T38-09/T38-10） — T38-09 只调用既有 `preflightStatusIsSourceFailure(404/410)`，未断言任务书要求的 `metrics.SourceNeutral` 事件与「不写抑制表」；T38-10 同样只重复既有 `TestPreflightStatusIsSourceFailure`（parallel_test.go:586）的取值断言，未断言 F02 新增行为（不写抑制表/不写 RangeCap） — 修法：两项各加「认证失败后 `authFail.len()==0`」与（T38-09）中性事件计数断言。

[P2-4] internal/gateway/auth_suppression_test.go:310-313（T38-12） — 「不绕过鉴权」用 `w.Code == 200 → Fatal`，任何 5xx/503 都能通过 — 修法：断言精确 401 且 `X-ML-Auth-Error` 为 `auth_realm_denied`（重新认证而非抑制），并断言上游 anon 命中数 +1（证明真的重新认证）。

[P2-5] internal/gateway/auth_suppression_test.go:316-340（T38-13） — 任务书要求「日志/DB/指标不含原始凭据或 Token（字节级 grep）」；实测未捕获日志，未对 DB 文件字节 grep（只序列化 `ListSources()` JSON），且 secret 仅存在于 fakeCreds 内存，DB 断言无失败可能 — 修法：slog 重定向到 buffer 并字节检查；对 `st` 的 DB 文件 `os.ReadFile` 后字节检查；再对 /metrics 全量输出检查（已有）。

[P2-6] internal/runner/prune_source_events_test.go:38-52（T38-23） — 断言点是新抽出的 `e.pruneDaily`，未断言 `Loop` 每日分支到 `pruneDaily` 这条边；计划 §3.2 原设计是每日块内联 `if err := e.st.PruneSourceEvents(); …`，抽出 helper 属计划外重构（§6.3「不得顺手重构」） — 修法：保留 helper 但补一条对 `Loop` 每日分支（或对 `now.Sub(lastPrune) > 24h` 分支）的调用断言；或在计划中登记该抽取。日志路径本身已验证（logging.Errorf→slog default，T38-21 PASS）。

[P2-7] internal/store/source_events_prune_test.go:66-97（T38-22） — 锁竞争用例依赖 SQLite busy_timeout 等待，实测 `go test ./internal/store -run TestPruneSourceEvents` 耗时 5.15s（其余 4 项 <0.2s）；G4-06 `-count=20` 将额外增加约 100s，且 busy_timeout/驱动 DSN 变更会让该断言变为恒真或超时 — 修法：DSN 显式 `_busy_timeout=0`（或先读取 store 的 busy_timeout 并在测试内设 0），把等待压到毫秒级；同时断言错误文案/码属 SQLITE_BUSY（区分「误报成功」与「其他错误」）。

[P2-8] internal/gateway/authfail.go:63-118,128-165 — 有界性只对 `m` 生效：`fail()` 容量淘汰删 `m` 条目但不删 `idx`；`idx` 仅在 `suppressed()` 命中该 scopeKey 时才清理，因此不同 scope 键持续失败时 `idx` 可无界增长（`idx` 无容量上限） — 修法：`fail()` 淘汰时同步清理对应 `idx[scopeKey][realm]`（主键需可反解 scopeKey/realm，或 `m` 值里存 scopeKey），并对 `idx` 也设上限/定期清扫；同时给 `idx` 长度加断言。

[P2-9] internal/gateway/authfail.go:171-186 + registryprivate.go:290-305 — singleflight 只合并「抑制/拒绝」路径：leader 认证成功后 follower 仍各自发起一次完整上游认证（不复用结果），「并发重复认证风暴」在成功路径上仅由 tokenCache 兜底；T38-11（:272-288）只覆盖拒绝路径 — 结论：不违反契约（§3.1 第 8 条意在拒绝风暴），但计划 §3.1「等待者复用结果」的表述与实现不符，建议登记为计划偏差或在 follower 等待后补「已成功则直接重放」的说明。

[P2-10] scripts/gen_candidate_identity.py:78（提交 0223898） — `--tag` 默认值由 `3.5.30` 改为 `3.5.38`：任务书 §6.3 声明「脚本默认值是否删除不在本任务书范围」，计划 §4 仅把该文件列入 C4 白名单，计划 §3/§8/§9 未登记默认值变更；且 3.5.39 树若漏传 `--tag` 会静默产出 3.5.38 身份（fail-open 方向） — 修法：回退该行，或在计划/C4 说明中显式登记默认值变更并保留 `--tag` 必传校验（`if a.tag is None: error`）。

[P2-11] internal/metrics/auth.go:113-130 与 internal/gateway/authfail.go:180-188 — 为测试在非 `_test.go` 生产代码新增导出/半导出 API（`AuthFailSuppressedCounts`、`len()`），且 `authFailSup` 为全局可变 map、测试靠前后差值规避串扰 — 修法：可接受（无标签高基数风险、reason 封闭枚举），建议在计划登记测试钩子，或改由 `Registry.Handler()` 文本解析断言，减少生产 API 面。

[P2-12] internal/store/source_events_prune_test.go:57-64（T38-20） — 用「已 Close 的 Store」触发错误，测的是 `sql: database is closed`，未覆盖任务书 §3.2 第 3 条语义下的 SQL 执行错误（如表被 DROP/只读库） — 结论：返回 error 的行为已成立（该测试有效但覆盖面窄），建议追加 `DROP TABLE source_events` 后调用应返回 error 的用例。

====================================================================
四、已核实（本机实测，只读）
====================================================================
1. 具名测试 24 项逐项存在且名字与 §5.1/§5.2 冻结名逐字一致：`go test -list 'TestAuthFail|TestPruneSourceEvents|TestRunnerPruneSourceEventsLogsError|TestDailyMaintenanceCallsPruneSourceEvents' ./internal/gateway ./internal/store ./internal/runner` → 24 行（17+5+2），去重后 = 24 = §0.5 冻结数。全部 PASS（gateway 0.43s / store 5.15s / runner 0.08s）。
2. 断言真实性逐项核对：T38-03（上游 anon 命中数不变）、T38-07、T38-11（8 并发 anon==1）、T38-15（匿名键 + 跨 repo 不共享）、T38-16（首拒不计抑制、抑制命中 +1、二次非 200）、T38-18（cut-1 删 / cut+1 留）、T38-19（3 次稳定）、T38-20（返回 error）、T38-21（slog 捕获含 source_events）、T38-22（写锁下不误报成功）、T38-23（7 天前事件被清）、T38-24（checks 表保留）为真断言；问题项见 P1-4/5/6 与 P2-1..5。
3. 既有测试未被削弱或删除：`git diff v3.5.37..HEAD -- '*_test.go'` 的删除行仅 `TestReleaseTarget3535`/`TestReleaseTargetRejectsBaseline3530` 函数名与 3.5.37 期望值（按 §6.3 的 test-only 例外改名/对齐），`main_r4_test.go` 仅期望值 3.5.37→3.5.38；无断言删除。回归抽测 `TestPrivateAuth*|TestBearerTransport*|TestTokenCache*|TestPreflightStatusIsSourceFailure` 全 PASS。
4. 提交拆分与回退独立性（scratch 共享克隆逐提交 `git revert --no-commit` 实测）：af4e38a / 679c0b5 / 7f76948 / 0223898 单独 revert 后 `go build ./...` 与 `go vet ./...`（含测试编译）均 OK，无冲突；四提交文件集两两不相交（C1{gateway/*,metrics/auth.go} / C2{store/*,runner/*} / C3{stale_bench_test.go} / C4{version,main_r4_test,scripts}）。
5. F03 语义：`PruneSourceEvents` 签名改 `error`、cutoff 用 `s.nowTime()`（基线 store.go:1654 已有 `SetClock` 注入，计划 §3.2「Store 增加 now 字段」无需实施，属良性偏差）；SQL 错误原样返回；runner 每日块经 `pruneDaily` 调用并以 `logging.Errorf` 记录（实测走 slog default，T38-21 捕获成功），失败不中断后续（顺序上位于 `Prune`/`PruneSessions`/`PruneBlobFailures` 之后），无其他表保留期改动。
6. 版本 bump：`internal/version/version.go:13` 唯一命中 `const Version = "3.5.38"`；`main_r4_test.go:10` 期望 3.5.38；正/负例断言方向正确（仅函数名错，见 P1-2）；`scripts/check-version.sh` 未在本审查范围内重跑。
7. F02 锁/错误语义：抑制检查点位于 `RoundTrip` 入口且在 `policy.Allows` 之前但键含 `pg<PolicyGen>`+`cg<CredGen>`+realm，不会绕过白名单（T38-16 二次请求非 200）；401/403 不写源故障、不写 RangeCap（代码路径确认）；`clear(scopeKey)` 仅在非 401/403 成功终态调用；`authFail` 键值不含原始凭据/Token（结构上无凭据字段）。
8. 回退 C1 不残留源健康/RangeCap 状态（仅内存缓存与指标，无持久化），C2 回退仅恢复吞错行为。

====================================================================
五、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet 全仓、`scripts/check-version.sh`）未跑：属 G4 范围，本次仅跑受影响包与具名集。
- 生产 realm/allowlist 实际配置与线上 401 观测：无生产访问，`NOT_VERIFIED`（同计划 §10）。
- `g4/test-only-orig/` 原件归档与 `g4/SHA256SUMS` 登记：G4 阶段产物，尚未生成。
- 抑制机制在真实流量/性能下的表现（G5/G6）：未测。
- 并发用例（T38-11、T38-22）在 `-race` 与高负载下的稳定性：未测（见 P2-7）。
