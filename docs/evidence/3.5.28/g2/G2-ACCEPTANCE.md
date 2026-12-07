# G2 实施验收记录（3.5.28）

- 分支：`feat/3.5.28-g2`（本地分支；未合并 `main`、不打 tag）
- G2 起点：`7c13c3e158cac0760db201b5e26fff63a2a46482`
- 当前代码/测试 HEAD：`140f31bd52601b521ef4ceca9619b686b7cd161e`（C1/D3 第二轮 P2 + 契约门禁方案 A；门禁 `logs/c1-d3-r4-gate.log` 6 项 EXIT 0，SHA-256 `fda6ef599118d3674c1fc120539027ffaa892e531df648edfd90335c84454778`；具名测试 16/16 PASS，SHA-256 `03e9ecaef94d8b38a594a8ef502521b278589f5abf8738d70ba7c833d069a64a`）
- 首次报告提交 HEAD：`47384a31790e48f19dc668bdc9791c1bf64f2679`（验收报告首次落盘；本文件为后续现场修正）
- 推送核验：`140f31b` 及后续文档提交尚未推送；只有实际 `git push` 后 `git rev-parse HEAD` 与远端一致、且 `git status --short` 为空时才可记为已推送。
- 当前阻断：C1 契约冲突已按方案 A 修复（严格 `CredentialHostKey` + 独立 `RegistryRequestIdentity`），但第三轮独立复核尚未派发；复核 PASS 前不得宣称 C1 通过或启动 C2/C3。
- 结论：**未通过 G2 全量验收**。当前 `CLOSED=4`（仅 `EP-P2-01`～`EP-P2-04`）；`R-07/R-13` 为 `FIXED_PENDING_REVIEW`，`R-03/R-06` 仍 `OPEN_G2`，C2/C3 未启动。

## 1. 已实施提交

| 提交 | 内容 |
|---|---|
| `15b6dd6` | G2 授权登记 |
| `66331a1` | G2 台账 |
| `054c61f` | EP-P0-01 无可路由 Endpoint 失败关闭 |
| `3282506` | EP-P0-02 旧 PATCH 禁止改址 |
| `aa9a0fd` | G0-REALM-P0-01 Endpoint 级 Realm 写入 |
| `28a34b4` | GW-01 候选策略 target-first |
| `6416d27` | GW-02/R-01/R-02 逐跳重定向分类与 no-reauth |
| `ce21441` | P1 batch 1：Endpoint 准入/配额/批量/Trust/Probe/Resolver |
| `e8bfdf1` | P1 batch 2：Endpoint SNI、Token Transport 隔离、重定向快照校验 |
| `0504b4a` | RESOLVER-P2-5 DNS 超时分类 |
| `71b594a` | G0-CANCEL-02 context 取消/超时透传 |
| `367150a` | G0-REALM-P1-01/P1-09 单 Endpoint 策略读取 |
| `dfbb4f3` | G0-REALM-P1-02 Host 策略不写退役 Endpoint |
| `c6f1fc1` | F1 竞态测试断言收敛到存活 Endpoint |
| `4cc5a79` | REALM-GET 读路径归属/退役校验 |
| `7d90eda` | EP-TX AddSource 同连接 BEGIN IMMEDIATE、准入、caps-before-realm |
| `41c4052` | EP-BATCH 显式 boolean、Realm 初始化与派生字段 |
| `beffcc2` | EP-GEN 单项 preferred/enabled 幂等代际 |
| `6e17cb4` | TOKEN-GEN Guard/Transport 装配代际 |
| `7b52dab` | G3 P1-A/P1-C/R-02 修复与证据修订 |
| `aee15a3` | P1-B 活动集合/退役历史分离，`retired_endpoint_ids` 全量升序 |
| `40b838a` | P1-B GET/PUT 往返，墓碑二次 DELETE 幂等 |
| `87b1c64` | P1-A preferred 策略继承、P1-C 无 host caps 回滚具名测试 |
| `f67fbe6` | U1 EndpointBatchState 单快照、PUT 写事务返回状态、P2 回归 |
| `7d42fb4` | Redirect C1 身份/初始快照载体 + D3 跨 Origin 拒绝观测（首轮复核 `CHANGES_REQUIRED`） |
| `00ad537` | C1/D3 复核修复：Origin 唯一来源、身份 Host/Origin 绑定、逐跳候选身份、凭据前置检查、快照 clone、D3 同 Origin 测试 |
| `2642dbb` | C1/D3 第二轮 P2：`CredentialHostKey` error/别名、显式策略门禁、CredentialView 实际 Host、policy clone、具名测试与 D3 观测断言 |

