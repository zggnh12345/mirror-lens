# R0.4 独立复核（A线：差异定界 + §8.2 放大复测前置机械复算）

- 对象：`docs/3.5.37-unattended-delivery-taskbook-R0.4.md`，SHA-256 `9b2d7c22f2ba7d922a78bda591b580d5ce56e489f4894826d585106615585ba9`、642 行（实测一致）；R0.3 SHA `f986db51…e66d`、blob `83a86265…9986`（实测，`git hash-object` 一致）。仓库 HEAD `ec11623`，只读、未改仓库、未 commit。
- 基线/候选：`fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f` / `6c5a4974d35e333538f281367924ca8b57c11106`（证据 `final/`、`final-rerun/` 的 `PLAN-G6-FREEZE*.txt`、`summary.json`）。
- 注：B 线报告所审对象 SHA 为 `706f8690…`（旧稿），本稿已按其六条修订；下文逐项复核修订后文本与证据。
- **结论：CHANGES_REQUIRED**（差异定界、门槛/方法未放宽、Anon 与 TTFB 主数字及代码语义核验通过；但 TTFB 档前置(1)逐 hunk 证明与前置(2)候选侧 12 对自配对无归档证据、链清单枚举有两处不实/不完整，见必改清单）

## 1. 差异定界：PASS

`diff -u R0.3 R0.4` 共 3 个 hunk、32 行（存 `r04.diff.txt`）：

| hunk | 位置 | 内容 |
|---|---|---|
| `@@ -1,7 +1,7 @@` | R4:1 标题、R4:3 状态行、R4:4 修订依据 | 文首三行替换 |
| `@@ -384,7 +384,11 @@` | R4:387-391（§8.2 新增款）、R4:391 尾段限定句 | §8.2 增补 + 「不得再重跑」范围限定 |
| `@@ -634,3 +638,5 @@` | R4:641-642 | 文末 R0.4 完结行 |

逐行对齐（SequenceMatcher）：R3:5-386 == R4:5-386、R3:388-636 == R4:392-640 逐字节相等；章节标题集合除 R4:1 外完全相同（行号因 §8.2 增 4 行整体后移）。T01-T24（R4:312-342）、G4（R4:283-306）、G5（R4:306-367）、§8.3/§8.4、G7、G8、§12（R4:475-489）均未动。R0.2 文件在当前工作树不存在，其 SHA `0e270edc…` 无法本地复核（不影响本稿差异定界）。

## 2. 不允许性能退化 / 门槛与方法未被放宽：PASS（文本面）

- 门槛数值 bytes 级未动：ns/op P50 5%、B/op 1%、allocs 中位相同（R4:379）、诊断绝对预算（R4:380）、TTFB 操作带 5%（R4:395），与 R0.3 相同。
- §8.2 新款（R4:387-390）：仅「同一轮仅一项触发、其余四门全过」时对该项一次 25 轮（正式）/12 对（TTFB）**放大样本**复测；「不重跑整轮、不删项、不挑样本、不改任何门槛或检验方法」明示；复测仍越线 → 维持 FAIL、不得再次复测/再整轮重跑/改口径；复测后按三子门机械重算、不得单项直写 G6 PASS（R4:390）；不向其他项/门/版本扩大（R4:390 末句）。无池化 OR 后门：R4:388(4) 明示「双轮均越线即不适用，不设池化放行」，B 线 CE3 已堵。
- Holm 口径已声明：前置族 = 正式对照 27 检验全表（R4:388(3)）；复测族 = 三指标 3 检验（R4:390）。**近似/精确已声明**（R4:390）：25v25 正态近似（连续性校正+并列修正、单侧 greater），12v12 与合并 8×8 精确枚举（C(24,12)）。无静默换口径（见 §3.2 的 p=0.1641 已订正）。
- 时序追认已登记（R4:387 标题、R4:390）：复测样本实测 2026-12-23 08:29:50–08:31:09（`anon-confirm.jsonl` 首尾 ts）早于 R0.4 落盘 09:22，属先测后补、追认适用，改以冻结后独立复核为准，不再假称事前复核（B 线 §2.4 问题已吸收）。但归档动作本身未完成（§4-C3）。

## 3. 四项分档前置机械复算

### 3.1 正式档 `BenchmarkRegistryAnonymousCacheHit`（rerun 轮越线项）

原始样本：`final-rerun/formal/BenchmarkRegistryAnonymousCacheHit.jsonl`（7+7）、`final/formal/…`（7+7）、`final-rerun/aa/…`（7+7）。type-7 P50、精确单侧 MW（midrank 子集枚举）复算：

