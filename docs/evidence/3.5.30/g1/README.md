# G1 设计门（async-final 最终候选）

## 当前状态（2026-12-13）

- 任务书 SHA：`6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`；契约 SHA：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`。
- 文本变更：R7 文本未改；实现层在 sync1 基础上把冷恢复进度槽写入改为后台单写者，并把源/目标目录 sync 改为并行。首次建槽的 `meta fsync + 目录 sync`、完整 `fsync` 与 fail-closed 语义均保留。详见 `contract-addendum-async-final.md`。
- 上一份 G1 复核（`deleg_6bf5fcca` task-1）判 NOT_READY，blockers 全部是证据文档仍引用旧身份 `e1cd9ad1…`/旧 manifest，不是任务书语义或门槛问题。
- 最终只读复核：`sa-0-4721bcd5`（deleg_977c2189），**READY，blockers 空**；async 改动由 `deleg_a4e77b49` 复核，最终 **READY，blockers 空**。
- 非阻断项：`g0/candidate-digest.txt` 旧残留已改名为 `legacy-candidate-digest.txt` 并记录当前基线 digest；契约正文 :22/:53 的旧“data fdatasync”措辞由 `contract-addendum-sync1.md` 说明，契约文本与 SHA 均未改动。
- 清理边界：成功发布后的 meta/part 清理不额外做目录 sync；Publish 的数据+发布屏障不变，崩溃残留 meta 由 Load 对缺 part fail-closed 兜底。详见 `contract-addendum-async-final.md`。

## 复核意见处置

| # | 原 blocker | 处置 |
|---|---|---|
| 1 | G3/G6 证据绑定旧身份 | 在最终身份 `74cbaf…` / Go 摘要 `4d288a…` 上重跑 G3/G4/G5/G6/G8；G4 manifest 已替换 |
| 2 | 旧 fdatasync 措辞残留 | taskbook R7 与 release README 已同步为“chmod 后一次完整 fsync（数据+元数据）”；历史 R6 文本保留其历史语境 |
| 3 | 冻结记录引用旧身份 | `freeze-record.md` 已更新；旧记录保留为 `legacy-final6-freeze-record.md` |

## 历史材料（不覆盖最终结论）

- 旧冻结 `e1cd9ad1…`：`legacy-final6-freeze-record.md`。
- relay 候选 `c1f19936…`：独立目录 `../3.5.30-relay-final/`，原样保留。
- `taskbook-r5.md`：原始 R5；`review-r5.md`：第一份独立复核 PASS。
- `taskbook-r6-meta-v2.md`：历史增补；meta v2 已并入 R7 §3。
- `taskbook-r7-release-scope.md`：本次唯一生效的冻结文本。

结论：**READY**（`sa-0-4721bcd5` + `deleg_a4e77b49`，blockers 空）；非阻断已按上节处置。发布动作仍需产品书面接受与用户明确授权。
