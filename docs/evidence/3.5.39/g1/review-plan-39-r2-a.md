VERDICT=CHANGES_REQUIRED P0=0 P1=3 P2=4

# 3.5.39 G1 计划复核 A（design-review-plan-39-r2-a）：v3 关闭 r1 独立验证

- 对象：`docs/3.5.39-plan.md` sha256 `2f81b78035657041c3666c924da80b90b5473e7478aa01261f1641bafe9e901a`（158 行，v3）——`sha256sum` 实测一致。
- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，HEAD `042fa61`（`git rev-parse` 实测）；代码基线 `42fc904`（`v3.5.38^{commit}` 实测一致）。
- 对照件：r1 双审 `review-plan-39-r1-a.md`（P0=0 P1=5 P2=6）、`review-plan-39-r1-b.md`（P0=1 P1=2 P2=4）；任务书 R0.11 sha256 `9717c95a…df2ee`（实测一致）。
- 方法：全部结论以本轮实跑/回读为准（`source count20`、Python 成员解析、`git hash-object`/`git show release/3.5.38:<path>`、逐叶子代码回读），不采信计划自述。

## 逐条裁定总表（r1 → v3）

| r1 项 | v3 状态 | 依据（实测） |
|---|---|---|
| A-P1-1 / B-P0-1 count20 51≠55 | **CLOSED** | §1 |
| A-P1-2 冻结名/三 SHA/blob | **CLOSED** | §2 |
| A-P1-3 基线锚点树内不存在 | **CLOSED**（跨分支引用成立，属预期） | §3 |
| A-P1-4 / B-P1-1 F05 error_code 无来源 | **OPEN（P1）** | §4 |
| A-P1-5 / B-P1-2 fakeip:44 强制 other、:39 未分类 | **半关闭（P1）**：:44 关闭，:39 机制落点错误 | §4 |
| A-P2-1 Mode 14 值 | 半关闭（P2）：§1 已订正 10+空串，§3.4 残留旧文本 | §5 |
| A-P2-2 reportSourceError 8 处 | **CLOSED**（7 处+枚举） | §5 |
| A-P2-3 F04 缺 4 路径行 | **CLOSED** | §5 |
| A-P2-4 Outcome/index.html 锚点 | 半关闭（P2）：锚点已订正，§3.1 残留旧 esc 表述 | §5 |
| A-P2-5 T=7300 来源 | **CLOSED** | §5 |
| A-P2-6 T39-06 落点/429 口径 | 半关闭（P1）：api 子测试已指定路径但未进 D1 白名单 | §5 |
| B-P2-3 F06 DTO 表示/limit/nil | 未关闭（P2，沿袭） | §5 |
| B-P2-4 F07 归一职责 | 半关闭（P2）：kind 已定，mode 折叠位置未定 | §5 |

## §1 count20：CLOSED

实跑 `source docs/evidence/3.5.39/g1/count20.cmd.txt` → `T=7300`；成员解析：**55 成员、54 个 `|`、唯一 55、已排序**，与冻结常量 `EXPECT_RUNS=55`、`PLAN-FREEZE-R0.11.txt:10`（`51+4`）自洽，G4-06 机械判据可过。成员集 − named 并集（named-38.tsv 24 + named-39.tsv 27 = 51，TSV 第二列解析）恰为且仅为 4 个既有成员：`TestCrossRunClosedLabels`、`TestPrivateAuthWrongPasswordNegativeCache`、`TestSourceCandidatesHistogram`、`TestStaleEventLedgerBounded`，与任务书 §6.5 生成式一致；4 者在代码中真实存在（`internal/metrics/crossrun_test.go:9`、`internal/gateway/privateauth_test.go:355`、`internal/metrics/p0_test.go:40`、`internal/scheduler/g3_fix_test.go:243`，本轮 grep 实测）。

## §2 冻结名/三 SHA/blob 与 errata 字节：CLOSED

- `docs/evidence/3.5.39/g1/PLAN-FREEZE-R0.11.txt` 存在（14 行），含：`taskbook_git_blob: b4b0dfc8321dc30785719569ea9b97d9049454ab`（本轮 `git hash-object` 任务书实测一致）、`taskbook_commit: 20912e4…`（`git cat-file -t` 为 commit、subject 为 R0.11 任务书提交，实测一致）、基线 `42fc9042…`（实测一致）、计划新 sha `2f81b780…`（实测一致）、取代关系与 r1 两份复审路径（`:13-14`）。任务书指定名已恢复。
- r1 件只追加未改写：`git show b4563c3:…/PLAN-FREEZE-3.5.39.txt` 原 670 字节与当前文件前 670 字节逐字节相等（Python 前缀比对 `prefix_match=True`），追加内容仅为尾部 ERRATA 段（230 字节）。历史状态行未被改写，合规。

