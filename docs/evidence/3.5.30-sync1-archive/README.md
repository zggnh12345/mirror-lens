# 3.5.30 证据包（最终性能候选 sync1）

- 日期：2026-12-13
- 基线：`1ee450b69646d431ca5576302d59941d8a7ca963`（3.5.29，`/opt/data/cache/scratch/ml3529`）
- 候选：`/opt/data/cache/scratch/ml3530-g6slots/ms-tree`（隔离副本，无 `.git`）
- §7 候选身份：`candidate_code_digest = e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`（930 文件、0 删除）
  - A/B 两次 manifest 逐字节一致；`docs/evidence/**` 不入摘要，因此证据文档修订不改变身份
- 构建身份（G6 harness，仅 `.go/.mod/.sum`）：`68d79b6f2715cb19682be950f59da66f4f9a7bdae2c0e1c6b4c8c96f97f40a07`
- 任务书 SHA：`6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`
- 契约 SHA：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 历史身份原样保留：`c1f19936…`（relay 候选，独立目录 `3.5.30-relay-final`）、`e1cd9ad1…`（旧 final6）、`83ec6abd…`、`2d3b79d6…`

## 门禁状态

| 门 | 状态 | 证据 |
|---|---|---|
| G0 基线 | PASS | `g0/g0-rerun.log`：build/vet/test/race 全 RC=0 |
| G1 设计门 | READY（`sa-0-4721bcd5`，blockers 空） | `g1/`：任务书 SHA `65697648…`，R5/R6 未修订条款继续有效 |
| G2 实现 | 完成 | `g2/`：双槽/主流方案演进；v2 已并入 R7 §3 |
| G3 代码复核 | READY | `g3/`：`deleg_6bf5fcca` task-0 复核 Publish 同步改动，`blockers=[]` |
| G4 候选门 | PASS | `g4/`：gofmt 空输出、build/vet/test/race/named 全绿，首轮 race 即 RC=0 |
| G5 受控验收 | CONTROLLED_PASS | `g5/`：256MiB 中断续传节省 96,955,597 B；篡改整份重下，均 `ok=true` |
| G6 正式性能 | PASS | `g6/`：campaign `sync1`，两轮各 240 样本/侧，0 failures / 0 warnings；独立复算一致，`stat_delta_count=0` |
| G7 证据包 | 本目录 | `SHA256SUMS` 递归自检通过 |
| G8 回滚 | PASS | `g8/`：3.5.29 同数据读回成功，恢复命名空间 258 项逐项一致 |

## 性能口径（相对 3.5.29）

- 20 个格（2 轮 × 10 单元）吞吐比：平均 `1.0074×`、中位 `0.9735×`、最低 `0.8839×`、最高 `1.2692×`。
- 8/20 格 ≥1.00×；优势集中在 64MiB/c8、8MiB/c1；256MiB 三个并发档两轮均在 `0.898–0.968×`，未达到逐格持平。
- 正式门槛是每格 `≥0.60×`；全部通过，最低格仍有 `1.47×` 余量。**本包不把平均 `1.007×` 说成每一格都持平。**

## 未闭合项（不得当作 PASS）

1. **产品书面接受**：热路径无周期持久化屏障、崩溃最多丢 ≤1s/64MiB、首次建槽一次 meta+目录 sync、无真实断电注入，需写入发布单（`release/README.md` §7）。
2. **发布授权**：本轮未提交、未推送、未 tag、未部署；生产容器仍为 3.5.29。
3. **性能离散**：256MiB 档仍慢于 3.5.29；不能把“平均持平”表述成“全档持平”。
4. **G8 覆盖边界**：实机降级只覆盖单源停机场景；运行中连接、多源/凭据差异迁移未覆盖。
5. **staging 与生产差异**：staging 用新空数据目录与真实上游，未接生产 3.6G 数据/并发。
6. **非阻断代码边界**：`Publish` 的 meta-sync 故障注入缺少独立用例（G3 观察项）；`LIST_RC` 不参与最终判定等，见 `g3/README.md`。

本包为本地候选证据，不等于发布/部署授权。
