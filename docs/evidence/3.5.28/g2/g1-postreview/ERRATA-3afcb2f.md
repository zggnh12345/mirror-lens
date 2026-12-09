# G1 事后补证独立终审意见的处置登记（3afcb2f / c5bc460）

依据：`/opt/data/cache/scratch/ml3528-g1-postreview-20261209/REVIEW-G1-POSTREVIEW-FINAL.md`
（SHA-256 `a26b574bbbceb7a4a6245fc9a9495d01d0c80adb8ecc857b285ea185fbbdcb2c`，结论 `CHANGES_REQUIRED`）。
本件只登记处置事实，不改写原报告的三态判定；原审查者未参与以下实施。

## 终结的阻断项

- `DRIFT-01`（P1）：复核期间 4 项非 docs 未提交变更（`f5_endpoint_test.go`、
  `web/index.html`、`web/app.css`、新增 `endpoint_ui_edit_batch_test.go`）
  已提交为 `3afcb2ff3d60923297bfaa4103b4adad0ee48926`；后续 `c5bc4601228c08dc7150c4a9b9f8b324cbcfe774`
  为 docs-only（`git diff --name-only 3afcb2f..HEAD -- . ':(exclude)docs'` 为 0 行），
  工作树干净，最终代码 SHA 冻结为 `3afcb2f`。
- `TEST-01`（P2）：`docs/evidence/3.5.28/g2/G2-LEDGER.md` 的 G0-REALM-P0-01
  判别性证据改为 `TestREALM_P1_02_NoFanoutToRetired`，并注明
  `TestREALM_P0_RetiredEndpointRejected` 到达守卫前已被其它校验拒绝，不作判别依据。
- `DOC-01`（P2）：`docs/evidence/3.5.28/endpoint/README.md` 悬空相对路径
  `../g2/realm-crud-audit.md` 改为 `../realm-crud-audit.md`。
- `DOC-02`（P2）：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md` 头部旧计数
  `CLOSED=71` 明确标为历史快照，终态指向 `g3/81-FINAL-LEDGER.csv`
  （78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE）。

## 仍需独立补证（已派发，不得预写通过）

- `G3-SCOPE-01` / `BIND-01` / `G4-SCOPE-01`：独立全范围 G3（36 包 test+race）
  与带 G0 基线 `a5be2d4` 对照的正式 G4 已派发给未参与实施的 Reviewer，
  在 `3afcb2f` 冻结快照上执行；结果未回前不得写 `G1_POSTREVIEW_ACCEPTED`
  或 `RELEASE_READY=true`。
- `ENV-01`（P2，unverified）：`TMPDIR=/opt/data` 下 `TestMigrateModePreserved`
  的 700/640 权限差异属环境面，所有正式门禁统一 `TMPDIR=/tmp`；不据此判产品缺陷，
  也不把 `/opt/data` 口径写成 PASS。
- G5 C 类真实 Registry 仍为 `BLOCKED_BY_ENVIRONMENT`（DNS 落入 198.18.0.0/15、
  镜像站 Host 白名单与认证策略限制），不得以 mock 冒充 PASS。

## G1 设计集合状态

原报告第 6 节已核：17 条意见 confirmed 4（均 P2）/ superseded 12 / unverified 1；
G1 设计 P0/P1 内容层面清零，A P0-1 已按 §26.3 七字段逐提交补证。
治理终态以独立全范围 G3、正式 G4 与身份登记完成后的裁定为准。
