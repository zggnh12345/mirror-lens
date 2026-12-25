# G6 性能对照报告（3.5.38）

- 结论：**INCONCLUSIVE**（A/A gate: FAIL；显著变慢项：0；显著变快项：0）
- 基线 commit：42fc9042a108cd9f399fecfdc224c8613a9d4e86（v3.5.38）
- 候选 commit：3.5.39 candidate HEAD（见 PLAN-G6-FREEZE.txt）
- 冻结：g6/PLAN-G6-FREEZE.txt（sha256 79609cbc64858ecfc26987e4e7e2423184fb6b49f4d248bccb7a6b00fa63031e）
- 方法：25 个 benchmark（其中 BenchmarkReplicaTargetsNoSelection 在基线与候选中同样失败，既有问题、不计入本次回归判定；实际有效样本以 results.json 为准），7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。

## A/A 噪声门

| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |
|---|---|---|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 1003439.0 | 1020559.0 | 1.68% | 17206 | 17207 | 457 | 457 | 否 |
| BenchmarkDockerCandidates300 | 2531074.0 | 2539744.0 | 0.34% | 470753 | 470753 | 4552 | 4552 | 否 |
| BenchmarkG6CommitEndpointProbe200EP | 184823.0 | 179884.0 | 2.67% | 1976 | 1976 | 51 | 51 | 否 |
| BenchmarkG6ListDueEndpointProbes200EP | 505658.0 | 505436.0 | 0.04% | 110568 | 110568 | 1838 | 1838 | 否 |
| BenchmarkG6NodeEndpoints1EP | 128207.0 | 127826.0 | 0.30% | 5880 | 5880 | 100 | 100 | 否 |
| BenchmarkG6NodeEndpoints2EP | 138045.0 | 137630.0 | 0.30% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6OnboardNode1EP | 555190.0 | 592441.0 | 6.29% | 13038 | 13038 | 326 | 326 | 否 |
| BenchmarkG6OnboardNode8EP | 5969064.0 | 5949750.0 | 0.32% | 188034 | 188040 | 5051 | 5052 | 否 |
| BenchmarkG6RegistryCandidates10 | 490162.0 | 490608.0 | 0.09% | 23176 | 23177 | 314 | 314 | 否 |
| BenchmarkG6RoundLifecycle100 | 17287.0 | 17241.0 | 0.27% | 17584 | 17584 | 123 | 123 | 否 |
| BenchmarkG6SelectEndpoint2EP | 138467.0 | 137569.0 | 0.65% | 7520 | 7520 | 121 | 121 | 否 |
| BenchmarkG6SetEndpointPreferred | 24205.0 | 24183.0 | 0.09% | 1760 | 1760 | 56 | 56 | 否 |
| BenchmarkHandoverRingAppendAndCompare | 3099.0 | 3098.0 | 0.03% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkLegacyPerSourceSamples300 | 21646417.0 | 21518416.0 | 0.59% | 1157520 | 1157520 | 28080 | 28080 | 否 |
| BenchmarkProbeBufferAppendAndDrain | 6984.0 | 7002.0 | 0.26% | 65522 | 65522 | 0 | 0 | 否 |
| BenchmarkRecoveryOwnedWriteChunk | 55387.0 | 55648.0 | 0.47% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkRegistryAnonymousCacheHit | 146423.0 | 149747.0 | 2.22% | 47365 | 47365 | 195 | 195 | 否 |
| BenchmarkRegistryCandidates300 | 2957066.0 | 2959851.0 | 0.09% | 473680 | 473680 | 4854 | 4854 | 否 |
| BenchmarkRegistryPrivateBypass | 188937.0 | 180020.0 | 4.72% | 65939 | 65939 | 390 | 390 | 否 |
| BenchmarkReplicaTargetsFourReplicas | 1822481.0 | 1807874.0 | 0.80% | 61300 | 61300 | 1100 | 1100 | 否 |
| BenchmarkReportOutcomeStalePath | 331.4 | 328.5 | 0.88% | 8 | 8 | 1 | 1 | 否 |
| BenchmarkSourceCandidatesOldAPI | 15.0 | 14.9 | 0.60% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkSourceResultOldAPI | 51.0 | 51.0 | 0.08% | 0 | 0 | 0 | 0 | 否 |
| BenchmarkStreamBodySingleSourceNoHandover | 121110.0 | 122577.0 | 1.20% | 70880 | 70880 | 78 | 78 | 否 |

