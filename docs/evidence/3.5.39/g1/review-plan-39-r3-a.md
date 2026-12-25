VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=4

# 3.5.39 G1 计划复核 A（r3-A）：v4 关闭 r2 P1 独立验证（ErrKind 可达子集）

- 对象：`docs/3.5.39-plan.md` v4，sha256 `35b7ef9b360248c3c16b26299c19d4f33d2f414b18313999034e9ffcf15d43b4`（159 行，本轮 `sha256sum`+全文回读实测一致）；冻结件 `docs/evidence/3.5.39/g1/PLAN-FREEZE-R0.11.txt`（16 行，含 v4 errata）。
- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，HEAD `04492a2baff7f736a4bfb6061a983b10e80c2f8f`（`git rev-parse` 实测，工作树干净）。代码基线 `42fc9042a108cd9f399fecfdc224c8613a9d4e86`（`v3.5.38^{commit}` 实测一致）；`git diff --stat 42fc904..HEAD -- internal cmd main.go go.mod go.sum` 为空，`--name-only` 仅 docs（计划+证据），代码行号以基线树 `git show 42fc904:<path>` 回读为准。
- 对照件：r2 双审 `review-plan-39-r2-a.md`（P1=3）、`review-plan-39-r2-b.md`（P1=2），本轮逐条回源复核，不采信计划自述。
- 范围：① ErrKind 可达子集（cancel/lease_timeout 死值、hash/body 叶子表与派生、T39-08/13 不断言死值）；② fakeip:39 单列强制 other；③ D1 新 api 测试文件与 §10 缺口登记；④ 冻结件 errata 三 SHA/blob 与 count20。只新增本文件，未改计划/代码/冻结件，未提交。

## 逐条裁定总表（r2 → v4）

| r2 项 | v4 状态 | 依据 |
|---|---|---|
| A-P1-1 / B-P1-1 cancel/lease_timeout 派生不可达 | **CLOSED**（死值登记成立） | §1 |
| A-P1-1 / B-P1-2 hash 叶子表 | **OPEN（P1）**：gateway:2285/replica:591「经 reportSourceError」落点在代码中不存在；midparallel:339 二选一未决 | §2 |
| A-P1-1 / B-P1-2 body 赋值/派生 | **OPEN（P1）**：派生落在 reportSourceError，但 saveBody/stream 的正文失败叶子不经该函数，主力 body 叶子无登记落点 | §2 |
| A-P1-2 fakeip:39 单列强制 other | **CLOSED** | §3 |
| A-P1-3 / B-P2-1 D1 白名单 + §10 缺口 | **CLOSED** | §4 |
| A-P1-2（r2 冻结名/三 SHA）errata 重绑 | **CLOSED** | §5 |
| r2 残留 P2（:98 14 值、:45 esc、DTO、mode 折叠） | 未关闭（P2×4，沿袭） | §6 |

## §1 cancel/lease_timeout 冻结死值：CLOSED

回源（基线树）三点全部成立，与计划 `:52`、判定表 `:68-69` 的「冻结死值：无生产写入点」一致：

- `cancel` 不可达：`internal/gateway/fakeip_errors.go:30-31` `IsNeutralEgressError` 含 `context.Canceled`/`DeadlineExceeded`；`:48-53` 命中即 `ReleaseProbe` 后 return，永不到达 `:54` 的 `reportSource`。其余守门同向：`parallel.go:1345-1348` ctx 已取消直接 return、`gateway.go:1510` `if ctx.Err() == nil` 才 `Report`（计划引 `:1514` 为守门内行，语义无误、行号差 4，无碍）。全文无叶子被冻结为以 cancel 上报，派生承诺已删净（`:52` 改为死值登记）。
- `lease_timeout` 不可达：`parallel.go:1598-1601` `ErrLeaseWaitTimeout` 只 `metrics.ParFillLeaseTimeout()`+`continue`；`stream.go:594-598` 只 `lastErr=lerr`+`continue`，均不经 `ReportOutcome`。全仓 `ErrLeaseWaitTimeout` 产生点仅 `scheduler/lease.go:413`（`git grep` 实测）。
- 不断言死值已写死：`:52` 明文「判定层接受但无生产写入点，T39-08/13 不得断言其出现」。任务书 T39-08（`:534`「带 error_code」）可由 `connect` 行满足、T39-13（`:539`「code=0 不伪装 HTTP」）可由 `connect` 行满足，不覆盖死值，口径自洽。
- 残留措辞（并入 §2 修法）：`:60` 仍保留「取消/租约超时经 ReportOutcome 上报的样本才带 cancel/lease_timeout」条件句，与 `:52/:68-69` 死值登记并存——真条件句不伪造，但与「无生产写入点」读起来互斥，建议删该条件句只留死值行。

