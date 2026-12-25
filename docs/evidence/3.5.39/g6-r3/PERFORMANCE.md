# G6 性能对照报告（3.5.38）

- 结论：**INCONCLUSIVE**（A/A gate: FAIL；显著变慢项：1；显著变快项：0）
- 基线 commit：42fc9042a108cd9f399fecfdc224c8613a9d4e86（v3.5.38）
- 候选 commit：3.5.39 candidate HEAD（见 PLAN-G6-FREEZE.txt）
- 冻结：g6/PLAN-G6-FREEZE.txt（sha256 79609cbc64858ecfc26987e4e7e2423184fb6b49f4d248bccb7a6b00fa63031e）
- 方法：25 个 benchmark（其中 BenchmarkReplicaTargetsNoSelection 在基线与候选中同样失败，既有问题、不计入本次回归判定；实际有效样本以 results.json 为准），7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。

## A/A 噪声门

| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |
|---|---|---|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1019699.0 | 970745.0 | 4.80% | 17206 | 17201 | 457 | 456 | 否 |
| BenchmarkDockerCandidates300 | 2531352.0 | 2528522.0 | 0.11% | 470753 | 470753 | 4552 | 4552 | 否 |
| BenchmarkG6CommitEndpointProbe200EP | 181314.0 | 180476.0 | 0.46% | 1976 | 1976 | 51 | 51 | 否 |
| BenchmarkG6ListDueEndpointProbes200EP | 503251.0 | 502422.0 | 0.16% | 110568 | 110568 | 1838 | 1838 | 否 |
| BenchmarkG6NodeEndpoints1EP | 128858.0 | 130804.0 | 1.49% | 5880 | 5880 | 100 | 100 | 否 |
| BenchmarkG6NodeEndpoints2EP | 138975.0 | 138020.0 | 0.69% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6OnboardNode1EP | 545335.0 | 578583.0 | 5.75% | 13039 | 13038 | 326 | 326 | 否 |
| BenchmarkG6OnboardNode8EP | 5771157.0 | 6078533.0 | 5.06% | 188047 | 188033 | 5053 | 5052 | 否 |
| BenchmarkG6RegistryCandidates10 | 488872.0 | 486903.0 | 0.40% | 23176 | 23176 | 314 | 314 | 否 |
| BenchmarkG6RoundLifecycle100 | 17295.0 | 17077.0 | 1.26% | 17584 | 17584 | 123 | 123 | 否 |
| BenchmarkG6SelectEndpoint2EP | 138728.0 | 139196.0 | 0.34% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6SetEndpointPreferred | 24291.0 | 24284.0 | 0.03% | 1760 | 1760 | 56 | 56 | 否 |
| BenchmarkHandoverRingAppendAndCompare | 3105.0 | 3103.0 | 0.06% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkLegacyPerSourceSamples300 | 21714911.0 | 21668677.0 | 0.21% | 1157521 | 1157520 | 28080 | 28080 | 否 |
| BenchmarkProbeBufferAppendAndDrain | 6984.0 | 7061.0 | 1.09% | 65518 | 65522 | 0 | 0 | 否 |
| BenchmarkRecoveryOwnedWriteChunk | 55415.0 | 55461.0 | 0.08% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkRegistryAnonymousCacheHit | 148709.0 | 153164.0 | 2.91% | 47365 | 47365 | 195 | 195 | 否 |
| BenchmarkRegistryCandidates300 | 2960967.0 | 2958766.0 | 0.07% | 473680 | 473680 | 4854 | 4854 | 否 |
| BenchmarkRegistryPrivateBypass | 180221.0 | 179643.0 | 0.32% | 65938 | 65939 | 390 | 390 | 否 |
| BenchmarkReplicaTargetsFourReplicas | 1836174.0 | 1827260.0 | 0.49% | 61299 | 61298 | 1100 | 1100 | 否 |
| BenchmarkReportOutcomeStalePath | 311.3 | 329.1 | 5.41% | 8 | 8 | 1 | 1 | 否 |
| BenchmarkSourceCandidatesOldAPI | 14.9 | 14.9 | 0.20% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkSourceResultOldAPI | 51.1 | 50.7 | 0.72% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkStreamBodySingleSourceNoHandover | 120067.0 | 123009.0 | 2.39% | 70880 | 70880 | 78 | 78 | 否 |

