# 3.5.36 最终结论：NOT CANDIDATE_READY

候选 HEAD：`e967e1dd57f6dbf865f5b19762a8b2bb9b2bd7f9`（最终代码提交）
冻结任务书：`docs/3.5.36-unattended-delivery-R0.5.md`，SHA-256 `08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252`
G1 冻结记录：`docs/evidence/3.5.36/g1/PLAN-FREEZE.txt`

## 已完成的阶段

| 阶段 | 状态 | 证据 |
|---|---|---|
| G0 只读取证 | 完成 | `g0/` 16 份；六门禁裁定 1 PASS + 5 CONDITIONAL（门禁 4 基线 FAIL，D-1 裁定以 P1 修复闭合） |
| G1 冻结 | 完成 | R0.2→R0.5 四轮双审核，末轮 PASS；PLAN-FREEZE + SHA256SUMS |
| P0 调度修正 | 完成 | `39f6bd2`；9 个具名测试全绿；Candidate 尺寸 176 B 不变 |
| P1a 前置修复 | 完成 | `aa91401`；短写、generation 屏障、probeSettlingBody exactly-once、slow 拆分 |
| P1b/P2 引擎与接入 | 完成 | `de8e68c`；handover.go、`ZeroStallBlobHandoverEnabled` 默认 false |
| G3 独立审查 | 完成 5 轮 | `g3/review-a/b/c/d/e/final`；共 9 项 P1 全部关闭，末轮仅剩 gofmt 格式项（已修） |
| G4 主门禁 | 通过（除具名测试） | `g4/gates-final.txt`：gofmt/vet/build/test/race/check-version RC=0；静态二进制无 NEEDED、`--version=3.5.36`；schema/config/依赖 diff 0 行 |

## 未满足的交付条件（不得报告 CANDIDATE_READY）

1. **具名测试存在性 FAIL**：冻结任务书 §11 共 135 个具名测试，候选实现 74 个，**缺 61 个**（`g4/named-missing.txt`）。缺口集中在需真实 socket / RecoverySession / streamBody 端到端夹具的项（Blob abort、Publish、旧源持续供数、真实取消与 worker 退出等）。未以伪测试充数。
2. **G5 未执行**：无本地受控 Registry + 限速源的真实 socket 验收；机制 PASS 谓词与实际提速结果均未取得。
3. **G6 未执行**：未做 A/A 噪声门与基线/候选交错性能对照，也未建立 4 项候选专属 benchmark 的绝对预算。
4. `count=20` 定向重复、回滚演练（`g4/rollback.log`）未执行。

## 运行时行为

- 生产默认路径：`ZeroStallBlobHandoverEnabled = false`，A1 完全不触发；P0 调度变化是全局语义变化（已在 G2/G3-C 声明）。
- 69/54/88/638 源池全部 `NOT_VERIFIED`，无授权实测；本版不宣称实际提速。

## 结论

代码与门禁证据已形成可继续收口的候选，但按冻结任务书 §18，**不得报告 `3.5.36 CANDIDATE_READY`**。下一步需补齐 61 个具名测试、完成 G5 真实 socket 验收与 G6 性能对照，并对补齐后的最终 SHA 重跑 G4 与独立复核。任何 push / tag / Release / 镜像发布 / 合并 main / 生产部署均属外部授权边界，未执行。
