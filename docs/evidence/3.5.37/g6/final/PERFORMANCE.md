# G6 性能对照结论（§8.1–8.4，最终 HEAD 6c5a497 整轮重跑）

- 任务书 SHA-256: `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（未改）
- 候选 HEAD: `6c5a4974d35e333538f281367924ca8b57c11106`；锁基线: `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 共享 fixture SHA-256: `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`（sha256sum + cmp 逐字节一致；两树 benchmark 列表 22 项完全一致）
- 冻结环境：`GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp GOTOOLCHAIN=local`；`taskset -c 0`；同宿主/同工具链/串行；详见 `PLAN-G6-FREEZE-final.txt`
- 统计：Python 标准库精确 Mann–Whitney（C(14,7)=3432 标签枚举、并列 midrank）+ Holm α=0.05；P50/P95 7 样本线性插值；无 scipy 依赖
- 口径：沿用上一轮同一 `run_g6.py` / `analyze_g6.py` 与相同环境设定；未改口径、未删不利 benchmark、未事后加容忍；任何 FAIL/INCONCLUSIVE 均未转 PASS；上一轮 `g6/` 证据未覆盖

## 三项结论与 G6 总判定

| 结论 | 判定 | 依据 |
| --- | --- | --- |
| ① A/A 噪声门 | **PASS** | 候选侧同字节双副本 9 项 × 7 轮全过（9/9），无超带故无重跑；诊断 3 项 A/A + 绝对预算 3/3 全过，无超带故无重跑 |
| ② 正式对照 9 项 | **FAIL** | 1 项触发数值门槛：`BenchmarkAddSourceHostG6` ns/op P50 相对差 >5%；三指标 MW/Holm 均未显著；三项分配修复精确回到基线 |
| ③ 诊断 + TTFB + 等价性 | **PASS** | 诊断 3/3 PASS 且绝对预算全过；§8.4 开关关等价性 8/8 PASS；TTFB 客户端主判定 +0.716%（5% 操作带内）→ PASS；T18 首段流式 OK |
| **G6 总判定** | **FAIL** | ② FAIL；不得改口径转 PASS |

## ① A/A 噪声门（PASS）

`go test -c` 编译候选三包后复制为 `cand-a-*.test` / `cand-b-*.test`，sha256 一致且 cmp 逐字节一致（`bin/SHA256SUMS.json`）。9 项 × 7 轮交错、奇偶轮换序、ns/op 双侧精确 MW + Holm α=0.05，P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同，全部 9/9 通过；无 A/A 超带，未触发 §8.2 重跑。明细见 `aa-noise-gate.txt`、`aa/raw.log`、`aa/samples.jsonl`。

诊断 3 项候选侧 A/A + 绝对预算单次完整 7 轮 × 2 副本全过（`diag/`，Holm p ≥ 0.6259），无超带故无重跑。绝对预算逐字沿用，不放宽。

## ② 正式对照 9 项（FAIL）

