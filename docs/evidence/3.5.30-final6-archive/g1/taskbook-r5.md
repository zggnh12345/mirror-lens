# Mirror Lens 3.5.30 无人值守交付任务书 R5

**状态：R5 独立复核前 / 未冻结。** R5 是唯一当前设计稿；R4 及两份 R4 复核报告不可变保留。R4 终审安全 PASS、存储 4/5 PASS，唯一阻断 ST-04（候选摘要算法的删除项编码）在本稿关闭；两条非阻断建议（Commit 命名、build/vet 空日志台账）一并处理。只有本稿经双独立复核 PASS 才冻结进入实现。

- 基线：`/opt/data/cache/scratch/ml3529` commit `1ee450b69646d431ca5576302d59941d8a7ca963`（3.5.29）。
- 候选worktree：`/opt/data/cache/scratch/ml3530-code` detached 于基线，代码未改。
- 目标：P1 顺序链目标局部失败接力；P2 可信公开 Registry blob 跨源恢复；P3 连续 partial 跨请求保留。
- 授权：用户明确启动 3.5.30 本地开发/验证；不含生产配置/容器/凭据改动、公开 push/tag/release、合并 main、部署。
- 边界：不加 CDN 信任项、不改 FakeIP/代理/DNS/TLS/SSRF、不加依赖、不改 Schema/完整 CacheKey/Cache Epoch。

## 0. 基线实证（G0 基线组）

- Go 1.27.3；`go build ./...` RC0，`go vet ./...` RC0。
- `TMPDIR=/tmp go test -p 1 -timeout 60m ./...` RC0，全包通过（gateway 113.244s）。
- `TMPDIR=/tmp CGO_ENABLED=1 go test -race -p 1 -timeout 120m ./...` RC0，无 DATA RACE，全包通过。
- 默认 scratch/btrfs 下同一 test 命令仅两项配置权限测试 FAIL（`TestMigrateModePreservedDeterministic`、`TestMigrateModePreserved`：实测 700、期望 640）。这是文件系统语义差异，不改测试迎合。四组日志在 `/opt/data/cache/scratch/ml3530-g0/`，命令/环境/真实 RC 台账见同目录 `COMMANDS.md`（build/vet 成功时输出为空、日志 0 字节属预期，RC 以进程台账为准）。
- 源码事实同 R3 §0：targets 镜像→官方→显式fallback；pm 裁官方；pickPartial 按初始URL丢弃；blob 无独立 GHCR fallback；可达 P1 路径是 Docker Hub 默认非 library Manifest 经 fetchSeq 的显式 GHCR fallback；冷 fetchRace 不改；已发 blob 响应须封 trySwitch 与 midFill。
- R3 精确错误分类补正（已由安全复核确认关闭 SEC-R3-02）：只有 `isSourceFault` 剔除 localError/tooLarge/父ctx/budget/`v2auth.ErrPolicyMissing` 后的局部网络错误，以及 redirect 分类器的 `ErrRedirectTargetUntrusted/Disabled/Retired` 三个 sentinel 可接力；先匹配 redirect sentinel，再判一般 policy missing；父取消/budget 优先级最高。

## 1. P1 精确范围与认证取消仲裁（关闭 SEC-R3-01）

只处理请求开始前已由产品 Plan 组装、未试过、仍通过原授权的有序后继目标；不跟随被拒 Location、不新增 host/path/fallback。每个目标独立过 checkTarget、registry policy、DNS/TLS、Origin/Realm/凭据。

- 可接力：①父请求仍活、scope 未耗尽时的单目标 transport/source-fault（沿用 isSourceFault 排除集）；②三个 redirect sentinel 标记的本跳目的地拒绝。一般 `ErrPolicyMissing`、初始 checkTarget 拒绝、resolver 内部错误、父取消/父 deadline/budget 耗尽、本地磁盘/写出/CachePut 错误、竞速输家/抑制均不得接力。
- 失败目标 Body 关闭、lease 恰好释放一次；不跨目标拼 Challenge/Retry-After/来源。
- `fetchSeq/settleTarget` 仅由显式顺序模式参数控制，冷 `fetchRace` 行为原样。
- **认证取消仲裁（冻结顺序）**：本版触及的认证出口（合成认证状态、负缓存、AuthFailed/TokenRefreshError 之前）统一按此优先级裁决：①scope/budget exhausted → budget 通道；②原始父请求已取消/截止（用父 context 原因，不能用 `errors.Is(DeadlineExceeded)` 猜）→ 父错误；③attempt 已结束 → 保留 attempt 取消/timeout 错误链交上层分类；④其余真实认证错误保持旧行为。首次 token 失败、第二次刷新失败、`authSnapshot` 出口都受此约束。
- **token flight owner**：保留共享 fetch 的独立生命周期，但 leader 与 follower 都必须可取消等待返回。leader 使用有界 owner context（不得固定 `context.WithoutCancel(ctx)` 拖满 30s）；follower 等待同时响应自身 ctx 与 flight done；已取消请求路径不再发认证重试。不删除 WithoutCancel 语义本身，改为父取消/attempt 结束时取消该 flight 的 owner 并通知所有 follower，其他同 key 合法等待者可由缓存命中或新 flight 继续。
- `internal/gateway/registryauth.go` 纳入生产修改白名单；R14 分匿名/凭据、首次/二次刷新、leader/follower、snapshot 出口覆盖父 cancel/父 deadline/budget/子 attempt timeout，断言错误链、返回边界、后继拨号数、负缓存与认证错误指标增量。

