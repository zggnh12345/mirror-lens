# G1 独立审核 R-A（只审不改稿）：draft-A / draft-B 对需求原文与 G0 证据

- 审核对象：`draft-A.md`（SHA-256 `c8bc1e1a836d8ef9497e41e1e942217d4107c48e8fea0aa21db27072aea66bd5`，535 行）、`draft-B.md`（SHA-256 `a6f4cd45bbb9398c99216fbb413f0b95a1cca1d88032a547ff73f1777474c2f0`，537 行）
- 依据：需求原文 `docs/3.5.37-parallel-handover-remediation-plan.md:1-283`（SHA-256 `9ca9f5fd…f70f`，283 行，已回源核对）；G0 四报告 `g0-evidence/A-single-stream-handover.md`（603 行）、`B-parallel-engine.md`（452 行）、`C-recovery-persist.md`（237 行）、`D-disk-budget-tests.md`（202 行）；代码基线 `7fe8d62`（`git rev-parse HEAD` 与 HEAD.txt 一致，工作树干净）。抽查行号均以 `git show`/源码直读回源（见 §5）。
- 审核纪律：只审不改，未修改仓库与两份草案。

## 结论：CHANGES_REQUIRED

存在 4 项 P0（冻结阻断）不允许进入 G1 冻结；另有 P1/P2 须在合并稿中逐项关闭或登记。两稿核心语义（DiskUsage 前置、预算双约束、三前沿/三游标/缓冲区所有权/终止态/短写四路径）覆盖完整，不存在整体性遗漏；阻断点集中在「可机械判定」与「阶段顺序/所有权自洽」。

---

## P0（冻结阻断，任一未关不得冻结）

### R-A-P0-1 草案 A：P1 子门要求与文件所有权自相矛盾，P1 无法通过（A 特有）

- 证据：`draft-A.md:163` P1「禁止改 `internal/cache/`」；`draft-A.md:164` P1 子门 PASS 却要求「`DiskUsage()` 完整性修复（§4.1）与 T24 通过」；而 `DiskUsage` 定义在 `internal/cache/gc.go:17-33`（G0-D §1.1，`g0-evidence/D-disk-budget-tests.md:15-18`），修复必须改该文件。`draft-A.md:178` 又把 `internal/cache/gc.go`（仅 §4.1 修复）列入 P2-B 所有权——同一修复被 P1 子门要求、被 P1 所有权禁止、又被推迟到 P2-B，三处互斥。
- 影响：按 A 执行，P1 子门永远无法满足（需求原文 `docs/…plan.md:139`「P1 阶段须先修复 `DiskUsage()`…修复前本节预算公式不成立」、`:246` T24），或实施者被迫违约改 cache 包。草案 B 无此问题（`draft-B.md:223` P1 主改含 `internal/cache/gc.go`）。
- 处置：合并稿须二选一并全稿统一——或把 `gc.go` 修复+T24 前移至 P1 所有权（推荐，与需求一致），或把 T24 移出 P1 子门并在替代门禁显式声明「预算公式在 P2-B 前不成立」；禁止现状三处并存。

### R-A-P0-2 两稿：G4 具名测试存在性命令恒空匹配、假 PASS（A/B 共通，机械判定失效）

