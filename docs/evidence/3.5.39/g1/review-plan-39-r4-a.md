VERDICT=PASS P0=0 P1=0 P2=6

# 3.5.39 G1 r4-A：v5 hash/body 死值登记复验（补 r3-B 独立位）

- 对象：`docs/3.5.39-plan.md` v5（161 行），`sha256sum=n42a01b5b6f3b91c0775ca52cc8a7d5b49f918bec816c6b1783478e9606a7736a` 本轮复算一致；冻结件 `docs/evidence/3.5.39/g1/PLAN-FREEZE-R0.11.txt` 含 v5 errata（supersedes v4 `35b7ef9b…`）。
- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，HEAD `5de1ae45813b9e4a2d2464fba2cf504e92792bae`，工作树干净。代码行号以基线树 `42fc9042a108cd9f399fecfdc224c8613a9d4e86`（`v3.5.38^{commit}`）`git show` 回读；`git diff --stat 42fc904..HEAD -- internal cmd main.go go.mod go.sum` 为空，仅 docs 差异。基线全仓无 `ErrKind`（计划新增字段），故「显式写入点」按计划 D2 落点核。
- 对照件：r3-A `review-plan-39-r3-a.md`（`VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=4`）。本轮只判四项：hash 逐叶登记、body 死值+connect 括注、冻结件复算、T39-08/13 断言面。只新增本文件，未改计划/代码/冻结件，未提交。

## §1 hash 逐叶：与代码逐一相符，唯一显式写入点成立（r3-A P1-1 CLOSED）

| 叶子（基线） | 实际通道（回源） | v5 登记（`:54`） | 判定 |
|---|---|---|---|
| `parallel.go:1019-1031` 整份校验失败 | `len(srcs)==1` 才 `g.reportSource(...)`（`:1030`，现无 Hint 参）；`reportSource:1539` 转发 `hints...` 给 `ReportOutcome`，ErrKind 通道真实存在 | 唯一显式写入点，D2 同文件补 `Hint{ErrKind:"hash"}`，单源才 | 相符 |
| `gateway.go:2285`（`2283-2286` ExpectSHA 不符） | `saveBody:2286` 返回 `code=0`+`fmt.Errorf` → `fetchURL:2366-2368` 或直调 `:1682` → `settleTarget:1687`；relaySequential 经 `isRelayableTargetError`（`blob_recovery.go:303-325`，非 local/tooLarge/cancel→`isSourceFault=true`）、relayLegacy 经 `!isSourceFault=false`，两路均达 `:1510 ctx.Err()==nil` 门内失败 `Report:1516`（注：`:1419` 是成功路，失败路是 `:1516`）；该处 Hint 仅从 `upstreamError` 取 Code，此叶为普通 `fmt.Errorf` 故 `Code=0`，无校验原因可分 | 经 `settleTarget→Report`，按派生行（`code=0∧ErrKind 空→connect`） | 相符（现行 `:54` 旧句「经 reportSourceError」已删净） |
| `stream.go:1689`（`:1681-1697` ExpectSHA 不符） | 置 `outcomeFail`（`:1692`）后走 defer 出口 `:954 reportSource(Hint{Code:resp.StatusCode,Mode:"stream"})`，无校验原因通道；200/206 时派生落 `other` | 经 `:954` 以 `code=resp.StatusCode` 上报，记 `other`，不假装 hash | 相符 |
| `replica.go:591`（`:588-594` ExpectSHA 不符） | `up.finishAttempt(0,err):593` → `gateway.go:2019-2023` → `unifiedAttempt.finish`（`unifiedwire.go:189-207` 写 `Ledger().Record`）；结算 defer `:472-499` 走 `SettleProbe`/`ReleaseProbe`+`recordReplicaSample`，全程无 `ReportOutcome`/`reportSourceError` | 只走 `finishAttempt→unifiedAttempt.finish` 账本+`SettleProbe`，无 `ReportOutcome` 行 | 相符 |
| `midparallel.go:339`（`:338-347` 整份校验失败） | 仅 `verifyFail.Add`+`MidfillVerifyFailed`+`recordIntegrityFailure`+log+return，无上报载体 | 只 `recordIntegrityFailure`，无上报载体，**不补报**（当场裁决，r3-A 二选一已决） | 相符，裁决闭合 |

