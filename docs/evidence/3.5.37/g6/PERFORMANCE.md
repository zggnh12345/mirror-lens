# G6 性能对照结论（§8.1–8.4）

- 任务书 SHA-256: `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（未改）
- 候选 HEAD: `c33139dc9cc2006c6c083e30118a566143ea35fc`；锁基线: `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 共享 fixture SHA-256: `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`（sha256sum + cmp 逐字节一致；两树 benchmark 列表 22 项完全一致）
- 冻结环境：`GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp GOTOOLCHAIN=local`；`taskset -c 0`；同宿主/同工具链/串行；详见 `PLAN-G6-FREEZE.txt`
- 统计：Python 标准库精确 Mann–Whitney（C(14,7)=3432 标签枚举、并列 midrank）+ Holm α=0.05；P50/P95 7 样本线性插值；无 scipy 依赖
- 口径：未改口径、未删不利 benchmark、未事后加容忍；任何 FAIL/INCONCLUSIVE 均未转 PASS

## 三项结论与 G6 总判定

| 结论 | 判定 | 依据 |
| --- | --- | --- |
| ① A/A 噪声门 | **PASS** | 候选侧同字节双副本 9 项 × 7 轮全过；诊断 3 项 run1 超带按 §8.2 四步归因后整轮重跑 run2 全过 |
| ② 正式对照 9 项 | **FAIL** | 3 项触发 allocs/op 中位相同门槛 + B/op 中位差 ≤1% + 单侧 MW/Holm 显著退化 |
| ③ 诊断 + TTFB + 等价性 | **FAIL** | 诊断 3/3 PASS 且绝对预算全过；§8.4 开关关等价性 8/8 PASS；TTFB 客户端主判定 +5.021%（越过 5% 操作带）→ FAIL |
| **G6 总判定** | **FAIL** | ②③ FAIL；不得改口径转 PASS |

## ① A/A 噪声门（PASS）

`go test -c` 编译候选三包后复制为 `cand-a-*.test` / `cand-b-*.test`，sha256 一致且 cmp 逐字节一致（`bin/SHA256SUMS.json`）。9 项 × 7 轮交错、奇偶轮换序、ns/op 双侧精确 MW + Holm α=0.05，P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同，全部 9/9 通过。明细见 `aa-noise-gate.txt`、`aa/raw.log`、`aa/samples.jsonl`。

诊断 3 项候选侧 A/A：run1 中 `BenchmarkHandoverRingAppendAndCompare` ns/op 双侧 MW p=0.01282（Holm 0.03846 <0.05），由 R1 a=3291 ns/op 单次预热离群驱动；按 §8.2 四步归因（环境逐字一致→非末轮共同漂移→纯内存基准无夹具饱和→整轮重跑，不补单场景不挑绿）后对全部 3 项 × 7 轮 × 2 副本执行一次整轮重跑，run2 三项 Holm p=1.0000 且数值门槛全过。证据 `aa/diag-aa-attribution.txt`、`diag/run1/`、`diag/run2/`。

## ② 正式对照 9 项（FAIL）

