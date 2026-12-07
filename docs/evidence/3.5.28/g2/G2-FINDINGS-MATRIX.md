# G2 全量 finding 逐项台账（3.5.28）

- 基线：`988e80b12a952736c5287468e56ba1dfc2b4ec74`（G1 事后审查归档后）
- 口径：7 P0 / 49 P1 / 25 P2 = 81 项，跨文件未去重；当前 `CLOSED=8`（`EP-P2-01`～`EP-P2-04` + `R-07` + `R-13` + `R-03` + `R-06`），其余尚未关闭。
- 状态：`FIXED_PENDING_REVIEW`=已提交代码/具名测试但未独立关闭；`PARTIAL_PENDING_REVIEW`=部分实施仍留缺口；`COVERED_BY_P0_POTENTIAL`=生产调用链已由 P0 关闭但导出方法仍在；`OPEN_G2`=未实施或未闭合。
- 原始日志：门禁原始输出见 `G2-ACCEPTANCE.md` §2 与 `g1-postreview/REVIEW-G1-C.md` §1；逐 finding 原始日志若未归档，按缺口登记，不以本表代替。
- 独立 Reviewer：G1 事后三线、G3 三线（基线 `6e17cb4`）、G3B 三线（基线 `eff5241`/代码 `40b838a`）、G3C 三线（基线 `7b5f5d0`）均已归档；G3B-C 关于 R-08~R-11 的建议已由 G3C-C 纠正；G3C 三线未关闭任何 finding；U1 独立复核（`REVIEW-U1`，代码 `f67fbe6`，文档 `e2bb9ed`）关闭 4 项 EP-P2。C1/D3 首轮（`7d42fb4`）至第四轮独立复核均为 `CHANGES_REQUIRED`；P2 已由 `de1ba59` 与后续文档提交修复；第五轮安全/契约与证据/验收补充复核均 `PASS`（P0=P1=P2=0）。R-07 与 R-13 的定向关闭复核分别由 `CLOSURE-R-07`（PASS，P0=P1=P2=0）与 `CLOSURE-R-13`（PASS，P0=P1=P2=0）完成，两项转 `CLOSED`，当前 `CLOSED=6`。C2 代码 `fe62e21` 已提交并生成本地门禁与 17 项具名测试日志，`R-03` 仅转 `FIXED_PENDING_REVIEW`。首轮独立复核两路均 `CHANGES_REQUIRED`，P0=0；安全/契约 P2=4、证据/验收 P1=2/P2=4，已由 `91573b7` 全部修复并生成 21 项具名日志与重跑门禁。第二轮安全/契约 `PASS`；证据/验收发现 `R2-P1-01`（链共享断言无判别力），已由 `e2789f6` 修复并通过反事实验证；第三轮安全/契约与证据/验收均 `PASS`（P0=P1=P2=0），`R-03` 已在 C2 范围转 `CLOSED`，`CLOSED=7`。C3 已实施 R-06 空表 allowlist 与拒绝路径并经两路复核 `PASS`，`R-06` 转 `CLOSED`，`CLOSED=8`；C/External 接线未做。

## P0（7）

| ID | 组 | DEC/设计落点 | 当前实现文件 | 修复提交 | 具名测试 | 原始日志 | 独立 Reviewer | 状态 |
|---|---|---|---|---|---|---|---|---|
| EP-P0-01 | Endpoint | EP-009；R0.26 §3.5/§3.9 | internal/store/sources.go; internal/store/endpoints.go; internal/runner/p0_1_pipeline.go | 054c61f | TestEP_P0_01_*; TestCandidateBaseURLComesFromEnabledEndpointOnly | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| EP-P0-02 | Endpoint | EP-009/EP-010；R0.26 §3.8 | internal/api/api.go; internal/store/endpoints.go | 3282506 | TestEP_P0_02_* | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P0-01 | Realm | EP-010；R0.26 §3.8 | internal/api/policy.go; internal/api/endpoints.go; internal/store/endpoint_realm.go | aa9a0fd | TestPolicyAPISourceLevel; TestREALM_P0_* | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| GW-01 | Gateway策略 | FIP-010；R0.26 §5.7 | internal/gateway/gateway.go | 28a34b4 | TestGW01_* | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| GW-02 | Gateway策略 | FIP-010；R0.26 §5.7 | internal/gateway/gateway.go | 6416d27 | TestGW02_* | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| R-01 | Redirect/Token | FIP-010；R0.26 §5.7/§9.4 | internal/gateway/gateway.go | 6416d27 | TestR01_* | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |
| R-02 | Redirect/Token | FIP-010；R0.26 §5.7 | internal/v2auth/hop.go; internal/gateway/registryprivate.go | 6416d27 | TestR02_NoReauthSkipsTokenFetch | G2-ACCEPTANCE §2 / REVIEW-G1-C §1 | 未关闭 | FIXED_PENDING_REVIEW |

