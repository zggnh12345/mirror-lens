# Mirror Lens 3.5.36 G0 取证 D-1：Digest / Range / 响应校验与候选资格矩阵

- 基线：commit `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，分支 `feat/3.5.36-blob-handover`，`internal/version/version.go:13` = `3.5.35`
- 代码根：`/opt/data/cache/scratch/ml-3.5.36/repo`
- 取证方式：只读 `read_file` / `grep -n`；未运行生产请求，未改任何文件。
- 任务书依据：`taskbook-R0.1-base.md` §2.4、§7、§10 第 10-11 项、§11.2。

## 1. `digestFromHeader()` 现有语义与全部调用点

### 1.1 现有语义（`internal/gateway/digest.go`）

| 项 | 结论 | 证据 |
|---|---|---|
| 函数签名 | `digestFromHeader(h http.Header) string`，返回小写 64 位十六进制 sha256；找不到返回 `""` | `internal/gateway/digest.go:16-33` |
| 头读取顺序 1 | 依次尝试 `Content-Digest`、`Digest`，用 `h.Get(k)` 取**第一个值**，交给 `parseDigestHeader` | `internal/gateway/digest.go:17-23` |
| `parseDigestHeader` | 按逗号拆分 RFC 9530 风格条目，只接受 `sha-256`/`sha256`；支持 `:BASE64:` 或不带冒号；base64 解出 32 字节转 hex，或 `normHex` | `internal/gateway/digest.go:35-57` |
| 头读取顺序 2 | `X-Checksum-Sha256` → `normHex`（必须 64 位十六进制） | `internal/gateway/digest.go:24-26`, `59-68` |
| 头读取顺序 3 | `x-amz-checksum-sha256` → base64 解码且必须 32 字节 → hex | `internal/gateway/digest.go:27-31` |
| 重复头 | **不检测**：全部使用 `h.Get`，只看第一行；`Header.Values` 未使用 | `internal/gateway/digest.go:18,24,27` |
| 多算法 | `Digest`/`Content-Digest` 多算法时取第一个可解析的 sha-256，不拒绝额外算法 | `internal/gateway/digest.go:38-55`；测试 `internal/gateway/digest_test.go:15-21` |
| `Docker-Content-Digest` | **完全不读取**；头名列表中没有它 | `internal/gateway/digest.go:17,24,27` |
| `checkDigest` | `want=digestFromHeader(h)`；`want==""` 返回 `(false,true)`（没得比不算失败）；否则 `strings.EqualFold(want,sum)` | `internal/gateway/digest.go:70-77` |
| `verifyState` | 只有 `plan.ExpectSHA != ""`（客户端 URL/请求给的摘要）才算 `VerifyVerified`；上游自报摘要不升级 verified | `internal/gateway/digest.go:79-86` |

### 1.2 全部调用点（`grep -rn "digestFromHeader\|checkDigest" internal --include='*.go'`）

- `digestFromHeader` 定义：`internal/gateway/digest.go:16`；**唯一生产调用者**是 `checkDigest`：`internal/gateway/digest.go:72`。
- `checkDigest` 生产调用点共 3 处：
  1. `internal/gateway/gateway.go:2283`（函数 `saveBody`，定义于 `internal/gateway/gateway.go:2178`）：整份落盘路径，先比对 `plan.ExpectSHA`（`2280-2281`），再 `checkDigest(resp.Header, sum)`（`2283-2286`）。
  2. `internal/gateway/replica.go:596`（`fetchRegistryArtifact` 内）：先比对 `plan.ExpectSHA`（`588-595`），再 `checkDigest`（`596-603`）。
  3. `internal/gateway/stream.go:1472`（`streamBody` 收尾）：先比对 `plan.ExpectSHA`（`1454-1470`），再 `checkDigest`（`1472-1485`）；不一致时丢弃 partial、`rec.failAndDrop()`，Blob sealed 时 `abortBlobResponse`。
- 测试调用：`internal/gateway/digest_test.go:10-27` 直接测 `parseDigestHeader`；其余为行为测试。**没有其他生产调用点**。

### 1.3 `Docker-Content-Digest` 当前是否被任何代码读取

结论：**在 Gateway 的摘要校验路径中不被读取/校验**；现有读取仅用于「透传/补头/清除/探针自检」。

| 位置 | 行为 | 是否用于 A1 式校验 |
|---|---|---|
| `internal/gateway/stream.go:1726-1733` | `copyHeader` 把上游 `Docker-Content-Digest` 透传给客户端 | 否，纯透传 |
| `internal/gateway/stream.go:1737-1741` | 读取客户端响应头是否为空；为空时用 `blobDigestFromPath(r.URL.Path)` 按请求路径补 `Docker-Content-Digest` 并标 `X-ML-Digest: request` | 否，注释明确「不是校验结果」（`1734-1736`） |
| `internal/gateway/blob_recovery.go:376-384` | 恢复失败时 `clearRecoverySuccessHeaders` 删除 `Docker-Content-Digest` | 否，清残留 |
| `internal/gateway/blob_recovery.go:388-396` | 恢复成功写头时 `h.Set("Docker-Content-Digest", q.digest)`，来源是资格对象 `q.digest` | 否，输出 |
| `internal/gateway/registry.go:279` | manifest 缓存回写时按缓存 `e.SHA256` 设置 | 否，输出 |
| `internal/gateway/registry.go:371` | blob 缓存 HIT 时按请求 digest 设置 | 否，输出 |
| `internal/gateway/registry.go:493-497` | HEAD 透传 `copyHeadHeaders(..., "Docker-Content-Digest", ...)` | 否，透传 |
| `internal/probe/docker.go:379-380` | 探针读取 manifest 响应的 `Docker-Content-Digest` 与正文计算值比较 `mismatch` | 仅探针/manifest，非 Gateway Blob 接管 |
| `internal/probe/registryhost.go:373-383` | Registry Host 探针读取并比对 manifest 声明 digest，不符记 `Tampered` | 仅探针/manifest |
| `internal/unified/vote.go:44` | 注释说明仅响应头 digest 不算票 | 非读取 |

- 重复/格式/算法/与 `plan.ExpectSHA` 关联：**当前 Gateway 无任何代码对 `Docker-Content-Digest` 做这些检查（NOT_IMPLEMENTED）**。
- 任务书 §7.1 要求新增 Blob 专用函数（`Header.Values` 唯一值、仅 `sha256:<64hex>`、与 BlobClaim/plan.Ref/ExpectSHA 一致），且不修改通用 `digestFromHeader()`：`taskbook-R0.1-base.md:356-365`。
- 现状对照矩阵：

| 场景 | 当前 `digestFromHeader` 行为 | A1 目标（待实现） |
|---|---|---|
| 缺失 `Docker-Content-Digest` | 不读取，`checkDigest` 视为没得比 `(false,true)` | 拒绝接管（§7.1） |
| 重复 `Docker-Content-Digest` | 不检测 | 拒绝 |
| 多算法/格式非法 | 不读取；通用头 `parseDigestHeader` 会挑 sha-256 | 只接受规范 `sha256:<64hex>` |
| 与 URL claim/`ExpectSHA` 不一致 | 不检查该头；最终只靠全文 SHA 兜底（`stream.go:1454`） | 目标 Range 响应即校验 |
| 目标 Range 关联 | 无 | 每个目标 Range 响应都校验 |

## 2. Range 请求构造

### 2.1 核心函数 `rangeReq()`（`internal/gateway/parallel.go:1208-1259`）

| 步骤 | 代码 | 证据 |
|---|---|---|
| 统一预算耗尽检查 | `unified.FromContext(ctx)` 存在且 `Exhausted()` 则返回 `ExhaustedError{Kind:"P", Max:PMax}` | `parallel.go:1209-1211` |
| 绑定 scope 取消 | `ctx = withScopeCancel(ctx)` | `parallel.go:1212` |
| 写入唯一 Registry 策略身份 | `g.withRegistryPolicy(ctx, plan, sourceID, logicalHost, logicalHost, u)`，失败直接返回 | `parallel.go:1213-1216` |
| 构造请求 | `http.NewRequestWithContext(ctx, GET, u.String(), nil)` | `parallel.go:1217-1220` |
| 固定头 | `User-Agent: mirror-lens/<Version>...`；`Accept-Encoding: identity` | `parallel.go:1221-1222` |
| Range 头 | `fmt.Sprintf("bytes=%d-%d", from, to)`，**显式起止** | `parallel.go:1223` |
| 透传 plan.Header | 逐值 `Add` | `parallel.go:1224-1228` |
| 半开探测资格 | 若 `sourceID != 0 && g.sched != nil`，构造 `Candidate{ID: sourceID}`，`ReserveProbe` 失败返回 `errProbeBusy` | `parallel.go:1229-1236`；`scheduler.go:615-669` |
| 发请求 | `g.cli.Do(req)` | `parallel.go:1238` |
| 响应包装/释放 | 出错或非 200/206 → `ReleaseProbe`；200/206 → 用 `probeSettlingBody` 包装 Body，`remain=resp.ContentLength`，`known=ContentLength>=0` | `parallel.go:1239-1257`；结构与方法 `parallel.go:1183-1204` |

- `probeSettlingBody` 结算：`Read` 读满 `remain<=0` 自动 `settle(true)`（`parallel.go:1185-1190`）；`EOF` 时若已知长度且未读满按失败结算（`1191-1194`）；`Close` 未结算则 `settle(false)`（`1198-1204`）。`SettleProbe`/`ReleaseProbe` 见 `scheduler.go:674-721`。
- `rangeReq` 调用点（`grep -n "rangeReq(" internal/gateway/*.go`）：`parallel.go:241`（首段 0..firstLen-1）、`808`（探测 0..0）、`1068`（分片 off..off+length-1）；`midparallel.go:151`（中途接管首段）；`official_parallel.go:42,210,256`（官方源 Range）。

### 2.2 其他 Range 请求构造点

| 位置 | Range 形式 | 证据 |
|---|---|---|
| 换源接管请求 | `Range: bytes=<sent>-`（开放结尾） | `internal/gateway/watch.go:488` |
| 普通续传/恢复请求 | `pm != nil && pm.Have > 0` 时 `Range: bytes=<pm.Have>-`，并带 `If-Range`（ETag 或 Last-Modified） | `internal/gateway/stream.go:665-672` |
| 恢复引擎请求 `recoveryFetch` | `have > 0` 时 `Range: bytes=<have>-`；无 If-Range/If-None-Match/Authorization/Cookie | `internal/gateway/blob_recovery.go:1131-1151` |
| 并行预检/分片 | 经 `rangeReq` 显式 `bytes=from-to` | 上节 |

## 3. Content-Range / Content-Length / Content-Encoding 现有校验

| 代码路径 | Content-Range | Content-Length | Content-Encoding | 其他 | 证据 |
|---|---|---|---|---|---|
| `switchAcceptable()`（中途换源） | 仅 206：`parseContentRange` 成功且 `start==sent && end==total-1 && tot==total` | `clen>=0` 时必须 `clen==total-sent` | **不检查** | 200 明确拒绝（`351-356`）；`total<0 || sent<=0` 拒绝（`339-341`）；之后强 ETag 比对或 `ExpectSHA` 兜底（`360-374`）；不检查重复头/Content-Type/Cache-Control | `internal/gateway/watch.go:336-375` |
| `validateRecoveryResponse()`（跨请求恢复） | 重复头拒绝；`have=0` 时 206 要求 `start=0,end=total-1,t=total`，200 要求 CL=total；`have>0` 时 206 要求 `start=have,end=total-1,t=total`；416 只接受严格 `bytes */N` 且 `N<=have` | `singleRecoveryHeader` 唯一；非空时必须精确等于 `total`（have=0）或 `total-have`（have>0） | 唯一且必须为空或 `identity`，否则协议错误 | `Cache-Control`/`Pragma` 任一值含 `no-store`/`private` 拒绝（`142-152`）；`Content-Type` 唯一且不得 `multipart/`（`174-180`） | `internal/gateway/blob_recovery.go:130-137,142-152,154-262` |
| `probeTarget()`（并行预检） | `parseContentRange` 要求 `perr==nil && start==0 && tot>0`；**未校验 end==tot-1** | 未校验 | 未校验 | 只接受 206；200 且无 Content-Range → `noteRangeCap(0)`；206 但 Content-Range 非法按源故障 | `internal/gateway/parallel.go:819-863` |
| 并行分片 `fetchChunk` | 206 且 `perr==nil && start==off && tot==total`；**未校验 end** | 未显式比对（只 `LimitReader(length)`） | 未校验 | 失败换源/记失败 | `internal/gateway/parallel.go:1092-1104` |
| `streamBody()` 初始响应 | 206 时 `parseContentRange` 要求 `err==nil && end==t-1`，取 `have=start,total=t`；未在此处强制 `start` 等于请求点 | 非 206 时 `total=resp.ContentLength`；响应头写 `Content-Length: total`（`896-898`） | **不校验**；仅作为响应头透传（`1726-1733`） | 续传入口另有 206 校验 `start==pm.Have && end==total-1 && total==pm.Size`（`stream.go:210-219`） | `internal/gateway/stream.go:832-842,896-898,1726-1733` |
| `saveBody()` 整份落盘 | 不解析（非流式路径） | `resp.ContentLength>=0` 时读到的 `n` 必须相等，否则失败 | 不校验 | 最终 `ExpectSHA` 与 `checkDigest` | `internal/gateway/gateway.go:2258-2261,2279-2286` |
| `fetchRegistryArtifact()` | 不解析 | 长度不符失败 | 不校验 | `ExpectSHA` + `checkDigest` | `internal/gateway/replica.go:572-603` |
| `streamBody()` 最终摘要 | — | — | — | `ExpectSHA` 不符丢弃 partial/Blob abort（`1454-1470`）；上游声明摘要不符 `checkDigest` 同处理（`1472-1485`） | `internal/gateway/stream.go:1431-1485` |

- `parseContentRange` 只接受 `bytes <start>-<end>/<total|*>`；缺前缀/缺总长/缺区间/区间倒置均报错；`total=="*"` 返回 `-1`：`internal/gateway/stream.go:1869-1900`。
- **结论**：现有 `switchAcceptable` 没有 `Content-Encoding`、重复头、`Content-Type`、`Cache-Control/Pragma` 检查；这些只在 `validateRecoveryResponse` 的恢复路径存在。A1 的 §7.3 硬校验需要在目标 Range 响应上补齐（`taskbook-R0.1-base.md:374-383`）。

## 4. 候选资格约束（RangeCap / Preferred / Trust / Redirect / Realm·Token / withRegistryPolicy）

### 4.1 RangeCap

| 环节 | 行为 | 证据 |
|---|---|---|
| DB 列来源 | `sources.range_cap`、`range_at` 进入 `SourceStat`（SQL 选出并 Scan） | `internal/store/sources.go:285-298`（普通）、`334-357`（caps）、`404-438`（registry） |
| 进入 Candidate | `Candidate{RangeCap: st.RangeCap, RangeAt: st.RangeAt, ...}` | `internal/scheduler/scheduler.go:873` |
| 换源硬资格 | `switchCandidates()` 只保留 `t.c != nil && t.c.RangeCap == 1`；`0`（不支持）/`-1`（未测）一律排除 | `internal/gateway/watch.go:307-334`，尤其 `328` |
| 换源实际派发 | 另要求 `t.c.Preferred`（星标）；`peerMedianBps` 同伴集合也要求 `Preferred` | `internal/gateway/watch.go:268,412` |
| 并行预检写回 | 200 且无 Content-Range → `noteRangeCap(t, 0)`；合法 206 → `noteRangeCap(t, 1)` | `internal/gateway/parallel.go:838-844,850-863,947-969` |
| 负缓存 | `rangeKnownOff` 只在 `RangeCap==0` 且 `RangeAt` 未过期时跳过探测；`RangeTTL<=0` 不启用 | `internal/gateway/parallel.go:926-932,934-939` |
| 任务书 | 3.5.36 保留 `RangeCap==1` 资格，A1 目标必须 `RangeCap==1` | `taskbook-R0.1-base.md:109`、`§11.2` |

### 4.2 Preferred（星标）

- 换源候选要求 `Preferred`：`internal/gateway/watch.go:268`（peer median）、`381-382`（skipReason）、`412`（trySwitch 循环）。
- 并行降级判断：星标源不在分片预检结果中时，默认回落单流；仅连续慢才降级：`internal/gateway/parallel.go:104-129`（`109` 过滤 `!Preferred`）。
- 竞速/副本：`internal/gateway/registryrace.go:151`、`internal/gateway/replica.go:303-305` 使用 `Preferred` 决定参与资格。
- 排序层：`Preferred` 在 `orderN` 中位于 GroupRank 之后、Score 之前：`internal/scheduler/scheduler.go:1025-1027`。

### 4.3 Trust

- 级别定义：`-1` 内容不符、`0` 未验证、`1` 仅可用、`2` 内容一致、`3` 长期一致；窗口 7 天，`TrustProven` 需 `OK7>=5 && Digest7>=5`：`internal/store/trust.go:10-16,28-31,58-71`。
- 来源：`checks` 按 `sampleKind(kind)` 聚合 `ok=1 AND tier>=2`、`digest_ok=1`、`digest_ok=0 OR blob_ok=0`：`internal/store/trust.go:33-56`。
- **不是准入过滤条件**：候选生成 SQL 不过滤 Trust；`orderN` 只在 `Score` 完全相等时按 `Trust` 降序：`internal/scheduler/scheduler.go:1028-1032`。分数不同时分数优先（测试 `internal/scheduler/trust_order_test.go:27-39`）。
- 3.5.36 P0 契约只改 Sticky/performance-degraded 层，保留既有 Trust 同分语义：`taskbook-R0.1-base.md:520-528`。

### 4.4 Redirect policy / RedirectTrust

| 约束 | 证据 |
|---|---|
| 生产默认信任表只含 2 条官方 CDN 精确条目：`docker.io -> production.cloudfront.docker.com`、`ghcr.io -> pkg-containers.githubusercontent.com` | `internal/redirecttrust/table.go:3-36` |
| `Default()` 永不为 nil；空表即全部拒绝；无通配符/后缀/IDNA；条目必须四元组 `(scope, source_id, logical_host, kind)` 完全相等 | `internal/redirecttrust/redirecttrust.go:1-5,34-58,89-160` |
| Gateway 构造时 `o.RedirectTrust` 为空则用 `redirecttrust.Default()` | `internal/gateway/gateway.go:282-285` |
| Registry 请求的 `CheckRedirect` 统一走 `applyRedirectPolicyWithTrust` | `internal/gateway/gateway.go:310-332`（`323-326`） |
| 跳数上限 5；缺少上一跳/策略缺失 fail closed | `internal/gateway/gateway.go:728-750`（`738-740`、`741-749`） |
| 官方直连（`sourceID=0`）：按 `classifyOfficialRedirect` 分类；跨 Origin 只允许命中官方 CDN allowlist；CDN 跳删除 `Authorization`/`Cookie` | `internal/gateway/gateway.go:763-821`；`internal/gateway/redirect_classify.go:45-71`；`internal/redirecttrust/redirecttrust.go:197-199` |
| 候选源（`sourceID>0`）：跨 Origin 一律拒绝（GW-02，指标 + 日志 + `ErrPolicyMissing`）；同 Origin 需 `classifyCandidateRedirect` + `sameEndpointPolicy` + `RedirectPolicy` | `internal/gateway/gateway.go:824-863`；`internal/gateway/redirect_classify.go:73` |
| 任务书 | 不得为 A1 建立绕过 `withRegistryPolicy` 或重定向复检的新拨号路径 | `taskbook-R0.1-base.md:112,383` |

### 4.5 Realm / Token / `withRegistryPolicy()`

| 约束 | 证据 |
|---|---|
| `withRegistryPolicy` 入口：`plan==nil` 直接返回；Registry plan 缺显式 `logicalHost` 失败（`policy_host_missing`）；`plan.Registry && identityHost==""` 失败（`identity_host_missing`） | `internal/gateway/gateway.go:927-944` |
| 官方直连（`sourceID==0`）：`policyResolver().Resolve(ctx,0,host)`；可选的 `TargetPolicyResolver.ResolveTarget`；错误 fail closed；`LogicalHost=host` | `internal/gateway/gateway.go:954-987` |
| 候选源（`sourceID>0`）：`target` 必须非 nil（否则 `target_missing`）；解析器必须实现 `TargetPolicyResolver`（否则 `resolver_unsupported`）；`ResolveTarget(ctx, sourceID, host, target)` 失败 fail closed | `internal/gateway/gateway.go:988-1017` |
| 默认 scheme 为 https | `internal/gateway/gateway.go:1018-1021` |
| 明文 HTTP 只允许：`p.AllowPlainHTTP` 且 `p.SourceOrigin` 非零且与本次 target 完整 Origin 相等；否则 `plain_http_denied` | `internal/gateway/gateway.go:1022-1032` |
| 身份构造：官方 `NewOfficialIdentity`（Origin 只能来自 `plan.LogicalUpstream`）；候选 `NewCandidateIdentity(sourceID, host)` | `internal/gateway/gateway.go:1033-1065` |
| 写入 context：`WithRegistry`、`WithPolicy`、`WithIdentity`、`WithRegistryRequestIdentity`、官方额外 `WithInitialOfficialSnapshot`，并写 `RedirectHopState`（初始阶段） | `internal/gateway/gateway.go:1066-1081` |
| 候选 SQL 准入要求 `source_realm_policy` 存在（endpoint 绑定、host 匹配） | `internal/store/sources.go:343-345`（docker/ghcr caps）、`416-418`（foreign registry） |
| docker/ghcr 其他 SQL 资格：`enabled=1`、`retired=0`、`status IN ('usable','degraded')`、`c.enabled=1`、`effective_status='Supported'`、`registry_path_mode IN ('native','host_prefix')`、`source_health` 连续失败 `< HealthFails(3)`、存在可用 Endpoint | `internal/store/sources.go:334-348`，`HealthFails=3` 于 `81-83`，Endpoint 可用性于 `215-232` |
| 认证执行点：`registryAuthTransport.RoundTrip` 要求 Registry 请求带合法 `RedirectHopState`，否则 503 `auth_policy_missing`；`NoReauth` 跳删 `Authorization`/`Cookie` | `internal/gateway/registryprivate.go:206-241` |
| 匿名优先：先不带认证头发请求；仅 401/403 才走 Challenge | `internal/gateway/registryprivate.go:243-251` |
| 403 且无 Challenge 不重试；无 scheme → `auth_challenge_missing` | `internal/gateway/registryprivate.go:254-262` |
| Realm 校验：`policy.Allows(ru)` 失败 → `auth_realm_denied` | `internal/gateway/registryprivate.go:266-277` |
| `PolicySnapshot.Allows`：拒绝空 scheme/host、userinfo；HTTP Realm 必须 `AllowPlainHTTP && SourceOrigin` 完整相等；HTTPS 同 Host 按 CanonicalHost+scheme；显式白名单同 Host+scheme（HTTPS 忽略端口） | `internal/v2auth/policy.go:97-152` |
| 默认官方 Realm 白名单来自 `DefaultRealmsFor(logical)` | `internal/v2auth/policy.go:85-91`；`internal/v2auth/auth.go:150-174` |
| Token 端点规则：最多 3 跳、只允许同源 HTTPS、跨源重定向拒绝；Basic 只发往 Token 端点，来源变化清除 | `internal/gateway/registryauth.go:215-220,267-283` |
| Token 缓存 key 绑定 `SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen/GuardGen/TransportGen`，避免跨源/跨凭据串用 | `internal/gateway/registryauth.go:26-42` |

## 5. 与 3.5.36 A1 的差异摘要

1. `digestFromHeader()` 不含 `Docker-Content-Digest`，且只用 `Header.Get`；A1 需新 Blob 专用解析（唯一值、仅规范 `sha256:<64hex>`、与 Claim/Ref/ExpectSHA 一致），不修改通用函数：`taskbook-R0.1-base.md:356-365`。
2. 现有 `switchAcceptable()` 只做 206 + Content-Range(start/end/total) + Content-Length + ETag/SHA 兜底；没有 Content-Encoding/重复头/Content-Type/Cache-Control 硬校验；A1 §7.3 需在目标 Range 响应上补齐：`taskbook-R0.1-base.md:374-383`。
3. 现有恢复响应校验 `validateRecoveryResponse()` 已覆盖 identity/重复头/multipart/no-store，但 `have=0` 允许严格 200；A1 目标只接受 206（§7.3）。
4. 候选资格继续复用 `RangeCap==1`（换源）+ `Preferred`（实际换源）；`Trust` 仅是 Score 同分 tie-break，不是准入过滤；重定向与 Realm/Token 继续走 `withRegistryPolicy` + `redirecttrust` + `registryAuthTransport`，不新增旁路。
