# 3.5.36 G0 · 源码调用链（任务 A-2）

基线：HEAD `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本 `3.5.35`（`internal/version/version.go:13`）。
所有行号来自只读 `read_file` / `grep -n` 结果；路径相对 `/opt/data/cache/scratch/ml-3.5.36/repo`。
本文只描述**现有**链路；A1 零停顿引擎在基线中不存在（`NOT_VERIFIED`：全仓无 `ZeroStallBlobHandoverEnabled` / handover 相关函数，检索 `grep -rn 'ZeroStallBlobHandover\|handoverOffset\|probeOffset' --include='*.go' internal/` 为空）。

---

## 1. 入口：Registry → ParsePath → Plan → serveBlob

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| `Gateway.ServeRegistry` | `internal/gateway/registry.go:28-33` | `r.WithContext(v2auth.WithRegistry(...))` (:32) 打 Registry 标记；`withAuth` 后调 `serveRegistry` (:33)。 |
| `Gateway.serveRegistry` | `internal/gateway/registry.go:57` | `g.regAd.ParsePath(r.URL.Path)` (:62)；解析失败 400 (:63-65)；ping 早退 (:69-74)；Manifest/Blob 建 RequestScope (:78-88)；Host 开关 (:92-95)；`KindBlob` 且 GET/HEAD 才 `g.serveBlob(w,r,parsed)` (:120-126)。 |
| `Adapter.ParsePath` | `internal/adapter/registryadapter/registry.go:222` | 严格 `/v2/<repo>/blobs/<digest>` 分支 (:281-298)；`validDigest(dig)` (:286)；返回 `KindBlob` 且带私有 `claim{host:host, repo:name, digest:dig}` (:293-297)。`ParsedPath.claim` 不可导出 (:209)，`BlobClaim()` 返回快照 (:214-219)。 |
| `Adapter.PlanParsed` | `internal/adapter/registryadapter/registry.go:322` | `KindBlob` 分支 (:404-434)：`ResourceKind=adapter.ResourceBlob` (:414)、`Registry=true` (:419)、`Repo=name` (:417)、`Ref=ref` (:418)、`ExpectSHA=TrimPrefix(ref,"sha256:")` (:432)、`CacheKey=RegistryCacheKey(...)` (:426)、`Stream=true`/`RangeOK=true` (:429-430)、`MaxBytes` (:431)。`Plan(r)` 只是 `ParsePath` + `PlanParsed` 的包装 (:312-318)。 |
| `Gateway.serveBlob` | `internal/gateway/registry.go:301` | `PlanParsed` (:302)；`checkTarget` 策略 (:307)；私有 Host 绕过 (:314)；缓存命中 `writeBlobFile` (:320-328)；HEAD 分流 (:333-336)；客户端 Range 直通不落盘 (:340-343)；`lockKey` (:345-346)；**跨请求恢复** `tryRecovery` (:354-356)；否则 `fillStream` (:357)。 |

## 2. 冷流主链：serveBlob → fillStream → streamBody

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| `Gateway.fillStream` | `internal/gateway/stream.go:129` | 预算耗尽 → 503 (:132-135)；`pickPartial` (:141)；单飞等待 (:147-166)；`tryTrusted` (:169)、`tryOfficialParallel` (:174)、`tryParallel` (:180) 任一接管则不进 `streamBody`；`upstreamRequestFrom` (:185) 后按状态码校验 (:198-240)；唯一 `g.streamBody(...)` 调用点 (:242)。注意：`tryParallel` 对 Blob 也开放，条件为 `ExpectSHA != "" && Stream && Cacheable && !lowDisk && 无客户端 Range && 无 partial && ≥2 个 Range 目标`（`internal/gateway/parallel.go:53-71`）。 |
| `Gateway.streamBody` | `internal/gateway/stream.go:797` | 入口；Body 登记/关闭 (:800-805)；中性出口归还 Probe (:814-830)；`total/have` 从 `Content-Length` / `Content-Range` 得出 (:832-842)；`cacheable` 由 `plan.Cacheable && !lowDisk()`、`plan.OnResponse`、二次 lowDisk、单文件上限决定 (:844-857)。 |

## 3. 冷恢复点建立（recoveryOwned 路径）

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| `sealed` 定义 | `internal/gateway/stream.go:913` | `sealed := plan.ResourceKind == adapter.ResourceBlob`。 |
| 冷恢复建立条件 | `internal/gateway/stream.go:920-964` | `sealed && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk()` (:920)；再要求 `qualifyRecovery` 通过且 `total <= q.maxBytes` (:921)。 |
| `qualifyRecovery` | `internal/gateway/blob_recovery.go:57-106` | 仅 GET/无客户端 Range (:62)、Registry 请求 (:65)、重解析路径为 Blob (:68-71)、私有 claim 三字段齐全 (:72-75) 且与导出字段一致 (:77-79)、Plan 为 blob/immutable/cacheable/非 no-store (:81-84)、Repo/Ref/ExpectSHA 一致 (:85-91)、`maxBytes > 0` (:92-95)。 |
| `AcquireRecovery` / `PeekMeta` / `Begin` | `internal/gateway/stream.go:922-962` | 持锁后 `PeekMeta` (:933)；meta 读失败/已有进度保留状态并 Release (:935-947)；`total` 不一致重置 (:949-955)；`sess.Begin(total)` 成功才 `newColdRecovery` (:956-960)。 |
| `newColdRecovery` | `internal/gateway/blob_recovery.go:628-639` | `have=0`、meta 初始 `LastSourceKind="official"` (:635)；身份字段完整由 `newRecoveryMetaFor` (:643-657) 保证。 |
| `recoveryOwned` | `internal/gateway/stream.go:966` | `recoveryOwned := rec != nil`，与任务书 §4.2 的 `rec != nil && !rec.failed && !rec.completed` **不完全相同**：基线只在建立时赋值，后续 `failAndDrop()` 把 `rec` 置 nil 时该 bool 不重算（对比 `rec = nil` at :1096、:1460、:1476）；`completed` 在 :1510 置位后亦不重算。A1 若直接复用该变量须重新求值。 |
| 退出屏障 | `internal/gateway/stream.go:971-976` | `finalRec` 捕获原始 rec；defer `waitReaderDone(currentReaderDone, 2*time.Second)` (:974) 后 `finalRec.release()` (:975)。`waitReaderDone` 返回 bool（`internal/gateway/blob_recovery.go:721-731`）但**此处返回值被丢弃**，2 秒超时不阻止 Release —— G0 门禁 §10.8 未满足。 |
| `WriteHeader` / writer / hasher | `internal/gateway/stream.go:979-993` | `w.WriteHeader(200)` (:979)；`out` 可能为 `taskWriter` (:985-988)；`hasher := sha256.New()` (:990)；`sent` (:992)、`written` (:993)。 |

## 4. 写块主链：writeChunk → coldRecovery.append → RecoverySession.Append

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| `writeChunk` 定义 | `internal/gateway/stream.go:1070-1135` | 闭包，唯一正文字写入口。 |
| 超长闸门 | `internal/gateway/stream.go:1071-1074` | `total >= 0 && sent+len(b) > total` → `errOverrun`，字节不进客户端/`.part`。 |
| 故障移交前置哈希 | `internal/gateway/stream.go:1079-1081` | `recoveryOwned && rec == nil`（即 session 曾建立但已 `failAndDrop`）时本块先写普通 `hasher`。 |
| `rec.append(b)` | `internal/gateway/stream.go:1082-1097` | `before := rec.have` (:1083)；失败时 `SnapshotDigestState()` (:1085)、`hasher.UnmarshalBinary(state)` (:1087)，接管失败则 `failAndDrop + abortBlobResponse` (:1090-1092)，成功则 `hasher.Write(b[rec.have-before:])` 补已落盘但未计入 hasher 的部分 (:1094)，随后 `failAndDrop(); rec = nil` (:1095-1096)。 |
| `coldRecovery.append` | `internal/gateway/blob_recovery.go:660-678` | `sess.Append(b)` 返回真实 `n` (:661)；`r.have += n`、`r.since += n` (:662-665)；`err != nil` 返回 (:666-668)；`n != len(b)` → `io.ErrShortWrite` (:669-671)；满足时间/字节间隔则 `saveProgress()` (:674-676)。 |
| `RecoverySession.Append` | `internal/cache/recovery.go:795-831` | `stateMu` 串行 (:796-797)；`ensureActive` (:798)；sticky `asyncErr` 直接拒绝 (:801-807)；`ensureData` (:808)；真实写入循环 `f.Write(p[n:])`，`w==0` → `io.ErrShortWrite` (:820-829)；defer 中按真实 `n` 更新 `sess.hasher` 与 `sess.hashed` (:814-819)——**唯一增量 SHA owner**。 |
| `coldRecovery.saveProgress` | `internal/gateway/blob_recovery.go:604-626` | 条件 `!failed && !completed && have > 0 && since != 0` (:605)；复制 Mixed/LastSource* (:609-611)；异步 `SaveProgressAsync` (:615) 或同步 `SaveProgress` (:617)；成功后 `r.meta=m` (:622)。不 fsync。 |
| 客户端写 | `internal/gateway/stream.go:1099-1104` | `out.Write(b)` 忽略返回值 `n` (:1099)——**未检查短写**，为 G0 §10.5 未闭合项；失败 `savePartial()` 后返回。 |
| `.part` 写（仅非 recoveryOwned） | `internal/gateway/stream.go:1105-1115` | `part.Write(b)`；`hasher.Write(b)` (:1113)；`written += len(b)` (:1114)。recoveryOwned 时不打开 legacy part（`if cacheable && !recoveryOwned` at :1040）。 |
| 计数与刷新 | `internal/gateway/stream.go:1116-1134` | `sent += len(b)` (:1116)；`sent > total` → `errOverrun` (:1117-1120)；超限转透传 (:1121-1128)；`flusher.Flush()` (:1129-1133)。 |

**安全边界事实**：`writeChunk()` 内顺序为 `rec.append` → `out.Write` → `sent +=`，所以执行中可短暂 `rec.have > sent`；但基线代码**没有任何** `rec.have == sent` 的断言（只读检索 `grep -rn 'have == sent\|sent == have\|rec.have' --include='*.go' internal/` 只命中 `internal/gateway/stream.go:1083` 与 `:1094`），因此“完整成功返回后 `rec.have == sent`”在当前代码中 **NOT_VERIFIED**（只能由顺序与 `n==len(b)` 推断，未见显式检查）。

## 5. 读者与主循环（判慢/换源分支）

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| reader goroutine | `internal/gateway/stream.go:1253-1290` | `restartReader` 按值捕获 `st` (:1258-1259)；`ch := make(chan upChunk, 4)` (:1260)；`done` 赋给 `currentReaderDone` (:1262-1263)；`resp.Body.Read(b)` (:1269)（**闭包读取共享 `resp` 变量**，换源时 :1177 改写，违反任务书 §8.3-1）；块经 `ch <- upChunk{b:c}` (:1276) 或 `stop` 退出 (:1277)。 |
| 主循环 | `internal/gateway/stream.go:1301-1380` | `writeChunk(ck.b)` (:1312)；`sw.add` (:1321)；`sw.slow(sent,total)` → `onSlow()` (:1322-1327)；EOF 完成 (:1341-1343)；非 EOF 断流：客户端取消不记失败 (:1352-1354)、`savePartial` (:1355)、Blob 异常终止 (:1356-1364，含 `rec.checkpoint()` :1361)。 |
| `onSlow` | `internal/gateway/stream.go:1142-1241` | **`if sealed { return }`** (:1145-1147) → Blob 在发头后完全不进 `trySwitchWithSpeed`/`midFill`；非 Blob 才走 `trySwitchWithSpeed` (:1154) 与 `midFill` (:1163)。`streamWatch.slow` 条件见 `internal/gateway/watch.go:134-160`；候选必须 `RangeCap == 1`（`internal/gateway/watch.go:317-334`）；206 严格 Range/验证器校验（`internal/gateway/watch.go:338-375`）。 |
| 速度记账 | `internal/gateway/stream.go:1386-1390` | 仅 `total < 0 || sent == total` 才 `noteSpeedWithBucket`。 |

## 6. 收尾链：checkpoint → Digest → Publish（RecoveryOwned）

| 节点 | 证据 | 关键条件 / 行为 |
|---|---|---|
| 长度不符分支 | `internal/gateway/stream.go:1404-1417` | `total >= 0 && sent != total` → `DropPartial`、`outcomeFail`、`rec.checkpoint()` (:1411)、`if sealed { abortBlobResponse }` (:1413-1415)。 |
| `WaitAsyncCheckpoint` | `internal/gateway/stream.go:1432-1441` | `rec.sess.WaitAsyncCheckpoint()` (:1435)；失败 `failAndDrop + abortBlobResponse`。实现见 `internal/cache/recovery.go:856-861` → `waitAsyncCheckpoint` (:838-852，从 `asyncMu` 下读 `asyncErr`，不从已关闭通道收值)。 |
| `Digest` | `internal/gateway/stream.go:1442-1453` | `rec.sess.Digest()` (:1444)；失败或 ExpectSHA 不符 → Drop + abort。实现 `internal/cache/recovery.go:1220-1227`（`ensureActive` + `hasher.Sum`）。 |
| ExpectSHA 校验 | `internal/gateway/stream.go:1454-1471` | 不符：`DropPartial`、`failAndDrop`、`verifyFail++`、`recordIntegrityFailure`、`outcomeFail`、`if sealed { abortBlobResponse }` (:1466-1469)。 |
| 上游摘要校验 | `internal/gateway/stream.go:1472-1485` | `checkDigest(resp.Header, sha)` → `internal/gateway/digest.go:71-77`（仅 `Content-Digest`/`Digest`/`X-Checksum-Sha256`/`x-amz-checksum-sha256`，**未处理 `Docker-Content-Digest`**：`internal/gateway/digest.go:16-33`）。不符时同样 `if sealed { abortBlobResponse }` (:1481-1483)。 |
| `recoveryOwned` 收尾 | `internal/gateway/stream.go:1486-1516` | `rec == nil` → 只记 Bypass 并成功返回 (:1487-1492)；`sha != rec.q.sha` → `failAndDrop + abort` (:1493-1498)；否则 `publishRecoveryBlobResult` (:1503)；成功后 `rec.completed = true` (:1510)、`sess.Drop()` (:1511)、`recordBlobProvenance` (:1512)、TrafficFill (:1513)。 |
| `publishRecoveryBlobResult` | `internal/gateway/blob_recovery.go:456-550` | `LockBlob(q.sha)` (:460-461)；目标已存在则校验真实 FD 长度+全文 SHA 并复用 (:467-493)；否则 `owned.Publish(dst,total)` (:497-500)；`CachePutRecoveryAtomic` 单事务写两条索引 (:545)。 |
| `RecoverySession.Publish` | `internal/cache/recovery.go:1243-1308` | 等 progress/async (:1246-1251)、`ensureActive` (:1252)、`fi.Size()==total && sess.hashed==total` (:1259-1265)、`Chmod(0444)` (:1266)、data/meta sync (:1273-1279)、Close/stat 一致性 (:1281-1290)、rename (:1294)、`published=true` (:1297)、双目录 fsync (:1299-1307)。 |
| 非恢复普通提交 | `internal/gateway/stream.go:1519-1548` | `LockBlob` + `cache.Commit` + `CachePut` + `DropPartial` + TrafficFill。 |

## 7. A1 相关缺口（G0 待判定，均为 NOT_VERIFIED）

1. 无 A1 探测/追赶引擎代码；`probeOffset` / `handoverOffset` / ring buffer / lead 常量在 `internal/` 全仓 Go 文件中不存在（检索命令见本节开头）。
2. `out.Write(b)` 短写未检查（`internal/gateway/stream.go:1099`）。
3. `waitReaderDone(..., 2*time.Second)` 返回值被丢弃（`internal/gateway/stream.go:974`），超时后仍 `Release`（:975）。
4. reader goroutine 闭包读共享 `resp`（`internal/gateway/stream.go:1269` vs :1177）。
5. `sealed` 同时承载三种语义（详见 `sealed-usage-matrix.md`）。