## §2 hash/body 叶子表：OPEN（P1×2）

可达部分先确认无误：`parallel.go:1030` 显式成立（`len(srcs)==1` 才 `reportSource`，计划 `:52` 已注「单源才」）；`stream.go:1689` 经 defer 出口 `stream.go:954` `reportSource(Hint{Code,Mode})` 落账属实，补传 ErrKind 有真实载体。问题在剩余叶子：

### P1-1 hash：gateway:2285/replica:591 的「经 reportSourceError 派生」落点不存在；midparallel:339 二选一未决

- `gateway.go:2285`（saveBody 摘要不符，`:2283-2291` 返回 `fmt.Errorf`）：回读调用链——`saveBody`（`:2183`）→ `fetchURL:2366-2368` 原样上抛 → `settleTarget:1687` → `:1510-1516` `sched.Report(Hint{Code,RetryAfter})`。**全程不经 `reportSourceError`**（其 7 个外部调用点 `gateway.go:1383/1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682/1909` 无一携带 saveBody 错误，`git grep` 实测）。该叶子现落 `code=0∧ErrKind 空→connect`（误标），计划 `:52`「经上层 reportSourceError 转发」是错误落点，实现者按图索骥找不到写入点——与 r2 fakeip:39 同型的「句子在、位置无」。
- `replica.go:591`（`:588-594` 摘要不符 `fmt.Errorf`）：回读——`fetchReplicaArtifactCore` 返回 err → `fetchRegistryArtifact` 只存 `lastErr`（`:693/716`）或 sequential 循环 `continue` 丢弃（`:890-892`）；该路径的结算走 `SettleProbe`+`recordReplicaSample`（动态样本，`:472-499`），**根本没有 `ReportOutcome`/`SourceResult` 样本行**，更无 `reportSourceError` 转发。计划称其「派生规则同上」不成立；要落 hash 行须新增上报调用（改变源评分行为，触 §5 不变量 3），计划零登记该裁决。
- `midparallel.go:339`：计划 `:52` 写「D2 在此补 reportSource 或登记无上报载体、不产生行**二选一，实现时择一并在测试登记**」。回读确认该分支现仅 `verifyFail.Add`+`recordIntegrityFailure`+log+return（`:339-347`），无上报载体。两选后果不同（补报 = 新增 Fail 样本并罚源；不报 = 该叶子永不落 hash 行），属行为裁决，不能留到实现时择一——r2-B 已点名须单独裁决，v4 未裁。
- 附：`stream.go:1705`（Digest 头不符）与 `:1689` 同族同出口，计划仅点名 `:1689`，补传范围应并列 `:1705`。

### P1-2 body：派生落点 reportSourceError 覆盖不到主力正文失败叶子

计划 `:52` 冻结「正文读/写失败叶子经 `reportSourceError` 转发时由 err 派生（非校验类读错误→`body`，连接类→`connect`，以 `errors.Is` 区分 Canceled 者落 `other`）」。回读正文失败叶子分布：

- `saveBody` 读中断 `:2256`、长度不符 `:2265` → 走 `settleTarget→Report`（同 P1-1 链），不经 `reportSourceError`；
- `stream.go:1631-1635` 长度不符置 `outcomeFail` → 走 defer `:954 reportSource`（`Code=resp.StatusCode` 200/206，无 ErrKind 时按判定表落 `other`）；
- `replica.go:567/573` 读中断/长度不符 → 同 replica 无样本行问题。

