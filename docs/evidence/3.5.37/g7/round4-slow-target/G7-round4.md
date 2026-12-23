HEAD=c9ea337c951264b6a07354d4360dc5adb596fb20
argv: round4 G7 summary (direct selection + staging takeover NOT_TRIGGERED proofs)
ts: 2026-12-23T16:00:00+0800

# G7 第四轮（直连选真慢首源后原配置接管尝试）3.5.37 空DB无口令路径

HEAD=c9ea337c951264b6a07354d4360dc5adb596fb20（见各证据文件头；cur 二进制 50f30efa…9859719 = HEAD 重编，fb25614 二进制 e47f096e…ed1a0；template DB 134e0ec4…32966，schema 3.5.27）。
口径：全新空DB独立目录（模板DB拷贝）+127.0.0.1 高端口+静态二进制；**min_size_mb=8 原配置，全程未使用 64**；真实上游仅只读 GET；未读生产 DB/配置/密钥（docker inspect 前后均为 2026-12-22T02:01:10.977269732Z|ghcr.io/zggnh12345/mirror-lens:3.5.36）；watch_mbps=10 watch_sec=5 switch_min_file_mib=8（round1/round3 口径不变）；未改仓库源码、未改配置门槛、未造慢源。不覆盖 round1/round2/round3。

## 0) 直连选源（先进 staging 前落盘；证据 direct-probe.jsonl + direct-probe-targeted.jsonl）

方法：模板源池 36 源逐源 manifest GET + 无 Range 全量单流 29.8MB（SHA 校验）+ Range 0-8388607 ×3 + 中段 Range；再对 37/38/39 补测，对 31/39/36/29 做全尾 Range（bytes=OFF-END）头校验。trust_env=False。

### 真慢首源：dockerproxy.cool（id=36）
- manifest 200（digest 541f4bc6…）；全量单流 200，bytes=29795825，SHA=973cd1c1…d55 ✓，total=433.753s，**0.0655 MiB/s**（里程碑：4MiB@52.456s → 8MiB@114.933s → 12MiB@169.692s → 16MiB@245.625s → 20MiB@309.280s → 24MiB@376.062s → 28MiB@432.621s；逐窗均 <<1MiB/s 且远低于 watch_mbps=10 判慢窗）。
- Range 8MiB ×3 均 206+DCD 匹配（1.37/1.24/1.29 MiB/s，中位 1.2877）；中段 Range 206+DCD；全尾 Range 头合格（见下）。慢是全量单流特性（单连接慢），Range 小段可达 ~1.3MiB/s——首源按全量单流口径判慢成立（<1MiB/s 且明显低于 watch 10）。
- 注：定向复测的第二次全量被外层 timeout 截断未写行（direct-probe-targeted.jsonl 末行 note 已如实登记）；慢源判定基于 direct-probe.jsonl 的全量行 + targeted 的 Range/尾头行，不补造。

### 合格目标：hub4.nat.tf（id=39，同源）
- manifest 500（不影响 Blob 链）；全量 200 bytes=29795825 SHA ✓ **1.7502 MiB/s**；Range 8MiB ×2 均 206：CR=bytes 0-8388607/29795825，CL=8388608，DCD=sha256:973cd1c1…（精确匹配），CT=application/octet-stream，CC=max-age=31536000, no-cache（validateHandoverResponse 只拒 private/no-store，此值通过），无重定向（同源 []）。
- 全尾校验（probeOffset 任意偏移的等价头形）：
  - off=10000000：206，CR=bytes 10000000-29795824/29795825，CL=19795825（=total−off），DCD 精确匹配，单值头齐全。
  - off=0：206，CR=bytes 0-29795824/29795825，CL=29795825，DCD 精确匹配。
  - 即对任意 probeOffset，validateHandoverResponse（internal/gateway/handover.go:585-625，HEAD=c9ea337）所需五要素（206 / 单 CR 精确重建 / CL=total−off / DCD=ExpectSHA 单值 / 无 private·no-store）在直连下成立；handoverCandidateEligible（handover.go:378-390）前置（Preferred=1、RangeCap=1、ID≠0、ID≠当前源）在 staging 手术置位后成立。
- 排除的快源：docker.fnnas.com（id=31）全量 18.585 MiB/s、206+DCD 全合格，但 302→docker-cache2.fnnas.com 跨 Origin，候选源跨 Origin 维持 GW-02 拒绝（internal/gateway/gateway.go:829-856；round3 已实证），接管链不可达 → 不选。docker.367231.xyz（id=29）206 全合格但 DCD 缺失 → validate 必拒，不选。hub.1panel.dev（id=37）全量仅 131072B 未完（慢且未证完整交付）→ 不选。
- 第三轮慢源 dockerproxy.net（id=3）本轮直连全量 3.9646 MiB/s（仍 <watch 10 但 >1）：里程碑窗最高约 8MiB 窗口 >3MiB/s，与 round3 归因一致；本轮改用真慢的 36。

