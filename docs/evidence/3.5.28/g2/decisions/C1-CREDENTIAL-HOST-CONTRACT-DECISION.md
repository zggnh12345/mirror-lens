# C1 CredentialHostKey 冻结契约冲突裁决材料

- 日期：2026-12-07（CST）
- 仓库：`zggnh12345/mirror-lens`
- 分支：`feat/3.5.28-g2`
- 代码快照：`2b3c70ea39e8bec1e1a3d864d0ce1cbd927c4da1`
- 状态：`RULED`（2026-12-07 裁定方案 A；两名顾问一致推荐 A；C1 恢复实施）

## 1. 冲突事实

冻结任务书 `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1491` 要求：

- `CredentialHostKey(host string) (string, error)` 是唯一凭据比较键；
- 空串、端口、IP、非法 IDNA/标签或 `registryhost.Normalize()` 失败必须返回错误；
- 复用 `registryhost.Normalize()` 的同一别名表；
- `CredentialView()` 传实际 `policy.CredentialTargetHost`。

以下为裁决前冲突事实（`2b3c70e` 时点）；其中 IP[:port] 例外已由 §5 方案 A 删除，不再是当前实现：

- 已改为 `(string, error)`，已复用 `registryhost.Normalize` 的 Docker Hub 别名表；
- 域名端口、unicode、路径、空值报错；
- 当时唯独 IP[:port] 字面量保留为精确键，理由是本地/内网 Registry 与 12 个 `TestPrivateAuth*` 夹具使用 `httptest` 的 `127.0.0.1:<port>`；严格拒绝会使这些路径全部 fail-closed。该例外已被所有者否决并删除。

第二轮独立复核 `REVIEW-C1-SECURITY-R2.md:64-75` 将此项列为 `R2-P2-01`，判定正面违反冻结契约，要求在“严格实现”与“所有者在 R0.28 上出具新裁决”之间二选一，不得静默保留。

## 2. 所有者约束

- `D4` 回执：`若实施中发现与冻结契约冲突、需要新增依赖或数据库迁移，立即停止对应批次并提交新的裁决材料。`
- 无人值守授权：`已经批准的设计和实现范围可以自动执行；尚未批准的冲突必须自动收集证据、自动形成裁决材料，然后停在正确位置。`
- 不得因代码已提交或门禁通过直接关闭 Finding；裁决时点 `R-07/R-13` 仍 `FIXED_PENDING_REVIEW`，后续已由定向关闭复核转 `CLOSED`。

## 3. 候选路径

### A. 严格实现 R0.28

- `CredentialHostKey` 拒绝所有端口/IP；
- 身份 Host 校验拆成独立函数，不复用凭据键；
- 私有认证夹具改用逻辑域名 + 测试专用回环拨号缝（或等价隔离），使逻辑 Host 不含 IP/端口；
- 影响：需要改测试夹具/适配器测试缝；生产本地 IP Registry 的凭据路径将按冻结契约 fail-closed。

### B. 所有者修订 R0.28

- 保留 IP[:port] 精确键作为“本地/内网 Registry 唯一例外”；域名端口仍拒绝；
- 补充安全论证：键为精确 Host[:port]，不做别名合并；凭据仍只发往实际 target；
- 影响：需要新的所有者裁决；不得由实施者自行修改冻结契约。

### C. C1 部分 NOT_RUN，延到 C3

- C1 只保留别名/错误签名，不裁决 IP/端口；证据明确登记 S-39 `NOT_RUN`；
- `R-07/R-13` 不关闭，C2 不启动；
- 影响：C1 无法独立验收，后续批次继续被阻断。

## 4. 顾问意见

- 安全/契约顾问：`/opt/data/cache/scratch/c1-contract-review/security/ADVICE-C1-CONTRACT-SEC.md`，SHA-256 `6947ee3967290a0dc61c1eb313b8e2335418cf8b4a11257011d08f28b3ebab7f`。结论：推荐 A；IP[:port] 凭据在生产不可达（`registryhost.checkHost`、`secret` allowlist、`creds.go` 均拒绝 IP/端口），该例外实际只服务测试夹具；B 会把测试便利固化为生产凭据键，C 不构成裁决。
- 工程可行性顾问：`/opt/data/cache/scratch/c1-contract-review/engineering/ADVICE-C1-CONTRACT-ENG.md`，SHA-256 `5e98e5457b141c06fe87012b812e35e6ac50d834a181730d4070e6e1b7155ebf`。结论：推荐 A；实测严格键导致 12 个私有认证测试失败，加“逻辑域名 + 测试专用回环 transport 重写”后 19 个夹具调用全过；最小 diff 3 文件 +44/-19，生产仅删 `identity.go` 14 行；另需把公共夹具 `CacheOrigin` 改为 `public.test` 避免与 `registry.test` 碰撞。

## 5. 裁决与执行

- 裁决：采用 A。`CredentialHostKey` 严格拒绝端口/IP；不回退到原始 Host 比较；不放宽 `gateway.go`/`safehttp` 生产语义；测试夹具通过测试专用 `loopbackRoute` 把逻辑域名 `registry.test` 路由到 `httptest` 回环地址。
- 理由：A 同时满足 R0.28 `:1491`、用户 D2 ASCII-only/fail-closed 与 D3 安全边界，且不新增依赖、不改 Schema、不需要 R0.29；B 需要新的所有者裁决且无生产收益；C 会让 C1 无法独立验收并继续阻塞 C2/C3。
- 执行状态：代码已按 A 实施；后续 r5 门禁、第五轮复核与 `CLOSURE-R-07`/`CLOSURE-R-13` 均 PASS，两项已转 `CLOSED`；C2 启动。
