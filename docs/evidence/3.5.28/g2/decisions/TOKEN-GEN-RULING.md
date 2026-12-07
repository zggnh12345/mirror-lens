# TOKEN-GEN 决策裁定（3.5.28 G2 阶段3）

- 基线：`beffcc24f34f0f4bbe508ef7505d9ffbac15d653`
- 双顾问：`deleg_d6fcb0b6`，报告 `TOKEN-GEN-A.md` / `TOKEN-GEN-B.md`，SHA-256 `8781eb48…` / `ad5d587e…`
- 两份独立意见一致：`tokenKey` 缺 Guard/Transport 代际，违反 FIP-011；当前无热切换入口，属 latent P2，不是现实可利用缺陷。

## 裁定

1. 实施 M1：`tokenKey` 增加 `GuardGen` / `TransportGen`；`registryAuthTransport` 持有两个代际；`gateway.New` 用包级 `atomic.Uint64` 单调分配装配代际；`tokenCacheKeyWithGen` 生产路径带代际，旧 `tokenCacheKey` 保留零代兼容测试。
2. 不实施 A2 `authSnapshot` 改 `ResolveTarget`：两位顾问均确认当前 `SourceID>0` 路径不可达，属未来放宽门禁后的风险；本批不扩大。
3. 不实施完整 §5.9 配置代际切换、旧连接池关闭、`negCache` 代际；保留为 residual。
4. 状态仍 `FIXED_PENDING_REVIEW`，不写 `CLOSED`。

## 具名测试

- `TestTOKEN_GEN_KeyIncludesGuardTransportGen`
- 回归 `TestTokenCache*`、`TestBearerTransportTokenCache*`、`TestR02_NoReauthSkipsTokenFetch`

## 风险

- 当前每 Gateway 私有 cache，无热切换，行为变化为零；代际只在未来换绑入口落地时生效。
- 代际只能真实换绑时递增；按请求递增会打爆 Token 端点。
