# G2 当前状态（U1 复核后）

- 生成时间：2026-12-07（CST）
- 仓库：`zggnh12345/mirror-lens`
- 分支：`feat/3.5.28-g2`
- U1 复核时本地/远端 HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`（已推送并复算一致）
- 工作树：干净
- 当前代码/测试快照：`f67fbe66153921bf587c5a9b3dc765b854f8af12`（U1；旧快照 `87b1c64`）
- 文档/证据基线：`e2bb9ed52b491888a836a7c5baba936855c9bdd9` + 本文件 U1 复核归档提交

## 1. 身份绑定

| 对象 | 身份 | 复核范围 |
|---|---|---|
| 生产代码 P1-B | `40b838a3e6f061971636b0307d7d2f21bab49593` | G3C-A 审查快照 |
| 生产/测试最终 | `87b1c64952edebde1a022e86189fe6106557362e` | G3D-C 核对快照 |
| 文档证据 | `1023545fa48ec3078b645987411ca8b45f959b8b` | G3D-C 报告所审文档 HEAD |
| 文档归档（U0） | `388cd97aee9748ebce43c162fbcc0e7d151850a4` | U0 状态表生成 HEAD |
| U1 生产/测试 | `f67fbe66153921bf587c5a9b3dc765b854f8af12` | `REVIEW-U1` 复核快照 |
| U1 复核 | `u1-review/REVIEW-U1.md` | 仅 `EP-P2-01`～`04`，`PASS` |
| G3C-A | `g3c-review/REVIEW-G3C-A.md` | 仅 P1-B / Endpoint 专项，`PASS` |
| G3C-B | `g3c-review/REVIEW-G3C-B.md` | Gateway/Redirect，`CHANGES_REQUIRED` |
| G3C-C | `g3c-review/REVIEW-G3C-C.md` | 证据/台账，`CHANGES_REQUIRED` |
| G3D-C | `g3d-review/REVIEW-G3D-C.md` | 仅 G3C-C 两项 P1，`PASS` |

报告 SHA-256：

- `G2-FINDINGS-MATRIX.md`：`f2b6438afff613489ffeb8363899cc458d039dbb60cc670f358bbe286156c043`
- `G2-LEDGER.md`：`0845c742f226d06b185339a73cfa2fe53f5083a0133947df8d5fa39b4869782e`
- `G2-ACCEPTANCE.md`：`5c6c1d2133ffc523eec40da0fbb7f4d020a3930a4e4d3e451cded853a7d66172`
- `REVIEW-G3C-A.md`：`006a5fcc92d7411a57367e635ad6aa2862edffa58a69eeee4c90a45a0018879b`
- `REVIEW-G3C-B.md`：`ef3f82b7fc4a909a9e4cb133a9407cf78ef575301d0bc49ea5ef22d30f1b9a48`
- `REVIEW-G3C-C.md`：`7dc6a8d7d9bf841f9016f41fae93fddab26c29eda3dacbdf3a3c6773658df0d6`
- `REVIEW-G3D-C.md`：`58ea80cb42b4e900c19768d5b6a543a134dde62c71357325e10c1b3e282bbb0e`
- `REVIEW-U1.md`：`56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`

## 2. 81 项状态总览

| 状态 | 数量 |
|---|---:|
| OPEN_G2 | 31 |
| FIXED_PENDING_REVIEW | 36 |
| PARTIAL_PENDING_REVIEW | 5 |
| COVERED_BY_P0_POTENTIAL | 9 |
| CLOSED | 4 |
| 合计 | 81 |

按子系统：

| 子系统 | OPEN_G2 | PARTIAL | FIXED_PENDING_REVIEW | COVERED_BY_P0 | CLOSED |
|---|---:|---:|---:|---:|---:|
| Endpoint | 2 | 1 | 7 | 3 | 4 |
| Gateway策略 | 2 | 1 | 2 | 0 | 0 |
| Realm | 10 | 0 | 5 | 3 | 0 |
| Redirect/Token | 7 | 3 | 2 | 0 | 0 |
| Resolver/IP | 5 | 0 | 7 | 0 | 0 |
| SNI | 0 | 0 | 4 | 1 | 0 |
| Trust/Pin | 1 | 0 | 3 | 0 | 0 |
| Trust/SNI/出站 | 4 | 0 | 0 | 0 | 0 |
| 出站 | 0 | 0 | 1 | 1 | 0 |
| 取消 | 0 | 0 | 1 | 1 | 0 |

说明：Resolver/IP 的 5 项 OPEN_G2（`P2-1/2/3/4/6`）属于 FakeIP Resolver/Dial 范围，按所有者指令保持关闭，未计入可自动推进队列。

## 3. 未关闭/待复核项（矩阵原样）

| ID | 子系统 | 状态 | 关联提交 | 证据/备注 |
|---|---|---|---|---|
| EP-P1-05 | Endpoint | PARTIAL_PENDING_REVIEW | ce21441/367150a/dfbb4f3/7d90eda | 见 G2-LEDGER batch 1/4/5/7 |
| EP-P1-09 | Endpoint | OPEN_G2 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 |
| G0-REALM-P1-05 | Realm | OPEN_G2 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 |
| G0-REALM-P1-06 | Realm | OPEN_G2 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 |
| G0-REALM-P1-10 | Realm | OPEN_G2 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 |
| G0-REALM-P1-11 | Realm | OPEN_G2 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 |
| GW-03 | Gateway策略 | OPEN_G2 | — | — |
| GW-05 | Gateway策略 | OPEN_G2 | — | — |
| GW-04 | Gateway策略 | PARTIAL_PENDING_REVIEW | e8bfdf1 | TestGW02_*; TestGW04 待补 |
| TP-03 | Trust/Pin | OPEN_G2 | — | — |
| R-03 | Redirect/Token | OPEN_G2 | — | — |
| R-04 | Redirect/Token | PARTIAL_PENDING_REVIEW | 6416d27 | TestR01_* |
| R-05 | Redirect/Token | PARTIAL_PENDING_REVIEW | e8bfdf1 | Token Transport 定向测试 |
| R-06 | Redirect/Token | OPEN_G2 | — | — |
| R-07 | Redirect/Token | OPEN_G2 | — | — |
| R-13 | Redirect/Token | OPEN_G2 | — | — |
| EP-P2-05 | Endpoint | OPEN_G2 | — | — |
| G0-REALM-P2-01 | Realm | OPEN_G2 | — | — |
| G0-REALM-P2-02 | Realm | OPEN_G2 | — | — |
| G0-REALM-P2-03 | Realm | OPEN_G2 | — | — |
| G0-REALM-P2-04 | Realm | OPEN_G2 | — | — |
| G0-REALM-P2-05 | Realm | OPEN_G2 | — | — |
| G0-REALM-P2-06 | Realm | OPEN_G2 | — | — |
| TP-05 | Trust/SNI/出站 | OPEN_G2 | — | — |
| TP-06 | Trust/SNI/出站 | OPEN_G2 | — | — |
| SN-06 | Trust/SNI/出站 | OPEN_G2 | — | — |
| OB-03 | Trust/SNI/出站 | OPEN_G2 | — | — |
| R-08 | Redirect/Token | OPEN_G2 | — | — |
| R-09 | Redirect/Token | OPEN_G2 | — | — |
| R-10 | Redirect/Token | PARTIAL_PENDING_REVIEW | 6e17cb4 | TestTOKEN_GEN_KeyIncludesGuardTransportGen |
| R-11 | Redirect/Token | OPEN_G2 | — | — |
| P2-1 | Resolver/IP | OPEN_G2 | 0504b4a | TestClassifyErrDNSBeforeTimeout |
| P2-2 | Resolver/IP | OPEN_G2 | 0504b4a | TestClassifyErrDNSBeforeTimeout |
| P2-3 | Resolver/IP | OPEN_G2 | 0504b4a | TestClassifyErrDNSBeforeTimeout |
| P2-4 | Resolver/IP | OPEN_G2 | 0504b4a | TestClassifyErrDNSBeforeTimeout |
| P2-6 | Resolver/IP | OPEN_G2 | 0504b4a | TestClassifyErrDNSBeforeTimeout |

## 4. 已确认结论与边界

- P1-B 的 GET/PUT 往返、活动集合与墓碑分离已由 G3C-A `PASS`；该 PASS 不外溢为整个 Endpoint 工作包通过。
- G3D-C 仅关闭 G3C-C 的两项证据 P1；不得用它关闭 G3C-B 的 Gateway/Redirect P1。
- G3C-B 仍成立：R-06 运行时 allowlist、R-03 逐跳分类/snapshot 写回、R-07/R-13 身份与恢复语义均未实现或未获独立复核。
- Redirect D1–D4 仍是阻塞所有者裁决，任何实施不得绕过。
- `CLOSED=4`：仅 `EP-P2-01`～`EP-P2-04`，由 `REVIEW-U1` 对 `f67fbe6`/`e2bb9ed` 独立复核通过；其余 Finding 仍未同时满足“生产实现 + 具名测试 + 最终 SHA 独立复核”。
- 未合并 main、未打 tag、未发布/部署。

## 5. U1 批次状态（P2 回归）

- 实施提交：`f67fbe66153921bf587c5a9b3dc765b854f8af12`
- 生产文件：`internal/store/endpoint_batch.go`、`internal/store/health_aggregate.go`
- 测试文件：`internal/store/ep_batch_contract_test.go`、`internal/api/t3527_gap_c_test.go`
- 变更：`EndpointBatchState` 单只读事务读取 Endpoint/健康/base_url/routable；PUT 在写事务内生成返回状态；删除局部 `retiredIDs`；补多墓碑升序、侧表保留、disabled 往返、全退役确认门测试。
- 本地验证：`gofmt`、`build ./...`、`vet ./internal/store ./internal/api` 通过；`go test ./internal/store ./internal/api -count=1` 两包 `ok`。
- 独立复核：`REVIEW-U1`（`u1-review/REVIEW-U1.md`，SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`）结论 `PASS`，P0=0/P1=0。
- 关闭范围：仅 `EP-P2-01`～`EP-P2-04` 转为 `CLOSED`；不外溢为整个 Endpoint 工作包或 P1-B 范围之外通过。
- 复核残留 P2：并发维度无具名测试（由单连接+显式事务结构性保证）；`G2-ACCEPTANCE.md` 旧文案已同步；`hasActivePreferred` 无调用，暂留待后续清理。

## 6. U3 Redirect 裁决包状态

- 裁决包：`decisions/REDIRECT-OWNER-DECISION-PACK.md`，SHA-256 `3a2721851cbf0b9715d532bfe29cff3049286679131a5361063d918513bd4f95`
- 双顾问报告：`decisions/redirect-pack-20261207/D1-A.md`、`D1-B.md`、`D2-A.md`、`D2-B.md`、`D3-A.md`、`D3-B.md`、`D4-A.md`、`D4-B.md`
- 状态：`WAITING_OWNER_DECISION`。D1–D4 仍 `BLOCKED`，未启动 U4，未修改 Redirect 生产代码。
- 顾问共识：D1 空表/未命中 fail-closed + 真实链路精确条目 + 按 Registry 灰度；D2 本轮 ASCII-only、IDNA 留待显式依赖授权；D3 本批维持 GW-02 候选跨 Origin 拒绝；D4 采用 `R-07 → R-13 → R-03` 三批。
- `R-03/R-06/R-07/R-13` 仍 `OPEN_G2`；不得以裁决包或顾问建议代替所有者批准。
