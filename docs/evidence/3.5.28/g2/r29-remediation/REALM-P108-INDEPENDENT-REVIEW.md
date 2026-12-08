# Realm P1-08 独立静态审查

## 结论

**STATIC_ACCEPT_WITH_TEST_GAPS：本次窄范围生产修复静态可接受，未发现阻断性代码缺陷；有非阻断性测试覆盖缺口。** 这不是动态测试通过、不是全范围 G3/G4 PASS，也不是产品项最终 CLOSED。

- 审查树：`/opt/data/cache/scratch/3.5.27-impl`。
- 实测 HEAD：`90fb51d0c7dae6bbf65ccf3849857a340f35ec41`。
- 审查对象：未提交 `internal/store/endpoint_realm.go`（7 行新增、2 行删除）及新增 `internal/store/r29_realm_http_test.go`。
- 方法：只读源代码、Git 差异与 HEAD 基线、R29 任务书指定条款；未运行测试、构建、变异注入或数据库操作，未修改仓库、提交或推送。未读取归档顾问报告及红绿日志；用户给出的“先红后绿”不作为已独立验证的事实。

## 条款及实现核对

### 1. 目标 Endpoint、Node 归属及授权来源

`endpoint_realm.go:77–85` 先在当前事务连接上调用 `endpointRealmTarget`，再以同一个 `endpointID` 查询持久化 `allow_plain_http`。目标校验函数在 `194–220` 读取 Node retired 状态，读取 Endpoint 的 node_id、scheme、origin，拒绝不存在、跨 Node、退役 Endpoint。随后按全局 Endpoint ID 取授权位安全：归属已在同一写事务内验证，不存在检查后被其他写事务替换归属的窗口。该查询没有使用 Node base_url，也没有从同 Node 其他 Endpoint 借授权。

### 2. 事务、失败及回滚（R29 §3.3）

`endpoint_realm.go:62–75` 使用单一 `*sql.Conn` 执行 `BEGIN IMMEDIATE`，注册失败回滚；新增读取、归属重验、Host 存在性检查均使用此连接，未混入 `*sql.Tx` 或事务外数据库读取。授权查询/Scan 错误直接返回，触发既有回滚，不会静默放行。Realm 校验 `93–100` 在策略写入 `122–132` 及副作用 `133–138` 之前；无授权 HTTP 因而不会走入这些写入。提交及回滚结构未改变。

以上是控制流静态判断，不宣称实际复现了并发竞争、锁冲突或 COMMIT 失败回滚。既有提交后再读 policy_gen 的行为未被本次变更改变，本报告不把整个 Realm 子系统扩展认证为完全符合所有条款。

### 3. allow 位及 HTTP/HTTPS、Origin（R29 §3.8.6）

`endpoint_realm.go:97` 新条件为 `epOrigin.Scheme() == endpoint.HTTP && allowPlain == 1`：

- HTTP 目标仅在自身持久化位恰为 1 时允许进入 HTTP 窄例外；0 及其他非 1 整数不放行，NULL/读取失败返回错误。
- HTTPS 目标即使位为 1，也不会接受 HTTP Realm。
- scheme 来自目标自身 origin 的解析结果，不再仅信任独立 scheme 列，符合 §3.8.6 对 origin 的明确要求；合法、内部一致的数据中不改变原有 scheme 判定。
- `policy.go:743–750` 的 `Endpoint.Equal` 检查仍然存在；`endpoint/endpoint.go:45–66,87–103,157–168` 表明它比较规范化后的 scheme、host、有效端口，默认端口会补齐，并非只比较 Host。
- `policy.go:719–727` 继续拒绝 userinfo、非空 query/fragment、非空且非 `/` 的路径，因此路径穿越及携带参数的 URL 不会因本修复获准。
- HTTPS Realm 的既有按 Host 规范化、忽略端口及 IP Host 限制仍在原 helper 内，本次没有扩大其授权或重写其行为。

### 4. primary/extra 及无关行为

`policy.go:641–662` 将同一个 allowPlain 和 epOrigin 同时用于 primary 和每个 extra；extra 先规范化再去重，不能通过重复项绕过 HTTP 校验。本次未改 helper，也未改变数量上限、去重和 HTTPS 规范化。

新增语句只有 SELECT；没有写 `allow_plain_http`，没有写 Endpoint gen/enabled/preferred，没有更改 Schema、迁移、allowlist 或创建入口。策略更新目标仍是 `(endpoint_id,host)`；CAS/createOnly、policy_gen、自带 Node×Host caps/health/recovery 失效及事件调用没有改动。修改收窄了此前“HTTP scheme 即可放行”的错误条件，属于 §26.5 已明确范围内安全整改，不构成新授权；该条款不赋予本报告正式门禁、推送或发布权限。

## 回归测试是否抓住旧缺陷

`r29_realm_http_test.go:9–58` 调用真实 `PutEndpointRealmPolicy`，不是只测手工布尔参数的 helper。两种子场景分别将与 HTTP 目标完整 Origin 相同的 HTTP Realm 放入 primary，或放入 extra（primary 为合法 HTTPS）。测试先确认目标持久化位为 0，写入时关闭代次检查并允许替换已有策略，随后要求返回错误、整份策略读模型不变、授权位仍为 0。

HEAD 基线 `endpoint_realm.go` 使用 `scheme == "http"`；在这些输入下，该条件为真，完整 Origin 也相等，primary/extra 的规范化均不应拒绝，Host 来自 fixture 的 quay.io 且策略已由测试前置读取确认存在。因此从源码路径可判定，旧分支会越过本应拒绝的授权校验，并使“必须拒绝”断言失败，策略代次等变化也会被 DeepEqual 断言发现。这说明测试针对真实旧缺陷而非无关 helper 或恒真断言。**本审查没有执行旧代码/新代码，不能据此声称已独立获得 RED/GREEN 运行结果。**

## Findings

### R29-REALM-TEST-01（非阻断，test gap）

- 位置：`internal/store/r29_realm_http_test.go:9–58`。
- 当前新增测试只覆盖目标 HTTP 且授权位 0 的 primary/extra 拒绝。它不能单独防止把所有 HTTP 一律拒绝的过度修复，也不直接验证目标与邻居授权位隔离、HTTPS 目标持有 1 时仍拒绝 HTTP、不同 Host/port 拒绝、授权读取失败的事务清理。
- 现有 `realm_normalize_test.go:33–45` 提供 helper 层的精确 Origin/不同端口/HTTPS 目标示例，但不能替代生产 writer 对持久化位的接线测试。
- 建议后续补生产入口矩阵：目标 HTTP+1 精确 Origin 的 primary/extra 成功且授权位不变；目标 HTTP+0、邻居 HTTP+1 仍拒绝；目标 HTTPS+1 拒绝 HTTP；目标 HTTP+1 的不同 Host/port 拒绝。必要时补失败时 caps/health/recovery/event 无变化断言。
- 分类：测试增强建议，不是已证实的生产缺陷；当前实现源码已正确约束这些授权条件。不因此宣称现有全仓测试缺失（本次未全量盘点所有测试）。

## 验证边界

本报告仅独立接受当前窄范围修复的静态正确性；不继承归档材料结论，不承诺已通过完整回归，也不替代最终提交身份上的独立 G3/G4。仓库未被本审查写入；唯一交付写入为本报告。
