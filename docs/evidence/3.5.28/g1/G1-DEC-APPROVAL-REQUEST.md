# 3.5.28 G1 启动前置：DEC 批准请求

状态：待所有者裁决（不是批准记录，不改变任何 DEC 状态）
基线：任务书 R0.26（Blob f3f89bfc…，HEAD d50bbcd…）；G0 证据 27 份，裁决 `G0_COMPLETED_WITH_FINDINGS`
依据：R0.26 §14 DEC 表；G0 `g0-findings.md` 的 7 P0 / 49 P1 / 25 P2

## 0. 为什么现在停下

任务书 §8.4：任一 P0/P1 未关闭，相关 G1 子门禁必须 BLOCKED；§14：DEC 只能由所有者批准，Agent 不得代批。
G0 已证明这些不是“文档没写”，而是“代码没按文档执行”。G1 要把处置口径冻结成可实施契约，第一步就是批准 DEC。
推荐值均取自 R0.26 现有规定；批准后仍需设计一致性检查与独立复核，不等于 G1 PASS，更不等于 G2 动代码。

## 1. Endpoint / Realm（7 项）

| DEC | 决策问题 | 推荐值（R0.26） | 关闭的 G0 缺口 | 若拒绝/暂缓 |
|---|---|---|---|---|
| EP-009 | 零 Endpoint / 零 enabled 怎么处理 | 方案 A：二者都是合法“不可路由”状态；不回退 base_url；空集合退役需 `confirm_retire_all`；首个 Endpoint 可 disabled；Realm 初始化写 `skipped_no_endpoint`；拨号/探测/TLS 诊断/信任全部 fail closed | EP-P0-01；EP-P1-07/09/10 的前提 | 代码继续用 base_url 兜底拨号，EP-P0-01 无法关闭，G1-UI-ENDPOINT 保持 BLOCKED |
| EP-010 | Realm 显式编辑的完整契约 | Endpoint 级 GET/PUT/PATCH/DELETE；旧 Node 级写入口统一拒绝；`BEGIN IMMEDIATE` 内重验归属/状态/Host；只改目标行；补齐 health/caps/recovery/event 副作用且不复活 `source_host_caps.enabled`；Node×Host 粗粒度失效；HTTP 例外按目标 Endpoint origin + `allow_plain_http`；COMMIT 后失效缓存 | EP-P0-02、G0-REALM-P0-01；多个 Realm P1 | 旧 PATCH / 旧 Node 级 Realm 接口继续可写，P0 不关闭 |
| EP-002 | Realm 既有策略从哪里快照 | 仅从当前 preferred+enabled 的未退役 Endpoint 按相同 Registry Host 快照；不迁移既有 Realm 行 | Realm 快照来源类 P1 | 可能从 disabled/退役行复制策略，产生错误授权 |
| EP-003 | 批量与单条写入的事务边界 | 同一 `*sql.Conn` 上 `BEGIN IMMEDIATE`；校验/配额/状态/Realm/退役/插入全部同事务；所有入口（含 AddSource 初始创建）共用边界 | EP-P1-05 等事务类 P1 | 半套写入、补偿失败、状态与 Realm 不一致 |
| EP-006 | Realm 的 Host 集合与默认种子 | Host 集合=该 Node 全部 `source_host_caps.host`（含 disabled）；缺策略且无默认则整笔拒绝，不静默跳过；缺可继承策略时按 `DefaultRealmsFor(host)`/MCR 特例初始化；**BaseURL Realm 建议保留为 primary（仅 baseHost != repoHost 时），需你确认** | Realm 默认种子/disabled Host 类 P1 | disabled Host 被跳过或整笔成功假象 |
| EP-007 | preferred / enabled 与 gen | 每 Node 最多一个 preferred；preferred 必须 enabled；停用清 preferred；启用不恢复；切换时旧/新两端 gen 失效；单项与批量统一为“仅有效状态变化 bump gen” | preferred/gen 类 P1 | 在途票据失效范围不确定，切换后旧票据可能继续写 |
| EP-008 | 批量新建 Endpoint 的 `allow_plain_http` | 新建行 HTTP/HTTPS 均为 0（默认拒绝明文授权）；自动设 1 需独立批准 | Realm/HTTP 例外类 P1 | 批量新建静默放开明文凭据 |

