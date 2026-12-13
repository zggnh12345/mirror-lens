# G6 性能契约 sync1 附注（不修改冻结契约文本）

- 冻结契约：`docs/g6-performance-contract.md`
- SHA-256：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 本附注**不修改契约正文、不改变任何数值门槛**，仅说明 sync1 对成功发布路径的实现收敛。

## 被取代的两句

- 契约正文第 22 行（成功完成）：`执行 data fdatasync、chmod 0444 后完整 fsync、rename 与源/目标目录 Sync`
- 契约正文第 53 行（Publish）：`在 chmod 0444 后保留既有 dataSync 故障屏障，并额外走完整 File.Sync()`

以上两句描述 relay 候选（`c1f19936…`）。sync1 只移除成功路径中独立的 data `fdatasync`；**完整 `fsync` 仍在 chmod 之后执行，同时覆盖文件数据与 chmod 元数据**，rename、源目录 sync、目标目录 sync 与故障注入 seam 均保留。第 39 行“保留数据 Sync”由这次完整 `fsync` 满足，不要求独立 `fdatasync`。

## 现行顺序

1. 校验长度与 `sess.hashed`
2. `chmod 0444`
3. `doPublishDataSync` 仅执行故障注入 seam（生产环境为 nil，不发 syscall）
4. `doMetaSync` 完整 `fsync`（数据 + chmod 元数据）
5. close/stat 一致性检查
6. rename 到目标
7. 源恢复目录 `dirsync` + 目标目录 `dirsync`

失败/短 EOF 路径仍执行完整 `checkpoint`：data `fdatasync` → meta 槽 `fsync`，与本附注不冲突。

结论：数值门槛、持久化语义、内容完整性均未降低；该附注只消除契约正文与 sync1 代码之间的措辞差异。
