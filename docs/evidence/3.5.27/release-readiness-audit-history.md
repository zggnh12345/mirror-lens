# 3.5.27 发布就绪复核（历史快照，截至 552/00358a2 阶段）

> **历史文件，不用于当前判定。** 本文件保留演进过程（含已修复的 P0/P1 与阶段性 PARTIAL）。当前发布就绪结论见同目录 `release-readiness-audit.md`（2026-12-02 终审）。

复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.27-impl`，HEAD `1977186`，基线 `7a3985ca`，领先基线 15 个提交。
权威依据：`docs/3.5.27-unattended-delivery.md` §12–§19、§23。

## 结论

**未达到 RELEASE_READY。** 目前属于「G2 实施部分完成 + G4 部分通过」，不是任务书意义上的完成。

- 设计与 G1 冻结：PASS（`deleg_a09d9fcc`，FREEZE_SHA 已记录）。
- 实现：数据面（Schema/迁移/Endpoint CRUD/探测写回/代次/选择/Realm 隔离）已落地并有单测；**合并（merge）功能整块未实现**，与冻结设计 §31、T106–T111 冲突。
- 生产接线：Endpoint 级探测在 `main.go` **未启用**，T61/T64 在生产是死代码。
- G3/G5/G6/G7：未开始或只有单点真实验证。
- G8：不满足（见门禁表）。

## 门禁对照

| 门禁 | 任务书要求 | 实际 | 判定 |
| --- | --- | --- | --- |
| G0 | 基线/Source ID/Schema/Runner/Gateway 取证 | 已有 G0 报告与三线报告 | PASS（历史） |
| G1 | 设计冻结 + 独立复核 | FREEZE_SHA `e72643a6…`，复核 PASS | PASS（历史） |
| G2 | 实施完成且无越界 | 数据面已实现；合并未实现；UI 刚加未验证 | **未完成** |
| G3 | 实施后的独立复核（26 项） | 只有 G1 设计复核，无实施复核 | **未开始** |
| G4 | build/vet/test/race/-count=20/容器/版本门 | build、vet、gofmt、全量 test、**全量 race**、`-count=20 runner/store`、**容器构建**、版本门均通过；gateway `-count=20` 跑动中 | **通过** |
| G5 | 隔离双 Endpoint（IPv4+IPv6、TLS/Realm/内容差异、故障注入）+ 真实 Registry | 仅单 Endpoint 真实 alpine manifest 拉取；无双 Endpoint 隔离环境、无 IPv6、无故障注入 | **未完成** |
| G6 | 3.5.26 基线性能对照（吞吐/TTFB/锁等待等） | 无任何基准数据或报告 | **未开始** |
| G7 | 任务书列出的文档 + docs/evidence/g4-g6 原始日志 | 缺 acceptance/performance/release-notes、design-freeze 指定路径、baseline/多份 inventory、g4-g6 目录 | **未完成** |
| G8 | 全部门禁 + 迁移真实数据验证 + 单票/锁序/安全/Cache | 见下方阻断项 | **不满足** |

## 发布阻断项（按 频率×后果×修复成本 排序）

### P0-1 Endpoint 探测未接入生产，T61/T64 实际不生效
`internal/runner/hostprobe.go:79` 定义 `EndpointProbe bool`，`hostprobe.go:352` 只有为 true 才 `ListDueEndpointProbes`；生产构造点 `main.go:558-576` 的 `HostProbeOptions` 没有该字段，全仓仅测试置 true（`hostprobe_test.go:554`）。
后果：`source_health_scope` 不会有 `endpoint:*` 行、`checks.endpoint_id` 不会有生产数据，T61 的 `fails>=3` 永不触发、T64 的 `tls_ok=0` 永不出现；多 Endpoint 始终选 preferred，故障切换不可用。修复成本：1 行 + 真机验证，但必须确认探测配额/并发不放大。

### P0-2 合并功能整块缺失，违背冻结设计
冻结设计 `3.5.27-design-freeze.md:53/121/154-159` 要求合并向导、`merged_into`、旧 ID 别名/301/410、X06 合并锁三测。代码仅有列与 `retire` 写入：`canonical.sql:60`、`endpoints.go:365`；无 `MergeNode`/合并 API/别名解析/UI 向导（全仓 grep `merged_into` 仅 4 处，无 merge 实现）。
后果：T106–T111 无法通过；合并语义（Trust/Realm/Caps 冲突拒绝、active Round 拒绝、迟到写入拒绝）完全未实现。修复成本：高（Store 事务 + Runner 锁 + API + UI + 测试）。

### P0-3 T01–T120 逐项验收：25 项 UNVERIFIED、40 项仅 COVERED
已生成台账 `/opt/data/cache/scratch/rv/t-matrix-ledger.md`：**PASS 55 / COVERED 40 / UNVERIFIED 25**（共 120）。任务书 §15 明确 TESTS_PASS ≠ IMPLEMENTED ≠ ACCEPTED，COVERED 不能当 PASS。

台账回源后确认的实现缺口（非测试缺口）：
- **T77**：`Store.AddSource`（`internal/store/store.go:458`）整个事务不写 `source_endpoints`，与「创建 Node 时创建初始 Endpoint」不符；实机链路也是先建 Node 再单独 POST Endpoint。
- **T95 / 冻结设计 §10/§11/§28**：`roundRegister`（`internal/runner/round_lifecycle.go:59`）直接 `rd.members[id]=…` 覆盖，无「已注册则拒绝」；`p0_1_pipeline.go:107-118` 由 `slotForSource(s.ID)` 的 `tryStartTicket` 保证同一 Node 单飞，所以**同 Node 双 Endpoint 不会双注册**，但冻结设计要求的「同轮 Endpoint 网络失败 → 更新票据 endpoint 维度、epoch+1、不二次 roundRegister、seal 后停止」在代码中**没有实现**。这是架构与冻结设计的实质差异（Node 单票靠 slot 单飞成立，Endpoint 级切换语义缺失），不是单纯的测试缺口；`coord_test.go:301` 只测了 seal 后拒绝。
- **T115**：迁移的 DDL、`copyAll`、`backfillEndpoints`、`schema_meta` 不在同一事务（`cmd/db-migrate/main.go`），靠 staging 清理保证无半迁移，属实现形态与规格不符，补测试无法转 PASS。
- **T11**：`TestNormalizeEndpoint` 只有 4 个合法用例，没有非法 scheme/空 host 断言；此前证据表把它标 PASS 是误报，已按代码事实改为 UNVERIFIED。
- **T40/T49/T98**（同 Node 多 Endpoint 单票/分母）：Node=Source 结构上 Endpoint 不进入投票集合，但没有任何双 Endpoint 同轮投票测试；发布前必须有 Engine 层证据。
- **T26/T27**（凭据/AAD 不变、健康不复制）：迁移无断言，安全红线只能算未验证。

其余 UNVERIFIED：T38、T81、T89、T91–T93、T103、T104、T105、T106、T108–T111、T117、T119。

### P1-1 迁移只验证了新建库与合成夹具，未验证真实 3.5.26 数据库
`db-migrate verify` 的真实输出是 `baseline=fresh`；`cmd/db-migrate` 测试用构造夹具（TestUpgrade356*），没有生产库副本的迁移前后行数/ID 映射/回滚证据。G8 明确把「迁移没有真实数据验证」列为不得发布。

### P1-2 前端 Endpoint 面板刚写入、未实机验证
本轮在 `internal/api/web/index.html` 与 `app.css` 增加 Endpoint 管理（列表/添加/首选/启停/退役/上限 16），`go build` 通过（embed 有效），但未提交、未在浏览器做 T84/T85/T90/T103 实机验收；且合并向导缺失意味着 T89 无法满足。

### P1-3 G5 隔离环境缺双 Endpoint/IPv6/故障注入
任务书 §16.1 要求 1 Node 2 Endpoint、IPv4+IPv6、TLS 不同、Realm 不同、内容不一致、中途失效。现有真实证据只有单 Endpoint 的 alpine manifest 403→200；无双入口、无 IPv6、无 TLS/内容差异、无中途失效。

### P1-4 G6 性能对照完全缺失
无 3.5.26 基线、无 10 种组合、无吞吐/TTFB/锁等待/内存/goroutine 数据，`docs/3.5.27-performance-report.md` 不存在。

### P1-5 G3 实施独立复核缺失
G1 设计复核 PASS 不能替代 G3。26 项实施检查（单票、byte-level 迁移、锁序、Realm、Cache、UI 双轨、反向注入）没有独立报告。

## 本轮已实测通过

- `gofmt -l .` 无输出；`git diff --check` 退出 0。
- `go build ./...` EXIT 0；`go vet ./...` EXIT 0（含未提交 UI 资源）。
- `go test ./... -count=1`：全包 ok（gateway 114.6s、store 19.7s、api 17.1s、runner 9.8s）。
- `go test -race ./... -count=1 -timeout 30m`：**EXIT 0，全包 ok**（gateway 197.6s、store 85.7s、runner 37.6s、scheduler 27.6s、auth 18.6s）。
- `go test -count=20 ./internal/runner ./internal/store`：**EXIT 0**（runner 166.0s、store 301.9s）。
- 容器构建：`docker build -t mirror-lens:3.5.27-g4 .` 成功，image `f6647b40…`（24.9MB）；容器内 `-version` 输出 `mirror-lens 3.5.27`。
- 真实静态二进制：`mirror-lens 3.5.27`，`/healthz 200`；setup/login/me/建源/加端点/重复 400/首选/停用/退役/无 CSRF 403，`FAILS=0`。
- 真实 DB：`ok schema_version=3.5.27 baseline=fresh hash=75bfb6…`。
- 真实上游：`/v2/library/alpine/manifests/latest` 403→200 OCI index 9218B。
- T61/T64/T65 具名测试 PASS；T65 实测抓到并修复 Realm path 折叠缺陷（`normalizeRealmKey`）。

## 本轮仍在跑（结果未回）

- `go test -race ./... -count=1 -timeout 30m`（proc_404bede521b5）。
- `go test -count=20 ./internal/runner ./internal/store`（proc_ad24ba746b02）。
- gateway 的 `-count=20` 首次 `FAIL`：go test 默认 `-timeout 10m` 在 600.023s 触发 panic，属**测试超时**，不是业务断言失败。改用 `-timeout 55m` 复跑：**EXIT 0，ok 2272.778s**。
- G4 完整门：`gofmt`/`diff --check`/`build`/`vet`/`go test ./...`/`go test -race ./...`（前轮全包 ok）/`-count=20 runner+store`/`-count=20 gateway`/容器构建/版本门/db-migrate 全部通过。

## 建议的最小发布路径

1. 接 `EndpointProbe: true`，重建二进制，做双 Endpoint 隔离环境故障注入（T61/T64/T83/T86/T87）。
2. 实现合并最小闭环（T106/T108/T110/T111 + X06 三测）；这是最大工作量，若不在本期范围，必须由用户书面缩小范围并同步修改任务书与 G8。
3. 建 T01–T120 台账，逐条落 PASS/COVERED/UNVERIFIED，缺口补测。
4. 真实 3.5.26 库副本迁移演练（行数/ID/回滚）。
5. 跑全量 race + `-count=20` runner/store/gateway + 容器构建。
6. G5 双栈隔离环境、G6 性能报告、G3 实施复核、G7 文档归档。
7. 全部通过后才进入 G8 与推 main/合并/Tag（需授权）。

## 复核边界

本报告只读代码与既有证据，未改生产配置/数据库；UI 改动为本轮未提交工作树内容，已注明未验收。所有临时凭据/token 均已 `[REDACTED]`。

## 复核方法边界（§21.7 / §24.6.6）

- 本轮 T01–T120 台账由独立 agent 生成，主控按 §21.7 **未直接采信**：已回源抽核 `TestNormalizeEndpoint`（`endpoints_test.go`）、`roundRegister`/`round_lifecycle.go:59`、`Store.AddSource`（`store.go:458`）、`cmd/db-migrate/main.go` 迁移调用链，并把台账中的 T11/T77/T95/T115 结论固化到上文。其余 116 条仍属 **TO_VERIFY（未经主控逐条回源）**，不得当作已验收。
- 任务书 §3101 独立性限制：同一基础模型下的 agent 结论只能称「流程独立复核」，不能声称模型独立或独立人员保证。本轮台账是候选结论，不是 G3 PASS。
- G4「另外执行」八项：全量 Schema 测试、迁移重复执行、并发故障注入、Endpoint 选择、认证安全、Race 已有具名测试或本轮实测；**容器构建本轮实测通过**；**版本门**（`internal/version.Version=3.5.27`）已实机与容器内确认。但 `docs/evidence/3.5.27/g4/` 下没有本轮 3.5.27 的原始日志归档（现存 g4 日志多属 3.5.18 等旧版），违反 §15「保存原始日志与退出码」与 §18「不得把摘要替代原始日志」。归档仍为 G7 阻断项。

## 本轮实做修复（2026-12-02，commit 982ca0d）

不停在报告上，按 P0 缺口落代码并实测：

1. **Endpoint 探测接入生产**：`main.go` 的 `HostProbeOptions` 置 `EndpointProbe: true`；移除 endpoint 作业上误用的 `multi_origin_hosts` 调度白名单过滤（它把镜像域名 Endpoint 整批丢弃），保留 probe guard 的 SSRF/私网管控；未配置代表性仓库时回退通用探测仓库。
2. **健康判据修正**：Endpoint 级只把 `ReasonTransportError`（dns/connect/timeout/tls）计失败；401 challenge / NAME_UNKNOWN / content_mismatch 属正常可达，不再累计 3 次失败误排除正常源。TLS 失败只认明确 `transport=tls`（T64）。新增 `TestEndpointProbeOnlyTransportErrorsCountAsFailure` 四子例 PASS。
3. **T77 建源初始 Endpoint**：`Source.CreateInitialEndpoint` 显式 opt-in，面板 `POST /api/sources` 在同事务内创建 `origin=base_url 原字节` 的启用/首选 Endpoint；内部调用与迁移路径保持 0-Endpoint 等价性，不破坏 Stage E2。新增 Store 层与 API 层双具名测试 PASS。
4. **T11 输入校验收紧**：`NormalizeEndpoint` 显式拒绝 userinfo / path / query / fragment（此前静默截断），新增 `TestT11_NormalizeEndpointRejectsInvalid` PASS。
5. **前端 Endpoint 面板**（上一轮未提交内容一并入库）：`web/index.html` + `app.css` 逐条展示/添加/首选/启停/退役/上限 16；新增 `TestEndpointUIContract` 静态契约断言 PASS（T84/T85/T90/T103）。
6. 静态门：`gofmt -l` 空、`git diff --check` 0、`go build ./...` 0、`go vet ./...` 0、`go test ./... -count=1` 全包 ok。

台账随之更新：**PASS 62 / COVERED 37 / UNVERIFIED 21**（原 55/40/25）。→ 2026-12-02 后续批次再更新为 **PASS 68 / COVERED 38 / UNVERIFIED 14**（见文末增量章节）。其余 21 项（合并 T106–T111、T115 单事务迁移、T119 进程恢复、T40/T49/T98 引擎层单票证据、真实 3.5.26 库迁移等）未伪装成 PASS。

**仍未达 RELEASE_READY**：合并功能整块缺失、G3 实施复核、G5 双栈隔离环境、G6 性能、G7 归档、T01–T120 剩余 21 项。

## 本轮实做修复（2026-12-02，commit 44f6450）：真实 3.5.26→3.5.27 迁移 + T95/T98

针对上一节剩余阻断项继续落代码并实测，不伪装 PASS：

1. **修复真实迁移链缺陷（G8 / P1-1）**：用冻结基线 `7a3985ca` 的 canonical.sql 构造带真实数据的 3.5.26 库（4 Node 含显式端口 `https://ghcr.io:8443`、http、8 条 checks、scope、host_caps、tokens/blobs/cache），跑 `db-migrate migrate --baseline 3.5.26`。首次失败暴露两个真实缺陷：`migrationPlan.validate()` 只给 `3.5.14` 开「Canonical 直复制」，3.5.26 被误要求不存在的 `docker_cap/ghcr_cap` 旧列；`host-caps` 阶段又把 3.5.26 当旧版调用 `backfillHostCaps` 查 `docker_cap`。已在 `cmd/db-migrate/main.go` 两处补 `3.5.26` 基线识别。
2. **真实数据逐表核对**：`check3527.py` 21 项断言 `FAILS=0`——sources/checks/scope/host_caps/trusted_mappings/tokens/blobs/cache_entries 行数与逐列等价；`sources.base_url` 字节不变（Stage E2 等价性）；`sources.generation=1/retired=0` 派生正确；`checks.endpoint_id`/`scope.endpoint_id` 回填为所属 Node 的 Endpoint（1..4，非 0）；Endpoint 每 Node 一条、显式端口 8443 保留、`gen=1/enabled=1`；序列高水位保留。`db-migrate verify --db out3527.db` 输出 `ok schema_version=3.5.27 baseline=3.5.26 hash=75bfb6bec6886797ff3172fa41b30430cbe87e13d5fe0ed55ccd2719f88f394d`。
3. **回归测试固化**：新增 `TestMigrate3526To3527EndToEnd`（`cmd/db-migrate/main_3526_test.go`），用 embed 的 `canonical_3.5.17.sql` 建 fixture 并先校验结构指纹等于冻结 `bfc7f2f9...`，跑完整迁移链、源库字节不变（回滚）、verify、数据保真、端口保真、序列高水位。`-count=1` PASS；`TestMigrate3514To3517AndRollback`、`TestMigratePreservesSequenceHighWater` 同批复跑 PASS（未破坏旧基线）；db-migrate 全包 `ok ... 24.043s`。
4. **T95/T98 单票强制**：`roundRegister`（`internal/runner/round_lifecycle.go`）此前直接 `rd.members[id]=…` 覆盖、无「已注册则拒绝」，与冻结设计 §11 冲突。已补 `(Round, Node)` 唯一注册拒绝，第二个 Endpoint 载体不得二次注册/抢占位。新增 `TestT95_RoundRegisterRejectsDuplicateNode`（重复注册被拒、成员不被覆盖、seal 后拒绝、不同 Node 各自可注册）与 `TestT98_EndpointsDoNotIncreaseRoundMembers`（共识分母=Node 数，Endpoint 不增票），targeted PASS。
5. **全仓静态门与测试**：`go build ./...`、`go vet ./...`、`git diff --check` 全 0；`go test ./... -count=1` 全包 ok（含 gateway 114.6s、store 19.3s、runner 10.2s、db-migrate 30.3s）。提交 `44f6450`。

