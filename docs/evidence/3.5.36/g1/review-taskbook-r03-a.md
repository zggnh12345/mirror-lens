# Mirror Lens 3.5.36 R0.3 任务书复审报告（复审人 A）

**待审文件**：`docs/3.5.36-unattended-delivery-R0.3.md`
SHA-256 `6c4eb2aab59dc962ec1af89c244dabd9d2479c56161a5b09d34fead11dc95701`（实测一致），commit `2d7f9b4`
基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本常量 `3.5.35`（`internal/version/version.go:13`），`go1.27.3 linux/amd64`
上一轮 A 报告：`docs/evidence/3.5.36/g1/review-taskbook-r02-a.md`（F1 P1 + F2–F8 P2）

**VERDICT=CHANGES_REQUIRED**

F1（P1）已关闭；F3–F8 已关闭；**F2 未关闭**（§10.0 门禁 6 仍为旧表述，与 §4.2 直接矛盾）。新发现 P1 × 1（§10.5 第 5 项与 §8.4 归还时点冲突）、P2 × 7。

---

## 一、首轮 A 发现逐条关闭核对

| 编号 | 级别 | R0.3 位置 | 判定 | 证据 / 残余 |
|---|---|---|---|---|
| F1 | P1 | :533（D-1）、:1076（§18 第 1 条）、:529（门禁 4） | **已关闭** | D-1 末段明文"本冻结稿显式取代 R0.1 §10 G0 硬门禁中'任一硬门禁失败即缩回 A2、由所有者重新裁定'的条款；该裁定属内部技术范围，不涉及 §20 外部授权，理由与对应 P1 提交 SHA 记入 `PLAN-FREEZE.txt`"——与 R0.1 实际条款（`3.5.36-unattended-delivery-R0.1.md:507`，位于 §10 G0 子节）逐字对应，节号引用正确。§18 第 1 条改为"G0 证据层为 1 PASS + 5 CONDITIONAL（其中门禁 4 在基线为 FAIL）…才允许 CANDIDATE_READY"，与门禁表（1/2/3/6 CONDITIONAL、4 FAIL→CONDITIONAL、5 PASS）计数一致，不再把证据层未闭合项写成已闭合。残余见 P2-2（字段清单）与 P2-1（:568 版本号）。 |
| F2 | P2 | :216（§4.2）已改；**:531（§10.0 门禁 6）未改** | **未关闭** | §4.2 已按建议改为"`:1356/:1413/:1466/:1481` 由 `sealed` 条件守卫；`:1091/:1438/:1448/:1496` 位于 `rec != nil`/`recoveryOwned` 的 Blob 失败路径中**无条件** `abortBlobResponse`，保持原无条件 fail-closed 语义，不得新增 `sealed`/`blobIntegrity` 条件守卫"。但门禁 6 证据列仍写"4 个 abort 点（`:1356/:1413/:1466/:1481`）与 `:1091/:1438/:1448/:1496` **全部绑定 `blobIntegrity`**"。见 P1-1。 |
| F3 | P2 | :219（§4.2 `recoveryOwned`） | **已关闭** | 改为"定义 `:966`；使用点 `:1009`、`:1040`、`:1079`、`:1391`、`:1486` 逐处不得改写"，第 5 处使用点已补入。回归断言以新具名测试承载：§11.4:758 `TestRecoveryOwnedSnapshotPreservedAtPartNilTail`（对应 `stream.go:1391` `if part == nil && !recoveryOwned`）。§12 G3-A 未点名 `:1391`（仅"`recoveryOwned` 快照语义未被改写"），可接受。 |
| F4 | P2 | :146（§3.1 第 9 条）、:533（D-1）、:603-608（§10.5 第一批）、:1076（§18 第 1 条） | **已关闭** | 统一为"三项基线前置缺陷 + 一项结构拆分，共 4 项前置修复，均不挂 A1 开关"；D-1 列 4 项、§10.5 第一批列 4 项、§18 第 1 条"§10.5 第一批 4 项前置修复"四处一致。全文已无"三个/三项修复"残留（唯一另一处"三项"在 :897，指 D-7 运行期阈值，无关）。 |
| F5 | P2 | :322（§5.5 第 9 条） | **已关闭**（引入新缺陷） | 改为"本冻结稿裁定 `crossSource` **不置位**…G3/G5 若证明必须置位，按 §0.2 另起 R0.3，不覆盖本文件"，"由 G1 冻结结论执行"的悬置表述已消除。但"另起 R0.3"在本文件即 R0.3 时自指，见 P2-1。 |
| F6 | P2 | :116（§2.4 第 3 条）、:1106（§19 第 10 条） | **已关闭** | 两处均补"代码层面存在该双记账窗口；生产是否稳定复现依赖 `t.c.ProbeTok` 的具体值，G0 标 `NOT_VERIFIED`（`g0/probe-settlement-matrix.md` §2.1）"，确定事实与证据边界分离。 |
| F7 | P2 | :690（§11.2）、:806（§11.7 行）、D-9 :546 | **已关闭** | 新增 `TestHandoverRequiresPreferredTarget`，§11.7 增加"非 Preferred 候选｜一律排除（`TestHandoverRequiresPreferredTarget`）"行。 |
| F8 | P2 | :649（§10.7） | **已关闭** | 改为"因 `scripts/g4_named_tests.sh` 硬编码 `<workdir>`，不能直接复用；G4 另写命令并归档"，语句完整，与 §13.1:871 表述一致。 |

