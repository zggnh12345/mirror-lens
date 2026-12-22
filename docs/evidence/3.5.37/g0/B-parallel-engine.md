# G0 取证 B：并行引擎（tryParallel / 第 0 段 / parChunk / 顺序交付 / 配置解析 / 段完成通知）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`
- 基线：`7fe8d62beb98496f0a3fee77350da617a151286d`（`git status --porcelain` 为空，工作树干净）
- 对照计划：`docs/3.5.37-parallel-handover-remediation-plan.md`（R2.8）
- 取证方式：全文静态只读（read_file / search_files / rev-parse / status）。**未修改仓库、未提交、未运行长测试或 go test/-race**；涉及运行期行为均标 `NOT_VERIFIED`。

---

## 1. tryParallel 入口与 seamlessHandoverCandidate 让行谓词

### 1.1 冷路径调用点（fillStream）

- `internal/gateway/stream.go:178-182`
  - `178| // 有可信摘要且多台源支持 Range 时走分片并行；`
  - `179| // 前提不成立就不写任何字节，继续单流。`
  - `180| if pm == nil && prev == nil && g.tryParallel(w, r, plan) {`
  - `181|     return`
  - `182| }`
  - 说明：`tryParallel` 是 fillStream 冷路径最早进入的下载引擎；返回 `true` 表示已接管并可能已写出字节。

### 1.2 让行谓词（3.5.36 最小分流）

- `internal/gateway/parallel.go:51-62`
  - `51| // seamlessHandoverCandidate 判断本次冷请求是否应让行单流无停顿交接（A1）。`
  - `52| // 复用冷恢复资格 qualifyRecovery：开关开启且资格通过，说明单流路径后续`
  - `53| // blobHandoverEligible 必然成立（recoveryOwned 由 qualifyRecovery 保证、`
  - `54| // pm==nil/prev==nil/have==0 由 fillStream 调用点保证）。彻底方案见`
  - `55| // docs/3.5.37-parallel-handover-remediation-plan.md；此处只做最小分流。`
  - `56| func (g *Gateway) seamlessHandoverCandidate(r *http.Request, plan *adapter.Plan) bool {`
  - `57|     if g == nil || !g.zeroStallHandover {`
  - `58|         return false`
  - `59|     }`
  - `60|     _, ok := g.qualifyRecovery(r, plan)`
  - `61|     return ok`
  - `62| }`
- `internal/gateway/gateway.go:105` `105| zeroStallHandover  bool                                       // 3.5.36 Blob 零停顿交接内部测试开关（默认 false）`
- `internal/gateway/gateway.go:360` `360| zeroStallHandover: o.ZeroStallBlobHandoverEnabled,`
- `main.go:447-448`
  - `447| // 设置页「分片并行 → 无感换源」；默认 false，保存后需重启生效。`
  - `448| ZeroStallBlobHandoverEnabled: cfg.Parallel.SeamlessSwitch,`
- `internal/gateway/blob_recovery.go:57-106` `qualifyRecovery` 资格要点：
  - `57| func (g *Gateway) qualifyRecovery(r *http.Request, plan *adapter.Plan) (recoveryQualified, bool) {`
  - `62| if r.Method != http.MethodGet || r.Header.Get("Range") != "" {`
  - `65| if !v2auth.IsRegistryRequest(r.Context()) {`
  - `68| parsed, err := g.regAd.ParsePath(r.URL.Path)`
  - `69| if err != nil || parsed.Kind != registryadapter.KindBlob {`
  - `72| claimHost, claimRepo, claimDigest, ok := parsed.BlobClaim()`
  - `81| if !plan.Registry || plan.ResourceKind != adapter.ResourceBlob ||`
  - `82|     !plan.Immutable || !plan.Cacheable || plan.NoStore {`
  - `89| if !validRecoverySha(sha) || !strings.EqualFold(plan.ExpectSHA, sha) {`
  - `92| maxBytes := g.limitFor(plan)` / `93| if maxBytes <= 0 {`
- `internal/gateway/stream.go:1116-1131` 单流 A1 资格与触发（证明交接仅在单流路径评估）：
  - `1116| blobHandoverEligible := func() bool {`
  - `1117|     return blobIntegrity && recoveryOwned && rec != nil && !rec.failed && !rec.completed &&`
  - `1118|         plan.ResourceKind == adapter.ResourceBlob && have == 0 && total > 0 &&`
  - `1119|         cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil &&`
  - `1120|         !g.lowDisk() && r.Method == http.MethodGet && r.Header.Get("Range") == ""`
  - `1123| if !g.zeroStallHandover || hoTried || ho != nil || !blobHandoverEligible() || exhausted() {`
  - `1130| ho = g.startHandover(r.Context(), plan, tgt, sent, total, sw)`
- `internal/gateway/seamless_parallel_test.go:11-13,31-48,50-62` 单测静态确认让行语义：
  - `11| // 最小推平（3.5.36）：seamless_switch 开启且请求通过 qualifyRecovery 时，`
  - `12| // 冷路径必须让行单流 A1（不进 tryParallel），否则并行模式下永不评估交接。`
  - `37| // 开关开：让行单流交接，且 tryParallel 一字节不写。`
  - `43| if g.tryParallel(rec, r, plan) {` / `46| if rec.Body.Len() != 0 {`
  - `50| // 客户端 Range：资格失效，恢复并行（谓词不成立）。`
  - `57| // Plan 被篡改：资格失效。`
  - 注：仅静态读取测试源码，**未执行该测试** → 运行结果 `NOT_VERIFIED`。

