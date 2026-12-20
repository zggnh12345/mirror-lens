# Mirror Lens 3.5.36 G0 取证 D-2：Scheduler 排序矩阵、速度样本口径与 P0 回归测试清单

- 基线：commit `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本 `3.5.35`（`internal/version/version.go:13`）
- 任务书依据：`taskbook-R0.1-base.md` §2.2、§9、§10 第 12 项、§10 P0、§11.1 之外 P0 的 8 个具名测试。
- 只读取证；未运行测试。

## 1. `orderN()` 完整排序矩阵（`internal/scheduler/scheduler.go`）

入口：`Candidates()` → `CandidatesN(kind, MaxCandidates)`（`scheduler.go:583-586`）；`order()` 是 `orderN(kind, in, 0)` 包装（`968-970`）。`orderN` 定义 `scheduler.go:972-1047`，被 `candidatesN`（`876`）和 `cached`（`912`）调用，且之后统一经 `guardFilter`（`876,912,931-944`）。

### 1.1 预处理：熔断、粘性、字段快照（`scheduler.go:972-996`）

| 顺序 | 规则 | 效果 | 证据 |
|---:|---|---|---|
| 0 | 每个候选打快照：`c.Snapshot=true`；`c.BreakerRev = s.brev[pkey(kind,id)]` | 供上报归属校验，不改排序 | `scheduler.go:976-980` |
| 1 | `brk[k] != nil && b.fails > 0` 且 `now.Before(b.until)` | **直接 `continue` 排除**（打开态候选不出现在结果里） | `scheduler.go:981-984` |
| 2 | 同上但已过 `until`（半开） | `c.Probe=true`；`c.Score = -1` | `scheduler.go:985-987` |
| 3 | 若 `now.Sub(b.until) >= s.cfg.FailCooldown`（逾期未探） | `c.Score = 2`（插队首只试一次） | `scheduler.go:988-990` |
| 4 | 粘性命中：`sp,ok := s.sticky[kind]` 且 `sp.cand.ID==c.ID` 且 `now.Sub(sp.at) < s.cfg.StickyTTL` | `c.Score += 0.5`（**当前不检查速度样本**） | `scheduler.go:992-994`；StickyTTL 默认 10m 于 `52-54`；粘性写入于 `1503-1507`（OutcomeOK 时 `s.sticky[kind]=stickyPick{cand:c,at:now}`） |

- 注意顺序：熔断先设置 `Score=-1`/`2`，粘性再 `+0.5`，因此半开粘性候选为 `-0.5`、逾期粘性候选为 `2.5`。粘性加分只影响 Score，不影响 Manual/GroupRank/Preferred。
- `StickyFor(kind)` 只读诊断：`scheduler.go:572-581`。

### 1.2 排序键（`sort.SliceStable`，`scheduler.go:1016-1039`）

按比较器优先级从高到低：

| 优先级 | 键 | 方向 | 说明 | 证据 |
|---:|---|---|---|---|
| 1 | Manual 名次 `mrank(ID)` | 升序（0 最先） | 仅 `s.manualMode == "manual"` 时生效；取 `s.manual[store.SchedKind(kind)]` 前 3 个，索引 0/1/2；未列入者（含第 4 个及以后）统一为 `3` | `scheduler.go:1000-1015` |
| 2 | `groupKey(GroupRank)` | 升序 | `rank <= 0` 归为 `999`；SQL 未分组 `COALESCE(g.rank,999)` | `scheduler.go:956-962`；`store/sources.go:286,335,405` |
| 3 | `Preferred` | true 在前 | 用户星标/手动优先 | `scheduler.go:1025-1027`；`Candidate.Preferred` 定义 `90-91` |
| 4 | `Score` | 降序 | 见 §2；分数不等时分数高者在前 | `scheduler.go:1038` |
| 5（仅 Score 相等） | `Trust` | 降序（高可信在前） | `-1..3`，不是准入过滤 | `scheduler.go:1028-1032`；`store/trust.go:10-16,58-71` |
| 6（同上相等） | `InFlight(ID)` | 升序（占用少在前） | `InFlight` = `LeaseHeld`（当前租约数，含 reserved/reclaiming） | `scheduler.go:1033-1035,1264-1267,1232-1240` |
| 7（同上相等） | `ID` | 升序 | 稳定兜底 | `scheduler.go:1036` |

- **atCap 不在排名键中**（D2）：只影响排名后的准入/等待/降级，不参与组内比较：`scheduler.go:997-999,1023-1024`。
- 截断：`limit <= 0` 时取 `s.cfg.MaxCandidates`（默认 3，`scheduler.go:49-51,1040-1045`）；`CandidatesN` 显式 limit 用于并行凑源（`745-749`）。
- 手动模式辅助：`IsManualSegment` 判断是否属于当前协议手动段前 3：`scheduler.go:588-608`。
- 候选构造时字段来源：`Candidate{Score: score(st, SpeedCapKBps), Trust, Preferred, GroupRank, Gen, GhcrPrefix, RangeCap, RangeAt, SpeedKBps, RegistryPath, Epoch}`：`scheduler.go:867-874`。

### 1.3 排序矩阵速查（给定两个候选 A、B）

1. `mrank(A) != mrank(B)` → 小者在前（仅 manual 模式，前 3 有 0/1/2，其余 3）。
2. 否则 `groupKey(GroupRank)` 不同 → 小者在前（未分组=999）。
3. 否则 `Preferred` 不同 → `Preferred=true` 在前。
4. 否则 `Score` 不同 → 大者在前。
5. 否则 `Trust` 不同 → 大者在前。
6. 否则 `InFlight` 不同 → 小者在前。
7. 否则 `ID` 小者在前。

## 2. `score()` 公式（`internal/scheduler/scheduler.go:1825-1842`）

```text
prior = 0.5, priorWeight = 2.0
okRate = (OK + prior*priorWeight) / (Samples + priorWeight)
lat    = 0.5                             若 LatencyMS <= 0
       = 1 / (1 + LatencyMS/800)         否则
