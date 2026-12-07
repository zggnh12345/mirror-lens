# G3B 三线交叉复核（基线 40b838a）

- 复核基线：`eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`；修复后生产代码：`40b838a3e6f061971636b0307d7d2f21bab49593`。
- 结论：三线均为 `CHANGES_REQUIRED`，`CLOSED=0`。
- A（Endpoint/Realm/API）：P0=0，P1=1，P2=3。P1 为 GET/PUT DTO 不一致；P2 含多查询非同一快照、二次退役改写墓碑、派生状态快照一致性。
- B（Gateway/Redirect/Token）：P0=0，P1=3，P2=3。P1 为官方跨 Origin allowlist、逐跳分类/snapshot 写回、RegistryRequestIdentity/R-07/R-13。
- C（证据/台账）：P0=0，P1=4，P2=4。P1 为 batch 6-13 缺逐批文件/测试/残留、TOKEN-GEN 状态陈旧、门禁 HEAD 陈旧。
- 处置：A P1 与 P2 二次退役、C P1 已在后续提交修复；B P1 与 A P2 快照项保持 OPEN，等待独立复核。
- 不合并 `main`、不打 tag、不发布；旧 G3 `6e17cb4` 报告不能作为当前代码通过证据。