### 1.3 tryParallel 准入与回退链

- `internal/gateway/parallel.go:64-79`
  - `64| // tryParallel 返回 true 表示已接管（可能已写出字节）；`
  - `65| // false 表示什么都没写，调用方继续单流。`
  - `66| func (g *Gateway) tryParallel(w http.ResponseWriter, r *http.Request, plan *adapter.Plan) bool {`
  - `67|     if g.seamlessHandoverCandidate(r, plan) {`
  - `68|         return false`
  - `69|     }`
  - `70|     if !g.par.Enabled || g.par.Workers < 2 || g.par.ChunkSize <= 0 {`
  - `71|         return false`
  - `74|     if plan.ExpectSHA == "" || !plan.Stream || !plan.Cacheable || g.lowDisk() || r.Header.Get("Range") != "" {`
  - `77|     if _, ok := g.cache.ReadPartial(plan.CacheKey); ok {`
- `internal/gateway/parallel.go:80-103` 目标/负缓存预检：
  - `80| targets := g.parallelTargets(plan)` / `81| if g.parTargets != nil {` / `82|     targets = g.parTargets(plan)` / `84| if len(targets) < 2 {`
  - `91| possible := 0` / `93| if !g.rangeKnownOff(t) {` / `100| if possible < 2 {`
- `internal/gateway/parallel.go:105-119` 共享预检、镜像优先、尺寸下限、源数下限：
  - `106| srcs, total := g.parPreflightShared(ctx, plan, targets, 0)`
  - `110| preferMirrors(srcs, plan.Upstream.String())`（定义 `36-43`，注释 `34-35`：官方源排最后，避免第 0 段直通卡死）
  - `112| if total > 0 && total < g.par.MinSize {`
  - `113|     g.decline(fmt.Sprintf("文件 %d 字节小于分片下限 %d", total, g.par.MinSize))`
  - `116| if len(srcs) < 2 {`
- `internal/gateway/parallel.go:123-163` 星标源偏好与单文件上限：`140| if !g.starTooSlow(plan, t.c) {` / `160| if total > g.limitFor(plan) {`
- `internal/gateway/parallel.go:165-190` 分段与 RangeWork 准入：
  - `165| chunk := g.par.ChunkSize` / `166| if chunk > total/2 {` / `169| if chunk < 256<<10 {` / `172| n := int((total + chunk - 1) / chunk)`
  - `173| // 段数封顶：再大的对象也最多切 256 段。…` / `176| for n > 256 {`
  - `182| keep, admitted := rangeAdmit(ctx, len(srcs), n)` / `183| if !admitted {` / `185| g.parFalls.Add(1)`
- `internal/gateway/parallel.go:192-209` 先开 `.part` 再写响应头：
  - `193| if err := g.cache.ResetPartial(plan.CacheKey); err != nil {` / `198| endFill := g.cache.BeginFill(plan.CacheKey)` / `200| part, err := g.cache.OpenPartial(plan.CacheKey)` / `206| drop := func() {`
- 计划对应：`docs/3.5.37-parallel-handover-remediation-plan.md:18-19,24-26,30-31,202-203`
  - `18| - 并行填充 tryParallel（internal/gateway/stream.go fillStream 冷路径最先进入，`
  - `24| - 并行路径从不调用 A1；并行一旦发响应头并写入第 0 段，失败只能断连中止，`
  - `26|   并行模式（默认 min_size_mb=8、大 Blob）下永不触发接管（R0.8 block1 实测）。`
  - `202| **新控制器完整接管原职责后**才删除 seamlessHandoverCandidate`
  - `203| 让行谓词（parallel.go:56-69），否则会出现开关开、并行启动、交接无执行路径。`

---

## 2. 第 0 段直写路径（边读边写客户端 + 写 `.part`）

- `internal/gateway/parallel.go:237-245` 尾部扣留决定直写上限：
  - `237| // 尾部扣留：最后 hold 字节先不给客户端，整份哈希对上才放出去。`
  - `241| hold := int64(0)` / `242| if g.par.TailVerify {` / `243|     hold = tailHold(total)` / `245| flushUntil := total - hold`
  - `575-586` `tailHold`：`581| h := total / 8` / `582| if h > 1<<20 {` / `583|     h = 1 << 20`
- `internal/gateway/parallel.go:247-277` 第 0 段长度与独立 Range 请求：
  - `247| firstLen := chunk` / `248| if n == 1 {` / `249|     firstLen = total`
  - `251| l0, lerr := g.leaseFor(ctx, srcs[0].t, scheduler.KindNormal)`
  - `257| resp0, err := g.rangeReq(ctx, plan, srcs[0].t.u, 0, firstLen-1, sourceIDFor(srcs[0].t), logicalHostFor(srcs[0].t, plan))`
  - `264| if resp0, err = wrapLease(resp0, l0); err != nil {`
  - `271| if start, _, tot, perr := parseContentRange(resp0.Header.Get("Content-Range")); resp0.StatusCode != http.StatusPartialContent ||`
  - `272|     perr != nil || start != 0 || tot != total {`