台账增量：T95、T98、真实 3.5.26 库迁移三项由上轮 UNVERIFIED/COVERED 转为有具名测试或真实运行证据。**仍未达 RELEASE_READY**：合并功能（T106–T111，Store 层子任务在跑）、T115 单事务迁移形态、T119 进程恢复、G3 实施复核、G5 双栈/故障注入、G6 性能对照、G7 归档仍未闭环。



## 本轮实做修复（2026-12-02，commit a94da48 / ac94f1f）：合并 Store 层 + T115 + G4 复跑

1. **真实 3.5.26→3.5.27 迁移链（44f6450）**：构造带真实数据的 3.5.26 库跑迁移，暴露并修复 `validate()` 与 `host-caps` 阶段漏认 3.5.26 Canonical 直复制基线的两个真实缺陷；21 断言 FAILS=0、verify ok、迁移重复执行 34 表逐行零差异、源库字节不变。
2. **T95/T98（44f6450）**：`roundRegister` 重复注册从覆盖改为拒绝，Node 单票 + Endpoint 不增票有具名测试。
3. **T115（a94da48）**：发布前故障注入证明「提交前外部只见旧版本」；明确标注 staging+硬链接与规格「单事务」文字差异，保留 TO_VERIFY 不冒充 PASS。
4. **Store 层 Node 合并（ac94f1f）**：`MergeNodes` BEGIN IMMEDIATE 单事务；不删行/不改历史 source_id/不改凭据；逐 Host 冲突拒绝不取并集；Endpoint 复制防重复；进程内并发立即冲突；中途失败整体回滚。7 具名测试 + `-race` PASS。T106–T111 数据面闭环，但 **API 层入口 / 旧 ID 301-410 兼容 / 合并向导 UI / active Round 拒绝仍未实现**。
5. **G4 在最终代码复跑**：44f6450 时 `go test -race ./...` EXIT 0；因后续又改了 merge.go，最终批次（race + count20 runner/store/gateway）正在 `g4-final-ac94f1f.log` 后台执行，未完成前不把旧结果当最终结论。

