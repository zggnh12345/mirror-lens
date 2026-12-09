# 3.5.28 最终 SHA 重绑登记（§26.7）

- 最终代码 SHA：`c4955334cac0bfce49cd7df3326007815028a7d1`
- 文档 HEAD：`c4955334cac0bfce49cd7df3326007815028a7d1`（同 HEAD，非 docs 差异 0，工作树干净）
- 二进制：`/opt/data/cache/scratch/ml3528-g5fix-20261209/bin/mirror-lens-v5`
  SHA-256 `f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc`

## 终态裁定

- 独立终审：`docs/evidence/3.5.28/independent-reviews/FINAL-G3G4-REVIEW.md`
  **ACCEPTED** —— UI 增量复核通过、全范围 G3（36 包 test+race 全 rc=0）通过、
  带 G0 基线 `a5be2d4` 对照的正式 G4 = `G4_PASS`；同意按 §26.7 重绑到
  `c495533`，进入发布授权阶段；**不授权 push/tag/release/deploy**。
- `G1_POSTREVIEW`：G1 事后补证终审判定设计 P0/P1 已清零、§26.3 七字段表齐备；
  其阻断项 `DRIFT-01`（4 项非 docs 并发变更）已冻结提交，`G3-SCOPE-01`/`BIND-01`/
  `G4-SCOPE-01` 已由本终审的全范围 G3 与正式 G4 解除，P2 勘误见
  `docs/evidence/3.5.28/g2/g1-postreview/ERRATA-3afcb2f.md`。
  治理登记：**G1_POSTREVIEW = ACCEPTED**（依据：G1 终审 + ERRATA 处置 + FINAL-G3G4-REVIEW）。
- 81 项终态：**78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE**（`R-10`、`P2-4`、`P2-6`，均 P2），
  P0/P1 全部 CLOSED。
- G5 真实环境：A（SQLite 并发/回滚/完整性）PASS、B（生命周期）PASS、
  C（真实 Registry 端到端）**BLOCKED_BY_ENVIRONMENT**（fake-IP DNS 落入 198.18.0.0/15
  被保留网段守卫拒绝、镜像站 Host 白名单与认证策略限制），不冒充 PASS；
  UI 报告首轮换址/触控 FAIL 已修复并由终审复验，证据见 `real-environment/ui/`。

## 发布状态

`RELEASE_READY=true`（技术门禁已独立验收）；发布执行（push/tag/release/deploy、
生产资源）仍按边界由所有者另行授权，本文件不执行任何上述动作。