- `internal/gateway/parallel.go:279-305` 承诺点、响应头与任务包装：
  - `279| // 从这里开始就是承诺了：响应头一旦写出，失败只能断开连接。`
  - `290| h.Set("Content-Length", strconv.FormatInt(total, 10))` / `291| h.Set("X-ML-Cache", "MISS")`
  - `292| h.Set("X-ML-Parallel", fmt.Sprintf("%d 段 / %d 源 / %d 并发", n, len(srcs), g.par.Workers))`
  - `294| w.WriteHeader(http.StatusOK)` / `295| flusher, _ := w.(http.Flusher)`
  - `298| task := g.tasks.start(plan.Kind, planLabel(plan), "parallel", total, parNames(srcs))`
  - `302| out := io.Writer(w)` / `304| out = &taskWriter{ResponseWriter: w, t: task}`
- `internal/gateway/parallel.go:321-322` 动态派活起始偏移：
  - `321| var next atomic.Int64` / `322| next.Store(1) // 第 0 段已经由 srcs[0] 直通给客户端`
- `internal/gateway/parallel.go:396-451` **第 0 段直写主循环**（关键原文）：
  - `396| buf := make([]byte, 64<<10)`
  - `397| var got int64`
  - `398| for got < firstLen {`
  - `399|     nr, rerr := resp0.Body.Read(buf)`
  - `400|     if nr > 0 {`
  - `401|         wn := int64(nr)`
  - `402|         if avail := flushUntil - got; avail < wn {`
  - `403|             wn = avail`
  - `404|         }`
  - `405|         if wn > 0 {`
  - `406|             if _, werr := out.Write(buf[:wn]); werr != nil {`
  - `411|                 lastOut.Store(time.Now().UnixNano())`
  - `412|                 if flusher != nil {` / `413|                     flusher.Flush()`
  - `416|             if _, werr := part.WriteAt(buf[:nr], got); werr != nil {`
  - `419|                 log.Printf("并行填充：写 .part 失败，断开: %v", logging.SafeErr(werr))`
  - `422|             got += int64(nr)`
  - `423|             if flusher != nil {` / `424|                 flusher.Flush()`
  - `427|         if rerr == io.EOF {` / `430|         if rerr != nil {`
  - `441| resp0.Body.Close()`
  - `442| if got != firstLen {` / `448| log.Printf("并行填充：第 0 段长度不符，期望 %d 实得 %d", firstLen, got)`
  - `451| atomic.AddInt32(&stats[0].ok, 1)`
  - 关键语义：`out.Write` 受 `flushUntil` 截断（尾部扣留），`part.WriteAt(buf[:nr], got)` 写满 `nr` 字节且按绝对偏移写入；`got` 仅在写盘成功后推进；`lastOut` 只在 `out.Write` 成功后更新。
- 计划对应：`docs/3.5.37-parallel-handover-remediation-plan.md:73,81,164,166`
  - `73| …与现第 0 段边读边写语义一致（parallel.go:398-425，64KiB 缓冲读取后立即写客户端并落 .part）`
  - `81| …Owner 字节改经交付循环走既有顺序语义，块粒度与缓冲不变，TTFB 由 T18/G6 守住`
  - `164| 现状（迁移起点）：tryParallel 第 0 段由独立请求直通客户端（parallel.go:398 起读 resp0 边写边落 .part）`
  - `166| 1. **第 0 段归属（段/块分离）**：第 0 段即初始 Frontier Owner 的供数网络段…`

---

## 3. parChunk 与 NewOffsetWriter 并发写

### 3.1 Worker 池与动态派活

- `internal/gateway/parallel.go:313-326`
  - `313| dones := make([]chan error, n)`
  - `316| stats := make([]parStat, len(srcs))`
  - `321| var next atomic.Int64` / `322| next.Store(1) // 第 0 段已经由 srcs[0] 直通给客户端`
  - `323| for i := 1; i < n; i++ {` / `324|     dones[i] = make(chan error, 1)`
  - `326| busy := make([]atomic.Int32, len(srcs))`
- `internal/gateway/parallel.go:327-361` `pick()`：
  - `327| pick := func() int {`
  - `332| if j > 0 && srcs[j].t.u.String() == plan.Upstream.String() {` / `333|     continue`（官方源派活阶段跳过，仅兜底）
  - `335| bz, fl := busy[j].Load(), atomic.LoadInt32(&stats[j].fail)`
  - `345| if busy[best].Load() == 0 {` / `354| if sourceSpeed(stats, j) > vb*2 {` / `355|     return j`
- `internal/gateway/parallel.go:362-394` **并发 Worker 循环**：
  - `362| var wg sync.WaitGroup`
  - `365| abort := func() {` / `366| cancel()` / `367| wg.Wait()` / `368| drop()`
  - `370| for w := 0; w < g.par.Workers; w++ {`
  - `372| go func() {`
  - `375| i := int(next.Add(1)) - 1`
  - `376| if i >= n || ctx.Err() != nil {`
  - `379| off := int64(i) * chunk` / `380| length := chunk` / `381| if off+length > total {` / `382|     length = total - off`
  - `384| si := pick()` / `385| busy[si].Add(1)`
  - `386| err := g.parChunk(ctx, plan, srcs[si], srcs, si, off, length, total, part, stats, task)`
  - `387| busy[si].Add(-1)` / `388| dones[i] <- err` / `389| if err != nil {` / `390|     return`
  - 关键事实：所有 Worker 共享同一个 `*os.File part`（`200| part, err := g.cache.OpenPartial(plan.CacheKey)`），无显式文件锁，靠按段互斥偏移写避免覆盖。