**仍未达 RELEASE_READY**：合并 API/UI/旧 ID 兼容、G3 实施复核、G5 双栈隔离环境+授权真实 Registry、G6 性能对照、G7 文档归档、T115 形态裁定、T119 进程恢复、T01–T120 剩余未验证项、G4 最终批次结果待回。



## 本轮实做补完（2026-12-02，commit 1e3e9d3）：Node 合并 API 层 + 旧 ID 兼容

1. **ResolveMergedNode**（Store）：沿 merged_into 链解析旧 ID 到活跃 Node，带多级链、防环、不存在拒绝；`TestMerge_ResolveMergedNode` PASS。
2. **POST /api/sources/{keep_id}/merge**：guard+csrf、confirm 强制、错误映射（409 冲突/409 并发/404 不存在）；业务判定全下沉 Store。`TestSourceMergeHTTPContract` PASS（含「冲突后双方仍存活」断言）。
3. **T111 旧 ID 兼容**：退役行 410 + Location + X-Merged-Into + body merged_into/old_id，活跃保留方放行；`TestSourceOldIDReturns410` PASS。取 410 语义、别名用 merged_into 列（非独立别名表），形态差异注明。
4. 全仓 `go build/vet ./...` OK、`go test ./... -count=1` 全绿。台账更新为 **PASS 69 / COVERED 38 / UNVERIFIED 13 = 120**（T111 转 PASS）。
5. G4 最终批次（基于 ac94f1f 快照）：`go test -race ./...` EXIT 0、runner/store `-count=20` EXIT 0；gateway `-count=20` 仍在跑；本批后又改了 merge.go/api.go（已单独全仓 `go test -count=1` 全绿），严格结论待 gateway 完成 + 最新代码 race 补跑。