- 证据：`draft-A.md:209`（G4-07）与 `draft-B.md:261`（G4 第 7 条）均用模板命令 `grep -oE '^- \`Test[A-Za-z0-9_]+\`' <taskbook> | sed … > named-expected.txt` 再 `comm -23`。模板原文（`docs/3.5.36-unattended-delivery-R0.8.md:600-604,903`）的具名测试以行首 `- \`Test…\`` 项目符号列出，故该 grep 有效；但 A、B 两稿的具名测试全部在表格中以 `| T01 | \`Test…\` |` 形式列出（`draft-A.md:236-261`、`draft-B.md:280-305`）。实测两稿该 grep 命中均为 **0**（`grep -c "^- \`Test"` = 0/0），`named-expected.txt` 恒空，`comm -23` 恒空 → 门禁恒 PASS，24 项测试缺失一个也测不出。
- 影响：G4/G1 声称的「具名测试计数匹配」是空转判据，违背「每门机械判定」要求（需求 `:207,256-259` 要求 T01–T24 全须 PASS 才准交付）。
- 处置：合并稿须同步修改提取命令以匹配最终表格格式（如 `grep -oE '^\| T[0-9]+ \| \`Test[A-Za-z0-9_]+\`'` 并断言行数 == 冻结计数），且先在草稿上实跑验证命中数非零再冻结；或改回行首项目符号清单。改命令或改清单格式二者必居其一，不可只改其一。

### R-A-P0-3 两稿：gateway `-count=20 -timeout 60m` 按基线实测不可行（A/B 共通）

- 证据：`draft-A.md:208,220,507` 与 `draft-B.md:260,505` 冻结 `-count=20 -timeout 60m ./internal/gateway`，并要求「先测单轮、`60m ≥ 20×单轮 + 余量`」。但基线 G0 实测单轮 gateway 耗时 240.222s（`g0-evidence/test-default.txt:20` 同文件 `ok …internal/gateway 240.222s`），20× = 4804s ≈ 80.1min > 60min，判据自身不满足即应 FAIL；历史冻结口径为 `-timeout 90m`（`docs/3.5.27-acceptance.md:40`「2279.872s（`-timeout 90m`）」、模板 `docs/3.5.36-unattended-delivery-R0.8.md:902` 同为 90m）。
- 影响：照此冻结，正式 G4 要么误判超时 FAIL、要么实施者被迫私自放宽超时（门禁被绕过）；且 A/B 的范围还不一致（A 为 `./internal/gateway`，B 为 `./internal/gateway/...`，模板为多包集合），合并稿须统一。
- 处置：超时按「≥20×实测单轮 + 余量」回填实数（预计 ≥90m），并统一包范围；冻结记录写明单轮实测值出处。不得保留 60m 与自设不等式并存。

### R-A-P0-4 草案 A：P3 删除谓词依赖 G7 结论，阶段循环依赖（A 特有）

- 证据：`draft-A.md:186`「删除提交须单独可回滚，并附 G7 stagin[g] 实测结论」；但 A 自身阶段序为 G2(P1–P4 实现，含 P3) → G4 → G5 → G6 → G7（`draft-A.md:108-114,182-188`），P3 是 G7 的前置（G7 验收对象即删谓词后的目标实现，需求 `:263-267`），P3 不可能引用尚未执行的 G7 结论。需求仅要求「新控制器完整接管后才删」（`:202-203`，无 G7 前置）。
- 影响：P3 子门不可达，或被迫先删谓词跑 G7 再回头补 P3 提交（顺序倒置、HEAD 绑定失效）。
- 处置：删去该前置条件，改为「附 P3 子门证据（T01–T22 + G6 等价性）」；G7 结论只作为 G7/G8 门禁输入，不回写 P3。

---

## P1（冻结前须关闭：虚增、命名冲突或基线场景缺失）

### R-A-P1-1 草案 A 虚增 G6「ordinary / special 两道独立正式门」，无源不可执行

- 证据：`draft-A.md:304,524` 引入 ordinary/special 双门；需求原文（`:260-267`）、G0-D §5（`D-disk-budget-tests.md:161-164`，仅「正式对照集 9 项 + 诊断集 3 项」）、模板 `docs/3.5.36-unattended-delivery-R0.8.md:986-1020`（A/A、正式对照、诊断预算）均无 ordinary/special 之分（全仓 grep 该词仅命中 A 稿两处）。该门无轮次/样本/判据定义，无法机械判定。
- 处置：删除或补齐定义（轮次、样本量、PASS 谓词）并标注来源；无来源则不得作为正式门。