spd    = 0.5                             若 SpeedKBps <= 0
       = min(SpeedKBps / speedCapKBps, 1) 否则
score  = 0.5*okRate + 0.25*lat + 0.25*spd
```

| 项 | 结论 | 证据 |
|---|---|---|
| 权重 | 成功率 0.5、延迟 0.25、速度 0.25 | `scheduler.go:1841` |
| 成功率平滑 | 贝叶斯先验 `0.5`，权重 `2.0` | `scheduler.go:1828-1829` |
| 延迟 | `LatencyMS<=0` 取中性 `0.5`；否则 `1/(1+ms/800)` | `scheduler.go:1830-1833` |
| 速度缺样本 | 中性 `0.5`（不是 0） | `scheduler.go:1834` |
| 速度饱和点 | 默认 `12000 KB/s`（12 MB/s）；`Config.fill` 在 `SpeedCapKBps<=0` 时设为 12000 | `scheduler.go:43-45,76-78`；`score` 内兜底 `1836-1838` |
| 饱和行为 | `min(ratio,1)`，达到饱和点后同分 | `scheduler.go:1839`；测试 `internal/scheduler/speedcap_test.go:10-27` |
| 面板共用 | `ScoreOf` 直接调用 `score` | `scheduler.go:1844-1847` |
| 相关测试 | 平滑/缺速度中性/权重：`internal/scheduler/breaker_test.go:125-139`、`internal/scheduler/g1_b_test.go:15-33`、`speedcap_test.go:10-27` | 同左 |

## 3. `internal/store/sources.go` 的 `RecentProxySpeeds` 与速度样本口径

### 3.1 `RecentProxySpeeds`（`store/sources.go:726-743`）

| 维度 | 结论 | 证据 |
|---|---|---|
| 查询 | `SELECT bytes, ms FROM proxy_speed WHERE source_id=? AND kind=? AND ms>0 AND bytes>=? AND ts>=? ORDER BY ts DESC LIMIT ?` | `sources.go:728-730` |
| 最小字节数 | `minProxySpeedBytes = 16 << 20`（16 MiB） | `sources.go:15-18`；查询参数 `730` |
| 有效期 | `proxySpeedMaxAgeSec = 7*24*3600`（7 天硬期限） | `sources.go:42-44`；查询参数 `730` |
| 样本数量门槛 | **函数本身无门槛**，只按 `n` 截断返回；调用方自行要求 `len >= 3` | 函数 `726-743`；调用方门槛见下 |
| kind 隔离 | 查询参数 `sampleKind(kind)`：`registry:*`→`registry`；`raw`/`release`→`github`；其余原样（`docker`/`ghcr`/`git` 等） | `sources.go:20-40,730` |
| 返回单位 | `b/ms`，注释口径为 KB/s（十进制 kB/s；`bytes/ms == 1000 bytes/s`） | `sources.go:726,739` |
| 返回顺序 | 新→旧（`ORDER BY ts DESC`） | `sources.go:730` |
| 排序/聚合 | 不在这里做加权；调用方用 `medianInt64` 或直接比较 | `watch.go:286-294` |

调用方样本数量门槛与用途：

| 调用点 | 门槛 | 用途 | 证据 |
|---|---|---|---|
| `Gateway.recentProxySpeeds` | 透传 `n`；可测试注入 `g.speedProbe` | 封装 `st.RecentProxySpeeds` | `internal/gateway/watch.go:296-305` |
| `switchSpeedOK` | `len(sp) < 3` 返回 false；中位数 `>= minKBps` | 判断样本是否够快（辅助函数） | `watch.go:231-238` |
| `peerMedianBps` | `len(sp) < 3` 跳过该同伴 | 计算候选同伴基线 `P_i` | `watch.go:264-284`（`274-278`） |
| `trySwitchWithSpeed` | `len(sp) < 3` 拒绝该候选；取最近 5 条中位数 | 中途换源目标速度准入 | `watch.go:420-435` |
| `starTooSlow` | 最近 3 条 `len(v)<3` 时退回 `live_speed`（最近 10 分钟 3 条）；不足 3 返回 false | 星标源是否持续慢以决定并行降级 | `internal/gateway/parallel.go:866-897` |
| `scheduler.orderN` Sticky | **当前不调用**任何速度查询；直接 `Score += 0.5` | 3.5.36 P0 要改为需同 kind 新鲜快速 `proxy_speed` 支撑 | `scheduler.go:992-994`；任务书 `520-528` |

### 3.2 `proxy_speed` 常规统计口径（`proxySpeedBatch` / `proxySpeed`）

| 项 | 结论 | 证据 |
|---|---|---|
| 写入入口 | `AddProxySpeed(sourceID, kind, bytes, ms)`：`sourceID>0 && bytes>0 && ms>0`；写 `proxy_speed(source_id, kind, ts, bytes, ms)`，`kind=sampleKind(kind)` | `store/sources.go:685-694` |
| 生产写入调用 1 | 整份落盘 `saveBody`：`t.c != nil && g.st != nil && n >= minSpeedSample` 时 `AddProxySpeed(t.c.ID, plan.Kind, n, el)` | `internal/gateway/gateway.go:2262-2267`；`minSpeedSample=16MiB` 于 `stream.go:714-717` |
| 生产写入调用 2 | 流式 `noteSpeedWithBucket`：`bytes >= minSpeedSample`、上游有效时间 `el-blocked >= 1ms`、下游阻塞 `blocked*3 <= el` 时 `AddProxySpeed`；另写 D-2 `scheduler.AddSpeedSample` | `internal/gateway/stream.go:753-788`（`774`） |
| 批量统计 `proxySpeedBatch` | 每源最近 20 条（`rn<=20`）；`kind=?`、`ms>0`、`bytes>=16MiB`、`ts>=now-7d`；72h 半衰期加权平均 | `store/sources.go:603-668`（SQL `612-618`，半衰期 `642`） |
| 最少样本数 | 常规 `minN=3`；`kind=="ghcr"` 时 `minN=2`；不足则不覆盖 `SpeedKBps` | `sources.go:655-666` |
| 单源 `proxySpeed` | 最近 20 条、同 kind、`ms>0`、`bytes>=16MiB`、7 天内；72h 半衰期；`minN=3`（ghcr=2） | `sources.go:745-783`（`748-761,774-782`） |
| 与 `checks` 的关系 | `samples()` 先用 checks 探测样本（tier>=2，最近 10 条 `sourceSampleWindow=10`，指数加权 0.8），若 `proxySpeed>0` 则**真实回源吞吐优先覆盖** `spd` | `sources.go:79,785-847`（`842-845`） |
| 与 3.5.36 §9.2 一致 | `proxy_speed` 只记完整真实回源下载；A1 短探测不得调用 `AddProxySpeed` | `taskbook-R0.1-base.md:460-465` |

### 3.3 `live_speed` 用途

| 项 | 结论 | 证据 |
|---|---|---|
| 写入 | `AddLiveSpeed(sourceID, kind, bytes, windowSec)`，`kind=sampleKind(kind)`，写 `live_speed(source_id, kind, ts, bytes, window_s)` | `store/sources.go:696-704` |
| 生产写入 | `noteLive`：`sec >= 3 && kb > 0` 时 `AddLiveSpeed(t.c.ID, kind, kb*sec*1000, sec)`（下载过程中窗口测速） | `internal/gateway/stream.go:786-795`（`794`） |
| 读取 | `RecentLiveSpeeds(id, kind, since, n)`：`ts>=since AND window_s>0`，返回 `bytes/(window_s*1000)` KB/s，新→旧 | `store/sources.go:706-724` |
| 生产读取 | 仅 `starTooSlow` 在完整 `proxy_speed` 不足 3 条时，用最近 10 分钟 3 条窗口测速判断星标是否持续慢 | `internal/gateway/parallel.go:877-889` |
| 是否进评分 | **不进入** `score()`、`sampleStatsBatch()`、`proxySpeedBatch()`；也不与 `proxy_speed` 合并 | 检索 `AddLiveSpeed|RecentLiveSpeeds` 仅上述位置；`scheduler.go:1827-1842` 只读 `SourceStat.SpeedKBps` |
| 任务书 | `live_speed` 继续作为下载过程中慢速观测，不伪装完整历史样本；A1 短探测不得写入 | `taskbook-R0.1-base.md:88,463` |

## 4. 需要新增的具名回归测试清单（P0，§11.1 之外）

任务书 §10 P0 列出的 8 个具名测试（`taskbook-R0.1-base.md:530-539`）。经 `grep -rn "func <name>" .` 核验，**当前仓库 8 个均不存在（匹配数全部为 0）**：

| # | 建议测试名 | 建议断言重点（对应 P0 契约） | 现有相邻测试（基线） |
|---:|---|---|---|
| 1 | `TestStickyBonusRequiresFreshFastProxySpeed` | 同 kind、新鲜（7 天内且满足 16MiB 门槛）、样本数达标（普通≥3/ghcr≥2）、中位速度达到 Blob 绝对底线（≥1 MiB/s）时，Sticky 命中才 `Score += 0.5`；StickyTTL 内有效 | 粘性过期曲线 `internal/scheduler/t_gaps_test.go:12-56`；粘性写入 `outcome_test.go:22-33` |
| 2 | `TestStickyUnknownSpeedGetsNoBonus` | 无 `proxy_speed` 样本或样本不足时，Sticky 命中不加分（保持原 Score）；未知速度不被伪装成慢源 | `scheduler.go:992-994`（现状）；`store/sources.go:655-666` |
| 3 | `TestStickySlowSourceGetsNoBonus` | 有足够新鲜样本但中位速度低于 Blob 绝对底线（或性能降级层）时，Sticky 命中不加分 | `store/sources.go:726-743`；`watch.go:233-238` |
| 4 | `TestManualTopThreeRemainAbsolute` | manual 模式前 3 名始终在自动排序/性能降级层之前；第 4 名及以后不参与固定 | `internal/scheduler/manual_order_test.go:9-58`；`IsManualSegment` `scheduler.go:588-608` |
| 5 | `TestGroupRankPreservedWithinPerformanceTier` | 同一 performance 层内仍先按 GroupRank，再 Preferred/Score/Trust/InFlight/ID；层内排序键不变 | `internal/scheduler/group_order_test.go:11-64`；`g1_a_test.go:122-153` |
| 6 | `TestMeasuredSlowSourceDemotedAcrossGroupRanks` | 有足够新鲜真实样本且低于慢源底线的候选进入临时 performance-degraded 层；正常候选排在 degraded 之前，即使 degraded 的 GroupRank 更优 | `group_order_test.go:11-22`（现有 GroupRank 压过 Score）；P0 契约 `taskbook-R0.1-base.md:525` |
| 7 | `TestUnknownSpeedRetainsExistingGroupRank` | 未知速度候选不降级，保留既有 GroupRank 语义（不因未知被当成慢源） | `scheduler.go:956-962,1020-1022` |
| 8 | `TestBreakerAndHalfOpenOrderingUnchanged` | 打开态继续排除；半开 `Probe=true, Score=-1`；逾期未探 `Score=2` 插队；ReserveProbe/半开/配置代次语义不变 | `scheduler.go:981-990`；`breaker_test.go`；`gate_test.go`；`g1_b_test.go` |

补充说明：
- 这 8 个测试属于 §10 P0 的具名清单；§11.1 的 10 个 A1 偏移/唯一 writer 测试不在本清单内（`taskbook-R0.1-base.md:596-609`）。
- 建议落点：`internal/scheduler/`（排序/Sticky/分层）与必要的 `internal/store/`（新鲜样本读取）；若要验证 Blob 绝对底线常量与 `proxy_speed` 门槛一致性，可补 `internal/store` 单测，但不得改 DB Schema/配置键（P0 契约 `taskbook-R0.1-base.md:528`）。
- 现有基线可复用夹具：`newStore(t)` + `addSource`（`internal/scheduler/scheduler_test.go:13-38`）、`s.order()`/`s.orderN()`（`scheduler.go:968-1047`）；Sticky 注入可参考 `t_gaps_test.go:12-56` 直接设置 `s.sticky` 与 `s.now`。
