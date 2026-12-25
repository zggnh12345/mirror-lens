VERDICT=PASS P0=0 P1=0 P2=5

# 3.5.39 G1 计划复核 B（r4-B）：hash/body 叶子挑刺补位（v5，关闭 r3-A 双 P1）

- 对象：`docs/3.5.39-plan.md` v5（161 行），sha256 `42a01b5b6f3b91c0775ca52cc8a7d5b49f918bec816c6b1783478e9606a7736a`（本轮 `sha256sum` 实测，与冻结件 `plan:` 行及 ERRATA v5 全值一致）；冻结件 `docs/evidence/3.5.39/g1/PLAN-FREEZE-R0.11.txt`。
- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，HEAD `5de1ae45813b9e4a2d2464fba2cf504e92792bae`（`git rev-parse` 实测）。代码行号以基线树 `42fc9042…`（`v3.5.38^{commit}` 实测一致）回读；`git diff 42fc904..HEAD` 仅 docs（计划+证据），无代码变更，本轮逐叶子回源成立。
- 范围（四项）：① hash 五处归属上报载体真实性；② body 死值与「叶子显式区分」残留 grep；③ connect 行括注/判定顺序、fakeip :39/:44 双强制、D1 补登、§10 登记；④ 冻结件 errata 只追加、plan sha、三 SHA/blob、count20(55/54,T=7300)。只新增本文件，未改计划/代码/冻结件，未提交。

## §1 hash 五处归属：核心 CLOSED（唯一写入点 + 四处如实登记均回源成立）

| 叶子 | 计划 v5 表述（:54） | 回源核验（基线树） | 裁定 |
|---|---|---|---|
| `parallel.go:1030` | 唯一显式写入点，单源才 `reportSource(Hint{ErrKind:"hash"})` | `:1019-1031` ExpectSHA 不符后 `len(srcs)==1` 才 `reportSource(...)`；`reportSource:1521-1539` 原样转发 `hints...` 至 `ReportOutcome`，加字段后载体真实；D2 白名单含 `parallel.go` | ✅ 成立 |
| `midparallel.go:339` | 只 `recordIntegrityFailure`，无上报载体，不补报、不产生行 | `:338-347` 仅 `verifyFail.Add`+`MidfillVerifyFailed`+`recordIntegrityFailure`+log+return；成功出口 `:382-391` 的 `reportSource` 循环在此分支不可达 | ✅ 成立（r3-A「二选一悬空」已当场裁决为不补报） |
| `stream.go:1689` | 置 `outcomeFail` 后经 `:954` 以 `code=resp.StatusCode` 上报，按派生记 `other`，不假装 hash | `:1692 outcome=outcomeFail`；defer `:938-955` 非 neutral 时 `:954 reportSource(Hint{Code:resp.StatusCode,Mode:"stream"})`。200/206 时 code≠0、不命中 connect 行，落 `other` 属实 | ✅ 成立 |
| `gateway.go:2285` | `saveBody` 错误经 `settleTarget→Report` 上报，按派生行 | `saveBody:2283-2286` 为裸 `fmt.Errorf`（非 local/tooLarge）；`fetchURL:2366-2368` 上抛 → `settleTarget:1687` → `:1510-1516 Report(hint)`，code=0∧res=fail 落 connect。载体存在（条件性与「无通道」措辞见 P2-2） | ✅ 主干成立 |
| `replica.go:591` | 只走 `finishAttempt→unifiedAttempt.finish` 账本 + `SettleProbe`，无 `ReportOutcome` 行 | `:591-594 finishAttempt(0,err)` → `unifiedwire.go:189-207` 只写 Ledger（`grep ReportOutcome` 于该文件为空）；返回 err 后由 `fetchReplicaArtifactCore:472-499` 的 defer 走 `SettleProbe(false)`+`recordReplicaSample`，确无样本行 | ✅ 成立 |

