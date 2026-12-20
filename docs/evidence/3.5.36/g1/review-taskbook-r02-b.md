# G1 任务书独立审核报告 · 审核人 B（实施可行性 / 门禁与交付闭环）

- 待审文件：`docs/3.5.36-unattended-delivery-R0.2.md`
- 实测 SHA-256：`1a244a734e9c62e129e364ef54deedef95904844b2512f60e7bf10ff3f77f4e4`（与送审值一致）
- 行数：1117；基线 repo HEAD：`1c3c8e5`（任务书提交），代码基线 `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`
- 审核方式：只读；未改 repo、未提交；与审核人 A 互不可见
- 审核范围：阶段/所有权/提交拆分/回滚点；G4/G5/G6 门禁可执行性；§17/§18 证据与交付闭环；授权边界；可验证性；对 R0.1 的回归

---

## VERDICT = CHANGES_REQUIRED

- P0：1 项；P1：11 项；P2：13 项。**P0 与全部 P1 必须修订后才能冻结。**
- 结论摘要：任务书主体（字节/偏移契约、sealed 四拆、generation 生命周期、探测结算四分类、G6 统计口径）质量高，绝大多数行号与数值经我独立复核**属实**；问题集中在**交付闭环**（提交/回滚/证据权威文件）、**两处数值门槛定义**、**R0.1 一条要求的丢失**、以及**一处授权边界回退**。

---

## 一、已独立核验为真的关键事实（供裁定参考，不作为问题项）

| 声明 | 核验结果 |
|---|---|
| `internal/version/version.go:13` = `3.5.35` | 真 |
| `scripts/check-version.sh:30-33` 依赖 `const Version = "X.Y.Z"` 行格式 | 真（sed 在 :31） |
| `scripts/g4_named_tests.sh` 硬编码 `<workdir>` | 真（:5,:7-10） |
| `stream.go:913 sealed`、`:1099 _, werr := out.Write(b)`、`:1269 resp.Body.Read`、`:974-975` 丢弃 waitReaderDone 后 release、`:966 recoveryOwned := rec != nil`、`:1312-1327`/`:1367-1371` 两个裁决分支、`:1145` onSlow sealed 早退 | 全部真 |
| `parallel.go` probeSettlingBody：`done bool`、`settle` 非原子、`remain` 无保护、`Close` 先关后判 | 真 |
| `sources.go` `proxySpeedBatch` 已过滤 kind / 16 MiB / 7 天，`minN` 3（ghcr 2） | 真（无需新增查询，D-4 可行） |
| `watch.go:247` 绝对下限 F 来自 `par.SwitchFloorMiBPerSec`（默认 1），动态门槛 `max(F, P/1.3, C×1.2)` | 真（见 B-P1-2） |
| §11 具名测试数 = 115（无重复；11.1=19 / 11.2=19 / 11.3=29 / 11.4=16 / 11.5=8 / 11.6=12 / 11.9=12） | 真 |
| 基线 benchmark 总数 = 18 = 8（D-6 清单）+ 10（范围外清单，g6_3527 中 8 个） | 真，逐名核对一致 |
| §17 g0「14 份」与 `docs/evidence/3.5.36/g0/` 实际 14 个文件一致 | 真 |
| G0 笔误说明（baseline-tests.txt 记 TMPDIR=/opt/data/cache/scratch 但 run-baseline.sh:7 为 /tmp；声称未跑 test/race 而 baseline-gates.txt RC=0） | 真 |
| 仅 `version.go:13` 一处非测试 Go 代码含 `3.5.35`（.go 全仓 6 处） | 真 |

---

## 二、P0（必须修，冻结阻断）

### B-P0-1 授权边界回退：生产默认开关「禁止改 true」被删除，且文档自相矛盾

