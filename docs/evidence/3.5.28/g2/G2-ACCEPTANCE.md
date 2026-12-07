# G2 实施验收记录（3.5.28）

- 分支：`feat/3.5.28-g2`（本地分支；未合并 `main`、不打 tag）
- G2 起点：`7c13c3e158cac0760db201b5e26fff63a2a46482`
- 当前代码/测试 HEAD：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`（C3 空表 allowlist：`logs/c3-gate.log` 6 项 EXIT 0、具名 `logs/c3-named-tests.log` 31/31、静态守卫通过；两路复核 `PASS`，`R-06` 已关闭）；历史 C2 `e2789f6`（C2 第二轮证据复核 `R2-P1-01` 修复：链测试夹具按生产形态预置初始 hop，反事实每跳新建链会失败；门禁 `logs/c2-r3-gate.log`（SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`，6 项 EXIT 0、0 FAIL）；具名测试 `logs/c2-r3-named-tests.log`，21/21 PASS，SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`；反事实 `logs/c2-r3-counterfactual-perhop-chain.log`，SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`；第三轮安全/契约与证据/验收复核均 `PASS`（P0=P1=P2=0），`R-03` 已在 C2 范围转 `CLOSED`）
- 历史 C2 快照：`91573b7`（首轮 P1/P2 修复）、`fe62e21`（初始实施）
- 首次报告提交 HEAD：`47384a31790e48f19dc668bdc9791c1bf64f2679`（验收报告首次落盘；本文件为后续现场修正）
- 推送核验：`de1ba59`、`63529de`、`fe62e21`、`91573b7`、`e2789f6` 及本轮 C2 文档尚未推送；只有实际 `git push` 后 `git rev-parse HEAD` 与远端一致、且 `git status --short` 为空时才可记为已推送。远端仍为 `60e2e5b504a1b37e0a420d1b7d34a7c9afe94b0a`（历史已核验）。
- 当前阻断：Redirect 三批已全部收口（C1/C2/C3 均两路 `PASS`）；G2 其余 73 项 Finding（Realm/Gateway/Endpoint/Resolver 等）仍未关闭，G2 未全量验收。
- 结论：**未通过 G2 全量验收**。当前 `CLOSED=8`（`EP-P2-01`～`EP-P2-04` + `R-07` + `R-13` + `R-03` + `R-06`）；其余 73 项仍未关闭。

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
| `cbb0751` | 契约门禁方案 A：删除 IP[:port] 凭据例外，私有认证夹具改逻辑域名 + 回环缝 |
| `140f31b` | 独立 `RegistryRequestIdentity`，权威身份与逐跳凭据身份分离（第三轮复核版） |
| `de1ba59` | 第三轮复核 P2：官方 Host/Origin 重绑定、权威身份校验、D3 无回退、凭据 Host 严格比较与别名回归测试 |
| `fe62e21` | C2 逐跳分类与 snapshot 写回：O/A/disabled/retired/Unknown、B legacy 无认证、Store 生命周期分类、链共享 state |
| `91573b7` | C2 首轮独立复核 P1/P2 修复：B→O 清头、hop-state no-reauth 具名测试、初始 context 链测试、D3 target_class 断言、死代码边界说明 |
| `e2789f6` | C2 第二轮证据复核 `R2-P1-01` 修复：测试夹具按生产形态预置 Initial hop，第二跳 apply 前断言共享链，反事实每跳新建链必须失败 |
| `c516778` | C3 唯一权威 allowlist 模块与空生产表：四元组键、exact-only、ASCII-only、443-only、IP/userinfo 拒绝、空表 fail closed |
| `ca97e60` | C3 官方 B 类接线：非 O 跨 Origin 查表，命中才放行并写 `cdn_allowlist`，空表/未命中/非法目标 503；O/A/GW-02 不变 |
| `aa16135` | C3 文档、c3 日志与两路复核报告归档；R-06 关闭记录 |

## 2. 门禁结果（C1/D3 第三轮 P2 修复代码 HEAD `de1ba59`，日志 `logs/c1-d3-r5-gate.log`）

- `gofmt -l .`：空
- `git diff --check`：通过
- `go build ./...`：通过
- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 环境：Go 1.27.3 linux/amd64，`TMPDIR=/tmp`，`GOTOOLCHAIN=local`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r5-gate.log` SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`
- 具名测试日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r5-named-tests.log` SHA-256 `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`（19/19 PASS）
- 日志内逐条记录命令与 `EXIT: 0`：gofmt、diff-check、build、vet、普通测试、race 共 6 项；普通/race 各 35 个包 `ok`
- 稳定性边界：r5 是单次运行结果，不宣称全量测试可稳定复现；`internal/unified` 的 `TestT52ReserveRCommitRace` 为基线既有竞态，登记 `G2-GATE-FLAKE-01`（复现与归属见 `G2-CURRENT-STATE.md` §7），不在 C1 授权范围，G2 最终验收前须单独修复。

### 2.1 C2 门禁（初始代码 HEAD `fe62e21`，日志 `logs/c2-gate.log`）

- `gofmt -l .`：空
- `git diff --check`：通过
- `go build ./...`：通过
- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-gate.log`，6 项 `EXIT: 0`、0 `FAIL`，SHA-256 `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427`
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-named-tests.log`，17/17 PASS、0 FAIL，SHA-256 `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11`
- 稳定性边界同 r5：单次门禁通过不等于全量稳定；`G2-GATE-FLAKE-01` 仍在 C2 之外。

### 2.2 C2 首轮复核修复门禁（最终代码 HEAD `91573b7`）

- `gofmt -l .`：空；`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 均为 `EXIT: 0`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-r2-gate.log`（SHA-256 `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f`，6 项 EXIT 0、0 FAIL）
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-r2-named-tests.log`，21/21 PASS、0 FAIL，SHA-256 `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe`
- 稳定性边界同 2.1：`G2-GATE-FLAKE-01` 不在 C2 范围。