附带确认：`reportSourceError` 7 个外部调用点（`gateway:1383/1870`、`parallel:1350`、`registry:411`、`registryrace:376`、`stream:682/1909`）与计划 `:57` 列举一致，无一携带上述摘要/正文错误——v4「经 reportSourceError 转发」的错误落点已删除净（`git diff 04492a2..5de1ae4` 实测）。

## §2 body 死值：CLOSED

- 派生登记删除属实：v4 的「正文读/写失败经 `reportSourceError` 由 err 派生（`errors.Is` 区分）」整句在 v5 diff 中删除，:53 改为「主力正文叶子不经 `reportSourceError` 且无哨兵，**不设派生、不冒充**」，判定表 :72 改为「`body`（冻结死值：无可判定写入点）」。回源证实主力正文叶子（`saveBody` 读中断/长度不符、stream 长度不符 `:1631-1635`、replica `:567-573`）全部不经 `reportSourceError`、错误均为裸 `fmt.Errorf` 无类型哨兵，死值登记与代码一致。
- 残留括注 grep（全文）：`叶子显式区分/显式区分/已由叶子` 仅命中 :55 的否定式「不再声称叶子显式区分」；connect 行 :69 已改为「`hash` 仅 `parallel.go:1030` 显式行，其余校验样本落此行/other」；body 行仅保留冻结死值表述。r3-A 点名的不实括注（v4 :67）已删净。

## §3 connect 行 / fakeip 双强制 / D1 / §10：CLOSED（附 P2 表述瑕疵见 §5）

- 判定顺序自洽：:52「`Hint.ErrKind` 非空且在枚举内 → 直接采用；否则按 `code/res` 派生」与 :62 复述一致，:69 connect 行条件 `code==0∧res==fail∧ErrKind 为空` 与 `reportSourceError` 尾出口（network err → `reportSource` fail、code=0）的派生结果一致；T39-08 可由 connect 行满足「带 error_code」、T39-13 可由 connect 行满足「不伪装 HTTP」，均不需断言 cancel/lease_timeout/body 死值，与 :53 的「T39-08/13 不断言其出现」口径一致。
- fakeip 双强制落点真实：基线 `fakeip_errors.go:38-39` connect_control 分支走 `g.reportSource(...,hints...)`（→`ReportOutcome(OutcomeFail)`，不经 :44 改写点），`:43-44` 非 connect_control 的 local egress 走 `ReportOutcome(OutcomeLocalEgress)`。计划 :59 分别要求两处在调用前复制 hints 写死 `Stage="other"` 并加穿透子断言（:39 子断言、:44 并入 T39-11「叶子传 fetch、出口记 other」），:56 转发链（`reportSource:1539`、`fakeip:39/54`）不得丢弃 `ErrKind` 与基线 `hints...` 透传一致；`fakeip_errors.go`、`parallel.go`、`scheduler.go` 均在 D2 白名单（:107）内。
- D1 补登回读成立：:106 已列 `internal/api/crossrun_outcome_test.go` 并注明任务书 §8.2 依据；任务书 D1 行（:880）允许集含 `internal/api/*`，不越界。§10 登记真实存在（:152）且与 §7（:132）交叉引用对齐，含 Web 无独立断言落点的缺口说明。

## §4 冻结件 errata / 三 SHA / count20：CLOSED

