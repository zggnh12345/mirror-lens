# G2 当前状态

> **历史快照声明（2026-12-09 追加）**：本文是 G2 阶段（代码基线 `efeae44…`）的状态快照，下文计数 `CLOSED=71 / COVERED_BY_P0_POTENTIAL=7 / OPEN_G2=2` 及 7 个 `COVERED_BY_P0_POTENTIAL` 行均为历史值，**不得作为当前状态引用**。3.5.28 终态以 `docs/evidence/3.5.28/g3/81-FINAL-LEDGER.csv` 为准：81 项 = 78 `CLOSED` + 3 `DEFERRED_BY_OWNER_SCOPE`（`R-10`、`P2-4`、`P2-6`）。

> 基线核验限制：所有者可见远端 `feat/3.5.28-g2` HEAD 为 `60e2e5b504a1b37e0a420d1b7d34a7c9afe94b0a`，本地 `ceb30c0` 及后续提交尚未推送；远端不可见 `u3-review/` 与 `U3-BLOCKERS.md`。四路报告 SHA 已与本地文件核对，但不能替代所有者对未推送提交的独立验收。

> 冻结解除留痕：Resolver `P2-1/2/3` 原已关闭；用户在 2026-12-08 明确“顺序你自己安排全部按批次完成”，助手在批次计划中将三项列为批 1 的零行为变化文档对齐，未见反对且随后要求继续执行；据此解除冻结并纳入 B1 复核（PASS）。`P2-4/P2-6` 不在该授权内，仍为 OPEN。（C3 两路复核通过、R-06 关闭后）

