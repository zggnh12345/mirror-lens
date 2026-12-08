# R29 Realm P1-08 与 EP-P1-07 提交后诊断证据

- PRE_GATE_DIAGNOSTIC / NOT_G4_ACCEPTANCE；RELEASE_READY=false。
- Realm 修复提交：`b517c91`；EP 地址幂等测试提交：`a23f28e`。
- 本轮被测代码 HEAD：`a23f28e76e0aaf9207fdc70e877df7d7866b4ca1`。
- 四条命令串行执行，全部 EXIT=0。运行时间、命令、HEAD 见各原始日志。
- 两路独立只读静态复审均未发现阻断代码缺陷；未独立执行测试，不升级为正式 G3/G4 或产品 CLOSED。
- 已有 HTTPS 用例只证明整体拒绝行为；完整 Origin 比较本身亦可拒绝，因此不声称此用例单独证明 scheme 守卫有效。HTTP+1、异端口、HTTPS、邻居场景目前仅 primary；extra 和危险 URL 的额外矩阵作为非阻断测试增强建议保留。
- 原独立静态报告及原始红绿日志保持原字节、原结论，早期日志不冒充提交后证据。
- 本地提交授权据 R0.29 §26.5，未推送、未合并、未部署。

## 原始日志

- `P108-POSTCOMMIT-api.log` SHA-256 `810aabbd5b23d773b8a49de5b7de6b83bec65cf960f72e9ee1aa317406521539`；EXIT=0；顶层具名 PASS=0。
- `P108-POSTCOMMIT-ep-named.log` SHA-256 `3a09084f79ae4ffbb96cfdd1067637b0aa3c49699332f2ce11bd1194f649820e`；EXIT=0；顶层具名 PASS=5。
- `P108-POSTCOMMIT-realm-named.log` SHA-256 `62f3ca74b52939f402eb4b4aca923a9cccad757d6c1c1fed754b4ec4e7c8273b`；EXIT=0；顶层具名 PASS=5。
- `P108-POSTCOMMIT-store-race.log` SHA-256 `c12736e6a6a2b6f5f1776c517e6910b3b82f6e33c9303847fa77d25b22deaac6`；EXIT=0；顶层具名 PASS=0。
