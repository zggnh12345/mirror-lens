# Flake 放大样本定性汇总 (G4)

- HEAD: `0dd572e27da3b4cd79fbcf53199c63ea293000d6` (复核 `git rev-parse HEAD` 一致)
- 仓库: `/opt/data/cache/scratch/ml-3.5.36/repo`
- 工具链: `GO=/opt/data/cache/scratch/toolchain/go/bin/go`, `GOPATH=/opt/data/cache/scratch/g0-gopath`, `GOCACHE=/opt/data/cache/scratch/g0-gocache`, `GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache`, `TMPDIR=/tmp`, `GOTOOLCHAIN=local`, `GOFLAGS=-buildvcs=false`
- 执行方式: 同机串行依次跑三线 (线1→线2→线3), 只测不改源码, 未 commit; 跑后 `git diff HEAD -- internal/` 为 0 行 (无源码改动)
- 每日志首行 `HEAD=<完整SHA> argv:...`, 末行 `RC=...`

## 结果总览

| 线 | 测试 | 放大样本 | PASS | FAIL | 放大后失败率 | 背景基线率 | 背景候选率 | 放大轮失败签名 |
|---|---|---|---|---|---|---|---|---|
| 1 | `TestNeutralDoesNotDiscardPendingBreakerState` (scheduler) | count=100 | 100 | 0 | 0/100 (0%) | 0/20 (0%) | 1/20 (5%) | 无 |
| 2 | `TestG5Runtime120MiBRealTCP` (gateway) | count=20 | 20 | 0 | 0/20 (0%) | 0/20 (0%, 脏树) | 1/20 (5%) | 无 |
| 3 | `TestG5Runtime185MiBFourConcurrent` (gateway) | count=20 | 20 | 0 | 0/20 (0%) | 1/20 (5%) | 3/20 (15%) | 无 |

## 逐项详情与定性建议

### 线1 scheduler: TestNeutralDoesNotDiscardPendingBreakerState
- 日志: `sched-neutral-c100.log` (304 行, 首行 HEAD/argv, 末行 `RC=0`; 包结果 `ok .../internal/scheduler 26.271s`)
- 统计: `--- PASS` 100 次, `--- FAIL` 0 次; `grep breaker_persist_test.go:512` 无命中
- 对比: 放大后候选率 0/100 (0%) vs 背景候选 1/20 (5%) vs 基线 0/20 (0%)
- 定性建议: **不可定性 (偏未复现的低频/环境相关 flake, 不支持候选放大)**
  - 理由: 背景中唯一的 1/20 失败仅见于候选侧、基线同为 n=20 的 0/20 样本不足以证明其预存性; 但放大到 0/100 后, 若真实失败率仍为 5%, 出现 0/100 的概率仅约 0.6% (0.95^100), 故不支持"候选将失败率稳定放大到 ~5%"。0/100 的 95% 置信上限约 3% (rule of three), 仍不能完全排除 <3% 的低频缺陷。
  - 建议: 不作为候选回归阻断项; 后续如再现, 以 `breaker_persist_test.go:512 [429]` 原签名单独复核。

### 线2 gateway: TestG5Runtime120MiBRealTCP
- 日志: `g5-120-c20.log` (84 行, 首行 HEAD/argv, 末行 `RC=0`; 包结果 `ok .../internal/gateway 82.787s`)
- 统计: `--- PASS` 20 次, `--- FAIL` 0 次; `grep 'cache entry missing'` 无命中
- 对比: 放大后候选率 0/20 (0%) vs 背景候选 1/20 (5%) vs 基线 0/20 (0%, 脏树基线可比性弱)
- 定性建议: **不可定性**
  - 理由: 放大轮与背景候选同为 n=20 且本轮 0 失败, 未能复现 `cache entry missing @613`; n=20 下 0/20 的 95% 置信上限约 15%, 统计上既不能确认预存也不能排除候选将低频缺陷放大, 基线又是脏树结果, 对照证据弱。唯一可得结论是本轮同规模未重现该签名。
  - 建议: 不定性、不阻断; 若后续在干净基线上同签名复现再行对比。

### 线3 gateway: TestG5Runtime185MiBFourConcurrent
- 日志: `g5-185-c20.log` (84 行, 首行 HEAD/argv, 末行 `RC=0`; 包结果 `ok .../internal/gateway 109.830s`)
- 统计: `--- PASS` 20 次, `--- FAIL` 0 次; `grep 'recovery artifacts left'` 无命中
- 对比: 放大后候选率 0/20 (0%) vs 背景候选 3/20 (15%) vs 基线 1/20 (5%, 同签名 `recovery artifacts left @743`)
- 定性建议: **预存 flake (签名层面已在基线出现); 候选失败率放大未被复现**
  - 理由: 该失败签名在基线 1/20 中已同签名出现, 故签名本身预存, 非候选新引入; 背景候选 3/20 与基线 1/20 的率差 (15% vs 5%) 在 n=20 下不具显著性, 且本轮候选 0/20 未再现 (若率仍为 15%, 出现 0/20 概率约 3.9%)。仍需注明 n=20 的 95% 置信上限约 15%, 对"率是否被候选抬高"统计上不能完全排除, 但现有证据不支持候选放大这一结论。
  - 建议: 按预存 flake 登记 `recovery artifacts left @743`, 不作为候选阻断项。

## 证据落盘清单

- `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/sched-neutral-c100.log`
- `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/g5-120-c20.log`
- `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/g5-185-c20.log`
- `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/flake-amplification-summary.md` (本文件)

## 备注

- 三线均为单测重复轮次 (`-count=N -v`), 失败轮次不存在可删 (本轮均无失败) — 未删改任何日志轮次。
- 本汇总的率对比基于背景提供数据 (r04b count=20 与基线 count=20); 放大后的分母为本轮实际轮次 (100 / 20 / 20)。
- 置信上限采用 rule-of-three 近似 (0/n 时 95% 上限 ≈ 3/n), 仅作定性参考。