### staging 子集（显式标注，仅改源启用/排序/能力行）
- slow=36 dockerproxy.cool，target=39 hub4.nat.tf；仅改 sources.enabled/preferred/status/range_cap、sched_order manual[36,39]、两源 docker.io caps Supported/native（takeover.json surgery_rows 留痕）。首轮只给目标置 Supported 时慢源 caps=Unknown 致候选为空全 403，失败轮原样保留在 superseded-403-caps-recovery/（takeover-403.json + speed-pairs-403.jsonl），修正后重跑——非造慢、非改门槛，仅补齐调度入场条件。

## 1) G7-2 开关开冷 Blob 接管（min_size_mb=8，真实 socket 同一 29.8MB Blob）

- 实例 r4-g72-on（switch=true 子集冷缓存）：http=200 bytes=29795825 sha_ok=True **total=297.695s**，ttfb=11.02s，X-Ml-Source=dockerproxy.cool，X-Ml-Cache=MISS（无 Etag/DCD 头回显，与 round3 同形）。
- 里程碑/逐窗采样速率（takeover.json window_rates_4mib，4MiB 窗）：
  - 0→4MiB：67.846s，0.0590 MiB/s（远低于 watch 10MiB/s 判慢线，持续 >5s 窗）
  - 4→8MiB：90.938s，0.0440 MiB/s
  - 8→12MiB：107.744s，0.0371 MiB/s
  - 12→16MiB：24.889s，0.1607 MiB/s
  - 16→20MiB：1.787s，2.2384 MiB/s；20→24MiB：1.177s，3.3985 MiB/s；24→28MiB：1.583s，2.5268 MiB/s（末段提速，但前 16MiB 已持续判慢窗 ≫5s，前段证据充分）
- 日志：并行填充退回单流（3 台源里只有 0 台支持分片）；**probeStart（P3 前沿判慢发起探测）=0、handover_count=0、无后台交接接管行、无放弃行**。未观测 probeOffset/handoverOffset/接管完成行 → **NOT_TRIGGERED**（字面）。
- 三类完成态：并行预取完成=false / 前沿交付完成=true（字节+SHA）/ 交接真正完成=false。
- 归因（回源代码，不改代码/不造慢）——本轮首源**确实达判慢窗**（前 4 窗均 <0.2MiB/s ≪ watch 10MiB/s、窗长 ≫5s，slowMeasured 的窗口速率条件成立），但仍零探测。单流 A1 准入 blobHandoverEligible（internal/gateway/handover_controller.go:319-331）非并行路径要求 RecoveryOwned && RecoveryHealthy && Have==0；RecoveryHealthy/Owned 来自冷恢复会话（streamHandoverWiring stream.go:88-102：rec!=nil 且 !failed && !completed），冷恢复会话仅在 qualifyRecovery（blob_recovery.go:57）通过且上游首响应头非 private/no-store 时建立（stream.go:1056）。本轮观测面内**无任何恢复会话建立/保留日志行**（全文 grep 恢复 meta/preserved/reset 均为 0），且所有 on 轮均退回单流后仍零 probeStart——与 round3「退回单流后 A1 未判慢」不同，本轮是判慢窗已达但准入未放行：最可能拦截点为冷恢复会话未建立（recoveryOwned=false → blobHandoverEligible=false → MaybeStart 在 slowMeasured 之前短路，handover_controller.go:336-339）。日志无逐项拒绝原因行，故只能记为「准入拦截（最可能 recoveryOwned），无直接拒绝日志」级归因，不升格为已证缺陷行号结论。此为本轮新增可证伪线索，交后续源码级定位（需在 staging 加观测或看 qualifyRecovery 逐项），本轮不改源码。
  - 另注：并行预检「0 台支持分片」与直连 206+DCD 合格并存：预检 1B Range 在 5s 窗内未回/未过（慢源 TTFB 直连 6.6s、全量首字节慢），属预检超时把慢源判为不支持分片；单流首源仍是 36（X-Ml-Source 实证），不影响首源判慢结论。

## 2) G7-8 N=3 预登记交错配对（on/off, off/on, on/off；同 Blob 同子集；每轮冷缓存+模板拷贝）

| 轮 | on total_s | off total_s | on handover | 备注 |
|---|---|---|---|---|
| pair1 | 52.480 | 1.655（403，164B，sha 不符） | 0 | off 轮候选为空回源失败（日志：调度候选为空+registry-1 目标地址不允许访问），无效轮 |
| pair2 | 48.684 | 65.713 | 0 | 两轮均完整交付 |
| pair3 | 53.747 | 54.350 | 0 | 两轮均完整交付 |

- 逐轮三类完成态均为 并行预取完成=false / 前沿交付完成=true（有效轮）/ 交接真正完成=false；逐窗速率见 speed-pairs.jsonl window_rates_4mib（on/off 有效轮前段窗均 <1MiB/s，持续判慢）。
- valid_pairs=[]（pair1 off 无效 + on 轮 handover 全 0）→ **G7-8: NOT_DEMONSTRATED**（中位改善≥10% 且无单轮劣化>5% 且 on handover≥1 合取未满足）。原始中位（全部轮，含无效 pair1-off）：on 中位 52.480s，off 中位 54.350s，原始改善 3.44%，且 handover=0 不得记提速。

