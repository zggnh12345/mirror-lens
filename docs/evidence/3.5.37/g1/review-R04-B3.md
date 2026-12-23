# R0.4 只读复核（B3 线：反例/回归面终稿，复核 B/B2 六条必改）

- 对象：`docs/3.5.37-unattended-delivery-taskbook-R0.4.md`，SHA-256 `53d21f788765599359112ef51483a08076c4ae2f99a17f235aae94165c72a9c2`（实测一致；B 稿 `706f8690…`、B2 稿 `9b2d7c22…` 已取代）
- 基线/候选：`fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f` / `6c5a497`；仓库 HEAD `ec11623`（只读，未改仓库、未 commit；`git status` 仅未跟踪的 R0.4 任务书与 g4/g5/g6 证据，与复核前一致）
- 前线：`review-R04-B.md`（CHANGES_REQUIRED，必改 6 项）、`review-R04-B2.md`（CHANGES_REQUIRED，必改 4 项）
- 归档：`docs/evidence/3.5.37/g6/amplified-confirm/`（10 文件，`sha256sum -c SHA256SUMS.txt` 在其目录内 9/9 OK）
- 复算：type-7 中位（`statistics.median` 同值）、doubled-midranks 精确 MW 枚举/DP（≤24 合并样本）、25v25 正态近似+连续性校正（与冻结 `analyze_g6.py` 同口径）；全部由 `final/`、`final-rerun/`、`amplified-confirm/` 原始 jsonl 独立复算，不引用 summary 自述作结论依据
- **结论：PASS**

## ① 差异定界：PASS（仅文首/§8.2/文末）

R0.3（636 行，SHA `f986db51…e66d`、blob `83a86265…9986` 实测一致）→ R0.4（642 行）逐行 SequenceMatcher：

| 段 | 范围 | 判定 |
|---|---|---|
| R3:1→R4:1、R3:3-4→R4:3-4（状态行+修订依据） | 文首替换 | 允许范围 |
| R3:5-386 == R4:5-386 逐字节（382 行） | T01–T24（R4:318-341）、G4（R4:287-301）、G5（R4:310-365）、§8.2 R0.3 前四项（R4:381-385）未动 | PASS |
| R3:387 → R4:387-391 | §8.2 新增分档放大复测条款（387 三档计数域、388 正式档、389 TTFB 档、390 复测口径+判定+时序追认+归档、391 尾判定行同步限定） | §8.2 增补，允许范围 |
| R3:388-636 == R4:392-640 逐字节（249 行） | §8.3/§8.4、G7（R4:416-434）、G8（R4:438-450）、§12（R4:477-487）未动 | PASS |
| R4:641-642 | 文末新增 R0.4 完结行 | 允许范围 |

## ② 原始样本复算：与 R0.4 修订依据逐字对齐 PASS

### 2.1 正式对照 Anon（`BenchmarkRegistryAnonymousCacheHit`）

| 量 | R0.4 自述（R4:4） | 复算（原始样本） |
|---|---|---|
| rerun ns/op P50 相对差 | +8.921% | **+8.921324%**（156191/143398，7v7）✓ `final-rerun/formal/…jsonl` |
| rerun 单侧 MW | Holm p=0.5114 不显著 | raw=0.018939，Holm27=0.511364 ✓ 与 R4:388(3) 声明的 Holm27 族一致；`final-rerun/summary.json` formal anon 行 `p_holm_all27=0.5113636` 复算一致 |
| B/op / allocs | +0.0000%、195/195 | 0.000000%、195 全同（7/7，B/op 47365 全同）✓ |
| A/A（rerun） | −0.055% PASS | a P50 144539 vs b 144619 = **−0.055318%**，双侧 p=0.804779、Holm(AA9)=1.0 ✓ R4:377 定义 |
| 首轮（final） | 隐含未越线 | **−1.296688%**（143257/145139），满足 R4:388(4) 前半 ✓ |