- 位置：§10.8（:654）、§16.3（:991）、§20（:1077-1089）；对照 R0.1 §20（:988）
- 问题：
  1. R0.1 §20 把「将 `ZeroStallBlobHandoverEnabled` 生产默认值改为 true」列入**未授权禁止**清单；R0.2 §20 删除该条，且 §10.8 写明「只有 G3/G4/G5/G6 均通过且主控决定后，才可改变代码默认值」。许愿式编程下主控=执行者，这条等于**把原先的外部禁令降级为主控自裁**，而 §20 只覆盖「合并 main / 部署」，无法兜住「分支上把默认值改成 true 并据此报 CANDIDATE_READY」。
  2. §16.3 又断言「A1 生产默认开关保持 false；若上线后发现问题，可不改配置立即保持关闭」——与 §10.8 直接冲突。
  3. §18 交付条件没有任何一条要求候选默认值为 false。
- 影响：`CANDIDATE_READY` 的开关状态不可判定；回滚论证（§16.3 第 2 条）失效。
- 建议修法（择一，并同步 §10.8/§16.3/§18/§20）：
  - (a) 冻结为：**3.5.36 候选交付默认值必须为 false**，写入 §18 第 13 条与 G4 断言（`grep -n 'ZeroStallBlobHandoverEnabled'` + 默认值测试）；任何改为 true 的动作在 §20 恢复为**未授权禁止**；或
  - (b) 保留 §10.8 的主控自裁权，但必须删除 §16.3「保持 false」的断言，并把 §18 改为「交付时记录并声明默认值」，同时在 §19 记录该选择的风险。
  - 推荐 (a)。

---

## 三、P1（必须修，冻结阻断）

### B-P1-1 §11.3 具名测试与 §4.1 / D-8 直接冲突（A1 是否受 maxSent 约束）

- 位置：§11.3（:733 `TestHandoverTriggerRespectsMaxSentAndMinFile`）对照 §4.1（:194）、§10.1 D-8（:544）
- 问题：§4.1 与 D-8 冻结「A1 不受 `switch_max_sent_mib` 约束」，§10.5 第二批（:611-620）也不含 maxSent；但具名测试要求 A1 触发「RespectsMaxSent」。按名实施会把 A1 卡在 150 MiB 绝对上限内，大层在已发较多时永不触发；按契约实施则该测试必红。
- 建议修法：删除该名，拆为 `TestHandoverTriggerIgnoresMaxSent` 与 `TestHandoverTriggerRespectsMinFileAndProgressGate`，并在 §4.1（:192）显式写明「进度闸门保留 `total >= SwitchMinFileMiB`、`sent <= floor(0.8×total)`、`sent > 0`，**去掉** `maxSent` 夹紧（基线 watch.go:141-144）」。

### B-P1-2 绝对速度底线 F 的定义与配置键关系不明（同一门槛两种读法）

- 位置：§5.3（:291、:293）、§9.1（:497）、§4.1（:182、:185）；基线 `watch.go:247`
- 问题：基线 F = `par.SwitchFloorMiBPerSec × 1MiB`（可配，默认 1）。§5.3 把公式写成 `max(absoluteFloorBps, P/1.3, C×1.2)` 且 `absoluteFloorBps = 1<<20` 固定，§9.1 又说「继续使用现有动态门槛 `max(F, P_i/1.3, C*1.2)`；F 不低于 1 MiB/s」。两种读法结果不同：若生产把 `switch_floor_mib_per_sec` 设为 4，读法一（固定 1 MiB/s）比现有换源门槛**更宽松**，与「不降低底线」冲突；读法二（`max(config F, 1MiB/s)`）则与 §5.3 的字面公式不符。§4.1 的 Sticky/degraded 用固定常量、完全忽略 config F，也未声明这是有意为之。
- 建议修法：冻结为 `absoluteFloorBps = max(switch_floor_mib_per_sec × 1MiB, 1 MiB/s)`，公式写作 `max(F, P/1.3, C×1.2)`；并单独一句声明「P0 的 Sticky 必要条件的速度项与 degraded 阈值使用固定常量 1 MiB/s，**不读** `switch_floor_mib_per_sec`（理由：P0 不新增/不依赖配置键）」。§5.3、§9.1、§4.1、§8.4 四处数值必须同一写法。