即 `body` 的实际高频叶子全部在 `reportSourceError` 之外，计划登记的派生点只覆盖 preflight/hedge 类连接错误（那些本应落 `connect`）。其结果：`body` 行在主力叶子上仍不可达或误标 `connect`/`other`，而判定表 `:67` 括注「hash/body 已由叶子 ErrKind 显式区分，不落此行」原样保留在 v4——对上述叶子仍为不实陈述（r2 修法要求删除该括注，v4 未删）。此外现行正文错误均为 `fmt.Errorf` 文本，无类型哨兵，`errors.Is` 无法区分「读错误 vs 连接错误」，派生规则本身不可执行——须在叶子处显式设 ErrKind（如 settleTarget/:954 出口按错误来源传 `Hint.ErrKind="body"`）并逐叶子登记，不能靠 err 派生。

修法（两项合并）：逐叶子重登一张表，每叶注明「出口函数→是否产生样本行→ErrKind 落点」：gateway 摘要/正文叶子的落点写 `settleTarget:1516` 的 `Report`（按 err 来源合成 Hint 或在 saveBody 返回哨兵）、stream `:954` 出口补传须覆盖 `:1689/:1705`（hash）与 `:1631` 等 body 叶子、replica 叶子登记「不产生行」或裁决新增上报、midparallel:339 当场裁决二选一；删除 `:67` 不实括注与 `:60` 死值条件句。

## §3 fakeip:39 单列强制 other：CLOSED

计划 `:57` 已单列：「:39 connect_control 分支单独强制：其走 reportSource→ReportOutcome(OutcomeFail) 不经 :44 改写点，故 :39 调用前同样复制 hints 写死 Stage="other" 并加穿透子断言（error_code 仍按 ErrKind/code 判定）」。回读落点真实存在：`fakeip_errors.go:38-40` connect_control 分支在调 `reportSource` 前改写 hints 副本，`parallel.go:1521-1539` `reportSource→ReportOutcome(OutcomeFail)` 转发不变参，`ErrKind` 不丢弃。`:44` 侧强制写与穿透子断言（叶子传 fetch、出口记 other，并入 T39-11）v3 已闭合，v4 保持。两条落点与子断言齐备，关闭。

## §4 D1 新测试文件与 §10 缺口：CLOSED

- 计划 §4 D1（`:104`）已补登 `internal/api/crossrun_outcome_test.go` 并注明任务书 §8.2 允许集依据。任务书 D1 行（任务书 `:880`）允许集为「§4.5 白名单 + `internal/metrics/metrics.go`、`internal/api/*`、`internal/api/web/index.html`」，新文件在 `internal/api/*` 内，不越界、无需另行授权；G4-11（任务书 `:760`）判据为计划白名单 ∪ §8.1/§8.2，补登后 §4/§7（`:130`）两处口径一致。
- §10 缺口登记真实存在：计划 `:150`「T39-06 覆盖缺口登记：Web 展示无独立断言落点，以既有 `TestWebCrossRunsAuditPanel` + 代码回源替代（见 §7 注）」，与 §7 `:130` 交叉引用对齐（r2 的悬空引用已接上）。关闭。

## §5 冻结件 errata 与三 SHA/count20：CLOSED

本轮实测复算（不经 dev 的记录）：

