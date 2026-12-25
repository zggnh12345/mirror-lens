# G6 性能对照报告（3.5.38）

- 结论：**INCONCLUSIVE**（A/A gate: FAIL；显著变慢项：0；显著变快项：0）
- 基线 commit：42fc9042a108cd9f399fecfdc224c8613a9d4e86（v3.5.38）
- 候选 commit：3.5.39 candidate HEAD（见 PLAN-G6-FREEZE.txt）
- 冻结：g6/PLAN-G6-FREEZE.txt（sha256 79609cbc64858ecfc26987e4e7e2423184fb6b49f4d248bccb7a6b00fa63031e）
- 方法：25 个 benchmark（其中 BenchmarkReplicaTargetsNoSelection 在基线与候选中同样失败，既有问题、不计入本次回归判定；实际有效样本以 results.json 为准），7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。

## A/A 噪声门

| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |
|---|---|---|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1018669.0 | 1087828.0 | 6.36% | 17206 | 17206 | 457 | 457 | 否 |
| BenchmarkDockerCandidates300 | 2542967.0 | 2523317.0 | 0.77% | 470753 | 470753 | 4552 | 4552 | 否 |
| BenchmarkG6CommitEndpointProbe200EP | 170017.0 | 178936.0 | 4.98% | 1976 | 1976 | 51 | 51 | 否 |
| BenchmarkG6ListDueEndpointProbes200EP | 503229.0 | 501693.0 | 0.31% | 110568 | 110568 | 1838 | 1838 | 否 |
| BenchmarkG6NodeEndpoints1EP | 128594.0 | 130649.0 | 1.57% | 5880 | 5880 | 100 | 100 | 否 |
| BenchmarkG6NodeEndpoints2EP | 137218.0 | 138142.0 | 0.67% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6OnboardNode1EP | 547737.0 | 541473.0 | 1.14% | 13039 | 13040 | 326 | 326 | 否 |
| BenchmarkG6OnboardNode8EP | 6029869.0 | 6238258.0 | 3.34% | 188038 | 188041 | 5052 | 5052 | 否 |
| BenchmarkG6RegistryCandidates10 | 487913.0 | 493014.0 | 1.03% | 23176 | 23176 | 314 | 314 | 否 |
| BenchmarkG6RoundLifecycle100 | 17213.0 | 17169.0 | 0.26% | 17584 | 17584 | 123 | 123 | 否 |
| BenchmarkG6SelectEndpoint2EP | 139124.0 | 138204.0 | 0.66% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6SetEndpointPreferred | 24158.0 | 24349.0 | 0.78% | 1760 | 1760 | 56 | 56 | 否 |
| BenchmarkHandoverRingAppendAndCompare | 3106.0 | 3101.0 | 0.16% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkLegacyPerSourceSamples300 | 21553880.0 | 21509062.0 | 0.21% | 1157521 | 1157521 | 28080 | 28080 | 否 |
| BenchmarkProbeBufferAppendAndDrain | 6990.0 | 7050.0 | 0.85% | 65522 | 65530 | 0 | 0 | 否 |
| BenchmarkRecoveryOwnedWriteChunk | 55572.0 | 55785.0 | 0.38% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkRegistryAnonymousCacheHit | 147062.0 | 144366.0 | 1.83% | 47365 | 47365 | 195 | 195 | 否 |
| BenchmarkRegistryCandidates300 | 2966476.0 | 2960325.0 | 0.21% | 473680 | 473680 | 4854 | 4854 | 否 |
| BenchmarkRegistryPrivateBypass | 180701.0 | 179987.0 | 0.40% | 65939 | 65939 | 390 | 390 | 否 |
| BenchmarkReplicaTargetsFourReplicas | 1828054.0 | 1840041.0 | 0.65% | 61298 | 61301 | 1100 | 1100 | 否 |
| BenchmarkReportOutcomeStalePath | 330.6 | 330.6 | 0.00% | 8 | 8 | 1 | 1 | 否 |
| BenchmarkSourceCandidatesOldAPI | 14.8 | 14.9 | 0.20% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkSourceResultOldAPI | 51.0 | 51.0 | 0.10% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkStreamBodySingleSourceNoHandover | 121542.0 | 120616.0 | 0.76% | 70879 | 70880 | 78 | 78 | 否 |

