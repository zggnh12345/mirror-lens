# U4 剩余 16 项独立复核（3.5.28 G2）

- 代码/测试 HEAD：`86312bc0587e4efb3964598c0f532a9f9860ba94`；P1-5 补证后 HEAD：`efeae4442a3f6d65434b5e42d7d1e91c85e68ae4`。
- 分支：`feat/3.5.28-g2`；未推送、未合并、未部署。
- 复核方式：三路只读独立复核并行覆盖 15 项；P1-5 首轮判 `CHANGES_REQUIRED`（缺判别测试），补 `tlsDialTarget` 与 `TestP15*` 后单路复审 `PASS`。
- 全量门禁：`go test ./... -count=1`（`TMPDIR=/tmp`）RC=0；`go test ./internal/probe -race -count=1` RC=0。

## 结论

| ID | 结论 | 判别性证据 |
| --- | --- | --- |
| EP-P1-01 | PASS | `TestU4MergeRejectsFakeIPEndpoint`：Merge 迁移前逐条 `CheckEndpointAdmission`，拒绝后保留源 0 Endpoint。 |
| EP-P1-06 | PASS | `TestU4MergeRecomputesBaseURL`：退役被合并源后，同一事务内 `recomputeBaseURLConn` 重算 base_url。 |
| G0-REALM-P1-02 | PASS | `TestU4AddSourceHostNoActiveEndpointFails`：零活动 Endpoint 返回 `ErrNoActiveEndpoint`，不提交。 |
| G0-REALM-P1-09 | PASS | `TestU4RealmReadRejectsMultiplePreferred`、`TestU4RealmListShowsEndpointAndReason`：读取/列表/运行时均显式冲突。 |
| TP-01 | PASS | `TestConfirmHostAPIRejectionIsAudited`：拒绝路径独立审计 `trust_host_reconfirm_denied` 且含绑定原因。 |
| TP-02 | PASS | `TestEndpointRouteChangeRefreshesTrustedSnapshot`、`TestSourceDisableRefreshesTrustedSnapshot`：入口 fail-closed 刷新网关信任快照。 |
| SN-02 | PASS | `TestSN06_SNITouchSchedulesImmediateProbe`、`TestSN06_SNITouchInvalidatesOldTLSFailure`：同 ID SNI 更新 `gen+1` 并失效旧结论。 |
| SN-03 | PASS | `TestU4ProbeUsesEndpointSNI`：探测 ClientHello SNI 为 Endpoint 配置值。 |
| SN-04 | PASS | `TestU4GatewayUsesEndpointSNI`：网关回源 ClientHello SNI 为 Endpoint 配置值。 |
| OB-01 | PASS | `TestU4EndpointProbeRejectsPrivateWithoutOptIn`：Endpoint 探测经 Guard，未放行时拨号前拒绝（hits=0）。 |
| G0-CANCEL-02 | PASS | `TestGW01_CanceledContextSkipsResolution`：取消原样返回，不解析、不使用旧凭据。 |
| P1-1 | PASS | `TestU4EndpointProbeRejectsPrivateWithoutOptIn`：Endpoint 探测复用 `newClient`/Guard。 |
| P1-2 | PASS | `TestAllowPrivateDoesNotAllowSpecialPurpose`、`TestFakeIPRangeBoundaries`、`TestCheckURLRejectsFakeIPLiteral`、`TestDefaultStillBlocksPrivateAndFakeIP`。 |
| P1-3 | PASS | `TestAllowPrivateStillAllowsRFC1918AndULA`、`TestCompatAllowPrivateKeepsRFC1918AndULA`：AllowPrivate 不放行 FakeIP6 `fc00::/18`。 |
| P1-4 | PASS | `TestTokenGuardNilUsesIndependentClone`：nil TokenGuard 使用独立 Clone，配置完整且状态隔离。 |
| P1-5 | PASS | `TestP15TLSInfoResolvesOnceAndDialsLiteral`、`TestP15TLSInfoResolveFailureDoesNotFallbackToDial`、`TestP15TLSDialTargetHonorsIPFamily`、`TestP15TLSDialTargetEmptyAfterFamilyFilterFails`。 |

## P1-5 补证说明

首轮复核认为生产实现已改为“只解析一次、拨字面量、族过滤为空报错”，但缺少判别测试。补充内容：

- `internal/probe/probe.go`：原 `tlsInfo` 内联解析逻辑抽为 `tlsDialTarget`；`lookupNetIP` 默认仍绑定 `net.DefaultResolver.LookupNetIP`，生产语义未变。
- `internal/probe/p1_5_test.go`：覆盖单次解析、解析失败不回退域名、v4/v6 族选择、族过滤为空报错，以及实际拨号到选中字面量。

P1-5 复审结论：`PASS`（HEAD `efeae44`）。