**仍未达 RELEASE_READY**：合并向导 UI、active Round 合并拒绝（T110 完整语义）、T115 形态裁定、T119 进程恢复、G3 实施复核、G5 双栈隔离+故障注入、G6 性能对照、G7 文档归档、13 项 UNVERIFIED、G4 最新代码最终批次、以及推 main/合并/Tag/Release/生产部署（未授权）。



## 2026-12-02 并发测试假阳性澄清（commit 1e3e9d3）

现象：同时对同一 worktree 并发执行 7 条命令（多个 `go test ./...`、`-race ./...`、gateway `-count=20`）时，出现两批互相矛盾的 FAIL：
- 一批：runner 全部 Endpoint 测试 + store 的 T61/T64/EndpointCRUD/EndpointQuota/CommitEndpointProbe* 全 FAIL；
- 另一批：同 commit 同包全 `ok`；第三次仅 `internal/unified TestReservePCommitP` FAIL。

澄清（实测）：
1. 隔离复跑 `go test ./internal/runner ./internal/store ./internal/unified -run '<全部上述用例名>' -count=1` → 三个包全 `ok`（runner 0.262s、store 1.070s、unified 0.004s）。
2. 干净单条全仓 `go test ./... -count=1` → 全部包 `ok`（cmd/db-migrate 32.98s、api 17.94s、gateway 116.51s、runner 10.68s、store 21.19s）。