同一轮仅 Anon 一项越线（复算 `final-rerun/formal/samples.jsonl` 9 项相对差：其余 8 项 −0.203%～+0.695%，均未越 5%；B/op 均 ≤0.0058%、allocs 中位全同）；`summary.json` formal fails 仅 Anon 一条，与复算一致。

### 2.2 TTFB 主判定（客户端，§8.3）

| 量 | R0.4 自述（R4:4/R4:389(3)） | 复算（`ttfb/samples.jsonl`） |
|---|---|---|
| rerun 相对差 | +5.319% | **+5.319449%**（1.2790115/1.2144115 ms，4×4）✓ |
| 上一轮（final） | +0.716% | **+0.715877%**（1.2242035/1.215502）✓ 未越线，满足 R4:389(4) |
| 两轮合并 8×8 P50 | +1.933% | **+1.933234%**（1.2390005/1.215502）✓ |
| 两轮合并单侧 MW | **p=0.1641**（精确，禁正态近似） | **精确单侧 MW=0.164103**（U=42, μ=32；C(16,8) 枚举）✓ B 线近似冒充已改。注：正态近似+校正值 0.159213 与旧稿 0.1592 吻合，证旧数确为近似；结论方向不变已改列精确口径 |
| ttfb-param | 单列不作判定（+17.303%） | **+17.3034%** 如实单列 ✓ B 线必改 6 已改 |

Tukey 背景复算不变：final AddHost 合并 14 样本 Q1=910735.25、Q3=999935.75、IQR=89200.5、fence=1133736.5；候选 >fence 者仅 1641624（1 例），剔除后 clean P50 949199/912002 = **+4.078609% ≤5%** → R0.3(4) 谓词成立。

### 2.3 放大复测原始样本（amplified-confirm 全部样本）

| 项 | P50 相对差（复算） | MW（复算） | 条款判定（R4:390） |
|---|---|---|---|
| `anon-confirm.jsonl` 25×25（round 1-25 齐全，奇偶交错见 `run_confirm.py:31-32`） | 152141/154256 = **−1.371097%** | 正态近似（连续性校正+并列修正，U=309, μ=312.5）p=0.530931，Holm3=1.0 | ≤5% 且不显著；B/op 47365 全同、allocs 195 全同 → 该项 PASS ✓ |
| `ttfb-confirm.jsonl` 12×12（pair 1-12 齐全） | 1.2083275/1.234139 = **−2.091458%** | 精确单侧 greater p=0.578582（U=69, μ=72；C(24,12) 枚举） | ≤5% 且不显著；`first_chunk_bytes<body_bytes` 全 24 例（T18 流式 OK）、24 例 `cache_header=BYPASS`、`sha256` 全同 `6eb55bb2…`、status 200 → 该项 PASS ✓ |

与 `amplified-confirm/summary.json`（anon rel −1.3710973965、ttfb rel −2.0914580935）一致；三文件 SHA 与 stage 原件逐份一致（anon `01a342ff…`、ttfb `9bd93c66…`、summary `fe3f162e…`、run_confirm `babc989b…`，复算重哈希一致）。

TTFB 自配对（R4:389(2) 前置）：`ttfb-self-aa.jsonl` 24 例（pair 1-12 × slot 0/1，group A/B 字段齐全）；组A 中位 1.214824、组B 中位 1.2314675，相对差 **+1.370034% ≤5%**；双侧精确 MW p=0.291343（脚本 DP 子集计数 doubled midranks 复算一致，greater p=0.145671）；与 `ttfb-self-aa-summary.json` 一致。`sha256sum -c` 在归档目录内 9/9 OK（含 README）。

### 2.4 R4:4 依赖叙述：实质与逐字均成立