| 前置 | R4 自述 | 复算 | 判定 |
|---|---|---|---|
| (1) 依赖集 | 两树同为 27 个内部包、包集合一致（R4:4、R4:388） | `git archive fb25614/6c5a497` 两树 `go list -deps ./internal/gateway` 过滤本仓包：各 27、集合逐字相同；`go.mod/go.sum` diff 0 行 | ✓ |
| (1) 链文件零变更 | `registry.go`/`gateway.go`/`write_manifest` 与 `registryadapter`/`store`/`unified`/`cache.TotalSize` 生产 diff 0 行（R4:4） | `registry.go`、`gateway.go`、`internal/cache/cache.go` diff 0 行；`registryadapter`/`store`/`unified` 非测试文件 diff 0 行；`writeManifest` 是 `registry.go:259` 的函数、随文件 0 行；benchmark+fixture（`privateauth_test.go`、`stream_g6_bench_test.go`）两版各长 37671/4058 B、SHA 前缀 `33ad638c`/`6fd7b8d6` 一致 | ✓（枚举瑕疵见 C2） |
| (1) `DiskUsage` 未入链 | 仅 janitor/quota/api/并行预算（R4:4） | `gc.go` 的 `DiskUsage` 错误传播改动不在 manifest 命中链：`ServeRegistry→serveManifest`（`registry.go:139` checkTarget、`:150` CacheGet、命中跳过 `enforceQuota`、`:199` writeManifest→`cache.Open`[cache.go]）；`DiskUsage` 实际调用点仅 `api/accel.go:151,273`、`api/metrics_api.go:21`、`janitor.go:179`、`parallel.go:134,461`（并行预算 Stats），Anon 缓存命中不走并行路径、不走 janitor/api | ✓ 结论成立（「quota」误列见 C2；quota.go 实调 `TotalSize`[未改]而非 `DiskUsage`） |
| (2) A/A 门 | −0.055% PASS（R4:4） | rerun A/A：a P50 144539 vs b 144619 = **−0.055318%**；B/op 47365 全同、allocs 195 全同；双侧精确 MW p=0.804779，Holm=1.0（`final-rerun/summary.json` aa 行一致） | ✓；且同轮正式 9 项中**仅此项** `fail=true`（其余 8 项 numeric/sig 均 false，summary.json formal 全表），满足 R4:387「同一轮仅该一项」 |
| (3) 单侧 MW+Holm | Holm p=0.5114 不显著、B/op +0.0000%、allocs 195/195（R4:4） | ns P50 156191/143398 = **+8.921324%**（越 5%）；精确单侧 raw p=0.018939（U=41）→ Holm27 **0.511364**；B/op **0.000000%**；allocs 195/195（7/7 全同） | ✓（仅 ns 数值一项触发） |
| (4) 前轮未越线 | （隐含） | 首轮（`final/`）同项 **−1.296688%**（143257/145139）、Holm27=1.0000，未越线 | ✓ |

放大复测样本（`stage-evidence/g6/anon-confirm.jsonl`，25×25，round 1-25 齐、奇偶交错、`run_confirm.py:27`）：P50 152141/154256 = **−1.371097%**；正态近似+CC 单侧 greater p≈0.523（U=309；精确枚举对照 0.530652，B 线 §2.4 一致），Holm3 仍不显著；B/op 47365 全同、allocs 195 全同。按 R4:390 判定句该项为 PASS、不越线。✓（注：复测比较组 cand 用 `cand-a-gateway.test` 单一二进制，与 R4:390「同二进制交错」相符。）

### 3.2 TTFB 档（客户端主判定，rerun 轮 +5.319% 越线项）

原始样本：`final/ttfb/samples.jsonl`（4×4）、`final-rerun/ttfb/samples.jsonl`（4×4）、`stage-evidence/g6/ttfb-confirm.jsonl`（12×12）。