## P1（49）

| ID | 组 | DEC/设计落点 | 当前实现文件 | 修复提交 | 具名测试 | 原始日志 | 独立 Reviewer | 状态 |
|---|---|---|---|---|---|---|---|---|
| EP-P1-01 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| EP-P1-02 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| EP-P1-03 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| EP-P1-04 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| EP-P1-05 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER batch 1/4/5/7 | ce21441/367150a/dfbb4f3/7d90eda | 见 G2-LEDGER batch 1/4/5/7 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | PARTIAL_PENDING_REVIEW |
| EP-P1-06 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| EP-P1-07 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER P1 batch 1/4/5 | ce21441/367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 1/4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| EP-P1-08 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER batch 1/4/5/8/13/14 | ce21441/367150a/dfbb4f3/41c4052/aee15a3/40b838a | 见 G2-LEDGER batch 1/4/5/8/13/14 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| EP-P1-09 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | internal/store/endpoints.go; internal/store/endpoint_batch.go; internal/api/endpoints.go | 86d47fc | TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus、TestEndpointAddPostDeprecated | POST 已废弃，首个 Endpoint 走 batch；零 caps 显式 skipped_no_caps；遗留 AddEndpoint 仅测试用 | 待独立复核 | FIXED_PENDING_REVIEW |
| EP-P1-10 | Endpoint | EP-002/003/008/009/010；§3.1–§3.5 | 见 G2-LEDGER batch 1/4/5/8/13/14 | ce21441/367150a/dfbb4f3/41c4052/aee15a3/40b838a | 见 G2-LEDGER batch 1/4/5/8/13/14 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P1-01 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P1-02 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P1-03 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| G0-REALM-P1-04 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| G0-REALM-P1-05 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P1-06 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P1-07 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P1-08 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| G0-REALM-P1-09 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| G0-REALM-P1-10 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 见 G2-LEDGER P1 batch 4/5 或 C 线审查 | 367150a/dfbb4f3 | 见 G2-LEDGER P1 batch 4/5 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P1-11 | Realm | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | internal/store/endpoint_batch.go; internal/store/endpoints.go; internal/api/endpoints.go | 86d47fc | TestEP_BATCH_RejectsHistoricalMultiplePreferred、TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite | 串行化写事务内唯一性检测；历史重复报错不改写；API 409 | 待独立复核 | FIXED_PENDING_REVIEW |
| GW-03 | Gateway策略 | FIP-009/010；§5.7 | internal/gateway/gateway.go | 6416d27/210b114 | TestGW03_CandidateHTTPSResolverCapabilityFailsClosed、TestGW01_ResolverWithoutTargetCapabilityFailsClosed | 审计 `u2-audit/gateway/AUDIT-GATEWAY.md`：实现已存在；210b114 补具名证据 | 待独立复核 | FIXED_PENDING_REVIEW |
| GW-05 | Gateway策略 | FIP-009/010；§5.7 | internal/gateway/registryprivate.go; internal/v2auth/hop.go（删除） | 86d47fc | TestR02_NoReauthSkipsTokenFetch、TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch | IsNoReauth 旧兼容分支已删；缺失逐跳状态仍落回 PolicyFromContext，fail-closed 未做 | 仅部分 | PARTIAL_PENDING_REVIEW |
| GW-04 | Gateway策略 | FIP-010；§5.7 | internal/gateway/redirect_classify.go; internal/gateway/gateway.go | e8bfdf1/210b114 | TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP（5 子项）、TestGW02_* | 审计：实现已存在；210b114 补六字段/漂移/下一跳快照证据 | 待独立复核 | FIXED_PENDING_REVIEW |
| TP-01 | Trust/Pin | FIP-009/010；§5.7 | internal/store/trusted.go | ce21441 | Pin/Trust/Relay 定向测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| TP-02 | Trust/Pin | FIP-009/010；§5.7 | internal/store/trusted.go | ce21441 | Pin/Trust/Relay 定向测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| TP-04 | Trust/Pin | FIP-009/010；§5.7 | internal/store/trusted.go | ce21441 | Pin/Trust/Relay 定向测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| TP-03 | Trust/Pin | FIP-009/010；§5.7 | internal/store/trusted.go | 86d47fc | TestSetSourceTrustedSameHostRecheckClearsPin、TestSetSourceTrustedRecordsHost | 同 Host 重勾单条 UPDATE 清 IP+needs_reconfirmation；已信任幂等 | 待独立复核 | FIXED_PENDING_REVIEW |
| SN-01 | SNI | FIP-010；§5.7 | internal/api/endpoints.go; internal/gateway/sni.go; internal/probe/registryhost.go | ce21441/e8bfdf1 | EP_P1/SN 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| SN-02 | SNI | FIP-010；§5.7 | internal/api/endpoints.go; internal/gateway/sni.go; internal/probe/registryhost.go | ce21441/e8bfdf1 | EP_P1/SN 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| SN-03 | SNI | FIP-010；§5.7 | internal/api/endpoints.go; internal/gateway/sni.go; internal/probe/registryhost.go | ce21441/e8bfdf1 | EP_P1/SN 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| SN-04 | SNI | FIP-010；§5.7 | internal/api/endpoints.go; internal/gateway/sni.go; internal/probe/registryhost.go | ce21441/e8bfdf1 | EP_P1/SN 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| SN-05 | SNI | EP-010；§3.8 | covered_by_p0; internal/api/api.go | 3282506 | TestEP_P0_02_* | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| OB-01 | 出站 | FIP-009；§5 | internal/probe/registryhost.go | ce21441 | Probe Guard 定向测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| OB-02 | 出站 | FIP-010；§5.7 | covered_by_p0; internal/gateway/gateway.go | 6416d27 | TestR01_* | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| G0-CANCEL-01 | 取消 | FIP-010；§5.7 | covered_by_p0; internal/gateway/gateway.go | 28a34b4 | TestGW01_* | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | COVERED_BY_P0_POTENTIAL |
| G0-CANCEL-02 | 取消 | FIP-010；§5.7 | internal/gateway/registryprivate.go | 71b594a | 定向 gateway auth/stale 测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| R-03 | Redirect/Token | FIP-010；§5.7/§9.4 | internal/gateway/redirect_classify.go; internal/gateway/gateway.go; internal/store/policy.go; internal/v2auth/redirect_state.go | e2789f6（初始 fe62e21；首轮 91573b7） | TestClassifyEndpointOrigin*、TestClassifyRedirectTarget*、TestOfficialLegacyCDNChainContinuesWithoutPolicy、TestOfficialBackToOriginStripsHeaders、TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch、TestRedirectChainHolderSurvivesNextHop、TestR01_*、TestR02_*、TestD3*、TestRedirectHopState* | 门禁 `logs/c2-r3-gate.log`；具名 `logs/c2-r3-named-tests.log` 21/21；反事实 `logs/c2-r3-counterfactual-perhop-chain.log` EXPECTED_FAIL；C/External allowlist 属 R-06/C3 | 第三轮两路复核 `PASS`（`c2-review/REVIEW-C2-SECURITY-R3.md`、`REVIEW-C2-EVIDENCE-R3.md`）；关闭范围仅 C2，C/External allowlist 属 R-06/C3 | CLOSED |
| R-04 | Redirect/Token | FIP-010；§5.7 | internal/gateway/gateway.go; internal/gateway/registryauth.go | 6416d27/210b114 | TestR04_OfficialToCDNStripsCookie、TestR04_BackToOfficialStripsCookie、TestR04_TokenCrossOriginRedirectRejected、TestOfficialBackToOriginStripsHeaders | 审计：所有可达跨 Origin 路径已清 Cookie；210b114 补具名证据 | 待独立复核 | FIXED_PENDING_REVIEW |
| R-05 | Redirect/Token | FIP-011；§5.7 | internal/gateway/gateway.go; internal/safehttp/safehttp.go | 86d47fc/5104a03 | TestGuardCloneCopiesOptionsAndIsolatesState、TestTokenGuardNilUsesIndependentClone | TokenGuard 为 nil 时独立 Clone，选项复制不共享；装配层可测 | 待独立复核 | FIXED_PENDING_REVIEW |
| R-06 | Redirect/Token | FIP-010；§9.4 | internal/redirecttrust/redirecttrust.go; internal/redirecttrust/table.go; internal/gateway/redirect_classify.go; internal/gateway/gateway.go | c516778/ca97e60 | TestEmptyTableFailsClosed、TestExactMatchOnly、TestKeyIsolation、TestOfficialCrossOriginRedirectRequiresAllowlist、TestOfficialCrossOriginAllowlistHitStripsAndMarksCDN、TestOfficialCDNMultiHopRequiresEveryHost、TestRedirectTrust* | 门禁 `logs/c3-gate.log` EXIT 0；具名 `logs/c3-named-tests.log` 31/31；静态 `logs/c3-static-guard.log`；生产表 0 条 | 两路复核 `PASS`（`c3-review/REVIEW-C3-SECURITY.md`、`REVIEW-C3-EVIDENCE.md`），关闭范围仅官方 B，C/External 未接线 | CLOSED |
| R-07 | Redirect/Token | FIP-010；§5.7 | 已实施 RegistryRequestIdentity 载体（C1） | de1ba59 | `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestC1CandidateIdentityUsesPolicyHostNotIdentityHost`、`TestC1OfficialWithoutOriginFailsClosed`、`TestC1OfficialUpstreamAloneFailsClosed`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`、`TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy`、`TestIdentityConstructors`、`TestRegistryRequestIdentityAuthorityAndValidity`、`TestCredentialTargetHostIsTheOnlyCredentialBinding`、`TestRegistryCredentialViewUsesActualCredentialTargetHost`、`TestRegistryCredentialViewDoesNotUseLogicalHost` | 门禁 `logs/c1-d3-r5-gate.log`（HEAD `de1ba59`，6 项 EXIT 0；具名测试见 `logs/c1-d3-r5-named-tests.log`）；三轮复核均 `CHANGES_REQUIRED`，第四轮文档 P2 已修；第五轮补充复核 PASS；R-07 定向关闭复核 PASS（`CLOSURE-R-07`，P0=P1=P2=0，SHA-256 `2fd1bfd8fc174e327ddd1861d5399be377176e3177287d0a7ea366c5d64944f3`） | 未关闭 | `CLOSED` |
| R-13 | Redirect/Token | FIP-010；§5.7 | 已实施 initialOfficialSnapshot 载体（C1） | de1ba59 | `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestInitialOfficialSnapshotIsImmutable`、`TestRedirectHopStateValidationAndRoundTrip` | 门禁 `logs/c1-d3-r5-gate.log`（HEAD `de1ba59`，6 项 EXIT 0；具名测试见 `logs/c1-d3-r5-named-tests.log`）；三轮复核均 `CHANGES_REQUIRED`，第四轮文档 P2 已修；第五轮补充复核 PASS；R-13 定向关闭复核 PASS（`CLOSURE-R-13`，P0=P1=P2=0，SHA-256 `d57b2bc04038fc111f014abf632bceb23920a2bf9244b87a17373cddc77e5b8c`） | 未关闭 | `CLOSED` |
| P1-1 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P1-2 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P1-3 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P1-4 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P1-5 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P1-6 | Resolver/IP | FIP-001/002/003/005/006；§5 | internal/probe/*; internal/safehttp/*; internal/api/endpoints.go | ce21441 | RESOLVER-P1 相关具名测试 | 见具名测试/G2-ACCEPTANCE；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |

## P2（25）

| ID | 组 | DEC/设计落点 | 当前实现文件 | 修复提交 | 具名测试 | 原始日志 | 独立 Reviewer | 状态 |
|---|---|---|---|---|---|---|---|---|
| EP-P2-01 | Endpoint | §3.1–§3.5 | 已实施并独立复核通过 | f67fbe6 | `TestEP_BATCH_GetStateSeparatesRetired`：EndpointBatchState 单只读事务快照；PUT 写事务内返回状态 | `REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0` | 未关闭 | `CLOSED` |
| EP-P2-02 | Endpoint | §3.1–§3.5 | 已实施并独立复核通过 | f67fbe6 | `go vet/编译；局部 retiredIDs 已删除`：单一数据来源 `endpointBatchStateQ`，无局部 retiredIDs 收集 | `REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0` | 未关闭 | `CLOSED` |
| EP-P2-03 | Endpoint | §3.1–§3.5 | 已实施并独立复核通过 | f67fbe6 | `TestT13_RetiredIDsFullAscending、TestT13_TombstoneSideTablesRetained、TestT13_GetPUTRoundTripDisabledEndpoint(API)`：多墓碑升序、侧表保留、disabled 往返均实跑通过 | `REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0` | 未关闭 | `CLOSED` |
| EP-P2-04 | Endpoint | §3.1–§3.5 | 已实施并独立复核通过 | f67fbe6 | `TestT13_GetAllRetiredPUTRequiresConfirmation`：保留 `confirm_retire_all` 确认门：未确认 400、确认后 200 | `REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0）；报告 `u1-review/REVIEW-U1.md` SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0` | 未关闭 | `CLOSED` |
| EP-P2-05 | Endpoint | §3.1–§3.5 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-01 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-02 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-03 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-04 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-05 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| G0-REALM-P2-06 | Realm | §3.1/§3.3/§3.8 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| TP-05 | Trust/SNI/出站 | §5.7/§5 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| TP-06 | Trust/SNI/出站 | §5.7/§5 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| SN-06 | Trust/SNI/出站 | §5.7/§5 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| OB-03 | Trust/SNI/出站 | §5.7/§5 | 未逐项实施 | — | — | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| R-08 | Redirect/Token | §5.7/§9.4 | 外层 10 跳保护未实施 | — | — | 无实现证据 | 未关闭 | OPEN_G2 |
| R-09 | Redirect/Token | §5.7/§9.4 | 目标规范化/匹配流水线未实施 | — | — | 无实现证据 | 未关闭 | OPEN_G2 |
| R-10 | Redirect/Token | §5.7/§9.4 | Guard/Transport 装配代际已实现；A2 authSnapshot 与 §5.9 完整配置代际仍缺 | 6e17cb4 | TestTOKEN_GEN_KeyIncludesGuardTransportGen | 仅 key 函数测试；residual 见 TOKEN-GEN-RULING | 未关闭 | PARTIAL_PENDING_REVIEW |
| R-11 | Redirect/Token | §5.7/§9.4 | VerifyCredential 缺 LogicalUpstream，未实施 | — | — | 无实现证据 | 未关闭 | OPEN_G2 |
| P2-1 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| P2-2 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| P2-3 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| P2-4 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |
| P2-5 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | FIXED_PENDING_REVIEW |
| P2-6 | Resolver/IP | §5 | P2-5 已修 | 0504b4a | TestClassifyErrDNSBeforeTimeout | 见具名测试；缺口见 REVIEW-G1-C | 未关闭 | OPEN_G2 |