### B-P1-3 丢失 R0.1 §8.1 的 HTTP 状态分类要求（429 / 401 / 404 / 5xx 无归属）

- 位置：§8.1（:420-434，四分类表）；对照 R0.1 §8.1（:399）
- 问题：R0.1 明确「认证拒绝、限流、404/410 和 5xx 不得混为一种网络失败；429 使用既有 Retry-After / 冷却语义」，R0.2 全篇（含 §7.3、§8.1、§11）已无 `429`/`Retry-After`/`5xx` 字样。§7.3 只要求 206，§8.1 的真实故障行只列「短读、A1 自身超时、连接错误、Range/CL/Encoding 协议错误、digest、重叠」，**非 206 状态码既不在中性放弃、也不在真实故障**，实施者只能自定：把 429 记成真实故障会误罚被限流源并触发熔断，记成中性则丢掉 Retry-After 冷却。
- 建议修法：在 §8.1 增加一行/子规则：401/403 → 既有认证失败分类（真实故障，不重试）；429 → 真实故障 + 既有 Retry-After/冷却语义；404/410 → 真实故障且不计入"目标慢"；5xx/连接错误 → 真实故障；并补具名测试 `TestHandoverProbe429UsesRetryAfterCooldown`、`TestHandoverProbeAuthRejectSettlesFailure`、`TestHandoverProbe5xxSettlesFailure`（同时进 §11.3 与 §13.1 存在性清单）。

### B-P1-4 接管成功后探测预算与并发槽无归还点 → 4 次接管可长期锁死全局探测

- 位置：§8.4（:486）、§5.5 第 7 条（:321）、§8.3（:453）
- 问题：§8.4 冻结「全局探测内存与并发槽只在探测 worker 退出（generation Done）后归还」；§8.3 又说接管后的目标 reader「仍保持同一 generation」并转 ACTIVE；§5.5 第 7 条说同一 worker 继续供数直到下载结束。三者合起来：一次成功接管会在**整个下载期间**（大层可达数分钟）继续占用 8 MiB 预算 + 1 个并发槽。4 次并发接管即占满 `32 MiB / 4 槽`，此后进程内**所有**新探测被拒（§8.4「超过即拒绝探测，不排队」），机制被静默关闭；`targetBuffer`/`overlapRing` 在接管后也不再需要，却仍计费。契约没有定义接管后的释放点。
- 建议修法：在 §8.4 增补释放时点：(1) 接管成功即释放 `overlapRing`；(2) 目标缓冲排空并转入正常流式后释放 `probeBufferBytes`；(3) 并发槽在 probe→ACTIVE 转换时归还（此时已不再是"探测"），内存计费改挂到"活跃目标缓冲"；或明确「槽与 8 MiB 持有到请求结束」并把 `maxConcurrentProbes` 改为按剩余预算动态拒绝、且在 §19 记录该饥饿风险。任一选择都补具名测试 `TestHandoverReleasesProbeSlotAfterActivation`。

### B-P1-5 版本 bump 提交无归属阶段，且不在回滚点清单内

- 位置：§13.2（:861）、§16.3（:990）、§10.7（:640-648）、§10.8（:650-655）、§10.5（:602-620）
- 问题：§13.2 要求「版本 bump 单独一个提交」，但 P0–P4 无任何阶段声明拥有它；§16.3 的回滚点只列「P0 / P1 前置 / P1 引擎 / P2」四个提交，**缺 bump 提交、缺 P3、缺 P4**；同时 §13.1 要求所有门禁在「提交后的干净候选 HEAD」执行，而 bump 若在 G4 期间发生，G4 日志与 HEAD 的绑定立即失效。
- 建议修法：在 §10.7（P3）末尾增加「版本 bump 单独提交（P3 最后一步）」；§16.3 补全 6 个提交的 SHA 位与 `git revert` 命令（P0 / P1-1 / P1-2 / P2 / P3 / bump）；并写明「G4 在该最终 HEAD 上一次性执行，bump 之后不得再有代码提交」。

### B-P1-6 §17 的证据权威机制不存在，且引用未归档的 `run-baseline.sh`

