# C1 CredentialHostKey 冻结契约冲突裁决材料

- 日期：2026-12-07（CST）
- 仓库：`zggnh12345/mirror-lens`
- 分支：`feat/3.5.28-g2`
- 代码快照：`2b3c70ea39e8bec1e1a3d864d0ce1cbd927c4da1`
- 状态：`WAITING_ADVISOR_INPUT`（两名独立顾问评审中；未关闭任何 Finding，未启动 C2/C3）

## 1. 冲突事实

冻结任务书 `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1491` 要求：

- `CredentialHostKey(host string) (string, error)` 是唯一凭据比较键；
- 空串、端口、IP、非法 IDNA/标签或 `registryhost.Normalize()` 失败必须返回错误；
- 复用 `registryhost.Normalize()` 的同一别名表；
- `CredentialView()` 传实际 `policy.CredentialTargetHost`。

当前 `internal/v2auth/identity.go` 的实现：

- 已改为 `(string, error)`，已复用 `registryhost.Normalize` 的 Docker Hub 别名表；
- 域名端口、unicode、路径、空值报错；
- 唯独 IP[:port] 字面量保留为精确键，理由是本地/内网 Registry 与 12 个 `TestPrivateAuth*` 夹具使用 `httptest` 的 `127.0.0.1:<port>`；严格拒绝会使这些路径全部 fail-closed。

第二轮独立复核 `REVIEW-C1-SECURITY-R2.md:64-75` 将此项列为 `R2-P2-01`，判定正面违反冻结契约，要求在“严格实现”与“所有者在 R0.28 上出具新裁决”之间二选一，不得静默保留。

## 2. 所有者约束

- `D4` 回执：`若实施中发现与冻结契约冲突、需要新增依赖或数据库迁移，立即停止对应批次并提交新的裁决材料。`
- 无人值守授权：`已经批准的设计和实现范围可以自动执行；尚未批准的冲突必须自动收集证据、自动形成裁决材料，然后停在正确位置。`
- 不得因代码已提交或门禁通过直接关闭 Finding；`R-07/R-13` 当前仍 `FIXED_PENDING_REVIEW`。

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

- 安全/契约顾问：待归档
- 工程可行性顾问：待归档

## 5. 裁决

待两名顾问报告归档后填写；在此之前 C1 保持阻断，不推进 C2/C3。
