benchmark | 3.5.25 P50 | 3.5.26 P50 | P50增幅 | 3.5.25 P95 | 3.5.26 P95 | P95增幅 | 判定
BenchmarkLegacyPerSourceSamples300 | 20981747 | 21062690 | +0.39% | 21061811 | 21304139 | +1.15% | PASS
BenchmarkReplicaTargetsFourReplicas | 1290222 | 1289917 | -0.02% | 1290639 | 1300669 | +0.78% | PASS
## 说明
安静环境（停止所有空转容器）重跑 count=7。两版 benchmark 源码零 diff。