## 2. FakeIP / Resolver / Token / Redirect（8 项）

| DEC | 决策问题 | 推荐值（R0.26） | 关闭的 G0 缺口 | 若拒绝/暂缓 |
|---|---|---|---|---|
| FIP-001 | FakeIP6 与 AllowPrivate 的边界 | Gateway 作用域独立分类；通用 `AllowPrivate` 不授权 FakeIP6 | IP 分类 P1-3；GW/Probe 作用域 | FakeIP6 被 `AllowPrivate` 误放行 |
| FIP-002 | IP 地址分类的唯一入口 | 单一分类器；先 `Unmap()`，再识别 FakeIP | P1-2；R/OB 分类分叉 | 同一地址在不同路径分类不同 |
| FIP-003 | DNS 混合结果 | 完整结果一旦出现 FakeIP，所有非空 RRset 必须严格满足族规则，否则整组拒绝 | Resolver 混合规则 | 半 FakeIP 结果被接受，泄漏真实地址 |
| FIP-005 | Resolver / Canary 故障 | Resolver 故障不 fallback；Canary 失败只关闭 FakeIP，公网继续走同一 Resolver | Resolver 降级类 P1 | 故障时静默换 DNS，绕过策略 |
| FIP-006 | Resolver 地址与 Loopback | 仅接受 `IP:port`；默认拒绝 Loopback。**建议批准“默认拒绝”** | Resolver 地址 P1 | Loopback Resolver 可指向本机任意服务 |
| FIP-009 | Token Transport | 所有模式始终独立 Guard/Transport/连接池；FakeIP 启用时用专用 Resolver 但拒绝 FakeIP | Token/Transport P1；GW-01 相关 | Token 与普通流量共用连接池/Guard，跨作用域泄漏 |
| FIP-010 | Redirect 分层逐跳校验 | 普通、Registry、Token 三层逐跳校验；目标分类 + no-reauth + 逐跳状态 | GW-01/02、R-01/02、R-03/04/05/06/07 | P0 Redirect 无法关闭 |
| FIP-011 | Token cache 绑定 | Endpoint / Policy / Guard 代际绑定 | Token cache P1；R-02/R-05 | 切换 Endpoint/Guard 后旧 Token 仍被复用 |

## 3. 需要你在批准时一并明确的两个子项

1. **EP-006 的 BaseURL Realm**：推荐“保留为 primary，仅当 baseHost != repoHost”。若不同意，请明确改为“丢弃 BaseURL Realm，全部按 DefaultRealmsFor”。
2. **FIP-006 的 Loopback**：推荐“默认拒绝”。若你要保留 Loopback 例外，请给出适用条件（否则按拒绝实施）。

## 4. 另一个 G1 门禁：UI §16 路径

R0.26 要求 G1-UI 实施前，`docs/3.5.28-ui-fixes.md` 的 §16 必须二选一：
- 正式合并修订稿，并更新 `UI_SPEC_BLOB_SHA`；或
- 你书面豁免，登记豁免文本/日期与至少 `:513`、`:518-519`，令 `UI_EFFECTIVE_SPEC_BLOB_SHA=UI_REVISION_BLOB_SHA`。

当前 `UI_MERGE_OR_WAIVER_STATUS=PENDING`，因此 G1-UI 不能进入。请你选择“合并”还是“豁免”。

## 5. 批准后的执行顺序（不跳步）

1. 新建 `decision-register.md`，逐项登记 APPROVED 及批准依据（你本人批准句）；
2. 按批准值检查 R0.26 设计一致性，必要时新建 R0.27 修订稿（不覆盖 R0.26）；
3. 关闭 G0 P0/P1 中属于设计口径的部分，更新 G1 阻断矩阵；
4. 三线独立复核 G1 设计；P0/P1 全关后才谈 G1 PASS；
5. G1 PASS 后仍需你单独给出 G2 文件级生产修改授权，才动代码。

## 6. 批准方式

回复示例：
- `EP/FIP 全部按推荐批准；EP-006 保留 BaseURL Realm；FIP-006 默认拒绝 Loopback；UI 选择合并`
- 或逐项列出要改的 ID 与取值。

只回复“开始/继续”不构成 DEC 批准；本文件也不构成任何批准。