基线/候选交错 7 轮、奇偶轮换序，每轮每项各 1 样本（共 126 样本），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`；编译二进制调用附加 `-test.run=^$` 仅跳过单测，不改变 benchmark 口径。三指标单侧「候选更慢」精确 MW + Holm（27 检验），与数值门槛取或触发即 FAIL。原始样本：`formal/raw.log`、`formal/samples.jsonl`、`formal/<benchmark>.jsonl`。

| benchmark | ns P50 cand/base | rel% | B med cand/base | rel% | allocs c/b | ns Holm p | 判定 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| BenchmarkAddSourceHostG6 | 965669 / 912002 | +5.885% | 17210 / 17209 | +0.0058% | 457 / 457 | 1.0000 | FAIL |
| BenchmarkDockerCandidates300 | 2555954 / 2567529 | -0.451% | 470753 / 470753 | +0.0000% | 4552 / 4552 | 1.0000 | PASS |
| BenchmarkLegacyPerSourceSamples300 | 21355159 / 21193145 | +0.764% | 1157520 / 1157520 | +0.0000% | 28080 / 28080 | 1.0000 | PASS |
| BenchmarkRegistryCandidates300 | 2984672 / 2979623 | +0.169% | 473680 / 473680 | +0.0000% | 4854 / 4854 | 1.0000 | PASS |
| BenchmarkRegistryAnonymousCacheHit | 143257 / 145139 | -1.297% | 47365 / 47365 | +0.0000% | 195 / 195 | 1.0000 | PASS |
| BenchmarkRegistryPrivateBypass | 174536 / 174861 | -0.186% | 65945 / 65945 | +0.0000% | 391 / 391 | 1.0000 | PASS |
| BenchmarkReplicaTargetsFourReplicas | 1838122 / 1849597 | -0.620% | 61298 / 61298 | +0.0000% | 1100 / 1100 | 1.0000 | PASS |
| BenchmarkG6RoundLifecycle100 | 17191 / 17171 | +0.116% | 17584 / 17584 | +0.0000% | 123 / 123 | 1.0000 | PASS |
| BenchmarkStreamBodySingleSourceNoHandover | 120575 / 121416 | -0.693% | 70881 / 70880 | +0.0014% | 78 / 78 | 1.0000 | PASS |

FAIL 明细（数值门槛与检验取或触发即 FAIL；本项由数值门槛触发，维持 FAIL 不改口径/不重跑/不加容忍）：
- `BenchmarkAddSourceHostG6`：ns/op P50 965669 vs 912002 ns/op，相对差 +5.885%（超 5% 门槛；单侧 MW p=0.0487，Holm p=1.0000，未达统计显著）；B/op 中位差 +0.0058%（≤1%）；allocs/op 中位 457 vs 457（相同）。该项同字节 A/A P50 相对差 +0.018%、Holm p=1.0000，但按 §8.2 数值门槛不因 MW 不显著而豁免。
- 上一轮三项分配退化已修复：`BenchmarkRegistryAnonymousCacheHit` allocs/op 195 vs 195；`BenchmarkRegistryPrivateBypass` allocs/op 391 vs 391；`BenchmarkStreamBodySingleSourceNoHandover` allocs/op 78 vs 78（78 / 195 / 391 与基线一致）。
- 点估计变好不写为提升。

## ③ 诊断集、TTFB 三指标与开关关等价性

### 诊断集 3 项（候选侧 A/A + 绝对预算：PASS）

| benchmark | 预算 ns/B/allocs | 14 样本最大 ns/B/allocs | A/A Holm p | 判定 |
| --- | --- | --- | --- | --- |
| `BenchmarkRecoveryOwnedWriteChunk` | ≤120000 / ≤1024 / ≤2 | 56256 / 0 / 0 | 0.7273 | PASS |
| `BenchmarkHandoverRingAppendAndCompare` | ≤10000 / ≤1024 / ≤2 | 3294 / 0 / 0 | 0.7273 | PASS |
| `BenchmarkProbeBufferAppendAndDrain` | ≤20000 / ≤131072 / ≤2 | 7162 / 65535 / 0 | 0.6259 | PASS |

### TTFB 三指标（§8.3：PASS）

冷缓存 MISS（每轮全新 temp DB+cache，`cache_hit=0`，`X-ML-Cache=BYPASS`）、同源同文件（8 MiB，SHA-256 `6eb55bb2a50540c6784574cff6e1a501534cd74771b2603723844523cb49cf11`）、同机同配置交错配对 4 轮（每变体 4 次 ≥3，取中位）。

```
G6 §8.3 TTFB THREE METRICS (cold-cache MISS, same file, same host, interleaved pairs)
upstream: 8 MiB fixed body, 64KiB chunks, 30ms inter-chunk delay; MaxBytes=1MiB forces streaming
cold cache: fresh temp DB+cache dir per run; cache_header=BYPASS; cache_hit max=0
pairs: 4 (base,cand) / (cand,base) / (base,cand) / (cand,base); 4 samples per variant >= 3 required
body SHA-256 (both variants, all runs): 6eb55bb2a50540c6784574cff6e1a501534cd74771b2603723844523cb49cf11

(1) Handler->Flush return [attribution only]
  baseline median = 1.1931 ms   samples = [1.2673, 1.1603, 1.1909, 1.1953]
  candidate median = 1.1958 ms  samples = [1.1944, 1.2088, 1.1601, 1.1973]
  candidate - baseline = +0.231% (negative = candidate faster; small point differences are not claimed as improvements)
