# G4 基线复现率对照 summary

基线: /opt/data/cache/scratch/ml-3.5.36/p3-baseline HEAD=fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f (只读跑测试, 未改任何源码; 运行前后 git status 一致性见下)
候选: /opt/data/cache/scratch/ml-3.5.36/repo HEAD=8fb1c8cdf3842e53b8104fe89f8718b4581474ad (本任务未在候选树跑测试, 候选率引用任务给定值/既有汇总)
环境: GO=/opt/data/cache/scratch/toolchain/go/bin/go GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false; 同机串行, 未并发
日志目录: /opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/baseline-repro/ (每日志首行 HEAD+argv, 末行 RC=)

## 重要前提: 基线 worktree 非干净 HEAD

`git status --porcelain` (任务开始与结束一致, 本任务未改动):
```
 M internal/gateway/g5_acceptance_test.go    (+164/-7, 含 g5RunFreshSampledTest 包裹层等)
?? internal/gateway/gateway.test
?? internal/gateway/p3_equiv_test.go
```
- scheduler 包测试文件未被该脏改触及 (脏改仅 gateway 测试文件), scheduler 项与干净 HEAD fb25614 可比 (生产代码未改)。
- gateway 两项 (185MiB/120MiB) 在 HEAD fb25614 本就存在 (HEAD:g5_acceptance_test.go:406/500), 但本次实际运行的是脏改后测试文件 (行号 537/635, 新增 `g5RunFreshSampledTest` 包装), 与候选树 8fb1c8c 的测试文件亦可能不同。故 gateway 基线率只能作「基线树(HEAD+既有脏测试改动)」参考, 不能等同干净基线 HEAD; 签名中行号 636/743 为脏文件行号。

## 逐项对照

| 测试 | 基线 HEAD fb25614 (本次, count=20) | 候选 8fb1c8c (任务给定/既有) | 可比性结论 |
|---|---|---|---|
| scheduler `TestNeutralDoesNotDiscardPendingBreakerState` | FAIL 0/20 (0%), PASS 20/20, RC=0, 签名: 无失败 | FAIL 1/20 (5%), 签名 `breaker_persist_test.go:512 两条事件应落库，实际 [429]` (任务给定; 既有 g4-count20-named-r04b-summary.md 同记 scheduler 1 次同签名) | 同测试同签名可比: 基线 0/20 未复现候选 1/20 的丢事件签名。单批 0/20 vs 1/20 样本小, 不能证明基线率为 0 (95% CI 上限约 14%), 也不能证明候选回归; 只能说本次基线批未出现该签名、候选批出现 1 次。需更大样本或候选复跑确认是否候选引入/放大。scheduler 侧生产代码本次确为基线 HEAD (脏改不在该包)。 |
| gateway `TestSegmentHandleLeakFaultInjection` | BASELINE_MISSING: `-list` 无此项, HEAD 树 grep 无此函数; 仅候选树存在 (`internal/gateway/g5_segment_fault_test.go:185`)。未伪造复现, 未跑 count=20 | 既有汇总: ×3 触发, 签名 `g5_segment_fault_test.go:215 句柄泄漏故障未可见上抛: fired=true err=<nil>` (g4-count20-named-r04b-summary.md) | 不可比/无基线: 测试为候选新增, 基线不存在, 无法用基线复现率判定候选回归; 该失败属候选新测试暴露问题, 需在候选侧单独处置。 |
| gateway `TestG5Runtime185MiBFourConcurrent` | FAIL 1/20 (5%), PASS 19/20, RC=1, 签名: 子进程 `g5_acceptance_test.go:743 recovery artifacts left: parts=1 metas=1` + 外层「独立全新子进程运行失败: exit status 1」; 于第 8 次 RUN 触发 (日志 gateway-TestG5Runtime185MiBFourConcurrent-count20.log) | 既有汇总: ×3, 签名 `g5_acceptance_test.go:743 recovery artifacts left: parts=1~2 metas=1~2` (同行号同签名) | 可比 (附脏树保留): 基线即以低率 (1/20) 复现与候选完全相同的签名, 说明该 flake 非候选独有、基线亦存在; 候选 ×3 略高但样本小、测试文件版本不同 (基线脏改), 不能断言候选放大。结论: 预存 flake, 非干净候选回归证据。 |
| gateway `TestG5Runtime120MiBRealTCP` | FAIL 0/20 (0%), PASS 20/20, RC=0 (完整 rerun 日志 gateway-TestG5Runtime120MiBRealTCP-count20-rerun.log; 首跑日志因 harness 180s 超时在 16 PASS/17 RUN 处截断, 已标 SUPERSEDED/RC=124 不计入统计)。签名: 无失败 | 既有汇总: ×1, 签名 `g5_acceptance_test.go:613 cache entry missing for docker:blob:sha256:e1a0596a…` | 弱可比: 同名测试基线 0/20 未复现候选的 cache-entry-missing 签名, 但测试文件为基线脏改版、签名行号 (613 候选 vs 基线 537) 不同源; 0/20 vs 1/20 样本不足以判定回归。只能记基线本次未复现该签名。 |

`-list` 核对 (gateway-list.log, RC=0): 基线仅列出 `TestG5Runtime120MiBRealTCP`、`TestG5Runtime185MiBFourConcurrent`; `TestSegmentHandleLeakFaultInjection` 缺席 → BASELINE_MISSING。

## 日志清单 (baseline-repro/)
- `scheduler-neutral-count20.log` — 20 RUN / 20 PASS / RC=0
- `gateway-list.log` — RC=0
- `gateway-TestG5Runtime185MiBFourConcurrent-count20.log` — 20 RUN / 19 PASS / 1 FAIL, RC=1
- `gateway-TestG5Runtime120MiBRealTCP-count20.log` — SUPERSEDED (harness 180s 截断, RC=124 尾注), 不计
- `gateway-TestG5Runtime120MiBRealTCP-count20-rerun.log` — 完整 20/20 PASS, RC=0 (正式基线结果)
- `gateway-TestSegmentHandleLeakFaultInjection-BASELINE_MISSING.log` — BASELINE_MISSING, RC=0

## 结论
- scheduler: 基线 0/20 vs 候选 1/20 — 本批基线未复现, 小样本不可定性。
- SegmentHandleLeak: BASELINE_MISSING — 无基线对照, 不可比。
- 185MiB: 基线 1/20 复现同签名 (parts=1/metas=1 @743) — 预存 flake, 非候选独有。
- 120MiB: 基线 0/20 vs 候选 1/20 — 本批基线未复现, 小样本+测试文件版本差, 不可定性。
- 未改任何源码; 基线树脏状态在任务前后一致 (既有脏改非本任务所致)。
