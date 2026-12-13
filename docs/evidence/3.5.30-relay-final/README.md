# 3.5.30 证据包（最终 relay 候选）

- 日期：2026-12-13
- 基线：`1ee450b69646d431ca5576302d59941d8a7ca963`（3.5.29，`/opt/data/cache/scratch/ml3529`）
- 候选：`/opt/data/cache/scratch/ml3530-g6slots/ms-tree`（隔离副本，无 `.git`）
- §7 候选身份：`candidate_code_digest = c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`
  - 930 个受控文件、0 删除项；A/B 两次 manifest 逐字节一致
  - 相对旧冻结 `e1cd9ad1…` 恰好三文件变化：`blob_recovery.go`、`blob_recovery_performance_test.go`、`scripts/g4_named_tests.sh`
- 构建身份（G6 harness，只覆盖 `.go/.mod/.sum`）：`30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`
- 任务书 SHA：`6ba1c26584a0d9bffee74c985426ee9fcca765bc095e7561fcb0fe7a9a2e367a`
- 历史身份（原样保留）：`e1cd9ad1…`（旧冻结/旧 `msv2e`）、`83ec6abd…`、`2d3b79d6…` 等

## 门禁状态

| 门 | 状态 | 证据 |
|---|---|---|
| G0 基线 | PASS | `g0/g0-rerun.log`：build/vet/test/race 全 RC=0 |
| G1 设计门 | **READY** | `g1/`：任务书修订后 `deleg_0491f843` blockers 空；`freeze-record.md` 已出具 |
| G2 实现 | 完成 | `g2/`：双槽/主流方案演进；v2 已并入 R7 §3 |
| G3 代码复核 | **READY** | `g3/`：`deleg_bc39e73c` blockers 空，覆盖 relay 接力修复 |
| G4 候选门 | PASS | `g4/`：gofmt 空输出、build/vet/test/race/named 全绿；race 首轮并发干扰失败原件保留，空闲重跑 RC=0 |
| G5 受控验收 | CONTROLLED_PASS | `g5/`：最终二进制 256MiB 中断续传节省 96,927,744 B、篡改整份重下，均 `ok=true` |
| G6 正式性能 | PASS | `g6/`：campaign `relay-final`，两轮各 240 样本/侧，0 failures；独立复算一致，`stat_delta_count=0` |
| G7 证据包 | 本目录 | `SHA256SUMS` 递归自检通过 |
| G8 回滚 | PASS | `g8/`：3.5.29 同数据读回成功，恢复命名空间 258 项逐项一致 |

## 未闭合项（不得当作 PASS）

1. **产品书面接受**：热路径无周期屏障、崩溃最多丢 ≤1s/64MiB、首次建槽一次 meta+目录 sync、无真实断电注入，需写入发布单（`release/README.md` §7）。
2. **发布授权**：本轮未提交、未推送、未 tag、未部署；生产容器仍为 3.5.29。
3. **G8 覆盖边界**：实机降级只覆盖单源停机场景；运行中连接、多源/凭据差异迁移未覆盖。
4. **非阻断代码边界**：见 `g3/README.md`（Publish 失败丢弃完整 part、saveProgress 失败 507、lastErr 可能被候选策略错误覆盖等），不改变内容正确性。
5. **staging 与生产差异**：staging 用新空数据目录与真实上游，未接生产 3.6G 数据/并发；硬杀恢复 D9/D11 证明严格 206 正向节省，D3/D7/D10 作为早期或受干扰测量保留。

本包为本地候选证据，不等于发布/部署授权。