## §3 基线锚点（跨分支引用）：CLOSED，属预期形态

- `git show release/3.5.38:docs/evidence/3.5.38/g8/final-review-r2.md` 回读成功，第 51 行唯一标记 `CANDIDATE_READY_3.5.38=PASS`（`grep -c` = 1），且该文件明记代码 HEAD `42fc904` 与「`42fc904..HEAD` 仅 docs/evidence」；本轮复测 `git diff --stat 42fc904..release/3.5.38 -- internal cmd main.go go.mod scripts` 为空——代码基线确为 42fc904。
- 39 分支未合并 38 证据提交：`git merge-base release/3.5.38 HEAD` = `42fc904`，39 树内无 `docs/evidence/3.5.38/g8/`（`ls` 实测不存在）。即引用只能经分支名回读、不能在 HEAD 树内解析——与任务下达口径「代码基线仍是 42fc904、39 分支未合并 38 证据提交，属预期」一致，**引用成立**。冻结件 `PLAN-FREEZE-R0.11.txt:12` 写全路径，优于 r1 的简写。建议（非 finding）：后续 G4 取证命令须显式用 `release/3.5.38:` 前缀，已由本行路径形式暗示，无需再改。

## §4 F05 error_code 与 fakeip：OPEN（P1×2）

v3 已加 `scheduler.Hint.ErrKind`（`docs/3.5.39-plan.md:52,75`）与判定优先级（`:60`：枚举内 ErrKind 直采 → 否则 code/res 派生），签名层关闭了 r1「四值在冻结签名下不可达」的原形态。但**叶子赋值表不完整且两条派生路径在现代码结构下不可达**，冻结表（`:62-72`）仍有行无赋值点：

### P1-1 ErrKind 叶子表：body 零赋值点、hash 仅 1/多叶子、cancel/lease 派生不可达

逐叶子回读（42fc904 树）结果：

- **`body`：全计划零个 `ErrKind="body"` 赋值点**（grep 实测仅 `:70` 表格行）。正文校验失败的实际叶子——`gateway.go saveBody` 长度不符/读取中断（返回 `fmt.Errorf` 上抛）、各整份校验失败——均未登记赋值规则。表格 `body` 行无实现依据，实现者须自创赋值点（越出冻结）或留死值。
- **`hash`：仅冻结 `parallel.go:1030` 一处**（`:52`）。同类整份/摘要校验失败叶子至少还有：`gateway.go:2285/2290`（saveBody 摘要不符，返回 err 上抛）、`replica.go:592`（`finishAttempt(0, err)`）、`stream.go:1689/1705`（置本地 `outcomeFail`，经 `:954` 以 resp 状态码 reportSource）、`midparallel.go:339`（仅 `verifyFail`+完整性事件，**该分支根本不调 ReportOutcome**，连样本行都不产生）。其余叶子失败将落派生行：`code==0` → `connect`（误标）、`code=200/206` → `other`。计划 `:67`「hash/body 已由叶子 ErrKind 显式区分，不落此行」与实测不符。
- **`cancel`：派生点不可达**。计划 `:52` 称 `reportSourceError` 由 err 经 `errors.Is` 派生 cancel；但 `fakeip_errors.go:48-53` 中 `IsNeutralEgressError`（含 `context.Canceled/DeadlineExceeded`，`:30-31`）在到达尾部 `reportSource`（`:54`）之前已 `ReleaseProbe` return——尾部 `errors.Is(cancel)` 恒假。计划 `:60` 自认 neutral-egress 路径「不产生该行」，但同时冻结「经 ReportOutcome 上报的样本才带 cancel」，而全文无任何叶子被冻结为以 cancel ErrKind 调 ReportOutcome。T39-13（任务书 `:539`）只能由 `connect` 行满足，`cancel` 枚举值生产不可达。
- **`lease_timeout`：无入口**。`ErrLeaseWaitTimeout` 的两个生产点均不进 ReportOutcome：`parallel.go:1598-1601`（`ParFillLeaseTimeout` 后 `continue` 换源）、`stream.go:596`（`lastErr=lerr` 后 `continue`，终局经 `finish(lastErr)` 返回上层）。7 个 `reportSourceError` 调用叶子无一是租约点；计划未冻结任何「租约错误 → ErrKind 上报」的新调用点（对照 r1-B 修法 (a) 要求的「逐叶子登记赋值点…转发链不得丢弃」）。`lease_timeout` 同为死值。