### 3.2 parChunk 与 NewOffsetWriter

- `internal/gateway/parallel.go:1024-1047` 函数签名与换源顺序：
  - `1024| // parChunk 取一段写进 .part。顺序是：分到的源 → 其它参与分片的镜像源 → 官方源。`
  - `1027| func (g *Gateway) parChunk(ctx context.Context, plan *adapter.Plan, src parSource, srcs []parSource, idx int,`
  - `1028|     off, length, total int64, part *os.File, stats []parStat, task *liveTask) error {`
  - `1036| atts := []attempt{{u: src.t.u, idx: idx, blame: true, sourceID: sourceIDFor(src.t), logicalHost: logicalHostFor(src.t, plan)}}`
  - `1040| if j == idx || srcs[j].t.u.String() == src.t.u.String() || srcs[j].t.u.String() == plan.Upstream.String() {`
  - `1045| if src.t.u.String() != plan.Upstream.String() {` / `1046|     atts = append(atts, attempt{u: plan.Upstream, idx: -1, logicalHost: plan.LogicalHost})`
- `internal/gateway/parallel.go:1050-1129` 并发名额与 206/Content-Range 校验：
  - `1057| cl, aerr = g.openChunkLease(ctx, srcs[a.idx].t)`
  - `1075| actx, acancel := context.WithCancel(ctx)`
  - `1077| if !cl.bindAttempt(actx, acancel) {`
  - `1084| resp, err := g.rangeReq(actx, plan, a.u, off, off+length-1, a.sourceID, a.logicalHost)`
  - `1103| finish := func() {` / `1105| cl.finish(resp.Body)` / `1106| acancel()`
  - `1108| start, _, tot, perr := parseContentRange(resp.Header.Get("Content-Range"))`
  - `1109| if resp.StatusCode != http.StatusPartialContent || perr != nil || start != off || tot != total {`
  - `1121| if cl != nil {` / `1122| if err := cl.attach(resp); err != nil {`
- `internal/gateway/parallel.go:1130-1169` **OffsetWriter 落盘与结果**：
  - `1130| dw := &diskWriter{w: io.NewOffsetWriter(part, off)}`
  - `1131| n, cerr := io.Copy(dw, io.LimitReader(resp.Body, length))`
  - `1132| finish()`
  - `1133| if dw.err != nil {` / `1135|     return local(fmt.Errorf("写分片失败: %w", dw.err))`
  - `1137| if cerr != nil || n != length {` / `1139| log.Printf("分片短读: 源=%s range=%d-%d got=%d want=%d err=%v",` / `1150| continue`
  - `1153| atomic.AddInt32(&stats[a.idx].ok, 1)`
  - `1154| atomic.AddInt64(&stats[a.idx].bytes, n)`
  - `1155| atomic.AddInt64(&stats[a.idx].nanos, int64(time.Since(t0)))`
  - `1158| g.sched.Observe(c.ID, n, time.Since(t0), true, resp.StatusCode)`
  - `1161| task.addSource(a.idx, n, true)`
  - `1163| return nil`
  - `1168| log.Printf("分片放弃: range=%d-%d 尝试=%d 台源 last=%v", off, off+length-1, len(atts), last)`
- `internal/gateway/gateway.go:2636-2648` `diskWriter`：
  - `2636| // diskWriter 记录写盘是否失败，用来分开本地故障和上游中断。`
  - `2637| type diskWriter struct {` / `2638| w   io.Writer` / `2639| err error` / `2640| }`
  - `2642| func (d *diskWriter) Write(p []byte) (int, error) {` / `2643| n, err := d.w.Write(p)` / `2644| if err != nil {` / `2645|     d.err = err` / `2646| }` / `2647| return n, err`
  - 每次 attempt 新建 `dw`（`1130`），故 `dw.err` 无跨 goroutine 共享；`io.NewOffsetWriter` 内部以 `WriteAt` 定位，不共享文件游标。
- 计划对应：`docs/3.5.37-parallel-handover-remediation-plan.md:164,170`
  - `164| …后续段经 parChunk 以 NewOffsetWriter(part,off)（:1130）并发写同一 .part…`
  - `170| 5. **双文件防混用**：临时区与 Recovery Session 文件物理分离、禁止混用；Worker 禁止 WriteAt 到 Recovery 文件…`

### 3.3 并发安全与运行期验证状态

- 静态可见：`part` 单句柄被 `resp0` 主循环 `part.WriteAt(buf[:nr], got)`（`:416`）与 Worker 的 `io.NewOffsetWriter(part, off)`（`:1130-1131`）并发读写；顺序回读使用 `io.NewSectionReader(part, off, wl)`（`:471`），其发生在 `wg.Wait()`（`:481`）之前，但只针对已通过 `<-dones[i]`（`:455`）确认完成的段区间，其它段的写仍在进行。
- 90s 看门狗：`internal/gateway/parallel.go:211-235` `215| var lastOut atomic.Int64` / `227| if time.Since(time.Unix(0, lastOut.Load())) > 90*time.Second {` / `229| watchCancel()`。
- 运行期 race/并发正确性（含 T01–T24、段存储故障注入）：**未执行测试** → `NOT_VERIFIED`。