## 2. P2/P3 准入、身份、namespace（同 R3 §2，不变）

私有 ParsedPath claim 只能由 `ParsePath` 成功解析严格 blob digest 设置；Gateway 从真实 `serveRegistry→ParsePath→serveBlob` 取 claim，逐项比对导出字段、当前路径重解析结果与 Plan。访问器不泄露可修改指针/map/slice；同进程复制值有效但字段被改/借用另一路径无效；非安全沙箱承诺。blob Plan 补 `Repo=name`、`Ref=完整digest`。Identity = 长度前缀编码(CacheKey, ParsedPath 原始规范 Host, repo, 完整 digest) 的 SHA256；原始 Host 与 rememberedHost 分离；不改完整缓存 CacheKey 共享语义。仅限 GET、公开可信 Registry blob、严格 `sha256:`+64hex、非 no-store/private、无客户端 Range/HEAD、已知 Total>0 且≤MaxBytes。

新 namespace `<cache root>/blob-recovery-v1/<identity64>.part/.json`；metadata v1 字段同 R3 §2；≤16KiB；不保存 URL/query/凭据/ETag/LM。Legacy partial 只作不可信 provisional 字节，最终全文可信 SHA 才交付。

## 3. Session、锁、cache root（同 R3 §3，不变）

Store `AcquireRecovery/TryAcquireRecovery` + RecoverySession，内部推导路径；256 固定分片 lock 文件（永不在线 unlink）+256 本地 shard gate；每 session 独立 FD；Try 非阻塞、Acquire 可取消有界等待；不支持/权限/IO 与 busy 区分，不支持时 fail closed。产品不支持两个服务共享 CacheDir；跨进程只测 RecoverySession 文件原语。锁偏序：Gateway CacheKey 锁 → Recovery gate → stable flock →（全文验证后）blob 锁 + 原子 DB 事务 → Open FD → 释放 blob 锁。GC 只 TrySession→锁内重检→删，不取请求锁/blob锁/DB事务。legacy 导入用新 Session + 旧 BeginFill + 旧 part 独立严格 flock 三重保护。

## 4. 恢复数据流、发布与去重目标校验（关闭 R3-ST-01）