判定顺序本身（ErrKind 优先、其余派生）逻辑自洽，`connect`（`code==0∧fail∧ErrKind 空`）、`http_5xx`、`other` 三行可达；问题在赋值侧。**T39-08**（正文失败带 error_code）：经网络错误叶子 `code=0→connect` 可达，断言可满足。**T39-13**（code=0 不伪装 HTTP）：`connect` 行满足。**T39-11**（401/403/404/410 neutral）：`code→other`+neutral 满足；v3 并入的穿透子断言见 P1-2。计划 §7 只列测试名与落点、未逐条复述任务书必须断言，以任务书 §5.4 为准可接受，但 T39-08/13 的通过路径依赖上述派生行、非 ErrKind 正路——修 P1-1 时须同步写明。

修法（与 r1-B 方案 (a)/(b) 对齐，二选一冻结）：(a) 补全叶子表——`body`/`hash` 各叶子显式赋值点清单（含 saveBody/replica/stream/midparallel 的上报改造点，并确认 midparallel:339 是否应新增 ReportOutcome 样本或登记不产生样本）、cancel/lease_timeout 的真实上报叶子（或删除 `reportSourceError` 派生表述改为叶子直设）；或 (b) 明确冻结可达子集：`body/cancel/lease_timeout` 在 3.5.39 不产生（枚举保留、行不存在）、`hash` 仅 parallel:1030，并删除 `:67` 的不实括注、同步 T39-08/13 断言口径。现状「表格全量冻结 + 赋值表缺页」不可冻结。

### P1-2 fakeip:39「同一强制写」落点不可达（:44 已关闭）

- `:44` 关闭确认：计划 `:57` 写死「44 出口调用 ReportOutcome 前复制 hints 并写死 `Stage="other"`，覆盖任何 caller 传入」，机制可执行；穿透用例并入 T39-11（叶子传 fetch、出口记 other）方向正确（注：任务书 T39-11 必须断言仅为 neutral，子用例属加断言，可接受，但建议在计划注明该子断言与任务书字面断言为两条判据、失败定位分开）。
- `:39` 未关闭：计划 `:57` 称 `:39 connect_control` 分支「同归 other（同一强制写…）」。代码事实（`fakeip_errors.go:39`）：该分支走 `g.reportSource(kind,t,false,d,hints...)` → `parallel.go:1521 reportSource` → `ReportOutcome(OutcomeFail)`，**不经 :44 的复制改写点**；且其 Outcome 为 Fail 而非 LocalEgress，即使把强制写进 ReportOutcome 按 OutcomeLocalEgress 门控也命中不了它。「同一强制写」在现行代码结构下没有可写位置，实现者只能自行在 :39 分支自改 hints（属未冻结的实现选择）或漏改。须改冻结表述为 :39 分支自身的显式动作（如「:39 转发前复制 hints 写死 Stage=other、ErrKind 保留」单列一行），并补一条 :39 穿透子断言（叶子 fetch → :39 出口 other）落 T39-11。

## §5 P2 六项与 B 的 P2：半关闭居多

已关闭三项先记明：

- **A-P2-2（7 处计数）CLOSED**：`:55` 改为 7 处外部调用点并逐一枚举（`gateway.go:1383/1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682/1909`），且区分 `fakeip:39/54` 内部转发 2 处不计入——与 r1-A/B 实测一致。
- **A-P2-3（F04 四路径）CLOSED**：`:39-42` 补 `replica.go:908/1022/1031/1081` 四行「保持 fail（默认不变，非 noop）」；本轮回读四处代码（全副本失败回落、胜者越界 `dropAll`、可变 Tag 不一致 `dropAll`、竞速无结论 `return nil,false,nil`）均靠 `:851` 默认 fail+defer 落账，与登记一致。
- **A-P2-5（T=7300 来源）CLOSED**：`:149` 与冻结件 `:11` 均引 `docs/evidence/3.5.38/g0/count20-baseline.txt` ELAPSED=335、`ceil5(20×335+600)=7300`，并注明同基线树复用。数值本轮未复测耗时（计划外，r1 亦未复测），来源链已闭合。

未关闭/残留四项：