结论：上述 FAIL 为**并发 go test 争抢 CPU/IO 造成的时序假阳性**，非代码回归；工作树干净、单一 commit `1e3e9d3`。台账不得据此判 FAIL，也不把「并发下全绿」当证据——G4 以串行跑法为准。



## 2026-12-02 T91/T104/T119 闭环（commit 1e3e9d3）

1. **T91 worktree 门禁**：审计 worktree `mirror-lens-3.5.27-audit-g0-20261201` 实跑 §1.2：HEAD=`7a3985ca`（冻结 SHA）、`status --porcelain` 空、`Version="3.5.26"`、go1.27.4 → 四项门禁全满足。
2. **T104 反向注入**：一次性 worktree 删除 `roundRegister` 重复注册拒绝后，`TestT95`/`TestT98` 确定性 FAIL（断言原文已存证）→ 校验点被测试真实覆盖；worktree 已清理。T99 另维度仍 COVERED，不冒充。
3. **T119 进程级恢复（真实 SIGKILL）**：300,008 行 3.5.26 库，1.5s `kill -9`（EXIT 137）→ 目标未发布、源库 SHA 不变；重开 migrate EXIT 0 + verify ok；已有目标再 migrate 拒绝覆盖（EXIT 1）、verify 幂等 ok。残留 `out.tmp-<pid>` 孤儿在宿主 PID 变化时不自动清理（垃圾文件、不影响正确性），已记录为观察项。
4. 台账：**PASS 72 / COVERED 38 / UNVERIFIED 10 = 120**。剩余 10 项由三路后台子任务产出（T89/T92/T93、T38/T40/T49、T26/T27/T105/T117）。



## 2026-12-02 T01–T120 台账清零 + G6 性能对照

