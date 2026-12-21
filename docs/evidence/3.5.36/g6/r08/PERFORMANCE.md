# G6 R0.8 性能门禁报告

- 任务书：`docs/3.5.36-unattended-delivery-R0.8.md` SHA-256 `23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960`
- 冻结记录：`g6/r08/PLAN-G6-FREEZE-R0.8.txt`
- 代码基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`；候选代码提交 `c006448459e07c20e4332d98cbba8fbbee5cb7f9`（当前 HEAD `554f1783ff0deca79e71264cb24af479e1ab8d3b`；期间仅 docs 提交）
- 环境：`TMPDIR=/dev/shm`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`、go1.27.3 linux/amd64；串行执行
- 采样：A/A 每侧 7 轮（同字节双份副本），诊断 7 轮，正式对照 7 轮；`/dev/shm` 全程峰值 Used=272 KiB / 64 MiB，无 ENOSPC（`df-log.jsonl` 140 条）

## 结果

- A/A base：**PASS**（9/9 基准通过统计判据）
- A/A cand：**PASS**（9/9 基准）
- 诊断预算：**PASS 3/3**（RecoveryOwnedWriteChunk / HandoverRingAppendAndCompare / ProbeBufferAppendAndDrain）
- 正式对照：**PASS 9/9**
  - BenchmarkRegistryAnonymousCacheHit
  - BenchmarkRegistryPrivateBypass
  - BenchmarkReplicaTargetsFourReplicas
  - BenchmarkStreamBodySingleSourceNoHandover
  - BenchmarkAddSourceHostG6
  - BenchmarkDockerCandidates300
  - BenchmarkLegacyPerSourceSamples300
  - BenchmarkRegistryCandidates300
  - BenchmarkG6RoundLifecycle100

分析脚本：`g6/r08/analyze_g6_r08.py`；摘要：`g6/r08/summary.json`；原始采样：`g6/r08/aa/`、`g6/r08/formal/`、`g6/r08/*.out`。

## 口径

本报告仅证明本地 benchmark 未检出统计显著退化、诊断在绝对预算内；**不证明实际提速**，也不是生产全量验证。R0.6/R0.7 历史结论保持原样。
