# R29 双顾问 B：G0-CANCEL-01 只读核查

## 结论与边界

- **成立，部分修复但未关闭**：在 HEAD `57401e60ad6176f976b0a52facba6c17f1642ec2`，三个 resolver 错误出口只检查父 `ctx.Err()`，未检查返回错误自身是否为取消/超时。父 context 仍有效时，resolver 返回 `context.Canceled` / `context.DeadlineExceeded`（含包装错误）会被包装为 `ErrPolicyMissing` 并增加策略缺失计数。静态证据充分，不是误报。
- **成立**：官方 `Resolve` 成功后、官方 `ResolveTarget` 前缺少新的 `ctx.Err()` 检查；若 Resolve 内取消父 context 却返回成功，仍调用 Target。候选 Target 前已有共同入口检查，但缺少紧邻调用的检查，不能把两者混称为“完全没有取消检查”。
- **误报/过时表述**：“当前入口完全没有 ctx 检查”“已有取消一定被包装”“没有任何取消测试”均不适用于本 HEAD。`gateway.go:938-940` 已有检查；三个错误出口会优先返回非 nil 的父 ctx 错误；`TestGW01_CanceledContextSkipsResolution` 已覆盖候选有效 target 的预取消。
- 这是取消契约和观测错误，**不是已证明的授权绕过**；现状错误分支仍拒绝请求。修复不能把取消变为成功，也不能回退 Node/Host/base_url。
- 本次只读核查代码与现行 R29 任务书，未运行测试、未修改仓库、未提交；未读取另一新顾问报告。本文是静态结论和拟实施方案，不是红绿实跑证明，不关闭 G1/G3/G4。

## 权威条款与证据

现行任务书：`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`。

- `1728-1742`：解析前检查 ctx；Resolve / ResolveTarget 取消与超时原样返回，不包装 `ErrPolicyMissing`，不增加 `AuthPolicyMissing()`；target-first 重排必须保留；HEAD 取消不报源失败。
- `2337-2341`：S-16a 候选 + 有效 target 预取消不得调用任何 resolver、不得计数；S-16b/c Target 返回取消/超时原样返回；S-16d 官方 sourceID=0 的 Resolve 取消保留语义；S-16e HEAD 取消不新增源失败。
- `2331-2332`、`2430-2436`：候选 target 为空/无 Target 能力均拒绝；不得回退 Node Resolve；旧 sourceID=3,target=nil 取消用例不能充当新 target-first 测试。

实现：`internal/gateway/gateway.go`。

| 路径 | 位置 | 当前行为及缺口 |
|---|---|---|
| 官方 Resolve | 943-952 | 先 Resolve；err 非 nil 时只检查父 ctx，然后计数并 `%w: %v` 包装为 PolicyMissing；resolver 自身取消链被丢失 |
| 官方 Target | 954-966 | Resolve 成功后可调用 Target；调用前无新 ctx 检查；terr 非 nil 同样只看父 ctx，再计数包装 |
| 候选 Target | 968-990 | target-first，无 Node Resolve；nil target/无能力拒绝；terr 非 nil 同样只看父 ctx，再计数包装 |

`938-940` 的共同入口检查确实存在。`694-698` 的 policyResolver 返回注入 resolver 或默认 resolver，不提供这里缺失的取消分类。

现有测试与 mock：

- `internal/gateway/gw01_policy_target_test.go:15-33` 的 `countingTargetPolicy` 只计 Resolve/Target 次数，`failTgt` 只能返回普通 `boom`，不能注入取消或回调。
- 同文件 `82-94` 的预取消测试使用候选 9 + 有效 target，检查错误类型和零调用；**未断言指标，未覆盖 deadline，未覆盖父 ctx 有效而 resolver 返回取消**。
- 同文件 `45-79` 保留候选 target-first / 缺 target / 无 Target 能力安全拒绝；`96-110` 保留官方 nil target 使用 Resolve 的成功行为。
- `internal/v2auth/v2authtest/policy.go:25-53` 的 Resolve 忽略 ctx；`59-77` 的 ResolveTarget 内部调用自身 Resolve，并构造 target 快照。不要依赖它自动制造取消。统计应以外层注入 resolver 的入口次数为准，不能把 base 的内部调用误算为 Gateway 的 Node 回退。
- `internal/metrics/auth.go:17,37,61-63`：策略缺失为包级 atomic 计数，可从输出 `mirrorlens_auth_policy_missing_total` 取前后差值。创建新 Registry 并不重置该全局计数。
- 历史 `docs/evidence/3.5.28/gateway-cancellation-audit.md:94-100` 的缺陷分类与修复方向可参考，但其中旧代码行号和“无检查/无测试”不能直接套到当前 HEAD。

## 最小修复方案（仅建议，未执行）

限定生产修改于 `withRegistryPolicy`，不重排官方/候选身份和 target-first 决策，不改 Redirect/HEAD 其他路径。

1. 保留 nil plan 透传、非 Registry 空 Host 透传和显式 Host 校验。保留现有共同 ctx 检查；在各实际 resolver 调用前检查 `ctx.Err()`，特别是官方 Resolve 成功后的 Target 前，以及候选 Target 紧邻调用处。共同入口已紧邻官方 Resolve，无需为形式重复同一检查。
2. 在三个 resolver 错误分支中，**在指标增加和 PolicyMissing 包装之前**，识别返回错误自身：

   ```go
   if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
       return nil, err
   }
   if ctxErr := ctx.Err(); ctxErr != nil {
       return nil, ctxErr
   }
   // 原 metrics.AuthPolicyMissing() 和 PolicyMissing 包装保持不变
   ```

   Target 分支用 `terr`。优先返回 resolver 原错误，保留包装链及原对象；父 ctx 已取消而 resolver 返回普通错误时，保留原有父 ctx 短路语义。不要只比较 `err == context.Canceled`，也不要一律返回 `ctx.Err()`（父 ctx 可能仍为 nil）。三个短分支直接补判断即可，不必扩展公共 helper/API。