---

## 二、R0.3 全文复审（安全不变量）

已逐项复核 R0.3 新增/改写段落，与代码实测对照：

1. **§4.2 拆分（:203-221）**：`blobIntegrity`/`blobLegacySwitchForbidden`/`coldRecoveryEligible`/`recoveryOwned`/`recoveryHealthy`/`blobHandoverEligible` 六个概念与基线行号一致；新增的"`blobHandoverEligible` 判定须独立于 `onSlow` 的 `blobLegacySwitchForbidden` 早退（`:1145`）求值"与 §11.3:743 测试配套，不改变 `:1145` 原义，自洽。
2. **§4.1 作用域与 `blobFloorP0Bps`（:182、:185、:188）**：`SpeedRecentKBps` 为 `b/ms`，`×1000` 后与 `1048576 B/s` 比较，量纲正确（`1 MiB/s = 1048576 B/s`）；"对所有 kind 生效"与 §12 G3-C:851、D-1 末句一致。**但 §10.4:579 仍用已废弃符号 `blobAbsoluteFloorBps`（P2-3）**。
3. **§4.1 触发（:193-194）**：`sent > 0`、`total >= SwitchMinFileMiB`、`sent <= floor(0.8×total)` 与基线 `watch.go:135`（`total < w.minFile || sent <= 0`）、`watch.go:141-145` 实测一致；"去掉 `watch.go:141-144` 的 `maxSent` 夹紧"指向的正是 `allow = w.maxSent` 夹紧段，行号正确。`slowMeasured()`（`:154-159`）+ `switchAllowed()`（`giveUp`/`maxSwitch==0`/`switches`/`gap`/`maxSent`）拆分覆盖 `slow()` 全部早退，`slow()` 语义可逐条还原。
4. **§5.3 速度门槛（:292）**：`F = max(switch_floor_mib_per_sec × 1 MiB, 1 MiB/s) = max(switch_floor_mib_per_sec, 1) × 1048576 B/s`，§8.4:483、§9.1:498 三处定义一致，算术正确。引用 `watch.go:240-260`（`dynamicThresholdBps`，实为 :246-258）、`:264-284`（`peerMedianBps`）行号正确。**"现有…严格保持"与基线 `watch.go:247` 无 clamp 存在细微偏差（P2-6）**。
5. **§8.1 新增 HTTP 状态分类（:434）**：401/403、429、404/410、5xx 均归"真实目标故障"，与结算表第 2 行一致，不落入中性放弃；与 :431（健康源 `SettleProbe` 空操作须靠 `reportSource(false)`）、:432（令牌只结算一次）不冲突；§11.3:738-740 有对应具名测试。
6. **§8.4 归还时点（:487）**：放弃路径"worker 退出（generation Done）后归还"与 §8.1:425、§8.2:441、§8.3:464 一致；接管路径"`overlapRing` 立即归还、`probeBufferBytes` 排空后归还、并发槽在 probe→ACTIVE 转换时归还"与 §5.5 第 5/6/7 条（不等旧 generation Done、缓冲从 `handoverOffset` 起 ≤64 KiB 喂入、同一 Body reader 转 ACTIVE）、§8.3 第 4 条（PROBING→ACTIVE）一致，且 §11.3:741/742 有具名测试。**§8.4 与 §5.5/§8.3 一致；但与 §10.5 第 5 项冲突（P1-2）**。
7. **§11.3 新增测试与 §4.1/§8.1/§8.4 对照**：`TestHandoverTriggerNotDisabledBySwitchMaxZero`、`TestHandoverTriggerIgnoresMaxSent`、`TestHandoverTriggerRespectsMinFileAndProgressGate`（§4.1:193-195）、`TestBlobRequestReachesHandoverTriggerWhileLegacySwitchForbidden`（§4.2:221）、`TestStreamWatchSlowBehaviorUnchanged`（§4.1:194）、`TestHandoverProbe429UsesRetryAfterCooldown`/`AuthReject`/`5xx`（§8.1:434）、`TestHandoverReleasesProbeSlotAfterActivation`/`ReleasesBuffersAfterActivation`（§8.4:487）均一一对应，无悬空或反义命名。§11 具名测试实测 125 个唯一（与 :871 一致，见 P2-4 口径）。
8. **§10.0 D-1（:533）与 §18 第 13 条（:1088）、§10.8（:657）、§20（:1127）、§19 第 14 条（:1110）**：开关默认 false 的禁令链条闭合，§17:1065 还把默认值列入 `candidate-manifest.txt` 必填字段；仅 §20:1116 兜底授权句无例外（P2-5）。
9. **锚点复核**：`stream.go:1082-1097`（`:1091` 无条件 abort）、`:1312-1327`（裁决点 a，`:1314` putBuf）、`:1356`、`:1367-1371`（裁决点 b）、`:1391`、`:1413`、`:1432-1450`（`:1438/:1448` 无条件）、`:1466`、`:1481`、`:1486-1497`（`:1496` 无条件）全部与任务书记述一致；`docs/evidence/3.5.36/g0/` 实际 16 份文件，与 §17:1033 一致。**未发现编造行号。**