- 位置：§17（:999 权威声明；:1003-1007 g0 清单；:1030）
- 问题：
  1. §17 声明「以 `MANIFEST.txt` + `SHA256SUMS` 为权威」，但 (a) 树形清单（:1001-1028）里没有这两个文件；(b) `docs/evidence/3.5.36/` 当前只有 `g0/`，没有任何 `SHA256SUMS`（仓库其他版本是在 `docs/evidence/3.5.xx/SHA256SUMS` 放，无 `MANIFEST.txt` 惯例）。即"权威"目前无法复核，且没有任何门禁/阶段负责产出它。
  2. §17（:1030）把 `run-baseline.sh` 作为 G0 笔误的裁决依据，但该文件**未提交**到 `docs/evidence/3.5.36/g0/`（仅存在于 scratch；scratch g0 有 16 个文件，仓库 14 个，缺 `run-baseline.sh` 与 `BRIEF.md`）。裁决依据不在被审对象内，证据链断裂。
- 建议修法：在 §17 树中显式列出 `3.5.36/MANIFEST.txt`、`3.5.36/SHA256SUMS`，并把「生成 g0+g1 的 SHA256SUMS 并写入 MANIFEST」列为 G1 冻结动作（§10.3）、「全目录刷新」列为 G6 动作；把 `run-baseline.sh`（含 `BRIEF.md`）补提交进 `g0/` 并把 g0 计数由 14 改为 16（或改写 :1030 为已提交路径）。

### B-P1-7 G6 新增 4 个 benchmark 在候选树，A/A 与「两树 fixture 相同」不可同时成立

- 位置：§15.1（:910）、§15.2（:926）、§15.3 第 3 条（:939）
- 问题：4 个流式 benchmark「P1 落地」→ 只存在于候选树；§15.1 要求「基线与候选各自从干净 worktree 构建测试二进制；benchmark fixture 在两树必须完全相同，`git diff` 检查为 0」；§15.3 A/A 又要求「基线同字节二进制两份副本」。基线树（`89b077a`）不含这 4 个 benchmark，则 A/A 无从覆盖它们，正式对照也无法运行——按字面执行 G6 无法开始。
- 建议修法：冻结具体机制并写进 §15.1/§15.2：例如「G6 冻结时新增独立 fixture 提交 `bench_handover_test.go`（仅 `_test.go`、无生产代码），由 `PLAN-G6-FREEZE.txt` 记录其 SHA；基线 worktree = `89b077a` + 该 fixture 提交，候选 worktree = 候选 HEAD；`git diff -- <fixture 文件清单>` 必须为 0」；并在 §17 `g6/` 增加该 fixture 的副本/哈希。

### B-P1-8 正式对照的数值分配门槛未定义（B/op ≤1%、allocs 相同只写在 A/A）

- 位置：§15.3 第 3 条（:939）、第 6 条（:942）、§15.4（:947、:949）、§10.1 D-5（:541）
- 问题：`B/op 中位差 ≤1%`、`allocs/op 中位相同`、`P50 相对差 ≤5%` 三条数值只出现在 A/A 噪声门；正式对照只写「单侧 Mann–Whitney + Holm」与 §15.4 的「分配门槛通过」，而「分配门槛」无数值。候选 B/op 中位 +1%、allocs/op 中位 +1 时是否 FAIL，**不可判定**——而 §18 第 10 条、§15.4 都以该门槛作交付结论。
- 建议修法：在 §15.3 第 6 条后加一条：「正式对照同样适用冻结数值门槛：ns/op P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同；与单侧检验取或——任一触发即 FAIL」，或明确「数值门槛仅用于 A/A，正式只看单侧检验」，二者必须选一。D-5 同步。

### B-P1-9 G4 多个门禁无命令、无判据数值（不可复现）

