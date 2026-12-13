# G6 恢复写入与进度保存契约（主流尽力而为语义）

本文件记录隔离候选的显式行为变更，不修改历史冻结任务书，不放宽 G6 数值门槛。31B 与 8/64/256MiB 均由主控正式 harness 验收；定向功能测试不是性能 PASS。

## 单 writer / 单 SHA owner

- 合格冷 blob 成功建立 RecoverySession 后，只写新恢复 namespace 的 part，不再建立 legacy partial writer 或重复 cold SHA。
- 健康 session 的增量 SHA 同时承担 prefix/full 摘要；只在进度保存/EOF 取 digest，不每块求 Sum 或 clone。
- session Append/进度保存失败时，在 Drop 前通过标准 SHA256 BinaryMarshaler 导出状态；stream hasher 接手已经成功写盘的前缀，再补算本块未写成功的尾部，之后继续普通单源流校验。无法 handoff 时异常终止，不能按普通 EOF 成功。
- 此后绝不从中段启动 legacy writer。网络完整性、可信请求 SHA 与上游声明摘要检查不因写盘降级而跳过；错摘要不建索引并中止已发头 blob 响应。
- 恢复 GET 的 Load 只重读一次实际前缀并重建 session SHA，同时对 data `fdatasync`、meta `fsync`、恢复目录 `dirsync`；续传追加和全文校验复用该状态，不二次 hash 前缀。

## 进度保存（替换旧的 32MiB durable 窗口）

- **正文热路径不做周期性持久化屏障**：不调用 `fdatasync`/`fsync`/目录 Sync，也不为未持久化进度做背压。Append 只写 part。唯一例外是首次建槽（见下）。
- **进度按 1 秒或 64MiB，较早者保存一次**：把当前 `Have` 与该前缀的 SHA256 写进 meta 槽（固定 128KiB 双槽容器），只写页缓存，**不 fsync、不等待落盘**。1 秒是「有新字节时检查」的软触发，不是定时线程的硬实时保证。
- **meta 保留最多 8 个历史进度点**（`samples`，按 Have 递增，环形覆盖）。末条恒等于 `Have`/`PrefixSHA256`，旧字段保持可用。
- **恢复时的核验顺序**：从新到旧取第一个「文件实际长度覆盖得到」的进度点，重算该前缀 SHA256 并比对。
  - 命中 → 从该点续传，把超出的尾部同步截断。
  - 文件比最早进度点还短、或所选点哈希不符、或 meta 缺失/损坏/槽冲突 → **丢弃进度，整份重下**，不向调用方报错。
  - 旧版 meta（无 `samples`）退化为单点，同样按上述规则核验。
- **成功完成**：不再走 `checkpoint`；调用方先校验全文 SHA，`Publish` 再校验长度与 `sess.hashed`，执行 data `fdatasync`、chmod 0444 后完整 `fsync`、rename 与源/目标目录 Sync，随后 `Drop` 清理 meta/part。避免把整份文件在 EOF 再 fdatasync 一次，减少并发完成时的 fsync 排队。
- **中断/失败**：仍做一次完整 `checkpoint`（data `fdatasync` → meta 槽 `fsync`）。若进度槽此前不存在（例如首个进度点前就短 EOF/中断），这一次 `checkpoint` 会顺带首次建槽，按下方例外做 meta temp+Sync+rename+目录 Sync；若槽已存在，meta 为既有文件原地写入，无 rename，因此不额外目录 Sync。
- 首次建立进度槽（第一次 `SaveProgress` 发生在正文累计 1s/64MiB 后；若此前没有任何进度点，则第一次失败 `checkpoint` 也会触发）会做一次槽初始化 meta Sync + 目录 Sync；此后正文期间不再落盘。这是每对象一次的开销，不是每个窗口一次。
- 任意慢 IO 下正文不阻塞，代价是崩溃后进度可能回退到上一次保存点（≤1 秒数据）；不承诺「精确 durable 前缀」，只承诺不把未校验数据当正确前缀续传。

## 崩溃与恢复语义

- 崩溃后 part 可能长于或短于最后一个进度点：
  - 长于：取覆盖得到的进度点核验后截断尾部，只重下未记录部分。
  - 短于最新点但覆盖得到更早的点：回退到该点续传。
  - 短于所有点：丢弃进度，整份重下。
