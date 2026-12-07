# G2 执行队列（C3 关闭 R-06 后更新）

基线：代码 `ca97e608b0ab56bea3bd2ce36568d3366500d7ec`（C3 allowlist 与 `R-06` 关闭）；上一批 C2 `e2789f6`；历史 C2 `91573b7`、初始 `fe62e21`；C1/D3 基线 `de1ba5922d803aaa09fa381941f567e8d57c929c`；第三轮版 `140f31b`，首轮修复 `00ad537`，初版 `7d42fb4`，U1 文档基线 `e2bb9ed52b491888a836a7c5baba936855c9bdd9`。

## U1：Endpoint P2 与回归护栏（已完成，独立复核 PASS）

| 项 | 动作 | 完成条件 |
|---|---|---|
| G3C-A-P2-01 | `EndpointBatchState` 在单一只读事务读取 Endpoint、健康、base_url、routable；PUT 在写事务内生成返回状态 | 并发/往返测试通过，状态字段同快照 |
| G3C-A-P2-02 | 删除 `BatchUpdateEndpoints` 局部 `retiredIDs` 死代码 | 单一数据来源，编译/既有测试通过 |
| G3C-A-P2-03 | 多墓碑升序、Realm/健康/审计保留、disabled 往返测试 | 三个具名测试通过 |
| G3C-A-P2-04 | 明确全退役空集合确认门契约 | 保留 `confirm_retire_all`，测试断言 400 语义 |

结果：`EP-P2-01`～`04` 由 `REVIEW-U1` 独立复核 `PASS` 并 `CLOSED`；不扩大为 Endpoint 工作包通过。

## U2：非 Redirect P1（逐项审计后实施）

- Realm：`G0-REALM-P1-05/06/10/11`
- Endpoint：`EP-P1-03/04/07/09`（矩阵现有 `EP-P1-05` PARTIAL、`EP-P1-09` OPEN）
- Gateway：`GW-03/GW-05`；`GW-04` 补 `TestGW04`
- Trust：`TP-03`
- Token：`R-04/R-05` 补 residual 证据
- 其他矩阵 `OPEN_G2`/`PARTIAL_PENDING_REVIEW`

每项先做调用链与旧接口旁路审计；有批准设计才实施；遇到 DEC/Schema/身份冲突立即停止并出阻断报告。

进度：三路只读审计已归档（`u2-audit/{realm,endpoint,gateway}/`）；所有者已裁决并实施 `86d47fc`（P1-11、零 caps、TP-03、POST 废弃、GW-05 旧兼容删除、R-05 Clone），详见 `U2-DECISIONS-AND-IMPLEMENTATION.md`。未实施：Realm P1-05/06/10、Endpoint P1-03/04/05/07、GW-05 缺失即 fail-closed、EP-P2-05 误判复核。

## U3：Redirect D1–D4 裁决包（只读）

- D1 空 allowlist 策略与真实 CDN 条目证据
- D2 IDNA 依赖与 Host 规范化
- D3 候选跨 Origin 与 GW-02 冲突
- D4 RedirectHopState / 初始官方快照 / 逐跳写回范围

每项两名独立顾问并行，产出 `REDIRECT-OWNER-DECISION-PACK.md`；所有者未裁决前 U4 不启动。

进度：D1–D4 八份双顾问报告与集中裁决包已归档；所有者正式裁决 `D1=1 / D2=1 / D3=4 / D4=1`，U4-C1 已启动并完成实施。

## U4：Redirect 实施（裁决后）

三个独立子批次：身份与初始快照；逐跳分类与 snapshot 写回；allowlist/规范化/拒绝/审计。每批双顾问评审 + 实施 + 独立复核。

| 子批 | 范围 | 状态 |
|---|---|---|
| C1 | `R-07` 身份 / `R-13` 初始官方快照 / 必要载体；D3 拒绝观测 | DONE：第五轮补充复核 PASS；`CLOSURE-R-07`/`CLOSURE-R-13` 均 PASS 并转 `CLOSED`；C2 启动 |
| C2 | 逐跳分类与 snapshot 写回（`R-03`） | DONE：`e2789f6`（历史 `91573b7`、初始 `fe62e21`）；第三轮两路独立复核 `PASS`（P0=P1=P2=0）；具名 21/21、门禁 6 项 EXIT 0、反事实 `EXPECTED_FAIL`；`R-03` 已在 C2 范围 `CLOSED` |
| C3 | allowlist、ASCII-only 规范化与拒绝规则（`R-06`） | DONE：`c516778`/`ca97e60`；空表 fail closed、exact-only、ASCII-only；门禁 6 项 EXIT 0、具名 31/31、静态守卫通过；两路复核 `PASS`，`R-06` 已 `CLOSED`（仅官方 B） |

D3 观测已随 C1/C2 落地：只记录 `source_id`、`source_registry`、`current_origin`、`candidate_origin`、`deny_reason`、`matched_rule`、`request_id`，C2 增加只读 `target_class` 与可选 `target_endpoint_id`；不记录 Token、凭据或请求头，不放宽 GW-02。

## U5：最终门禁与 G3

固定最终代码 SHA 后跑 `gofmt`、`git diff --check`、`build`、`vet`、普通测试、race、集成/隔离真实网络测试；三线独立 worktree 复核；不得复用旧基线 PASS。

## 自动停止

出现未批准 DEC 冲突、新增 Schema/依赖、身份/凭据/Redirect 语义变化、无法单事务回滚、基线不一致、Reviewer 与实施结论冲突、潜在凭据泄露时，停止该项生产修改，只出证据与方案。不得以修改状态文字、跳过测试或复用旧报告制造完成状态。
