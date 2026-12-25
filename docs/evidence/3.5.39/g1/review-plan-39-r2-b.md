VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=3
# 3.5.39 G1 计划复核 B（ErrKind/强制 other/计数挑刺）r2

- 仓库：`/opt/data/repos/mirror-lens`，分支 `release/3.5.39`，HEAD `042fa61ddd2dae7ce328708723762fb520daddd7`（工作树干净，docs-only 提交 `042fa61`/`b4563c3`，代码以基线 `42fc904` 树为准与 HEAD 一致）
- 对象：计划 v3 `docs/3.5.39-plan.md` sha256 `2f81b780…e901a`、冻结件 v2 `docs/evidence/3.5.39/g1/PLAN-FREEZE-R0.11.txt`、任务书 R0.11、r1 双审报告
- 范围：① count20 实跑 55/54；② `Hint.ErrKind` 逐叶子挑刺；③ fakeip :44/:39 强制 other 与 F04 四条默认 fail 行对代码回源；④ 三 SHA 重算与 `git show release/3.5.38:` 基线锚点回读；⑤ 白名单 D1 与新增文件。本报告只新增本文件，未改其它文件、未提交。

## 1) count20 实跑：55/54 已闭合（r1 P0-1 关闭）

实跑（原命令逐字）：

```
$ bash -c 'source docs/evidence/3.5.39/g1/count20.cmd.txt; echo $T; echo $NAMED_RE | tr -cd "|" | wc -c'
7300
54
```

Python 解析 RE：成员 55、唯一 55、无重复、54 个 `|`；`named-38.tsv` 24 + `named-39.tsv` 27 = 并集 51，`RE − 具名` 恰为 4 个既有测试（`TestCrossRunClosedLabels`、`TestPrivateAuthWrongPasswordNegativeCache`、`TestSourceCandidatesHistogram`、`TestStaleEventLedgerBounded`，代码存在于 `internal/metrics/crossrun_test.go:9`、`internal/gateway/privateauth_test.go:355`、`internal/metrics/p0_test.go:40`、`internal/scheduler/g3_fix_test.go:243`），`具名 − RE` 为空。冻结件 v2 `PLAN-FREEZE-R0.11.txt:10` 写明 `EXPECT_RUNS=55 (51+4; NAMED_RE members=55, pipes=54)`，推导行齐备。`T=7300 = ceil5(20×335+600)`，335 来源已登记于冻结件 `:11`。此项 PASS。

## P1

### [P1-1] `cancel`/`lease_timeout` 两枚举按现冻结条款仍不可达，派生点与代码分支顺序互斥

计划 `docs/3.5.39-plan.md:52` 冻结 `reportSourceError` 由 err 经 `errors.Is` 派生 `context.Canceled/DeadlineExceeded→cancel`、`ErrLeaseWaitTimeout→lease_timeout`；`:60` 又写「取消/租约超时经 `ReportOutcome` 上报的样本才带…（`fakeip` 的 neutral-egress 路径不进 `ReportOutcome`，不产生该行——冻结可达子集）」。逐叶子回源证明两值在现代码任何路径下都到不了 `ReportOutcome`，派生条款为死代码，与 `:60` 自述矛盾：

- `cancel`：`reportSourceError`（`internal/gateway/fakeip_errors.go:48-53`）先判 `IsNeutralEgressError`（其定义 `:30-31` 含 `context.Canceled`/`DeadlineExceeded`），命中即 `ReleaseProbe` 后 return，永不到达 `:54` 的 `reportSource`。派生若置于该分支之前并改为上报，则把客户端取消记成源失败，直接违反中性语义与计划 §5 不变量 3；置于之后则永不触发。其它入口同样拦截：`internal/gateway/parallel.go:1345-1350` ctx 已取消直接 return 不上报、`internal/gateway/gateway.go:1514` 以 `ctx.Err()==nil` 守门才 `Report`。计划未冻结任何直报 `ReportOutcome` 叶子（`gateway.go:1443/1457/1935`、`registryrace.go:488`）设置 `ErrKind="cancel"`，故 `cancel` 无赋值点。
- `lease_timeout`：全仓 `ErrLeaseWaitTimeout` 产生点仅 `internal/scheduler/lease.go:413`；消费点 `internal/gateway/parallel.go:1598-1601` 只 `metrics.ParFillLeaseTimeout()` 后 `continue` 换源，`internal/gateway/stream.go:595-598` 的 `leaseForWaitDecision` 错误只赋 `lastErr` 后 `continue`，均不经 `reportSourceError`/`ReportOutcome`。计划没有把这两处登记为赋值叶子，G2 按现条款实现后该枚举仍无样本，无法验收（T39-08 只断言「带 error_code」、T39-13 只断言 code=0 不伪装 HTTP，均可由 `connect` 满足，不覆盖此二值）。