- **P2-1（A-P2-1 残留）**：`:13` 已订正 Hint.Mode 为 10 值+空串（与生产枚举 `single/stream/chunk/parallel/midparallel/head/race/hedge/handover_probe/pass` 实测一致），但 `:98` 仍写「`Hint.Mode` 的 14 个值不进入本标签」——同一文档两处口径相反，实现者读 §3.4 得错误全集。改 `:98` 为「10 值+空串」。
- **P2-2（A-P2-4 残留）**：锚点订正已做——Outcome 块 `:82` 改 `1377-1388`（实测 const 块 1377–1388，正确）；index.html `:11` 改为 `:1086/:2096` 经 esc、`:1084/:2200` 直接文本（本轮回读四行实测属实，`:2096` 补列属实）。但 `:45` 仍写「`index.html:1084/1086/2200` 用 `esc(r.outcome)`」——与 `:11` 自相矛盾的旧表述残留。改 `:45` 与 `:11` 对齐（并列入 :2096）。
- **P2-3（B-P2-3 沿袭）F06 DTO 表示未冻结**：`:81` 仍只列字段名；`outcome` 输出 int 枚举还是字符串标签、`at` 的 JSON 形态、`s.sch==nil` 时响应均未定（「上限取环形全部」仅部分回答了 limit）。建议冻结 DTO outcome 为封闭枚举字符串、at 格式、nil-scheduler 响应，并要求 T39-16 断言 outcome 取值域。
- **P2-4（B-P2-4 半）F07 mode 折叠职责未定**：kind 侧已由 `NormalizeSourceKind`（`:76`）定点；mode 侧 `:98` 只说「其它/未知→other」，未写明由 `SourceCandidatesByMode` 函数内折叠还是仅约束两调用点传固定字面量，T39-24/25 直调新函数验证时落点不确定。写死「函数内归一」。

### P1-3（A-P2-6 修复不完整，升级 P1 的理由见下）T39-06 api 子测试未进白名单、§10 交叉引用悬空

- `:130` 已把 T39-06 的 API 子断言落点指定为新增 `internal/api/crossrun_outcome_test.go`（方向正确：gateway 包测不到 api handler；Web 以既有 `TestWebCrossRunsAuditPanel`+代码回源替代并登记缺口的方案可接受），429 分母口径也已在 `:75` 写明（`code==429→http_5xx`，不另立分母，与 T39-12 对齐）。
- 但 §4 D1 白名单（`:104`）仍只列 `replica.go/crossrun.go/metrics.go/crossrun_noop_test.go`，**未列该新 api 测试文件**（任务书 §8.2 允许集含 `internal/api/*`，补列不越界，但 v3 没补）。后果与 count20 同类：冻结件自相矛盾——按 §7 落点写测试即越 §4 白名单，G4-11 机械门必红；按 §4 写则 T39-06 无 API 覆盖。另 `:130` 称缺口「见 §10」，§10（`:148-151`）无 T39-06 缺口登记，交叉引用悬空。
- 因其性质是「修复动作本身制造了新的机械门必红矛盾，按 P1 计（与 P0 的 count20 同族、仅门号不同）；修法一行：D1 补 `internal/api/crossrun_outcome_test.go`，§10 补 Web 覆盖缺口登记一行。

## 结论

- **已真正关闭**：count20（A-P1-1/B-P0-1）、冻结名/三 SHA/blob（A-P1-2）、基线锚点跨分支引用（A-P1-3）、7 处计数（A-P2-2）、F04 四路径（A-P2-3）、T 来源（A-P2-5）、fakeip:44 强制 other 与 429 口径。
- **未关闭**：F05 ErrKind 叶子赋值表（body 零点、hash 仅一叶、cancel/lease_timeout 派生不可达，P1-1）、fakeip:39 强制写落点（P1-2）、T39-06 测试文件不在白名单（P1-3）；P2 残留 4 项（`:98` 14 值、`:45` esc 旧表述、DTO 表示、mode 折叠职责）。
- 修复清单：①补全或收窄 F05 叶子赋值表并删 `:67` 不实括注；②:39 单列强制动作句并补子断言；③D1 补 api 测试文件、§10 补缺口登记；④改 `:98`/`:45` 两处旧文本、冻结 DTO 表示与 mode 函数内归一。均属计划内订正（ErrKind 补叶子仍在 D2 既有文件集内，hash 多叶子改造若需新增 ReportOutcome 调用点须确认仍在 `gateway.go/midparallel.go/stream.go/replica.go`——注意 `replica.go` 现仅列 D1，D2 叶子若含 replica 行须同步补列 D2）。
- 本报告仅新增本文件，未改动计划/代码/既有冻结件，未提交。VERDICT 以首行为准：`CHANGES_REQUIRED P0=0 P1=3 P2=4`，不构成 G1 PASS、不授权 G2。
