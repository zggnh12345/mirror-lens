# R29 Realm HTTP 持久化授权窄核（B2）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 实际 HEAD：`90fb51d0c7dae6bbf65ccf3849857a340f35ec41`
- 性质：静态只读顾问；仅输出本报告，不测试、不改代码、不提交、不读取其他审查线报告。工作树与 HEAD 的逐文件等价性：UNVERIFIED。

## 结论

**`scheme == "http"` 不足以授权 HTTP Realm。当前 Endpoint Realm 写入检查漏读目标 Endpoint 的持久化 `allow_plain_http`，与 R29 §3.8.6 和运行时 `PolicySnapshot.Allows` 不一致。**

证据：
1. `internal/store/endpoint_realm.go:77-95`：取得目标 scheme/origin，确认 Node×Host 能力行存在，解析 origin，然后在 :92 将 `scheme == "http"` 当作 `normalizePolicyRealms` 的 allowPlain。目标查询 :189-215 仅 SELECT `node_id, scheme, origin`，未读取 `allow_plain_http`。
2. `internal/store/policy.go:641-662`：primary 和全部 extra 都经过相同规范化。`:713-750` 已拒绝 userinfo/query/fragment、非空非根路径，并对 HTTP 要求 allowPlain 且完整 Origin 全等。因此 HTTP 目标即使持久化授权为 0，只要 HTTP Realm 与其 Origin 相同且其余前置成立，静态分支仍可接受并写入。这里不是声称只判断 scheme、完全不判断 Origin；缺失的是独立的持久化授权条件。
3. `internal/v2auth/policy.go:41-46,117-125`：AllowPlainHTTP 明确只来源于 `source_endpoints.allow_plain_http`，不得从 target scheme 推断；任何 HTTP Realm 必须同时满足 AllowPlainHTTP、SourceOrigin 非零和完整 Origin 全等。不能把错误持久化等同于已证实运行时凭据外泄：快照构建实际接线、端到端行为与现有数据均 UNVERIFIED。

## R29 依据与最小方案

任务书：`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`。

- §3.8.6（894-910）：HTTP Realm 必须同时满足目标自身 origin 为 HTTP、目标持久化授权为 1、Realm 完整 Origin 全等及 URL 安全约束；禁止借用 base_url/其他 Endpoint，禁止 HTTPS 目标接受 HTTP Realm，Realm API 只读不写授权字段。
- §3.3 授权规则（439-459）：持久化授权不是 scheme 派生值；AddEndpoint 和 BatchUpdateEndpoints 新建默认为 0，不得借整改自动开为 1或回填历史行。
- §26.5（3179-3183）：既有 Endpoint/Gateway 安全范围内、不依赖新决策的纠正性整改可执行；新 DEC、文件 Owner 缺失或设计冲突须停相关项；不得扩 Schema、配置、allowlist、第二权威源、发布范围。本顾问任务的“不修改/不测试/不提交”限制仍优先约束当前会话。

最小可修边界（供有实施权限会话执行）：
1. 在已有 `BEGIN IMMEDIATE` 的目标读取中，按精确 endpoint_id 读取该目标的 `allow_plain_http`；保留 Node 归属/退役校验。可扩展目标 helper 返回值（同步其现有调用点），或在同一 conn/事务内补充精确目标查询；不得事务外预读，也不得按 Node/preferred/base_url 猜授权。
2. 规范化的 allowPlain 改为“目标实际 origin 为 HTTP 且该目标持久化 allow_plain_http==1”；保留现有完整 Origin 比较及 primary/extra 统一校验。scheme 列不应替代已解析 origin 的 scheme；可同时保留列检查，但不可仅凭列放行。
3. 不修改授权位，不调整 Allows，不迁移/清理历史策略，不触碰 Schema、allowlist、Endpoint 创建语义或其他线。保持目标行作用域、代次/CAS、现有事务副作用和失败回滚。
4. HTTP 例外不满足应继续走 Realm 校验错误；任务书 :930 要求 API `realm_invalid`/400。当前 API 错误映射未核验：UNVERIFIED，实施时只核该映射，不顺带扩展 API。

## 建议后续验证（本次均未运行）

- HTTP 目标 allow_plain_http=0：同 Origin HTTP primary/extra 各应拒绝，策略、gen、事件与副作用均无变化。
- HTTP 目标授权=1：同完整 Origin 允许；不同 Host/有效端口拒绝。
- HTTPS 目标即使授权位=1仍拒绝 HTTP Realm；不得借同 Node 其他已授权 Endpoint 放行。
- HTTPS Realm 既有行为保持；非法 URL 拒绝；跨 Node/退役边界不退化。
- 检查事务内读取授权及拒绝整笔回滚，实施后再以具名测试/原始日志和独立复核闭环。本报告不构成 CLOSED、G3 PASS 或 G4 验收。

## 未核实项

测试与部署效果、API 错误映射、运行时快照填充链、全部其他写入路径和既有测试覆盖：UNVERIFIED。无运行结果，不认定凭据泄漏；本次仅确认静态持久化校验缺口与已批准修复边界。
