# G1 设计冻结记录（3.5.30 主流尽力而为断点续传 + 跨源恢复接力 + 异步进度 + 发布同步精简）

- 日期：2026-12-13
- 任务书：`taskbook-r7-release-scope.md`（本次发布范围唯一生效文本；R5/R6 未显式修订条款继续有效）
  - SHA-256：`6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`
- 性能契约：`docs/g6-performance-contract.md`
  - SHA-256：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 候选身份：
  - `candidate_code_digest = 74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`（931 文件、0 删除）
  - `g4/candidate-manifest.txt` 自身 SHA-256 = 该 digest；`candidate-digest.txt` / `candidate-identity.json` 一致
  - A/B 两次生成逐字节一致
- 性能证据身份（Go 行为代码）：
  - `code_digest.cand = 4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`
  - 正式 G6 `async-final`：`campaign_sha256 = ac3b204863b60bc48e4c88d4aabe1a3e35fe40bdff5a6dd1f45605f444ad113c`，两轮各 240 样本/侧，0 failures / 0 warnings；独立复算一致，`stat_delta_count=0`
- 门禁：G0 PASS；G3 READY（sync1 复核 `deleg_6bf5fcca`；async 复核 `deleg_a4e77b49`，最终 blockers 空）；G4 PASS（final4：gofmt 空、build/vet/test/race/named 全绿；首轮 RC=127 为工具链路径缺失的环境失败，非测试失败；该轮在测试启动前退出，输出未归档，说明见 `../g4/g4-env-failure-note.md`，补齐后完整重跑通过）；G5 CONTROLLED_PASS；G6 PASS；G8 PASS
- 独立复核：
  - 上一份 G1 文本复核 `deleg_6bf5fcca` task-1：NOT_READY，原因是证据文档仍绑定旧 `e1cd9ad1…`/旧 G4 manifest，非任务书语义问题
  - 最终 G1 文本复核 `sa-0-4721bcd5`（deleg_977c2189）：**READY，blockers 空**
  - R7 campaign 命名修订窄复核 `sa-0-10b3b117`（deleg_123f1728）：两处修订准确、SHA 引用一致；当时唯一 blocker 为尚未重建的 SHA256SUMS，重建后已消除
  - 非阻断处置：`g0` 旧 digest 标为 `legacy-candidate-digest.txt` 并单独记录基线 digest；契约 :22/:53 旧措辞由 `contract-addendum-sync1.md` 说明，契约 SHA 不变
  - 复核方式：代理只读审计（非人工签名）

## 冻结范围

本记录冻结修订后的 R7 文本、最终候选身份 `74cbaf…`、最终 harness 摘要 `4d288a…` 与本证据包。
设计与实现门禁到此收口；**不包含**生产部署、发布授权或产品书面接受。

## 文本变更（相对上一版）

Publish 成功路径由“data `fdatasync` + chmod 后完整 `fsync`”改为“chmod 后一次完整 `fsync`（同时覆盖数据与元数据）”；rename、源/目标目录 sync 保留，两个目录改为并行 sync。冷恢复后续进度槽改为后台单写者异步写入，首次建槽仍在 64MiB 执行一次 `meta fsync + 目录 sync`；`Publish`/`Drop`/`Release`/`Checkpoint` 前排空后台写入。完整 fsync 覆盖数据与 chmod 元数据，未删除数据/发布持久化屏障；成功清理 meta 不额外做目录 sync，由 Load 对缺 part fail-closed 兜底。故障注入 seam 保留。

## 出版前仍需

1. 产品方书面接受边界：下载热路径无周期性持久化屏障、崩溃最多丢 ≤1s/64MiB 进度、首次建槽一次 meta+目录 sync、无真实断电注入测试、成功后不额外执行独立 fdatasync。
2. 用户明确发布/合并/部署授权（本轮未提交、未推送、未 tag、未部署）。

## 历史

`legacy-final6-freeze-record.md` 为旧身份 `e1cd9ad1…` 的冻结记录，原样保留；`3.5.30-relay-final/` 为 `c1f19936…` 的完整旧证据包。