1. **T01–T120 无 UNVERIFIED**：PASS 80 / COVERED 39 / N/A 1 = 120。T89/T92/T93/T26/T105 由主控串行复跑确认；T27 保持 COVERED（严格第二 Endpoint 健康初值场景未构造）；T117 以 N/A 裁定并附等价证据。
2. **G6 性能对照（PARTIAL）**：3.5.27 vs 3.5.26 同机串行基准。候选查询 RegistryCandidates 300 源 +10.1%（2.02→2.23ms）、10 源 +44.3%（0.328→0.473ms）；DockerCandidates 300 源 +11.9%；Gateway 副本目标 +18.1% 时间、+23.5% B/op。根因定位到 `internal/store/sources.go` 的 `endpointOriginExpr`/`endpointNoneUsable` 逐行相关子查询，非泛泛“功能变慢”。报告：`docs/3.5.27-performance-report.md`。
3. **G6 未覆盖**：故障切换端到端时延、缓存命中率、RSS/goroutine、Round 完成时间、Gateway 回源吞吐/TTFB → 不判 PASS。
4. 结论：G6 = PARTIAL，G8 仍不满足。


## 2026-12-02 G3 实施后独立复核回收（deleg_331300a1）

只读复核（HEAD 52f31f6 快照，未运行测试）结论 **REVIEW_FAIL**，主控已回源逐项核对，确认以下为**真实阻断项**，不采信“已通过”的自评：

1. **P0 迁移执行模型违规**：`cmd/db-migrate/main.go:231-338` 仍是 staging 临时库 + 跨库 `ATTACH src` + 分阶段 DDL/copy/backfill + `publishNoClobber` 硬链接发布。任务书 L1853 逐字禁止这四项。必须改为**同库原地单事务**（BEGIN IMMEDIATE，事务内完成 DDL/数据/索引/约束/schema_meta/校验，COMMIT 后重开验证），备份用 `VACUUM INTO`。这是当前最高优先级。
2. **P0 认证边界三项 G2 必改未落地**：`tokenKey`（registryauth.go:25-37 / registryprivate.go:222-232）无 EndpointID/EndpointGen；`source_realm_policy` 仍 `(source_id,host)`（canonical.sql:88-96），未按 §3 改 `(endpoint_id,host)`；HTTP 明文授权由 target scheme 自动派生（gateway.go:785-789），未逐 Endpoint 持久化、默认拒绝、服务端强制（§17）。
3. **P1 API/UI**：`/api/nodes*` 缺失；合并向导、Endpoint 数、旧 ID 提示、合并审计展示未实现（§7/§8）。
4. **P1 origin 规范化**：`AddSource` 写原始 base_url、迁移手工拼 origin，未统一 `NormalizeEndpoint`，唯一约束可绕过。
5. **P1 探测归因**：Host 级 `AddCheck` 路径不写 endpoint_id；故障切换依赖独立诊断 3 次失败，不是 §28 同 Round 首失败切换。
6. **P1 观测**：日志缺 Node/Endpoint/Round/gen/拨号 IP 关联字段。

已确认**不成立或已过时**：schema 版本/hash、旧库只读、Round 单票、Store 合并事务回滚等结论与现有证据一致；复核未运行测试，其“未确认”项不作为 PASS 或 FAIL。

## 2026-12-02 G5 真实 Registry 验收（PARTIAL）

详见 `G5-LIVE-VERIFICATION-20261202.md`。要点：
- 两端点真实 TLS 证书不同（Amazon vs Google，SHA-256 已记录）；
- alpine manifest 9218B、子 manifest 1022B、blob 3,853,673B 且 SHA-256 与 digest 一致；
- 同 tag 跨两端点回源 digest/字节完全一致，无缓存污染；
- 缓存命中 264ms→2ms；停用首选后由第二 Endpoint 返回 200；
- DB `checks.endpoint_id=2`、`source_health_scope(endpoint_id=2, scope='endpoint:2')` 真实写回；
- IPv6 解析到 `fc00::e`（fake-ip ULA），只能记 SIMULATED_PASS；
- 隔离环境完整矩阵与中途失效仍 BLOCKED/测试级覆盖，G5 不得标 PASS。

## 当前结论

G3 = REVIEW_FAIL（历史独立复核，主控已回源修复）；G5 = 隔离 16.1 + 真实外部 16.2 均 PASS；G6 = PASS（00358a2 补充实测）；G4 当前 HEAD 全仓普通/race 已重跑。`RELEASE_READY=false`，仍缺 G1 台账终审、G7 发布材料与 G8 汇总。

## 2026-12-02 18:20 G5 真实外部 16.2 + G6 收口（commit 00358a2）

### G5

- 真实公网 Docker Hub 双 Endpoint：`g5-real2` base `registry-1.docker.io`，端点 59/60 经两个 TCP 透传代理访问真实上游；双活 preferred=B、仅 A、仅 B 均 200，digest `sha256:d9e853e8…`。
- 停止 B 代理后清缓存回退 A（518.27 ms），重启 B 后恢复（513.72 ms），全部 200。
- amd64 manifest `sha256:c64c687c…`（1023 B）；3,630,321 B layer 经 Mirror Lens 取回，本地 sha256 与 digest 一致。
- 隔离 16.1 见 `G5-ISOLATED-MATRIX-20261202.md`；真实外部 16.2 见 `G5-REAL-EXTERNAL-20261202.md`。**G5 记 PASS**（故障以停代理注入，非 Docker Hub 真实宕机）。

