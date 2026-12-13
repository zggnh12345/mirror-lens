# G1 设计门（最终 relay 候选冻结记录已出具）

## 当前状态（2026-12-13）

- 第二份独立复核（`deleg_2e47333c`，对应旧 relay 工作树）判 `NOT_READY`：两个文本 blocker
  （R7 前言「仅以下条款继续有效」遗漏 R5 §1/§2/§11/§12；R01–R22 与 R01–R24 引用冲突）
  加一个流程 blocker（当时证据仍绑定旧身份/旧 G6）。
- 文本已按「只紧不松、不失原义」修订：前言改为「R5/R6 未显式修订条款继续有效并作为本文件组成部分」，
  逐条列 R5 §0–§12；断言统一为「R01–R22 不变，R23/R24 改由正式 G6/G8 覆盖」；
  新增 `TestRecoveryTargetRelayableCandidatePolicyMissing` 映射。
- 重审 `deleg_0491f843`（独立复核代理 G1-B）结论：**READY**，`blockers=[]`，
  确认两个文本 blocker 闭合、无门槛/安全条款改写；任务书 SHA `6ba1c265…`，契约 SHA `eb444f19…`。
- 当时遗留的证据身份 blocker 已由最终树上的 G3/G4/G5/G6/G8 重跑闭合；冻结记录见 `freeze-record.md`。

## 复核意见处置

| # | 原 blocker | 处置 |
|---|---|---|
| 1 | R7「唯一生效」措辞可能废止 R5 安全条款 | 改为「本次发布范围唯一生效；R5/R6 未显式修订条款继续有效」，逐条列 §0–§12 |
| 2 | R01–R22 与 R01–R24 引用冲突 | 统一为 R01–R22 不变、R23/R24 由 G6/G8 覆盖 |
| 3 | 新测试未在任务书映射 | 在 R7 §5 增列 `TestRecoveryTargetRelayableCandidatePolicyMissing` |
| 4 | G3/G6 证据早于 relay 改动 | 在最终身份 `c1f19936…` / Go 摘要 `30c24079…` 上重跑 G3/G4/G5/G6/G8 |
| 5 | G4 race 首轮 P99 超门槛 | 与二进制构建并发导致，空闲重跑全仓 race `RACE_RERUN_RC=0`，首轮失败原件保留 |

## 历史材料（不覆盖最终结论）

- 旧冻结 `e1cd9ad1…` 的冻结记录保留为 `legacy-final6-freeze-record.md`，任务书旧 SHA `2b3e8ce6…`。
- `taskbook-r5.md`：原始 R5；`review-r5.md`：第一份独立复核 PASS。
- `taskbook-r6-meta-v2.md`：历史增补；meta v2 已并入 R7 §3。
- `taskbook-r7-release-scope.md`：本次唯一生效的冻结文本（已修订）。

结论：**G1 READY，冻结记录已出具**；发布动作仍需产品书面接受与用户明确授权。