- 位置：§13.1（:850-856）、§13.2（:861-866）、§13.3（:870-875）
- 问题：以下条目只有结论式表述，没有可执行命令或判定数值：
  - `-count=20`：无命令（:855 只说「至少覆盖…」）；
  - 具名测试存在性：无命令、无期望数量（§11 实测 115 个名，文档未给数字，核验无法断言"全部存在"）；
  - 旧 `3.5.35` 枚举：无命令、无期望命中集合（:862）；
  - Schema / 迁移 / 配置 / `go.mod` diff 为 0：无命令、无路径（:870-874）；
  - 静态二进制构建与 `--version`：无具体构建命令（:864-865）。
- 建议修法：逐条补命令与期望输出，例如：
  - `go test -count=20 ./internal/gateway/... ./internal/scheduler/... ./internal/cache/... ./internal/store/... ./internal/adapter/... ./internal/safehttp/...`
  - `go test -list '^Test' ./... | grep '^Test' | sort -u > g4/test-names.txt` + 从 §11 抽取 115 名做 `comm -23`，断言 missing=0 且 `wc -l == 115`
  - `grep -rn '3\.5\.35' --include='*.go' --include='*.yaml' --include='*.sh' . | grep -v '^./docs/evidence'`（期望仅剩已声明项）
  - `git diff <base>..HEAD --stat -- internal/dblock internal/config config.example.yaml`（期望空）
  - `git diff <base>..HEAD -- go.mod go.sum`（期望空）
  - `CGO_ENABLED=0 go build -trimpath -ldflags "-X .../internal/version.Commit=$(git rev-parse HEAD)" -o /tmp/ml ./` + `file` / `readelf -d` / `--version`

### B-P1-10 P0 改的是全局排序，但「非 Blob 行为变化」声明漏了 P0

- 位置：§10.0 D-1（:532）、§12 G3-C（:838）；对照 §4.1（:179-188）、§10.4（:571-584）
- 问题：P0 改动对所有 resource kind 生效：(a) Sticky 0.5 奖励改为条件奖励（git/raw/github/docker 全受影响）；(b) 新增 `performance_degraded` 层，用**以 Blob 命名的** 1 MiB/s 常量把源降到 tier=1，且 tier 排在 GroupRank 之前——一个 500 KB/s 的 raw/git 源会被降到任何未知源之后。§10.0 D-1 与 §12 G3-C 的「非 Blob 行为变化」清单只列三项 P1 前置修复，未含 P0。这直接违背「是否影响非 Blob 默认路径并已在 G3/G4 声明」。
- 建议修法：(a) 在 §10.0/§12/§13 把「P0 全局排序变化（Sticky 条件化 + degraded 层，影响全部 kind）」列入必须声明并复核的非 Blob 行为变化；(b) 在 §4.1/§10.4 明确 degraded 层的作用域——是全部 kind（写明理由）还是仅 registry/docker kind（写明实现方式）；(c) G4 增加一条声明性检查（如 `TestP0OrderingChangeAffectsAllKindsDeclared` 或等价文档断言）。

### B-P1-11 回滚验证无门禁、无证据、不在 §18

- 位置：§16.3（:993）、§17（:1016-1019 无 rollback 产物）、§18（:1036-1051 无回滚项）
- 问题：§16.3 写「revert 后重跑 §11.6 与受影响包测试」，但 §17 的 `g4/` 无对应产物、§18 无交付条件、§13 无门禁，属于「写了但没人验」的条款；6 个提交分别 revert 后的行为回归在无人值守模式下无人闭环。
- 建议修法：二选一并写死：(a) 在 §13.1 增「回滚演练：在临时分支对每个提交执行 `git revert --no-edit <sha>`，重跑 §11.6 与受影响包 `go test`，日志 `g4/rollback.log`；任一失败则交付阻断」并进 §18；(b) 明确「回滚验证不在本版范围，理由是各提交均已通过 §11.6 具名回归」，并删除 §16.3 该句以免留下无主待办。

---

## 四、P2（建议修，不单独阻断冻结）