- 状态机、Range/206/200/412/416、零起最多一次、全文 SHA 校验同 R3 §4。**文字消歧**：Have=0 只接受严格完整 200 或严格完整 206（start=0/end=total-1）；200 忽略 Range 仅用于 have>0 的 restart-required，不用于 have=0 合法完整响应。
- **去重目标实际文件校验（R3-ST-01 修复）**：恢复发布持 blob 锁后，若目标 sha 文件已存在，禁止直接照 `cache.Commit` 的 stat-存在即去重。必须在同一 blob 锁内打开将被服务的实际文件 FD，核长度=total 且完整重算 SHA256=digest；匹配才允许去重并在同一 tx 建索引；不匹配则保留已验证 part、不建有效索引、fail closed 返回恢复失败（不得无锁覆盖共享 blob，不得把坏目标发给客户端）。若设计为同锁内安全替换，必须先确认无其他 CacheKey 引用该 sha，替换后重开校验，再建索引。R12 新增子场景：同 SHA 已存在且完整正确、等长损坏、长度错误、有其他 CacheKey 引用、GC 屏障各一；断言坏文件零进入恢复响应。
- **原子索引**：新增恢复专用 store 方法，单 DB tx 同时写 cache_entries 与 blob 引用，不调用绕 tx 的旧 `BlobUpsert`；tx 内所有 SQL 走同一 conn。先用**恢复专用内容发布函数**（不得直接复用旧 `cache.Commit`，因其 stat-存在即去重的分支会服务坏文件，见上一条去重校验）把验证过的恢复文件发布到 blob 路径并持 blob 锁，tx 成功、Open 已提交 FD，再释放 blob 锁；任一失败不发成功头，物理孤儿由 GC 可识别。不复用 `serveCached` 的二次 open/ServeContent 条件请求路径。
- **no-store/错误头裁决（关闭 SEC-R3-04）**：新 namespace 准入同时检查当前 Response 的 Cache-Control/private；首次冷流在发头前拒绝建 partial（原普通单源语义不改）；恢复请求遇 no-store/private 响应不 append、不持久化该响应字节，安全失败并清理本 Identity（不悄悄转普通流或另源绕过）。所有新恢复失败在写状态前设 `Cache-Control: no-store`，清除残留成功 CL/ETag/LM/Content-Range/Docker-Content-Digest；401/429 只携最终选定错误自己的允许头，不拼接此前目标。错误码仅日志/指标，不新增公开 X-ML-Error。R12/R19/R20 补 Response no-store/private 而 Plan 可缓存的真实反例，以及新 507、协议耗尽、完整校验失败的头断言。
- **H2/失败终止断言（关闭 SEC-R3-03）**：R04 分两类——reset/短读构造确实不足 total，断言非成功终止且 body 长度不足；完整长度 hash 错允许 len(body)==total，但读取必须得到非 nil、非纯 EOF 的 stream 错误，不得当普通完整 EOF 成功；两类均无第二状态、peer 请求数 0。client cancel 单列，不冒充 RST 证明。`panic(http.ErrAbortHandler)` 必须在 ServeHTTP 所在 goroutine 抛给 net/http，不可在 reader goroutine panic 或捕获后正常 return。生产入口当前明文 ListenAndServe，H2 能力用 TLS/ALPN httptest 实测，不写成生产已启用。未证明 reset 即 G5 阻断。
- 错误/取消/预算/低盘/摘要事件表同 R3 §5；checkpoint 写盘先行、reader done 屏障、撤 meta 优先同 R3 §4/§5。

## 5. 指标接线（关闭 R3-ST-02）

`blob_recovery_digest_mismatch` 等本版固定低基数计数器改由 `internal/metrics/blob_recovery.go` 定义，并在 `internal/metrics/metrics.go` exporter 接入（参照现有 `writeMidfill` 的接入方式）；两者及具名测试纳入生产白名单。无 URL/Identity 动态 label；R12/R22 增加 Handler 前后增量断言。若改为只记日志错误码，须删除独立指标承诺并重审，不静默降格。

## 6. G0 与 G4 对象分离（关闭 R3-ST-03）

- **G0 基线组**：只在不可变 `1ee450...` 基线串行记录 build/vet/test/race 及默认 TMPDIR 与 /tmp 两种环境差异；本稿 §0 四组证据已实测，身份/命令/环境核验后可复用，race 已 RC0。不得把实施后候选结果记入 G0。
- **G4 候选组**：在最终候选代码摘要上另跑全套 build/vet/test/race + gofmt 空 + 具名 R 集 `-count=20 -v` + `-list` 核 manifest；显式 `-count=1` 避免缓存；新日志 ID，失败原件保留。两组互不替代。

## 7. 候选身份、manifest 与 Docker 映射（关闭 R3-ST-04）

不要求 commit。冻结可重放 manifest 算法（关闭 R4-ST-04）：manifest 是本次交付的**受控文件全集**，只枚举白名单内本版生产源码/测试/构建输入中实际存在的文件（含未跟踪的新增文件）；删除项不进内容摘要，只在 dirty 清单单列。逐行二进制编码为：存在文件 `<relpath> <mode> <file_sha256>`，删除项 `<relpath> D -`（`-` 为字面占位，删除项没有内容哈希，不参与文件字节聚合）；按 `<relpath>` 字节序排序；`candidate_code_digest = SHA256(逐行以 "\n" 结尾的顺序拼接)`。明确排除集合固定为 `docs/evidence/**`、`.git/**`、构建产物（二进制/缓存/镜像 tar），这些既不入 manifest 也不影响聚合。删除项只用 dirty 清单表达即可满足可重放性，无需为其编造哈希。每条正式命令与构建记录前后重算 manifest，变化即失效。身份分列 `baseline_commit`、`candidate_code_digest`、dirty 清单（含删除项）。Docker `COMMIT` 传 `candidate-sha256:<digest>` 并原样从 OCI revision 读回；不得把 64 位内容摘要冒充 40 位 commit，也不得传基线 SHA 冒充候选提交。构建件 SHA/参数/候选摘要放树外清单或证据包关联，避免自引用。

