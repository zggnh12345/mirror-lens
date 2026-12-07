# G2 执行队列（U0 生成）

基线：`388cd97aee9748ebce43c162fbcc0e7d151850a4`；代码快照 `87b1c64952edebde1a022e86189fe6106557362e`。

## U1：Endpoint P2 与回归护栏（可自动推进）

| 项 | 动作 | 完成条件 |
|---|---|---|
| G3C-A-P2-01 | `EndpointBatchState` 在单一只读事务读取 Endpoint、健康、base_url、routable；PUT 在写事务内生成返回状态 | 并发/往返测试通过，状态字段同快照 |
| G3C-A-P2-02 | 删除 `BatchUpdateEndpoints` 局部 `retiredIDs` 死代码 | 单一数据来源，编译/既有测试通过 |
| G3C-A-P2-03 | 多墓碑升序、Realm/健康/审计保留、disabled 往返测试 | 三个具名测试通过 |
| G3C-A-P2-04 | 明确全退役空集合确认门契约 | 保留 `confirm_retire_all`，测试断言 400 语义 |

## U2：非 Redirect P1（逐项审计后实施）

- Realm：`G0-REALM-P1-05/06/10/11`
- Endpoint：`EP-P1-03/04/07/09`（矩阵现有 `EP-P1-05` PARTIAL、`EP-P1-09` OPEN）
- Gateway：`GW-03/GW-05`；`GW-04` 补 `TestGW04`
- Trust：`TP-03`
- Token：`R-04/R-05` 补 residual 证据
- 其他矩阵 `OPEN_G2`/`PARTIAL_PENDING_REVIEW`

每项先做调用链与旧接口旁路审计；有批准设计才实施；遇到 DEC/Schema/身份冲突立即停止并出阻断报告。

## U3：Redirect D1–D4 裁决包（只读）

- D1 空 allowlist 策略与真实 CDN 条目证据
- D2 IDNA 依赖与 Host 规范化
- D3 候选跨 Origin 与 GW-02 冲突
- D4 RedirectHopState / 初始官方快照 / 逐跳写回范围

两项独立顾问并行，产出 `REDIRECT-OWNER-DECISION-PACK.md`；所有者未裁决前 U4 不启动。

## U4：Redirect 实施（裁决后）

三个独立子批次：身份与初始快照；逐跳分类与 snapshot 写回；allowlist/规范化/拒绝/审计。每批双顾问评审 + 实施 + 独立复核。

## U5：最终门禁与 G3

固定最终代码 SHA 后跑 `gofmt`、`git diff --check`、`build`、`vet`、普通测试、race、集成/隔离真实网络测试；三线独立 worktree 复核；不得复用旧基线 PASS。

## 自动停止

出现未批准 DEC 冲突、新增 Schema/依赖、身份/凭据/Redirect 语义变化、无法单事务回滚、基线不一致、Reviewer 与实施结论冲突、潜在凭据泄露时，停止该项生产修改，只出证据与方案。不得以修改状态文字、跳过测试或复用旧报告制造完成状态。