---

## 三、Findings

### P1-1 — §10.0 门禁 6 证据列（:531）仍称 `:1091/:1438/:1448/:1496` "全部绑定 `blobIntegrity`"，与 §4.2（:216）矛盾

- **问题**：§4.2 已按 F2 改正，门禁 6 未同步。实测：`stream.go:1091`（`rec != nil` + `rec.append` 失败、摘要无法接管）、`:1438`（`rec != nil` + `WaitAsyncCheckpoint` 失败）、`:1448`（`rec != nil` + `Digest` 失败）、`:1496`（`recoveryOwned && rec != nil` + sha 不一致）四处均为**无条件** `abortBlobResponse`，代码上没有 `sealed`/`blobIntegrity` 条件；只有 `:1356/:1413/:1466/:1481` 是 `if sealed`。门禁表是 §18 第 1 条"闭合条件"与 G3/G4 的验收口径，按旧表述实现会给无条件 fail-closed 路径加 `blobIntegrity` 守卫——正是 F2 要防的行为改变（漏掉 fail-closed 或引入与 A1 资格相关的跳过）。
- **建议**：门禁 6 证据列改为"`:1356/:1413/:1466/:1481` 由 `sealed` 条件守卫；`:1091/:1438/:1448/:1496` 为 `rec`/`recoveryOwned` 路径的无条件 fail-closed abort，不得新增 `sealed`/`blobIntegrity` 条件守卫，也不得因 A1 资格判断跳过（§4.2）；`:1145` 旧换源禁用保留为独立不变量；§11.6 具名测试为必需门禁"。

### P1-2 — §10.5 第二批第 5 项（:612）"worker 退出后归还"与 §8.4 冻结归还时点（:487）、§11.3:741 冲突