### R-A-P1-2 `acceptedFrontier` 双定义冲突（B 升格为权威前沿 vs A 仅作别名）

- 证据：需求正文 §3.1（`:45-70`）只定义 `dataFrontier/hashFrontier/recoveryFrontier/durableFrontier/deliveredFrontier`，`acceptedFrontier` 仅见于修订史（`:3` R2.2 条）；T01 表格（`:223`）用 `delivered ≤ accepted` 简写。`draft-B.md:88,150-159,225,501` 将其命名为与 `dataFrontier` 并列的「权威已接受进度」并写入 T01 断言 `deliveredFrontier ≤ acceptedFrontier`；`draft-A.md:269,514` 则声明其仅为 `dataFrontier` 别名。注意该断言只在 Recovery 路径成立，普通路径 `delivered` 可大于 `data`（需求 `:53-54,59`），若按 B 的普适表述写测试将误杀普通路径。
- 处置：合并稿统一为一种表述（建议采用 A 的别名制并注明「仅 Recovery 路径下 `delivered ≤ accepted==recovery`，普通路径无此序」），禁止双概念并存。

### R-A-P1-3 两稿均未显式覆盖需求基础场景「HTTP/2 客户端行为不变」

- 证据：需求 `:214-215` 基础场景明确含 HTTP/2 客户端（行为与现行一致、无死锁/泄漏）。A 仅在 `draft-A.md:228` 写 hijack/`ErrAbortHandler` 两路径，无 HTTP/2 字样与对应断言；B 全文无 HTTP/2/hijack 断流构造（`grep` 0 命中）。T01–T24 表本身不含 HTTP/2 编号（需求 `:221-246`），故属「基础场景」而非 T 项遗漏，但 G5 入口（需求 `:256-259`）要求全量门禁+该场景，两稿 G5 清单均未落点。
- 处置：合并稿在基础场景/G5 中补一行可机械判定的 HTTP/2 用例（经真实 TCP 的 h2 客户端、断言字节连续/SHA/无泄漏），或显式登记为既有测试回读项并给出测试名:行号。

### R-A-P1-4 草案 B：P1 纳入「预算账本骨架」与 P1「只抽逻辑、不改行为」冲突且与 P2-B 重复所有权

- 证据：`draft-B.md:223` P1 新增 `budget.go`（预留账本骨架），`draft-B.md:225` P2-B 再次以新增 `budget.go` 为主改；需求 P1 定义为「只抽逻辑、不改行为」（`:183-192`），账本骨架属新行为，应归 P2-B（需求 `:197-198`）。A 无此问题（账本归 P2-B，`draft-A.md:178`）。
- 处置：P1 只保留控制器抽取 + DiskUsage 前置（B 已含），账本骨架移至 P2-B，消除同一文件双阶段「新增」。

### R-A-P1-5 G0 race 证据不完整，两稿 G0 门禁只查「存在/非空」放行残缺日志

- 证据：`g0-evidence/race.txt` 仅 11 行、8 个 `ok` 包、无 RC 行、无 gateway 包结果（对比 `test-default.txt` 47 行、36 个 `ok` + `RC=0` 完整收尾）；`draft-A.md:106` 与 `draft-B.md:237` 的 G0 PASS 判据仅为「文件存在、非空、含文件:行号、SHA 匹配」，不查日志完整性。B 稿 `draft-B.md:73` 直接裁定 G0=PASS。
- 影响：race 未完整跑完（或日志截断）无人察觉；后续 G4 race 门禁（两稿均要求）会独立重跑，故不阻断交付本身，但 G0「已完成」结论证据链不完整。
- 处置：合并稿补记 race.txt 为截断/不完整证据（不冒充全量 race PASS），G0 门禁增加「日志含 RC 行且包数与 test-default 一致」或显式豁免并登记。

---

## P2（登记即可，不阻断语义正确性）

