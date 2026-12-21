# 3.5.36 G2 实施摘要

## 代码提交拆分与回滚点

| 提交 | 内容 | 回滚点 |
|---|---|---|
| `39f6bd2` | P0 全局发头前选源修正：Sticky 需新鲜完整 proxy_speed 样本（≥3 条）；`performance_degraded` 排序层；最近速度证据由独立 `RecentSpeedBatch(kind)` 提供（无 Schema/配置/依赖变化，`SourceStat` 保持 168 B） | `git revert 39f6bd2` |
| `aa91401` | P1a 前置修复：短写检查（`checkedWrite`）；reader generation 注册表与 `stopOnce`/`closeGenStop` 退出屏障；`probeSettlingBody` 结算模式；`slow()` 拆分 | `git revert aa91401` |
| `de8e68c` | P1b/P2 零停顿后台追赶引擎 `internal/gateway/handover.go`、`stream.go` 接入、`Gateway.Options.ZeroStallBlobHandoverEnabled`（默认 false）；overlap cap 主动放弃；pooled 64 KiB chunk | `git revert de8e68c` |
| `6e44060` | G3-A/B/C 的 P1 修复（激活竞态、结算顺序、generation 注册、令牌、8s deadline） | `git revert 6e44060` |
| `bcdd523` | G3-D/E 的 P1 修复（ACTIVE 提前 return 租约泄漏、失效令牌故障记账丢失） | `git revert bcdd523` |
| `e967e1d` | gofmt 修正 + 版本 bump 至 `3.5.36`（最终版本提交） | `git revert e967e1d` |
| `ba82a8d`+`d769020` | P3/G4/G5 收口：§11 缺失具名测试补齐、G5 真实 TCP acceptance、G6 fixture/证据、R0.6 与 G5 证据（证据提交 `d769020`） | `git revert ba82a8d`（或按提交回滚） |
| `76e5fb7` | G5 用例同步修复：等待交接激活（旧源关闭）后再注入目标断流，消除固定 sleep 与旧源分块节奏竞态；仅改测试代码，不改生产交接逻辑 | `git revert 76e5fb7` |

回滚演练见 `g4/rollback.log`：6 个历史提交在最终 HEAD 上被后续修复改动同文件，`git revert` 冲突后已逐个 `git revert --abort`（按 §16.3 不算交付阻断）；`e967e1d`（版本 bump）可干净 revert，revert 后 `./internal/version ./internal/gateway` `go test` RC=0。

## 已验证事实（本地实测）

- 基线 `89b077a3`；最终候选代码提交 `76e5fb70`（证据/文档 HEAD 另记）。
- 冻结任务书：R0.5 原稿保留；R0.6 勘误稿 SHA-256 `722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993` 字节未改；R0.7 为本版冻结稿，SHA-256 `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`，双复核均 `VERDICT = PASS`（B 剩 4 项非阻断 P2，处置见 `g1/PLAN-FREEZE-R0.7.txt` 第 5 节）；不改门槛/范围/外部授权边界。
- **冻结具名测试完成度：135/135**；`g2/test-manifest.tsv` 全部 `implemented` 且能定位源码文件；`g4/named-missing.txt` 为空（`named-expected=135`、`test-names=2486`）。
- 本地门禁（最终 HEAD `2aab7cd5`，代码树与 `76e5fb7` 一致）：gofmt/vet/build/`go test -count=1 ./...`/`go test -race -count=1 ./...`/`check-version.sh` 全 RC=0；`go test -count=20` 定向重复 4745s RC=0、FAIL=0；`check-version.sh` 3.5.36；静态二进制无 NEEDED、`--version` 回读 3.5.36（SHA-256 `8439769a…a93`）。
- G5：本地真实 TCP 验收 6/6 PASS（120 MiB 单流、185 MiB 四并发、接管后断流、客户端取消、截断 Content-Length、既有 explain 测试）；D-7 三项达标；**机制 PASS，实际提速 NOT_DEMONSTRATED**（源池均 NOT_VERIFIED，不拨打生产源）。
- G6：R0.6 的 `INCONCLUSIVE` 原样保留；R0.7 以 `TMPDIR=/dev/shm` 全新采样（不复用 R0.6 样本），A/A base/cand/diag 全 PASS、正式 9/9 PASS、诊断预算 3/3 PASS，**G6 总体 PASS**（未检出显著退化/分配回归，不表述为全局提速）。
- 默认开关 `ZeroStallBlobHandoverEnabled = false` 保持不变。

## 仍未完成/不满足项（外部边界与未验证项，非本地交付阻断）

- 生产源池 69/54/88/638 全部 `NOT_VERIFIED`（无授权实测）；本版不宣称实际提速。
- 任何 push / tag / Release / 镜像发布 / 合并 main / 生产部署均属外部授权边界，未执行。
- 临时脚本、fixture、测试证书、代理工具与清理记录见 `final/cleanup.txt`；不把密钥或真实签名 URL 写入证据。