## 正式对照

| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |
|---|---|---|---|---|---|
| BenchmarkAddSourceHostG6 | 998510.0→977301.0 | 1393861.9→1223170.6 | 17207→17207 | 457→457 | equal |
| BenchmarkDockerCandidates300 | 2577381.0→2534723.0 | 2596393.3→2580076.0 | 470753→470753 | 4552→4552 | equal |
| BenchmarkG6CommitEndpointProbe200EP | 183892.0→175735.0 | 281170.7→288150.2 | 1976→1976 | 51→51 | equal |
| BenchmarkG6ListDueEndpointProbes200EP | 511064.0→501931.0 | 526465.0→507357.2 | 110568→110568 | 1838→1838 | equal |
| BenchmarkG6NodeEndpoints1EP | 129958.0→129350.0 | 131055.7→131310.0 | 5880→5880 | 100→100 | equal |
| BenchmarkG6NodeEndpoints2EP | 138509.0→138229.0 | 140639.2→138967.9 | 7520→7520 | 121→121 | equal |
| BenchmarkG6OnboardNode1EP | 577948.0→566585.0 | 876183.9→1206366.8 | 13039→13038 | 326→326 | equal |
| BenchmarkG6OnboardNode8EP | 6319880.0→6409148.0 | 10040584.6→8705914.4 | 188045→188048 | 5052→5053 | equal |
| BenchmarkG6RegistryCandidates10 | 492959.0→487006.0 | 510896.7→504429.1 | 23176→23176 | 314→314 | equal |
| BenchmarkG6RoundLifecycle100 | 17158.0→17179.0 | 17489.7→17351.8 | 17584→17584 | 123→123 | equal |
| BenchmarkG6SelectEndpoint2EP | 137697.0→139911.0 | 139277.2→141395.2 | 7520→7520 | 121→121 | equal |
| BenchmarkG6SetEndpointPreferred | 24463.0→24272.0 | 24640.3→24695.4 | 1760→1760 | 56→56 | equal |
| BenchmarkHandoverRingAppendAndCompare | 3120.0→3097.0 | 3132.2→3122.6 | 0→0 | 0→0 | equal |
| BenchmarkLegacyPerSourceSamples300 | 21426728.0→21556188.0 | 21625674.6→21716527.2 | 1157520→1157520 | 28080→28080 | equal |
| BenchmarkProbeBufferAppendAndDrain | 7137.0→6988.0 | 7398.7→7068.9 | 65521→65520 | 0→0 | equal |
| BenchmarkRecoveryOwnedWriteChunk | 56167.0→55329.0 | 56442.8→55850.1 | 0→0 | 0→0 | equal |
| BenchmarkRegistryAnonymousCacheHit | 162833.0→148804.0 | 237423.1→165604.7 | 47365→47365 | 195→195 | equal |
| BenchmarkRegistryCandidates300 | 2984754.0→2965018.0 | 3021937.3→2982390.1 | 473680→473680 | 4854→4854 | equal |
| BenchmarkRegistryPrivateBypass | 178550.0→182081.0 | 198184.9→208936.3 | 65939→65938 | 390→390 | equal |
| BenchmarkReplicaTargetsFourReplicas | 1825778.0→1831787.0 | 1832534.5→1851327.7 | 61299→61299 | 1100→1100 | equal |
| BenchmarkReportOutcomeStalePath | 326.2→329.5 | 333.3→333.8 | 8→8 | 1→1 | equal |
| BenchmarkSourceCandidatesOldAPI | 14.9→14.9 | 14.9→15.3 | 0→0 | 0→0 | equal |
| BenchmarkSourceResultOldAPI | 49.9→51.2 | 50.7→51.3 | 0→0 | 0→0 | equal |
| BenchmarkStreamBodySingleSourceNoHandover | 121955.0→124749.0 | 144505.8→144919.2 | 70880→70880 | 78→78 | equal |


原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。