结论：全仓 `reportSource` 调用点枚举（`git grep` 基线）无第二个摘要校验显式上报点；`hash` 唯一显式写入点+其余四叶如实登记不产生 hash 行，与代码逐一相符。P1-1 关闭。措辞注（不升 P1）：`:54`「`Report` 无 ErrKind 通道」应读作「`:1516` 构造处无校验原因可分」——`Report:1396` 本身转发 `hints...`，通道在类型上存在，缺的是此叶的信息源；计划选择不线程传递、落派生行connect，口径自洽。

同族未点名兄弟叶（P2-5）：`gateway.go:2288-2291 checkDigest`、`stream.go:1699-1707 checkDigest`、`replica.go:596-601 checkDigest` 与上述三叶同出口、同落行（分别 connect/other/无行），v5 未逐一点名（r3-A 曾要求并列 `:1705`）。因登记锚点在出口函数（`settleTarget:1516`、`:954`、`finishAttempt`）而非叶内，实施不会走偏，仅完备性缺口。

## §2 body 死值 + connect 括注（r3-A P1-2 CLOSED）

- 主力正文叶子不经 `reportSourceError`（其定义 `fakeip_errors.go:34`，外部调用点实测 7 处：`gateway.go:1383/1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682/1909`，无一携带下列错误）：
  - `saveBody` 读中断 `gateway.go:2256 fmt.Errorf("读取上游中断: %w")`、长度不符 `:2265 fmt.Errorf("长度不符…")` → `settleTarget→Report:1516`（同 §1 链）；
  - `stream.go:1631-1635` 长度不符置 `outcomeFail` → defer `:954` 以 `Code=resp.StatusCode` 上报，无 ErrKind 通道；
  - `replica.go:567` 读中断（`local(fmt.Errorf(...%w))`）、`:573` 长度不符（`fmt.Errorf`）→ `fail()`→`finishAttempt`+`SettleProbe`，无样本行。
- 错误无哨兵：上列均为 `fmt.Errorf` 文本（`:2256` 的 `%w` 只包底层 io 错误，无专用类型/sentinel），`errors.Is` 不可区分「读错误 vs 连接错误」；计划 `:53` 登记 `body` 为冻结死值、**不设派生、不冒充**，判定表 `:72` 行同步标「冻结死值：无可判定写入点」。登记成立，死值处理与 cancel/lease_timeout 同口径（`:53/:70-71`）。
- connect 派生行：`code==0∧res==fail∧ErrKind==""`（`:55/:69`），明示「含三路无通道样本，属冻结口径近似归类，不再声称叶子显式区分」；旧括注「hash/body 已由叶子 ErrKind 显式区分，不落此行」全文 grep 零命中，已删。P1-2 关闭。

措辞残留（P2-6）：`:62` 仍保留「取消/租约超时经 ReportOutcome 上报的样本才带 cancel/lease_timeout」条件句，与 `:53/:70-71`「无生产写入点」死值登记并存（真条件句但读起来互斥，r3-A 已建议删，v5 未删）；判定表 `:73`「哈希校验失败 | hash」行未在行内限定「仅 parallel:1030」（靠 `:54/:69` 上下文限定）。均不改变断言面，列 P2 不阻断。

## §3 冻结件复算：一致（实测，不沿用自述）