### 2.3 C2 第二轮复核修复门禁（最终代码 HEAD `e2789f6`）

- `gofmt -l .`：空；`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 均为 `EXIT: 0`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-r3-gate.log`（SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`，6 项 EXIT 0、0 FAIL）
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-r3-named-tests.log`，21/21 PASS、0 FAIL，SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`
- 反事实自检：`docs/evidence/3.5.28/g2/logs/c2-r3-counterfactual-perhop-chain.log`，`COUNTERFACTUAL_RESULT=EXPECTED_FAIL`，SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`
- 稳定性边界同 2.1：`G2-GATE-FLAKE-01` 不在 C2 范围。
- 第三轮独立复核：安全/契约与证据/验收均 `PASS`（P0=P1=P2=0），报告归档 `c2-review/REVIEW-C2-SECURITY-R3.md`（SHA-256 `95546033e0916adaf7eec06795a5b9e6788453d890d6e81ba75f77c27b52198c`）与 `c2-review/REVIEW-C2-EVIDENCE-R3.md`（SHA-256 `526dc852d2a59cafb222746ebe9ed6b9a93fb3179d4066ee2521bff247206df8`）；`R-03` 在 C2 范围转 `CLOSED`。

## 3. 未完成项（阻断 G2 PASS）

- REALM-P1-05/06/10；REALM-GET 的 HTTPS 端口语义 BLOCKED；P1-11 已 `FIXED_PENDING_REVIEW`
- GW-05 仍 `PARTIAL_PENDING_REVIEW`；GW-03、GW-04、TP-03、R-05 已 `FIXED_PENDING_REVIEW`
- R-03 已由 C2 实施并经第三轮两路独立复核 `PASS` 转 `CLOSED`（O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复、B legacy 无认证；不含 C/External allowlist）；R-04 为 `FIXED_PENDING_REVIEW`；R-06 已由 C3 实施空表 allowlist 并经两路复核 `PASS` 转 `CLOSED`（仅官方 B；C/External 接线属后续批次）；R-07/R-13 已 `CLOSED`
- TOKEN-GEN 的 A2 authSnapshot 与 §5.9 完整配置代际
- EP-P1-03/04（导出旧方法潜在缺陷）、EP-P1-07；EP-P1-09 已 `FIXED_PENDING_REVIEW`
- P1-B 已实现并由 G3C-A 独立复核 `PASS`；G3C-A 遗留 P2-01～P2-04 已由 `f67fbe6` 修复，`REVIEW-U1` 对代码 `f67fbe6`/文档 `e2bb9ed` 独立复核 `PASS`，4 项记为 `CLOSED`
- G3B-A P1（GET/PUT DTO 不一致）与 P2（二次退役改写墓碑）已修，G3C-A 确认通过
- G3B-A P2（EndpointBatchState 多查询非同一快照）已修复：单只读事务快照，PUT 写事务内取状态；`REVIEW-U1` `PASS`
- G3B-B P1：官方跨 Origin allowlist 仍 OPEN；逐跳分类/snapshot 写回已由 C2 实施并经第三轮复核 `PASS` 转 `CLOSED`（C2 范围）；R-07/R-13 已由 C1 实施并转 `CLOSED`（`CLOSURE-R-07`/`CLOSURE-R-13` PASS）
- `G2-GATE-FLAKE-01`：`internal/unified.TestT52ReserveRCommitRace` 基线竞态（`budget.go:133-146/163-164`），`-count=200` 多轮复测 6～9 次失败，非 `de1ba59` 引入，不在 C1 范围，G2 最终验收前须单独修复
- G3C-C P1：R-08~R-11 状态拆分、batch 12/15 具名测试已修订
- G3D-C 已聚焦复核 G3C-C 两项 P1：`PASS`，P1=0，P2=0（报告归档 `g3d-review/`）
- G3C-A：P1-B `PASS`；G3C-B：`CHANGES_REQUIRED`；C1/D3 第四轮前复核均 `CHANGES_REQUIRED`，P2 已修；第五轮补充复核 `PASS`；R-07/R-13 定向关闭复核 `PASS` 并转 `CLOSED`；C2 已实施，R-03 经第三轮两路复核 `PASS` 转 `CLOSED`；C3 已实施空表 allowlist，R-06 经两路复核 `PASS` 转 `CLOSED`
- G3 三线复核仍待以 `40b838a` 为新基线重跑；旧报告基线 `6e17cb4` 不能证明修复后代码通过
- P2 其余项（EP-P2-05、Realm/Gateway 等）
- 全部 finding 的独立复核与 `CLOSED` 状态；当前 `CLOSED=8`（`EP-P2-01`～`EP-P2-04` + `R-07` + `R-13` + `R-03` + `R-06`），其余仍待独立复核

## 4. 未验证

- 真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为、CDN allowlist 运行时效果
- 默认 `/opt/data` TMPDIR 下 `TestMigrateModePreserved` 的 700/640 权限差异（本记录使用 `TMPDIR=/tmp`）
- 全量测试稳定性：`TestT52ReserveRCommitRace` 为基线既有竞态，单次门禁通过不能证明其稳定；已登记 `G2-GATE-FLAKE-01`，未在本轮修复。
- 远端分支推送状态：历史提交 `47384a3` 的推送已核验；本轮 `de1ba59`、`63529de`、`fe62e21`、`91573b7`、`e2789f6` 及 C2 文档尚未推送。远端 CI/状态检查不作为通过证据：未查到与 `47384a3` 关联的 push workflow run。