## 正式对照

| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |
|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 986148.0→994914.0 | 1022583.5→1214376.7 | 17207→17203 | 457→456 | equal |
| BenchmarkDockerCandidates300 | 2576005.0→2533226.0 | 2584386.3→2570934.0 | 470753→470753 | 4552→4552 | equal |
| BenchmarkG6CommitEndpointProbe200EP | 180137.0→183175.0 | 190682.9→232149.7 | 1976→1976 | 51→51 | equal |
| BenchmarkG6ListDueEndpointProbes200EP | 507846.0→503440.0 | 518635.1→510175.2 | 110568→110568 | 1838→1838 | equal |
| BenchmarkG6NodeEndpoints1EP | 127815.0→128760.0 | 131021.5→130949.8 | 5880→5880 | 100→100 | equal |
| BenchmarkG6NodeEndpoints2EP | 137776.0→137350.0 | 139676.8→139682.4 | 7520→7520 | 121→121 | equal |
| BenchmarkG6OnboardNode1EP | 536666.0→552020.0 | 616039.8→677040.3 | 13038→13037 | 326→326 | equal |
| BenchmarkG6OnboardNode8EP | 6258877.0→6049280.0 | 7150017.5→6310484.1 | 188047→188047 | 5052→5053 | equal |
| BenchmarkG6RegistryCandidates10 | 490161.0→489619.0 | 498320.2→506507.6 | 23176→23176 | 314→314 | equal |
| BenchmarkG6RoundLifecycle100 | 17310.0→17101.0 | 18340.5→17268.0 | 17584→17584 | 123→123 | equal |
| BenchmarkG6SelectEndpoint2EP | 138065.0→137144.0 | 140626.5→139231.1 | 7520→7520 | 121→121 | equal |
| BenchmarkG6SetEndpointPreferred | 24462.0→24272.0 | 24821.0→24477.9 | 1760→1760 | 56→56 | equal |
| BenchmarkHandoverRingAppendAndCompare | 3101.0→3104.0 | 3122.4→3125.5 | 0→0 | 0→0 | equal |
| BenchmarkLegacyPerSourceSamples300 | 21705640.0→21574729.0 | 21932083.8→21606690.2 | 1157520→1157521 | 28080→28080 | equal |
| BenchmarkProbeBufferAppendAndDrain | 6964.0→7007.0 | 7177.2→7133.9 | 65519→65520 | 0→0 | equal |
| BenchmarkRecoveryOwnedWriteChunk | 55326.0→55509.0 | 56152.0→56532.7 | 0→0 | 0→0 | equal |
| BenchmarkRegistryAnonymousCacheHit | 144684.0→143690.0 | 145730.1→162768.7 | 47365→47365 | 195→195 | equal |
| BenchmarkRegistryCandidates300 | 2984502.0→2963098.0 | 3004465.3→2976639.3 | 473680→473680 | 4854→4854 | equal |
| BenchmarkRegistryPrivateBypass | 177143.0→177382.0 | 178426.8→202838.8 | 65939→65939 | 390→390 | equal |
| BenchmarkReplicaTargetsFourReplicas | 1818487.0→1824493.0 | 1841578.3→1838065.0 | 61298→61300 | 1100→1100 | equal |
| BenchmarkReportOutcomeStalePath | 326.2→329.9 | 339.0→332.7 | 8→8 | 1→1 | equal |
| BenchmarkSourceCandidatesOldAPI | 14.9→14.9 | 14.9→15.1 | 0→0 | 0→0 | equal |
| BenchmarkSourceResultOldAPI | 50.2→50.9 | 52.0→51.1 | 0→0 | 0→0 | equal |
| BenchmarkStreamBodySingleSourceNoHandover | 121002.0→120673.0 | 127433.5→135113.6 | 70880→70880 | 78→78 | equal |


原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。
