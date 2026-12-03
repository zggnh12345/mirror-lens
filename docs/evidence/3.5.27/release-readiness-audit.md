# 3.5.27 发布就绪复核（重新审核，2026-12-02）

- 复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.27-impl`
- 代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 当前代码 HEAD：`6e17c827ab2072069bfa5002a2d73c54e4ebf227`
- 权威依据：`/opt/data/cache/scratch/taskbook-9f54.md`（commit `9f54e9a1`，blob `a13ff547`，R2.3-20），§14–§19、§23
- 历史版本：旧 `af2ae52` 终审为历史时点，不继承为当前结论

## 结论

**RELEASE_READY=false。** 核心功能已实现并接线，G3 二次独立复核 PASS，G4 全量命令退出 0，T01–T120 为 120 PASS / 0 COVERED。按任务书 §19，唯一阻断是 Git 工作树尚未形成明确提交（31 M + 76 ??）。G5 16.2 已在最终 `6e17c82` 上用所有者自有 GHCR 完成，G6 已在最终 `6e17c82` 重跑且 4 副本 -1.7%，两项均不再是阻断。

## G8 门禁

| 门禁 | 判定 | 证据 |
| --- | --- | --- |
| G0 基线/Schema/Runner/Gateway | PASS | `baseline.md`、G0 三线报告 |
| G1 设计冻结 | PASS | `docs/3.5.27-design-freeze.md`，FREEZE_SHA `e72643a6…` |
| G2 实施 | 部分：实现完成但未提交 | `git status`：31 M + 76 ??；HEAD `6e17c82` |
| G3 独立复核 | PASS | `docs/3.5.27-independent-review.md` 二次独立复核节：26 PASS / 0 FAIL；1 项非阻塞已修复 |
| G4 build/vet/test/race | PASS | `g4/` 全量日志与退出码；`g4/gap-metadata.md`；`g4-count20-gateway.exit=0`，2279.872s |
| G5 真实环境 | PASS_WITH_BOUNDARY：16.1 PASS；16.2 在最终树用自有 GHCR 完成，含缓存 hit/miss | `g5/isolated-matrix.md`、`g5/final-ghcr.md` |
| G6 性能 | PASS：最终 `6e17c82` 重跑，4 副本 -1.7% | `docs/3.5.27-performance-report.md` §7 |
| G7 文档/证据 | PASS | 本文件、`execution-state.md`、`T01-T120-ledger.md` 状态已同步 |
| Schema | PASS | `transaction-boundary-audit.md`；T115/T118/T119/T120 |
| Identity（Node/Endpoint） | PASS | `source-id-usage-inventory.md`；T03–T05/T77 |
| Consensus（Node 单票） | PASS | `round-coordination-audit.md`；T95/T98/T104 |
| Concurrency（锁序/代次） | PASS | `round-coordination-audit.md`；X05 一次性提交已补，二次独立复核已覆盖 |
| Security（Realm/token/redirect） | PASS | T65–T69；`00358a2` |
| Cache | PASS | `registry_canonical_key_test.go`、`TestCacheKeyIgnoresEndpointRewrite`、G5 digest |
| Git（工作树/分支） | **FAIL（阻断）** | 31 个已修改 + 76 个未跟踪；HEAD 未前移 |

## 当前限制

- G3 二次独立复核已给出 PASS；非阻塞项已关闭。
- Git 工作树不干净，提交关系不明确；§19 Git 项不满足。
- G7 交付集内部状态矛盾已同步。
- T01–T120：PASS 120 / COVERED 0；原 27 项 COVERED 已由具名测试或浏览器实机证据收敛。
- G5 故障通过停 TCP 代理注入，不是 Docker Hub 真实宕机；DNS/TLS/Bearer/manifest/blob 来自公网。
- G5 16.2 最终证据使用所有者自有 `ghcr.io/zggnh12345/mirror-lens`；记录 `X-Ml-Cache: MISS/HIT`。故障注入为停 TCP 代理，DNS 为 fake-ip。
- 未执行生产部署、生产 DB 迁移、Tag/Release、main 合并。

## 判定规则

恢复 `RELEASE_READY=true` 前必须全部满足：

1. 当前实现形成明确提交，工作树干净。

其余条件已满足：G3 二次独立复核 PASS；G4 全量门禁 0；G5 最终树自有 GHCR 验收；G6 最终树性能复测；交付集状态矛盾已同步；T01–T120 为 120 PASS / 0 COVERED。

任一项未满足，保持 `RELEASE_READY=false`。