## 8. 测试矩阵映射（关闭 R3-ST-05）

R01–R24 场景同 R3 §8（全部 TO_VERIFY）。G1 冻结以下逐 ID 映射；TestName 尚未写码时保持 TO_VERIFY，实施后 `-list`+`-v RUN` 核实。

|ID|测试落点（拟定文件/TestName）|生产入口|关键断言|
|---|---|---|---|
|R01|gateway/p1_sequence_test.go TestP1SequentialFallback|PlanParsed→fetchSeq|prev 顺序、官方 source-fault 后 GHCR fallback 恰一次；冷 fetchRace 不变|
|R02|gateway/p1_terminal_test.go TestP1NoInventedFallback|serveBlob|blob/library/custom/private/no-fallback 零虚构目标|
|R03|gateway/recovery_cold_test.go TestColdStreamCreatesRecovery|serveBlob 真 socket|首字节早于 EOF；真实磁盘 n；Reset 后本响应失败、无 peer；二次 GET 读新 namespace|
|R04|gateway/recovery_h2_test.go TestH2AbortModes|真实 h2 server|reset/短读长度不足；hash 错完整长度但非 EOF 成功；零第二状态/peer|
|R05|registryadapter/claim_test.go TestOpaqueClaimBoundary|ParsePath→serveBlob|零 claim/copy/tamper/路径不符/原始与 remembered Host 分槽|
|R06|gateway/legacy_import_test.go TestLegacyProvisionalImport|serveBlob|锁内算 hash、无 URL 拨号、全文 SHA 才交付、双 Identity/GC 交错|
|R07|gateway/recovery_range_test.go TestCrossSourceRange|serveBlob|B 严格 206 Range=Have；验证前零成功头/body|
|R08|gateway/recovery_validator_test.go TestNoCrossOriginValidators|serveBlob|ETag 同/异/缺/弱；旧条件头不外送|
|R09|gateway/recovery_http_200_test.go TestHaveZeroFullResponses|serveBlob|have0 完整 200/206 成功；have>0 的 200 不 append|
|R10|gateway/recovery_416_test.go TestRestartRequired|serveBlob|412/416 合法 N≤Have；非法/溢出；全局最多一次零起|
|R11|gateway/recovery_bounds_test.go TestHeaderAndBodyBounds|serveBlob|多值头/错 Range/编码/短读/超长/stall|
|R12|gateway/recovery_commit_test.go TestAtomicPublishAndDedup|serveBlob + cache|摘要错 502 no-store；去重目标正确/损坏/引用/GC；tx 两写/commit/Open 失败零成功头|
|R13|gateway/recovery_auth_test.go TestPerTargetAuth|serveBlob|A/B 不同 Realm/gen；凭据只到合法目的地|
|R14|gateway/token_cancel_test.go TestTokenCancelArbitration|registry auth|匿名/凭据首刷/次刷/leader/follower/snapshot × cancel/deadline/budget/子timeout|
|R15|gateway/recovery_revoke_test.go TestRevokeBeforeDispatch|serveBlob|撤权后旧源零拨号、新合法源可试|
|R16|cache/recovery_lock_test.go TestRecoveryLocks|Store session|独立 FD、本地 gate、Try/cancel、重复 Release、error/busy|
|R17|cache/recovery_crash_test.go TestCheckpointCrash|Store session|各 Sync/Close/rename/dirsync/Reset 窗口；重开 stat/hash|
|R18|janitor/recovery_sweep_test.go + api 用例 TestNewNamespaceSweep|Janitor/API|PartialTTL>0、scope=all 年龄门、活跃跳过、稳定锁不删、DiskUsage 不重复|
|R19|gateway/recovery_disk_test.go TestDiskAndBudget|serveBlob|低盘/短写/FSFree 失败/预算 Drop/cancel checkpoint；resume 507 头|
|R20|gateway/recovery_regression_test.go TestOldNegativeCases|旧入口|具名旧用例：`partial_bind_test.go:32,62,85`、`stream_switch_test.go:227,247` 原样保留；private/Range/HEAD/parallel/no-store 回归|
|R21|gateway/p1_http_semantics_test.go TestP1Headers|流式/fetchSeq|本跳 deny→后继成功/429 无旧头；真 policy missing 零后继；旧 401/403 不变|
|R22|gateway/recovery_metrics_test.go TestRecoveryScoring|Handler|分 network/deny/cancel/budget/digest/IO；计数器增量、Outcome/吞吐中性、无动态 label|
|R23|gateway/recovery_perf_test.go TestRecoveryPerf|serveBlob|首流 TTFB 早于 EOF；恢复前零字节；RSS/磁盘/FD/session 回稳|
|R24|隔离集成 runbook TestRollback|3.5.29 副本|旧 HIT/冷下；新 namespace 不被旧 janitor 清；精确清理只删新 namespace|