- **R-A-P2-1 A 的 G4 静态二进制命令遗漏 `BuildDate` 注入**：`draft-A.md:211` ldflags 只注 `Commit`；模板（`docs/3.5.36-unattended-delivery-R0.8.md:914`）与 `internal/version/version.go:15-28` 的规范形式为 `Commit`+`BuildDate` 双注，B 稿（`draft-B.md:265`）正确。按 A 执行 `--version` 将显示 `built=unknown`，与 `candidate-manifest` 登记口径不一致（非功能错误）。建议合并采 B 写法。
- **R-A-P2-2 B 的开关默认 true 检测过窄**：`draft-B.md:262` 仅匹配单行 `ZeroStallBlobHandoverEnabled[:=]true` 字面量，会漏检 YAML 层 `seamless_switch: true`（`config.example.yaml:189` 键）与结构体字面量写法（`main.go:448`）。bool 零值默认 false 使实际风险低，但判据强度弱于 A 的 diff 范围门（`draft-A.md:212`）。建议合并稿叠加 A 的 diff 门。
- **R-A-P2-3 行号小漂移（语义无误）**：A 的 `draft-A.md:256` 将 `savePartialOrDrop` 记为 `stream.go:1740-1753`（函数实际定义 `:1747`，`:1740-1746` 为注释块）；B 的 `draft-B.md:86,197` 引 `gc.go:66-71`（实际 `:66-72`，尾括号在 72）与 `cache/recovery.go:978-979`。均属±1 行/注释区引用，不影响回源（见 §5 抽查结论），合并时顺手对齐即可。
- **R-A-P2-4 T02 与 T12/T13 断言重复（两稿共有）**：需求 T02（`:224`）本就是 T12/T13 的母题重述，A/B 均另设 T02 具名测试复述两分支（`draft-A.md:239`、`draft-B.md:283`，B 注明「拆两子测试」）。24 项行数与需求一一对应、无遗漏，但 T02 与 T12/T13 断言重叠，计数时须声明「T02 为母题、T12/T13 为子断言，不重复计为独立覆盖」。不构成虚增缺陷，登记口径即可。

---

## 逐项专项结论（按委托清单）

### 1. 门槛可否机械判定：大体可判，P0-2/P0-3 两处失效

- 除上述 P0-2（具名测试 grep 恒空）、P0-3（60m 超时与自设不等式矛盾）外，两稿其余门槛均给出可机械执行的数值/谓词：G6 数值门槛 `ns/op P50 ≤5%、B/op ≤1%、allocs 相同` + Mann–Whitney/Holm α=0.05（`draft-A.md:302,310`、`draft-B.md:329-333`，与需求 `:262` 及模板 `:1020` 一致）；G7 N=3「中位改善 ≥10% 且无单轮劣化 >5%」（两稿 §9 一致）；资源阈值「goroutine ±4 / FD ±2 / RSS ≤64MiB、独立子进程 VmHWM」（`draft-A.md:229,338`、`draft-B.md:372`）。未见「须验证」式空泛表述作为唯一判据。
- 阶段连续性：两稿均声明「阶段 PASS 不自动授权下一阶段、连续授权仅限 G0–G8 内部」（`draft-A.md:116`、`draft-B.md:396`），与已拍板「逐阶段门禁」一致。

### 2. T01–T24 与需求语义对应：无遗漏、无实质虚增，两处命名问题见 P1-2/P2-4

- 两稿各 24 行，与需求表格逐行对应（需求 `:223-246`）：T01 短写双前沿、T02/T12/T13 摘要接管二分、T03 迟到写入、T04 单一接管、T05 幂等、T06 Owner 判慢、T07 DRAIN 线性化、T08 整份 SHA、T09/T10 准入 TOCTOU、T11 策略 B、T14 Discarded 不回退、T15 双 Worker 同段、T16 孤儿回收、T17 晋升样本重建、T18 流式交付、T19 三步半失败+四路径、T20 QUARANTINED、T21 终止/清理拆分、T22 双窗口+缓冲所有权、T23 双重额度+保守重叠、T24 DiskUsage 完整性——均在两稿 §7 清单中（A `draft-A.md:238-261`、B `draft-B.md:282-305`），断言方向与需求「必须证明」列一致，未发现把「不交付」类笼统表述冒充判据的情况（两稿均保留 T02 的禁止笼统表述）。
- 唯一超出 T 表的虚增：A 的 ordinary/special（P1-1）；唯一概念虚增：B 的 acceptedFrontier 升格（P1-2）。基础场景层缺口：HTTP/2（P1-3）。

