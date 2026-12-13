# 3.5.30 证据包（ms-tree 主流断点续传候选）

- 日期：2026-12-12
- 基线：`1ee450b69646d431ca5576302d59941d8a7ca963`（3.5.29，`/opt/data/cache/scratch/ml3529`）
- 候选：`/opt/data/cache/scratch/ml3530-g6slots/ms-tree`（隔离副本，无 .git）
- 候选身份（§7 可重放 manifest，mode 固定 100644/100755）：
  - `candidate_code_digest = e1cd9ad12b98681cc115a7dab929077e8198331e79bba2eca8ac5519b7ebb20c`
  - 930 个受控文件、0 个删除项；两次生成逐字节一致
- 构建身份（G6 harness，只覆盖 `.go/.mod/.sum`）：`8a1fa5412aa3d7a95b944dab365b65daeba2523e44370ec4b5de733cd988a9ae`
- 历史身份（保留）：`83ec6abd…`（final3）、`2d3b79d6…` / `991cb617…` / `72569683…`（修复前与 `msv2b`）。

## 门禁状态

| 门 | 状态 | 证据 |
|---|---|---|
| G0 基线 | PASS | `g0/g0-rerun.log`：build/vet/test/race 全 RC=0 |
| G1 设计门 | **READY_TO_FREEZE（记录已出具）** | `g1/`：R7 唯一生效；第二份 9 项、第三份 3 项 blocker 已处置；`freeze-record.md` |
| G2 实现 | 完成 | `g2/`：双槽/宽窗口/主流方案演进；v2 已并入 R7 §3 |
| G3 代码复核 | **PASS（最终树）** | `g3/`：`deleg_c500fbb2` task-0，blockers 空；5 项非阻断边界已记录 |
| G4 候选门 | PASS | `g4/`：build/vet/gofmt/test/race 全仓；count20 gateway 1020 / cache 420；增量 100 RUN |
| G5 受控验收 | PASS（本树） | `g5/`：`ab-bin-final3` 真实 TCP 256MiB 中断→续传、篡改→整份重下，均 `ok=true` |
| G6 正式性能 | PASS（本树） | `g6/`：campaign `msv2e`，两轮各 240 样本/侧，0 failures，独立复算 PASS；历史 FAIL 原样保留 |
| G7 证据包 | 本目录 | `SHA256SUMS` 递归自检通过 |
| G8 回滚 | PASS（实机） | `g8/`：回滚脚本离线测试 PASS；3.5.29 同数据读回成功 |

## 未闭合项（不得当作 PASS）

1. **G1 冻结**：已完成，见 `g1/freeze-record.md`（R7 SHA、候选 digest、复核信息）。
2. **产品书面接受**：热路径无周期屏障、崩溃最多丢 ≤1s/64MiB、首次建槽一次 fsync、无真实断电注入，需产品书面接受并写入发布单（`release/README.md` §7）。
3. **G8 覆盖边界**：实机降级只覆盖单源停机场景；运行中连接、多源/凭据差异迁移未覆盖。
4. **非阻断代码边界**：在 `g3/README.md` 记录（Publish 失败丢弃完整 part、saveProgress 失败 507、零增量失败 checkpoint 为空操作等），不改变内容正确性。