## 2. 门禁结果（C1/D3 第二轮修复代码 HEAD `2642dbb`，日志 `logs/c1-d3-r2-gate.log`）

- `gofmt -l .`：空
- `git diff --check`：通过
- `go build ./...`：通过
- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 环境：Go 1.27.3 linux/amd64，`TMPDIR=/tmp`，`GOTOOLCHAIN=local`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r2-gate.log` SHA-256 `7f8195d21239d1d34b1564d3620bcb56dc659bae9f95fdbf29b7165a2f8b28ce`
- 具名测试日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r2-named-tests.log` SHA-256 `93896d6403b1dc10ac0368ece32fad98e7a11d4d9bd80d70f51964ab9dfa2285`（13/13 PASS）
- 日志内逐条记录命令与 `EXIT: 0`：gofmt、diff-check、build、vet、普通测试、race 共 6 项；普通/race 各 35 个包 `ok`

## 3. 未完成项（阻断 G2 PASS）

- REALM-P1-05/06/10/11；REALM-GET 的 HTTPS 端口语义 BLOCKED
- GW-03、GW-04、GW-05、TP-03、R-05
- R-03/R-04/R-06（R-07/R-13 已实施，`FIXED_PENDING_REVIEW`，待重新复核；含空 allowlist fail-closed、身份快照、Token Cookie）
- TOKEN-GEN 的 A2 authSnapshot 与 §5.9 完整配置代际
- EP-P1-03/04（导出旧方法潜在缺陷）、EP-P1-07/09
- P1-B 已实现并由 G3C-A 独立复核 `PASS`；G3C-A 遗留 P2-01～P2-04 已由 `f67fbe6` 修复，`REVIEW-U1` 对代码 `f67fbe6`/文档 `e2bb9ed` 独立复核 `PASS`，4 项记为 `CLOSED`
- G3B-A P1（GET/PUT DTO 不一致）与 P2（二次退役改写墓碑）已修，G3C-A 确认通过
- G3B-A P2（EndpointBatchState 多查询非同一快照）已修复：单只读事务快照，PUT 写事务内取状态；`REVIEW-U1` `PASS`
- G3B-B P1：官方跨 Origin allowlist、逐跳分类/snapshot 写回仍 OPEN；RegistryRequestIdentity/R-07/R-13 已由 C1 实施，两轮独立复核均 `CHANGES_REQUIRED`；第二轮 P2 与契约门禁已按方案 A 修复，待第三轮独立复核
- G3C-C P1：R-08~R-11 状态拆分、batch 12/15 具名测试已修订
- G3D-C 已聚焦复核 G3C-C 两项 P1：`PASS`，P1=0，P2=0（报告归档 `g3d-review/`）
- G3C-A：P1-B `PASS`；G3C-B：`CHANGES_REQUIRED`；C1/D3 首轮、第二轮独立复核均 `CHANGES_REQUIRED`，第二轮 P2 与契约门禁已按方案 A 修复，待第三轮复核；allowlist/R-03/R-06 仍 OPEN
- G3 三线复核仍待以 `40b838a` 为新基线重跑；旧报告基线 `6e17cb4` 不能证明修复后代码通过
- P2 其余项（EP-P2-05、Realm/Gateway 等）
- 全部 finding 的独立复核与 `CLOSED` 状态；当前 `CLOSED=4`（仅 `EP-P2-01`～`EP-P2-04`），其余仍待独立复核

## 4. 未验证

- 真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为、CDN allowlist 运行时效果
- 默认 `/opt/data` TMPDIR 下 `TestMigrateModePreserved` 的 700/640 权限差异（本记录使用 `TMPDIR=/tmp`）
- 远端分支推送已完成并核验；远端 CI/状态检查不作为通过证据：未查到与 `47384a3` 关联的 push workflow run。