---

## 4. 顺序回读交付与整份回读校验

### 4.1 按段顺序回读交付

- `internal/gateway/parallel.go:453-481`
  - `453| // 其余段按顺序补给客户端，保证字节流从头连续。`
  - `454| for i := 1; i < n; i++ {`
  - `455|     if err := <-dones[i]; err != nil {`
  - `456|         abort()`
  - `457|         metrics.MidfillAborted() // 已写出前 i 段，只能让响应异常截断`
  - `458|         log.Printf("并行填充：第 %d 段失败，断开连接: %v", i, logging.SafeErr(err))`
  - `459|         return true`
  - `461|     off := int64(i) * chunk`
  - `462|     length := chunk`
  - `463|     if off+length > total {` / `464|         length = total - off`
  - `466|     wl := length`
  - `467|     if avail := flushUntil - off; avail < wl {` / `468|         wl = avail`
  - `470|     if wl > 0 {`
  - `471|         if _, werr := io.CopyN(out, io.NewSectionReader(part, off, wl), wl); werr != nil {`
  - `472|             abort()` / `473|             return true`
  - `475|         lastOut.Store(time.Now().UnixNano())`
  - `476|         if flusher != nil {` / `477|             flusher.Flush()`
  - `481| wg.Wait()`

### 4.2 整份回读 SHA-256 校验与发布

- `internal/gateway/parallel.go:483-511`
  - `483| // 整份校验：只有它能把「每片都成功、拼起来是错的」这种情况拦下来。`
  - `484| if _, err := part.Seek(0, io.SeekStart); err != nil {` / `485| drop()`
  - `489| hasher := sha256.New()`
  - `490| if _, err := io.Copy(hasher, part); err != nil {` / `491| drop()`
  - `495| sha := hex.EncodeToString(hasher.Sum(nil))`
  - `496| if !strings.EqualFold(sha, plan.ExpectSHA) {`
  - `497|     g.verifyFail.Add(1)`
  - `502|     g.recordIntegrityFailure(plan, sha, failSrc)`
  - `503|     drop()`
  - `504|     // 拼错只证明「组合」错了：单源才归因记失败，`
  - `506|     if len(srcs) == 1 {` / `507|         g.reportSource(plan.Sched(), srcs[0].t, false, time.Since(start))`
  - `509|     log.Printf("并行填充：整份校验失败，不入缓存：期望 %s 实得 %s (%s)", plan.ExpectSHA, sha, parNames(srcs))`
  - `510|     return true`
- `internal/gateway/parallel.go:513-555` 尾部补发与缓存发布：
  - `513| // 哈希对了，把扣住的尾巴补齐；客户端这才拿到完整长度。`
  - `514| if hold > 0 {`
  - `515|     if _, werr := io.CopyN(out, io.NewSectionReader(part, flushUntil, hold), hold); werr != nil {`
  - `521|         flusher.Flush()`
  - `525| ok = true // 分片全到齐且整份哈希对上：这条任务算成功`
  - `526| part.Close()`
  - `527| partPath, _ := g.cache.PartialPaths(plan.CacheKey)` / `528| unlock := g.cache.LockBlob(sha)` / `529| if _, err := g.cache.Commit(partPath, sha); err != nil {`
  - `545| Verify: store.VerifyVerified,` / `547| err = g.st.CachePut(e)` / `554| g.cache.DropPartial(plan.CacheKey)`
- 清理与失败屏障：`internal/gateway/parallel.go:206-209` `drop := func() { part.Close(); g.cache.DropPartial(plan.CacheKey) }`；`365-369` `abort := func() { cancel(); wg.Wait(); drop() }`。
- 计划对应：`docs/3.5.37-parallel-handover-remediation-plan.md:121-122,159,164`
  - `121| 4. 整份哈希校验通过前不发布缓存；任何一段失败的收尾语义与现行`
  - `122|    并行一致（断连中止，不发拼错内容）。`
  - `159| - 外部缓存发布语义不变（整份校验通过才发布）…`
  - `164| …主流程顺序回读交付（:471），最后整份回读校验（:490 起）。`

---

## 5. chunk / workers / min_size_mb 配置解析点

### 5.1 YAML Schema 与默认值

- `internal/config/config.go:206-212`
  - `208| type Parallel struct {`
  - `209|     Enabled   bool  `yaml:"enabled"``
  - `210|     MinSizeMB int64 `yaml:"min_size_mb"` // 小于此尺寸不值得分片，握手更慢`
  - `211|     ChunkMB   int64 `yaml:"chunk_mb"`    // 单片大小`
  - `212|     Workers   int   `yaml:"workers"`     // 同时下载几片`
- `internal/config/config.go:439-446`
  - `439| Parallel: Parallel{` / `440|     Enabled:   true,` / `441|     MinSizeMB: 8,` / `442|     ChunkMB:   4,` / `445|     Workers:  4,`
- `config.example.yaml:186-191`
  - `186| parallel:` / `187|   enabled: true` / `189|   seamless_switch: false` / `191|   min_size_mb: 8`

### 5.2 加载、校验与热配置入口

- `internal/config/config.go:517-541` `Load`：
  - `517| func Load(path string, required bool) (*Config, error) {`
  - `518| c := Default()`
  - `536| if err := yaml.Unmarshal(b, c); err != nil {`
  - `539| if err := c.Validate(); err != nil {`
