# G1 设计冻结记录（3.5.30 主流尽力而为断点续传 + 跨源恢复接力 + 发布同步精简）

- 日期：2026-12-13
- 任务书：`taskbook-r7-release-scope.md`（本次发布范围唯一生效文本；R5/R6 未显式修订条款继续有效）
  - SHA-256：`6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`
- 性能契约：`docs/g6-performance-contract.md`
  - SHA-256：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 候选身份：
  - `candidate_code_digest = e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`（930 文件、0 删除）
  - `g4/candidate-manifest.txt` 自身 SHA-256 = 该 digest；`candidate-digest.txt` / `candidate-identity.json` 一致
  - A/B 两次生成逐字节一致
- 性能证据身份（Go 行为代码）：
  - `code_digest.cand = 68d79b6f2715cb19682be950f59da66f4f9a7bdae2c0e1c6b4c8c96f97f40a07`
  - 正式 G6 `sync1`：`campaign_sha256 = 472c7744aeceb1c172ddc84b0772bfed572c2aa2601d635f1fcaa80d6a708767`，两轮各 240 样本/侧，0 failures / 0 warnings；独立复算一致，`stat_delta_count=0`
- 门禁：G0 PASS；G3 READY（`deleg_6bf5fcca` task-0，blockers 空）；G4 PASS（gofmt 空、build/vet/test/named 全绿；race 空闲复跑 RC=0，首轮受并发负载超 p99，日志保留）；G5 CONTROLLED_PASS；G6 PASS；G8 PASS
- 独立复核：
  - 上一份 G1 文本复核 `deleg_6bf5fcca` task-1：NOT_READY，原因是证据文档仍绑定旧 `e1cd9ad1…`/旧 G4 manifest，非任务书语义问题
  - 最终 G1 文本复核 `sa-0-4721bcd5`（deleg_977c2189）：**READY，blockers 空**
  - R7 campaign 命名修订窄复核 `sa-0-10b3b117`（deleg_123f1728）：两处修订准确、SHA 引用一致；当时唯一 blocker 为尚未重建的 SHA256SUMS，重建后已消除
  - 非阻断处置：`g0` 旧 digest 标为 `legacy-candidate-digest.txt` 并单独记录基线 digest；契约 :22/:53 旧措辞由 `contract-addendum-sync1.md` 说明，契约 SHA 不变
  - 复核方式：代理只读审计（非人工签名）

## 冻结范围

本记录冻结修订后的 R7 文本、最终候选身份 `e67166f7…`、最终 harness 摘要 `68d79b6f…` 与本证据包。
设计与实现门禁到此收口；**不包含**生产部署、发布授权或产品书面接受。

## 文本变更（相对上一版）

Publish 成功路径由“data `fdatasync` + chmod 后完整 `fsync`”改为“chmod 后一次完整 `fsync`（同时覆盖数据与元数据）”，rename、源/目标目录 sync 不变。完整 fsync 覆盖数据与 chmod 元数据，未删除持久化屏障；故障注入 seam 保留。

## 出版前仍需

1. 产品方书面接受边界：下载热路径无周期性持久化屏障、崩溃最多丢 ≤1s/64MiB 进度、首次建槽一次 meta+目录 sync、无真实断电注入测试、成功后不额外执行独立 fdatasync。
2. 用户明确发布/合并/部署授权（本轮未提交、未推送、未 tag、未部署）。

## 历史

`legacy-final6-freeze-record.md` 为旧身份 `e1cd9ad1…` 的冻结记录，原样保留；`3.5.30-relay-final/` 为 `c1f19936…` 的完整旧证据包。
