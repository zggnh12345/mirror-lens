# CANCEL-01 独立只读审查

## 结论

**限定范围静态审查通过；动态验收待主控唯一 race 回归。** 未发现本次 diff 引入或遗留于三个目标错误出口的可证实代码缺陷。此结论仅覆盖 CANCEL-01 的 `withRegistryPolicy` 修复及所列测试，不宣布整份 G1/G3/G4 关闭，也不代表 HEAD/Redirect 全链路已验收。

基线 HEAD：`57401e60ad6176f976b0a52facba6c17f1642ec2`。
审查输入：工作树 `internal/gateway/gateway.go`、`internal/gateway/gw01_policy_target_test.go` 的 git diff（含相关上下文），新增 `internal/gateway/r29_cancel_test.go` 全文；R29 总任务书 1728–1742、2331–2341、2430–2436 行。
未阅读两份 CANCEL-01 顾问意见或实施计划。未修改仓库文件，未运行测试、构建、变异注入、提交或推送。仅创建本报告；未取得或替主控解释 race 结果。

## 已核实的代码与断言

1. **取消错误原对象**：官方 Resolve、官方 ResolveTarget、候选 ResolveTarget 三个 `err != nil` 出口均先以 `errors.Is` 识别 Canceled/DeadlineExceeded，再直接返回原 `err`/`terr`。这一顺序先于 `ctx.Err()`，因此即使 resolver 错误带包装，也不会被父 context 的裸 sentinel 替换。未重新包装、未丢失 resolver 错误对象。
2. **指标**：三个取消返回均位于 `metrics.AuthPolicyMissing()` 之前；已有入口 `ctx.Err()` 检查也先于 resolver 调用。新增测试对三个出口的四类取消错误分别检查指标增量为 0，既有有效 target 的预取消测试补充了指标增量为 0。普通错误三个出口仍计数一次并返回 ErrPolicyMissing，新增测试有对应精确增量断言。
3. **target-first**：候选分支仍只执行 ResolveTarget，不执行 Node Resolve。候选 target=nil、不支持 TargetPolicyResolver 的原 fail-closed 分支不变，无任何取消后的 Node fallback。新增候选取消测试逐例要求 resolves=0、targets=1；既有成功、缺 target、无能力测试未被改写成宽松断言。
4. **两阶段边界**：两个 ResolveTarget 调用前均新增 ctx.Err 检查。官方 Resolve 成功期间取消后不会再调用 Target；新增 `OfficialCanceledAfterResolveSkipsTarget` 利用同步 onResolve 回调确定性触发，检查 nil 返回 context、取消错误、Target 零调用和指标零增量，不依赖 sleep 或竞态概率。
5. **安全拒绝**：普通 resolver 错误仍返回 nil context 与 ErrPolicyMissing；候选缺 target/缺能力、HTTP 明文授权、身份构造校验和最终快照绑定没有被本次 diff 移动或放宽。取消返回也不绑定新的策略 context。该结论是差异级保留性判断，不声称重验所有安全门。
6. **测试判别力**：新增三个取消测试使用仍有效的 Background context 注入 sentinel/包装 sentinel，能静态区分旧代码的“仅查 ctx.Err 后包装 PolicyMissing”缺陷；`err != injected` 是对象相等检查，而非仅 errors.Is。返回 context 必须为 nil，调用次数精确。普通错误测试确保改动不是笼统吞掉 resolver 错误或停止计数。未执行恢复旧分支/逐断言变异验证，因此这里只确认断言结构有判别力，不宣称实测 RED/GREEN。

## 分类 findings

### GAP-01 — 动态结果未在本审查取证（证据缺口，非代码缺陷）
- 本审查遵命未运行任何测试；编译、race、全包回归及实际指标采集是否通过，须由主控正在运行的唯一回归补证。
- 不据此判代码失败，也不将静态通过写成动态通过。

### GAP-02 — 错误优先级/取消边界的新增测试并非全排列（测试证据缺口，非代码缺陷）
- `r29_cancel_test.go:100–154` 三个错误出口用 Background context 注入取消错误，未同时令 ctx 真正取消再返回包装取消错误。因此“已取消父 ctx 不得覆盖 resolver 原错误对象”的顺序由代码证明，尚无直接回归断言锁住该优先级。
- 预取消案例与官方两阶段间取消案例使用 Canceled，未用实际到期 context 对称验证 DeadlineExceeded；候选第二道 Target 前检查也没有独立的阶段间确定性触发测试。三个出口的 DeadlineExceeded/包装 DeadlineExceeded 注入已存在，不能误报为完全未覆盖超时。
- 不要求在本轮扩展实施；若后续补测试，应保持同步、可控触发并避免运行第二份并行 race 回归。

### GAP-03 — HEAD/Redirect 为明确未验范围（范围证据缺口，非本次代码缺陷）
- R29 1735、1740–1741、2341 涉及 HEAD 源失败样本及 Redirect 分类取消；本次 diff 和新增测试未覆盖这些生产入口。本审查不沿其他文件扩审、不据此推断其存在缺陷，也不声明 S-16e 或 Redirect 取消契约已关闭。

### FP-01 — 将入口无效元数据/可观察检查窗口当成本补丁缺陷，不成立（误报边界）
- diff 上下文显示 plan=nil、缺 policyHost/identityHost 的分支在原有 ctx.Err 检查之前；这些不是本次新增行为。任务书要求检查位于 Endpoint/Node 解析与 Redirect 分类之前，并未要求取消覆盖一切无效输入或 nil-plan no-op。
- 官方 nil target 仍允许 Resolve；候选 nil target 仍 fail closed，不能为复用旧取消夹具而恢复 sourceID=3、target=nil 的旧路径。已修改的预取消测试使用有效 candidate target，符合 1742/2436。
- ctx.Err 检查与下一条 resolver 调用之间并非原子操作，无法保证取消在任意纳秒发生都绝不进入 resolver；本次实现满足调用前可观察检查，不应由这一不可避免窗口推导新增并发缺陷。
- Resolve/ResolveTarget 返回成功后才取消的路径，没有新增全局“成功结果必须由取消覆盖”规则。缺乏此契约时，不将未增加所有成功出口的 ctx.Err 重检查视为 CANCEL-01 缺陷。

## 收口

建议主控将本报告记为 **CANCEL-01 static reviewed / runtime evidence pending**；收到实际 race 结果后仅补相应运行证据。三个目标错误出口、原对象、指标及 target-first 的差异级检查无阻塞缺陷。本报告不扩展审计 Redirect、HEAD、G1/G3/G4 其余条款，不替代最终验收裁决。
