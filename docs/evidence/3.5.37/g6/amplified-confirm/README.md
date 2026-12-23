# R0.4 §8.2 放大复测归档（amplified-confirm）

绑定：任务书 R0.4 `docs/3.5.37-unattended-delivery-taskbook-R0.4.md`；基线 `fb25614`；候选 `6c5a497`（HEAD `ec11623`，生产代码树与 `6c5a497` 逐字节一致）。复测对象：`BenchmarkRegistryAnonymousCacheHit`（正式档）与客户端 TTFB 主判定（TTFB 档）。

## 时序追认登记

两项放大复测样本实测于 2026-12-23 08:29–08:43，先于 R0.4 定稿（09:05 初稿、09:38 修订），属**追认适用**：条款在 R0.4 §8.2 明示追认，复测资格与判定以冻结后独立复核复算为准，不冒充事前授权执行。原生成脚本 `run_confirm.py` 的 OUT 指向 `/opt/data/cache/scratch/g6-confirm/`，该目录已随清理删除；本目录以 stage 原件复制件为准，复制前后 SHA-256 逐份相等（见下）。

## 文件清单（复制件 SHA 与 stage 原件一致）

| 文件 | SHA-256 | 来源 |
|---|---|---|
| `anon-confirm.jsonl` | `01a342ffea100e062df32ff8a04a5cce38f063d4883636f282309ddfb44261a7` | stage-evidence 复制（25×25） |
| `ttfb-confirm.jsonl` | `9bd93c6618fc04d53939632a50fb8ecca619564ccc928d52d7d3781b142029de` | stage-evidence 复制（12×12） |
| `summary.json` | `fe3f162e1e1c1ce138111f0b774ca1967bb0daf498074413d276d8c359ccbdc3` | stage-evidence 复制 |
| `run_confirm.py` | `babc989bb1271860fa7b72193b81d5073ae618ebdad3a6a76b56bab56460a8d9` | stage-evidence 复制 |
| `ttfb-harness-main.go` | `c858d5d2413e514f1846de62bb05e29795b4972f92cad24081425771241f9964` | `/opt/data/cache/scratch/ml-3.5.36/g6/ttfb-harness/main.go`（三副本一致） |
| `run_ttfb_selfaa.py` | 见 SHA256SUMS.txt | 本轮自配对复测脚本（分组开跑前预声明） |
| `ttfb-self-aa.jsonl` / `ttfb-self-aa-summary.json` | 见 SHA256SUMS.txt | TTFB 档前置(2)候选侧自配对 A/A 代用 |

复算值（与样本独立复算一致）：Anon 复测 P50 −1.371097%、TTFB 复测 −2.091458%（精确单侧 p=0.578582）、TTFB 自配对见 `ttfb-self-aa-summary.json`。

## 链文件清单与调用点清单（正式档前置(1)）

Anon 缓存命中链（`ServeRegistry→serveManifest→CacheGet→freshFor→writeManifest→cache.Open`），逐文件 diff（`fb25614..6c5a497`）：

| 文件/函数 | diff | 说明 |
|---|---|---|
| `internal/gateway/registry.go`（`ServeRegistry`/`serveManifest`/`writeManifest`） | 0 行 | 命中链主体 |
| `internal/gateway/gateway.go`（`freshFor:649`） | 0 行 | 新鲜度判定 |
| `internal/gateway/stream.go:192 checkTarget` | 函数体逐字未变（文件整体因控制器抽取有改动） | `serveManifest` 每请求调用，须列明处置 |
| `internal/gateway/quota.go`（`EvictTo` 调 `cache.TotalSize`） | 0 行 | 命中跳过 `enforceQuota`；且用 `TotalSize` 非 `DiskUsage` |
| `internal/cache/cache.go`（`TotalSize`/`Open`） | 0 行 | — |
| `internal/adapter/registryadapter/`、`internal/store/`、`internal/unified/` | 非测试文件 0 行 | — |
| `internal/cache/gc.go DiskUsage`（错误传播改动） | 有改动，不在链上 | 生产调用点仅 `api/accel.go:151,273`、`api/metrics_api.go:21`、`janitor/janitor.go:179`、`gateway/parallel.go:134,461`（并行预算统计）；Anon 命中链不调用 |

## TTFB 档 stream.go 既有语句改写逐 hunk 清单（前置(1)，开关关+`rec==nil` 首块语义）

候选 `streamBody` 在 `stream.go:1213` 惰性分支之前/之后的既有语句改写，开关关时逐组核验（`zeroStallHandover=false`、harness 未设该选项、`rec==nil`）：

| hunk 组 | 基线 → 候选 | 开关关首块语义 |
|---|---|---|
| `exhausted()` 捕获 ctx（`:921-926`） | `r.Context()` → 预捕获 `ctx` | `newRequestScope` 后请求 context 不再变化，结果等价 |
| readerGen 注册表迁移（基线内嵌类型/闭包 → `handoverController`） | `stream.go` 内嵌 `readerGen` 删除，主循环改调 `ctrl.PrepareReader/CloseAllReaderGens/...` | `ctrl==nil` 时 `PrepareReader` 不调用、走基线非代次句柄路径（`:1446-1455` else 分支）；`CloseAllReaderGens` 在 `rec!=nil` 才登记的 defer 内（`:1111`），`rec==nil` 不执行 |
| `maybeStartHO/blobHandoverEligible` 删除 → `ctrl.MaybeStart()` | 基线 `:1116-1130` 函数删除，三调用点改 `ctrl.MaybeStart()` | `MaybeStart` 首判 `c==nil` 直接返回 false（`handover_controller.go:336`），且开关关时基线 `maybeStartHO` 亦因 `!zeroStallHandover` 直接返回，等价 |
| `winHO/currentTarget/beginWrite/endWrite` 新增空转 | 新增懒构造与 nil 访问 | `winHO` 仅在 `:1213` 分支分配；`currentTarget` 在 ctrl 为 nil 时返回 `curTgt`（`:930-935`，无条件调用但空转）；`beginWrite/endWrite`（`handover_controller.go:458,469`）nil 直接返回；`NextPendingHO` nil 返回 nil（`:716`）；`TryComplete` nil 返回 false（`:364`）；`AppendRing` nil 直接返回（`:745`） |
| `winFast` 栈上窗口 | 新增栈上 `sampleWindow`，无控制器时 `winOf()` 返回栈上窗口 | 保持 0 B/op，不分配堆窗口 |

结论：开关关且 `rec==nil` 时，首块交付路径（`upstreamRequestFrom` → `streamBody` 主循环 `writeChunk`/Flush）与基线语义一致；新增构造均惰性或 nil 空转，不改变首字节时序。

勘误（gofmt 格式化，2026-12-23）：本目录 `ttfb-harness-main.go` 已按 `gofmt -w` 格式化（仅结构体字段对齐与切片表达式空格），格式化后 SHA-256 为 `c858d5d2413e514f1846de62bb05e29795b4972f92cad24081425771241f9964`；R0.4 正文与冻结时点引用的 `fd28d459…3179` 为 scratch 原副本未格式化字节，语义逐字一致（gofmt 仅改空白）。`SHA256SUMS.txt` 已同步为格式化后字节。
