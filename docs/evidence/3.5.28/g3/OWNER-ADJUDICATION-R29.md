# 所有者裁决：R29 双链权威

状态：`ADJUDICATED_A_GOVERNS`

## 1. 事实

| 链 | blob | 提交 | 提交时间 (UTC) | 头部状态 |
|---|---|---|---|---|
| A | `1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a` (350541 B) | `926f190a37e5ec360cafcc5eb11d79cda4e54e25` | 2026-12-08 05:08:57 | `OWNER_SPEC_FROZEN / … / G3_NOT_ACCEPTED / G4_NOT_ACCEPTED / RELEASE_READY=false` |
| B | `1110feef831f503a0604ef0bfc2e1846b6bdc25d` (352627 B) | `a8bd64a4fa9a49640259c5c8ac3c98aafc17b903` | 2026-12-08 08:15:57 | `G1_IN_PROGRESS / G0_COMPLETED_WITH_FINDINGS / DEC_APPROVED / NOT_FROZEN / THIS_REVISION_PRODUCTION_CHANGES=NONE` |

两提交互不为祖先（`git merge-base --is-ancestor` 双向返回 1）。机械差异：
`git diff --no-index --numstat` = `121/117`，24 hunks；归档 GNU diff 经 `git apply --numstat` 为 `120/116`。

## 2. 裁决

1. **A 是 3.5.28 的唯一发布规范**。理由：A 自述并经所有者冻结（`OWNER_SPEC_FROZEN`），
   含 G1 事后补证、顺序偏差追认、§26.5–26.6 发布门与 `RELEASE_READY=false`；B 自述
   `NOT_FROZEN / THIS_REVISION_PRODUCTION_CHANGES=NONE`，其 §26 标注为“草案”，不具备
   发布门资格。提交时间晚于 A 不构成权威，因为 B 所在链没有包含 A 的冻结裁决。
2. **B 保留为历史草案**，不作为验收依据，也不删除、不改写。
3. **只紧不松**：B 中更严的安全语义（逐跳分类、B/C 无 reauth、清认证、ASCII-only allowlist、
   完整 Origin 比较）凡与 A 的保留条款一致，按 A 执行并已由产品代码/测试覆盖；B 独有的
   结构性要求（`RedirectStage` 等载体从 v2auth 迁至 `internal/gateway/redirectstate.go`
   的 C1→C2 包位置迁移）**不采纳**：A 冻结范围未要求该包移动，本候选也不做该迁移，避免
   在发布前引入大范围重构。该差异在 G3 报告中显式登记。
4. **FakeIP 边界按 A**：排除 FakeIP Resolver/Canary/Dial 生产实现与配置开关；不因 B 的
   “FakeIP 前期准备”表述扩围。P2-4/P2-6 因此保持“范围外延期”，不得写成 CLOSED。
5. 双链差异不改变任何既有 finding 的严重度、ID 或分母。

## 3. 待 G3 核验

- 最终 SHA 的 Redirect/Realm 行为不弱于 A 的保留条款；
- 不存在仅因 B 而被放宽或收紧的隐藏分支；
- 本裁决与实际代码布局一致（无 v2auth→gateway 反向依赖）。
