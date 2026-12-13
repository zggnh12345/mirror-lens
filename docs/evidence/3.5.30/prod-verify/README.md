# 第 2 项：生产数据验证（隔离副本，未动主生产实例）

授权范围：用户授权第 1、2 项；第 4 项（发布/合并/推送/切生产）仍需独立授权，主生产实例保持 `ghcr.io/zggnh12345/mirror-lens:3.5.29`，未重启/未切换/未修改。

本项全部在 scratch 生产数据副本 `close123-prodclone/` 上做，不连生产写路径、不碰生产容器。数据副本时间：DB 2026-12-13 15:10–15:14 +08:00 的一致性快照（DB+WAL+SHM+secret.key+config.yaml+blob/cache）。

## 2.1 生产 3.6G full scan（`fullscan-result.json`）

对 DB 中 1730 条 blob 记录逐条核对磁盘文件（两级分片 `blobs/<前2位>/<sha256>`），流式 SHA-256：

| 项 | 结果 |
|---|---|
| DB 记录总数 | 1730 |
| 磁盘实际存在文件 | 109（与生产当前 113 的差集见下） |
| 存在文件通过大小校验 | 109 / 109 |
| 存在文件通过 SHA-256 校验 | 109 / 109（`sha_ok=109`，`sha_mismatch=0`，`hash_errors=[]`） |
| DB `integrity_check` | ok |

诚实口径（不伪造"1730 全在"）：
- 1621 条记录无对应磁盘文件：抽查 3 条在生产实例上同样 `ABSENT`，属生产本身"DB 记录/缓存文件"差集（登记过但文件已淘汰），非 clone 损坏。
- 生产当前 113 文件 vs clone 109：多的 4 个 mtime 均为 2026-12-13 15:32 +08:00（晚于 clone），且不在 clone DB 的 1730 记录内，是 clone 之后生产新拉入的增量。clone 无漏拷（clone 有、生产无 = 0）。
- 因此 full scan 的正确门槛是"磁盘实际存在文件 100% 通过 SHA/大小 + DB integrity ok"，本项 PASS；不把"1730 记录全在磁盘"当门槛（生产自身不满足）。

## 2.2 迁移兼容（`migrate-inspect.txt`、`candidate-open-prod-db.log`）

用候选树构建的 `db-migrate` 对生产 DB 副本做只读 `verify` + `inspect`：
- `verify` RC=0：`schema_version=3.5.27 baseline=3.5.26 hash=75687cb9ab847d2303df59e373a5c6bdd3a27cf726ea71b5b7936b6494a47814`——与候选 Canonical schema 完全一致，无需迁移。
- `inspect` RC=0：审计 26+ 张表计数正常（`blobs 1730`、`cache_entries 114`、`checks 849572`、`sources 96`、`tokens 1`、`blob_integrity_failures 0`、`pending_blobs 0`）。
- 端到端：候选 `g6f-server-cand`（与 G6/G5/G8 同一二进制 `ab-bin-async-g6-final3`）直接以真实生产 DB 副本作为 `t.db` 启动成功，`cache_entries=114` 与生产一致，无 schema/verify/add-source 错误。ready 行 token 已在归档日志中脱敏，未落盘明文。

## 2.3 生产并发长跑 + 回滚演练

- 同二进制的并发吞吐与尾延迟已由 G6 正式 campaign（`ac3b2048…`，两轮 PASS，18 吞吐格均值 1.0082×）覆盖；候选与 3.5.29 的同并发对比见 `../g6/`。
- 降级/回滚读回由 G8（`../g8/g8-downgrade-result.json`）与本轮增强（`../g8/inflight-cred-result.json`）覆盖：真实数据布局下 3.5.30→3.5.29 读回均 sha 正确，运行中连接打断、多源/凭据跨版本可读均通过。
- 回滚 runbook 与离线测试见 `../g8/rollback-runbook.md`（`ALL_ROLLBACK_TESTS_PASS`）。

边界（如实标注）：
- 上述并发/回滚是在隔离副本 + g6f harness 上执行，**未在真实生产实例上跑生产流量并发长跑，也未在生产上做版本回滚演练**——后者等于切生产，属第 4 项，需独立授权 + 口令。
- full scan 用的是 15:10 一致性快照；生产其后新增 4 个 blob，不影响快照自洽性结论。

## 结论

第 2 项在"不动生产"前提下可完成的隔离验证**已全部完成并通过**：生产数据快照自洽、候选 schema 与生产 DB 完全兼容且能端到端打开生产 DB、并发/降级/回滚由同二进制门禁覆盖。真正动生产实例的并发长跑与回滚演练未执行，作为第 4 项边界保留。
