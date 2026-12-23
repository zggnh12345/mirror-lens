# R0.4 独立复核（A3 线：差异定界 + §8.2 分档前置机械复算，终稿）

- 对象：`docs/3.5.37-unattended-delivery-taskbook-R0.4.md`，SHA-256 `53d21f788765599359112ef51483a08076c4ae2f99a17f235aae94165c72a9c2`、642 行（实测一致）；R0.3 SHA `f986db51…e66d`（636 行，实测一致）。仓库 HEAD `ec11623`、基线 `fb25614`、候选 `6c5a497`（`git rev-parse` 实测）。只读，未改仓库、未 commit（工作树仅既有未跟踪 R0.4 与 evidence 目录）。
- 前轮：`review-R04-A2.md`、`review-R04-B2.md`（均 CHANGES_REQUIRED）。本稿逐项复核其必改项在终稿文本与 `docs/evidence/3.5.37/g6/amplified-confirm/` 归档中的闭合情况。
- **结论：PASS**（差异定界、两越线项分档前置、归档清单与自配对复算、5% 门槛与检验方法均成立；两处非阻断观察见 §5）

## 1. 差异定界：PASS（仅标题/文首状态/§8.2 增补/文末）

`diff -u R0.3 R0.4` 共 3 个 hunk、32 行；逐行对齐确认以下两段逐字节相等：R0.3:5-386 == R0.4:5-386、R0.3:388-636 == R0.4:392-640。

| hunk | 位置 | 内容 |
|---|---|---|
| `@@ -1,7 +1,7 @@` | R4:1 标题、R4:3 状态行、R4:4 修订依据 | 文首三行 |
| `@@ -384,7 +384,11 @@` | R4:387-391 | §8.2 新增放大复测款（387-390）+尾判定行「不得再重跑」范围限定（391） |
| `@@ -634,3 +638,5 @@` | R4:641-642 | 文末 R0.4 完结行 |

门槛数值在相等段内原样（R4:379 ns 5%/B 1%/allocs 中位相同、R4:380 诊断绝对预算、R4:395 TTFB 操作带与三指标定义）；T01–T24、§8.3/§8.4、G7/G8、§12 均未动。

## 2. 5% 门槛与检验方法未放宽、无后门：PASS

- R4:387-390 明示「不改门槛、不改检验方法、不删项、不挑样本」；仅当**该档内同一轮仅一项触发、其余四门全过**时对该项一次放大复测（正式 25 轮/TTFB 12 对），仍越线 → 维持 FAIL、不得再测/再整轮重跑/改口径（R4:390）；复测后按三子门公式机械重算、不得单项直写 G6 PASS（R4:390）；不向其他项/门/版本扩大（R4:390 末句）。
- **计数域已分档明示**（R4:387）：正式档以 9 项计至多一项、TTFB 档以 §8.3 主判定单独计至多一项、两档可同轮各一次互不累计、同档多项越线本款不适用且逐项套用禁止。与动机案例一致（rerun 轮正式档仅 Anon 一项 `fail`，见 §3；TTFB 属另一子门），B2 CE6 的严格读自相矛盾已消除。
- 无池化后门：R4:388(4)、R4:389(4)「双轮均越线即不适用，不设池化放行」；仅 MW 显著而数值未越线者资格被拒（R4:388(3)）。
- Holm 族与近似/精确口径已预声明：前置族 = 正式对照 27 检验（R4:388(3)）；25v25 正态近似（连续性+并列修正、单侧 greater）+ 复测 3 检验 Holm，12v12 与合并 8×8 精确枚举（R4:390、R4:389(3)）。时序追认已登记（R4:387、R4:390；样本实测 08:29–08:43 早于定稿，改以冻结后独立复核为准，不冒充事前授权）。

## 3. 正式档 `BenchmarkRegistryAnonymousCacheHit` 四项前置：成立

原始样本：`final/formal/…`、`final-rerun/formal/…`、`final-rerun/aa/…`（各 7+7）；type-7 P50、doubled-midranks 精确 MW 复算与 `final-rerun/summary.json` 一致。

