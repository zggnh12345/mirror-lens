# G4 r04b 全量测试门汇总

- HEAD=8fb1c8cdf3842e53b8104fe89f8718b4581474ad
- 仓库：/opt/data/cache/scratch/ml-3.5.36/repo
- GO=/opt/data/cache/scratch/toolchain/go/bin/go GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false（同机串行，未改源码、未commit）

## 探针（单轮耗时）
- 日志：docs/evidence/3.5.37/g4/probe-cache-r04b.log（首行 HEAD+argv，末行 RC=0）
- 命令：go test ./internal/cache/ -count=1 -timeout 10m
- 结果：PASS，RC=0，elapsed_seconds=2（cache 包 2.220s）
- 放大公式：最小 timeout = 2*1.5+300 = 303s；实际 chosen timeout=20m（1200s），覆盖长包（本轮 gateway 非race 256.605s / race 367.678s、api race 303.989s 等）

## 1) 全量非race
- 日志：docs/evidence/3.5.37/g4/test-r04b.log（首行 HEAD+argv，末行 RC=0）
- 命令：go test -count=1 ./... -timeout 20m（重定向文件后 $?，未管道吞RC）
- 结果：PASS，RC=0，elapsed_seconds=259
- 计数（grep -c）：ok_count=36，FAIL_count=0（`^ok` / `^FAIL`，在写入计数行前对测试输出计数）
- 注：事后对整文件复跑 grep -c '^ok' 会因尾部 ok_count= 行多得 1（37），以日志内记录为准。

## 2) 全量 race
- 日志：docs/evidence/3.5.37/g4/race-r04b.log（首行 HEAD+argv，末行 RC=1）
- 命令：go test -race -count=1 ./... -timeout 20m（重定向文件后 $?，未管道吞RC）
- 结果：FAIL，RC=1，elapsed_seconds=375
- 计数（grep -c）：ok_count=35，FAIL_count=3，DATA_RACE_count=0（在写入计数行前对测试输出计数；`grep -c 'DATA RACE'`）
- 注：事后对整文件复跑 grep -c '^ok'/'^FAIL' 会因尾部 ok_count=/FAIL_count= 行各多得 1（36/4），以日志内记录为准。
- FAIL_count=3 明细：`--- FAIL: TestRegistryCandidateLatency` 后跟 3 行 ^FAIL（测试行、internal/store 包行、汇总行），仅 1 个包失败：internal/store
  - perf_test.go:95: registry candidates n=300 P50=129.713485ms P95=199.075889ms P99=261.632239ms max=294.851683ms
  - perf_test.go:97: P99 261.632239ms 超过 250ms 门禁
- 无 DATA RACE（0）

## 备注
- 本轮 ./... 含 untracked 的 docs/evidence/3.5.37/g6/amplified-confirm [no test files] 包（git status 未跟踪目录已存在），不影响 ok/FAIL 计数结论。
- 总判定：非race PASS；race FAIL（仅 store 延迟门禁 P99 超限，非竞态）。
