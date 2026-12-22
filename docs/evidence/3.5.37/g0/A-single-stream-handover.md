# G0 取证 A1：单流 A1 交接链（基线 7fe8d62）

## 0. 范围、方法与判据

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，分支 `feat/3.5.37-parallel-handover`，HEAD `7fe8d62beb98496f0a3fee77350da617a151286d`（`git rev-parse HEAD` 实测，工作树干净）。
- 简报：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/g0-evidence/BRIEF.md`（已读，5 行）。
- 对照计划：`docs/3.5.37-parallel-handover-remediation-plan.md`（R2.8；`grep` 实测 SHA 行见第 3 行）。
- 铁律遵守：全程只读；未修改、未提交任何仓库文件；未跑长测试；未访问生产源/库/凭据。
- 工具：实际存在的 `read_file` / `search_files` / `write_file` / `terminal`（经 `execute_code` 调用 `hermes_tools`）；未臆造工具名。
- 判据：每条结论带 `文件:行号` + 原文关键行；无法从基线代码验证的标 `NOT_VERIFIED`。

> 说明：本文所有“调用点”均指当前基线中**实际存在**的引用，区分“生产调用点”与“测试调用点”。`_test.go` 中的引用单独列出，不混入生产链路计数。

---

## 1. `maybeStartHO`：定义与全部调用点

**定义**：`internal/gateway/stream.go:1122-1131`（`streamBody` 内的闭包，不是包级函数）

原文关键行：
```
1122|	maybeStartHO := func() {
1123|		if !g.zeroStallHandover || hoTried || ho != nil || !blobHandoverEligible() || exhausted() {
1124|			return
1125|		}
1126|		if !sw.slowMeasured() || !sw.handoverProgressAllowed(sent, total) {
1127|			return
1128|		}
1129|		hoTried = true
1130|		ho = g.startHandover(r.Context(), plan, tgt, sent, total, sw)
1131|	}
```

相关声明：
- `internal/gateway/stream.go:1113` `var hoTried bool`
- `internal/gateway/stream.go:1114` `var pendingHO []byte`
- `internal/gateway/stream.go:1115` `var up chan upChunk`
- `internal/gateway/stream.go:1008` `var ho *handoverProbe`
- `internal/gateway/stream.go:1116-1121` 准入闭包 `blobHandoverEligible`（见 §4、§6）

**全部调用点（生产，3 处，均在 `streamBody` 内）**：

| 文件:行号 | 原文关键行 | 上下文 |
|---|---|---|
| `internal/gateway/stream.go:1215` | `maybeStartHO()` | `onSlow` 内：`blobLegacySwitchForbidden` 为真时只跑 A1、直接 return（`:1214-1217`） |
| `internal/gateway/stream.go:1496` | `maybeStartHO()` | 主事件循环，**每块 `writeChunk` 成功返回 + `sw.add` 之后**（`:1495 keep` 分支） |
| `internal/gateway/stream.go:1548` | `maybeStartHO()` | 主事件循环 `case <-tick.C:` 分支（`sw.tick()` 之后，`:1547`） |

测试引用：`internal/gateway/stream_g6_bench_test.go:25` 注释提到“`maybeStartHO/tryCompleteHO` 每块评估”（非调用）。

**结论**：`maybeStartHO` 只有 3 个生产调用点，全部在 `streamBody` 同一函数体内；触发判慢有三条入口（判慢回调、每块写后、ticker），但每请求最多成功启动一次（受 `hoTried` 门闩约束，见 §7）。

---

## 2. `tryCompleteHO`：定义与全部调用点

**定义**：`internal/gateway/stream.go:1313-1378`（`streamBody` 内的闭包）。注释明确其调用边界：

```
1313|	// tryCompleteHO 只能在主事件循环、完整 writeChunk 返回后的安全边界调用。
1314|	tryCompleteHO := func() bool {
1315|		if ho == nil {
1316|			return false
1317|		}
1318|		if ho.state.Load() == 0 && sent-ho.probeOffset > hoMaxOverlap {
1319|			ho.abandon("overlap_cap")
1320|			return false
1321|		}
1322|		if ho.state.Load() != 0 || !ho.ready.Load() {
1323|			return false
1324|		}
1325|		if rec == nil || rec.failed || rec.completed || rec.have != sent || crossSource || tgt == nil {
1326|			return false
1327|		}
1328|		curKB, _ := sw.sample()
1329|		handoverOffset := rec.have
1330|		if !ho.readyFor(ho.ring, handoverOffset, curKB*1024) {
1331|			return false
1332|		}
1333|		pending, err := ho.activate(handoverOffset)
1334|		if err != nil {
1335|			ho.stopAndWait()
1336|			return false
1337|		}
```

接管线性化点（同函数内，关键行）：
```
1339|		if currentGen != nil {
1340|			closeGenStop(currentGen)
1341|			if currentGen.cancel != nil {
1342|				currentGen.cancel()
1343|			}
1344|			_ = currentGen.body.Close()
1345|			currentGen = nil
1346|		}
1348|		tgt = &ho.target
1356|		win.restart(handoverOffset)
1358|		sw.afterSwitch()
1366|		pendingHO = pending
1367|		up = ho.ch
1370|		genSeq++
1371|		gens = append(gens, &readerGen{
1372|			id: genSeq, body: ho.body.Load(), cancel: ho.cancel,
1373|			stop: make(chan struct{}), done: ho.done, ch: ho.ch,
1374|		})
1375|		currentGen = gens[len(gens)-1]
1376|		log.Printf("后台交接接管 source=%s offset=%d lead=%d", logging.SanitizeKey(tgt.c.Name), handoverOffset, ho.buffer.end()-handoverOffset)
1377|		return true
```

**全部调用点（生产，2 处，均在 `streamBody` 主事件循环）**：

| 文件:行号 | 原文关键行 | 上下文 |
|---|---|---|
| `internal/gateway/stream.go:1497` | `if tryCompleteHO() {` | 每块写后（紧跟 `:1496 maybeStartHO()`），命中即 `continue`（`:1498`） |
| `internal/gateway/stream.go:1549` | `if tryCompleteHO() {` | `case <-tick.C:` 分支（紧跟 `:1548 maybeStartHO()`），命中即 `continue`（`:1550`） |

测试引用：`internal/gateway/stream_g6_bench_test.go:25` 注释（非调用）。

**结论**：`tryCompleteHO` 只有 2 个生产调用点，均在主事件循环的安全边界；`activate` 成功（`:1333`）即视为线性化点，此后旧 generation 立即失效（`:1339-1346`）。这与计划 §3.2“cancel、候选探测成功或候选开始下载均不算接管完成”的定义存在差异——基线把 `ho.activate()` 当作接管完成点，需在 P1 抽取时显式对齐（见 §9 F-P1-3 待核）。

---

## 3. `startHandover`：定义与全部调用点

**定义**：`internal/gateway/handover.go:389-453`（包级方法 `func (g *Gateway) startHandover(...)`）

原文关键行：
```
389|// startHandover 选取一个 Preferred + RangeCap=1 的目标并发起后台 Range 探测。
390|// 任何资源/策略失败都是中性放弃，绝不阻塞旧源。
391|func (g *Gateway) startHandover(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) *handoverProbe {
392|	if !globalHandoverBudget.tryAcquire() {
393|		return nil
394|	}
395|	targets := g.switchCandidates(plan)
396|	var picked *fetchTarget
397|	var fallback *fetchTarget
398|	for i := range targets {
399|		t := targets[i]
400|		if !handoverCandidateEligible(t, cur) {
401|			continue
402|		}
...
407|		sp := g.recentProxySpeeds(t.c.ID, plan.Kind, 5)
408|		if len(sp) >= 3 && medianInt64(sp)*1000 >= maxBps(hoFloorBps, g.peerMedianBps(plan, cur, t.c.ID, nil)) {
409|			picked = &t
410|			break
411|		}
...
421|	lease, err := g.leaseFor(ctx, *picked, scheduler.KindHandover)
422|	if err != nil {
423|		globalHandoverBudget.releaseSlot()
424|		globalHandoverBudget.releaseMemory(2 * hoProbeBufferBytes)
425|		return nil
426|	}
427|	reqCtx, cancel := context.WithCancel(ctx)
428|	cand := *picked.c
429|	cand.KeepProbe = true
430|	h := &handoverProbe{
431|		g: g, plan: plan, cand: &cand, target: *picked, lease: lease,
432|		reqCtx: reqCtx, cancel: cancel, probeOffset: probeOffset, total: total,
433|		expectSHA: plan.ExpectSHA, buffer: newProbeBuffer(probeOffset),
434|		ring: newOverlapRing(probeOffset), ch: make(chan handoverChunk, 4),
435|		done: make(chan struct{}), start: time.Now(),
436|	}
437|	// 8s 只约束探测阶段；接管成功后 timer 不再生效，同一 Body 继续供数。
438|	h.timer = time.AfterFunc(hoDeadline, func() {
439|		if h.state.Load() == 0 {
440|			h.fail("probe_timeout", 0)
441|		}
442|	})
443|	peer := g.peerMedianBps(plan, cur, cand.ID, nil)
444|	if peer < hoFloorBps {
445|		peer = hoFloorBps
446|	}
447|	h.baseBps = peer / 13 * 10 // peerMedian / 1.3
448|	if h.baseBps < hoFloorBps {
449|		h.baseBps = hoFloorBps
450|	}
451|	go h.run(ctx)
452|	return h
453|}
```

相关：`handoverCandidateEligible` `handover.go:378-387`；探测 worker `handover.go:455-576`。

**全部调用点**：

- 生产调用点（**唯一 1 处**）：`internal/gateway/stream.go:1130`
  ```
  1130|		ho = g.startHandover(r.Context(), plan, tgt, sent, total, sw)
  ```
  即 `maybeStartHO` 内。全仓库 `grep -rn "startHandover"` 确认无第二处生产调用。

- 测试调用点（显式列出，共 11 处；`t.Fatal("startHandover returned nil")` 等仅提及函数名的行不计）：
  - `internal/gateway/ho_missing_a_test.go:404`
  - `internal/gateway/ho_missing_a2_test.go:162,195,261,326,406,461,502,530,574`（9 处）
  - `internal/gateway/ho_missing_b_test.go:541`

**结论**：`startHandover` 生产入口唯一，仅由 `maybeStartHO` 驱动；计划 §4 P1 抽控制器时该入口是唯一需要改接线的生产点。

---

## 4. 闭包隐式状态清单（`maybeStartHO` / `tryCompleteHO` 捕获的 `streamBody` 局部可变状态）

这是计划 §4 P1 要求“经明确状态接口访问……不直接持有闭包隐式状态”的对象。下表逐项给出**声明行**与**被读/写的原文关键行**。

| # | 变量 | 声明行 | 被 A1 闭包读/写（文件:行号 + 原文） | 性质 |
|---|---|---|---|---|
| 1 | `g`（Gateway 接收者） | 方法接收者 | `stream.go:1123 g.zeroStallHandover`；`:1130 g.startHandover(...)`；`:1357 g.streamBucket(tgt)` | 读 |
| 2 | `r`（*http.Request） | 参数 | `stream.go:1130 r.Context()`；`:1120 r.Method/r.Header.Get("Range")`（经 `blobHandoverEligible`） | 读 |
| 3 | `plan` | 参数 | `stream.go:1118 plan.ResourceKind`；`:1130 plan`；`:1353-1354 plan.Upstream/plan.Source` | 读/写 |
| 4 | `tgt`（当前 fetchTarget） | 函数内 | `stream.go:1123`(间接)；`:1130 tgt`；`:1325 tgt == nil`；`:1348 tgt = &ho.target`；`:1350 tgt.c = ho.cand` | 读/写 |
| 5 | `sent` | `stream.go:1040` | `stream.go:1126 sent`；`:1130 sent`；`:1318 sent-ho.probeOffset`；`:1325 rec.have != sent` | 读 |
| 6 | `total` | 函数内（`resp` 解析） | `stream.go:1118 total > 0`；`:1126 total`；`:1130 total` | 读 |
| 7 | `sw`（*streamWatch） | `stream.go:1110` | `stream.go:1126 sw.slowMeasured()/sw.handoverProgressAllowed(...)`；`:1328 sw.sample()`；`:1358 sw.afterSwitch()` | 读（内部状态被改） |
| 8 | `ho`（*handoverProbe） | `stream.go:1008` | `stream.go:1123 ho != nil`；`:1130 ho = ...`；`:1315 ho == nil`；`:1318/1322 ho.state.Load()`；`:1330 ho.readyFor`；`:1333 ho.activate`；`:1372-1373 ho.body/ho.cancel/ho.done/ho.ch` | 读/写 |
| 9 | `hoTried` | `stream.go:1113` | `stream.go:1123 hoTried`；`:1129 hoTried = true` | 读/写（一次性门闩） |
| 10 | `blobHandoverEligible`（闭包） | `stream.go:1116` | `stream.go:1123 !blobHandoverEligible()` | 读（调用） |
| 11 | `exhausted`（闭包） | `stream.go:808` | `stream.go:1123 exhausted()` | 读（调用） |
| 12 | `rec`（*coldRecovery） | `stream.go:925` | `stream.go:1117 rec != nil/!rec.failed/!rec.completed`；`:1325 rec.have != sent`；`:1329 handoverOffset := rec.have`；`:1360-1364 rec.meta.Mixed/LastSourceKind/LastSourceID/LastEndpointID` | 读/写 |
| 13 | `crossSource` | `stream.go:1046` | `stream.go:1325 crossSource` | 读 |
| 14 | `pendingHO` | `stream.go:1114` | `stream.go:1366 pendingHO = pending`；主循环 `:1450-1456` 消费 | 读/写 |
| 15 | `up`（chan upChunk） | `stream.go:1115` | `stream.go:1367 up = ho.ch`；主循环 `:1469` 消费 | 读/写 |
| 16 | `currentGen`（*readerGen） | `stream.go:938` | `stream.go:1339-1346 closeGenStop/cancel/body.Close/currentGen = nil`；`:1375 currentGen = gens[len(gens)-1]` | 读/写 |
| 17 | `gens`（[]*readerGen） | `stream.go:937` | `stream.go:1371 gens = append(gens, ...)` | 读/写 |
| 18 | `genSeq` | `stream.go:941` | `stream.go:1370 genSeq++`；`:1372 id: genSeq` | 读/写 |
| 19 | `win`（*sampleWindow） | `stream.go:1109` | `stream.go:1356 win.restart(handoverOffset)`；`:1357 win.bucket = g.streamBucket(tgt)` | 读/写 |
| 20 | `blobIntegrity` | `stream.go:916` | `stream.go:1117 blobIntegrity && ...`（`:919` 有 `_ = blobIntegrity` 空引用） | 读 |
| 21 | `recoveryOwned` | `stream.go:1009` | `stream.go:1117 recoveryOwned && ...` | 读 |
| 22 | `have` | 函数内（续传进度） | `stream.go:1118 have == 0` | 读 |
| 23 | `cacheable` | 函数内 | `stream.go:1119 cacheable && ...` | 读 |
| 24 | `resp`（*http.Response） | 参数/函数内 | `stream.go:1119 recoveryCacheControlForbidden(resp.Header)` | 读 |
| 25 | `pm` | 函数内 | `stream.go:1119 pm == nil` | 读 |
| 26 | `closeGenStop`（闭包） | `stream.go:942` | `stream.go:1340 closeGenStop(currentGen)` | 读（调用） |

**结论**：`maybeStartHO` / `tryCompleteHO` 并非无状态判定函数，而是直接读写至少 **26 项** `streamBody` 局部可变状态（其中 13 项为写）。计划 §4 P1 的“接口边界冻结（观测输入/控制命令/异步事件三类）”正是为消除这些隐式捕获；抽取时若不覆盖全部写项（尤其 `hoTried` / `ho` / `pendingHO` / `up` / `tgt` / `currentGen` / `gens` / `genSeq` / `win` / `rec.meta`），会退化为计划明令禁止的“复制闭包加回调”。

---

## 5. `slowMeasured` 与速度门槛谓词

### 5.1 判慢主谓词：`slowMeasured`
`internal/gateway/watch.go:133-141`
```
133|// slowMeasured 只做窗口测量：窗口覆盖满真实时长，且平均吞吐低于阈值。
134|// 与旧策略（熔断/换源次数/进度上限/giveUp）解耦，供 3.5.36 A1 触发使用。
135|func (w *streamWatch) slowMeasured() bool {
136|	sum, dur := w.windowStats()
137|	if dur < w.window {
138|		return false
139|	}
140|	return rateKB(sum, dur) < w.limitKB
141|}
```
- 窗口时长阈值 `w.window` 默认 10s（`watch.go:58-60`）；速率阈值 `w.limitKB = WatchMBps*1024`，默认 3MiB/s（`watch.go:61-63`）。
- `windowStats()` `watch.go:114-131`；`rateKB()` `watch.go:182-188`。
- A1 调用点：`stream.go:1126`（`maybeStartHO`）；旧换源路径 `slow()` `watch.go:177-180` = `switchAllowed(sent,total) && slowMeasured()`。

### 5.2 A1 进度闸门：`handoverProgressAllowed`
`internal/gateway/watch.go:167-175`
```
167|// handoverProgressAllowed 是 A1 的进度闸门：不受 switch_max/switches/gap/
168|// maxSent/giveUp 约束，但保留 minFile、sent>0 与 0.8×total 进度上限。
169|func (w *streamWatch) handoverProgressAllowed(sent, total int64) bool {
170|	// A1 不受 giveUp 约束；giveUp 只属于旧换源策略。
171|	if total < w.minFile || sent <= 0 {
172|		return false
173|	}
174|	return sent <= total/10*8+(total%10)*8/10
175|}
```
- A1 调用点：`stream.go:1126`（与 `slowMeasured()` 合取，二者都必须为真才启动探测）。

### 5.3 候选速度门槛：`speedOK`
`internal/gateway/handover.go:338-345`
```
338|// speedOK 按冻结的动态门槛判定：max(F, P/1.3, C*1.2)。
339|func (h *handoverProbe) speedOK(currentBps int64) bool {
340|	threshold := h.baseBps
341|	if c := currentBps * 12 / 10; c > threshold {
342|		threshold = c
343|	}
344|	return h.speedBps.Load() >= threshold && h.bytes.Load() >= hoMinSpeedSample
345|}
```
- `baseBps` 在 `startHandover` 计算：`handover.go:443-450`，`peer = max(peerMedianBps, hoFloorBps)`，`baseBps = max(peer/13*10, hoFloorBps)`。
- `hoFloorBps = 1<<20`（1MiB/s）`handover.go:38`；`hoMinSpeedSample = 512<<10` `handover.go:35`。
- 调用点：`handover.go:360`（`readyFor` 内）。

### 5.4 就绪判定合并：`readyFor`
`internal/gateway/handover.go:347-361`
```
347|func (h *handoverProbe) readyFor(ring *overlapRing, handoverOffset int64, currentBps int64) bool {
348|	if !h.ready.Load() || h.state.Load() != 0 {
349|		return false
350|	}
351|	if handoverOffset-h.probeOffset > hoMaxOverlap {
352|		return false
353|	}
354|	if h.buffer.end() < handoverOffset+hoLeadBytes {
355|		return false
356|	}
357|	if !h.verifyOverlap(ring, handoverOffset) {
358|		return false
359|	}
360|	return h.speedOK(currentBps)
361|}
```
- 调用点：`stream.go:1330`（`tryCompleteHO`），传入 `curKB*1024`（`stream.go:1328` `sw.sample()`）。

### 5.5 worker 侧 `ready` 置位（注意：与 `speedOK` 不同门槛）
`internal/gateway/handover.go:550-552`
```
550|		if h.speedBps.Load() >= h.baseBps && off >= hoMinSpeedSample && h.buffer.end() >= h.probeOffset+hoLeadBytes {
551|			h.ready.Store(true)
552|		}
```
- 此处只用 `baseBps`，**不含 `C*1.2` 动态项**；`C*1.2` 只在完成路径 `readyFor→speedOK` 生效。二者是两道门槛，不可混为一谈（见 §9 F-P2-1）。

### 5.6 启动阶段的候选样本门槛（与 `speedOK` 的字节样本门槛是两套）
`internal/gateway/handover.go:406-411`
```
406|		// 有新鲜完整样本且达标的候选优先；被豁免的无样本候选排在其后。
407|		sp := g.recentProxySpeeds(t.c.ID, plan.Kind, 5)
408|		if len(sp) >= 3 && medianInt64(sp)*1000 >= maxBps(hoFloorBps, g.peerMedianBps(plan, cur, t.c.ID, nil)) {
409|			picked = &t
410|			break
411|		}
```
- 这是**选择候选**时的“至少 3 条历史样本”门槛；`speedOK` 的 `hoMinSpeedSample` 是**探测中累计字节**门槛。计划 §3.2 把两者并列为“样本达标”，P1 抽取须分别保留（见 §9 F-P2-2）。

### 5.7 旧换源路径的动态门槛（非 A1，仅作对照，勿混用）
`internal/gateway/watch.go:260-278` `dynamicThresholdBps(pBps,cBps)` = `max(F, P/1.3, C*1.2)`；用于 `trySwitchWithSpeed` `watch.go:448-455`。A1 的 `speedOK` 用 `peerMedian/1.3`（`handover.go:447`）作 `baseBps`，C*1.2 现场算（`handover.go:341`）——口径同源但实现独立。

---

## 6. 候选探测校验逐项

### 6.1 `Preferred`
- `internal/gateway/handover.go:378-387` `handoverCandidateEligible`：
  ```
  380|	if t.c == nil || !t.c.Preferred || t.c.RangeCap != 1 || sourceIDFor(t) == 0 {
  381|		return false
  382|	}
  383|	if cur != nil && sourceIDFor(t) == sourceIDFor(*cur) {
  384|		return false
  385|	}
  ```
- 调用点：`handover.go:400`（`startHandover` 选候选）。
- 旧换源路径同样检查：`watch.go:401`（`skipReason`）、`watch.go:432`（`trySwitchWithSpeed`）。
- **验证状态：VERIFIED**。

### 6.2 `RangeCap`
- `internal/gateway/handover.go:380` `t.c.RangeCap != 1` → 排除（同上原文）。
- 统一资格过滤落点：`internal/gateway/watch.go:327-354` `switchCandidates`，关键行：
  ```
  348|		if t.c == nil || t.c.RangeCap != 1 {
  349|			continue
  350|		}
  ```
- `startHandover` 经 `g.switchCandidates(plan)`（`handover.go:395`）取得已过滤列表。
- **验证状态：VERIFIED**。

### 6.3 `Content-Range`
`internal/gateway/handover.go:585-626` `validateHandoverResponse`（全部硬校验）：
```
587|func validateHandoverResponse(resp *http.Response, probeOffset, total int64, expectSHA string) bool {
588|	if resp == nil || resp.StatusCode != http.StatusPartialContent {
589|		return false
590|	}
591|	cr := resp.Header.Values("Content-Range")
592|	if len(cr) != 1 {
593|		return false
594|	}
595|	var start, end, size int64
596|	if _, err := fmt.Sscanf(cr[0], "bytes %d-%d/%d", &start, &end, &size); err != nil {
597|		return false
598|	}
599|	if start != probeOffset || end != total-1 || size != total {
600|		return false
601|	}
602|	// Sscanf 不要求吃完整串；用重建字符串拒绝尾随/逗号多值等歧义头。
603|	if cr[0] != fmt.Sprintf("bytes %d-%d/%d", start, end, size) {
604|		return false
605|	}
606|	cl := resp.Header.Values("Content-Length")
607|	if len(cl) > 1 || resp.ContentLength != total-probeOffset {
608|		return false
609|	}
```
- 其余校验：`Content-Encoding` 非空且非 identity 拒绝（`:610-612`）、多值拒绝（`:613-615`）、`multipart/` 拒绝（`:616-618`）、`Cache-Control/Pragma` 含 `private`/`no-store` 拒绝（`:619-624`）。
- 调用点：`handover.go:493`（`run()` 内，探测响应头一到即校验）：
  ```
  493|	if !validateHandoverResponse(resp, h.probeOffset, h.total, h.expectSHA) {
  ```
- **验证状态：VERIFIED**（单值、严格格式、起点=probeOffset、终点=total-1、总长=total、无尾随歧义）。

### 6.4 `Docker-Content-Digest`
- `internal/gateway/handover.go:625` `return validateBlobDigest(resp.Header.Values("Docker-Content-Digest"), expectSHA)`。
- `internal/gateway/handover.go:628-645` 严格校验：
  ```
  629|func validateBlobDigest(values []string, expectSHA string) bool {
  630|	if len(values) != 1 || expectSHA == "" {
  631|		return false
  632|	}
  633|	v := strings.TrimSpace(values[0])
  634|	if !strings.HasPrefix(v, "sha256:") {
  635|		return false
  636|	}
  637|	hexpart := strings.TrimPrefix(v, "sha256:")
  638|	if len(hexpart) != 64 {
  639|		return false
  640|	}
  641|	if _, err := hex.DecodeString(hexpart); err != nil {
  642|		return false
  643|	}
  644|	want := strings.TrimPrefix(strings.ToLower(expectSHA), "sha256:")
  645|	return strings.EqualFold(hexpart, want)
  646|}
  ```
- 语义：缺失/重复/非 sha256/长度非 64/非 hex/与 `ExpectSHA` 不符一律拒绝。
- **验证状态：VERIFIED**。

### 6.5 `hoMaxOverlap`
- 定义 `internal/gateway/handover.go:40`：
  ```
  40|	hoMaxOverlap       = hoProbeBufferBytes - hoLeadBytes // 3.5 MiB
  ```
  （`hoProbeBufferBytes = 4<<20` `:30`，`hoLeadBytes = 512<<10` `:34`）
- 三处强制：
  - `handover.go:324`（`verifyOverlap`）：`if n < 0 || n > hoMaxOverlap { return false }`
  - `handover.go:351`（`readyFor`）：`if handoverOffset-h.probeOffset > hoMaxOverlap { return false }`
  - `stream.go:1318`（`tryCompleteHO`）：`if ho.state.Load() == 0 && sent-ho.probeOffset > hoMaxOverlap { ho.abandon("overlap_cap"); return false }`
- **验证状态：VERIFIED**（三处一致，均为严格上限）。

### 6.6 `speedOK`
- 定义 `handover.go:339-345`（见 §5.3）；调用点 `handover.go:360`（`readyFor`）。
- 测试覆盖：`handover_named_test.go:211/220/229`（0 / hoFloorBps/100 / hoFloorBps）。
- **验证状态：VERIFIED**。

### 6.7 准入闭包 `blobHandoverEligible`（补充）
`internal/gateway/stream.go:1116-1121`
```
1116|	blobHandoverEligible := func() bool {
1117|		return blobIntegrity && recoveryOwned && rec != nil && !rec.failed && !rec.completed &&
1118|			plan.ResourceKind == adapter.ResourceBlob && have == 0 && total > 0 &&
1119|			cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil &&
1120|			!g.lowDisk() && r.Method == http.MethodGet && r.Header.Get("Range") == ""
1121|	}
```
- 要求 `have == 0`、`rec` 健康、blob、可缓存、无 `Range` 头、GET、非低盘。
- **验证状态：VERIFIED**。

---

## 7. A1 重试预算 / 冷却

计划 §3.2 第 112、114、119 行反复要求“预算耗尽判定沿用现行 A1 重试预算/冷却，不另设无限重试”“候选建连失败：按原预算决定是否再探测”。对基线逐项取证如下：

| 机制 | 文件:行号 | 原文关键行 | 性质 |
|---|---|---|---|
| 每请求一次性门闩 `hoTried` | `stream.go:1113,1123,1129` | `1129|		hoTried = true` | 每个 `streamBody` 只调一次 `startHandover`；失败后**无重探循环** |
| 全局探测并发/内存预算 | `handover.go:49-83` | `60|	if b.slots >= hoMaxProbes || b.bytes+2*hoProbeBufferBytes > hoGlobalBudget {` | `hoMaxProbes=4` `handover.go:33`；`hoGlobalBudget=32<<20` `:32`；全局非每请求 |
| 预算获取 | `handover.go:392`（`startHandover`） | `392|	if !globalHandoverBudget.tryAcquire() { return nil }` | 拿不到即中性放弃，不排队 |
| KindHandover 租约 | `handover.go:421` | `421|	lease, err := g.leaseFor(ctx, *picked, scheduler.KindHandover)` | 调度层名额，非重试计数 |
| 请求级预算耗尽 `exhausted()` | `stream.go:808-811` | `810|		return sc != nil && sc.Exhausted()` | 来自 `unified.Scope`，非 A1 专属 |
| `Scope.Exhausted()` 实现 | `internal/unified/scope.go:252-255` | `253|func (s *Scope) Exhausted() bool { return s != nil && s.exhausted.Load() != 0 }` | R/P 账本耗尽标志 |
| 失败冷却传递 | `handover.go:294-295` | `294|	h.g.reportSource(planSched(h.plan), tgt, false, time.Since(h.start),`<br>`295|		scheduler.Hint{Code: code, Mode: "handover_probe", RetryAfter: h.retryAfter})` | `reportSource` → `g.sched.ReportOutcome`（`parallel.go:1021`） |
| `Retry-After` 解析 | `handover.go:497-499`、`gateway.go:2586-2605` | `498|			h.retryAfter = retryAfterHeader(resp.Header)` | 429 时记录，经 Hint 进调度冷却 |
| 探测超时 / TTFB 预算 | `handover.go:36-37,438-442,476-483` | `438|	h.timer = time.AfterFunc(hoDeadline, ...)` | `hoDeadline=8s`、`hoTTFB=3s` |

**结论（关键）**：
- 基线中存在的是**组合机制**：`hoTried` 一次性门闩 + 全局探测预算（`hoMaxProbes=4` / 32MiB）+ 调度租约 + `unified.Scope` 请求级预算 + `Retry-After` 经 `reportSource` 传递的源冷却。
- **不存在**一个名为“A1 重试预算”的、可按次数重试并带退避/冷却的独立实现；`grep -rn -i "handover.*retry|retry.*handover|hoRetry|handover.*budget|handover.*cool"` 在 `.go`/`.yaml` 中仅命中测试名与上述预算变量，无独立 A1 重试/冷却配置或循环。
- 因此计划 §3.2“候选建连失败：按原预算决定是否再探测”在基线中**没有对应的重探代码路径**：`maybeStartHO` 被 `hoTried` 锁死后，本次请求不会再发起第二次 A1 探测。
- **“存在独立 A1 重试预算/冷却机制”这一命题：NOT_VERIFIED**（仅有上述组合机制可验证；作为独立机制无法从基线代码证实）。

---

## 8. `qualifyRecovery`：定义与全部调用点

**定义**：`internal/gateway/blob_recovery.go:53-106`

原文关键行：
```
53|// qualifyRecovery 只从真实请求路径与 Plan 取资格：重新解析当前路径，逐项比对
54|// 私有 claim、导出字段与 Plan。任意不符返回 ok=false，绝不进入恢复。
57|func (g *Gateway) qualifyRecovery(r *http.Request, plan *adapter.Plan) (recoveryQualified, bool) {
59|	if g == nil || g.regAd == nil || r == nil || plan == nil {
60|		return q, false
61|	}
62|	if r.Method != http.MethodGet || r.Header.Get("Range") != "" {
63|		return q, false
64|	}
65|	if !v2auth.IsRegistryRequest(r.Context()) {
66|		return q, false
67|	}
68|	parsed, err := g.regAd.ParsePath(r.URL.Path)
69|	if err != nil || parsed.Kind != registryadapter.KindBlob {
70|		return q, false
71|	}
72|	claimHost, claimRepo, claimDigest, ok := parsed.BlobClaim()
73|	if !ok || claimHost == "" || claimRepo == "" || claimDigest == "" {
74|		return q, false
75|	}
77|	if parsed.Host != claimHost || parsed.Name != claimRepo || parsed.Ref != claimDigest {
78|		return q, false
79|	}
81|	if !plan.Registry || plan.ResourceKind != adapter.ResourceBlob ||
82|		!plan.Immutable || !plan.Cacheable || plan.NoStore {
83|		return q, false
84|	}
85|	if plan.Repo != claimRepo || plan.Ref != claimDigest {
86|		return q, false
87|	}
88|	sha := strings.TrimPrefix(claimDigest, "sha256:")
89|	if !validRecoverySha(sha) || !strings.EqualFold(plan.ExpectSHA, sha) {
90|		return q, false
91|	}
92|	maxBytes := g.limitFor(plan)
93|	if maxBytes <= 0 {
94|		return q, false
95|	}
96|	q = recoveryQualified{
97|		cacheKey: plan.CacheKey,
98|		identity: cache.RecoveryIdentityFor(plan.CacheKey, claimHost, claimRepo, claimDigest),
...
103|		maxBytes: maxBytes,
104|	}
105|	return q, true
106|}
```
- `validRecoverySha` `blob_recovery.go:108-114`（64 位 hex）；`recoveryQualified` 结构 `blob_recovery.go:42-51`（含 `maxBytes`）。

**全部生产调用点（3 处）**：

| 文件:行号 | 原文关键行 | 用途 |
|---|---|---|
| `internal/gateway/stream.go:962` | `if q, qok := g.qualifyRecovery(r, plan); qok && total <= q.maxBytes {` | `streamBody` 冷恢复建会话（`:961-1005`） |
| `internal/gateway/parallel.go:60` | `_, ok := g.qualifyRecovery(r, plan)` | `seamlessHandoverCandidate` 让行判定 |
| `internal/gateway/blob_recovery.go:763` | `q, ok := g.qualifyRecovery(r, plan)` | 恢复模块内部调用 |

**测试调用点**（`grep -rn "qualifyRecovery" --include=*.go .` 共 35 行命中：1 处定义 + 3 处生产调用 + 27 处测试调用 + 4 处注释；以下逐行列出 27 处测试调用）：
- `blob_recovery_performance_test.go:83,111,153,208,273,326,374`
- `blob_recovery_progress_test.go:38`
- `gateway_3530_h2_test.go:101`
- `gateway_3530_recover_test.go:69,252`
- `gateway_3530_test.go:80,86,91,97,265,530,931`
- `recovery_leak_3530_test.go:71`
- `recovery_preserve_test.go:99,276`
- `recovery_stream_test.go:45,130`
- `ho_missing_c2_test.go:102,569`
- `ho_missing_c1_test.go:130`
- `seamless_parallel_test.go:27`
- `parallel.go:67`（`tryParallel` 经 `seamlessHandoverCandidate` 间接调用，见上）

**与 A1 的关系**：`seamlessHandoverCandidate`（`parallel.go:51-62`）复用本函数：
```
56|func (g *Gateway) seamlessHandoverCandidate(r *http.Request, plan *adapter.Plan) bool {
57|	if g == nil || !g.zeroStallHandover {
58|		return false
59|	}
60|	_, ok := g.qualifyRecovery(r, plan)
61|	return ok
62|}
```
`tryParallel` 入口 `parallel.go:67-69`：`if g.seamlessHandoverCandidate(r, plan) { return false }` —— 计划 §2 所述“最小分流”即在开关开启且资格通过时让行单流 A1。

**验证状态：VERIFIED**（定义、生产调用点、测试调用点均已逐行核对）。

---

## 9. 差距 / 风险发现（供 P1 抽取与计划对齐）

| 编号 | 级别 | 发现 | 依据 |
|---|---|---|---|
| F-P1-1 | P1 | 计划反复引用“现行 A1 重试预算/冷却”，但基线无独立 A1 重试/冷却实现；只有 `hoTried` 一次性门闩 + 全局探测预算 + 租约 + `unified.Scope` 预算 + `Retry-After` 冷却的组合。计划“候选建连失败按原预算再探测”无对应重探路径。 | §7 全表；`stream.go:1113,1129`；`handover.go:392,421,294-295` |
| F-P1-2 | P1 | 闭包隐式状态面广（26 项，其中 13 项写）。P1 抽取控制器若遗漏任一写项（尤其 `hoTried`/`ho`/`pendingHO`/`up`/`tgt`/`currentGen`/`gens`/`genSeq`/`win`/`rec.meta`），即退化为计划禁止的“复制闭包加回调”。 | §4 全表；`stream.go:1112-1378` |
| F-P1-3 | P1 | 计划 §3.2 定义线性化点为“旧代全部写入停止、前沿固定、恢复会话与双前沿一致性确认”；基线把 `ho.activate()`（`stream.go:1333`）当作接管完成点，随后才 invalidate 旧 generation（`:1339-1346`）。二者定义不同，P1 抽取时需显式裁定是否等价。 | `stream.go:1333,1339-1346`；计划 `docs/...:107` |
| F-P2-1 | P2 | worker 的 `ready` 置位用 `baseBps` 门槛（`handover.go:550`），完成路径 `readyFor→speedOK` 用 `C*1.2` 动态门槛（`handover.go:341,360`）。两道门槛并存，勿合并为单一判定。 | §5.3 / §5.5 |
| F-P2-2 | P2 | 候选选择用“≥3 条历史样本”（`handover.go:407-408`），`speedOK` 用“累计字节 ≥ hoMinSpeedSample”（`handover.go:344`）。计划并列称“样本达标”，P1 须分别保留两套门槛。 | §5.4 / §5.6 |
| F-P2-3 | P2 | `blobIntegrity` 在 `stream.go:919` 有 `_ = blobIntegrity` 空引用，但 `blobHandoverEligible`（`:1117`）确实读取它；非缺陷，仅记录以免抽取时误删。 | `stream.go:919,1117` |

---

## 10. P0 / P1 / P2 计数

**计数口径**：按本报告发现的问题/差距分级统计（`P0`=阻断性/与冻结声明直接矛盾且必须先行解决；`P1`=重要缺口，P1 抽取前须澄清；`P2`=一般说明/需保留的语义细节）。`VERIFIED` 的证据项不计入缺陷数。

| 级别 | 数量 | 明细 |
|---|---|---|
| **P0** | **0** | 无。基线 A1 定义与调用点自洽，未发现阻断性矛盾。 |
| **P1** | **3** | F-P1-1（A1 重试预算/冷却无独立实现）、F-P1-2（闭包隐式状态 26 项）、F-P1-3（线性化点定义差异） |
| **P2** | **3** | F-P2-1（两道速度门槛并存）、F-P2-2（两套样本门槛）、F-P2-3（`blobIntegrity` 空引用记录） |

**取证完整性**：任务要求的 6 组证据项（定义与调用点×3、闭包隐式状态、速度门槛谓词、候选探测校验×6、A1 重试预算冷却、`qualifyRecovery`）已全部给出文件行号与原文关键行；唯一标 `NOT_VERIFIED` 的是“独立 A1 重试预算/冷却机制”这一命题（§7），其余均为 `VERIFIED`。

---

（报告完）
