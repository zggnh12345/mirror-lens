# R29 双顾问 A：G0-CANCEL-01 只读核实

## 结论与边界

- **成立（部分整改后仍有剩余缺口）**：父 context 未取消时，resolver 返回 `context.Canceled` / `context.DeadlineExceeded`（包括包装错误），官方 Resolve、官方 ResolveTarget、候选 ResolveTarget 三条错误路径仍包装为 `ErrPolicyMissing` 并增加 `AuthPolicyMissing`。这违反 R29 冻结取消语义。
- **成立**：官方 Resolve 成功后若 context 已取消，官方 ResolveTarget 调用前没有再次短路；初始检查不能覆盖两次解析之间的取消。
- **误报/过时部分**：不能沿用 G0 原审计“完全没有 ctx.Err 前置检查、没有取消测试”的现状表述。当前代码 938–940 已有检查；`TestGW01_CanceledContextSkipsResolution` 已存在，candidate + 有效 target 的 S-16a 主路径在静态上得到保护，但该测试没有指标断言，且本次未运行，不能宣称验收通过。
- 当前仍是安全拒绝，不是放行绕过；缺陷是取消错误类别丢失、指标污染，以及已取消后的多余解析。不据此关闭 G1/G3/G4，不扩大到 Redirect、HEAD 或 G0-CANCEL-02 的实现整改。

核验仓库 `/opt/data/cache/scratch/3.5.27-impl`；HEAD 实际为 `57401e60ad6176f976b0a52facba6c17f1642ec2`，初查 `git status --short` 无输出。只读源代码/文档；未修改仓库、未执行测试、未提交，未读取另一顾问报告。本报告是静态判断与待执行方案，不是红绿运行证据。

## 现行契约证据

现行任务书：`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`。

- 1728–1742：解析前检查 `ctx.Err()`；Resolve / ResolveTarget 的取消或超时原样返回，不包装 `ErrPolicyMissing`，不增加 `AuthPolicyMissing()`；target-first 重排必须保留行为。
- 2337：S-16a，candidate + 有效 target、ctx 已取消，不调用任一 resolver、不计策略缺失。
- 2338–2340：S-16b/c，ResolveTarget 返回 Canceled / DeadlineExceeded 原样返回；S-16d，official `sourceID=0` Resolve 取消保留官方路径语义。
- 2331–2332、2430–2431：candidate 缺 target 或不支持 Endpoint 解析失败关闭；target 已知不得先走 Node Resolve，不得回退 Node 摘要。
- 2341：S-16e 是 HEAD 不记录源失败的独立要求；本次没有验证其运行结果。

`docs/evidence/3.5.28/gateway-cancellation-audit.md:94–100` 是 G0 历史发现（旧位置 756–787），不能以旧行号替代当前实现；其“完全未检查”部分已被现有 938–940 修复，取消错误本身识别缺口仍在。

## 当前实现与根因

`internal/gateway/gateway.go`：

| 路径/位置 | 当前行为 | 判定 |
|---|---|---|
| 938–940 | 有效请求进入解析分支前检查 ctx.Err | 已有保护，不应重复报“无入口检查” |
| official Resolve 943–952 | 945 调 Resolve；err != nil 时仅看 ctx.Err，否则计数并 `%w: %v` 包装 | 父 ctx 活跃但 resolver 返回取消/超时：成立 |
| official Target 954–963 | 956 调 ResolveTarget；调用前无新 ctx 检查；terr 只看 ctx.Err | 两次解析间取消仍调用 Target；resolver 自身取消被误包：成立 |
| candidate Target 969–988 | 缺 target/能力明确拒绝；981 调 ResolveTarget；terr 只看 ctx.Err | resolver 自身取消被误包：成立；已有入口检查但建议在实际 Target 调用前显式守卫 |
| 992 以后 | 身份与快照构造、HTTP 授权校验 | 不需为本项重排或放宽 |