基线/候选交错 7 轮、奇偶轮换序，每轮每项各 1 样本（共 126 样本），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`；编译二进制调用附加 `-test.run=^$` 仅跳过单测，不改变 benchmark 口径。三指标单侧「候选更慢」精确 MW + Holm（27 检验），与数值门槛取或触发即 FAIL。原始样本：`formal/raw.log`、`formal/samples.jsonl`、`formal/<benchmark>.jsonl`。

| benchmark | ns P50 cand/base | rel% | B med cand/base | rel% | allocs c/b | 判定 |
| --- | --- | --- | --- | --- | --- | --- |
| BenchmarkAddSourceHostG6 | 921814 / 921985 | -0.019% | 17210 / 17210 | +0.0000% | 457 / 457 | PASS |
| BenchmarkDockerCandidates300 | 2577162 / 2560944 | +0.633% | 470753 / 470753 | +0.0000% | 4552 / 4552 | PASS |
| BenchmarkLegacyPerSourceSamples300 | 21307781 / 21340786 | -0.155% | 1157521 / 1157521 | +0.0000% | 28080 / 28080 | PASS |
| BenchmarkRegistryCandidates300 | 2979388 / 2983999 | -0.155% | 473680 / 473680 | +0.0000% | 4854 / 4854 | PASS |
| BenchmarkRegistryAnonymousCacheHit | 144871 / 148693 | -2.570% | 47685 / 47365 | +0.6756% | 196 / 195 | FAIL |
| BenchmarkRegistryPrivateBypass | 175034 / 172636 | +1.389% | 66265 / 65945 | +0.4853% | 392 / 391 | FAIL |
| BenchmarkReplicaTargetsFourReplicas | 1833964 / 1835207 | -0.068% | 61299 / 61298 | +0.0016% | 1100 / 1100 | PASS |
| BenchmarkG6RoundLifecycle100 | 17311 / 17291 | +0.116% | 17584 / 17584 | +0.0000% | 123 / 123 | PASS |
| BenchmarkStreamBodySingleSourceNoHandover | 122444 / 117541 | +4.171% | 71625 / 70881 | +1.0496% | 93 / 78 | FAIL |

FAIL 明细（三项均在 A/A 带内，故为候选相对基线的真实分配退化，不是测量噪声）：
- `BenchmarkRegistryAnonymousCacheHit`：allocs/op 中位 196 vs 195（单侧 MW p=0.000291，Holm p=0.007867）；B/op 中位差 +0.6756%（超 1% 门槛；Holm p=0.007867）；ns/op P50 相对差 -2.570%（Holm p=1.0000）。
- `BenchmarkRegistryPrivateBypass`：allocs/op 中位 392 vs 391（单侧 MW p=0.000291，Holm p=0.007867）；B/op 中位差 +0.4853%（超 1% 门槛；Holm p=0.007867）；ns/op P50 相对差 +1.389%（Holm p=1.0000）。
- `BenchmarkStreamBodySingleSourceNoHandover`：allocs/op 中位 93 vs 78（单侧 MW p=0.000291，Holm p=0.007867）；B/op 中位差 +1.0496%（超 1% 门槛；Holm p=0.007867）；ns/op P50 相对差 +4.171%（Holm p=1.0000）。
- `BenchmarkStreamBodySingleSourceNoHandover` 开关关路径 ns/op P50 +4.171%（未越 5% 数值门槛、ns/op MW 不显著）但 allocs/op 78→93、B/op +1.0496%，单源零退化要求「不得显著变慢或增分配」不满足。
- 点估计变好（如 `BenchmarkRegistryAnonymousCacheHit` ns/op −2.570%）不写为提升。

## ③ 诊断集、TTFB 三指标与开关关等价性

### 诊断集 3 项（候选侧 A/A + 绝对预算：PASS）

| benchmark | 预算 ns/B/allocs | 14 样本最大 ns/B/allocs | A/A Holm p | 判定 |
| --- | --- | --- | --- | --- |
| `BenchmarkRecoveryOwnedWriteChunk` | ≤120000 / ≤1024 / ≤2 | 55766 / 0 / 0 | 1.0000 | PASS |
| `BenchmarkHandoverRingAppendAndCompare` | ≤10000 / ≤1024 / ≤2 | 3321 / 0 / 0 | 1.0000 | PASS |
| `BenchmarkProbeBufferAppendAndDrain` | ≤20000 / ≤131072 / ≤2 | 7632 / 65535 / 0 | 1.0000 | PASS |

### TTFB 三指标（§8.3：FAIL）

冷缓存 MISS（每轮全新 temp DB+cache，`cache_hit=0`，`X-ML-Cache=BYPASS`）、同源同文件（8 MiB，SHA-256 `6eb55bb2a50540c6784574cff6e1a501534cd74771b2603723844523cb49cf11`）、同机同配置交错配对 4 轮（每变体 4 次 ≥3，取中位）。

```
G6 §8.3 TTFB THREE METRICS (cold-cache MISS, same file, same host, interleaved pairs)
upstream: 8 MiB fixed body, 64KiB chunks, 30ms inter-chunk delay; MaxBytes=1MiB forces streaming
cold cache: fresh temp DB+cache dir per run; cache_header=BYPASS; cache_hit max=0
pairs: 4 (base,cand) / (cand,base) / (base,cand) / (cand,base); 4 samples per variant >= 3 required
body SHA-256 (both variants, all runs): 6eb55bb2a50540c6784574cff6e1a501534cd74771b2603723844523cb49cf11