## 正式对照

| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |
|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1004110.0→998435.0 | 1187668.7→1194332.7 | 17205→17207 | 457→457 | equal |
| BenchmarkDockerCandidates300 | 2564767.0→2539464.0 | 2591439.9→2559111.0 | 470753→470753 | 4552→4552 | equal |
| BenchmarkG6CommitEndpointProbe200EP | 165773.0→181193.0 | 201794.5→228515.4 | 1976→1976 | 51→51 | equal |
| BenchmarkG6ListDueEndpointProbes200EP | 511220.0→503864.0 | 516506.1→511042.9 | 110568→110568 | 1838→1838 | equal |
| BenchmarkG6NodeEndpoints1EP | 128944.0→128845.0 | 129563.2→130549.9 | 5880→5880 | 100→100 | equal |
| BenchmarkG6NodeEndpoints2EP | 138501.0→137391.0 | 140320.6→139357.5 | 7520→7520 | 121→121 | equal |
| BenchmarkG6OnboardNode1EP | 596200.0→555865.0 | 640654.4→576243.6 | 13040→13039 | 326→326 | equal |
| BenchmarkG6OnboardNode8EP | 5857880.0→6003861.0 | 6281758.0→7423998.0 | 188034→188047 | 5052→5053 | equal |
| BenchmarkG6RegistryCandidates10 | 490319.0→488609.0 | 496469.5→493524.5 | 23176→23176 | 314→314 | equal |
| BenchmarkG6RoundLifecycle100 | 17193.0→17120.0 | 17482.3→17366.7 | 17584→17584 | 123→123 | equal |
| BenchmarkG6SelectEndpoint2EP | 137246.0→139032.0 | 139376.7→140167.2 | 7520→7520 | 121→121 | equal |
| BenchmarkG6SetEndpointPreferred | 24529.0→24238.0 | 24574.4→24646.2 | 1760→1760 | 56→56 | equal |
| BenchmarkHandoverRingAppendAndCompare | 3105.0→3111.0 | 3246.7→3128.1 | 0→0 | 0→0 | equal |
| BenchmarkLegacyPerSourceSamples300 | 21486455.0→21541192.0 | 21844640.0→21717481.4 | 1157520→1157520 | 28080→28080 | equal |
| BenchmarkProbeBufferAppendAndDrain | 7001.0→7042.0 | 7093.9→7114.3 | 65528→65526 | 0→0 | equal |
| BenchmarkRecoveryOwnedWriteChunk | 55563.0→55441.0 | 56638.3→56645.9 | 0→0 | 0→0 | equal |
| BenchmarkRegistryAnonymousCacheHit | 146966.0→153826.0 | 178357.4→180557.7 | 47365→47365 | 195→195 | equal |
| BenchmarkRegistryCandidates300 | 2999036.0→2961815.0 | 3043473.7→3004031.9 | 473680→473680 | 4854→4854 | equal |
| BenchmarkRegistryPrivateBypass | 178080.0→179458.0 | 191584.2→193378.0 | 65939→65939 | 390→390 | equal |
| BenchmarkReplicaTargetsFourReplicas | 1843893.0→1832477.0 | 1866472.0→1855273.9 | 61300→61301 | 1100→1100 | equal |
| BenchmarkReportOutcomeStalePath | 329.0→327.8 | 345.5→333.3 | 8→8 | 1→1 | equal |
| BenchmarkSourceCandidatesOldAPI | 14.9→14.9 | 15.2→15.1 | 0→0 | 0→0 | equal |
| BenchmarkSourceResultOldAPI | 49.6→51.0 | 50.5→51.6 | 0→0 | 0→0 | FAIL |
| BenchmarkStreamBodySingleSourceNoHandover | 118630.0→120541.0 | 123300.4→136582.8 | 70880→70880 | 78→78 | equal |

## FAIL 明细
- BenchmarkSourceResultOldAPI ns: p_holm=0.02098 base_med=49.59 cand_med=51.01

原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。