| 前置 | 复算 | 判定 |
|---|---|---|
| (1) 依赖集 | 两树 `go list -deps ./internal/gateway` 本仓包各 27、集合逐字相同（`diff` 无差异）；`go.mod/go.sum` diff 0 行 | ✓ |
| (1) 链文件零变更 | `registry.go`、`gateway.go`、`quota.go`、`cache/cache.go` 与 `registryadapter`/`store`/`unified` 非测试文件 diff 0 行；两区间生产文件 diff 仅 `internal/cache/gc.go`（9 行错误传播）。`privateauth_test.go` 两版 SHA-256 均为 `33ad638c…a70`，fixture `stream_g6_bench_test.go` 均为 `6fd7b8d6…fff` | ✓ |
| (1) `checkTarget` 处置 | 归档 README:31 列明 `internal/gateway/stream.go:192 checkTarget` 函数体逐字未变——独立核对基线（`stream.go:80`）与候选（`:192`）函数体完全相同；`serveManifest` 于 `registry.go:139` 每请求调用 `:150 CacheGet`、`:153 freshFor`（命中跳过 `:196 enforceQuota`）、`:199 writeManifest`，均不在 `streamBody` 控制器改动路径上 | ✓（以函数粒度登记，见 §5 注） |
| (1) `DiskUsage` 未入链订正 | R4:4 已删「quota」误列并注「`quota.go` 用 `cache.TotalSize` 非 `DiskUsage`」——核对 `quota.go:30,54` 确为 `TotalSize`；候选树生产调用点全量 `git grep` 仅 `api/accel.go:151,273`、`api/metrics_api.go:21`、`janitor/janitor.go:179`、`gateway/parallel.go:134,461`（函数值传入预算统计，非命中链调用），与 README:35 一致 | ✓ |
| (2) A/A 门 | rerun A/A：a 中位 144539、b 中位 144619，冻结口径相对差 −0.055318%（R4:4 述 −0.055%，符号为 `analyze_g6.py` 的 a-vs-b 约定，门槛取绝对值）；B/op 47365、allocs 195 全同；双侧精确 MW p=0.804779（U=27），Holm=1.0 | ✓ |
| (3) 单侧 MW+Holm27（仅 ns 数值一项触发） | ns P50 156191/143398 = +8.921324%；精确单侧 raw p=0.018939（U=41）→ Holm27 0.511364 不显著；B/op +0.000000%、allocs 195/195（7/7 全同） | ✓；且 rerun 正式 9 项中仅此项 `fail=true`（其余 8 项数值与显著性全过），满足 R4:387 档内单项 |
| (4) 前轮未越线 | 首轮（`final/`）同项 143257/145139 = −1.296688%，未越线 | ✓ |

放大复测（归档 `anon-confirm.jsonl`，25×25，round 1-25 齐、奇偶交错；归档副本与 stage 原件 SHA `01a342ff…` 一致、`diff` 0）：P50 152141/154256 = −1.371097%，B/op 47365、allocs 195 全同。按 R4:390 判定句该项为 PASS。

## 4. TTFB 档四项前置：成立

原始样本：`final/ttfb/samples.jsonl`、`final-rerun/ttfb/samples.jsonl`（各 4×4）、归档 `ttfb-confirm.jsonl`（12×12）。

| 前置 | 复算 | 判定 |
|---|---|---|
| (1) 开关关代码点 | 候选 `stream.go:1213` 确为 `if g.zeroStallHandover \|\| rec != nil` 分支内分配 `winHO` 并构造 `ctrl`；`currentTarget`（`:930-935`）ctrl==nil 返回 `curTgt`；`handover_controller.go` 的 `Target:282`、`beginWrite:458`、`endWrite:469` 均 nil 直接返回；harness `Options`（归档 `ttfb-harness-main.go:129`）未设 `ZeroStallBlobHandoverEnabled`（默认 false，`gateway.go:236-238,360`）；归档 harness SHA `fd28d459…3179` 与 scratch 源一致 | ✓ |
| (1) 逐 hunk 清单 | 归档 README:41-47 以 5 组列明 `exhausted()` 捕获 ctx（`:921-926`）、readerGen 迁移（`ctrl==nil` 走 `:1446-1455` else 基线路径、`CloseAllReaderGens` 在 `rec!=nil` 的 defer 内）、`maybeStartHO` 删除→`ctrl.MaybeStart()`（nil 返回 false）、`winHO/currentTarget/beginWrite/endWrite/NextPendingHO/TryComplete/AppendRing` nil 空转、`winFast` 栈上窗口——覆盖 A2 C1② 要求的三组与全部首块路径相关改写；组外 hunk 经独立核对均为开关关+`rec==nil` 下 no-op（见 §5） | ✓（分组粒度见 §5） |
| (2) 候选侧 12 对自配对 A/A 代用 | 分组定义在脚本头预声明（归档 `run_ttfb_selfaa.py:4-13`：组A=每对执行序第 1 样本、组B=第 2 样本，中位相对差=(medB−medA)/medA，MW 双侧精确），脚本落盘 09:38:11 先于首样本 09:38:47。独立复算 `ttfb-self-aa.jsonl`（24 样本，pair 1-12 × slot 0/1 顺序与分组字段逐条吻合）：medA=1.214824、medB=1.2314675，相对差 **+1.370034%** ≤5%；双侧精确 MW（枚举总数 C(24,12)=2704156 核对无误）**p=0.291343** >0.05（单侧 greater 0.145671），与归档 `ttfb-self-aa-summary.json` 逐字一致 | ✓ |
| (3) 前轮未越线 + 合并精确 MW | 前轮 +0.715877%（未越操作带）；rerun +5.319449%；两轮合并 8×8 P50 +1.933234%、精确单侧 MW（U=42）p=0.164103 不显著，与 R4:4、R4:389(3) 一致；`ttfb-param` +17.303417% 如实单列不作判定（R4:4 述 +17.303%） | ✓ |
| (4) 前轮未越线 | 同 (3)，前轮 +0.716% 未越线 | ✓ |

