# 3.5.28 G0 Gateway 取消语义审计

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`（Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`）
- 范围：`withRegistryPolicy()`、PolicyResolver 的 `Resolve`/`ResolveTarget`、HEAD 取消的源失败记账
- 方法：静态调用链审查；未运行 Go 测试，不把静态结论写成运行时通过
- 执行者：Hermes G0 subagent
- 生成日期：2026-12-06

## 任务书要求

任务书 §5.7.2“3.5.29 取消语义兼容”（`:1705-1719`）要求：

- `withRegistryPolicy()` 在策略解析前检查 `ctx.Err()`；
- `Resolve` / `ResolveTarget` 返回 `context.Canceled` / `context.DeadlineExceeded` 时原样返回；
- 不包装为 `ErrPolicyMissing`，不增加 `AuthPolicyMissing()`；
- `ctx.Err()` 检查必须在任何 Endpoint/Node 解析和 Redirect 分类之前；
- HEAD 客户端取消不调用 `reportSource(false)`。

## 调用链事实

### 1. `withRegistryPolicy()` 缺少前置取消检查

`internal/gateway/gateway.go:756-786`：

```go
func (g *Gateway) withRegistryPolicy(ctx context.Context, plan *adapter.Plan, sourceID int64, logicalHost string, target *url.URL) (context.Context, error) {
	if plan == nil {
		return ctx, nil
	}
	...
	p, err := g.policyResolver().Resolve(ctx, sourceID, host)
	if err != nil {
		metrics.AuthPolicyMissing()
		return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	...
	if target != nil {
		if tr, ok := g.policyResolver().(v2auth.TargetPolicyResolver); ok {
			tp, terr := tr.ResolveTarget(ctx, sourceID, host, target)
			if terr != nil {
				metrics.AuthPolicyMissing()
				return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, terr)
			}
			...
```

事实：

- `:760-770` 只处理逻辑 Host 空值；随后直接调用 `:771` 的 `Resolve`，没有任何 `ctx.Err()` 前置短路。
- `:772-774` 把 `Resolve` 的任何错误包装成 `ErrPolicyMissing`，并调用 `metrics.AuthPolicyMissing()`；`context.Canceled`/`DeadlineExceeded` 会被包成策略缺失。
- `:781-785` 对 `ResolveTarget` 重复同一模式；取消/超时同样被包成 `ErrPolicyMissing`。
- `:779-781` 的 `ResolveTarget` 只在 `:771` 的 `Resolve` 成功后才调用，因此取消时仍可能先访问 Node 级策略，再进入 target 解析。

判定：`CONTRADICTION`，P1。

### 2. Store 层返回原始 Context 错误

`internal/store/policy.go:46-105`：

- `:63` 使用 `p.s.db.QueryRowContext(ctx, ...)`。
- `:70-72` 对 `sql.ErrNoRows` 返回 `ErrPolicyMissing`；其他错误 `:73-75` 原样 `return err`。
- `:81` 第二次 `QueryRowContext(ctx, ...)` 也原样返回非 `ErrNoRows` 错误。

因此数据库驱动在 Context 取消/超时时会返回 `context.Canceled` / `context.DeadlineExceeded`；但 `withRegistryPolicy()` 在 `:773-774` / `:783-784` 把它重新包装成 `ErrPolicyMissing`。这与任务书“原样返回、不包装”直接矛盾。

### 3. HEAD 取消的源失败记账

- `internal/gateway/gateway.go:1131-1136`：`if ctx.Err() == nil { ... report ... }`，客户端取消时不报告源失败。
- `internal/gateway/gateway.go:2123-2136`：`isSourceFault()` 对 `context.Canceled` 返回 `false`。
- `internal/gateway/gateway.go:1125-1127`：`!isSourceFault(err)` 走 `settleAbort`，不换源、不记源站。

判定：这部分与任务书一致，`CONFIRMED`；但不能抵消 `withRegistryPolicy()` 的 P1。

## 测试矩阵对照

任务书 §9.5.1 的取消用例要求：

- `S-16a`：candidate + 有效 target，ctx 已取消 → 返回 `context.Canceled`；不得调用 `Resolve`/`ResolveTarget`；不得计 `AuthPolicyMissing`（`:2314`）。
- `S-16d`：official `sourceID=0` 的 `Resolve` 取消 → 原样返回（`:2317`）。
- `S-16e`：HEAD 客户端取消 → 不调用 `reportSource(false)`（`:2318`）。

当前代码：

- `S-16a` 不成立：`:771` 先调用 `Resolve` 且此前未检查 `ctx.Err()`；`:766` 计 `AuthPolicyMissing`。
- `S-16d` 不成立：`withRegistryPolicy()` 对 official 路径同样包装 `Resolve` 错误。
- `S-16e` 在静态代码上成立（`gateway.go:1131-1136`、`:2123-2136`），但需运行时测试确认。

当前测试目录中未发现针对 `withRegistryPolicy()` 取消的 Go 测试；`internal/gateway/attribution_test.go:32` 只验证取消错误不被归因到源，不覆盖策略解析前置短路。

## 发现

### G0-CANCEL-01（P1）

- 位置：`internal/gateway/gateway.go:756-787`
- 矛盾：任务书要求策略解析前检查 `ctx.Err()` 并原样返回取消/超时；实现未检查，且把 `Resolve`/`ResolveTarget` 的取消/超时错误包装为 `ErrPolicyMissing`，同时增加 `AuthPolicyMissing()`。
- 影响：客户端取消会被记录为策略缺失，可能污染指标、误导排障；违反 3.5.29 已冻结的取消语义。安全上仍是 fail closed，不会放行请求，但契约不成立。
- 修复要求（G2 阶段，不在 G0 执行）：在 `withRegistryPolicy()` 入口、`Resolve` 前、`ResolveTarget` 前检查 `ctx.Err()`；对 `errors.Is(err, context.Canceled/DeadlineExceeded)` 原样返回，不包装、不计数；补 `S-16a/S-16d` 对应测试，并确认 `S-16e`。
- 状态：`OPEN`

### G0-CANCEL-02（P2）

- 位置：`internal/gateway/registryprivate.go:345-374`
- 事实：`authSnapshot()` 在 `AuthorizeCredential` 返回 `ErrCredentialStale` 时用 `context` 重新 `Resolve`；重新解析错误直接返回原错误（`:355-357`），但 `credential()` 的错误路径未区分取消。该函数不负责 `withRegistryPolicy()` 的取消语义，暂不单独计 P1。
- 影响：取消可能进入凭据 stale 重解析路径，增加一次无意义查询。
- 修复要求：G2 统一在调用链入口短路取消；`authSnapshot()` 保持现有 fail-closed 行为并补取消用例。
- 状态：`OPEN`

## 边界

- 本审计只读静态代码；未运行 Go 测试，未修改任何生产代码。
- `S-16e` 的静态事实不等于运行时通过。
- 不构成 G1 设计通过、G2 实施授权、发布或冻结。