### G6

- 正常路径相对 3.5.26：10 源持平、300 源 +2%～+5%，无显著退化。
- 缓存：受控 11 次序列命中 10/11=90.9%；累计 `hit=126/miss=31`=80.3%；冷 11.51 ms、热中位 0.58 ms。
- 故障切换：隔离停 B 首请求 1057.35 ms 回 A；恢复首请求 30.74 ms 回 B；真实外部 518–520 ms。
- 内存/goroutine：1000 请求 RSS 23,708→25,052 kB、Threads 13；SIGQUIT dump 31 goroutine（负载 29）。
- 100 成员 Round 生命周期：中位 22.65 µs/轮（`BenchmarkG6RoundLifecycle100`）。
- 详见 `docs/3.5.27-performance-report.md` 第 5 节；日志在 `g4/g4-{final,race}-00358a2.log`、`g4/g6-*`。**G6 记 PASS**。

### G4 当前 HEAD 00358a2

- `go build ./...` BUILD_OK；`go vet ./...` VET_OK；`go test ./... -count=1` FULL_EXIT=0；`go test -race ./...` RACE_EXIT=0。

## 2026-12-02 G4 最终批次归档（commit ac94f1f 快照）

日志：`/opt/data/cache/scratch/rv/g4-final-ac94f1f.log`（后台串行单条，无并发争抢）。

- `go test -race ./... -count=1 -timeout 30m` → **RACE_EXIT=0**，全部包 ok（gateway 180.652s、store 78.655s、runner 36.713s）。
- `go test -count=20 ./internal/runner ./internal/store -timeout 30m` → **C20_RS_EXIT=0**（runner 195.215s、store 348.475s）。
- `go test -count=20 ./internal/gateway -timeout 55m` → **C20_GW_EXIT=0**（gateway 2259.733s）。
- 无 `DATA RACE`、无 `--- FAIL`。

口径：该批次只覆盖 `ac94f1f`；此后又有 `1e3e9d3`/`52f31f6`/`9891a99` 与认证修复，**不能**直接当最终 HEAD 的 G4 证据，最终仍需在新 HEAD 串行重跑同样三条。

## 2026-12-02 G6 复测（同机、串行）

- Endpoint 路径（`g6-impl-3527.txt`，3 次）：NodeEndpoints1EP 44.7–45.4µs、2EP 49.1–51.1µs、SelectEndpoint2EP 48.7–50.1µs、ListDueEndpointProbes200EP 246–253µs、CommitEndpointProbe200EP 180–225µs、OnboardNode8EP 2.66–3.31ms、OnboardNode1EP 487–501µs、SetEndpointPreferred 64.9–73.3µs。
- 正常候选路径（`g6-impl-common.txt`，含机器抖动）：RegistryCandidates300 2.25–4.43ms、DockerCandidates300 1.84–1.91ms；另一次干净串行 `RegistryCandidates300` 2.22–2.31ms，与先前 3.5.26 基线 2.02ms 对照仍为 +10% 量级。
- 结论不变：G6 = PARTIAL；候选查询退化仍在 `endpointOriginExpr`/`endpointNoneUsable` 子查询，需在功能冻结后优化并复测。

### G3 复核逐条回源（补充确认，2026-12-02）

以下为主控直接读码确认成立，不是转述：

1. **Round 票据缺 Endpoint 身份（P0）**：`internal/runner/coord.go:197-203` 的 `roundTicket` 只有 `sourceID/member{baseURL,gen}`；`roundMember`（:154-157）也只有 baseURL+gen。`commitIfRoundValid`（:265）无 EndpointID/EndpointGen/Epoch 参数。Endpoint 被禁用/退役时 API 只 bump endpoint gen 并 `eng.Changed()`（`internal/api/endpoints.go:92,118,141`），不推进 Node slot gen → 在途票据仍可写回已失效 Endpoint。必须扩票据与提交守卫。
2. **Schema 残留偏离（P1→阻断迁移）**：`canonical.sql:199` `checks.source_id ... ON DELETE CASCADE`（删除 Node 连带删探测历史）；`:316-328` `registry_host_recovery` 无 `endpoint_id`；`:408-417` `breaker_state` 虽有 endpoint_id 列但 `PRIMARY KEY(source_id, kind)`，同 Node 多 Endpoint 互相覆盖。
3. **合并/Endpoint 管理绕过 Engine（P0）**：`internal/api/merge.go:43`、`internal/api/endpoints.go:63,92,118,141` 直接调 Store；不取 Round barrier、不推进 slot gen。Store 注释自认 Round 表不在 schema（`merge.go:9-10`），active Round 合并拒绝未实现。
4. **改址/删除语义（P0）**：`internal/api/api.go:935-946` → `store/host.go:201-253` 改址原地更新 `sources.base_url` 并删 checks/realm policy，不新建/退役 Endpoint；`api.go:1026-1028` → `store.go:1251-1276` 仍物理删除 Node 及历史，与 `endpoints.go:346-349` 的 D1 硬禁自相矛盾。
5. **测试矩阵静态缺口（P1）**：`TestCommitIfRoundValid_OneShot`、`TestCommitIfRoundValid_ConcurrentTwoTickets`、`TestEndpointDiagnosticCommit_IndependentGuard`、`TestMerge_CommitInvalidatesOldGen`、`TestMerge_DBFailureNoMemoryMutation` 在实现树中不存在；T118（COMMIT 失败注入）与 T120（VACUUM INTO 备份）无证据（T119 已由主控实测）。
6. **观测字段（P1）**：`internal/runner/hostprobe.go:589` 仅记 Endpoint ID/错误，缺 Node ID/Round ID/attempt/Node gen/Endpoint gen/Origin/拨号 IP 的关联字段。