- 前缀哈希不符（篡改/损坏）一律丢弃进度，不做「按实际长度重算继续」——那等于信任未校验前缀。
- meta 与正文都不保证掉电持久；掉电后最坏整份重下，不影响内容正确性。

## 发布与故障边界

- 冷完整下载通过可信 SHA 后使用恢复专用发布；常规恢复 GET 同样使用 session-owned 同文件系统 rename，禁止 hardlink，不复制健康 session 的整份内容。
- Publish 保留数据 Sync、Close、真实 FD 长度与 Close/stat 一致性检查、源恢复目录和目标目录 Sync；rename 成功立即永久封口。之后 Append/Begin/Reset/Checkpoint 不得重写正式数据。
- 跨文件系统 rename 明确报错，不建索引；不伪装成功、不退化为 hardlink。手造 part 的既有 helper 兼容路径保留独立临时文件 copy。
- 已有目标在 blob 锁内打开真实 FD，核长度、完整 SHA，且目录 Sync 成功后才能去重和原子写入 DB/blob 引用。损坏目标不覆盖、不建索引；不用旧 cache.Commit 的 stat 去重。
- rename 后索引失败允许遗留完整无索引 GC 孤儿，不允许建立半截有效索引。目录 Sync 真错误必须传播。已有文件系统“不支持目录 Sync”的显式降级行为保持原样，没有新加静默降级。
- stale meta 不能定位正式 blob；rename 后缺 part 时 Load 拒绝。Begin/Reset 撤 meta 失败不碰 part，成功后撤旧 part 名并 O_EXCL 新建 inode，不能 O_TRUNC 任何崩溃残留的已发布别名。
- 已发头冷流调用纯 error-return 发布 helper，不调用 writeRecoveryError，不写第二响应。
- ImportLegacy 必须复制完成并成功 data Sync/完整保存后才删除旧 pair；失败保留旧 pair。

## 会话并发与复核故障契约

- 真实调用链 `coldRecovery.append → saveProgress` 正常只有一个流式 writer；退出 `release` 必须与尚在执行的会话操作互斥。`stateMu` 串行保护前台 data FD、hasher/hashed、samples、published 和 part/meta 生命周期。
- cache 层保留 `CheckpointAsync`/`WaitAsyncCheckpoint` 原语（旧调用方与测试仍可用），但网关冷流与恢复路径**都不再注册**异步 checkpoint；`asyncMu` 只保护 released/asyncDone/asyncErr，正常正文不会触碰。
- Append 不等待任何 IO；已知 sticky 错误则拒绝后续字节。Digest / SnapshotDigestState 在 IO 失败后仍可读取已写入前缀，供真实 stream 故障 handoff；不是允许 Publish。其它持久化入口继续 fail closed。
- Drop 是故障清理例外：即使存在 sticky 错误仍按 meta → part → tmp 清理，并合并返回 close/remove 错误；meta 删除失败仍不动 part。
- Publish 在 chmod 0444 后保留既有 dataSync 故障屏障，并额外走完整 `File.Sync()` 持久化模式位。
- Release **不承诺 IO 墙钟上界**：必须等已注册后台任务及进行中的前台操作结束，才能安全归还同 shard gate/flock。安全依赖内核/文件系统 IO 最终返回；不以超时提前放锁。

## 元信息版本

- `RecoveryVersion = 2`：新增 `samples`（≤8 个进度点）。写入一律 v2。
- 读取接受 v1 与 v2：v1 没有 `samples`，退化为单点（`Have` + `PrefixSHA256`），核验规则相同。
- 旧二进制读 v2 会因版本不符放弃续传（整份重下），属安全降级，不破坏内容正确性。

## 验证与未覆盖范围

定向测试包含：正文期间零 data/meta Sync、64MiB 与 1 秒进度保存、无预测式提前量、进度点环形覆盖、丢尾回退到较早进度点、无覆盖点丢弃、等长篡改丢弃、故障时 SHA handoff、等长损坏目标去重拒绝、发布 Sync/Close/stat/rename/目录故障、stale meta 与封口、DB 失败、冷流不双写/不第二响应。端到端另测「中断后续传」与「篡改后整份重下」。race 与正式 G6 分开。

**未覆盖**：没有真实断电/掉电实验，页缓存语义不构成掉电保证；不承诺精确 durable 前缀。

这不是生产授权：不操作用户原树、生产、commit/push/tag；全仓测试/全仓 race、独立审阅及 G6 正式矩阵由主控在最终候选继续。
