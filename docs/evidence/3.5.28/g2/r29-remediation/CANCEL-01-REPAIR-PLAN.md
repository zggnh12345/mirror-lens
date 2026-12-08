# G0-CANCEL-01 修复方案与预证（R0.29）

## 结论

双顾问独立只读核查一致：**缺陷成立，部分整改后仍有剩余缺口**。当前为安全拒绝，不是授权绕过；问题是取消/超时被误包装为 `ErrPolicyMissing` 并污染指标，以及官方 Resolve 成功后才发生的取消未在 Target 前短路。

- 顾问 A：`/opt/data/cache/scratch/r29-cancel-advisor-a.md`，SHA-256 `03a37e90211bbc08b0037ce747016fd116eeb893f63a6d97c2c9fabaed6b2f7f`（已复算）。
- 顾问 B：`r29-cancel-advisor-b.md`，SHA-256 `a5274a6fb507759a54def0038de93f7b1f2288d0ef544b334cd062d11d75c7a2`（已复算）。
- 两线同基础模型 gpt-6.1-sol、独立会话，均绑定 HEAD `57401e6`，未运行测试、未改代码、未提交；结论为静态判断，不关闭任何门禁。

## 契约依据

R0.29 `docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`：

- `1728-1742`：解析前检查 ctx；Resolve/ResolveTarget 的取消与超时原样返回，不包装 `ErrPolicyMissing`，不增加 `AuthPolicyMissing()`。
- `2337-2341`：S-16a 候选+有效 target 预取消不得调用/计数；S-16b/c Target 取消与超时原样返回；S-16d 官方 `sourceID=0` Resolve 取消保留语义；S-16e HEAD 取消不记录源失败。
- `2331-2332`、`2430-2436`：候选缺 target 或无 Target 能力一律 fail closed，不得回退 Node Resolve。

## 现状（`internal/gateway/gateway.go`）

| 路径 | 位置 | 缺口 |
|---|---|---|
| 入口检查 | 938-940 | 已存在，保留 |
| 官方 Resolve | 943-952 | 仅看父 `ctx.Err()`；resolver 自身取消被 `%v` 包装为 PolicyMissing 并计数 |
| 官方 Target | 954-966 | 调用前无新 ctx 检查；`terr` 同样只按父 ctx 分类 |
| 候选 Target | 968-990 | target-first 与 fail-closed 保留；`terr` 同样只按父 ctx 分类 |

## 最小修复（仅本函数，不扩面）

1. 三个错误分支在计数与包装前先识别 `errors.Is(err, context.Canceled)` / `errors.Is(err, context.DeadlineExceeded)`，命中则返回原错误对象，不计数、不包装。
2. 保留随后 `ctx.Err()` 兜底（父 ctx 已取消、resolver 返回普通错误时仍返回父错误）。
3. 官方 Target 与候选 Target 调用紧前各加一次 `ctx.Err()` 检查，覆盖两阶段之间发生的取消。
4. 不改函数签名、target-first、缺 target/无能力的 fail-closed、成功快照与身份、Redirect/HEAD、非取消错误的 PolicyMissing 计数语义；不引入 Node 回退或重试。

## 先红后绿具名测试

新增 `internal/gateway/r29_cancel_test.go`：

- `TestGW01_OfficialResolveCancellationPreserved`（sourceID=0，target=nil）
- `TestGW01_OfficialTargetCancellationPreserved`（sourceID=0，有效 target）
- `TestGW01_CandidateTargetCancellationPreserved`（sourceID=9，有效 target）
- `TestGW01_OfficialCanceledAfterResolveSkipsTarget`（Resolve 内 cancel）
- `TestGW01_NonCancellationErrorsRemainPolicyMissing`（普通错误仍计数）
- 扩展 `TestGW01_CanceledContextSkipsResolution`：补指标增量 0

前四项须先 RED，修复后 GREEN；后两项为护栏，当前应绿。断言含：父 ctx 前后均有效、返回 ctx=nil、错误为注入对象本身、`errors.Is` 命中且不命中 PolicyMissing、指标增量精确、调用次数精确无回退。

## 边界

本文件只登记方案与预证，不构成修复完成或 G0-CANCEL-01 关闭。RED/GREEN 原始输出另存后随提交归档。