TTFB 放大复测（归档 `ttfb-confirm.jsonl`，12×12，副本与 stage 原件 SHA `9bd93c66…` 一致）：P50 −2.091458%，12/12 对 status 200、首块 3876 B / 全程 8388608 B、缓存计数逐轮 hit=0/miss=0（BYPASS 头，与 §8.3 冷缓存口径一致）。归档完整性：`SHA256SUMS.txt` 覆盖 9 个文件，`sha256sum -c` 全 OK；链清单与调用点清单在 README:25-35（含 `checkTarget` 处置、DiskUsage 四调用点），追认登记与已删除的 `g6-confirm/` 输出目录事实在 README:7-9。

## 5. 非阻断观察（不影响结论，建议冻结包内顺手订正）

1. **逐 hunk 清单为分组粒度而非字面 24 hunk 逐条**：`git diff fb25614..6c5a497 -- stream.go` 共 24 个 hunk，README:41-47 为 5 组表。独立核对组外 hunk 在 `zeroStallHandover=false` 且 `rec==nil` 下均 no-op：H9 `p3AppendFailureHashTakeover` 仅在 `if rec != nil` 块内（`stream.go:1251-1258`）；`ctrl.SetTarget/CloseUp/StopProbe` 均 nil 直接返回（`handover_controller.go:294,737,754`）；H10/H14 的 `hs.*` 写均 `hs != nil` 守卫（`hs` 仅 `:1213` 分支赋值）；H6/H16 为等价重命名；H23/H24 为首块之后记账。故 R4:389(1)「任一 hunk 无法证明即拒」的实质条件成立，但建议在 README 补一行组外 hunk 的归类说明以免字面争议。正式档 (1) 同理以函数粒度登记 `checkTarget`（文件整体有 diff、函数体 0 diff），与「清单外变更不在调用链上」的证明口径一致。
2. **runner 版本未在归档内指名**：R4:389(1) 称 runner `run_ttfb.py` 原样归档；归档目录内为 `run_ttfb_selfaa.py`（自配对，09:38 新跑，已预声明）。`run_ttfb.py` 三副本存于证据树（`g6/run_ttfb.py` `4ef3e093…`、`g6/final/` `b2fedaea…`、`g6/final-rerun/` `f710c306…`），彼此仅 EV/bin 路径行不同、逻辑一致，但 README/SHA256SUMS 未指明以哪一副本为准。建议补一行指名（不影响复算结论）。

## 结论

**PASS**。差异仅限标题/文首状态修订依据/§8.2 增补与尾段限定/文末完结行，其余逐字节一致；5% 门槛数值与检验方法未放宽、无池化/no-OR 后门；正式档四项前置（27 包集合一致、链文件零变更含 `checkTarget` 函数体与 DiskUsage 四调用点订正、A/A −0.055% PASS、Holm27 p=0.5114、前轮 −1.297% 未越线、档内单项）与 TTFB 档四项前置（开关关 nil 空转代码点、分组逐组 hunk 证明、12 对自配对 +1.370%/双侧 p=0.2913、合并 8×8 +1.933%/精确 p=0.1641、前轮 +0.716% 未越线）经独立机械复算全部成立；计数域分档表述（R4:387）与两项越线动机案例一致。A2 的 C1-C3 与 B2 的必改 1-4 已闭环（§5 两处为非阻断文档观察）。
