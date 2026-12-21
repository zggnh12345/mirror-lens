# G5 运行期验收摘要

## 结论

**机制 PASS**（§11.8 十项覆盖 + D-7 三项阈值全部达标）；**不宣称实际提速**（源池 69/54/88/638 均为 NOT_VERIFIED）。

## 运行命令与结果

- `go test ./internal/gateway -run '^TestG5' -count=1 -timeout 300s -v`：6/6 PASS（5 个新增真实 TCP 场景 + 既有 `TestG5ProbeCacheInvalidateDoesNotInterruptInflight`）。
- 隔离 RSS 复跑（独立进程）：
  - `go test ./internal/gateway -run '^TestG5Runtime120MiBRealTCP$' -count=1 -timeout 90s -v` → PASS（4.08s）。
  - `go test ./internal/gateway -run '^TestG5Runtime185MiBFourConcurrent$' -count=1 -timeout 90s -v` → PASS（5.46s）。

## §11.8 十项覆盖

1. 120 MiB 单流真实 TCP 多段 Range/目标首字节/接管完成：`TestG5Runtime120MiBRealTCP`（PASS；client 125829120 bytes, first_byte 111ms, target 1 hit, range bytes=655360-125829119）。
2. 185 MiB 四并发真实 TCP：`TestG5Runtime185MiBFourConcurrent`（PASS；4 clients 各 193986560 bytes、4 目标命中、4 份混源元数据、缓存一份）。
3. RecoverySession 单次连续 Append、不重复/不漏字节：上述两场景的最终 SHA 与 `want_sha` 一致、缓存大小与总长度一致、`recovery_parts_left=0`/`recovery_metas_left=0`；见 `digest-and-cache-verification.txt`、`recovery-session.jsonl`。
4. 目标首字节与旧源继续写：120 场景 `old_bytes=720896`、`first_target_hit_ms=1119`、`client_bytes_at_first_target_hit=655360`；185 场景 `old_bytes=3145728`；见 `old-source-timeline.jsonl`。
5. 零停顿接管后目标字节验证：目标 Range 与实际字节校验、最终 SHA 通过；185 四并发结果见 `target-probe-timeline.jsonl`。
6. 缓存 `Publish` 与 DB 索引只建一条对象：`cache_entry=True`、`cache_verify=verified`、`cache_size=125829120`；185 场景 4 个请求共享 1 个缓存对象（见 JSON/摘要）。
7. 目标失败/无 Range/无 digest/超时/预算满/缓冲不足/重叠超限时旧源继续且不误罚：由 `ho_missing_*_test.go` 中 `TestHandoverProbeFailureDoesNotCreateSticky`、`TestHandoverProbeFailureRecordsFailureOnHealthySource`、`TestHandoverProbeGlobalBudgetFullDoesNotWait`、`TestHandoverProbeTimeoutClassifiedAsFailure`、`TestHandoverProbeSlowButValidIsNeutralAbandon`、`TestOldSourceBeyondOverlapCapAbandonsProbe` 等具名测试覆盖并在完整测试门禁中通过。
8. 客户端取消/统一预算释放：`TestG5RuntimeClientCancelReleases` PASS（2.59s）。
9. 接管后目标断流/长度不符/SHA 不符异常终止，不静默回退、不缓存坏数据：`TestG5RuntimePostHandoverAbortRealTCP` PASS（3.52s；等待交接激活后再注入目标断流，避免固定 sleep 与旧源分块节奏赛跑）；`TestBlobFinalDigestMismatchStillAbortsResponse` 等 §11.6 测试通过。
10. 无 CL/chunked 截断语义：`TestG5RuntimeTruncatedContentLengthRealTCP` PASS（2.33s；客户端在声明 CL 前看到非正常结束，服务端关闭无 panic；正常 EOF 短正文 FAIL；无 CL/chunked 记 INCONCLUSIVE）。

## D-7 采样（独立进程）

| 场景 | goroutines base→end（±4） | FD base→end（±2） | VmHWM before→after KiB | Δ HWM（≤64 MiB） | 判定 |
| --- | ---: | ---: | ---: | ---: | --- |
| 120 MiB 单流真实 TCP | 6→9（+3） | 12→14（+2） | 144860→159876 | 15016 | 达标 |
| 185 MiB 四并发真实 TCP | 6→6（+0） | 12→12（+0） | 351468→350688 | -780 | 达标 |

- 185 MiB RSS 使用独立 `go test` 进程、harness 初始化及 185 MiB fixture 预分配后读取 `VmHWM` before，场景/校验结束后读取 after；未使用多场景长生命周期进程差值。
- 文件名：`fixture-topology.md`、`old-source-timeline.jsonl`、`target-probe-timeline.jsonl`、`client-timeline.jsonl`、`recovery-session.jsonl`、`digest-and-cache-verification.txt`、`runtime-summary.md`。