- `registry.go`/`gateway.go`/`registryadapter`/`store`/`unified`/`cache/cache.go`/`quota.go`/`registryrace.go`/`metrics.go` 生产 diff 均为 0 行（`git diff --numstat fb25614..6c5a497` 空）✓。`cache.TotalSize` 在 `cache.go`，diff 0 行 ✓。
- `internal/cache/gc.go DiskUsage` 改动（9 行错误传播语义）确在两树间存在；全仓生产调用点复核（`git grep DiskUsage 6c5a497`）：`api/accel.go:151,273`、`api/metrics_api.go:21`、`janitor/janitor.go:179`、`gateway/parallel.go:134,461`（`gatewayBudgetStatsFn(g.cache.DiskUsage, …)` 并行预算统计）。Anon 缓存命中链（`serveManifest→CacheGet→freshFor→writeManifest→cache.Open`，`registry.go:133/259`、`gateway.go:649`、`store/accel.go:328 CacheGet`）不调用之 ✓；`quota.go:30,54` 用 `cache.TotalSize` 非 `DiskUsage`，R4:4 列举已订正为不含 quota ✓。
- `go list -deps ./internal/gateway` 两树包集合一致（27 包），R4:4 已改述为「包集合一致」✓。
- `stream.go:192 checkTarget` 函数体两树逐字相同（正则全函数比对一致；该文件整体 diff 240+/202−，函数体不在 diff hunk 内），且 README 链清单已列明其处置；`registry.go:139`（serveManifest 每请求调用）回源一致 ✓。
- benchmark 文件与 fixture 本身一致：`privateauth_test.go` 两树 git blob 同为 `e33ea0d5…`、`stream_g6_bench_test.go` 同为 `17dd1267…` ✓。

## ③ 反例检验（对终稿条款原文逐条）

| 反例 | 条款锚点 | 判定 |
|---|---|---|
| CE1 链外改动 | R4:388(1) 链文件清单+调用点清单附归档 | **闭合 ✓**：清单已归档于 `amplified-confirm/README.md:23-37`——逐文件 diff 表含 `registry.go`/`gateway.go:649 freshFor`/`quota.go`/`cache.go`/`registryadapter`/`store`/`unified`（均 0 行，复算证实），链上 `stream.go:192 checkTarget` 已列明处置（函数体逐字未变，复核一致），`gc.go DiskUsage` 调用点四处生产清单逐字可核（见 §2.4）且与命中链无交集。清单外变更（gateway 其余文件、cache/gc.go）已证明不在该项调用链上。拒绝权不依赖不存在的文件 |
| CE2 A/A 超带 | R4:388(2) 正式档引 R4:377；R4:389(2) TTFB 自配对 | **闭合 ✓**：正式档可诉诸 R4:377 定义，超带即 INCONCLUSIVE 被拒。TTFB 档以同二进制 12 对自配对代替且已归档实测（rel +1.370034%、双侧 p=0.291343，见 §2.3）；脚本 `run_ttfb_selfaa.py:2-11` 头部开跑前预声明分组（A=执行序第 1 样本、B=第 2 样本）、中位相对差计算式、双侧 MW 方向与精确枚举口径，执行序 slot 0→1 由脚本 `:34` 固定，样本字段 `pair/slot/group/ts` 齐全可回归核。分组无事后择利空间 |
| CE3 双轮均越线 | R4:388(4)、389(4)「双轮均越线不适用，不设池化放行」 | **闭合 ✓**：B 线构造的 OR 后门已删，两档均明示双轮越线不适用。本案两项前轮均未越线（Anon 首轮 −1.297%、TTFB 首轮 +0.716%） |
| CE4 B/op 或 allocs 越线 | R4:388(3)「仅 ns 数值门槛一项触发」+R4:390 判定句 | **闭合 ✓**：正式档 ns 越线而 B/op（>1%）或 allocs（中位不同）同时越线时前置不成立，资格被拒；复测判定亦重申 B/op≤1%、allocs 中位相同。本案 Anon 两轮 B/op 相对差 0.000000%、allocs 195/195，复测 25×25 同。TTFB 档按设计无此三指标，分档明示，不冒充 |
| CE5 MW 显著、数值未越线 | R4:388(3)「仅 MW 显著者资格被拒」；TTFB 由 R4:389(3) 合并 MW + R4:390 复测 MW | **闭合 ✓**：正式档数值+检验取或触发中仅 ns 数值一项触发方有资格，双触发或仅显著均被拒；TTFB 档合并 8×8 精确单侧 MW（p=0.1641）与复测 12×12 精确单侧 MW（p=0.578582）双门补齐，B 线 TTFB 漏洞已堵 |
| CE6 同档多项越线 | R4:387「计数域分档：正式档以 9 项计至多一项，TTFB 档单独计至多一项，两档可同轮各适用一次、互不累计；同档多项越线不适用，逐项套用禁止」 | **闭合 ✓**（B2 必改 1 已改）：计数域已定义为分档计数，与动机案例（rerun 同轮 Anon 正式档越线 + TTFB 档越线）一致——正式档至多一项（Anon）、TTFB 档至多一项（客户端主判定），各自独立适用一次，非跨档逐项套用。自相矛盾（严格全轮计数）与择利宽松读均消除：复算确认正式档内仅 Anon 一项越线、其余 8 项四门全过（rerun：ns 均未越 5%、B/op≤1%、allocs 中位同、Holm27 均不显著——summary formal rows 复核 8 项 `fail=false`，与 §2.1 复算一致） |