- 生成时间：2026-12-08（CST）
- 仓库：`zggnh12345/mirror-lens`
- 分支：`feat/3.5.28-g2`
- 当前代码/测试快照：`efeae4442a3f6d65434b5e42d7d1e91c85e68ae4`（U4 批 1–10 完成；B4/B5 与剩余 16 项复核全部 PASS；U3 16 项已关闭；U2 七项已关闭；R-10 维持 PARTIAL）；C3 收口快照：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`（C3 allowlist 实施并通过两路复核：空表 fail closed、exact-only、ASCII-only；`R-06` 已在 C3 范围 `CLOSED`）；上一批 C2 `e2789f6`（C2 第二轮复核 `R2-P1-01` 已修；第三轮两路独立复核 `PASS`（P0=P1=P2=0），`R-03` 已在 C2 范围转 `CLOSED`）；历史 C2 `91573b7`（首轮 P1/P2 修复）、`fe62e21`（初始实施）；C1/D3 基线与关闭证据仍为 `de1ba5922d803aaa09fa381941f567e8d57c929c`（第三、四轮 P2 已修；第五轮补充复核两路 PASS；R-07/R-13 定向关闭复核均 PASS，已转 `CLOSED`；第三轮复核版 `140f31b`，首轮修复 `00ad537`，初版 `7d42fb4`，U1 为 `f67fbe6`）
- C1/D3 门禁日志：`logs/c1-d3-r5-gate.log`，SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`（6 项 EXIT 0）；具名测试 `logs/c1-d3-r5-named-tests.log`，SHA-256 `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`（19/19 PASS）。历史版本：`logs/c1-d3-r4-gate.log` SHA-256 `fda6ef599118d3674c1fc120539027ffaa892e531df648edfd90335c84454778`
- 实施记录：`C1-D3-IMPLEMENTATION.md`
- C2 初始日志：`logs/c2-gate.log` SHA-256 `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427`；`logs/c2-named-tests.log` SHA-256 `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11`（17/17）
- C2 首轮修复日志：`logs/c2-r2-named-tests.log` SHA-256 `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe`（21/21）；`logs/c2-r2-gate.log` SHA-256 `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f`（6 项 EXIT 0、0 FAIL）
- C2 第二轮修复日志：`logs/c2-r3-named-tests.log` SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`（21/21）；反事实 `logs/c2-r3-counterfactual-perhop-chain.log` SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`（`EXPECTED_FAIL`）；`logs/c2-r3-gate.log` SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`
- 文档基线：本文件所在提交（裁决回执 + C1/D3 证据）

## 1. 身份绑定

| 对象 | 身份 | 复核范围 |
| --- | --- | --- |
| 生产代码 P1-B | `40b838a3e6f061971636b0307d7d2f21bab49593` | G3C-A 审查快照 |
| 生产/测试最终 | `87b1c64952edebde1a022e86189fe6106557362e` | G3D-C 核对快照 |
| 文档证据 | `1023545fa48ec3078b645987411ca8b45f959b8b` | G3D-C 报告所审文档 HEAD |
| 文档归档（U0） | `388cd97aee9748ebce43c162fbcc0e7d151850a4` | U0 状态表生成 HEAD |
| U1 生产/测试 | `f67fbe66153921bf587c5a9b3dc765b854f8af12` | `REVIEW-U1` 复核快照 |
| C1/D3 生产/测试 | `de1ba5922d803aaa09fa381941f567e8d57c929c` | 第三、四轮 P2 已修；第五轮补充复核 PASS；R-07/R-13 定向关闭复核 PASS，已转 `CLOSED` |
| C2 初始生产/测试 | `fe62e21526eed44cef0243d9535bec9ff17e6ef1` | 首轮独立复核 P0=0；安全 P2=4，证据 P1=2/P2=4 |
| C2 当前生产/测试 | `e2789f655d8ef466ca41d01f8819953bca5075af` | 第三轮两路复核 `PASS`（P0=P1=P2=0）；`R-03` 已在 C2 范围转 `CLOSED` |
| U1 复核 | `u1-review/REVIEW-U1.md` | 仅 `EP-P2-01`～`04`，`PASS` |
| G3C-A | `g3c-review/REVIEW-G3C-A.md` | 仅 P1-B / Endpoint 专项，`PASS` |
| G3C-B | `g3c-review/REVIEW-G3C-B.md` | Gateway/Redirect，`CHANGES_REQUIRED` |
| G3C-C | `g3c-review/REVIEW-G3C-C.md` | 证据/台账，`CHANGES_REQUIRED` |
| G3D-C | `g3d-review/REVIEW-G3D-C.md` | 仅 G3C-C 两项 P1，`PASS` |

文档 SHA-256：

- 本文件不内嵌会随同一提交变化的文档哈希，避免自引用失真。
- 需要核对时以提交后的 `git show <commit>:<path> | sha256sum` 为准；当前文档基线提交在推送后由 `git rev-parse HEAD` 固定。
- 独立复核报告哈希以归档文件实际 `sha256sum` 为准，见 `u1-review/`、`g3c-review/`、`g3d-review/`。

## 2. 81 项状态总览

| 状态 | 数量 |
| --- | ---: |
| OPEN_G2 | 2 |
| FIXED_PENDING_REVIEW | 0 |
| PARTIAL_PENDING_REVIEW | 1 |
| COVERED_BY_P0_POTENTIAL | 7 |
| CLOSED | 71 |
| 合计 | 81 |

按子系统：

| 子系统 | OPEN_G2 | PARTIAL | FIXED_PENDING_REVIEW | COVERED_BY_P0 | CLOSED |
| --- | ---: | ---: | ---: | ---: | ---: |
| Endpoint | 0 | 0 | 0 | 1 | 16 |
| Gateway策略 | 0 | 0 | 0 | 0 | 5 |
| Realm | 0 | 0 | 0 | 3 | 15 |
| Redirect/Token | 0 | 1 | 0 | 0 | 11 |
| Resolver/IP | 2 | 0 | 0 | 0 | 10 |
| SNI | 0 | 0 | 0 | 1 | 4 |
| Trust/Pin | 0 | 0 | 0 | 0 | 4 |
| Trust/SNI/出站 | 0 | 0 | 0 | 0 | 4 |
| 出站 | 0 | 0 | 0 | 1 | 1 |
| 取消 | 0 | 0 | 0 | 1 | 1 |

说明：Resolver/IP 原 5 项冻结中，`P2-1/2/3` 已按文档对齐微批修正（零行为变化）；`P2-4/P2-6` 仍属 FakeIP Resolver/Dial 范围；按所有者裁决关账延后/范围外，保持 `OPEN_G2`，不得转 CLOSED。

## 3. 逐项状态（矩阵原样）

| ID | 子系统 | 状态 | 关联提交 | 证据/备注 |
| --- | --- | --- | --- | --- |
| EP-P0-01 | Endpoint | CLOSED | 054c61f | TestEP_P0_01_*; TestCandidateBaseURLComesFromEnabledEndpointOnly；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| EP-P0-02 | Endpoint | CLOSED | 3282506 | TestEP_P0_02_*；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| G0-REALM-P0-01 | Realm | CLOSED | aa9a0fd | TestPolicyAPISourceLevel; TestREALM_P0_*；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| GW-01 | Gateway策略 | CLOSED | 28a34b4 | TestGW01_*；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| GW-02 | Gateway策略 | CLOSED | 6416d27 | TestGW02_*；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| R-01 | Redirect/Token | CLOSED | 6416d27 | TestR01_*；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| R-02 | Redirect/Token | CLOSED | 6416d27 | TestR02_NoReauthSkipsTokenFetch；U4-P0-REVIEW PASS（24/24 具名；P2-01/P2-02 非阻断） |
| EP-P1-01 | Endpoint | CLOSED | ce21441/367150a/dfbb4f3/86312bc | `TestU4MergeRejectsFakeIPEndpoint`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| EP-P1-02 | Endpoint | CLOSED | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5；U4-EP-REALM-P1-REVIEW PASS（M6 CAUGHT） |
| EP-P1-03 | Endpoint | CLOSED | 91f8c56 | `TestEP_P1_03_*` 三条具名测试；U3 独立复核 `u3-review/B2-B4-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| EP-P1-04 | Endpoint | CLOSED | 91f8c56 | `TestEP_P1_04_*` 两条具名测试；U3 独立复核 `u3-review/B2-B4-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| EP-P1-05 | Endpoint | CLOSED | bdfeeb46a95367d4a565509463b3c01c950a3b8e | `TestEP_P1_05_SetStatusWhyUsesImmediateAndSkipsRetiredRealm`、`TestRealmP106UnknownHostFailsClosed`；退役过滤/未知 Host 兜底变异均 FAIL；U4-B1–B3-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| EP-P1-06 | Endpoint | CLOSED | ce21441/367150a/dfbb4f3/86312bc | `TestU4MergeRecomputesBaseURL`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| EP-P1-07 | Endpoint | COVERED_BY_P0_POTENTIAL | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| EP-P1-08 | Endpoint | CLOSED | ce21441/367150a/dfbb4f3/41c4052/aee15a3/40b838a | 见 G2-LEDGER batch 1/4/5/8/13/14；U4-EP-REALM-P1-REVIEW PASS（M7 CAUGHT） |
| EP-P1-09 | Endpoint | CLOSED | 86d47fc | TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus、TestEndpointAddPostDeprecated；POST 已废弃，首个 Endpoint 走 batch；零 caps 显式 skipped_no_caps；遗留 AddEndpoint 仅测试用；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| EP-P1-10 | Endpoint | CLOSED | ce21441/367150a/dfbb4f3/41c4052/aee15a3/40b838a | 见 G2-LEDGER batch 1/4/5/8/13/14；`SetEndpointEnabled`/批量更新 tombstone 复活负向测试齐备；U4-B1–B3-R2 无回退，PASS（P0=P1=P2=0）；独立复核闭合 |
| G0-REALM-P1-01 | Realm | CLOSED | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5；U4-EP-REALM-P1-REVIEW PASS（M3 CAUGHT；reason/endpoint_id 子项归 G0-REALM-P1-09） |
| G0-REALM-P1-02 | Realm | CLOSED | 367150a/dfbb4f3/86312bc | `TestU4AddSourceHostNoActiveEndpointFails`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| G0-REALM-P1-03 | Realm | COVERED_BY_P0_POTENTIAL | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| G0-REALM-P1-04 | Realm | COVERED_BY_P0_POTENTIAL | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| G0-REALM-P1-05 | Realm | CLOSED | d157550 | `TestRealmP105AddEndpointUsesSharedRealmInit`；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P1-06 | Realm | CLOSED | bdfeeb46a95367d4a565509463b3c01c950a3b8e | `TestRealmP106UnknownHostFailsClosed`；未知 Host 任意兜底变异后测试 FAIL；全量 RC=0；U4-B1–B3-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| G0-REALM-P1-07 | Realm | CLOSED | 4b0789e/3282506 | 见 G2-LEDGER P1 batch 4/5；U4-EP-REALM-P1-REVIEW PASS（M5 CAUGHT；证据改指 4b0789e/3282506） |
| G0-REALM-P1-08 | Realm | COVERED_BY_P0_POTENTIAL | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| G0-REALM-P1-09 | Realm | CLOSED | 367150a/dfbb4f3/86312bc | `TestU4RealmReadRejectsMultiplePreferred、TestU4RealmListShowsEndpointAndReason`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| G0-REALM-P1-10 | Realm | CLOSED | 9a2a31f2d1bed93b51bd333f2bbc6d25b6955eb4 | `TestREALM_P1_10_*` 四条 + `TestProbePolicyReceivesSourceID` 夹具；回退 Node 摘要/去能力断言后相关用例 FAIL（M1 仅 1/4、M5 3/4；官方路径用例 PASS）；全量 RC=0；U4-B1–B3-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| G0-REALM-P1-11 | Realm | CLOSED | 86d47fc | TestEP_BATCH_RejectsHistoricalMultiplePreferred、TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite；串行化写事务内唯一性检测；历史重复报错不改写；API 409；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| GW-03 | Gateway策略 | CLOSED | 6416d27/210b114 | TestGW03_CandidateHTTPSResolverCapabilityFailsClosed、TestGW01_ResolverWithoutTargetCapabilityFailsClosed；审计 `u2-audit/gateway/AUDIT-GATEWAY.md`：实现已存在；210b114 补具名证据；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| GW-05 | Gateway策略 | CLOSED | e299109 | `TestGW05_MissingHopStateFailsClosed`、`TestGW05_InitialWithoutPolicyFailsClosed`、`TestR02_NoReauthSkipsTokenFetch`；U3 独立复核 `u3-review/B5-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| GW-04 | Gateway策略 | CLOSED | e8bfdf1/210b114 | TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP（5 子项）、TestGW02_*；审计：实现已存在；210b114 补六字段/漂移/下一跳快照证据；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| TP-01 | Trust/Pin | CLOSED | ce21441/86312bc | `TestConfirmHostAPIRejectionIsAudited`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| TP-02 | Trust/Pin | CLOSED | ce21441/86312bc | `TestEndpointRouteChangeRefreshesTrustedSnapshot、TestSourceDisableRefreshesTrustedSnapshot`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| TP-04 | Trust/Pin | CLOSED | ce21441 | Pin/Trust/Relay 定向测试；U4-TP-SN-REVIEW PASS（M4 CAUGHT） |
| TP-03 | Trust/Pin | CLOSED | 86d47fc | TestSetSourceTrustedSameHostRecheckClearsPin、TestSetSourceTrustedRecordsHost；同 Host 重勾单条 UPDATE 清 IP+needs_reconfirmation；已信任幂等；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| SN-01 | SNI | CLOSED | ce21441/e8bfdf1 | EP_P1/SN 相关具名测试；U4-TP-SN-REVIEW PASS（M6 CAUGHT） |
| SN-02 | SNI | CLOSED | ce21441/e8bfdf1/86312bc | `TestSN06_SNITouchSchedulesImmediateProbe、TestSN06_SNITouchInvalidatesOldTLSFailure`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| SN-03 | SNI | CLOSED | ce21441/e8bfdf1/86312bc | `TestU4ProbeUsesEndpointSNI`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| SN-04 | SNI | CLOSED | ce21441/e8bfdf1/86312bc | `TestU4GatewayUsesEndpointSNI`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| SN-05 | SNI | COVERED_BY_P0_POTENTIAL | 3282506 | TestEP_P0_02_*；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| OB-01 | 出站 | CLOSED | ce21441/86312bc | `TestU4EndpointProbeRejectsPrivateWithoutOptIn`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| OB-02 | 出站 | COVERED_BY_P0_POTENTIAL | 6416d27 | TestR01_*；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| G0-CANCEL-01 | 取消 | COVERED_BY_P0_POTENTIAL | 28a34b4 | TestGW01_*；见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C；未关闭 |
| G0-CANCEL-02 | 取消 | CLOSED | 71b594a/86312bc | `TestGW01_CanceledContextSkipsResolution`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| R-03 | Redirect/Token | CLOSED | e2789f6（初始 fe62e21；首轮 91573b7） | TestClassifyEndpointOrigin*、TestClassifyRedirectTarget*、TestOfficialLegacyCDNChainContinuesWithoutPolicy、TestOfficialBackToOriginStripsHeaders、TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch、TestRedirectChainHolderSurvivesNextHop、TestR01_*、TestR02_*、TestD3*、TestRedirectHopState*；门禁 `logs/c2-r3-gate.log`；具名 `logs/c2-r3-named-tests.log` 21/21；反事实 `logs/c2-r3-counterfactual-perhop-chain.log` EXPECTED_FAIL；C/External allowlist 属 R-06/C3；第三轮两路复核 `PASS`（`c2-review/REVIEW-C2-SECURITY-R3.md`、`REVIEW-C2-EVIDENCE-R3.md`）；关闭范围仅 C2，C/External allowlist 属 R-06/C3 |
| R-04 | Redirect/Token | CLOSED | 6416d27/210b114 | TestR04_OfficialToCDNStripsCookie、TestR04_BackToOfficialStripsCookie、TestR04_TokenCrossOriginRedirectRejected、TestOfficialBackToOriginStripsHeaders；审计：所有可达跨 Origin 路径已清 Cookie；210b114 补具名证据；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| R-05 | Redirect/Token | CLOSED | 86d47fc/5104a03 | TestGuardCloneCopiesOptionsAndIsolatesState、TestTokenGuardNilUsesIndependentClone；TokenGuard 为 nil 时独立 Clone，选项复制不共享；装配层可测；两路独立复核 `PASS`（证据 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`、安全 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）； |
| R-06 | Redirect/Token | CLOSED | c516778/ca97e60 | TestEmptyTableFailsClosed、TestExactMatchOnly、TestKeyIsolation、TestOfficialCrossOriginRedirectRequiresAllowlist、TestOfficialCrossOriginAllowlistHitStripsAndMarksCDN、TestOfficialCDNMultiHopRequiresEveryHost、TestRedirectTrust*；门禁 `logs/c3-gate.log` EXIT 0；具名 `logs/c3-named-tests.log` 31/31；静态 `logs/c3-static-guard.log`；生产表 0 条；两路复核 `PASS`（`c3-review/REVIEW-C3-SECURITY.md`、`REVIEW-C3-EVIDENCE.md`），关闭范围仅官方 B，C/External 未接线 |
| R-07 | Redirect/Token | CLOSED | de1ba59 | `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestC1CandidateIdentityUsesPolicyHostNotIdentityHost`、`TestC1OfficialWithoutOriginFailsClosed`、`TestC1OfficialUpstreamAloneFailsClosed`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`、`TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy`、`TestIdentityConstructors`、`TestRegistryRequestIdentityAuthorityAndValidity`、`TestCredentialTargetHostIsTheOnlyCredentialBinding`、`TestRegistryCredentialViewUsesActualCredentialTargetHost`、`TestRegistryCredentialViewDoesNotUseLogicalHost`；门禁 `logs/c1-d3-r5-gate.log`（HEAD `de1ba59`，6 项 EXIT 0；具名测试见 `logs/c1-d3-r5-named-tests.log`）；三轮复核均 `CHANGES_REQUIRED`，第四轮文档 P2 已修；第五轮补充复核 PASS；R-07 定向关闭复核 PASS（`CLOSURE-R-07`，P0=P1=P2=0，SHA-256 `2fd1bfd8fc174e327ddd1861d5399be377176e3177287d0a7ea366c5d64944f3`）；未关闭 |
| R-13 | Redirect/Token | CLOSED | de1ba59 | `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestInitialOfficialSnapshotIsImmutable`、`TestRedirectHopStateValidationAndRoundTrip`；门禁 `logs/c1-d3-r5-gate.log`（HEAD `de1ba59`，6 项 EXIT 0；具名测试见 `logs/c1-d3-r5-named-tests.log`）；三轮复核均 `CHANGES_REQUIRED`，第四轮文档 P2 已修；第五轮补充复核 PASS；R-13 定向关闭复核 PASS（`CLOSURE-R-13`，P0=P1=P2=0，SHA-256 `d57b2bc04038fc111f014abf632bceb23920a2bf9244b87a17373cddc77e5b8c`）；未关闭 |
| P1-1 | Resolver/IP | CLOSED | ce21441/86312bc | `TestU4EndpointProbeRejectsPrivateWithoutOptIn`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| P1-2 | Resolver/IP | CLOSED | ce21441/86312bc | `TestAllowPrivateDoesNotAllowSpecialPurpose、TestFakeIPRangeBoundaries、TestCheckURLRejectsFakeIPLiteral、TestDefaultStillBlocksPrivateAndFakeIP`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| P1-3 | Resolver/IP | CLOSED | ce21441/86312bc | `TestAllowPrivateStillAllowsRFC1918AndULA、TestCompatAllowPrivateKeepsRFC1918AndULA`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| P1-4 | Resolver/IP | CLOSED | ce21441/86312bc | `TestTokenGuardNilUsesIndependentClone`；U4-REMAINING 独立复核 PASS（HEAD 86312bc） |
| P1-5 | Resolver/IP | CLOSED | ce21441/efeae44 | `TestP15TLSInfoResolvesOnceAndDialsLiteral、TestP15TLSInfoResolveFailureDoesNotFallbackToDial、TestP15TLSDialTargetHonorsIPFamily、TestP15TLSDialTargetEmptyAfterFamilyFilterFails`；U4-REMAINING 独立复核 PASS（HEAD efeae44） |
| P1-6 | Resolver/IP | CLOSED | ce21441 | RESOLVER-P1 相关具名测试；U4-RESOLVER-REVIEW PASS（M5 CAUGHT；行为与 EP-P1-01 共用测试，ID 不同） |
| EP-P2-01 | Endpoint | CLOSED | f67fbe6 | `TestEP_BATCH_GetStateSeparatesRetired`：EndpointBatchState 单只读事务快照；PUT 写事务内返回状态；`REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`；未关闭 |
| EP-P2-02 | Endpoint | CLOSED | f67fbe6 | `go vet/编译；局部 retiredIDs 已删除`：单一数据来源 `endpointBatchStateQ`，无局部 retiredIDs 收集；`REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`；未关闭 |
| EP-P2-03 | Endpoint | CLOSED | f67fbe6 | `TestT13_RetiredIDsFullAscending、TestT13_TombstoneSideTablesRetained、TestT13_GetPUTRoundTripDisabledEndpoint(API)`：多墓碑升序、侧表保留、disabled 往返均实跑通过；`REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`；未关闭 |
| EP-P2-04 | Endpoint | CLOSED | f67fbe6 | `TestT13_GetAllRetiredPUTRequiresConfirmation`：保留 `confirm_retire_all` 确认门：未确认 400、确认后 200；`REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`；未关闭 |
| EP-P2-05 | Endpoint | CLOSED | `TestEP_P2_05_SelectEndpointReturnsPreferredFirst`、`TestEP_P2_05_NoPreferredFallsBackToSmallestID` | 待补防回归测试；U3 独立复核 `u3-review/B1-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P2-01 | Realm | CLOSED | 9dde452 | `TestMergeP201_InternalDivergenceRejected`、`TestMergeP201_PreferredRealmDoesNotOverrideConflict`、`TestMergeP201_PlanRejectsMissingOrRetired`、`TestMergeP201_PlanReadOnly`、`TestRealmP201MergeSameHostDifferingRealmNotHidden`、`TestMerge_ConflictRejectsNoUnion`、`TestMergePlanAPIRoute`、`TestMergeP201FrontendPlanContract`；去 `len!=1` 与 preferred 遮蔽两条变异均 FAIL；全量 RC=0；U4-B5-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| G0-REALM-P2-02 | Realm | CLOSED | 01a0161 | `TestRealmP202AuditContainsEndpointHostGenOldNew`；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P2-03 | Realm | CLOSED | 01a0161 | `TestRealmP203GetPolicyRejectsRetiredAndArchivedNode`；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P2-04 | Realm | CLOSED | 01a0161 | `TestRealmP204SetRepoHostUsesImmediate`；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P2-05 | Realm | CLOSED | 9814c6d | `TestRealmP205*` 三条；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| G0-REALM-P2-06 | Realm | CLOSED | 01a0161 | `TestRealmP206ListExcludesRetiredNode`；U3 独立复核 `u3-review/B6-B9-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| TP-05 | Trust/SNI/出站 | CLOSED | f5afd1674586c1582c3caa08b681ae3991bbd4df | `TestConfirmTrustedHostBindsEndpointAndClearsPin`、`TestConfirmHostAPIBoundConfirmation`、`TestConfirmHostAPIConfirmedIsIdempotent`、`TestTrustedUIHidesConfirmForDisabledSource`、UI 显式按钮；具名测试 + 全量 RC=0；去 Endpoint ID 绑定、去混用拦截、去掉停用源隐藏按钮等反向变异均 CAUGHT；U4-B4-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| TP-06 | Trust/SNI/出站 | CLOSED | f5afd1674586c1582c3caa08b681ae3991bbd4df | `TestEnsurePinsSkipsUnconfirmedStates`、`TestRepinConfirmedHostPrivateResultRejected`、`TestConfirmHostAPIClearsGatewayPinOnRepinFailure`、`TestConfirmHostAPIConfirmedIsIdempotent`；具名测试 + 全量 RC=0；去 `RemoveTrusted`、去 confirmed 幂等分支等反向变异均 CAUGHT；U4-B4-R2 PASS（P0=P1=P2=0）；独立复核闭合 |
| SN-06 | Trust/SNI/出站 | CLOSED | cf14c34 | `TestSN06_SNITouchSchedulesImmediateProbe`、`TestSN06_SNITouchInvalidatesOldTLSFailure`；U3 独立复核 `u3-review/B2-B4-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| OB-03 | Trust/SNI/出站 | CLOSED | d093c5ad642393a328db73ca8512e30dde8e4824 | OB-03-CLOSURE.md；feed 固定性/Guard/拨号/每跳重检均已核验；无自定义 URL 入口；文档确认关闭 |
| R-08 | Redirect/Token | CLOSED | 4aa90f9 | `TestR08_OuterTenHopGuard`、`TestR08_PathCapsUnchangedByOuterGuard`；U3 独立复核 `u3-review/B2-B4-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| R-09 | Redirect/Token | CLOSED | 9c5795d0464af402849b93a4e1deeffeed121834 | `TestMatchTypeOnlyExact`、`TestOfficialCrossOriginRejectsUserinfoTarget`、`TestNewRejectsWildcardAndSuffixEntries` + redirecttrust 既有测试；`match_type` 放开变异后 `TestMatchTypeOnlyExact` FAIL；全量 RC=0；U4-B6-R09 PASS：冻结范围内 exact/ASCII/443/userinfo/IP/空表 fail-closed 均成立；`*.suffix`/IDNA/C/External 不重开、R-09 不整体关闭 |
| R-10 | Redirect/Token | PARTIAL_PENDING_REVIEW | 6e17cb4 | TestTOKEN_GEN_KeyIncludesGuardTransportGen；本地已实现独立 Clone 装配与对象级状态隔离断言；A2/§5.9 仍按 TOKEN-GEN-RULING 排除，维持 PARTIAL；局部修复待复核 |
| R-11 | Redirect/Token | CLOSED | `TestR11_VerifyCredentialCarriesLogicalUpstreamSnapshot` | 待补 S-42 具名测试；U3 独立复核 `u3-review/B1-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| P2-1 | Resolver/IP | CLOSED | — | 文档审计 + 既有配置测试；U3 独立复核 `u3-review/B1-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| P2-2 | Resolver/IP | CLOSED | — | 文档审计 + 既有配置测试；U3 独立复核 `u3-review/B1-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| P2-3 | Resolver/IP | CLOSED | — | `TestFallbackClientIgnoresGuardRelaxationRED`；U3 独立复核 `u3-review/B1-REVIEW.md` PASS；反向变异与全量测试通过；复核通过 |
| P2-4 | Resolver/IP | OPEN_G2 | — | —；所有者裁决：关账延后、范围外；不授权生产实现，不得转 CLOSED；延期/范围外 |
| P2-5 | Resolver/IP | CLOSED | 0504b4a | TestClassifyErrDNSBeforeTimeout；U4-RESOLVER-REVIEW PASS（M4 CAUGHT） |
| P2-6 | Resolver/IP | OPEN_G2 | — | —；所有者裁决：关账延后、范围外；不授权生产实现，不得转 CLOSED；延期/范围外 |
## 4. 已确认结论与边界

- P1-B 的 GET/PUT 往返、活动集合与墓碑分离已由 G3C-A `PASS`；该 PASS 不外溢为整个 Endpoint 工作包通过。
- G3D-C 仅关闭 G3C-C 的两项证据 P1；不得用它关闭 G3C-B 的 Gateway/Redirect P1。
- G3C-B 的 R-06 运行时 allowlist 已由 C3 实施（空表 fail closed、exact-only、ASCII-only）并经两路独立复核 `PASS`，`R-06` 已在 C3 范围 `CLOSED`；C2 已实现 R-03 的逐跳分类与 snapshot 写回，第三轮两路独立复核 `PASS`，`R-03` 已在 C2 范围转 `CLOSED`；R-07/R-13 已由 C1 实施并经定向关闭复核 PASS 转 `CLOSED`。
- Redirect D1–D4 已由所有者正式裁决：`D1=1 / D2=1 / D3=4 / D4=1`；C1 与 D3 观测已完成并通过关闭复核，C2 已通过第三轮复核并关闭 R-03，C3 已通过两路复核并关闭 R-06；Redirect 三批全部收口。
- `CLOSED=71`：U1 四项、`R-07`/`R-13`/`R-03`/`R-06`、U2 七项、U3 复核关闭 16 项、U4 复核关闭 39 项（含剩余 16 项，报告 `u4-review/REVIEW-U4-REMAINING.md`）；其余 10 项为 `PARTIAL_PENDING_REVIEW` 1、`COVERED_BY_P0_POTENTIAL` 7、`OPEN_G2` 2，按裁决保留。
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

## 6. Redirect 裁决与 C1/D3 状态

- 裁决包：`decisions/REDIRECT-OWNER-DECISION-PACK.md`；正式裁决已追加并转为 `DECIDED`。
- 裁决：`D1=1`（空表 fail-closed、Host 逐项批准）、`D2=1`（ASCII-only、不新增 IDNA）、`D3=4`（维持 GW-02 + 拒绝观测）、`D4=1`（`R-07 → R-13 → R-03` 三批）。
- C1 + D3 观测：当前代码 `de1ba59`，r5 门禁 6 项 `EXIT: 0`、具名 19/19 PASS；第三、四轮 P2 已全部修复，第五轮补充复核 PASS；R-07/R-13 定向关闭复核均 PASS，已转 `CLOSED`。
- `R-07`、`R-13`：`CLOSED`；`CLOSURE-R-07` 与 `CLOSURE-R-13` 均 P0=P1=P2=0，分别绑定 `de1ba59` 与 r5 日志。
- C2：初始 `fe62e21`、首轮修复 `91573b7`、第二轮修复 `e2789f6`；首轮两路 CHANGES_REQUIRED（安全 P2=4，证据 P1=2/P2=4）与第二轮证据 P1-01 均已修复；第三轮两路独立复核均 `PASS`（P0=P1=P2=0），绑定 `e2789f6` 与 21 项具名/门禁/反事实日志。
- `R-03`：`CLOSED`，关闭范围仅 C2（逐跳分类、A 快照写回、O 初始快照恢复、B legacy no-reauth）；C/External allowlist 归 `R-06`/C3。复核报告：`c2-review/REVIEW-C2-SECURITY-R3.md`（SHA-256 `95546033e0916adaf7eec06795a5b9e6788453d890d6e81ba75f77c27b52198c`）、`c2-review/REVIEW-C2-EVIDENCE-R3.md`（SHA-256 `526dc852d2a59cafb222746ebe9ed6b9a93fb3179d4066ee2521bff247206df8`）。
- C3：`c516778`（allowlist 包、空生产表）+ `ca97e60`（官方 B 类接线与测试）；空表/未命中/非法目标 fail closed，生产表 0 条；门禁 6 项 EXIT 0、具名 31/31、静态守卫通过；两路复核 `PASS`（P0=P1=P2=0）。详见 `C3-ALLOWLIST.md`。
- `R-06`：`CLOSED`，范围仅官方 B 类空表 allowlist + 拒绝路径；C/External 接线、非空生产条目不在关闭范围。
- U2：`210b114` + `86d47fc`/`5104a03`/`1748804`/`7214b5f` 完成实施与三轮复核；`G0-REALM-P1-11`、`EP-P1-09`、`TP-03`、`R-05`、`GW-03`、`GW-04`、`R-04` 在 U2 范围 `CLOSED`（两路 PASS）；`GW-05` 已在 U3 批 5 修复待复核。
- 未合并 main、未打 tag、未发布/部署。

## 7. 已知门禁风险（不在 C2 范围）

- `G2-GATE-FLAKE-01`（OPEN）：`internal/unified` 的 `TestT52ReserveRCommitRace` 为基线既有竞态。`budget.go:133-146` 分开读取 `used`/`reserved` 且只 CAS `reserved`，`Commit` 在 `:163-164` 先减 `reserved` 再加 `used`，窗口内允许超额预留。
- 复现：`go test ./internal/unified -run '^TestT52ReserveRCommitRace$' -count=200` 在 2026-12-07 多轮复测出现 6～9 次 `成功预留 = 17, want 16`（竞态波动，非固定计数）。
- 归属：`git diff --stat main de1ba59 -- internal/unified` 为空；`git blame` 指向 `cd69a87`（3.5.17），非 `de1ba59` 引入。
- `G2-GATE-FLAKE-02`（观察）：C3 首次全量 `go test ./...` 时 `internal/gateway.TestReplicaRaceSlowCandidatesStillConfirm` 以 1.019s 超过 1s 阈值失败；单独重跑 3/3 通过（0.66–1.06s），非 C3 改动引入，未改阈值。
- 处置：本批不改该文件（不在 G2 C1 授权范围）；r5 的 `EXIT: 0` 只代表单次运行，不宣称全量测试可稳定复现。G2 最终验收前必须单独修复并复核该竞态。
