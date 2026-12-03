# 执行状态（3.5.27，2026-12-02 重新审核）

- 证据编号：G7-EXECUTION-STATE-20261202
- 基线：`7a3985ca…`；测试代码 HEAD `6e17c82`；最终发布提交 `0f5aad11…`（tag `v3.5.27` / 生产镜像同一提交；`origin/main` 在此之上仅追加发布后文档修正，不改变发布制品）；工作树干净
- 生成时间：2026-12-03（发布后更新）
- 权威任务书：`9f54e9a1` / blob `a13ff547`；旧 `af2ae52` 终审为历史时点，不继承为当前结论
- 执行命令/原始输出/退出码：见各门禁证据引用
- 复核人：主控（执行方自核）+ 二次独立复核员（G3）

| 门禁 | 状态 | 证据 |
| --- | --- | --- |
| G0 基线/Schema/Runner/Gateway 取证 | PASS | `G0-*` 报告、`baseline.md` |
| G1 设计冻结 | PASS | `docs/3.5.27-design-freeze.md` |
| G2 实施 | PASS：实现完成并已提交 | `git status --porcelain` 空 |
| G3 独立复核 | PASS（1 项非阻塞已修复） | `docs/3.5.27-independent-review.md` 二次独立复核节 |
| G4 构建/测试/Race/Vet | PASS | `g4/` 全量日志、退出码、`g4/gap-metadata.md` |
| G5 真实环境 | PASS_WITH_BOUNDARY：16.1 PASS；16.2 在最终发布镜像 `0f5aad1` 上用自有 GHCR，含缓存 hit/miss | `g5/isolated-matrix.md`、`g5/final-ghcr.md`、`g5/final-ghcr-0f5aad1.log` |
| G6 性能 | PASS：最终代码内容重跑，4 副本 -1.7% | `docs/3.5.27-performance-report.md` §7 |
| G7 文档/证据 | PASS | `release-readiness-audit.md`、`T01-T120-ledger.md` 已同步 |
| G8 最终门禁 | **PASS，RELEASE_READY=true（已发布并部署，2026-12-03）** | `docs/3.5.27-acceptance.md`、Release asset `production-cutover-3.5.27.md` |

## 说明

- T01–T120 当前：PASS 120 / COVERED 0 / N/A 0 / UNVERIFIED 0。
- 原 27 项 COVERED 已由具名测试或浏览器实机证据收敛；当前 120 PASS / 0 COVERED。
- 发布与部署已完成：tag `v3.5.27` / GHCR 发布镜像为 `0f5aad11…`；生产镜像与生产 DB schema `3.5.27` 已上线；`main` 在发布提交后仅追加文档修正，不改变发布制品。切换、备份与回退记录见 Release asset `production-cutover-3.5.27.md`。以下 G0–G8 为该最终提交上的门禁记录。