- 计划 sha：`sha256sum docs/3.5.39-plan.md` = `35b7ef9b…d43b4`，与冻结件 `:7` `plan … sha256=35b7ef9b…` 全值一致；errata 段（`:16`）明记 supersedes v3 `2f81b780…` 并列明五项修订（含死值、:39 单列、D1 补登、§10 登记）。
- 任务书三绑定：`sha256sum` = `9717c95a…df2ee`（冻结件 `:4` 一致）；`git hash-object` = `b4b0dfc8321dc30785719569ea9b97d9049454ab` = `git rev-parse release/3.5.38:<taskbook>` = `git rev-parse 20912e40001ac5be0c11b6e6f02ef597fdb0d899:<taskbook>`（冻结件 `:5-6` 一致）；`20912e4` 为真实 commit（`cat-file -t` = commit）；`v3.5.38^{commit}` = `42fc9042…`、prior `55aa964b…` 与冻结件 `:8-9` 一致。三 SHA/blob 复算一致。
- count20：实跑 `source count20.cmd.txt` → `T=7300`、`NAMED_RE` 管道数 54；Python 解析成员 55、唯一 55、已排序；`named-38.tsv` 24 + `named-39.tsv` 27 并集 51，`RE − 具名` 恰为既有 4 成员（`TestCrossRunClosedLabels`、`TestPrivateAuthWrongPasswordNegativeCache`、`TestSourceCandidatesHistogram`、`TestStaleEventLedgerBounded`），`具名 − RE` 为空，与冻结件 `:10` 的 `EXPECT_RUNS=55 (51+4; members=55, pipes=54)` 及 `:11` 的 `T=7300=ceil5(20*335+600)` 一致。55/54 仍成立。

## §6 r2 残留 P2（非本轮四项范围，顺带回读确认仍未改）

- P2-1：计划 `:98` 仍写「`Hint.Mode` 的 14 个值不进入本标签」，与 `:13` 订正后的 10 值+空串互斥（r2-A P2-1 原样残留）。
- P2-2：计划 `:45` 仍写「`index.html:1084/1086/2200` 用 `esc(r.outcome)`」，与 `:11` 已订正的「`:1086/:2096` 经 esc、`:1084/:2200` 直接文本（含 :2096）」矛盾（r2-A P2-2 原样残留）。
- P2-3：`:81` F06 DTO 仍只列字段名，`outcome` 表示、`at` 形态、`s.sch==nil` 响应未冻结（r2-A B-P2-3 沿袭）。
- P2-4：`:98-100` mode 折叠仍未写明由 `SourceCandidatesByMode` 函数内归一（r2-A B-P2-4 半关闭沿袭）。

## 结论

- **已真正关闭**：cancel/lease_timeout 死值登记与 T39-08/13 不断言（A/B-P1-1 的可达子集部分）、fakeip:39 单列强制写+穿透子断言（A-P1-2）、D1 补登 `internal/api/crossrun_outcome_test.go` 与 §10 缺口登记（A-P1-3）、冻结件 errata 三 SHA/blob 与 count20 55/54（A-P1-2 绑定部分）。
- **未关闭（P1×2）**：① hash 叶子表中 `gateway:2285`/`replica:591`「经 reportSourceError」落点不存在（前者实走 `settleTarget→Report`、后者无任何样本行），`midparallel:339` 二选一留待实现时裁决；② body 派生登记在 `reportSourceError`，但 saveBody/stream/replica 的正文失败主力叶子不经该函数且错误无类型哨兵可派生，`:67` 括注仍不实。
- **P2×4**：`:98` 14 值、`:45` esc 旧表述、DTO 表示、mode 函数内归一（均属 r2 残留，本轮顺带确认）。
- 修复清单：按 §2 逐叶子重登落点表（settleTarget/:954 出口、replica 不产生行或新增上报裁决、midparallel 当场二选一）、删 `:67` 括注与 `:60` 条件句、改 `:98`/`:45`、冻结 DTO 表示与 mode 函数内归一；再重算计划 sha 重绑冻结件 errata，送新实例复核。replica 若新增 ReportOutcome 须确认仍在 D2 白名单（`replica.go` 现仅列 D1，`:104`）并评估不变量 3。
- 本报告仅新增本文件，未改动计划/代码/既有冻结件，未提交。VERDICT 以首行为准：`CHANGES_REQUIRED P0=0 P1=2 P2=4`，不构成 G1 PASS、不授权 G2。四态不变：G1=DRAFT_NOT_FROZEN（设计待订正重绑）/ 实现未授权 / 未冻结通过。
