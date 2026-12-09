# Mirror Lens 3.5.28 Release Notes（R0.29 交付候选）

## 版本

`3.5.28`（`internal/version/version.go` 常量与二进制 `--version` 读回一致）。
最终代码 SHA：`c4955334cac0bfce49cd7df3326007815028a7d1`。

## 本版包含

- Endpoint 维度管理：单 Node 多 Endpoint（最多 16）、新建/退役/换址（新 ID + 旧 ID 退役）/互换、Realm 按 Endpoint ID 归属、gen 代次、失败回滚、批量 `BEGIN IMMEDIATE` 单事务。
- UI：Endpoint 管理面板、桌面 1440×900 与移动 390×844、深色/浅色、44px 触控目标、换址幂等修复。
- 安全：FakeIP literal 在所有写入入口 fail-closed 拒绝；保留网段拨号守卫；CSRF/会话、Host 白名单、认证策略 fail-closed。
- 证据：G0–G8 门禁、81 项 finding 终态 78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE、G3/G4 独立终审、G5 真实环境、G6 性能、G7 身份映射、G8 清理。

## 本版不包含

**FakeIP Resolver / Canary / Dial 生产实现不在本版范围内。** 仅交付隔离验收计划与契约、测试矩阵；P2-4/P2-6 为 `DEFERRED_BY_OWNER_SCOPE`。不得以隔离模拟结果声称真机通过。

## 已知环境限制

G5 C 类公网 Registry 端到端 `BLOCKED_BY_ENVIRONMENT`：本环境 DNS 对白名单 Host 返回 fake-IP `198.18.0.0/15`，被保留网段守卫正确拒绝；非白名单镜像站无法建立认证策略。该项不是任务书 §10.5 门禁，详见 `docs/evidence/3.5.28/real-environment/G5-C-SCOPE-AND-ATTEMPTS.md`。

## 边界

本 release notes 是交付说明，不构成 push/tag/release/deploy 授权；生产资源操作需另行授权。