- **问题**：§8.4:487 冻结"接管成功时…**并发槽在 probe→ACTIVE 转换时归还**（此后不再是探测）"，§11.3:741 `TestHandoverReleasesProbeSlotAfterActivation` 钉死；但 §10.5:612 仍写"全局 32 MiB / 4 并发 try-acquire，**worker 退出后归还**"。接管成功后 probe worker 并不退出：同一 Body reader 由 PROBING 转 ACTIVE 继续供数（§8.3 第 4 条、§5.5 第 7 条），只在请求结束时才 Done。按 §10.5 实现，并发槽被持有到请求结束——4 个并发请求各自接管后即长期占满全局探测预算，后续请求全部被 try-acquire 拒绝，与 §8.4 冻结值、§11.3:741 断言同时矛盾。
- **建议**：§10.5 第 5 项改为"全局 32 MiB / 4 并发 try-acquire；放弃路径在 worker 退出（generation Done）后归还内存与并发槽；接管路径按 §8.4 归还时点（并发槽在 probe→ACTIVE 转换时归还、`probeBufferBytes` 排空后归还、`overlapRing` 立即归还）"。

### P2-1 — 版本自引用错误（:17、:20、:25、:322、:568）

- **问题**：本文件即 R0.3，但 §0.1:17 把本文件描述为"R0.2：G0 完成后的合并冻结稿"；§0.2:20/:25 与 §5.5:322 写"任何实质变更另起 R0.3"（应为 R0.4）；§10.3:568 写"本任务书 R0.2 由两名未参与起草的独立 Reviewer 审核"。后果：变更纪律（§0.2 第 2 条"不得先实施、后补写契约"）指向自身版本号而不可执行；§10.3 描述的送审对象错误，PLAN-FREEZE 记录将与实际冻结稿（R0.3）不符。
- **建议**：:17 改"R0.3：经 R0.2 双审核 CHANGES_REQUIRED 逐条修订后的冻结稿"并保留 R0.2/R0.1 历史条目；:20/:25/:322 改"另起 R0.4"；:568 改"本任务书 R0.3（前身 R0.2 亦经两轮审核）由两名未参与起草的独立 Reviewer 审核"。

### P2-2 — `PLAN-FREEZE.txt` 必填字段清单（:26、:569）未收录 D-1 裁定项

- **问题**：F1 第 3 子项要求在冻结记录中记入 D-1 裁定理由与对应 P1 提交 SHA（:533 已写入），但 §0.2 第 3 条 :26 与 §10.3 :569 的字段清单只有"任务书 SHA-256、冻结时间、基线 commit、版本常量、Go 工具链、关键文件 blob SHA、外部授权边界范围"。按清单机械生成冻结记录会漏掉该裁定。
- **建议**：两处清单追加"D-1 裁定（继续 A1、不缩回 A2）、理由与对应 P1 提交 SHA（§10.0）"。

### P2-3 — §10.4 P0 第 2 项（:579）使用已废弃符号 `blobAbsoluteFloorBps`

- **问题**：R0.3 已在 §4.1:182/:185、§8.4:484 统一为 `blobFloorP0Bps`（并把 R0.2 §8.4 的 `blobAbsoluteFloorBps` 行替换为 `F` 行），:579 仍写 `SpeedRecentKBps*1000 >= blobAbsoluteFloorBps`。该符号在 R0.3 无定义，实现者无法判定 P0 阈值取固定 1 MiB/s 还是 `F = max(switch_floor_mib_per_sec,1)`。
- **建议**：改为 `blobFloorP0Bps`，并保留"不读 `switch_floor_mib_per_sec`"的说明。

### P2-4 — §13.1 具名测试门禁口径（:871）：抽取需去重，且 §10.4 的 9 个 P0 具名测试不在门禁内

- **问题**：(a) 从 §11 按反引号抽取测试名实测为 126 处、去重后 125；重复项是 §11.7:806 矩阵行里的 `TestHandoverRequiresPreferredTarget`。"冻结时点 125 个"与去重结果一致，但文档未写去重步骤，`wc -l g4/named-expected.txt` 若未 `sort -u` 会得 126，与冻结记录数不等而误判门禁失败。(b) §10.4:587-597 的 9 个 P0 具名测试（`TestStickyBonusRequiresFreshFastProxySpeed` 等）不在 §11，因而不进 `named-expected.txt`、不受 `comm -23` 存在性门禁约束；而 §18 第 3 条要求 P0 回归全绿。
- **建议**：(a) 在 :871 写明抽取命令含 `sort -u`（或注明 §11.7 的重复引用）。(b) 把 9 个 P0 测试并入 §11（或新增 §11.10），或明确"named-expected = §11 125 + §10.4 9 = 134"并同步 `comm -23` 与 `wc -l` 判据。

