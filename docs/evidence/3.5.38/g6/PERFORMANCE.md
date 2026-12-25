# G6 性能对照报告（3.5.38）

- 结论：**INCONCLUSIVE**（A/A gate: FAIL；显著变慢项：2；显著变快项：0）
- 基线 commit：55aa964bef6bdacef2730e6c18cabe5b4a387034（v3.5.37）
- 候选 commit：a318affba6e4acc9d2deaff56530891446f7130f
- 冻结：g6/PLAN-G6-FREEZE.txt（sha256 1c4eee6585116b66c19836a9b33e1083a4472e0f32024b6ffffff748b87be8ed）
- 方法：23 个 benchmark，7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。

## A/A 噪声门

| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |
|---|---|---|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 962740.0 | 952786.0 | 1.03% | 17208 | 17205 | 457 | 457 | 否 |
| BenchmarkDockerCandidates300 | 2573032.0 | 2564848.0 | 0.32% | 470753 | 470753 | 4552 | 4552 | 否 |
| BenchmarkG6CommitEndpointProbe200EP | 173489.0 | 193224.0 | 10.21% | 1976 | 1976 | 51 | 51 | 否 |
| BenchmarkG6ListDueEndpointProbes200EP | 507785.0 | 509660.0 | 0.37% | 110568 | 110568 | 1838 | 1838 | 否 |
| BenchmarkG6NodeEndpoints1EP | 127611.0 | 128312.0 | 0.55% | 5880 | 5880 | 100 | 100 | 否 |
| BenchmarkG6NodeEndpoints2EP | 137433.0 | 137496.0 | 0.05% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6OnboardNode1EP | 522675.0 | 529088.0 | 1.21% | 13039 | 13040 | 326 | 326 | 否 |
| BenchmarkG6OnboardNode8EP | 6329298.0 | 5931208.0 | 6.29% | 188033 | 188044 | 5052 | 5052 | 否 |
| BenchmarkG6RegistryCandidates10 | 492380.0 | 490451.0 | 0.39% | 23176 | 23176 | 314 | 314 | 否 |
| BenchmarkG6RoundLifecycle100 | 17061.0 | 17144.0 | 0.48% | 17584 | 17584 | 123 | 123 | 否 |
| BenchmarkG6SelectEndpoint2EP | 138945.0 | 138713.0 | 0.17% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6SetEndpointPreferred | 24341.0 | 24258.0 | 0.34% | 1760 | 1760 | 56 | 56 | 否 |
| BenchmarkHandoverRingAppendAndCompare | 3108.0 | 3107.0 | 0.03% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkLegacyPerSourceSamples300 | 21582665.0 | 21464741.0 | 0.55% | 1157520 | 1157520 | 28080 | 28080 | 否 |
| BenchmarkProbeBufferAppendAndDrain | 6978.0 | 6901.0 | 1.10% | 65522 | 65526 | 0 | 0 | 否 |
| BenchmarkRecoveryOwnedWriteChunk | 55620.0 | 55542.0 | 0.14% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkRegistryAnonymousCacheHit | 147288.0 | 146112.0 | 0.80% | 47365 | 47365 | 195 | 195 | 否 |
| BenchmarkRegistryCandidates300 | 3000744.0 | 2977098.0 | 0.79% | 473680 | 473680 | 4854 | 4854 | 否 |
| BenchmarkRegistryPrivateBypass | 179436.0 | 179559.0 | 0.07% | 66570 | 66570 | 404 | 404 | 否 |
| BenchmarkReplicaTargetsFourReplicas | 1819680.0 | 1829668.0 | 0.55% | 61299 | 61301 | 1100 | 1100 | 否 |
| BenchmarkReportOutcomeStalePath | 329.8 | 326.6 | 0.97% | 8 | 8 | 1 | 1 | 否 |
| BenchmarkStreamBodySingleSourceNoHandover | 122008.0 | 119936.0 | 1.70% | 70879 | 70880 | 78 | 78 | 否 |