附带核验：

- **时序追认与归档（B 必改 5、B2 必改 2）闭合**：R4:390 明示复测样本实测于 08:29–08:43（先测后补条款）属追认适用，改以冻结后独立复核复算为准，事实写入归档 README 首节。归档已落盘：10 文件（含样本/脚本/harness 源码/自配对样本与复算/env 对照，`run_confirm.py`/`run_ttfb_selfaa.py` 头部载 taskset/GOMAXPROCS/GOGC/TMPDIR/GOFLAGS 环境预声明；README 载 stage 复制来源与 SHA 对照）。`run_confirm.py` OUT 指向已删 scratch 目录的生成链缺口已在 README 如实登记「以 stage 原件复制件为准」，不冒充受控输出回溯。
- **TTFB 档 (1) 文字与证据闭合**：R4:389(1) 已改实——`currentTarget` 在 ctrl 为 nil 时返回 `curTgt`（`stream.go:930-935` 复核一致，该闭包无条件调用但空转，R4 已如实表述）、`beginWrite/endWrite` nil 返回（`handover_controller.go:458,469` 复核一致）、`winHO` 仅在 `:1213` 分支内分配（`stream.go:1213` 复核一致）、harness 未设 `ZeroStallBlobHandoverEnabled`（归档 harness 源码 grep 无该符号，Options 默认 false；harness SHA `fd28d459…3179` 与 scratch 三副本一致，归档本体已在库）。逐 hunk 清单已归档于 README「TTFB 档 stream.go 既有语句改写逐 hunk 清单」表（exhausted 捕获 ctx、readerGen 迁移、MaybeStart 删除改调、winHO/currentTarget 空转、winFast 栈窗口五组），逐组核验与候选源码回源一致（`PrepareReader` nil 返回 `:697-700`、`MaybeStart` nil 返回 `:336`、defer `CloseAllReaderGens` 在 `rec!=nil` 块内 `:1105-1115`）——「任一 hunk 无法证明即资格被拒」的 fail-closed 表述有在册对象可核。
- **Holm 族与样本量下方法（B 必改 4）闭合**：R4:388(3) 声明 Holm 族为正式对照 27 检验全表；R4:390 声明 25v25 正态近似（连续性校正+并列修正，声明为近似口径）Holm 族为复测三指标 3 检验、12v12 精确枚举。复算与声明口径逐字一致（anon 复测近似 p=0.530931；ttfb 复测精确 p=0.578582）。
- **MISS 逐轮成立（R4:390 判定句）**：`ttfb-confirm.jsonl` 24 例 `cache_header=BYPASS`、`cache_hit=0`（harness 由全新 temp DB+cache 每跑生成，`run_ttfb.py` 冷缓存 MISS 同口径），`cache_miss` 字段为指标聚合计数（scene=github miss 计数）为 0 系该场景未走 github 指标通道，非命中证据；BYPASS+hit=0+每跑新 cache 目录构成 MISS 逐轮成立的可核依据。本项判定依据为 R4:390 字面「缓存 MISS 逐轮成立」，样本 `cache_header` 逐行齐全可回归核。