- `internal/config/config.go:728-735` `Validate`：
  - `728| if c.Parallel.Enabled {`
  - `729|     if c.Parallel.MinSizeMB < 0 || c.Parallel.ChunkMB <= 0 {`
  - `730|         return fmt.Errorf("parallel.chunk_mb 必须大于 0，min_size_mb 不能是负数")`
  - `732|     if c.Parallel.Workers < 2 || c.Parallel.Workers > 16 {`
  - `733|         return fmt.Errorf("parallel.workers 取值 2~16")`
- `internal/api/config.go:260-269` 设置页键与范围：
  - `260| {Section: "分片并行", Key: "parallel.seamless_switch", …`
  - `262| {Section: "分片并行", Key: "parallel.min_size_mb", Label: "最小分片尺寸", Kind: "int", Unit: "MB", Min: 0, HasMin: true, Restart: true,`
  - `263|     Hint: "作用：文件小于这个值就不分片，单连接直下。用法：MB；小文件分片反而更慢", Get: func(c *config.Config) string { return i64(c.Parallel.MinSizeMB) }, Set: func(c *config.Config, v string) error { return setInt(&c.Parallel.MinSizeMB, v, 0, 1<<20, true, false) }},`
  - `264| {Section: "分片并行", Key: "parallel.chunk_mb", …`
  - `266|     Get:  func(c *config.Config) string { return i64(c.Parallel.ChunkMB) }, Set: func(c *config.Config, v string) error { return setInt(&c.Parallel.ChunkMB, v, 1, 1<<20, true, false) }},`
  - `267| {Section: "分片并行", Key: "parallel.workers", … Min: 2, Max: 16`
  - `269|     Get:  func(c *config.Config) string { return i32(c.Parallel.Workers) }, Set: func(c *config.Config, v string) error { return setIntI(&c.Parallel.Workers, v, 2, 16, true, true) }},`
- `internal/config/docs.go:79,81` 键说明：`79| "parallel.min_size_mb": "文件大于该值才分片（MiB）"`；`81| "parallel.chunk_mb": "每个分片的请求大小（MiB）"`。

### 5.3 解析为网关运行参数（MB → 字节）与消费点

- `main.go:457-472`
  - `457| Parallel: gateway.ParOptions{`
  - `458|     Enabled:              cfg.Parallel.Enabled,`
  - `459|     MinSize:              cfg.Parallel.MinSizeMB << 20,`
  - `470|     ChunkSize:            cfg.Parallel.ChunkMB << 20,`
  - `471|     Workers:              cfg.Parallel.Workers,`
  - `472|     TailVerify:           !cfg.Parallel.DisableTailVerify,`
- `internal/gateway/gateway.go:130-136`
  - `130| type ParOptions struct {` / `131| Enabled   bool` / `132| MinSize   int64` / `133| ChunkSize int64` / `134| Workers   int` / `136| TailVerify bool`
- 消费点：
  - `internal/gateway/parallel.go:70| if !g.par.Enabled || g.par.Workers < 2 || g.par.ChunkSize <= 0 {`
  - `internal/gateway/parallel.go:112| if total > 0 && total < g.par.MinSize {`
  - `internal/gateway/parallel.go:165| chunk := g.par.ChunkSize`
  - `internal/gateway/parallel.go:292| h.Set("X-ML-Parallel", fmt.Sprintf("%d 段 / %d 源 / %d 并发", n, len(srcs), g.par.Workers))`
  - `internal/gateway/parallel.go:370| for w := 0; w < g.par.Workers; w++ {`
  - `internal/gateway/parallel.go:646| if max := g.par.Workers * 2; n > max {`（预检目标上限）
  - `internal/gateway/parallel.go:744| } else if r.p.total < g.par.MinSize || r.p.total > g.limitFor(plan) {`（早停）
- 计划对应：`docs/3.5.37-parallel-handover-remediation-plan.md:26,134,135,160,263`
  - `26| …并行模式（默认 min_size_mb=8、大 Blob）下永不触发接管（R0.8 block1 实测）。`
  - `134| …全部由现行配置与代码口径派生（parallel.chunk_mb、workers、cache.max_gb、cache.min_free_gb、lowDisk()），实现时不得另立第二套配置键：`
  - `135| …其中 chunk = parallel.chunk_mb 解析值（代码默认 chunk_mb=8 MiB 时 workers×chunk 即在途窗口）。`（注：代码默认 `ChunkMB: 4`，见 `config.go:442`；计划括注写 8 MiB 与代码默认不一致。）
  - `160| - 不新增用户可见配置键；parallel.seamless_switch 语义不变；默认仍为 false。`

---

## 6. 段完成通知与状态维护

### 6.1 基线已实现的完成通知与状态

- **段完成通知通道**：`internal/gateway/parallel.go:313,324,388,455`
  - `313| dones := make([]chan error, n)`
  - `324|     dones[i] = make(chan error, 1)`（仅 i≥1 分配；第 0 段由主循环自身处理）
  - `388| dones[i] <- err`（Worker 每段结束发一次错误值；成功为 `nil`）
  - `455| if err := <-dones[i]; err != nil {`（主循环按 i 升序阻塞等待，非事件通道/无幂等去重）
