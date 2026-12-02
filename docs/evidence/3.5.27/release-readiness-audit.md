# 3.5.27 发布就绪复核（当前终审，2026-12-02）

- 复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.27-impl`
- 代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 当前代码 HEAD：`af2ae527460a45306696486659c07fb5ee2c486e`（G7 文档提交在其后）
- 权威依据：`docs/3.5.27-unattended-delivery.md` §12–§19
- 历史演进与已修复 P0：`release-readiness-audit-history.md`（不作为当前判定）

## 结论

**RELEASE_READY=true（仅表示可发布，不等于已部署）。** G0–G7 证据闭环；无 P0/P1。生产部署、Tag/Release、main 合并仍需单独授权。

## G8 门禁

| 门禁 | 判定 | 证据 |
| --- | --- | --- |
| G0 基线/Schema/Runner/Gateway | PASS | `baseline.md`、G0 三线报告 |
| G1 设计冻结 | PASS | `docs/3.5.27-design-freeze.md`，FREEZE_SHA `e72643a6…` |
| G2 实施 | PASS | 分支提交；未合 main |
| G3 独立复核 | PASS | `docs/3.5.27-independent-review.md`（VERDICT=PASS，P0/P1=0） |
| G4 build/vet/test/race | PASS | `g4/g4-final-af2ae52.log`、`g4/g4-race-af2ae52.log` |
| G5 真实环境 | PASS | `g5/isolated-matrix.md`、`g5/real-external.md` |
| G6 性能 | PASS | `docs/3.5.27-performance-report.md` §5 |
| G7 文档/证据 | PASS | 本目录 |
| Schema | PASS | `transaction-boundary-audit.md`；T115/T119/T120 |
| Identity（Node/Endpoint） | PASS | `source-id-usage-inventory.md`；T03–T05/T77 |
| Consensus（Node 单票） | PASS | `round-coordination-audit.md`；T95/T98/T104 |
| Concurrency（锁序/代次） | PASS | `round-coordination-audit.md`；T41–T47/T110 |
| Security（Realm/token/redirect） | PASS | T65–T69；`00358a2` |
| Cache | PASS（含 COVERED 限制） | G6 报告 §5；T70/T71 列 COVERED |
| Git（工作树/分支） | PASS | 分支隔离；G7 提交后 clean |

## 当前限制（不阻断发布，已如实标注）

- T118 真实 `tx.Commit()` 错误分支未注入；预提交失败已覆盖。台账维持 COVERED。
- T27 多 Endpoint“新 Endpoint 健康为空”未单独构造；单 Endpoint 行为等价已验。
- T70/T71 缓存 key 的 Endpoint 维度无专项测试；故障隔离/digest 测试通过。
- G5 故障通过停 TCP 代理注入，不是 Docker Hub 真实宕机；DNS/TLS/Bearer/manifest/blob 来自公网。
- 未执行生产部署、生产 DB 迁移、Tag/Release、main 合并。

## 判定规则

G7 文档提交、race 归档、`git status` 干净三项完成后本结论有效；任一项失败则回到 `RELEASE_READY=false`，不得以历史 `00358a2` 日志替代当前 HEAD。