## ④ 子门公式与总判定：未偷换 PASS

- R4:378 定义三子门：①§8.2 A/A 噪声门、②正式对照 9 项、③诊断集+TTFB+§8.4 等价性。R4:390 明文「复测后按 G6 三项子门公式（①A/A、②正式对照 9 项、③诊断+TTFB+§8.4）机械重算，其余子门原判保留，不得以单项 PASS 直写 G6 PASS」——B 线④缺口已补，未偷换 ✓。
- 代入 rerun 原判复算：①A/A PASS 9/9（`final-rerun/summary.json` aa verdict=PASS，anon AA 行 `pass=true`）；②正式对照除 Anon 外 8 项 `fail=false`（复算 §2.1 确认），Anon 本轮复测 ≤5% 且不显著 → 该项按 R4:390 判 PASS 可替换；③诊断 verdict=PASS（3/3）、等价性 8/8 PASS（external EQUIV_VERDICT=PASS）、T18 流式 OK，TTFB 本轮复测 ≤5% 且不显著 → 该项 PASS 可替换。三子门机械重算可得出全 PASS——该结论由公式代入生成，非条款自动推出，与 R4:390 表述一致。本复核仅确认公式与代入前提（资格四项前置两档均成立），总判定记录须在执行侧按 R4:390 生成。

## 结论：B/B2 六条必改全部闭合

| 必改（来源） | 终稿处置 | 锚点 |
|---|---|---|
| 1. R4:4 数字订正（B）：合并 MW 0.1592→精确 0.1641；cache 误述订正；27 包改述包集合 | 已改，复算一致 | R4:4、R4:389(3) |
| 2. R4:387(1) 两档重写（B）+ 链清单/调用点清单、hunk 清单、harness 源码归档（B2-2） | 已改并归档，逐项回源一致 | R4:388(1)、389(1)；README 链清单+hunk 清单表；harness SHA `fd28d459…` |
| 3. R4:387(4) 删池化 OR 后门（B） | 已删，双轮越线不适用 | R4:388(4)、389(4) |
| 4. R4:387(2)(3) 按档拆分 + Holm 族与近似口径预声明（B） | 已拆分声明；TTFB 自配对机械化（B2-3）分组预声明+计算式+方向组、样本归档 | R4:388(2)(3)、389(2)(3)、390；`run_ttfb_selfaa.py:2-11`、`ttfb-self-aa.jsonl` |
| 5. 时序与归档（B）；计数范围定义（B2-1）、归档落盘（B2-2） | 追认如实登记、样本已复制归档含 SHA 对照；计数域分档定义与动机案例一致 | R4:387 计数域句、390 时序追认句；amplified-confirm 10 文件 |
| 6. 「ttfb-param 门槛 OK」改述单列不判定（B）；R4:4 调用点列举订正删 quota（B2-4） | 已改，+17.303% 如实单列；DiskUsage 四处调用点与命中链无交集逐字可核 | R4:4 |

B2 另两项保留观察（不阻断，登记在案）：(a) `checkTarget` 在链上函数的处置已列明且函数体两树逐字同，但其所在文件 `stream.go` 整体 diff 大——清单按文件级 diff 0 行字面执行时该文件会使清单出现非零行，README 以「函数体逐字未变」处置，该处置有函数体比对证据支撑，执行侧引用时须连带引用此证据，不可仅引文件级 diff；(b) 自配对分组为执行序 slot 分组（A 先行/B 后行），同二进制自配对本身无二进制身份差，执行序漂移由双侧 MW+Holm 覆盖，方向组与计算式已预声明无择利空间。

**结论：PASS。** ①差异定界 PASS、②数字面 PASS（全部原始样本复算逐字对齐）、③反例面六条全部 fail-closed 闭合、④子门公式未偷换。样本数值面与条款面均已可复算，无需重测样本。
