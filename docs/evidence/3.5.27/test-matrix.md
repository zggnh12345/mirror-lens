# 3.5.27 测试矩阵（冻结自任务书 §13，T01–T120）

- 来源：任务书 R2.3-20 blob a13ff547，§13 L2209-2383
- 性质：任务书原始测试规格，逐条冻结。**执行前全部 TO_VERIFY；不得把 NOT_RUN 标 PASS（§12.3 L2196）。**
- 与用户 T1~T12 分类的关系：用户 T1~T12 为 AD-03 核心反例分类；本矩阵 T01–T120 为任务书完整验收项，二者并存、不互相替代。
- 执行证据（真实日志/退出码/反向注入）另存，规格与通过证据分列。

# 13. 测试矩阵
所有测试必须有独立测试名称、明确断言和可复现结果。
## 13.1 Node/Endpoint 数据模型
- T01：旧 Source 按 G1 选定方案迁移，身份映射可验证；
- T02：按 G1 选定方案的 ID 映射稳定可验证；
- T03：Endpoint ID 独立；
- T04：同 Node 重复 Endpoint 被正确处理；
- T05：不同 Node 相同 Origin 的规则正确；
- T06：IPv4 规范化；
- T07：IPv6 规范化；
- T08：域名大小写和尾点规范化；
- T09：默认端口规范化；
- T10：HTTP/HTTPS 被正确区分；
- T11：非法 Endpoint 拒绝；
- T12：删除 Endpoint 不删除 Node；
- T13：删除最后一个 Endpoint 的状态正确；
- T14：删除 Node 的级联关系正确。
## 13.2 迁移
- T15：空数据库迁移；
- T16：既有数据库迁移；
- T17：重复迁移；
- T18：迁移中途失败回滚；
- T19：迁移前后旧 ID 映射可追溯（方案相关）；
- T20：Realm policy 迁移；
- T21：Host caps 迁移；
- T22：trusted mappings 迁移；
- T23：checks 历史迁移；
- T24：source_events 历史归属；
- T25：breaker 状态迁移；
- T26：凭据与 AAD 不变；
- T27：迁移不复制健康状态到新 Endpoint；
- T28：迁移不重置人工禁用状态；
- T115：单事务覆盖验证——DDL、数据转换、索引/约束重建、`schema_meta` 更新全部在同一事务内，提交前外部只见旧版本；
- T116：提交前完整性验证——`foreign_key_check` 返回集非空即中止、`integrity_check`、行数/ID 映射、唯一性、目标 Schema 比对逐项生效；
- T117：表重建引用恢复——父表重建后子表/视图/触发器引用指向最终表；
- T118：故障注入矩阵——DDL 后/复制中途/映射校验失败/索引失败/外键违规/元数据后提交前，全部整体回滚；另须覆盖 `COMMIT` 本身返回错误：`COMMIT` 报错不得报告迁移成功；事务仍活动则必须回滚；连接或进程状态不确定则关闭连接、重开数据库，以 `schema_meta`、目标 Schema 和完整性检查确认实际状态，只有确认目标版本完整提交才报告成功，状态不确定时不得直接重跑迁移；
- T119：进程级恢复——事务中强制终止进程后重开得到完整旧版本；提交后收尾前崩溃重开识别目标版本、不重复迁移；
- T120：WAL 一致性备份——`VACUUM INTO`/backup API 备份可打开查询，直接 cp 主库被拒绝。
## 13.3 Node 与 Endpoint 状态
- T29：Node 禁用后所有 Endpoint 不可调度；
- T30：单个 Endpoint 禁用不影响其他 Endpoint；
- T31：Endpoint TLS 失败只影响该 Endpoint；
- T32：Endpoint DNS 失败只影响该 Endpoint；
- T33：一个 Endpoint 可用时 Node 聚合规则正确；
- T34：全部 Endpoint 失败时 Node 状态正确；
- T35：Unknown 不被伪造成 Supported；
- T36：Mismatch 不被自动恢复；
- T37：人工禁用不会被自动探测覆盖；
- T38：Node 状态聚合可重复计算且结果一致。
## 13.4 Runner 与并发
- T39：同 Node 同 Endpoint 不产生重复任务；
- T40：同 Node 多 Endpoint 不重复贡献共识票；
- T41：Endpoint 任务票据绑定正确；
- T42：Node generation 失效拒绝旧任务；
- T43：Endpoint generation 失效拒绝旧任务；
- T44：旧任务 finish 不清除新任务 inflight；
- T45：Endpoint 删除后迟到结果拒绝写入；
- T46：Node 删除后迟到结果拒绝写入；
- T47：Endpoint 修改后旧 Origin 结果拒绝写入；
- T48：Round 成员仍以 Node 为单位；
- T49：Round 分母不因 Endpoint 数量增加；
- T50：Round seal 后拒绝迟到提交；
- T51：Round invalidate 后拒绝迟到提交；
- T52：Node 管理操作与 Round 正确排序；
- T53：Endpoint 管理操作与 Round 正确排序；
- T54：ArchiveStale 逐 Node 协调；
- T55：CleanupArchived 逐 Node 协调；
- T56：锁竞争超时无内存副作用；
- T57：并发编辑不存在旧结果覆盖新配置；
- T58：完整并发矩阵通过 race。
## 13.5 Gateway 与认证
- T59：Node 候选选择正确；
- T60：Endpoint 选择只发生在 Node 内；
- T61：Endpoint 失败切换正确；
- T62：人工首选 Endpoint 生效；
- T63：人工禁用 Endpoint 不会被选中；
- T64：TLS 验证失败 Endpoint 不会被使用；
- T65：不同 Endpoint 的 Realm 不被错误共享；
- T66：Token 不会发送到未经授权的 Endpoint；
- T67：Redirect 跨 Origin 校验正确；
- T68：DNS rebinding 防护保留；
- T69：实际拨号 IP 与安全校验一致；
- T70：Endpoint 切换不污染缓存；
- T71：Manifest 身份正确；
- T72：Blob Digest 正确；
- T73：Endpoint 切换不错误续传；
- T74：部分响应失败不写入完整缓存；
- T75：旧 Endpoint 响应不能覆盖新请求状态。
## 13.6 API 与 Web UI
- T76：创建 Node；
- T77：创建 Node 时创建初始 Endpoint；
- T78：给已有 Node 添加 Endpoint；
- T79：编辑 Endpoint；
- T80：禁用 Endpoint；
- T81：启用 Endpoint；
- T82：删除 Endpoint；
- T83：删除 Node；
- T84：Node 列表不重复展示 Endpoint；
- T85：Node 详情显示全部 Endpoint；
- T86：Endpoint 独立诊断正确；
- T87：Node 聚合状态正确；
- T88：并发编辑冲突有明确错误；
- T89：前端不自动合并 Node；
- T90：API 和 UI 状态一致。
## 13.7 反向注入
必须证明关键测试不是空壳。
至少进行：
- 移除 Node generation 校验，相关测试必须失败；
- 移除 Endpoint generation 校验，相关测试必须失败；
- 移除 Round Node 唯一性约束，相关测试必须失败；
- 移除 Endpoint 删除后的旧任务拒绝，相关测试必须失败；
- 移除 Realm Endpoint 约束，相关安全测试必须失败；
- 移除跨 Endpoint 内容完整性校验，相关测试必须失败；
- 移除人工禁用守卫，相关测试必须失败。
反向注入必须记录：
- 注入位置；
- 注入内容；
- 预期失败；
- 实际失败；
- 测试恢复；
- 文件校验和。
不得为了制造测试失败而破坏无关路径。
---
## 13.8 R1/R2 专项测试（R1-01…R1-08、R2-01…R2-15）
- T91：审计 worktree 门禁（人工验收）——按 §1.2 命令执行并记录输出；HEAD 不等于冻结 SHA、工作树非空、版本常量不是 3.5.26 时，G0 不得开始；不要求新增启动脚本；
- T92：Host 维度归属矩阵完整性——每张 Host 相关表都有归属结论，缺一列即失败；
- T93：`sources` 字段清单完整性——§2.6 列出的字段全部有裁定，缺一即失败；
- T94：并发模型证明——M1/M2/M3 各自的最大并发、取消、generation、attempt 断言；
- T95：每 Node 每 Round 唯一注册——第二个 Endpoint 注册被拒绝且不覆盖 `baseURL/gen`；
- T96：`checks.endpoint_id` 归属——两个 Endpoint 的探测历史可区分，旧行归属初始 Endpoint，`source_id` 保留策略符合 G1 裁定；
- T97：Endpoint 上限——设 G1 冻结上限为 `N`：第 `N` 个创建成功，第 `N+1` 个被拒绝，错误码明确，无部分写入，并发创建不能突破上限；
- T98：Node 单票——同 Node 两个 Endpoint 同轮成功，consensus 分母不增加、只计一票；
- T99：提交权语义——针对执行 Digest 校验的 Runner 探测任务（任务类型、校验对象、提交时点由 G1 冻结），较早返回但未通过该任务规定的 Digest/协议/认证校验的 Endpoint 不得抢先占位；不要求所有探测类型执行 Blob 全量 Digest；
- T100：唯一性模型——按 G1 冻结的模型，验证旧 `sources.base_url` 约束与新 Endpoint 唯一性约束的迁移、原始字符串重复与规范化 Origin 重复、ID 保持和回滚；
- T101：迁移失败回滚——覆盖实际发生重建的所有表，失败后旧表可用、无半迁移状态；
- T102：API 上限错误与重复 Origin 冲突的契约测试，上限使用同一个 `N`；
- T103：UI 显示 Endpoint 上限（`N`）与逐 Endpoint 状态，不合并、不隐藏故障；
- T104：反向注入——移除 Node 级提交权校验后，T98/T99 必须失败。
## 13.9 合并与多地址专项测试（G1-N1…N6）
- T105：14 张关联表迁移矩阵完整性——每张表有 FK、动作、历史归属与回滚结论；
- T106：合并原子性——中途失败后旧 Source、Endpoint、历史、审计均无半迁移状态；
- T107：历史原始归属——`checks`/`source_events`/`trusted_mapping_audit` 保留原始身份，不被全局改写；
- T108：权限不扩大——Trust/Realm/Caps 冲突未确认时合并被拒绝，不取并集；
- T109：凭据边界——合并不修改凭据文件，Node 不持有统一凭据；
- T110：并发——active Round 时合并被拒绝或 Round 先失效；迟到写入被 generation/attempt 拒绝；
- T111：旧 ID 兼容——别名/tombstone 可解析，旧 API 返回 301 或 410；
- T112：Node 聚合状态真值表——可用/部分可用/异常/未知/禁用，禁用不计失败分母；
- T113：地址修改身份——新建 Endpoint 或同 ID bump generation 的规则可验证；
- T114：HTTPS 双 IP/SNI/逐 Endpoint 端口——证书按 IP SAN 验证，SNI 不放宽校验。