- 计划：`sha256sum docs/3.5.39-plan.md = 42a01b5b…7736a`，与冻结件首段及 v5 errata 一致。
- 三绑定：任务书 `sha256sum = 9717c95a…df2ee`、`git hash-object = b4b0dfc8…45ab`，与冻结件 `:4-6` 一致，且等于 `git rev-parse 42fc904:<taskbook>` 与 `20912e4:<taskbook>` 双值；`20912e4` `cat-file -t=commit`；`v3.5.38^{commit}=42fc9042…`、`v3.5.37^{commit}=55aa964b…` 与冻结件 `:8-9` 一致。`PLAN-FREEZE-3.5.39.txt`（r1 errata）保留、R0.11 为任务书指定名，两件并存。
- count20：`source count20.cmd.txt` 得 `T=7300`，`NAMED_RE` 成员 55、唯一 55、已排序、管道 54；`named-38.tsv` 24 + `named-39.tsv` 27 并集 51，`RE−具名` 恰为既有 4 成员（`TestCrossRunClosedLabels`、`TestPrivateAuthWrongPasswordNegativeCache`、`TestSourceCandidatesHistogram`、`TestStaleEventLedgerBounded`），`具名−RE` 为空，与冻结件 `EXPECT_RUNS=55 (51+4; members=55, pipes=54)`、`T=7300=ceil5(20*335+600)` 一致。55/54 仍成立。

## §4 T39-08/13 断言面：已对齐（无通道路径不断言死值）

- `:53` 明文冻结死值「T39-08/13 不断言其出现」（cancel/lease_timeout/body）；hash 仅 `parallel:1030` 显式行，其余校验样本落 connect/other（`:54/:69`），计划未要求任何无通道样本断言 hash。
- 任务书面可满足性：T39-08「实际正文回源失败进 `stage=fetch,result=fail` 且带 `error_code`」可由 code=0 的 `connect` 行（或 http_5xx 行）满足；T39-13「`code=0` 不伪装 HTTP」可由 `connect` 行满足——均不覆盖死值，口径自洽。§7（`:133`）只列具名测试名与落点，无逐项 error_code 取值断言与死值冲突。对齐成立（措辞残留见 P2-6，不构成断言面冲突）。

## §5 P2 残留（不阻断本轮四项裁定）

- P2-1（r3 沿袭）：`:100`「`Hint.Mode` 的 14 个值」与 `:13` 订正的 10 值+空串互斥。
- P2-2（r3 沿袭）：`:45`「`index.html:1084/1086/2200` 用 `esc(r.outcome)`」与 `:11` 订正（`:1086/:2096` 经 esc、`:1084/:2200` 直接文本）矛盾。
- P2-3（r3 沿袭）：`:83` F06 DTO 仍只列字段名，`outcome` 表示、`at` 形态、`s.sch==nil` 响应未冻结。
- P2-4（r3 沿袭）：`:98-100` mode 折叠未写明由 `SourceCandidatesByMode` 函数内归一。
- P2-5：checkDigest 同族兄弟叶（`gateway:2291`/`stream:1705`/`replica:601`）未点名（同出口同落行，见 §1）。
- P2-6：`:62` cancel/lease_timeout 条件句与死值登记并存、`:73` hash 行未限定单源（见 §2）。

## 结论

- **r3-A 两条 P1 已关闭**：① hash——唯一显式写入点 `parallel.go:1030`（单源）成立，gateway/stream/replica/midparallel 四叶登记与代码通道逐一相符，midparallel 二选一已当场裁决不补报；② body——主力正文叶子不经 `reportSourceError` 且无哨兵，死值登记+不设派生成立，connect 行不实括注已删、改注近似归类边界。
- 冻结件：计划 sha `42a01b5b…`、任务书三 SHA/blob、count20 55/54/T=7300 复算一致。
- T39-08/13：已与死值/无通道样本对齐，不断言 hash/body/cancel/lease 在无通道路径出现。
- 残留 P2×6（4 项 r3 沿袭 + 2 项本轮新记措辞/完备性），不阻断 G1 计划冻结裁定范围内的四项复验结论；建议下轮顺带清理。
- 本报告仅新增本文件，未改计划/代码/冻结件，未提交。VERDICT 以首行为准：`PASS P0=0 P1=0 P2=6`。本裁定范围限 r4-A 四项，不替代 G1 整体门禁与后续阶段授权判断。
