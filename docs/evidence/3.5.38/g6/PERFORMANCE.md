# G6 性能对照报告（3.5.38）

- 结论：**PASS**（A/A gate: PASS；显著变慢项：0；显著变快项：0）
- 基线 commit：55aa964bef6bdacef2730e6c18cabe5b4a387034（v3.5.37）
- 候选 commit：47e48f7 (C1；HEAD 42fc904 为 docs-only)
- 冻结：g6/PLAN-G6-FREEZE.txt（r2，sha256 54ad3a78d83c5e32682a1d697971a8ef17f7a32c17288f57539f0c1a071d88d7）
- 方法：23 个 benchmark（其中 BenchmarkReplicaTargetsNoSelection 在基线与候选中同样失败：28/84 日志含该 FAIL，既有问题、不计入本次回归判定；实际有效样本 22 个），7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。

## A/A 噪声门

| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |
|---|---|---|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1014341.0 | 1010324.0 | 0.40% | 17207 | 17207 | 457 | 457 | 否 |
| BenchmarkDockerCandidates300 | 2556242.0 | 2571197.0 | 0.58% | 470753 | 470753 | 4552 | 4552 | 否 |
| BenchmarkG6CommitEndpointProbe200EP | 175859.0 | 172569.0 | 1.87% | 1976 | 1976 | 51 | 51 | 否 |
| BenchmarkG6ListDueEndpointProbes200EP | 507022.0 | 509772.0 | 0.54% | 110568 | 110568 | 1838 | 1838 | 否 |
| BenchmarkG6NodeEndpoints1EP | 128768.0 | 128840.0 | 0.06% | 5880 | 5880 | 100 | 100 | 否 |
| BenchmarkG6NodeEndpoints2EP | 138364.0 | 137015.0 | 0.97% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6OnboardNode1EP | 587815.0 | 561333.0 | 4.51% | 13038 | 13039 | 326 | 326 | 否 |
| BenchmarkG6OnboardNode8EP | 5910919.0 | 5836694.0 | 1.26% | 188043 | 188032 | 5052 | 5052 | 否 |
| BenchmarkG6RegistryCandidates10 | 492504.0 | 490622.0 | 0.38% | 23176 | 23176 | 314 | 314 | 否 |
| BenchmarkG6RoundLifecycle100 | 17243.0 | 17080.0 | 0.95% | 17584 | 17584 | 123 | 123 | 否 |
| BenchmarkG6SelectEndpoint2EP | 137425.0 | 138673.0 | 0.90% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6SetEndpointPreferred | 24477.0 | 24563.0 | 0.35% | 1760 | 1760 | 56 | 56 | 否 |
| BenchmarkHandoverRingAppendAndCompare | 3106.0 | 3104.0 | 0.06% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkLegacyPerSourceSamples300 | 21539652.0 | 21502498.0 | 0.17% | 1157520 | 1157520 | 28080 | 28080 | 否 |
| BenchmarkProbeBufferAppendAndDrain | 7044.0 | 7087.0 | 0.61% | 65527 | 65524 | 0 | 0 | 否 |
| BenchmarkRecoveryOwnedWriteChunk | 56292.0 | 55540.0 | 1.34% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkRegistryAnonymousCacheHit | 146671.0 | 147681.0 | 0.68% | 47365 | 47365 | 195 | 195 | 否 |
| BenchmarkRegistryCandidates300 | 2982392.0 | 2984096.0 | 0.06% | 473680 | 473680 | 4854 | 4854 | 否 |
| BenchmarkRegistryPrivateBypass | 178725.0 | 176901.0 | 1.02% | 65938 | 65939 | 390 | 390 | 否 |
| BenchmarkReplicaTargetsFourReplicas | 1822289.0 | 1831940.0 | 0.53% | 61298 | 61301 | 1100 | 1100 | 否 |
| BenchmarkReportOutcomeStalePath | 329.2 | 332.8 | 1.08% | 8 | 8 | 1 | 1 | 否 |
| BenchmarkStreamBodySingleSourceNoHandover | 119633.0 | 119418.0 | 0.18% | 70880 | 70880 | 78 | 78 | 否 |

## 正式对照

| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |
|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1004776.0→985856.0 | 1034089.9→1111693.9 | 17207→17207 | 457→457 | equal |
| BenchmarkDockerCandidates300 | 2572494.0→2572195.0 | 2591892.2→2586953.0 | 470753→470753 | 4552→4552 | equal |
| BenchmarkG6CommitEndpointProbe200EP | 171181.0→178271.0 | 222340.1→200073.8 | 1976→1976 | 51→51 | equal |
| BenchmarkG6ListDueEndpointProbes200EP | 507219.0→511252.0 | 510165.6→513360.2 | 110568→110568 | 1838→1838 | equal |
| BenchmarkG6NodeEndpoints1EP | 129650.0→128717.0 | 130893.3→132269.4 | 5880→5880 | 100→100 | equal |
| BenchmarkG6NodeEndpoints2EP | 137614.0→137974.0 | 139192.8→139066.9 | 7520→7520 | 121→121 | equal |
| BenchmarkG6OnboardNode1EP | 573722.0→578664.0 | 627712.8→678298.6 | 13039→13038 | 326→326 | equal |
| BenchmarkG6OnboardNode8EP | 6047468.0→5917975.0 | 6268456.7→6879783.8 | 188047→188047 | 5053→5053 | equal |
| BenchmarkG6RegistryCandidates10 | 491709.0→493295.0 | 502494.9→498378.0 | 23176→23176 | 314→314 | equal |
| BenchmarkG6RoundLifecycle100 | 17330.0→17130.0 | 17410.1→17463.5 | 17584→17584 | 123→123 | equal |
| BenchmarkG6SelectEndpoint2EP | 139717.0→137669.0 | 141084.6→139780.0 | 7520→7520 | 121→121 | equal |
| BenchmarkG6SetEndpointPreferred | 24390.0→24473.0 | 24899.3→25163.2 | 1760→1760 | 56→56 | equal |
| BenchmarkHandoverRingAppendAndCompare | 3102.0→3113.0 | 3125.1→3126.1 | 0→0 | 0→0 | equal |
| BenchmarkLegacyPerSourceSamples300 | 21554311.0→21461496.0 | 21673792.2→21806041.7 | 1157520→1157520 | 28080→28080 | equal |
| BenchmarkProbeBufferAppendAndDrain | 7050.0→6968.0 | 7317.5→7090.3 | 65525→65518 | 0→0 | equal |
| BenchmarkRecoveryOwnedWriteChunk | 55637.0→56004.0 | 56464.8→56542.6 | 0→0 | 0→0 | equal |
| BenchmarkRegistryAnonymousCacheHit | 154814.0→147929.0 | 172275.4→158520.1 | 47365→47365 | 195→195 | equal |
| BenchmarkRegistryCandidates300 | 3002399.0→2986118.0 | 3048176.3→3005928.4 | 473680→473680 | 4854→4854 | equal |
| BenchmarkRegistryPrivateBypass | 176899.0→178656.0 | 179655.3→191635.7 | 65946→65938 | 391→390 | equal |
| BenchmarkReplicaTargetsFourReplicas | 1823746.0→1841144.0 | 1843594.4→1870004.9 | 61302→61297 | 1100→1100 | equal |
| BenchmarkReportOutcomeStalePath | 330.2→330.1 | 335.9→360.3 | 8→8 | 1→1 | equal |
| BenchmarkStreamBodySingleSourceNoHandover | 120417.0→119417.0 | 124033.0→128535.0 | 70879→70880 | 78→78 | equal |


原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。
