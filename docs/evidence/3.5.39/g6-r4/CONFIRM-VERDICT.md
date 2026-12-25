# G6 r4 确认性复测结论（§3.1.1）

- 样本：25(base)+25(cand) 交错（归档 raw/confirm-r*.log）
- ns/op 中位：base 50.29 → cand 51.41（+2.23%），精确单侧 MW p=2.57e-11（显著）
- B/op 中位 0→0，allocs 中位 0→0
- 机械结论(预声明)：`FAIL_STANDS`（中位带内 2.23% 但显著，按「仍触发任一门槛即维持 FAIL」不翻案）

## 归因（CALLGRAPH-ATTRIBUTION.txt + perfcheck/）
- 调用链仅 metrics.go；fixture 逐字节一致；SourceResult 本体两版机器码逐指令一致（250 行 objdump 归一化 diff 为空）。
- 同版 A/A 亦 +1.0ns/+2.1% → 约 1ns 属二进制实例方差；字段布局 6 种变体均未恢复。
- 判定：新越线项为代码放置方差而非新增操作；但按冻结门槛记 FAIL_STANDS，不改门槛。

## 处置
- G6 正式判定维持 INCONCLUSIVE/FAIL（见 g6/VERDICT.txt）。
- 本项确认性复测已完成使命：量化了越线幅度（+1.1ns/+2.2%、分配零变化）与根因类（放置方差）。是否接受或立项对齐修复由所有者裁决；主控不自行放行、不再重跑。
