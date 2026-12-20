# G3 三份独立审查收口记录

候选 commit：`de8e68c`（P0 `39f6bd2` → P1a `aa91401` → P1b/P2 `de8e68c`）。
审查报告：`review-a.md`（字节一致性）、`review-b.md`（并发/生命周期）、`review-c.md`（调度/协议/安全）。
三份报告均判 CHANGES_REQUIRED，共 5 项 P1 与 8 项 P2/P3。以下为主控逐条裁定与修复状态。

## P1 逐条收口

| 来源 | 缺陷 | 处理 | 状态 |
|---|---|---|---|
| G3-A D1 | `activate` 边界 check-then-act 竞态：worker 读到 0 后 append，主循环激活后 append 返回 `errProbeStopped`，worker 提前退出丢字节 | `handover.go` worker：当 `buffer.append` 失败且 `state==1` 时，把已读未入缓冲的块转交 `h.ch`；`state==2` 直接退出 | 已修 + `TestHandoverContentRangeRejectsTrailingGarbage` 之外的竞态由代码复核（G5 需长传取证） |
| G3-A D2 | 接管成功后 `KindHandover` 租约未归还 | 新增 `releaseLeaseOnce()`；`stopAndWait()` 在请求退出时归还；放弃/失败路径统一走 once | 已修 |
| G3-B 1.1 | DEFERRED 模式在“读满到 EOF”时仍自动成功结算（运行期复现） | `parallel.go` short-read 分支加 `b.mode == probeSettleAuto` 守卫；`p1a_fix_test.go` 补第二次读到 EOF 的断言 | 已修 + 具名测试 RED→GREEN |
| G3-B 1.2 | `fail()` 先 cancel 再上报，真实故障 200/200 判 stale（运行期复现） | `fail()` 改为先用携带 `ProbeTok` 的候选 `reportSource(false, Hint{RetryAfter})` 完成结算，再 `cancel/Close`；新增 `TestHandoverFailureAccountedBeforeCancel` | 已修 + 具名测试 |
| G3-B 3.3 | ACTIVE 交接 worker 不在 generation 注册表，退出屏障漏等 | `tryCompleteHO` 接管成功后注册 `readerGen{body, cancel, done: ho.done, ch: ho.ch}`；新增 `stopAndWait()` 在主循环取消/正常结束路径统一 cancel/Close→等 Done→归还租约 | 已修 |
| G3-C P1-1 | `KeepProbe=true` 是 dead write，`rangeReq` 内部另建候选导致令牌泄漏 | `parallel.go` 新增 `rangeReqCand()` 允许注入候选；A1 把 `KeepProbe=true` 的候选传入，ReserveProbe 与结算使用同一对象 | 已修 |
| G3-C P1-2 | 8s deadline 绑死接管后供数 Body，ACTIVE 错误时 worker 静默退出 | 8s 改为仅在 PROBING 生效的 `time.AfterFunc`（ACTIVE 时 timer 空操作）；ACTIVE 分支任何 `Read` 退出都向 `h.ch` 投递 EOF/错误 | 已修 |

## P2/P3 处理

- 429 Retry-After：`fail()` 从响应头解析并写入 `Hint.RetryAfter`（`retryAfterHeader`）。
- Content-Range 歧义：`Sscanf` 后用重建字符串严格比对，拒绝尾随/多值。
- 豁免候选排序：有新鲜完整样本且达标的候选优先，无样本候选作为 fallback。
- `handoverProgressAllowed` 去掉 `giveUp` 约束（A1 不受旧策略闸门）。
- `activate` 出错分支也归还内存预算；避免 8 MiB 永久占用。
- 迟到 header 响应 Body 在 TTFB/父取消路径关闭，避免连接泄漏。
- `h.cand` 不再在 worker 中改写；`h.body` 改为 `atomic.Pointer`，消除早期 abandon 的竞态窗口。
- 重复 `closeAllReaderGens` defer 已删除；`body == nil` 的 gen 关闭已加保护。
- 物理内存口径差异（ACTIVE 后仍持有 4 MiB+4 MiB 分配）记为设计权衡，不判缺陷。

## 复核要求

代码 SHA 已变化；按冻结纪律必须重新派发独立复核（新轮 G3-D）并绑定最终候选 SHA 重跑 G4 门禁。本记录不构成任何阶段 PASS。
