# 3.5.27 兼容性矩阵（G1-4，PROPOSED）

- 性质：G1-4 兼容性验收。来源：计划书 §8、D1/D2/D7/D8 §12。
- 硬约束：旧 ID 经 `source_id_aliases`（任务书 L1765）解析；A/B 方案下兼容行为并列；不预选。

## COMP-01 旧 sources.id 解析
- 初始数据：迁移前 sources.id=旧 ID，迁移后映射到新 Node/Endpoint。
- 操作：用旧 ID 调 API/书签。
- 预期：经 `source_id_aliases` 解析到新身份；301 vs 410 口径按 DEC-002 参数化（OPEN）。
- 不变量：DM-017、API-006；旧 ID 不重用（R-09）。
- 验收条件：旧 ID 无法解析或解析到错误身份判失败。

## COMP-02 base_url 反查（ByURL）
- 初始数据：同 Origin 多 Endpoint（variant 不同）。
- 操作：按 base_url 反查。
- 预期：返回候选集合而非单条；A/B 下反查路径分别成立（A-F01 联合方案）。
- 不变量：DM-008、API；不假设 base_url 唯一。
- 验收条件：反查因 UNIQUE 假设报错或漏返判失败。

## COMP-03 缓存键跨 Endpoint/跨迁移稳定
- 初始数据：相同内容的两个 Endpoint；迁移前后。
- 操作：比较缓存键与命中。
- 预期：缓存键不含 Node/Endpoint ID（CA-001）；A/B 表结构不进缓存键，迁移无需清缓存。
- 不变量：跨 Endpoint 同内容同键；切换丢弃 `.part`（CA-002）。
- 验收条件：缓存键含身份导致跨 Endpoint 未命中判失败。

## COMP-04 合成 digest 有意兼容
- 初始数据：`X-ML-Digest: request` 头。
- 操作：带该头请求，观察是否被当验证结果消费。
- 预期：有意兼容 C-F03；D6/D8 不把该请求头当验证结果。
- 不变量：CA 与 SC/API 对该头口径一致。
- 验收条件：合成 digest 被误当权威验证结果判失败。

## COMP-05 X-ML-Source 流式换源观测
- 初始数据：请求级 Endpoint 切换场景。
- 操作：发起切换请求，观察观测渠道。
- 预期：保持现状 + 最终 Endpoint 可判定观测；新增字段与否按 DEC-007 参数化（OPEN）。
- 不变量：CA-006、API-010；不预选字段名。
- 验收条件：切换后无法判定最终 Endpoint 判失败。

## COMP-06 投影列不权威写回
- 初始数据：旧库 status/trusted 为旧值。
- 操作：迁移后读取 Node/Endpoint 状态。
- 预期：投影列由聚合重算，非旧值复制；生命周期态与健康态分离（A-F07）。
- 不变量：DM-015、API-002；DEC-010 三分支参数化。
- 验收条件：旧投影值被当权威判失败。

## 状态声明
PROPOSED 层。DEC-002/007/010 保持 OPEN，301/410、X-ML-Source 字段、健康分支均参数化。