## 正式对照

| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |
|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1003976.0→1019837.0 | 1070674.9→1198253.1 | 17208→17209 | 457→457 | equal |
| BenchmarkDockerCandidates300 | 2575782.0→2565017.0 | 2608187.8→2626016.0 | 470753→470753 | 4552→4552 | equal |
| BenchmarkG6CommitEndpointProbe200EP | 210077.0→204013.0 | 249687.2→210566.8 | 1976→1976 | 51→51 | equal |
| BenchmarkG6ListDueEndpointProbes200EP | 505093.0→508808.0 | 510520.7→522896.2 | 110568→110568 | 1838→1838 | equal |
| BenchmarkG6NodeEndpoints1EP | 127453.0→128792.0 | 128893.0→132822.1 | 5880→5880 | 100→100 | equal |
| BenchmarkG6NodeEndpoints2EP | 139622.0→137676.0 | 141803.2→139001.9 | 7520→7520 | 121→121 | equal |
| BenchmarkG6OnboardNode1EP | 543269.0→531780.0 | 561245.4→657911.3 | 13039→13040 | 326→326 | equal |
| BenchmarkG6OnboardNode8EP | 5883857.0→5822673.0 | 6049229.0→5941049.6 | 188033→188043 | 5052→5052 | equal |
| BenchmarkG6RegistryCandidates10 | 493389.0→493337.0 | 498196.9→495500.0 | 23176→23176 | 314→314 | equal |
| BenchmarkG6RoundLifecycle100 | 17200.0→17281.0 | 17444.5→17907.0 | 17584→17584 | 123→123 | equal |
| BenchmarkG6SelectEndpoint2EP | 136708.0→139344.0 | 138223.3→140558.5 | 7520→7520 | 121→121 | equal |
| BenchmarkG6SetEndpointPreferred | 24169.0→24498.0 | 24498.3→24749.2 | 1760→1760 | 56→56 | equal |
| BenchmarkHandoverRingAppendAndCompare | 3110.0→3107.0 | 3248.9→3110.7 | 0→0 | 0→0 | equal |
| BenchmarkLegacyPerSourceSamples300 | 21571838.0→21411614.0 | 21921913.7→21682317.0 | 1157520→1157520 | 28080→28080 | equal |
| BenchmarkProbeBufferAppendAndDrain | 7052.0→6964.0 | 7194.8→7007.9 | 65523→65527 | 0→0 | equal |
| BenchmarkRecoveryOwnedWriteChunk | 55679.0→55542.0 | 57473.4→56026.3 | 0→0 | 0→0 | equal |
| BenchmarkRegistryAnonymousCacheHit | 147897.0→146446.0 | 167633.6→158371.3 | 47365→47365 | 195→195 | equal |
| BenchmarkRegistryCandidates300 | 2994629.0→2992915.0 | 3012330.0→3044543.8 | 473680→473680 | 4854→4854 | equal |
| BenchmarkRegistryPrivateBypass | 176745.0→180962.0 | 203289.1→194019.1 | 65946→66570 | 391→404 | FAIL |
| BenchmarkReplicaTargetsFourReplicas | 1824286.0→1825104.0 | 1841532.0→1836409.0 | 61298→61298 | 1100→1100 | equal |
| BenchmarkReportOutcomeStalePath | 334.4→331.8 | 365.3→351.7 | 8→8 | 1→1 | equal |
| BenchmarkStreamBodySingleSourceNoHandover | 121474.0→121338.0 | 138962.8→126691.0 | 70879→70880 | 78→78 | equal |

## FAIL 明细
- BenchmarkRegistryPrivateBypass B: p_holm=0.01923 base_med=65946 cand_med=66570
- BenchmarkRegistryPrivateBypass allocs: p_holm=0.01923 base_med=391 cand_med=404

原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。