父 ctx.Err()==nil 不等于 resolver 不会返回取消：resolver 可使用子 context、内部超时或转交底层错误。当前 `%w` 只绑定 ErrPolicyMissing，取消错误用 `%v` 丢失错误链，因此 `errors.Is(returned, context.Canceled/DeadlineExceeded)` 不再成立，指标也确实调用增加。若父 ctx 已取消且 resolver 报错，947–949 / 958–960 / 983–985 已正确返回父 ctx 错误；该子情形不是剩余误包装缺陷。

`policyResolver()` 在 gateway.go:694–699 仅选注入 resolver 或默认值，不提供额外取消保护。

## 最小修复方案（待授权实施，此报告不改代码）

1. 保留现有 938–940 与所有 target-first、缺 target/无能力 fail-closed 分支，不改函数签名、不增加 Node 回退。
2. 在三个现有解析错误处理块中，于指标和策略缺失包装前增加对错误本身的识别：`errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)`，Target 对 `terr` 同理；命中时返回原错误对象 `return nil, err/terr`，既不计数也不额外包装。建议该判断先于父 ctx.Err 检查，以满足返回 resolver 原错误的字面契约；随后保留已有 ctx.Err 兜底，普通非取消错误仍走现有拒绝与计数。
3. 在官方 956、候选 981 的实际 `ResolveTarget` 调用紧前增加 `if err := ctx.Err(); err != nil { return nil, err }`。官方检查可确定性阻止 Resolve 成功后才发生的取消；候选检查是显式解析边界防护，不应伪称能消除检查后取消的所有竞态。
4. 不必上移到 nil plan / 非 Registry 空 Host 透传之前，不借机改变已有无效请求校验优先级；本次测试使用有效 Registry plan 和两个显式 Host。
5. 不更改成功快照、身份、明文授权、Redirect 或 HEAD 逻辑。非取消 resolver 错误仍包装 ErrPolicyMissing 并计数，不能因取消修复变成成功、降级或回退。

可在现有错误块直接加判断，避免为此引入通用错误框架；`gateway.go` 已使用 `errors.Is`（例如 2295），无需凭空增加依赖。

## 需先红后绿的具名测试（尚未添加/执行）

建议测试放 `internal/gateway/gw01_policy_target_test.go`，使用 `gwPlan()`（41–43，Registry=true 且 LogicalUpstream 完整）、显式 `policyHost=identityHost="docker.io"`；candidate 使用 sourceID=9 与有效 HTTPS target `https://m.example`。官方 Resolve 使用 sourceID=0、target=nil，官方 Target 使用 sourceID=0、有效 HTTPS target。禁止用 candidate + target=nil 冒充 resolver 取消测试。

### A. 三条错误路径：应先得到明确 RED

| 建议测试名 | 注入与调用计数 | 当前静态预期 RED 原因 |
|---|---|---|
| `TestGW01_OfficialResolveCancellationIsNotPolicyMissing` | 父 context.Background；Resolve 注入取消错误；Resolve=1，Target=0 | 950–951 计数/误包装 |
| `TestGW01_OfficialTargetCancellationIsNotPolicyMissing` | 父活跃；Resolve 成功、Target 注入取消错误；Resolve=1，Target=1 | 961–962 计数/误包装 |
| `TestGW01_CandidateTargetCancellationIsNotPolicyMissing` | 父活跃；Target 注入取消错误；Resolve=0，Target=1 | 986–987 计数/误包装 |

每个测试以表驱动子例覆盖 `Canceled`、`DeadlineExceeded`、`WrappedCanceled`、`WrappedDeadlineExceeded`；包装用 `fmt.Errorf("resolver: %w", sentinel)`。共同断言：调用前后父 ctx.Err()==nil；返回 ctx==nil；返回错误与注入对象相同（原样），errors.Is 命中对应 sentinel；errors.Is 不命中 v2auth.ErrPolicyMissing；策略缺失计数增量为 0；计数精确匹配上表，无额外解析或回退。

### B. 解析之间取消：独立 RED

