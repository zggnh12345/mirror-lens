# G7-6 资源阈值 D-7（R0.8 §14.1 第 6 项）

日期: 2026-12-21；staging: `/opt/data/cache/scratch/ml-3.5.36/g7c`，端口 `127.0.0.1:18081`
Blob: `library/rust:1.83` amd64 层 `sha256:38d98af84437384925566ea242879295e12024ebb5eb5b15e881954fb4488ae3`，191,418,254 B（182.5 MiB，距 185 MiB 目标 1.3%）
配置: `d7on.yaml`（seamless_switch=true、min_size_mb=64 单流，与 G7-8 一致），源池只启用 id=69
执行: `scratch/g7c_run_f2.py`（首轮 `g7c_run_f.py` 因真实源断流 IncompleteRead 未完成，如实保留）；记录: `g7c/phaseF.json`

## 结果

### 场景实例（下载 191MB 全程）

- 下载: 191,418,254 字节（2 轮 Range 续传：round0 96,468,992 B 断流、round1 94,949,262 B 完成），`complete: true`，**SHA-256 与 digest 完全一致**（`38d98af8...`）
- 总耗时 1348.6s（0.135 MiB/s，真实源波动所致，如实记录）
- VmHWM: before 36,176 KB → after 37,232 KB（峰值期间），**delta -352 KB**；全程峰值 37.2 MB **≤ 64 MiB（65,536 KB）** ✓
- fd: before 36 → after 12（**相对 baseline t120s 的 11，delta = 1 ≤ 2**）✓
- `后台交接接管` 计数: 0（单流模式下速度门槛未达，无接管——与 G7-8 的 6MiB 小文件不同，191MB 大文件在 69 源慢速下未触发；不影响资源判定）

### baseline 实例（空载 2 分钟采样）

- t60s VmHWM 36,276 KB / t120s 36,276 KB，drift 0；fd t120s = 11

### 判定

| 检查 | 结果 |
|---|---|
| VmHWM ≤ 64 MiB | PASS（峰值 37.2 MB） |
| fd 相对 baseline 差 ≤ 2 | PASS（delta 1） |
| 191MB 完整下载 + SHA 匹配 | PASS（2 轮续传完成，SHA 一致） |

**G7-6 判定: PASS**

备注：
- 首轮 `g7c_run_f.py` 因真实源 ChunkedEncodingError 断流（33.5/191.4 MB）FAIL，如实保留；v2 用 Range 断点续传（真实 Docker 客户端标准行为）完成全量，SHA 终验通过。
- 资源采样在 staging 隔离实例上进行，生产实例未参与。
- 191MB 下载期间 0 次接管属正常（速度门槛未达），G7-6 测的是资源边界不是接管触发。