### 3. G4 命令与基线工具链一致性：方向正确，三处数值/形式缺陷见 P0-2、P0-3、P2-1

- 正确项：gofmt 同目录二进制（A `draft-A.md:203` 用 `$(dirname $(command -v go))/gofmt`，B `draft-B.md:255` 用 `$(go env GOROOT)/bin/gofmt`，均合规；本机无 go 工具链实测 `command not found`，系审核环境无 Go 而非草稿错误，基线工具链以 `go.mod:3` = `go 1.27.3` 与 G0 日志 `gofmt.txt/vet.txt/build.txt` RC=0 为准）；`TMPDIR=/tmp`、`test -count=1`、`test -race -count=1` 均与 G0 实测命令一致（`test-default.txt`、`race.txt` 头行）。
- 缺陷见 P0-2/P0-3/P2-1；另 A 的 G4-04/G4-05 未带 `-timeout`（默认 10m 对全量多包有截断风险，模板亦未显式要求，记为合并时顺手事项，不单独列级）。

### 4. DiskUsage / 预算 / 状态机 / 三游标 / 终止态 / 短写四路径：语义完整

- DiskUsage 前置独立性：两稿均置于 P1 前置、修复前预算公式不成立、T24 双注入（A `draft-A.md:122-128,261`、B `draft-B.md:182,305`），与需求 `:139,246` 一致；仅 A 的所有权矛盾（P0-1）需修。
- 预算：公式 `perRequestTempMax=min(总长,max(workers×chunk,2×chunk))`、`globalTempMax=min(quotaHeadroom,diskHeadroom)`、双账本原子预留、双重额度、块级转换「账本内互斥 vs 统计保守重叠」、FSFree 失败 fail-closed 不复用 `lowDisk()` 宽松分支、QUARANTINED 占用计入——A `draft-A.md:130-149`、B `draft-B.md:184-202` 与需求 `:134-142` 逐项对应；chunk 默认值两稿均正确采用代码默认 4（`config.go:442` 实测 `ChunkMB: 4`）并登记了计划括注 8 的偏差（A `draft-A.md:45,149`、B `draft-B.md:69,187`；需求 `:135` 括注与代码不一致，G0-B §5.1 已证）。
- 状态机：六态 + 线性化点、写入准入 `beginWrite/endWrite` TOCTOU、段状态机含 Failed/Discarded 旁路、Complete≠密码学通过——两稿 §3/§5 均完整（A `draft-A.md:175-188`、B `draft-B.md:100-179,221-227`）。
- 三游标：段内偏移、单一协调者、事件线性化、预取/Owner直供/晋升过渡三分段关系、缓冲区五态单步转换、beginWrite 在 RESERVED 后——A `draft-A.md:263-280`、B `draft-B.md:134-159` 与需求 `:82-92` 一致（命名冲突除外，P1-2）。
- 终止态：终止响应与清理拆分五步、Drain 超时进 QUARANTINED 不进 RETIRED——两稿一致（A `draft-A.md:280`、B `draft-B.md:118-128`，对应需求 `:105-112`）。
- 短写四路径：①普通对账 ②Recovery 会话收尾 ③超长/摘要错误丢弃 ④断连屏障后收尾，逐路径验结果不只验函数调用——A `draft-A.md:256,278`、B `draft-B.md:204-213` 与需求 `:60-65,241` 一致；行号细节见 P2-3。

