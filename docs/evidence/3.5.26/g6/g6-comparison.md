benchmark | 3.5.25 P50(ns) | 3.5.26 P50(ns) | P50增幅 | 3.5.25 P95(ns) | 3.5.26 P95(ns) | P95增幅 | 判定
BenchmarkAddSourceHostG6 | 757395 | 664238 | -12.30% | 844971 | 679271 | -19.61% | PASS
BenchmarkDockerCandidates300 | 1961606 | 1651497 | -15.81% | 2653687 | 1653877 | -37.68% | PASS
BenchmarkLegacyPerSourceSamples300 | 21325836 | 27616280 | +29.50% | 21639687 | 31047806 | +43.48% | REGRESSION
BenchmarkRegistryAnonymousCacheHit | 251118 | 156259 | -37.77% | 318050 | 171223 | -46.16% | PASS
BenchmarkRegistryCandidates300 | 2382505 | 1977671 | -16.99% | 2650616 | 2051980 | -22.58% | PASS
BenchmarkRegistryPrivateBypass | 606084 | 540534 | -10.82% | 709753 | 603195 | -15.01% | PASS
BenchmarkReplicaTargetsFourReplicas | 1328655 | 1524150 | +14.71% | 1332476 | 1541136 | +15.66% | REGRESSION