## 9. G0–G8 与门禁（同 R3 §8，修正 G0/G4 对象）

G1：本稿双独立复核 PASS 后冻结 SHA。G2：候选 worktree/checkpoint，RED→实现→GREEN，改白名单先重审。G3：未参与实现者审最终摘要。G4：见 §6 候选组。G5：真实进程+socket，受控结果标 CONTROLLED_PASS；H2 用 TLS/ALPN 实测 reset。G6：同 fixture 串行基线和候选、20 样本、并发 1/3/8；固定 8MiB/64MiB/一个大对象；报告 TTFB/总时长 p50/p95、每源字节、恢复偏移、RSS/CPU/Disk/FD/session；普通首字节早于 EOF、恢复验证前 client bytes=0；执行前冻结阈值。G7：`docs/evidence/3.5.30/` 按门归档，SHA256SUMS 自检，代码摘要排除 evidence。G8：隔离旧版回滚 + 精确 runbook；只清本轮进程/数据；最终区分本地验证/提交/发布/部署。

## 10. 生产修改白名单（候选，复核后冻结）

- `internal/adapter/registryadapter/registry.go`（claim、Repo/Ref、Identity accessor）
- `internal/gateway/registry.go`、`gateway.go`、`stream.go`、`registryprivate.go`、`registryauth.go`、`abortconn.go`、新增 `blob_recovery.go` 及具名测试
- `internal/cache/cache.go`、`gc.go`、新增 `recovery.go`/`recovery_test.go`
- `internal/store/accel.go`（或新增专用文件）恢复专用原子事务及测试
- `internal/metrics/blob_recovery.go`、`internal/metrics/metrics.go` 及计数测试
- 具名测试文件（§8 落点）、`internal/version/version.go`、`internal/version/release_target_test.go`、3.5.30 文档/证据
- 不改 main.go、DB Schema、Epoch、完整缓存 key、Dockerfile、go.mod/sum、redirect trust、配置默认值、代理/网络。
- 白名单外生产文件需先出 R5 并重审。

## 11. 版本、制品与收尾

版本唯一常量 3.5.30；`scripts/check-version.sh` 正负例；`-version` 实测；Docker 身份按 §7 的 `candidate-sha256:<digest>`；隔离 OCI version/revision/healthz 读回。提交/发布/部署不含在授权内：`LOCAL_CANDIDATE_READY` 与 `PUBLISHED/DEPLOYED` 分列。回滚 runbook 必须可执行（隔离 config 解析真实 CacheDir、canonical 根、白名单扫描、逐文件 SHA/容量、只删新 namespace），G8 未实证不提前 PASS。

## 12. 复核 Finding 关闭映射

|Finding|关闭位置|
|---|---|
|SEC-R3-01 token 取消/leader|§1 仲裁顺序+flight owner+registryauth.go 白名单+R14|
|SEC-R3-02 错误分类|R3 补正已关，§0 记录|
|SEC-R3-03 H2 断言|§4 R04 分类断言（R4 安全终审 PASS）|
|SEC-R3-04 no-store/错误头|§4 裁决+R12/R19/R20（R4 安全终审 PASS）|
|R3-ST-01 去重目标校验|§4 实际 FD 长度+SHA+R12（R4 存储终审 PASS）|
|R3-ST-02 指标接线|§5 metrics 白名单+R12/R22（R4 存储终审 PASS）|
|R3-ST-03 G0/G4|§0+§6（R4 存储终审 PASS）|
|R3-ST-04 候选摘要/Docker|§7 可重放 manifest 编码（R4 存储原 CHANGES_REQUIRED，本稿 R5 修复）|
|R3-ST-05 测试映射|§8 24 行 manifest（R4 存储终审 PASS）|
|R4 存储非阻断建议|Commit 命名→§4 恢复专用发布函数；空日志台账→§0 COMMANDS.md|

R5 仍是复核前提案，不把 reviewer 自报当关闭。新双审回源逐项核验本节映射后，PASS 才冻结进入 G2；否则保留报告出 R6，不改产品源码。
