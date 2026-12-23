# G4 count=20 六包 + 具名 24 项 — r04b 汇总

- HEAD=8fb1c8cdf3842e53b8104fe89f8718b4581474ad（8fb1c8c）
- 仓库：/opt/data/cache/scratch/ml-3.5.36/repo
- 日志目录：repo/docs/evidence/3.5.37/g4/（均 `-r04b` 后缀，未覆盖旧日志；每日志首行 HEAD+argv、末尾 RC=）
- 依据：`targeted-sixpkg-20-final2.log`（HEAD=c33139d… 时 `-count=20 -timeout 120m` 六组 gateway/scheduler/cache/store/adapter/safehttp，RC_SIX=0）+ `targeted-sixpkg-20-round1.log` 的展开模式 `./internal/gateway/... ./internal/scheduler/... ./internal/cache/... ./internal/store/... ./internal/adapter/... ./internal/safehttp/...`。本轮按同清单、同 `-count=20 -timeout 120m` 逐包串行跑（短包先、gateway 最后），每包独立日志。
- runner：/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/run-g4-r04b.sh（串行，GO=/opt/data/cache/scratch/toolchain/go/bin/go，GOPATH/GOCACHE/GOMODCACHE/TMPDIR/GOTOOLCHAIN/GOFLAGS 按任务给定值，未改源码、未 commit）

## 1) 六包 -count=20（汇总 sixpkg-20-r04b.log，整体 RC=1）

| 包组 | pattern | RC | 耗时(s) | 日志 | 结果 |
|---|---|---|---|---|---|
| cache | ./internal/cache/... | 0 | 69 | sixpkg-cache-20-r04b.log | ok internal/cache 68.308s |
| safehttp | ./internal/safehttp/... | 0 | 13 | sixpkg-safehttp-20-r04b.log | ok 11.932s |
| adapter | ./internal/adapter/... | 0 | 0 | sixpkg-adapter-20-r04b.log | ok（5 子包 + adapter 无测试文件） |
| scheduler | ./internal/scheduler/... | 1 | 180 | sixpkg-scheduler-20-r04b.log | FAIL 179.235s |
| store | ./internal/store/... | 0 | 599 | sixpkg-store-20-r04b.log | ok store 597.659s + schema 11.519s |
| gateway | ./internal/gateway/... | 1 | 5151 | sixpkg-gateway-20-r04b.log | FAIL 5150.127s |

汇总日志 sixpkg-20-r04b.log：`RC=1`（scheduler、gateway 两包失败所致）。

失败明细（原文见各包日志，未改源码、未重跑掩盖）：
- scheduler（1 次）：`--- FAIL: TestNeutralDoesNotDiscardPendingBreakerState (0.24s)`，`breaker_persist_test.go:512: 两条事件都应落库，实际 [429]`。
- gateway（7 行 `--- FAIL`，实为 3 种测试重复触发）：`TestSegmentHandleLeakFaultInjection` ×3（`g5_segment_fault_test.go:215: 句柄泄漏故障未可见上抛: fired=true err=<nil>`）、`TestG5Runtime185MiBFourConcurrent` ×3（子进程 `g5_acceptance_test.go:743: recovery artifacts left: parts=1~2 metas=1~2`）、`TestG5Runtime120MiBRealTCP` ×1（`g5_acceptance_test.go:613: cache entry missing for docker:blob:sha256:e1a0596a…: <nil> err=<nil>`）。

## 2) 具名清单 24 项核对（named-r04b.log，RC=0）

- 清单来源：`named-expected-final2.txt`（24 项）。经 `go test -list 'Test.*'` 核对：gateway 23 项 + cache 1 项（TestDiskUsageIntegrityFailClosed）全部真实存在，`list_exist=24 list_missing=0`；源码定位 23 项在 internal/gateway（p3_named_test.go / p2b_named_test.go / p2a_delivery_test.go / handover_controller_test.go）、1 项在 internal/cache/gc_diskusage_test.go。
- 实跑：gateway 以精确正则 `-run ^(…23 项…)$ -count=1 -v -timeout 60m` 整包一次，`gateway_RUN_count=34`（含子测试）/`gateway_PASS_count=23`（顶层）/`FAIL=0`，逐项 `RAN_PASS gateway …` 23/23；cache `-run ^(TestDiskUsageIntegrityFailClosed)$ -count=1 -v` 1/1 PASS。
- 结论：**具名 24/24 真实存在且实跑 PASS，named-r04b.log RC=0。**

## 结论

- 具名 24 项：24/24 PASS（RC=0）。
- 六包 -count=20：4/6 RC=0（cache、safehttp、adapter、store），2/6 RC=1（scheduler 1 例失败、gateway 3 种测试共 7 次失败），汇总 RC=1。
- 本轮为如实复跑结果，未改源码、未 commit、未覆盖任何旧日志。