| 量 | R4 自述 | 复算 | 判定 |
|---|---|---|---|
| rerun | +5.319% | 1.2790115/1.2144115 = **+5.319449%** | ✓ 越操作带 |
| 前轮 | +0.716% 未越线（(3)(4)） | 1.2242035/1.215502 = **+0.715877%**，精确单侧 p=0.442857 不显著 | ✓ |
| 两轮合并 8×8 | P50 +1.933%、精确单侧 MW p=0.1641（R4:4、R4:389(3)） | 1.2390005/1.215502 = **+1.933234%**；精确枚举（U=42）**p=0.164103**；正态近似+CC 为 0.159213（旧稿误值，已订正为冻结精确口径） | ✓ |
| `ttfb-param` | +17.303% 如实单列、不作判定（R4:4） | 0.255624/0.217917 = **+17.304%**（B 线记 17.303%，四舍五入差） | ✓ 单列属实 |
| (1) 开关关语义·代码点 | 惰性构造 + nil 空转、`stream.go:1213`、`handover_controller.go:282,458,469`（R4:389） | cand `stream.go:1213` 确为 `if g.zeroStallHandover \|\| rec != nil`，`winHO`/`ctrl` 仅此分支内分配；`currentTarget`（`:930-935`）ctrl==nil 时返回 `curTgt`（无条件调用、空转属实）；`Target()` `:282`、`beginWrite` `:458`、`endWrite` `:469` 均 nil 直接返回；harness `Options` 未设 `ZeroStallBlobHandoverEnabled`（默认 false，`gateway.go:236-238,360`）、`harness main.go` SHA-256 `fd28d459…3179` 五处副本一致 | ✓ 代码点成立 |
| (1) 逐 hunk 证明 | 既有语句改写须逐 hunk 列明并证明开关关不改变首块语义（R4:389 自设） | **无归档文件**：`allocfix-summary.md` 只列 `exhausted` 捕获 ctx（`:923-926`）与惰性构造等修复意图，未逐 hunk 覆盖 readerGen 注册表迁移（基线 `stream.go:928-942,1371,1408` → 候选控制器 `RegisterReaderGen`）、`maybeStartHO/blobHandoverEligible` 删除（基线 `:1116,1122`）等区间改写与其开关关首块语义证明 | ✗ 见 C1 |
| (2) 候选侧 12 对自配对 A/A 代用 | 前置须含同二进制交错 12 对自配对、中位差 ≤5% 且单侧 MW 不显著（R4:389 自设） | `stage-evidence/g6/` 与 `docs/evidence/3.5.37/g6/` 全域检索：仅 `anon-confirm`（25×25 base/cand）与 `ttfb-confirm`（12×12 base/cand）两组对照样本，**无 cand 自配对（24 次同二进制交错）样本、无对应汇总**；`run_confirm.py` 亦不生成自配对组 | ✗ 见 C1 |
| 复测判定 | 12 对 ≤5% + 精确 MW 不显著 + T18 OK + MISS 逐轮 | `ttfb-confirm`：P50 1.2083275/1.234139 = **−2.091458%**；精确单侧 p=0.578582（U=69）不显著；12/12 对 status 200、首块 3876 B / 全程 8388608 B、HIT=0 MISS=0（`cache_hit=0/cache_miss=0` 逐轮，`X-ML-Cache` 为 BYPASS 头——与 §8.3「冷缓存去命中」一致，R4:390「缓存 MISS 逐轮成立」指计数器口径、非头字段，执行记录须写清此映射） | ✓ 复测数值本身过 |

同轮唯一性：rerun 轮 Anon（正式档）与 TTFB（§8.3）系**两项不同子门**各一越线项；R4:387「同一轮仅该一项触发」按子门分属理解可成立，但文本未明示「正式档与 TTFB 档可同轮各一」，建议在归档 README 中写明该解释（不改判据、仅登记）。

## 4. 必改清单（CHANGES_REQUIRED）

- **C1（TTFB 档前置证据缺口，阻断本项复测记 PASS）**：补归档 ①候选侧 12 对自配对原始样本及中位差/精确单侧 MW 复算（同二进制、同环境、交错，满足 R4:389(2)）；②`stream.go` 区间逐 hunk 清单与「开关关+`rec==nil` 不改变首块交付语义」证明（至少含 readerGen 迁移、`exhausted()` 捕获 ctx、`maybeStartHO` 删除三组，满足 R4:389(1)）。两项补齐前，TTFB 放大复测只能记样本面通过、前置未闭环，不得据此直记 G6 PASS。
- **C2（R4:4 链枚举两处订正）**：(a) `DiskUsage` 调用点删「quota」（`quota.go:30,54` 实调未改的 `TotalSize`、非 `DiskUsage`），改为实测清单（api/janitor/并行预算）；(b) 链文件清单补 `stream.go:checkTarget`（`:192`，Anon 命中路径每次调用、`registry.go:139`；该文件整体有改动、函数体逐字未变须登记）与「调用点清单附归档」实体文件——现 stage-evidence 无链清单/调用点归档文件，仅 R4:4 摘要句，不满足 R4:388 自设的「逐文件列明 + 附归档」机械要求。
- **C3（归档落地，冻结前完成）**：按 R4:390 建 `g6/amplified-confirm/`，复制 stage 原件（`anon-confirm.jsonl`、`ttfb-confirm.jsonl`、`summary.json`、`run_confirm.py`）并留 SHA 对照与追认 README（含 C1 补件）；注意 `run_confirm.py:9` 的 OUT 指向已不存在的 `/opt/data/cache/scratch/g6-confirm/`（原始日志已随目录消失），归档须以 stage 原件为准并在 README 登记此事实。

## 5. 通过项汇总

差异仅文首/§8.2/文末三处、其余逐字节一致；5% 门槛与检验方法未放宽、无池化/no-OR 后门、无删项挑绿；Anon 四项前置（含 27 包集合、A/A、Holm27、前轮未越线）与 DiskUsage 不入 manifest 命中链经独立复算全部成立；TTFB 主数字（+5.319% / +0.716% / 合并 +1.933% / 精确 p=0.1641）、开关关代码语义（`stream.go:1213` 惰性、`currentTarget`/`beginWrite`/`endWrite` nil 空转、harness SHA `fd28d459…`、开关默认 false）与两项复测样本数值（Anon −1.371%、TTFB −2.091%，Holm/精确 MW 均不显著）均成立。待 C1-C3 闭环后可复核转 PASS（无需重测已归档样本，C1 的自配对与 hunk 证明为新增归档件）。
