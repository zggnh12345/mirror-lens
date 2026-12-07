# REVIEW-G3D-C — G3C-C 两项 P1 闭合聚焦复核（3.5.28）

- 复核对象：仓库 `/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.28-g2`
- 最终 HEAD：`1023545fa48ec3078b645987411ca8b45f959b8b`（文档/证据提交）
- 代码/测试快照：`87b1c64952edebde1a022e86189fe6106557362e`
- 方式：只读；未修改、未提交、未推送；未读取另外两线本轮报告
- 结论：**PASS（0 P1 / 0 P2）**。G3C-C 的 C-P1-01、C-P1-02 均已闭合；G2-ACCEPTANCE 测试 HEAD、门禁日志哈希、`CLOSED=0` 均核对一致。

## 1. C-P1-01：R-08/R-09/R-11 已与 TOKEN-GEN R-10 拆开

`G2-FINDINGS-MATRIX.md:94-97` 现状：

| ID | 修复提交 | 具名测试 | 状态 |
|---|---|---|---|
| R-08（外层 10 跳保护未实施） | — | —（无实现证据） | OPEN_G2 |
| R-09（目标规范化/匹配流水线未实施） | — | —（无实现证据） | OPEN_G2 |
| R-10（Guard/Transport 装配代际；A2/§5.9 residual） | `6e17cb4` | `TestTOKEN_GEN_KeyIncludesGuardTransportGen` | PARTIAL_PENDING_REVIEW |
| R-11（`VerifyCredential` 缺 `LogicalUpstream`，未实施） | — | —（无实现证据） | OPEN_G2 |

核对结果：

- R-08/R-09/R-11 三行均不再出现 `6e17cb4`，也不复用 `TestTOKEN_GEN_KeyIncludesGuardTransportGen`；三行均维持 `OPEN_G2`，符合“无实现项保持 OPEN_G2”。
- 仅 R-10 绑定 `6e17cb4` 与 TOKEN-GEN 具名测试，并保留 A2 `authSnapshot`/§5.9 residual 说明，与 `G2-LEDGER.md:38`、`G2-ACCEPTANCE.md:55` 口径一致。
- 代码抽查支持“未实施”判断：`internal/gateway` 未检索到 10 跳外层保护实现；`VerifyCredential`（`internal/gateway/registryprivate.go:576`）仍以 Host 为入参，未引入 `LogicalUpstream`；R-09 规范化/匹配流水线亦无对应实现证据。
- 矩阵 `:7` 已登记 G3C 三线（基线 `7b5f5d0`）并注明 G3B-C 的 R-08~R-11 建议由 G3C-C 纠正。

判定：**闭合**。

## 2. C-P1-02：batch 12 / batch 15 具名测试绑定且真实存在

`G2-LEDGER.md`：

- batch 12（`:39`，`7b52dab`）：具名测试列为 `TestR02_NoReauthSkipsTokenFetch`，残留列明确“P1-A/P1-C 无新增测试，由 batch 15 补测；旧 G3 基线 `6e17cb4`”。
- batch 15（`:42`，`87b1c64`）：具名测试列为 `TestEP_BATCH_NewPreferredInheritsPolicy`、`TestEP_BATCH_MissingCapsRollsBack`，残留列“仅补 P1-A/P1-C 回归测试，不改生产代码”。

测试真实性与有效性：

- `TestR02_NoReauthSkipsTokenFetch` 存在于 `internal/gateway/g2_redirect_test.go:101`；`7b52dab` 确曾修改该测试（补充 `Realms` 字段以服务 R-02 场景）。
- `TestEP_BATCH_NewPreferredInheritsPolicy` 存在于 `internal/store/ep_batch_contract_test.go:139`，断言批量新建 preferred 时继承批次前 preferred Endpoint 的 `primary_realm`/`policy_gen`。
- `TestEP_BATCH_MissingCapsRollsBack` 存在于同文件 `:187`，断言删除 `source_host_caps` 后返回 `ErrRealmPolicyMissing` 且 Endpoint 数量回滚不变。
- 两个 EP_BATCH 测试均由 `87b1c64` 引入（`git log -S 'func <test>'` 唯一命中），对应生产改动 `preferredBefore` 快照继承与 `ErrRealmPolicyMissing` 整笔回滚确在 `7b52dab` 的 `internal/store/endpoint_batch.go` 中。
- 定向复跑均通过：
  - `go test ./internal/store -run 'TestEP_BATCH_NewPreferredInheritsPolicy|TestEP_BATCH_MissingCapsRollsBack' -count=1 -v` → PASS
  - `go test ./internal/gateway -run 'TestR02_NoReauthSkipsTokenFetch' -count=1 -v` → PASS

判定：**闭合**。

## 3. G2-ACCEPTANCE 测试 HEAD、门禁日志哈希、CLOSED=0

- 测试 HEAD：`G2-ACCEPTANCE.md:5` 明确为 `87b1c64952edebde1a022e86189fe6106557362e`；“测试代码 HEAD `87b1c64`”与当前代码/测试快照一致；`git diff --stat 87b1c64..HEAD -- '*.go'` 为空。
- 门禁日志：`docs/evidence/3.5.28/g2/logs/g2-final-gate.log` 实测 SHA-256 为 `5f60729699c161330fbb56b2bf47d50666a20e506e2e63936ff8cc43fe91a55d`，与 `G2-ACCEPTANCE.md:47` 完全一致。
- 日志内容：首行 `HEAD=87b1c64952edebde1a022e86189fe6106557362e`；记录 gofmt、`git diff --check`、build、vet、普通测试、race 共 6 条 `CMD`，均 `EXIT: 0`；普通/race 各 35 个包 `ok`、无 `FAIL`。
- `CLOSED=0`：矩阵共 81 个 finding 行，状态分布 `FIXED_PENDING_REVIEW` 32、`COVERED_BY_P0_POTENTIAL` 9、`PARTIAL_PENDING_REVIEW` 5、`OPEN_G2` 35、`CLOSED` 0；验收文档亦明确“未通过 G2 全量验收”“当前 `CLOSED=0`”。

判定：**通过**。

## 4. 复核限制

- 只读审查；未重跑全量 `go test ./...` / `go test -race ./...`，仅定向复跑上述 3 个具名测试。
- 未核验远端 CI、真实网络/TLS/凭据行为；未读取另外两线本轮报告。
- 未修改、未提交、未推送仓库。

## 5. 最终结论

G3C-C 两项 P1 均已按修复要求闭合，且未发现新的阻断问题：**PASS**。