(1) Handler->Flush return [attribution only]
  baseline median = 1.1865 ms   samples = [1.1905, 1.1825, 1.2314, 1.1194]
  candidate median = 1.2450 ms  samples = [1.2662, 1.3137, 1.2238, 1.1575]
  candidate - baseline = +4.930% (negative = candidate faster; small point differences are not claimed as improvements)
(2) real client TTFB [PRIMARY]
  baseline median = 1.2092 ms   samples = [1.2144, 1.2041, 1.2566, 1.1453]
  candidate median = 1.2700 ms  samples = [1.2947, 1.3393, 1.2452, 1.1784]
  candidate - baseline = +5.021% (negative = candidate faster; small point differences are not claimed as improvements)
(3) existing ttfb param upstreamRequestFrom [separate]
  baseline median = 0.2199 ms   samples = [0.2278, 0.2159, 0.2239, 0.2075]
  candidate median = 0.2237 ms  samples = [0.2242, 0.2567, 0.2233, 0.2098]
  candidate - baseline = +1.728% (negative = candidate faster; small point differences are not claimed as improvements)

T18 first-segment streaming (no full-buffer regression):
  first_chunk_bytes min/max = 3876/3876 of 8388608 bytes
  first_chunk_client_ms median base/cand = 1.209/1.270 ms
  total_ms median base/cand = 3859.3/3858.7 ms
  T18_STREAMING=OK

TTFB_T18_STREAMING=OK
TTFB_VERDICT=FAIL
note: (1) Flush return is attribution only; (2) real client TTFB is primary; (3) ttfb param is listed separately; not mixed.
```

客户端 TTFB 为主判定，中位 1.2092 ms（基线）→ 1.2700 ms（候选），+5.021%（+0.061 ms），越过 §8.2 引用的 5% 操作带，故 TTFB 记 FAIL；`Flush` 返回（+4.930%）仅作归因，`ttfb` 参数（+1.728%）单列，不混用。T18 首段流式交付 OK（首块 3876 B / 8388608 B，首块 ~1.2 ms vs 全程 ~3859 ms），无整段缓冲回归。原始样本 `ttfb/samples.jsonl`。

### 开关关等价性八项（§8.4：PASS）

复用 `TestP3SwitchOffEquivalence`（同一受控 fixture、开关关、两树同字节测试文件 SHA-256 `5208071799b36db53773109f78d4ad6124407182c762ebce003e7f01db478a11`），并核对最终候选 HEAD；资源回收另以 §7.3 统一表独立全新子进程 `TestG5Runtime120MiBRealTCP` 采样。八项逐项采集口径、谓词与原始字段见 `equivalence.jsonl`，原始输出 `equivalence-base.json`、`equivalence-cand.json`、`equivalence-resource-{base,cand}.log`。

- 八项全部 PASS：Worker 数（4/4、residual 15/15）、任务分配（7 段序列逐项相等）、错误分类（5xx=failover_ok、body=true 相等；注入集为 5xx 与断连）、资源回收（goroutine 6→9 两版同、FD 12→14 两版同、VmHWM 增量 15772/12400 KiB ≤64 MiB）、缓存发布（size 9437184、SHA-256 5442747d…、verified=true、blob_ok=true、断连不发布）、Range 响应（200/9437184/bytes，两版同）、失败/断连（taken=true、published=false）、恢复进度（published_size 9437184、partial_exists=false）。
- 注：P3 预核进程内多 fixture 残差（goroutines_delta=15、fd_delta=10）为跨三组 fixture 的进程级值，不作为 §7.3 单请求回收判定；§7.3 判定采用独立子进程采样。

## 证据索引

- `PLAN-G6-FREEZE.txt`（采样前冻结 + 采样后 df 峰值附录）、`bench-list-{candidate,baseline}.txt`、`bin/SHA256SUMS.json`
- `run_g6.py`、`analyze_g6.py`、`run_ttfb.py`、`build_equivalence.py`、`build_aa_report.py`、`build_performance_report.py`
- `aa-noise-gate.txt`、`aa/`、`aa/diag-aa-attribution.txt`、`diag/run1/`、`diag/run2/`
- `formal/`、`diag/`、`ttfb-three-metrics.txt`、`ttfb/samples.jsonl`
- `equivalence.jsonl`、`equivalence-base.json`、`equivalence-cand.json`、`equivalence-resource-{base,cand}.log`
- `summary.json`