结论：选一冻结并写死——(a) 把 `cancel`/`lease_timeout` 明确降为「本版冻结可达子集不含此二值、枚举保留但无验收行」并删除 `:52` 的派生承诺；或 (b) 在具名叶子（`parallel.go:1598`、`stream` 租约等待点、ctx 取消处）新增显式上报赋值并说明对中性语义/熔断行为的影响（须评估 §5 不变量 3）。现稿两头承诺，须改。

### [P1-2] `body` 无赋值叶子，`hash` 只登记 1/4 叶子，其余哈希/正文失败叶子或不进 `ReportOutcome` 或未登记

计划 `:52` 只点名 `parallel.go:1030` 整份哈希失败显式 `ErrKind="hash"`，判定表 `:70-71` 含 `body`/`hash` 两行，`:67` 括注称「hash/body 已由叶子 ErrKind 显式区分」。代码回源（`42fc904` 树）：

- `internal/gateway/parallel.go:1030`：单源时才 `reportSource(...,false,...)` 无 hints——此叶子补 `Hint{ErrKind:"hash"}` 可达，登记成立。但注意同函数多源（`len(srcs)>1`）不调用 `reportSource`，该样本不落任何 `SourceResultStage` 行，计划未声明此子集。
- `internal/gateway/midparallel.go:339-346`：中途并行整份校验失败只 `verifyFail.Add` + `recordIntegrityFailure` + log 后 return，**根本没有 `reportSource`/`ReportOutcome` 调用**。在此设 `ErrKind` 无载体；若 G2 新增上报将改变熔断/冷却行为，与计划 §5 不变量 3「不改变调度行为」冲突，须单独裁决，计划零登记。
- `internal/gateway/gateway.go:2285-2291`（`ExpectSHA` 不符、`checkDigest` 不符返回 `fmt.Errorf`）与 `internal/gateway/stream.go:1689-1707`、`internal/gateway/replica.go:591-600`：同类哈希/摘要失败各走不同出口（经 `settleTarget` 通用错误路径时 hint 仅 `Code/Mode`，摘要错误非 `upstreamError` 故 `Code=0`，按现判定表落 `connect` 而非 `hash`），计划均未登记为赋值叶子。
- `body`（正文校验失败）：全文无一处点名哪个叶子、哪种失败（截断/长度/Digest 头不一致）算 `body` 与 `hash` 的边界，生成端只能猜，枚举 `body` 实际不可达或与 `hash` 混标。

另派生细节缺口（并入此项修法）：`reportSourceError` 多数调用叶子不传 hints（`gateway.go:1383`、`parallel.go:1350`、`stream.go:682`），派生必须在 hints 为空时合成 `Hint{ErrKind}` 且不得覆盖调用方已设 `ErrKind`，计划未写此二规则。修法：逐叶子补一张赋值表（至少覆盖上述 4 处失败族，逐处注明「进/不进 ReportOutcome、多源子集、落 hash/body/connect/other」），`body` 给操作定义，或按 P1-1 同法降级登记可达子集。

## 已核对通过（无 finding）

- **③ fakeip 强制 other（r1 P1-2 关闭）**：计划 `:57` 写死 `:44` 出口在 `ReportOutcome` 前复制 hints 并写死 `Stage="other"` 覆盖 caller `Hint.Stage`，穿透用例并入 T39-11（断言叶子传 fetch、出口记 other）；`:39 connect_control` 分支同归 other、同一致写。代码对齐：`fakeip_errors.go:39` 转发 `reportSource`、`:44` 直报 `OutcomeLocalEgress`（hints 原样透传，现状确会穿透），强制写要求与现状差异点唯一、可实现。转发链 `reportSource:1539`（`internal/gateway/parallel.go:1539` 将 `hints...` 传入 `ReportOutcome`）、`fakeip:39/54` 均为变参转发，新增 `Hint.ErrKind` 字段后不丢弃，计划 `:52` 条款与代码签名相容。
- **③ F04 四条默认 fail 行与代码对得上**（`42fc904` 树逐行回读 `internal/gateway/replica.go`）：默认 `Outcome:"fail"` 在 `:851`、defer 落账 `:854`；`:908` sequential 全副本失败 return（无 Outcome 改写，靠默认 fail）；`:1022` race 胜者下标越界 return；`:1031` 可变 Tag 与权威不一致 return；`:1081` 竞速无结论无兜底 return——四条现状均为默认 `fail`，与计划 `:39-42` 表「fail（默认不变）」逐行一致，非 `noop`。同表其余行复核：`:897` sequential 提交失败置 fail、`:1043` race 先 ok、`:1047` 提交失败只改 CachePut、`:1069-1074` 兜底 fallback 且提交失败保留 fallback，均与计划 `:31-38` 一致。
- **④ 三 SHA 绑定一致（重算）**：`sha256sum docs/3.5.39-plan.md` = `2f81b78035657041c3666c924da80b90b5473e7478aa01261f1641bafe9e901a`、`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` = `9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee`，与 `PLAN-FREEZE-R0.11.txt:4,7` 及计划 `:4` 一致；`git rev-parse v3.5.38^{commit}` = `42fc9042a108cd9f399fecfdc224c8613a9d4e86` 与冻结件 `:8` `baseline_commit` 一致。任务书 Git Blob 三方一致：`git hash-object` = `b4b0dfc8321dc30785719569ea9b97d9049454ab` = `git rev-parse release/3.5.38:<taskbook>` = `git rev-parse 20912e40001ac5be0c11b6e6f02ef597fdb0d899:<taskbook>`，与冻结件 `:5-6` 登记一致，`20912e4` 为真实 commit（`docs: 任务书 R0.11…`）。
- **④ 基线锚点经 release 分支可回读为真**：`git show release/3.5.38:docs/evidence/3.5.38/g8/final-review-r2.md` 第 51 行存在 `CANDIDATE_READY_3.5.38=PASS`，且该报告自述代码 HEAD `42fc904`、`42fc904..HEAD` 仅 docs 路径；实测 `git diff --stat 42fc904..release/3.5.38 -- internal cmd main.go go.mod go.sum` 为空（纯 docs 领先）。依赖陈述本身为真（引用格式瑕疵见 P2-3）。

