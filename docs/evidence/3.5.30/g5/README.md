# G5 受控验收（async-final 最终候选）

二进制：`ab-bin-async-g6-final3`，与正式 G6 使用同一二进制目录，code_digest 与 G6 campaign 一致；
harness `code_digest.cand = 4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`。§7 候选身份：`74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`。
- 二进制 SHA-256：见 `binary-identity.txt`（cand `5a3d4da9…`、base `1a327180…`），与 G6 campaign 的 `binary_sha256` 一致。

判定：**CONTROLLED_PASS**（受控本机单源、真实 TCP；不等于生产验收）。

## A. 中断 → 续传（256MiB，真实 TCP）

| 指标 | 值 |
|---|---|
| 第一次状态 | 200 |
| 断开点 | 100,663,296 B（96MiB） |
| 断后 .part | 100,761,600 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 返回字节 | 268,435,456 |
| SHA 一致 | true |
| 上游总量 | 272,138,240 B（**节省 96,960,512 B**） |
| 完成后 .part / meta | 0 / 0 |
| `ok` | true |

证据：`resume-result.json`、`resume-e2e.log`。

## B. 进度被篡改 → 丢弃 → 整份重下

| 指标 | 值 |
|---|---|
| 断后 .part | 100,728,832 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 第二次上游发送 | 273,626,834 B（≈ 整份，未复用坏进度） |
| SHA 一致 | true |
| 完成后 .part / meta | 0 / 0 |
| `redownloaded_full` / `ok` | true / true |

证据：`resume-corrupt-result.json`、`resume-corrupt-e2e.log`。

## 边界

- 本机结论只覆盖 256MiB 单文件、单源、停机/重连；未做多文件并发中断矩阵。
- H2 TLS/ALPN reset 由 R04 单测覆盖，本门不重复声明生产 H2 已启用。
- 第二轮不依赖客户端 `Range` 头语义：网关自行选择可验证进度点；坏前缀直接放弃。
- 成功完成路径不再额外 `checkpoint`，由 `Publish` 负责完整 fsync、rename、源/目标目录 sync（两个目录并行 sync）。成功清理 meta/part 不额外做目录 sync，崩溃残留 meta 由 Load 对缺 part fail-closed 处理。
- 生产冷恢复的后续进度槽由后台单写者异步写入；`Publish`/`Drop`/`Release` 前会排空，避免与发布/清理竞态。
- `legacy-final6-*` 为旧身份 `e1cd9ad1…` 证据，原样保留；relay 旧证据在 `../3.5.30-relay-final/g5/`。