### 5. 行号回源：总体可靠，抽查全部命中

- 已直读源码回源的主要锚点（基线 `7fe8d62`）：`stream.go:1122-1131,1313-1378,1151-1167,1168-1185,1747,1769,1789-1793`、`parallel.go:56-69,398-425,1130-1131,483-511`、`handover.go:339-361,550,40`、`blob_recovery.go:53-106,604,660-678,700`、`cache/recovery.go:978-979,1088,1166-1216,1229-1238`、`cache/gc.go:17-33,66`、`diskguard.go:9-36`、`config.go:210-212,441-445,729-733`、`version.go:13`——与两稿引用及 G0 证据（A §1–§9、B §1–§6、C §1–§8、D §1–§5）一致。
- 三处行号漂移登记正确：`saveProgress` 602→604、`SaveProgress` 1085→1088、`keepPartial` 1788-1792→1789-1793（A `draft-A.md:44,472`、B `draft-B.md:70,484`；源码实测 `:604,:1088,:1789-1793` 核心、函数定义 `:1769`；G0-C §8 `C-recovery-persist.md:221` 同口径）。
- 关键文件 blob SHA（A §0.2 共 8 个）：抽查 `git hash-object` 与 A 稿逐字一致（`version.go f0b91ed3…`、`stream.go 3f6e788c…`、`parallel.go a8d43015…`、`handover.go 5aa5a866…`、`blob_recovery.go 20810238…`、`diskguard.go ec2a32b6…`、`gc.go 1c7f1153…`、`recovery.go cc8fb7b3…`），且在基线树上复算一致。G6 fixture SHA `6fd7b8d6…ffff` 实测一致（`stream_g6_bench_test.go`）。B 稿 checkpoint 顺序补充「Close/重开 stat 一致」（`draft-B.md:86`）较计划简写（需求 `:49`）更贴近源码 `cache/recovery.go:978-979,1166-1216`，属正确细化而非漂移。
- 既有测试回源：A 引 `TestWriteChunkShortWritePreventsHandover@handover_named2_test.go:26` 实测命中（`:26`）；B 引 `TestMainWiresSeamlessSwitch/TestSeamlessSwitchConfigLoad` 实测存在（`main_wiring_r4_test.go:124`、`config_test.go:59`）。

### 6. 授权边界：无越界

- 两稿均把 push/tag/Release/镜像发布/合并 main/生产部署/生产 DB 与凭据列为外部授权、需单独口令，终点为本地候选（`draft-A.md:7,423-437,443-458`、`draft-B.md:7,394-411,454-470`），与已拍板一致。G7 真实上游只读 GET/HEAD 与公开 Blob 冷流、生产 DB 一致性快照到 scratch、脱敏扫描——均限定在隔离 staging 内（A `draft-A.md:319-347`、B `draft-B.md:352-380`），不构成越界；两稿亦均声明生产默认仍 false、不得以 G7 结果冒充生产验证。未发现允许修改 `.github/workflows/*`、改生产默认值或默认 true 的条款（B 的检测过窄问题见 P2-2，非授权扩张）。

---

## 给合并稿的最小关闭清单（按序）

1. 修 P0-1（A 所有权）、P0-4（A 阶段循环）——涉 A 稿合并取舍，建议以 B 的 P1 所有权与阶段序为准、嫁接 A 的细节粒度。
2. 修 P0-2（具名测试提取命令与清单格式同步，实跑命中数==冻结计数）、P0-3（超时回填 ≥90m 并统一包范围）。
3. 关闭 P1-1~P1-5（删/定义 ordinary-special、统一 acceptedFrontier、补 HTTP/2 落点、移 budget 骨架、登记 race 截断）。
4. P2 四项顺手对齐并在文末自检清单的新增行中回指本报告编号。

> 本报告为 R-A 独立审核结论：**CHANGES_REQUIRED**。P0 全部关闭并经新一轮独立复核确认后，方可进入 G1 冻结。
