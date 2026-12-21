# 3.5.36 最终结论：CANDIDATE_READY（本地候选就绪）

候选代码提交：`76e5fb70ac3b7e08e263d97aadda4b7b88a31e00`（G5 测试同步修复；基线 `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`）
证据提交：R0.7 冻结与 G6 冻结记录提交后为 `2aab7cd5b4742bfd33eea2ff8d2bf5b57181a2de`；`git diff 76e5fb7..HEAD -- '*.go' go.mod go.sum` 为空。
冻结任务书：`docs/3.5.36-unattended-delivery-R0.7.md`，SHA-256 `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`
R0.6 原稿 SHA-256 `722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993` 字节未改；其 G6 原始样本与 `INCONCLUSIVE` 结论保留在 `g6/` 原路径，未改写。
G1 冻结记录：`g1/PLAN-FREEZE-R0.7.txt`；G6 冻结记录：`g6/r07/PLAN-G6-FREEZE-R0.7.txt`。

## 阶段结论

| 阶段 | 状态 | 证据 |
|---|---|---|
| G0 只读取证 | 完成 | `g0/` 16 份；六门禁 1 PASS + 5 CONDITIONAL（D-1 裁定以 P1 修复闭合） |
| G1 冻结 | 完成 | R0.7 双复核均 PASS（A：P0/P1=0、P2=3 非阻断；B：P0/P1=0、P2=4 非阻断，均在冻结记录逐条处置/勘误）；R0.6 字节未改 |
| G2 实现与测试清单 | 完成 | `g2/implementation-summary.md`、`g2/test-manifest.tsv`、`g2/test-matrix.md`；具名测试 135/135 |
| G3 独立审查 | 完成 | `g3/review-a..e`、`review-closure.md`、`review-final.md`；D2 租约与 G3-E 记账 P1 关闭，F-1 gofmt 已修，F-2 日志绑定由本轮 G4 逐条 HEAD 横幅闭合 |
| G4 基础门禁 | PASS | HEAD `2aab7cd5`：gofmt/vet/build/full-test(239s)/race-all(351s)/check-version 全 RC=0；`gates-r07.txt` |
| G4 定向重复 | PASS | `-count=20` 六包组合，4745s，RC=0，FAIL 数 0；`g4/targeted-repeat.log` |
| G4 具名测试/开关/版本 | PASS | `named-expected.txt` 135、`test-names.txt` 2486、`named-missing.txt` 0 行；`switch-default.log` 无 `=true` 命中；`--version=3.5.36` |
| G4 静态二进制 | PASS | `BUILD_RC=0`，无动态段，`--version=3.5.36`，SHA-256 `8439769a78a96b89a9489b20dc69224155019b3cb3a3da015e632d20fc646a93` |
| G4 回滚演练 | 完成（符合回滚契约） | `g4/rollback.log`：历史提交 revert 冲突后 abort 记录；`e967e1d` 干净 revert 后版本+gateway 测试 RC=0 |
| G5 运行期验收 | 机制 PASS | `g5/r07/g5-all.log` 6/6 PASS（120/185 MiB 真实 TCP、接管后断流、客户端取消、截断响应）；`g5/runtime-summary.md` D-7 三项阈值达标；不宣称实际提速 |
| G6 性能对照（R0.7） | PASS | `g6/r07/PERFORMANCE.md`、`summary.json`：A/A base/cand/diag 全 PASS，正式 9/9 PASS，诊断预算 3/3 PASS；A/A 首轮即通过，未重跑、未复用 R0.6 样本 |

## 关键数值与纪律

- G6 R0.7 采样环境 `TMPDIR=/dev/shm`（tmpfs 64 MiB）；`df-log.jsonl` 140 条读数，峰值已用 272 KiB（1%），无 ENOSPC，未混跑。
- `BenchmarkAddSourceHostG6` A/A cand ns/op P50 相对差 0.8%（R0.6 为 7.2%），Holm 校正后不拒绝；门槛、统计口径、benchmark 列表与 135 项具名测试集合均未改。
- R0.6 的 `INCONCLUSIVE` 未被改写；未删除不利样本、未放宽容忍百分比；P50/P95、原始样本与统计结果逐项归档在 `g6/r07/summary.json` 与 `PERFORMANCE.md`。
- 生产默认 `ZeroStallBlobHandoverEnabled = false`；P0 全局调度语义变化与非 Blob 行为变化已在 G2/G3 声明。
- 源池 69/54/88/638 为 `NOT_VERIFIED`，未获授权拨打生产源；本结论不宣称实际提速。

## 外部边界

push / tag / Release / 镜像发布 / 合并 main / 生产部署 / 生产数据库与凭据 / 对生产源站主动探测：均属 §20 外部授权边界，**未执行**。本结论仅表示本地代码、测试、证据与审查收口。

## 结论

按 R0.7 冻结任务书 §18，`3.5.36` 本地候选满足 CANDIDATE_READY 条件；外部发布动作仍需另行授权。