- **并发与段索引状态**：`internal/gateway/parallel.go:321-326,375-387`
  - `321| var next atomic.Int64` / `322| next.Store(1) // 第 0 段已经由 srcs[0] 直通给客户端`
  - `326| busy := make([]atomic.Int32, len(srcs))`
  - `375| i := int(next.Add(1)) - 1` / `385| busy[si].Add(1)` / `387| busy[si].Add(-1)`
- **源级统计状态**：`internal/gateway/parallel.go:316,588-602,435,446,451,1092,1115-1116,1143,1153-1155,558-569`
  - `316| stats := make([]parStat, len(srcs))`
  - `588| type parStat struct {` / `589| ok, fail int32` / `590| code int32` / `592| bytes, nanos int64`
  - `595| // sourceSpeed 返回这台源的实测吞吐（MB/s）；没有样本时返回 0。`
  - `451| atomic.AddInt32(&stats[0].ok, 1)` / `435,446| atomic.AddInt32(&stats[0].fail, 1)`
  - `1092| atomic.AddInt32(&stats[a.idx].fail, 1)` / `1115,1116| fail / code` / `1143| fail`
  - `1153| atomic.AddInt32(&stats[a.idx].ok, 1)` / `1154| atomic.AddInt64(&stats[a.idx].bytes, n)` / `1155| atomic.AddInt64(&stats[a.idx].nanos, int64(time.Since(t0)))`
  - `558| for i := range srcs {` / `561| g.reportSource(plan.Sched(), srcs[i].t, false, time.Since(start),` / `566| g.reportSource(plan.Sched(), srcs[i].t, true, time.Since(start),`
- **面板任务状态**：`internal/gateway/parallel.go:298-305,1161` 与 `internal/gateway/tasks.go:83-100,120-145,186-206,209-235,351-363`
  - `parallel.go:298| task := g.tasks.start(plan.Kind, planLabel(plan), "parallel", total, parNames(srcs))`
  - `parallel.go:299| task.setPar(n, g.par.Workers)`
  - `parallel.go:300| ok := false` / `301| defer func() { task.finish(ok) }()` / `525| ok = true // 分片全到齐且整份哈希对上：这条任务算成功`
  - `parallel.go:302| out := io.Writer(w)` / `304| out = &taskWriter{ResponseWriter: w, t: task}`
  - `parallel.go:1161| task.addSource(a.idx, n, true)`
  - `tasks.go:83| type liveTask struct {` / `91| done atomic.Int64` / `92| parSeg int` / `93| parWrk int` / `97| shares []*atomic.Int64` / `98| oks []*atomic.Bool`
  - `tasks.go:186| func (t *liveTask) addSource(i int, n int64, ok bool) {` / `191| t.shares[i].Add(n)` / `194| t.oks[i].Store(true)`
  - `tasks.go:199| func (t *liveTask) setPar(seg, workers int) {` / `204| t.parSeg, t.parWrk = seg, workers`
  - `tasks.go:209| func (t *liveTask) finish(ok bool) {` / `218| delete(r.active, t.id)` / `230| r.recent = append([]RecentTask{rec}, r.recent...)`
  - `tasks.go:357| func (w *taskWriter) Write(p []byte) (int, error) {` / `360| w.t.add(int64(n))`
- **计数器与终止/丢弃状态**：`internal/gateway/parallel.go:198-209,308-309,365-369,457,997-1001,1344-1353`
  - `198| endFill := g.cache.BeginFill(plan.CacheKey)` / `199| defer endFill()`
  - `206| drop := func() {` / `207| part.Close()` / `208| g.cache.DropPartial(plan.CacheKey)`
  - `308| g.parFills.Add(1)` / `309| g.parBytes.Add(total)`
  - `365| abort := func() {` / `366| cancel()` / `367| wg.Wait()` / `368| drop()`
  - `457| metrics.MidfillAborted() // 已写出前 i 段，只能让响应异常截断`
  - `998| func (g *Gateway) decline(reason string) {` / `999| g.parFalls.Add(1)` / `1000| log.Printf("并行填充：退回单流（%s）", reason)`
  - `1344| func (g *Gateway) ParallelStats() map[string]int64 {` / `1349| "fills": g.parFills.Load(),` / `1350| "bytes": g.parBytes.Load(),` / `1351| "fallbacks": g.parFalls.Load(),`
- **RequestScope 共享预检/额度**：`internal/gateway/parallel.go:106,182-190`；`internal/gateway/unifiedwire.go:353-380`；`internal/unified/scope.go:469,497-507`
  - `unifiedwire.go:353| // parPreflightShared 让 tryParallel 与 midFill 共享同一 RequestScope 的一轮`
  - `unifiedwire.go:355| func (g *Gateway) parPreflightShared(...)`
  - `scope.go:497| func (s *Scope) Preflight(...)`

### 6.2 计划级状态机与幂等通知：NOT_VERIFIED（基线不存在）

