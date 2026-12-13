# 3.5.30 证据包（最终性能候选 async-final）

- 日期：2026-12-13
- 基线：`1ee450b69646d431ca5576302d59941d8a7ca963`（3.5.29，`/opt/data/cache/scratch/ml3529`）
- 候选：`/opt/data/cache/scratch/ml3530-g6slots/ms-tree`（隔离副本，无 `.git`）
- §7 候选身份：`candidate_code_digest = 74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`（931 文件、0 删除）
  - A/B 两次 manifest 逐字节一致；`docs/evidence/**` 不入摘要
  - 相对 async-final3 仅新增测试文件 mode 100755→100644；Go 内容未变，G6 结果沿用；G5/G8 已用与 G6 相同的最终二进制重跑，因此证据文档修订不改变身份
- 构建身份（G6 harness，仅 `.go/.mod/.sum`）：`4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`
- 任务书 SHA：`6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`
- 契约 SHA：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 历史身份原样保留：`c1f19936…`（relay 候选，独立目录 `3.5.30-relay-final`）、`e1cd9ad1…`（旧 final6）、`83ec6abd…`、`2d3b79d6…`

## 门禁状态

| 门 | 状态 | 证据 |
|---|---|---|
| G0 基线 | PASS | `g0/g0-rerun.log`：build/vet/test/race 全 RC=0 |
| G1 设计门 | READY（`sa-0-4721bcd5`，blockers 空） | `g1/`：任务书 SHA `65697648…`，R5/R6 未修订条款继续有效 |
| G2 实现 | 完成 | `g2/`：双槽/主流方案演进；v2 已并入 R7 §3 |
| G3 代码复核 | READY | `g3/`：sync1 复核 `deleg_6bf5fcca`、async 复核 `deleg_a4e77b49`，最终 `blockers=[]` |
| G4 候选门 | PASS | `g4/`：gofmt 空输出、build/vet/test/race/named 全绿；final4 首轮工具链路径失败已记录，补齐后完整重跑 RC=0 |
| G5 受控验收 | CONTROLLED_PASS | `g5/`：256MiB 中断续传节省 96,960,512 B；篡改整份重下，均 `ok=true` |
| G6 正式性能 | PASS | `g6/`：campaign `async-final`，两轮各 240 样本/侧，0 failures / 0 warnings；独立复算一致，`stat_delta_count=0` |
| G7 证据包 | 本目录 | `SHA256SUMS` 递归自检通过 |
| G8 回滚 | PASS | `g8/`：3.5.29 同数据读回成功，恢复命名空间 258 项逐项一致 |

## 性能口径（相对 3.5.29，正式 G6 `async-final`）

- 18 个真实吞吐格（不含 31B 小对象）：两轮比平均 `1.0082×`、中位 `0.9978×`、最低 `0.8463×`、最高 `1.1944×`，9/18 格 ≥1.00×。
- 256MiB：c1 `0.984 / 0.924`、c3 `0.969 / 0.948`、c8 `1.031 / 0.971`；64MiB/c8 `1.021 / 1.012`。256MiB/c1、c3 仍低于 3.5.29，按 A 方案接受，不再宣称逐格持平。
- 8MiB/c8 第二轮 `0.846` 是单轮小对象尾延迟离群；同单元第一轮 `0.982`，正式门槛仍通过，未挑轮次。
- 正式门槛是每格 `≥0.60×`；全部通过，两轮 `0 failures / 0 warnings`。数值门槛未移动。
- 31B 吞吐基数过小（约 0.01–0.03 MiB/s），只看延迟：p50 比 `1.29 / 1.19`，均通过 C1 小对象门槛。

## 未闭合项（不得当作 PASS）

1. **产品书面接受**：热路径无周期持久化屏障、崩溃最多丢 ≤1s/64MiB、首次建槽一次 meta+目录 sync、无真实断电注入，需写入发布单（`release/README.md` §7）。
2. **发布授权**：本轮未提交、未推送、未 tag、未部署；生产容器仍为 3.5.29。
3. **性能离散（A 方案已接受）**：256MiB/c1、c3 仍慢于 3.5.29；用户已选择 A：保留首个恢复槽持久化与完整 fsync，接受这些格约 `0.92–0.98×`，不以逐格 ≥1.00 作为发布条件。正式门槛仍为 `≥0.60×`，未移动。
4. **G8 覆盖边界**：实机降级只覆盖单源停机场景；运行中连接、多源/凭据差异迁移未覆盖。
5. **staging 与生产差异**：staging 用新空数据目录与真实上游，未接生产 3.6G 数据/并发。
6. **非阻断代码边界**：`Publish` 的 meta-sync 故障注入缺少独立用例（G3 观察项）；`LIST_RC` 不参与最终判定等，见 `g3/README.md`。

本包为本地候选证据，不等于发布/部署授权。