| ID | 位置 | 问题 | 建议 |
|---|---|---|---|
| B-P2-1 | §5.5 第 9 条（:323） | 「是否保留该默认值由 G1 冻结结论执行」为循环引用——本文件即 G1 冻结结论 | 删除该从句，直接把「`crossSource` 不置位」写成冻结结论；变更只走 R0.3 |
| B-P2-2 | §4.1（:192） | A1 进度闸门重述为 `total>=minFile && sent<=0.8×total`，漏了基线 `sent > 0`（watch.go:135） | 写明 `sent > 0` 保留、`maxSent` 夹紧去掉（与 B-P1-1 同改） |
| B-P2-3 | §16.1（:969） | 用 `handoverOffset - probeOffset` 表达探测期上限，但 `handoverOffset` 只在裁决时存在 | 改为 `rec.have - probeOffset`（与 §5.3:297 一致） |
| B-P2-4 | §4.2（:216） | 未写明 A1 触发判定必须位于 `onSlow` 的 `blobLegacySwitchForbidden` 早退（stream.go:1145）之前 | 明确挂点位置，并补 `TestBlobRequestReachesHandoverTriggerWhileLegacySwitchForbidden` |
| B-P2-5 | §10.4 第 1 条（:577） | 「`json` 标签可选」在冻结契约里留了未定项 | 冻结为「不加 json 标签」或「加 `json:"speed_recent_kbps"`」 |
| B-P2-6 | §13.2（:862） | 「按规范更新」——「规范」未定义，无可核对清单 | 定义规则（只改断言、不改历史 evidence）并给期望命中文件清单 |
| B-P2-7 | §14（:891，D-7） | goroutine ±4 / FD ±2 无测量方法（何时采样、何基线、何计数器） | 写明 `runtime.NumGoroutine()` 在 handler 返回前/后 2s 采样、`/proc/self/fd` 计数、写入 `runtime-summary.md` |
| B-P2-8 | §14（:895-900）、§11.8（:800-811） | 机制 PASS 的判定谓词未写成「§11.8 十项全过 + D-7 阈值达标」 | 补一句显式判定谓词 |
| B-P2-9 | §17（:1030） | 只有「清理前归档」，没有清理收尾门禁（临时 fixture/证书/二进制是否清出 worktree、scratch 是否留存） | 在 §18 加清理收尾清单项，并在 `final/` 加 `cleanup.txt` |
| B-P2-10 | §17（:1026-1027）、§18 | `final/candidate-manifest.txt` 必填字段未定义；无镜像身份（本地 `docker build --no-push` 的 image ID）要求 | 明确必填：候选 commit、任务书 SHA、版本常量、二进制 SHA-256、go 版本、`SHA256SUMS` 自身哈希；镜像身份要么要求记录 image ID，要么显式声明「发布授权前不做镜像身份绑定」 |
| B-P2-11 | §17（:1011-1014） | `g2/` 三个产物（implementation-summary/test-manifest.tsv/test-matrix）在 §10.4–10.8 无任何阶段负责产出 | 在 P2 或 P3 末尾加「写 g2 证据」 |
| B-P2-12 | §18 第 1 条（:1038） | 「全部 PASS 或 CONDITIONAL」对 5 项 CONDITIONAL 是恒真式，未要求闭合条件 | 改为「每项 CONDITIONAL 的闭合条件（§10.0 证据列）均已在候选代码与 §11 具名测试中闭合」 |
| B-P2-13 | §15.2（:915-933） | R0.1 §15.2（:811）「若 G0 发现已有等价 benchmark，复用现有名称并在冻结文件中绑定」被删 | 恢复该句，并把 4 个新 benchmark 名与 fixture 文件绑定进 `PLAN-G6-FREEZE.txt` |

---

## 五、逐条审核结论（对应任务 6 项）