上述 1/3/4 与认证三项同属 G2 必改面，修复顺序：认证（进行中）→ Round 票据 → 合并/改址/删除走 Engine → schema 三表键 → 迁移原地单事务 → API/UI。

## 2026-12-02 认证三项关闭 + /api/nodes 落地（1a733a0, fefc9a3）

- **P0 认证边界（G3 复核第 4 项）已关闭**：Realm 策略改 Endpoint×Host；tokenKey 带 EndpointID/EndpointGen；HTTP 明文改为持久化授权 + 默认拒绝 + 服务端强制。新增 4 条安全测试与 1 条 API 测试全 PASS；全仓串行测试全绿。
- **P1 API 路由（第 7 项部分关闭）**：`/api/nodes`、`/api/nodes/{id}`、`/api/nodes/{id}/endpoints`、`POST /api/nodes/merge` 已存在并通过 HTTP 契约测试；合并向导 UI、Endpoint 数展示、合并审计展示仍缺。
- Schema hash 更新为 `4c07d00b…97ba`；真实 3.5.26 迁移 verify 通过，21 断言 FAILS=0。
- **仍未关闭的 P0**：迁移模型（staging/ATTACH/publishNoClobber）、Round 票据缺 Endpoint 身份、合并/Endpoint 管理绕过 Engine、改址/删除旧语义。
- G4 需在当前 HEAD 重跑；G5 仍 PARTIAL；G6 仍 PARTIAL。

## 2026-12-02 12:25 增量更新

- 迁移执行模型已切换为冻结的「同库原地单事务 + VACUUM INTO 备份」，提交 `70ba900`（合并 `9478278`）；这消除了此前审计中的 P0 迁移模型冲突。
- Schema Endpoint 主键/FK 已按设计修正（提交 `8287e25`），当前 Canonical hash 为 `75687cb9ab847d2303df59e373a5c6bdd3a27cf726ea71b5b7936b6494a47814`。
- 真实 3.5.26 迁移验收通过：verify ok、integrity ok、FK 空、无 mlold 残留、行数保真；备份为迁移前 3.5.26 指纹。
- 仍不满足 G7/G8：完整 race/count20 批次、G5 全矩阵、G6 性能裁定、发布/回滚/变更单证据尚未全部闭环。

## 2026-12-02 15:xx G5 隔离矩阵 + EndpointMode 修复 + G4 当前 HEAD（commit 572c6ab）

### G5 隔离矩阵（详见 `G5-ISOLATED-MATRIX-20261202.md`）

环境：一个 Node（lab source 44）、两个 Endpoint（IPv4 域名 49 / IPv6 `fd00:5::12` 50）、TLS 证书不同、manifest/layer 内容不同。

实测通过：

- 首选 A → v8 返回 A digest；首选 B → v6 返回 B digest；恢复后 v11 返回 B digest。
- 停 B 后 v9 请求级回退 A；连续 4 次 Endpoint 级失败只写 endpoint 50，endpoint 49 保持 `fails=0`；B 不可用后 v10 仍返回 A；重启 B 后 endpoint 50 恢复 `ok=1,http_code=200`，v11 回 B。
- 未出现按 Endpoint 复制的缓存项；同 tag 跨端点 digest 一致时复用。
- `572c6ab` 修复 Endpoint 级探测不再走 `Registry Host` 校验，IPv6 字面量/显式端口可探测；Endpoint 健康只按传输可用性判定，401/403 不冒充 TLS/传输失败。新增 3 条具名测试，`internal/probe`、`internal/runner` 全量 PASS。

仍未完成：

- Realm 差异只到真实 challenge（A `Basic realm="G5 Realm A"` / B `Basic realm="G5 Realm B"`）与单元级；非 Official Node 不注入 Basic 凭据，认证条件下 manifest/blob 拉取未闭环。
- 真实外部 Registry 双 Endpoint 故障注入未做。
- **G5 仍为 PARTIAL，不能标 PASS。**

### G4 当前 HEAD（572c6ab）

- `go build ./...` → BUILD_OK；`go vet ./...` → VET_OK。
- `go test ./... -count=1 -timeout 30m` → FULL_EXIT=0，全部包 ok（日志 `g4-final-572c6ab.log`）。
- `go test -race ./... -count=1 -timeout 40m` → RACE_EXIT=0，全部包 ok（日志 `g4-race-572c6ab.log`，1857s）。

### 台账

T89、T110 转 PASS；当前 `PASS 80 / COVERED 39 / N/A 1 / UNVERIFIED 0 = 120`。
