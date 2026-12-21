# 最小分流（ec68d98）原配置实机复验记录

日期: 2026-12-22；隔离 staging `g7d`（独立数据目录/端口 18081，生产 DB 只读副本经 db-migrate 原地迁至 schema 3.5.27）
二进制: `ec68d98` 构建（含 `seamlessHandoverCandidate` 让行谓词）
目标: 修复后二进制在**原配置**（`parallel.min_size_mb=8`，未强制单流）下，验证开关开让行单流 A1、开关关保持并行。

## 证据文件

- `speed-pairs-verify-fix.jsonl`：预登记 + N=3 交错配对（on/off/on 类），每轮冷缓存、独立 DB 重置
- `single-verify-yield.json`：单次聚焦验证（保留日志，确认让行）
- `yield-on-single.log` / `yield-off-parallel.log`：两轮实例原始日志（redaction 0 命中）

## 结果

### 1. 让行机制：PASS

| 配置 | seamless | 并行填充完成 | 判定 |
|---|---|---|---|
| on | true | 0 次 | **让行单流成功**（`yield_to_single=true`） |
| off | false | 1 次 | 保持并行填充，行为不变 |

结论：`tryParallel` 入口的 `seamlessHandoverCandidate` 让行谓词在原配置下**确实生效**——开关开时冷请求不再进并行填充，改走单流 A1 路径；开关关时仍走并行。这完成了 block1 结构性缺口的修复目标。

### 2. 接管触发：NOT_DEMONSTRATED（当前源速未达门槛）

N=3 配对 6 轮全部 `handover_count=0`；单次聚焦验证 on 轮同样 `handover=0`。原因：
- 生产快照中 75 hub.1panel.dev 当前为快源（实测 5.3 MB/s，29.8 MiB 约 1.6-2s 完成），不满足 `slowMeasured`（判慢门槛）；
- 69 dockerproxy.cool 在快照中 status=dead，未作为候选参与；
- block2 当时能触发接管，是因那次 staging 源池被手工构造成「慢首源 + 快候选」，当前源速反转后无法自然复现。

按判据，这不能记为「接管触发 PASS」。

### 3. 提速：不可归因于接管（不用单次偶然较快记 PASS）

配对中 on 轮普遍 1.7s、off 轮 5.6-22.3s，表面上 on 更快；但 on 轮 `handover_count=0`，快慢差异来自**单流恰好选到快源**（选源差异），并非接管机制。R0.8 G7-8 判据明确「不得用单次偶然较快记 PASS、不得把机制 PASS 表述为提速」——故本次复验**不产生新的提速结论**。

既有 block2 的 G7-8 PASS（三对有效、中位 90.5%、每轮真实 `后台交接接管`）仍以其自身的预登记、强制单流条件和原始日志为准，不被本次复验覆盖，也不被本次复验推翻。

## 总判定

- 让行机制（本次修复目标）：**PASS**。
- 接管触发 / 提速（本次复验）：**NOT_DEMONSTRATED**（源速原因 + 不可归因）。
- 本次复验**不改变**最终 `CANDIDATE_READY` 结论，也不宣称「并行模式实机接管已验证」。
- 彻底解决（并行内统一交接）仍以 `docs/3.5.37-parallel-handover-remediation-plan.md` 为准。