- errata 只追加：`git diff 04492a2..5de1ae4` 显示冻结件仅两处变更——`plan:` 行 sha 更新为 v5 值（指针行，与 v3→v4 同型更新）+ 末尾追加 ERRATA v5 段（含 supersedes v4 `35b7ef9b…`）；既有 ERRATA v4 段原样保留，r1 冻结件 `PLAN-FREEZE-3.5.39.txt` 仍保留为更名 errata。无历史改写丢失。
- plan sha 重算：`42a01b5b…7736a`，与冻结件 `plan:` 行、ERRATA v5 一致；v5 提交 `5de1ae4` 仅含计划+冻结件+r3-A 报告。
- 任务书三绑定复算一致：sha256 `9717c95a…df2ee`（冻结件一致）；`git hash-object` = `b4b0dfc8321dc30785719569ea9b97d9049454ab` = `release/3.5.38:<taskbook>` = `20912e4…:<taskbook>`；`20912e4` 为真实 commit；基线 `42fc9042…`、prior `55aa964b…` 与冻结件一致。
- count20 复算一致：Python 解析 members=55、unique=55、sorted、pipes=54；`named-38.tsv`(24)+`named-39.tsv`(27) 并集 51，`RE−具名` 恰为既有 4 成员，`具名−RE` 为空；`T=7300 == ceil5(20×335+600)`，与冻结件 counts 行一致。

## §5 P2（非阻断，建议随实现期文档订正，不回炉 G1）

- **P2-1 connect 行「含上列三路无通道样本」表述与同段枚举矛盾（:55）**：midparallel/replica 无样本行、stream 样本落 `other`，实际只有 gateway 样本落 connect 行；:54 逐叶括注与 :69 判定表均正确，仅 :55 汇总句计数失准。
- **P2-2 gateway「`Report` 无 ErrKind 通道」机制表述不精确（:54）**：基线 `Report:1396` 原样转发 `hints...`，计划新增 `Hint.ErrKind` 后通道即存在；真实约束是 `settleTarget:1511-1515` 构造的 hint 未写入 ErrKind 且错误无哨兵无法可靠区分。另该上报有条件（`ctx.Err()==nil` :1510、`t.c!=nil`），计划未提该守门（不影响「不记 hash」的冻结裁决）。
- **P2-3 digest 兄弟叶子未登记 + :54 粗标题过宽**：stream `:1705`（Digest 头不符）、gateway `:2291`、replica `:596-602` 与已登记叶子同出口同处置（other/connect/无行），逐叶表完整性缺这三处；:54「其余摘要校验点**不产生本指标行**」对 stream/gateway 不严格成立（产生 other/connect 行，靠各括注消解）。
- **P2-4 死值条件句与 hash 行限定残留**：:62 仍保留「取消/租约超时经 ReportOutcome 上报的样本才带 cancel/lease_timeout」条件句（r3-A §1 建议删除项，v5 未删；真条件句不伪造，但与 :53 死值登记并存易误读）；判定表 :73 `hash` 行未加「仅 parallel:1030」限定（靠 :54/:69 消解）。
- **P2-5 沿袭文字残留**：:45「`esc(r.outcome)`」与 :11 订正表述矛盾、:100「`Hint.Mode` 的 14 个值」与 :13 的 10 值+空串矛盾（r3-A §6 沿袭，v5 未改；均属 r2 残留，不在本轮四项范围）；冻结件 `review_paths:` 仍只列 r1/r2（未含 r3-A），v5 diff 删去了原 stage 枚举行（:57-61/:126 仍可推知 probe/fetch/other）。

## 结论

- **已关闭**：r3-A 双 P1（hash 叶子表落点不存在 / midparallel 二选一悬空、body 派生不可达 + 不实括注）——v5 五处归属全部回源成立，hash 唯一显式写入点（parallel:1030）载体真实，body 真正登记为冻结死值且全文无残留不实括注；fakeip :39/:44 双强制、D1 补登、§10 登记、冻结件 errata 与三 SHA/count20 均复算一致。
- **P2×5**：均为汇总句计数、机制措辞、兄弟叶子登记完整性、死值条件句与沿袭文字残留，不改变任何写入点与判定结果，不阻断 G1；建议实现期顺带订正（重点 P2-1/P2-2 两处措辞）。
- 本报告仅新增本文件，未改计划/代码/既有冻结件，未提交。VERDICT 以首行为准：`PASS P0=0 P1=0 P2=5`（补位复验，不重复 r3-A 的 G1 状态裁定）。