**(1) 阶段划分 / 文件所有权 / 提交拆分 / 回滚点**
- 阶段边界清晰，P0→P1→P2→P3→P4 依赖正确；P1 分「第一批前置修复（无条件生效）/第二批引擎（开关控制）」的拆法是本稿最大改进，前置修复归属与顺序明确（§10.5:602-620），且 §3.1 第 9 条、§10.0 D-1、§12 G3-C 三处都声明了非 Blob 影响 → 满足要求。
- 缺口：版本 bump 无归属（B-P1-5）、P3/P4 无提交与回滚点（B-P1-5）、回滚验证无门禁（B-P1-11）、开关引入阶段 P1 第二批与 P4 重复表述（§10.5:609 与 §10.8:652 都写"增加开关"，建议只留 P4，P1 只写"读取开关"）。
- 非 Blob 影响声明漏 P0（B-P1-10）。

**(2) §13 / §14 / §15 门禁**
- §13：gofmt/vet/build/test/race/count=20/具名存在性/版本/静态二进制/Schema diff/无新依赖**逐条都有**，但 5 项缺命令与数值（B-P1-9）；`-count=20` 覆盖包清单含 `internal/safehttp`（存在，已核）。
- §14：真实 socket 约束（非 `httptest.ResponseRecorder`、真实 RST/半关闭覆盖 `abortBlobResponse` 两条路径）与 D-7 三项运行期阈值齐全、数值明确；测量方法与机制 PASS 谓词待补（B-P2-7/8）。
- §15：A/A（双侧 MW + Holm α=0.05 + 5%/1%/相同 + 7 轮 + 重跑一次）、正式（单侧 + Holm）、7 轮奇偶交换、P50/P95 线性插值、范围外 10 项声明——**全部与基线 18 个 benchmark 实测一致**；缺陷是基线跑不了新 benchmark（B-P1-7）与正式分配门槛无数值（B-P1-8）。
- 数值一致性抽查：3.5 MiB / 4 MiB / 512 KiB / 8 MiB / 32 MiB / 4 并发 / 3s / 8s / 1 MiB/s / 16 MiB / 7 天 / 3 条(ghcr 2) / 0.8×total 在 §4、§5、§8、§9、§10、§14 之间**无冲突**（唯一冲突是 B-P1-2 的 F 定义）。

**(3) §17 证据 / §18 交付自洽性**
- 树形清单与 §13/§14/§15 产物基本一一对应（g4 有 named-tests.log、g5 有 runtime-summary.md、g6 有 aa/formal）；g0「14 份」与实际一致。
- 不自洽：权威文件 `MANIFEST.txt`/`SHA256SUMS` 不在树中且未排产（B-P1-6）；`run-baseline.sh` 被引用但未归档（B-P1-6）；`g4/` 缺 schema/迁移/配置/go.mod diff 与 check-version 产物（B-P2-10 合并考虑）；无清理收尾与镜像身份（B-P2-9/10）。
- §18 未含：默认开关状态（B-P0-1）、回滚验证（B-P1-11）、版本/二进制身份字段（B-P2-10）。

**(4) 授权边界**
- §20 的禁止清单与 §10.8/§11.7/§13.2/§14 的口径基本一致，且对「按现有锁定版本下载模块」做了必要的构建豁免（§20:1088），未发现"已授权却写成等授权"的条款（内部动作——本地提交、worktree、门禁、证据、复核安排——都留在内部）。
- 唯一且严重的边界错误是 B-P0-1（默认值 true 的禁令被删除）。

**(5) 语言 / 术语 / 重复冲突**
- 未定义/未锚定术语：`peerMedianBps`、`currentBps`（§5.3:291，基线 watch.go:240-260 有定义但未给锚点）；"规范"（§13.2:862）；"可选"（§10.4:577）；"必要测试"（§10.4:573）。
- 循环表述：§5.5:323（B-P2-1）。
- 硬冲突：§11.3:733 vs §4.1:194（B-P1-1）；§10.8:654 vs §16.3:991（B-P0-1）；§5.3:291 vs §9.1:497（B-P1-2）。
- 重复但不冲突（可保留）：probeTarget 双记账残余在 §3.2:161、§8.2:445、§19:1066 三处；缓冲满非放弃条件在 §5.3:296、§8.1:431、§16.1:969 三处。
- 无法验证的形容词条款：§15.5「显著变慢」由 §15.3 统计定义兜住，可接受；§13.1「静态检查：无未使用调试代码」无判据（可接受为人工审查项，建议注明由 G3 出报告）。