### P2-5 — §20:1116 兜底授权句无例外，与 §10.8:657、§20:1127 的开关默认值禁令冲突

- **问题**：:1116 写"技术取值与常量冻结，均由主控自定，不需要外部批准"；:657 写"把生产默认值改为 true 属外部授权边界（§20），本任务书不授权，**也不由主控自裁**"；:1127 把该项列为外部边界。新增禁令本身正确且被 §18 第 13 条、§19 第 14 条、§17:1065 引用，但首句未留例外，冻结稿内出现授权归属矛盾。
- **建议**：:1116 改为"…均由主控自定，但下列外部授权边界项除外"，或把 :1127 前置并标注"本条优先于上句"。

### P2-6 — §5.3:292 与 §9.1:498 "现有动态门槛…严格保持" 与基线不完全等价

- **问题**：基线 `watch.go:247` 为 `fBps := g.par.SwitchFloorMiBPerSec * 1024 * 1024`，加载路径未做下限夹紧（默认 1 见 `internal/config/config.go:453`，UI 下限 1 见 `internal/api/config.go:283`，但配置文件可手改为 0）。本稿 `F = max(switch_floor_mib_per_sec, 1) × 1048576 B/s` 在配置 <1 时严于基线，属 A1 加固而非"严格保持现有"。G3/G4 若按"与基线动态门槛完全一致"核对，可能把该下界判为未声明的行为变化。
- **建议**：在 :292 与 :498 注明"A1 对 `F` 另取不低于 1 MiB/s 的下界（基线未 clamp，仅配置默认 1 / UI 下限 1）；旧换源路径不变"。

### P2-7 — §5.3:295 交叉引用指向错误小节

- **问题**："目标缓冲已满…此时接管所需 lead 条件必然已满足（见 §5.4 算术）"，但 3.5 MiB = 4 MiB − 512 KiB 的算术在 §5.3:296，§5.4 是重叠前缀校验（其 :307 反向指向 §5.3）。
- **建议**：改为"（见 §5.3 可切换的最大重叠）"。

---

## 四、§20 外部边界复审

- :1118-1131 逐项边界完整，未出现"所有者批准内部事项"类残留；:1127 新增"将 `ZeroStallBlobHandoverEnabled` 生产默认值改为 true"禁令，与 §10.8:657、§18 第 13 条、§19 第 14 条、§17:1065 一致，方向正确（3.5.36 候选交付默认 false 是内部可验证项，翻默认为外部授权）。
- :1133 冻结外新事实"先停边界、归档、主控裁定"保留，与 §0.2 第 2 条不冲突。
- 唯一问题为 :1116 兜底句（P2-5）。

---

## 五、冻结判定

- 首轮 A 发现：F1/F3/F4/F5/F6/F7/F8 已关闭；**F2 未关闭**（P1-1）。
- 安全不变量：`§5.1` 偏移不变量、3.5 MiB 算术、`F` 三处定义、§8.4 与 §5.5/§8.3 的归还时点、§8.1 四类结算与新增 HTTP 状态分类、`recoveryOwned` 快照/`recoveryHealthy` 运行态拆分、`blobIntegrity` 语义——除 P1-1、P1-2 两处矛盾外自洽。
- 锚点真实性：通过（未发现编造行号；抽查 `stream.go` 12 处、`watch.go` 5 处、`g0/` 16 份文件、§11 125 个测试名均与实物一致）。
- 阻断项：P1-1（门禁 6 旧表述）、P1-2（§10.5 第 5 项归还时点）。二者均为冻结稿内部相互矛盾，且都落在"Blob 异常终止语义"与"全局探测预算"两个安全/资源不变量上。**P1-1、P1-2 修毕即可冻结；P2-1–P2-7 建议同批修订（其中 P2-1、P2-2 涉及冻结记录与版本标识，建议随冻结稿一并改）。**

审核人 A（只读），未修改仓库；报告仅写入 `/opt/data/cache/scratch/ml-3.5.36/g1/review-taskbook-r03-a.md`。
