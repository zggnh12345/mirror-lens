# G2 实施台账（3.5.28）

- 分支：`feat/3.5.28-g2`，起点 `7c13c3e`，授权见 `G2-AUTHORIZATION.md`。
- 口径：G0 底层 7 P0 / 49 P1 / 25 P2（跨文件未去重），本台账按 finding 关闭；仅代码改动或单测断言不足以关闭，须具名测试或运行期证据。
- 状态：`OPEN` / `FIXED_PENDING_REVIEW` / `CLOSED`（CLOSED 仅由独立复核确认）。

## P0

| ID | 缺口 | 实施决策 | 改动文件 | 关闭证据 | 状态 |
|---|---|---|---|---|---|
| EP-P0-01 | 零 Endpoint/零 enabled 未 fail closed，base_url 仍拨号 | 候选只取 enabled+可用 Endpoint，0 个即不路由；Runner 入口同闸；不回退 base_url | `internal/store/sources.go`、`internal/store/endpoints.go`、`internal/runner/p0_1_pipeline.go`、`internal/store/ep_p0_01_test.go`、`internal/store/endpoints_test.go` | `TestEP_P0_01_NoEndpointNotRoutable`、`TestEP_P0_01_AllDisabledNotRoutable`、`TestEP_P0_01_DisabledPreferredIgnored`、`TestCandidateBaseURLComesFromEnabledEndpointOnly` | FIXED_PENDING_REVIEW |
| EP-P0-02 | 旧 PATCH 改址压扁多 Endpoint | PATCH 仅允许命中现有未退役 Origin；否则 400 `endpoint_change_requires_endpoints_api`，改址唯一入口留给批量接口 | `internal/api/api.go`、`internal/store/endpoints.go`、`internal/api/ep_p0_02_test.go`、`internal/api/{add_source,f5_endpoint,p1_2_uiapi,t79_t83_t88_api}_test.go` | `TestEP_P0_02_*`（4 项） | FIXED_PENDING_REVIEW |
| G0-REALM-P0-01 | 旧 Node 级 Realm 写入 fan-out | 旧 Node 级 PUT/PATCH/DELETE 一律 409 `legacy_policy_endpoint_required`；新增 Endpoint 级 `realm-policy` GET/PUT/PATCH/DELETE（BEGIN IMMEDIATE、CAS、只动目标行、不复活 disabled Host）；UI 改为先选 Endpoint | `internal/api/policy.go`、`internal/api/endpoints.go`、`internal/store/endpoint_realm.go`、`internal/store/policy.go`、`internal/api/web/settings.html`、`internal/api/policy_test.go`、`internal/store/ep_realm_p0_test.go` | `TestPolicyAPISourceLevel`、`TestREALM_P0_NoFanOutAndNoHostRevival`、`TestREALM_P0_DeleteOnlyTargetRow`、`TestREALM_P0_GenConflict`、`TestREALM_P0_RetiredEndpointRejected` | FIXED_PENDING_REVIEW |
| GW-01 | target 已知仍先 Node Resolve | 候选路径 target-first：只按实际回源 target 调 `ResolveTarget`，删除前置 Node Resolve；target 缺失/解析器无 Endpoint 能力一律 ErrPolicyMissing 失败关闭；ctx 取消/超时原样返回不计数；官方路径保持 Resolve | `internal/gateway/gateway.go`、`internal/gateway/gw01_policy_target_test.go`、`internal/gateway/registryauth_test.go`、`internal/gateway/registry_source_auth_test.go` | `TestGW01_*`（5 项） | FIXED_PENDING_REVIEW |
| GW-02 | Redirect 复核只用 Host 级 Resolve | 待裁定 | - | - | OPEN |
| R-01 | Blob 首跳预置 CDN，无逐跳分类 | 待裁定 | - | - | OPEN |
| R-02 | 无 RedirectHopState / no-reauth | 待裁定 | - | - | OPEN |

## P1（49）

按取证线分批：Endpoint 10、Realm 11、Gateway/Trust/SNI/Outbound/Cancel 16、Redirect/Token/Allowlist 6、Resolver/IP/Config 6。每批双顾问→主控裁定→实施→具名测试；明细见实施提交与 `G2-ACCEPTANCE.md`。

## P2（25）

同上，随相关 P1 同批处理；不单独降低 P0/P1 验收标准。
