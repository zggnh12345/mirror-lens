# P1-08 与 EP-P1-07 两路独立复审记录

## 派发身份

- 实际批次：`deleg_09e7cbcf`。
- Reviewer A：`sa-0-16e207fa`；Reviewer B：`sa-1-d5414f4e`。
- 均为 gpt-6.1-sol 独立会话，不声称模型异构。
- 受检父 HEAD：`90fb51d0c7dae6bbf65ccf3849857a340f35ec41`，审查该 HEAD 上未提交生产修复与新增测试；最终分别提交为 `b517c91` 和 `a23f28e`，提交未追加代码修改。
- 两线只读、未运行测试、未实施代码、未推进状态。
- 以下为平台返回结论的结构化摘录，不替代原始转录。

## Reviewer A

结论：未发现阻断缺陷。独立核对真实 diff、API→Store→Realm 规范化调用链及 R29 §3.8.6：目标归属、Origin 和持久化 allow_plain_http 均在同一 BEGIN IMMEDIATE、同一 *sql.Conn 内读取；仅 HTTP Origin 且授权位严格等于 1 才启用窄例外，primary/extra 共用完整 Origin 校验，端口隔离、HTTPS 拒绝 HTTP、邻居不得借权均成立。校验失败发生于策略及副作用写入前，Realm API 不写授权位。

非阻断测试建议（`internal/store/r29_realm_http_test.go:70-170`）：HTTP+1 精确 Origin 接受、异端口拒绝、HTTPS 拒绝 HTTP 和邻居不得借权只测 primary，尚未覆盖对应 extra 分支；未显式覆盖 userinfo、路径穿越和额外查询参数。共用 normalizeRealm 已实现限制，建议增强回归矩阵。

## Reviewer B

结论：EP-P1-07 确实覆盖非首选活动 Origin 的 PATCH 幂等路径；结合 P0 已有 disabled、退役和新地址用例，可覆盖完整未退役集合语义。Realm P1-08 不同端口、邻居授权及主/附加 Realm 拒绝断言并非空转，但 HTTPS 用例不能独立证明 scheme 授权门禁有效。

非阻断证据限制（`internal/store/r29_realm_http_test.go:123-140`）：fixture 中 eps[0] 为 https://mirror.example:443，却提交 http://second.example。即使去掉 writer 的目标 HTTP 条件，完整 Origin 不等仍会拒绝；因此该测试只证明整体拒绝行为和策略不变，不能证明单独 scheme 守卫有效。

## 主控回源处置

已回读 `policy.go:641-662,713-750`：primary 与 extra 共用规范化；HTTP 必须 allowPlain 且完整 Origin 相等。采纳 Reviewer B 的证据限制，不用重复守卫测试冒充独立判别证据；本轮不扩代码改动，增强建议保留。

本次静态复审无阻断缺陷，不等于最终全范围 G3、正式 G4 或产品 CLOSED；提交后诊断输出另见 `P108-POSTCOMMIT-EVIDENCE.md`。原静态报告及原始日志保留不覆盖。