`TestGW01_OfficialCanceledAfterResolveSkipsTargetResolution`：用 WithCancel 父 context；官方 Resolve callback 调 cancel()，随后仍返回合法成功快照；传有效 target。断言返回 context.Canceled、ctx==nil、Resolve=1、Target=0、策略缺失计数增量 0。当前代码会进入 956；mock/base 忽略取消甚至可继续成功，因此必须首先检查 Target 调用数，避免只看最终错误造成偶然绿。无需 sleep，也无需依赖调度时机。

### C. 已有保护与安全拒绝：基线/防回归，不应要求它们先红

- 增强已有 `TestGW01_CanceledContextSkipsResolution`（82–94），补指标增量 0；可加预先超时子例（过去时间的 WithDeadline，避免 sleep）。该测试对应 S-16a，当前已有静态保护，应作为绿色基线而非声称新红测。
- 保留 `TestGW01_CandidateKnownTargetSkipsNodeResolve`（45–60）、`TestGW01_CandidateMissingTargetFailsClosed`（62–72）、`TestGW01_ResolverWithoutTargetCapabilityFailsClosed`（74–80）、`TestGW01_OfficialNilTargetStillUsesResolve`（96–110）。无能力用例建议给 resolveOnlyPolicy 加计数，明确 Resolve=0。
- 新增 `TestGW01_NonCancellationResolverErrorsRemainFailClosed`，同样覆盖 official Resolve / official Target / candidate Target，注入 errors.New("boom")。断言 ErrPolicyMissing、ctx==nil、指标增量 1、路径调用数精确，不尝试回退。此项当前应绿，约束修复不能把所有错误当取消跳过计数。

### Mock 与指标实现建议

现有 `countingTargetPolicy`（15–33）只有 failTgt 布尔值，不能注入两种取消、更不能注入 Resolve 取消/成功后 cancel。最小测试侧扩展为独立 `resolveErr` / `targetErr` 和 Resolve 成功后的 callback（或新建局部 scripted mock）；仍保留入口 resolves/targets 计数以及 base 生成合法成功快照。callback 应在 base 成功后、返回之前调用，使 official 两阶段取消可确定触发。

`internal/v2auth/v2authtest/policy.go:25` 的 Resolve 忽略 context；59–77 的 ResolveTarget 内部调用 base.Resolve。外层 `countingTargetPolicy.resolves` 只计 Gateway 对接口 Resolve 的调用，base 内部调用不经过外层计数；不要把 base 内部复用误认为 candidate Node 回退。无需为了本项修改全局共享 v2authtest。

`internal/metrics/auth.go:17,37,61–63` 显示指标是进程全局 atomic 计数，不能以绝对值 0 断言，也不应给生产增加 reset。使用现有 metrics Registry 导出端点前后读取 `auth_policy_missing_total` 并比增量；这些测试不启用 t.Parallel，避免本包并发测试污染。现有 `internal/gateway/pass_stats_test.go` 已有 `scrape` helper（搜索定位 163），具体复用前再读取其实现；本次未臆造该 helper 的参数/解析行为。

## 后续执行顺序（仅方案，未执行）

1. 只加 A/B 红测与必要局部 mock/指标读取，先跑目标测试，保存原始退出码和具名失败；必须是上述错误/计数断言失败，不能以编译失败当 RED。
2. 再实施三个错误分类守卫及 Target 调用前检查，重跑相同具名用例得到 GREEN。
3. 运行 C 的基线与非取消拒绝用例，再按所有者要求跑 Gateway 回归；不得用单个 S-16a 绿替代三路径验证，HEAD S-16e 也不能据此闭合。

供实施者使用的窄命令（本次没有执行）：

```sh
go test ./internal/gateway -run '^TestGW01_(OfficialResolveCancellationIsNotPolicyMissing|OfficialTargetCancellationIsNotPolicyMissing|CandidateTargetCancellationIsNotPolicyMissing|OfficialCanceledAfterResolveSkipsTargetResolution)$' -count=1
```

完成本次只读咨询不等于完成技术门禁。此报告没有运行测试证据，也没有任何提交或发布声明。