(2) real client TTFB [PRIMARY]
  baseline median = 1.2155 ms   samples = [1.2939, 1.1825, 1.2141, 1.2169]
  candidate median = 1.2242 ms  samples = [1.2195, 1.229, 1.1817, 1.2289]
  candidate - baseline = +0.716% (negative = candidate faster; small point differences are not claimed as improvements)
(3) existing ttfb param upstreamRequestFrom [separate]
  baseline median = 0.2160 ms   samples = [0.207, 0.2268, 0.219, 0.213]
  candidate median = 0.2186 ms  samples = [0.2168, 0.2138, 0.2204, 0.2214]
  candidate - baseline = +1.201% (negative = candidate faster; small point differences are not claimed as improvements)

T18 first-segment streaming (no full-buffer regression):
  first_chunk_bytes min/max = 3876/3876 of 8388608 bytes
  first_chunk_client_ms median base/cand = 1.216/1.224 ms
  total_ms median base/cand = 3858.6/3858.3 ms
  T18_STREAMING=OK

TTFB_T18_STREAMING=OK
TTFB_VERDICT=PASS
note: (1) Flush return is attribution only; (2) real client TTFB is primary; (3) ttfb param is listed separately; not mixed.
```

客户端 TTFB 为主判定：中位 1.2155 ms（基线）→ 1.2242 ms（候选），+0.716%，在 5% 操作带内，故 TTFB 记 PASS；`Flush` 返回（1.1931 → 1.1958 ms，+0.231%）仅作归因，`ttfb` 参数（0.2160 → 0.2186 ms，+1.201%）单列，不混用。T18 首段流式交付 OK（首块 3876 B / 8388608 B，首块 ~1.22 ms vs 全程 ~3858.6/3858.3 ms），无整段缓冲回归。原始样本 `ttfb/samples.jsonl`。

### 开关关等价性八项（§8.4：PASS）

复用 `TestP3SwitchOffEquivalence`（同一受控 fixture、开关关、两树同字节测试文件 SHA-256 `5208071799b36db53773109f78d4ad6124407182c762ebce003e7f01db478a11`），并核对最终候选 HEAD；资源回收另以 §7.3 统一表独立全新子进程 `TestG5Runtime120MiBRealTCP` 采样。八项逐项采集口径、谓词与原始字段见 `equivalence.jsonl`，原始输出 `equivalence-base.json`、`equivalence-cand.json`、`equivalence-{base,cand}.log`、`equivalence-resource-{base,cand}.log`。

| # | 等价项 | 判定 |
| --- | --- | --- |
| 1 | Worker 数 | PASS |
| 2 | 任务分配 | PASS |
| 3 | 错误分类 | PASS |
| 4 | 资源回收 | PASS |
| 5 | 缓存命中与发布语义 | PASS |
| 6 | Range 响应 | PASS |
| 7 | 失败/断连语义 | PASS |
| 8 | 恢复进度一致 | PASS |

- 八项全部 PASS：Worker 数（4/4、residual 15/15）、任务分配（7 段序列逐项相等）、错误分类（5xx=failover_ok、body=true 相等）、资源回收（goroutine 6→9 两版同、FD 12→14 两版同、VmHWM 增量 12344/14180 KiB ≤64 MiB）、缓存发布（size 9437184、SHA-256 5442747d…、verified=true、blob_ok=true、断连不发布）、Range 响应（200/9437184/bytes，两版同）、失败/断连（taken=true、published=false）、恢复进度（published_size 9437184、partial_exists=false）。
- 注：P3 预核进程内多 fixture 残差为跨三组 fixture 的进程级值，不作为 §7.3 单请求回收判定；§7.3 判定采用独立子进程采样。

## 证据索引

- `PLAN-G6-FREEZE-final.txt`（采样前冻结 + 采样后 df 峰值附录）、`bench-list-{candidate,baseline}.txt`、`bin/SHA256SUMS.json`、`compile.log`
- `run_g6.py`、`analyze_g6.py`、`run_ttfb.py`、`build_equivalence.py`、`build_aa_report.py`、`build_performance_report.py`
- `aa-noise-gate.txt`、`aa/`、`diag/`
- `formal/`、`ttfb-three-metrics.txt`、`ttfb/samples.jsonl`
- `equivalence.jsonl`、`equivalence-base.json`、`equivalence-cand.json`、`equivalence-{base,cand}.log`、`equivalence-resource-{base,cand}.log`
- `summary.json`