## P2

### [P2-1] 白名单 D1 与 §7 新增测试文件不一致（不需扩围，但计划 §4 须补登）

计划 §4 D1（`:104`）只列 `replica.go`/`crossrun.go`/`metrics.go` + `crossrun_noop_test.go`；§7（`:130`）新增 T39-06 API 子断言落点 `internal/api/crossrun_outcome_test.go` 不在 §4。核任务书 §8.2 D1 行：「§4.5 白名单 + `internal/metrics/metrics.go`、`internal/api/*`、`internal/api/web/index.html`」，且 G4-11（任务书 `:760`）判据为「G1 计划冻结白名单 **∪** §8.1/§8.2 允许写路径」——`internal/api/crossrun_outcome_test.go` 在 `internal/api/*` 集内，**不构成向任务书允许集外扩围，无需另行授权**；仅计划自身 §4 与 §7 两处口径矛盾（G4-11 审计以计划 §4 为依据文义者可能误停）。修法：§4 D1 补登该文件一行，与 §7 对齐即可，不改语义。

### [P2-2] 计划 `:98` 残留「Hint.Mode 的 14 个值」与 `:13` 订正后 10 值自相矛盾

`:13` 已按 r1 订正为 10 值 + 空串并注明非 Hint 语境字面量来源，但 `:98`（F07 段）仍写「`Hint.Mode` 的 14 个值不进入本标签」，同一冻结稿两处互斥。结论（mode 取调用点标签 `{normal,parallel,other}`，不用 Hint.Mode）不受影响，删改 `:98` 为与 `:13` 一致的 10 值表述，并全文扫 `14` 残留后重绑计划 SHA。

### [P2-3] 基线依赖锚点路径缺 ref/提交限定：当前 HEAD 树与基线 commit 树内均无此文件

冻结件 v2 `:12` 写 `docs/evidence/3.5.38/g8/final-review-r2.md`，但在 `release/3.5.39` HEAD 树与基线 commit `42fc904` 树中该路径不存在（`git ls-tree HEAD docs/evidence/3.5.38/g8/` 为空），仅存在于后代 docs 提交的 `release/3.5.38` 分支（`b0c6147`）。按任务指引 `git show release/3.5.38:<path>` 可回读验真（见上），但冻结件未写 ref 与 commit，按路径直查的独立复核者会在本分支判「锚不存在」（r1-A P1-3 同型问题）。修法：锚点补写 `release/3.5.38:b0c6147:^docs/evidence/3.5.38/g8/final-review-r2.md:51` 形式，并注明「代码基线 42fc904 与该锚点所在树仅差 docs 提交、代码 diff 0 行」一行，使三树关系可机械复核。

## 汇总

- P0=0：count20 的 55/54 与 EXPECT 推导已闭合（实跑 `7300`/`54`）。
- P1=2：P1-1（`cancel`/`lease_timeout` 派生条款与 neutral/lease 叶子分支互斥，两枚举不可达）；P1-2（`body` 无赋值叶子、`hash` 仅登记 `parallel:1030` 1/4 叶子，`midparallel:339` 连上报载体都没有）。
- P2=3：P2-1（D1 §4 未登 `crossrun_outcome_test.go`，任务书 §8.2 `internal/api/*` 已允许、无需扩围）；P2-2（计划 `:98` 的 14 值残留）；P2-3（依赖锚点缺 ref，须 `git show release/3.5.38:` 回读）。
- 通过项：fakeip :44/:39 强制 other 条款、F04 四条默认 fail 行（`replica.go:908/1022/1031/1081`）、三 SHA 重算、转发链不丢弃 `ErrKind` 的签名相容性。
- 建议：先按 P1-1/P1-2 二选一裁决（补叶子表或降级登记可达子集）订正 §3.2 并同步三 P2，重算计划 SHA 重绑冻结件后送新实例复核；本报告不构成 G1 PASS、不授权 G2。四态不变：G1=DRAFT_NOT_FROZEN（设计待订正重绑）/ 实现未授权 / 未冻结通过。
