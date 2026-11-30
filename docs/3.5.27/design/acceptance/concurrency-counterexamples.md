# 3.5.27 并发反例验收规格（G1-4，PROPOSED）

- 性质：G1-4 并发反例。来源：计划书 §8、D3 附录 A（CX-D3-xx）、D4 附录 A（CX-D4-xx）、D5 附录 A（CX-D5-xx）。
- 每项六要素：初始数据 / 操作顺序 / 预期结果 / 不变量 / 测试方法 / 验收条件。均不依赖"当前测试全绿"。

## CX-D4-01 两 Endpoint 同时提交
- 初始数据：Node N1 下 E1/E2 active，Round R 未 seal，各独立 gen 与票据。
- 操作顺序：并发 `tryStartTicket` → `roundRegister` → `commitIfRoundValid`，barrier 对齐起跑。
- 预期结果：仅一个 started=true；仅一个注册成功；`CommitCount(R,N1)=1`。
- 不变量：CC-001/002/004；不重复投票、不覆盖成员快照。
- 测试方法：`go test -race`，断言 members 单键、`fn calls=1`。
- 验收条件：出现两个 started 或两个注册或 `fn calls>1` 判失败。

## CX-D4-02 同一票据重复提交
- 初始数据：合法票据 tk，Round R 有效，`CommitCount(R,N1)=0`。
- 操作顺序：用 tk 连续调用 `commitIfRoundValid` 两次。
- 预期结果：第一次 committed=true，第二次 committed=false 且 fn 不执行。
- 不变量：CC-004 一次性提交权，票据合法也不得突破。
- 测试方法：对生产函数连续两次调用；G0 overlay `TestG0ForensicDoubleCommit` 已证现状 `fn calls=2`，本设计为修复目标。
- 验收条件：第二次 committed=false 且写入计数 0；`fn calls=2` 判失败。

## CX-D4-03 Node 参与集合中途变化
- 初始数据：Round R 冻结候选 {N1..N4}，探测中 N2/N3 失效。
- 操作顺序：roundBegin 冻结 → N1/N4 返回相同 digest → 归并送 consensus → 断言分母。
- 预期结果：分母=4（非 2）；严格多数不成立则输出空。
- 不变量：CO-001/003/005/006；分子分母同源于冻结集合。
- 测试方法：参数化失效时机，`go test -race`。
- 验收条件：分母缩小到 2 判失败。

## CX-D4-04 Endpoint 修改期间旧任务返回
- 初始数据：E1 gen=g1，在途任务用 g1 票据；期间 E1 改址升 gen=g2。
- 操作顺序：改址提交 → 旧 g1 任务返回尝试提交。
- 预期结果：旧票据因 gen 失配被拒，不写入。
- 不变量：SM-006/010、CC-009；迟到结果不得写入（任务书 L1493）。
- 测试方法：注入延迟返回，`go test -race`。
- 验收条件：旧票据产生任何写入判失败。

## CX-D3-01 Endpoint 删除
- 初始数据：Node N1 下 E1/E2；checks 无 endpoint 维度，健康/策略按 source_id 区分。
- 操作顺序：删 E1，同时 E2 在途任务进入提交入口，检查所有表行数。
- 预期结果：E1 deleted、E2 active 且任务可提交；N1/E2 数据未被删。
- 不变量：SM-007 禁止 CASCADE 误删；SM-003 gen 不互推。
- 测试方法：单事务删除后逐表计数；并发跑删除与 E2 提交。
- 验收条件：checks/source_health*/breaker_state 中 N1 与 E2 行数减少判失败。

## CX-D3-02 Node 全部 Endpoint 失效
- 初始数据：N1 下 E1/E2 active，各自 Endpoint gen，Node gen=G0。
- 操作顺序：使 E1/E2 失效 → 观察 N1 状态/代次 → 旧探测结果迟到返回。
- 预期结果：N1 进入"无可用 Endpoint"聚合态（按 DEC-010 分支参数化）；Node gen 不被 Endpoint 失效推进；旧结果被拒。
- 不变量：SM-008/012；生命周期态与健康态不互相污染。
- 测试方法：参数化 DEC-010 三分支，`go test -race`。
- 验收条件：Node gen 被 Endpoint 失效推进或旧结果写入判失败。

## CX-D3-03 Endpoint 切换（A→B）
- 初始数据：E1 active 持凭据 C1/`.part` P1；同 Node 新 Endpoint E2 待建。
- 操作顺序：E1 退役 → E2 建立（新 id/gen）→ 检查凭据/缓存/策略继承。
- 预期结果：E2 不携带 C1/P1；Roles/Realm/Caps 未自动继承；旧票据失效。
- 不变量：SM-006、SC-002、CA-002；改址是退役+新建非 UPDATE。
- 测试方法：断言凭据文件未变、缓存未命中复用、策略逐 Host 审查。
- 验收条件：E2 复用 C1/P1 或自动继承权限判失败。

## CX-D5-01 Node 聚合状态
- 初始数据：N1 下 E1 失败、E2 成功；DEC-010 三分支参数化。
- 操作顺序：写 E1 失败事实 → 写 E2 成功事实 → 观察 Node 聚合值 → 断言反向写回。
- 预期结果：E1/E2 健康态独立；Node 聚合符合冻结分支；默认分支无反向写回。
- 不变量：CO-007/009/010；A 失败 B 成功不得简单判 Node 失败。
- 测试方法：逐 Endpoint 断言健康事实 + Node 聚合值，`go test -race`。
- 验收条件：默认分支下 Endpoint 健康被聚合覆盖判失败；分支 3 须验证收敛性。

## CX-D5-02 共识分母（冻结参与集合）
- 初始数据：Round R 冻结 {N1,N2,N3,N4}（D=4），N2/N3 探测中失效。
- 操作顺序：roundBegin 冻结 F → N1/N4 相同 digest → CC-003 归并 → consensus。
- 预期结果：分母=4；`2*2=4<=4` 严格多数不通过，输出空。
- 不变量：CO-001/003/005/006。
- 测试方法：参数化失效时机。
- 验收条件：分母=2 或输出非空判失败。

## CX-D5-03 同 Node 多 Endpoint 不放大权重
- 初始数据：Node N1 下 E1/E2 均返回有效 digest。
- 操作顺序：两 Endpoint 结果 append 进 items → 送 consensus。
- 预期结果：归并后 N1 只贡献 1 票，权重不翻倍。
- 不变量：DM-002、CO-001。
- 测试方法：对比单 Endpoint 与双 Endpoint 场景的 consensus 输入。
- 验收条件：双 Endpoint 使 N1 权重翻倍判失败。

## 状态声明
PROPOSED 层。所有 DEC 保持 OPEN；测试判定标准不预选 A/B 或 DEC-010 分支。