**(6) 对 R0.1 的回归（逐节抽查）**
- §2：R0.1 事实全部保留，新增 G0 行号级证据；分支名 `main` 改为"只绑定 commit"（与 G0 baseline.txt 记录的差异一致）→ 正确修正，无丢失。
- §4：R0.1 的 `recoveryOwned` 运行态谓词被纠正为"快照 + `recoveryHealthy`"并给了不可改写的理由（§4.2:218）→ 正确修正；Sticky 必要条件与排序键从"建议"升级为冻结，无丢失。
- §5：R0.1「Content-Length 若存在…建议要求存在」升级为"必须存在且唯一"→ 增强；R0.1 §5.5 第 5 条"等待旧 reader 完全退出"改为"不在接管路径等待、登记到退出屏障"并给了 `pin.go:239-252` 理由（§5.5:319）→ 有据变更，非丢失；R0.1 的"可安全 ReadAt 也不得未对照就替换 ring"由 §5.4:306 的 g0 §5.5 引用承接 → 保留。
- §6：全部保留；§6.3 短写检查从"必须检查"升级为"无条件生效 + 基线未实现"（§6.3:359）→ 增强。
- §8：**丢失 R0.1 §8.1 的 HTTP 状态分类与 429 Retry-After 要求（B-P1-3）**；其余（三类→四类、exactly-once、每代 child ctx、`DEFERRED_EXPLICIT`）均为增强。
- §9：全部保留（69/54 两条合并为一条，语义未变）。
- §11：R0.1 全部测试名保留，唯一被替换的是 `TestTargetBufferLimitAbandonsWithoutBlockingOldSource` → 因 D-3 改为背压，替换为 `TestHandoverTargetBufferFullBackpressuresWithoutBlockingOldSource` + `TestHandoverTargetBufferCannotHoldLeadAbandons`，属有意变更且理由已记录；测试总数 115、无重名。
- §13：保留并增强（bump 单独提交、check-version 行格式依赖、readelf、具名存在性）。
- §15：保留并给出数值噪声门；**丢失 R0.1 §15.2:811「等价 benchmark 复用」一句（B-P2-13）**。
- §17：由 7 项扩到 14 项 + 新增 g4/named-tests.log、g2/test-manifest.tsv，无丢失；权威文件机制为新引入但未落地（B-P1-6）。
- §18：由 12 条扩写，无丢失；新增的 CONDITIONAL 闭合表述偏弱（B-P2-12）。
- §19：R0.1 的 9 条全部保留，新增 4 条（残余/结构风险/未验证项/源池）→ 增强。

---

## 六、冻结前必须完成的修改清单（最小集）

1. B-P0-1：冻结默认开关状态并恢复 §20 禁令（同步 §10.8 / §16.3 / §18）。
2. B-P1-1：修 §11.3:733 测试名与 §4.1:192 闸门表述。
3. B-P1-2：统一 F 的数值定义（`max(config F, 1 MiB/s)` 或固定 1 MiB/s，二选一并同步 4 处）。
4. B-P1-3：恢复 HTTP 状态分类（429/401/404/5xx）与 Retry-After 规则 + 3 个具名测试。
5. B-P1-4：定义接管后的预算/并发槽归还点。
6. B-P1-5：版本 bump 提交归属 + §16.3 回滚点补全。
7. B-P1-6：§17 权威文件入树并排产 + 归档 `run-baseline.sh`。
8. B-P1-7：冻结 G6 基线/候选共享 benchmark fixture 的机制。
9. B-P1-8：正式对照的数值分配门槛。
10. B-P1-9：§13 补命令与判据（含 115 名断言）。
11. B-P1-10：把 P0 列入非 Blob 行为变化声明并定作用域。
12. B-P1-11：回滚验证二选一（加门禁或删条款）。

P2 可随修订一并处理；若主控只修 P0/P1，请在 `PLAN-FREEZE.txt` 记录对 P2 的处置结论，避免留下无主条款。
