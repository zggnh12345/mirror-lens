# R29 Realm HTTP 授权窄范围核实

## 身份与范围
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`。
- 实测 HEAD：`90fb51d0c7dae6bbf65ccf3849857a340f35ec41`。
- 仅静态核实指定 Realm 策略写检查、运行期 Allows 与 R29 §26.5；未改仓库、未执行测试、未提交，未扩展审计全部 Endpoint 写入口。

## 结论
1. **CONFIRMED：指定写检查没有读取持久化 allow_plain_http。** `internal/store/endpoint_realm.go:77–95` 获取 scheme/origin，仅查询 HostCaps 行是否存在（SELECT 1），随后第 92 行向 `normalizePolicyRealms` 传入 `scheme == "http"` 作为 allowPlain。其目标读取 helper 在同文件 `201–215` 只 SELECT `node_id, scheme, origin`，未读取 allow_plain_http。因此这里的 HTTP 校验授权参数由 scheme 推导，而非 Endpoint 持久化授权 bit。
2. **CONFIRMED：运行期 Allows 对 HTTP Realm 同时要求该 bit 与完整 Origin 一致。** `internal/v2auth/policy.go:117–125` 在同 Host / 白名单分支之前统一检查 HTTP：`!p.AllowPlainHTTP || p.SourceOrigin.IsZero() || !re.Equal(p.SourceOrigin)` 任一成立即 ErrRealmDenied。即 bit 必须为真、SourceOrigin 非零、Realm 完整 Origin 相等；白名单不能绕过。`internal/store/policy.go:154–160,175–196` 的目标策略读取从 `e.allow_plain_http` 扫描 allowPlain，并构造 `AllowPlainHTTP: allowPlain != 0`；仅 bit 非零且解析为 HTTP 时构造 SourceOrigin。
3. **判断：单纯修正上述既有授权检查、使其读取并服从现有 bit，不需要新 DEC。** R29 任务书 `docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md:3179–3183`（§26.5）明确授权已明确 UI/Endpoint/Gateway 安全整改及不依赖新决策的修复，并允许既有范围内纠正性整改与 G1 事后补证并行；仍禁止代批 DEC、新范围及未授权 Schema/配置/allowlist 变更。该窄修正是向已有运行期授权语义收敛，不新增明文授权、Schema 或运行时权威源。若方案改为新增例外、改变授权语义，或实际存在未决设计冲突/Owner 缺失，则相关项必须停下，不能借本结论代批。

## 证据边界与 UNVERIFIED
- `normalizePolicyRealms`（`internal/store/policy.go:641–662`）确认 allowPlain 原样转交 primary/extra 的 normalizeRealm；未完整读取 normalizeRealm 的 HTTP 分支，故具体 HTTP Realm 写入成功实例为 **UNVERIFIED**，不把上述静态参数缺失夸大为已验证成功写入。
- 持久化 HTTP Endpoint 且 allow_plain_http=0 的实际可达创建路径、真实请求端到端结果、运行部署行为：**UNVERIFIED**。未执行测试，不能声称运行验证通过或凭据已泄露。
- 文件 Owner 是否齐全、是否存在其他未决 DEC 冲突、全部 Endpoint 写入口覆盖：**UNVERIFIED**，不在本次范围。
- 取证顶层工具调用共 4 次（含技能读取）；之后仅写本报告与计算报告哈希。一次文档搜索未限定到任务书，意外回显他人报告的搜索匹配片段；未打开他人报告全文，未使用其结论作为本报告依据。此为取证范围偏差，明确披露。

## 交付状态
只完成窄范围静态核实，不是代码修复、产品 CLOSED、G3 PASS 或 G4 验收。唯一新增文件为本报告。