## 3) 开关关对照（G7-3）与 fb25614 对照

- off 独立轮（switch=false 子集冷缓存）：ConnectionResetError（Errno 104），无 http/bytes/sha——同 pair1-off 型候选不稳定（本轮外层连接被重置）。日志无 A1 探测、无后台交接行、无 KindHandover 租约行（probe=0 handover=0 failure=0）。
- fb25614 二进制同 Blob（子集）：http=200 bytes=29795825 sha_ok=True total=450.92s，X-Ml-Source=dockerproxy.cool；逐窗均 <0.12MiB/s（慢源单流全程慢），无接管（基线无此功能，符合预期）。
- 头字节对照：on 与 fb 两者 Content-Length/Content-Type/Accept-Ranges/X-Ml-Cache(MISS)/X-Ml-Source(dockerproxy.cool) 一致、SHA 同为 973cd1c1…d55（仅 Date/X-Request-Id/耗时不同；Etag 仅 on 轮响应头缺失系网关侧头策略，与 round3 一致）。off 轮因连接重置无头可比。
- **G7-3: FAIL（对照不完整）**——off 独立轮连接重置 + pair1-off 403 候选为空，两条 off 路径均未给出完整交付对照，不满足「开关关无探测/无租约 + 与 fb25614 头/字节/SHA 一致」的合取（前半满足：off 两日志均无探测/接管行；后半因 off 无完整响应不成立）。不以 raw 中位或 fb 单轮冒充 off 对照通过。

## 4) 配置路径（G7-4）

- nokey 实例回读默认 false；经真实 API PUT parallel.seamless_switch=true 200 applied，回读 true 且文件落盘 seamless_switch: true，重启回读 true；文件 min_size_mb: 8（config-path.json）。Schema diff（fb25614..HEAD internal/store/schema,cmd/db-migrate,go.mod/go.sum）空，模板 schema 3.5.27（75687cb9…7814）。TestMainWiresSeamlessSwitch + TestSeamlessSwitchConfigLoad PASS（named-tests.txt，RC=0）。**G7-4: PASS**。

## 5) 资源补测（G7-6，沿用 round2/round3 口径）

- 全新实例空载 60s before：FD n=74（socket=64）。一次全量冷下载：http=200 bytes=29795825 sha_ok=True total=11.072s（全池口径，X-Ml-Source=dockerproxy.net）。
- after1（+2s）：FD n=56，delta=-18。after2（再等 100s，超 IdleConnTimeout=90s）：FD n=18（socket=8），delta=-56；RSS 增量(after2−before)=6.5MiB ≤64MiB。
- **字面判据（after2 与 before 差 ≤±2）：FAIL**（delta=-56 超带）。
- 回收证据（单独记，不改判据）：socket 64→8 的回落发生在 >90s 空闲连接超时之后，文件类 FD 回落至基线以下（before 基线含启动探针空闲连接），非句柄泄漏；与 round2/round3 churn 同型。**G7-6: FAIL**（字面）。

## 汇总（逐项判定）

- 直连选源：真慢首源 dockerproxy.cool（id=36，单流 0.0655MiB/s<1MiB/s 且 ≪watch 10）+ 合格目标 hub4.nat.tf（id=39，206+DCD+全尾头合格、同源）——选源证据落盘 direct-probe.jsonl / direct-probe-targeted.jsonl。
- G7-2 开关开接管：**NOT_TRIGGERED**（min_size_mb=8 原配置，probe/handover 均为 0；首源逐窗实证达判慢窗，但单流 A1 准入拦截嫌疑未放行探测，无 probeOffset/handoverOffset）。
- G7-3 开关关对照：**FAIL**（off 两路均未完整交付作对照；无探测/无接管半边成立，字节/头对照半边不成立）。
- G7-4 配置路径：**PASS**。
- G7-6 资源：**FAIL**（字面 ±2；回收证据单列 churn）。
- G7-8 speed N=3：**NOT_DEMONSTRATED**（valid_pairs=[]，on handover 全 0；原始中位改善 3.44% 不计提速）。
- G7-evidence：**FAIL**（G7-2 未触发 + G7-3 对照不完整 + G7-6 字面 FAIL；G7-4 PASS）。G7-speed：**NOT_DEMONSTRATED**。不得记 G7 PASS。
- 仅代表隔离 staging 空DB路径；不代表生产全量验证/生产默认开启。本轮不改源码、不 push/tag/merge/部署、不读生产 DB/配置/密钥；evidence 目录 docs/evidence/3.5.37/g7/round4-slow-target/，含被取代首轮 403 证据子目录 superseded-403-caps-recovery/。

证据文件：direct-probe.jsonl direct-probe-targeted.jsonl takeover.json speed-pairs.jsonl config-path.json named-tests.txt resource.json G7-round4.md（本文件）；superseded-403-caps-recovery/{takeover-403.json,speed-pairs-403.jsonl} 原样保留。round1/round2/round3 未覆盖。
RC=0