- 在 `internal/` 全目录检索 `dataFrontier|generationID|segmentID|beginWrite|activeWrites|deliveryCursor|storedCursor`：0 命中。
- 以下计划要求在当前基线中**无对应实现**，逐条标 `NOT_VERIFIED`：
  - 段状态机 `Downloading → Complete → Eligible → Committed`（含 `Failed`/`Discarded`）：`docs/3.5.37-parallel-handover-remediation-plan.md:130-133` → `NOT_VERIFIED`。
  - 段完成通知以 `(segmentID, generationID)` 幂等、重复通知不重复提交（T05/T15）：`plan:168,227,237` → `NOT_VERIFIED`。
  - 写入准入协议 `beginWrite`/`endWrite` + generation 隔离 + Drain 屏障（T09/T10/T20）：`plan:124-125,231-232,242` → `NOT_VERIFIED`。
  - 三游标（`deliveryCursor`/`storedCursor`/`readCursor`）与缓冲区所有权状态机（T22）：`plan:82-92,244` → `NOT_VERIFIED`。
  - 原子预留账本 / 单请求与全局双重额度（T23/T24）：`plan:135-139,245-246` → `NOT_VERIFIED`。
  - `DiskUsage()` 统计完整性修复与预算 fail-closed：`plan:139` → `NOT_VERIFIED`（本任务未做 DiskUsage 取证）。
  - 交接控制器六态机与 Frontier Owner 晋升（T17）：`plan:75-80,96-103,239` → `NOT_VERIFIED`。

---

## 7. 风险与缺口分级清单（P0 / P1 / P2）

分级口径：`P0` = 阻断 3.5.37 目标（现行代码与计划冻结契约直接冲突，P2-A/P3 必须改造）；`P1` = 重要行为/时序风险，迁移时须对齐计划语义；`P2` = 观测/文档一致性项。

### P0（4 项）

- **P0-1** 让行谓词 `seamlessHandoverCandidate` 仍在 `tryParallel` 入口（`parallel.go:56-69`），开关开时并行路径完全不启动；计划要求 P3 新控制器完整接管后才删除（`plan:202-203`），现阶段不得删除，但也不能宣称开关开并行交接已生效。
- **P0-2** 第 0 段边读边直写 `out`/客户端（`parallel.go:398-425`）绕过交付循环，与 `plan:81,166` 的 Owner 块经交付循环提交冲突；P2-A 必须迁移且守住 TTFB（T18/G6）。
- **P0-3** 后续段经 `parChunk` 的 `io.NewOffsetWriter(part, off)`（`parallel.go:1130-1131`）并发写共享 `.part`（`:200,386`），无临时区/代次隔离/写入准入，与 `plan:124-125,170` 冲突；P2-A/P2-B 必须替换写入架构。
- **P0-4** 段完成通知与状态维护仅有 `dones[i] <- err` 单缓冲 channel + `stats`/`task.addSource`（`parallel.go:313,388,455,316,1161`），计划要求的段状态机、`(segmentID, generationID)` 幂等、准入屏障、三游标与缓冲区所有权均 `NOT_VERIFIED`（`plan:82-92,124-125,130,168`）。

### P1（4 项）

- **P1-1** 尾部扣留 `tailHold = min(total/8, 1MiB)`（`parallel.go:241-245,577-586`；`main.go:472` 可关闭）使整份哈希校验前大部分字节已交付，校验失败只能短响应/断连（`parallel.go:496-510`）；统一引擎须保留"整份校验通过才发布缓存"语义（`plan:159`）并明确终止响应顺序（`plan:105-112`）。
- **P1-2** 中止顺序为 `cancel() → wg.Wait() → drop()`（`parallel.go:365-369`），90s 看门狗仅 `watchCancel()`（`parallel.go:211-235`）；计划终止态要求"终止响应→关准入→Drain→清理"，且 Drain 超时进 `QUARANTINED`（`plan:105-112`），基线无超时隔离态。
- **P1-3** 动态派活 `next.Add(1)`/`pick()`/`busy`/`stats`（`parallel.go:321-361`）与 `task.addSource`（`:1161`）混用段级和源级速度样本，无 Frontier Owner 晋升概念；交接判慢须隔离预取流量并自晋升起重建样本（`plan:75-80,150-151`）。
- **P1-4** `min_size_mb` 默认 8（`config.go:441`、`config.example.yaml:191`、`main.go:459`、`parallel.go:112`）使默认配置下大 Blob 只能"让行单流失并行加速"或"并行无交接"；G7/G8 明确要求原配置（`min_size_mb=8`）验收（`plan:26,263`）。

### P2（3 项）

- **P2-1** 共享一轮 Preflight 已落地（`parallel.go:106`、`unifiedwire.go:353-380`、`scope.go:497-507`），P2-A/P2-B 记账与预算快照应复用该单协调者口径；`plan:135` 括注"代码默认 chunk_mb=8 MiB"与 `config.go:442` 的 `ChunkMB: 4` 不一致，属文档口径需对齐项。
- **P2-2** 面板 `liveTask` 仅维护任务级 `done/parSeg/parWrk/shares/oks`（`tasks.go:83-100,186-206,209-235`），不记录 generation/段状态；P2-B 后需扩展或另建段账本以支撑 T23/T24 可观测性。
- **P2-3** 让行谓词注释与计划相互对应且一致（`parallel.go:51-55` ↔ `plan:202-203,281-283`）；"不新增用户可见配置键"（`plan:160`）在基线成立（`internal/api/config.go:260-269`、无新增键），作为迁移约束登记。

---

## 计数

- **P0: 4**
- **P1: 4**
- **P2: 3**
- 合计风险/缺口条目：11
- 明确标 `NOT_VERIFIED` 的计划级能力条目：7（§6.2，另有运行期测试/竞态结果未验证）
- 取证状态：全部 6 个指定主题已完成静态取证并给出文件:行号与原文关键行；未运行任何测试、未修改仓库。