3. 不改变普通 resolver 错误、nil target、缺 Target 能力、HTTP 未授权的拒绝行为；不引入 fallback，不把错误当作匿名成功，不增加 resolver 调用/重试。
4. 不承诺原子消除“检查后立即取消”的并发窗口：前置检查保证检查时已知取消不进入下一解析；已开始 resolver 仍必须遵守 ctx。此次新增官方阶段间检查不需扩大为全链路重构。

## 先红后绿：具名测试建议（全部待新增/执行）

建议在 `gw01_policy_target_test.go` 新增局部可编程 mock：分别配置 `resolveErr`、`targetErr`、`onResolve`、调用计数；正常返回委托既有 base。注入错误时直接返回该错误，不自行取消父 context。不要修改共享 v2authtest 的生产形状来掩盖错误。

### 必须先红的三个主测试

三个顶层测试均表驱动四项：`Canceled`、`DeadlineExceeded`、`WrappedCanceled`、`WrappedDeadlineExceeded`。包装采用 `%w`，保存所注入的 error 对象。

| 拟新增测试名 | 构造与预期调用 | 当前应红的原因 |
|---|---|---|
| `TestGW01_OfficialResolveCancellationPreserved` | sourceID=0，target=nil，Resolve 注入取消；Resolve=1、Target=0 | 当前包装 PolicyMissing 且指标增加 |
| `TestGW01_OfficialTargetCancellationPreserved` | sourceID=0，有效 HTTPS target，Resolve 正常，Target 注入取消；Resolve=1、Target=1 | 当前 Target 错误被包装且计数 |
| `TestGW01_CandidateTargetCancellationPreserved` | sourceID=9，有效 HTTPS target；Target 注入取消；Resolve=0、Target=1 | 当前候选 Target 错误被包装且计数 |

每项必须断言：输入父 `ctx.Err()==nil`（调用前后都检查）；返回 ctx 为 nil；返回 `err` 与注入错误为同一对象；`errors.Is(err, sentinel)` 为真；`errors.Is(err, v2auth.ErrPolicyMissing)` 为假；策略缺失指标增量为 0；调用次数严格如表且不重试/回退。这样即使将来改为“再包一层取消”也会被原样返回断言捕获。

### 阶段间取消：必须先红

`TestGW01_OfficialCanceledAfterResolveSkipsTarget`：父 ctx 为 WithCancel；mock Resolve 构造合法官方快照后调用 cancel，返回成功；提供有效 target。期望返回 `context.Canceled`、输出 ctx=nil、Resolve=1、Target=0、指标增量 0。现实现会进入 Target（base 忽略 ctx），因此可确定性暴露缺少阶段间 guard，不用 sleep/真实计时。

### 已有行为加严及安全护栏（不应声称它们必然先红）

- 扩展已有 `TestGW01_CanceledContextSkipsResolution`：候选有效 target，补指标增量 0；增添预过期 deadline 情况。用已过去的 deadline，不用 sleep。
- 拟新增 `TestGW01_OfficialPreCanceledContextSkipsResolution`：官方有效输入，预取消/预过期，Resolve=0、Target=0、指标增量 0；用于 S-16d 前置保护，不替代父 ctx 有效的 resolver 错误主测试。
- 拟新增 `TestGW01_ResolverOrdinaryErrorsRemainPolicyMissing`：官方 Resolve、官方 Target、候选 Target 三路径注入普通 `boom`，仍 `ErrPolicyMissing`，指标增量 1，调用次数维持各路径规则，候选不得调用 Resolve。
- 保留 `TestGW01_CandidateKnownTargetSkipsNodeResolve`、`TestGW01_CandidateMissingTargetFailsClosed`、`TestGW01_ResolverWithoutTargetCapabilityFailsClosed`、`TestGW01_OfficialNilTargetStillUsesResolve`。缺能力用例可加计数以证明没有 Resolve 回退，但不得改变其安全拒绝。

指标测试通过 `metrics.New().Handler()` 和 httptest recorder 读指标前后值，精确解析 `mirrorlens_auth_policy_missing_total` 行，不断言绝对 0，不重置全局 counter；这些用例不使用 `t.Parallel()`。若同包存在异步写计数，先隔离定向测试进程，不添加生产 reset 接口。

## 后续执行顺序与验收口径（命令仅供获准实施者，不曾执行）

1. 先只加上述三路径错误测试和阶段间取消测试，运行并保存 RED 原始输出，确认失败原因是本缺陷而非编译/夹具问题：

   ```sh
   go test ./internal/gateway -run '^TestGW01_(OfficialResolveCancellationPreserved|OfficialTargetCancellationPreserved|CandidateTargetCancellationPreserved|OfficialCanceledAfterResolveSkipsTarget)$' -count=1 -v
   ```

2. 再实施最小生产修复，同命令保存 GREEN；随后运行 `go test ./internal/gateway -run '^TestGW01_' -count=1 -v`，以及授权范围内的 Gateway 回归。
3. 本报告没有运行时结果；不得据此标记 G0-CANCEL-01 CLOSED。S-16e/HEAD 源失败归因独立保留，不以本函数单测冒充其通过；其他技术门禁也不因本报告自动通过。
