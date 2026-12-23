# G7 第三轮（原配置真实接管尝试）3.5.37 空DB无口令路径

HEAD=6b5c33fef2745487c20f5eed760483efb8484fdd ts=2026-12-23（见各证据文件头）
口径：全新空DB独立目录（模板DB拷贝，seed 源池）+127.0.0.1 高端口+静态二进制 cur=3.5.37 sha256=50f30efade7989b0f46d8a278835217531cf82f450585d10d7abaef0b9859719、fb25614=3.5.36 sha256=e47f096ecb89949b07c4b2f1c1b06001268e153bd583e81948a0785e880ed1a0（takeover.json bins）。**min_size_mb=8 原配置，全程未使用 64**；真实上游仅只读 GET；未读生产 DB/配置/密钥（仅 docker inspect StartedAt/镜像只读快照，前后均为 2026-12-22T02:01:10.977269732Z|ghcr.io/zggnh12345/mirror-lens:3.5.36）。第二轮 min_size_mb=64 强制单流样本按任务书 §9.3/§4 作废，本轮不覆盖 round1/round2。

## 子集构造（显式标注，仅改源启用/排序）

- 合格目标（官方）：registry-1.docker.io 第二轮已证合格（token200 manifest200，1B 与 8MiB Range 全 206，中位 3.3034MiB/s，RangeCap=1；docs/evidence/3.5.37/g7/round2-official/official-probes.json），但官方在本机接管链不可达：handoverCandidateEligible 要求 Preferred+RangeCap=1+ID≠0 的候选源（internal/gateway/handover.go:380），validateHandoverResponse 要求 Docker-Content-Digest（handover.go:625），而官方 Range 经 307→CDN 落地后无该头（本轮直连实测 206 但 DCD=None）。官方-only 路径预检即退回单流（only official），无法观测接管。
- 子集（任务 §9.2-2 允许）：慢源 dockerproxy.net(id=3，200 全量、无 Range、单流慢) + 合格目标 hub4.nat.tf(id=39，同源 206+Docker-Content-Digest，直连 8MiB 约 3.6–4.7MiB/s)。仅改 sources.enabled/preferred/status/range_cap、sched_order manual[3,39]、目标 caps Supported/native（takeover.json surgery_rows/caps39/realm39 留痕）。
- 被取代轮（原样保留不覆盖）：fnnas(id=31) 302→docker-cache2.fnnas.com 命中 GW-02 candidate_cross_origin_deny（internal/gateway/gateway.go:829-856）→ takeover-superseded-fnnas-gw02.json / speed-pairs-superseded-fnnas-gw02.jsonl；资源子集三轮因 60s 空载探针改写 health/caps 致候选为空 403 → resource-superseded-tier-*.json（最终资源实例改全池，与第二轮口径一致）。

## 1) G7-2 开关开冷 Blob 接管（min_size_mb=8，真实 socket 同一公开 Blob 29.8MB）

- 实例 r3-g72-on（switch=true 子集冷缓存）：http=200 bytes=29795825 sha_ok=True ttfb=4.404s total=21.772s，X-Ml-Source=dockerproxy.net。
- 日志：并行填充退回单流（3 台源里只有 0 台支持分片；dockerproxy.net HTTP 200、Content-Range="" 不参与分片）；**probeStart=0、handover_count=0、无后台交接接管行**。未观测 probeOffset/handoverOffset/接管完成行 → **NOT_TRIGGERED**。
- 三类完成态：并行预取完成=false / 前沿交付完成=true（字节+SHA）/ 交接真正完成=false（含旧代退出、偏移、Owner 速度、探测结果、触发原因均无；最终 SHA=973cd1c1…d55，总耗时 21.772s）。
- 归因（不改代码、不造慢）：本轮首源 dockerproxy.net 单流实际不慢（里程碑 4MiB@7.9s→总量 8MiB 窗口约 >3MiB/s，未达 watch_mbps=10 判慢窗），且并行预检因目标源未进预检 srcs（0 台支持分片）退回单流后 A1 未判慢，故无探测。源速漂移致 handover=0 按 §9.3 记 NOT_DEMONSTRATED/NOT_TRIGGERED，不放宽门槛。

## 2) G7-8 N=3 预登记交错配对（on/off, off/on, on/off；同 Blob 同合格目标子集；每轮冷缓存+模板拷贝）

| 轮 | on total_s | off total_s | on handover |
|---|---|---|---|
| pair1 | 9.921 | 11.392 | 0 |
| pair2 | 10.473 | 20.554 | 0 |
| pair3 | 10.815 | 12.902 | 0 |

- 逐轮三类完成态均为 并行预取完成=false / 前沿交付完成=true / 交接真正完成=false（明细 speed-pairs.jsonl + takeover.json）。
- 原始中位 on=10.473s off=12.902s，原始改善 18.83%，但 **on 轮 handover_count 全 0** → 按判据「on 轮更快但 handover=0 不得记提速」（选源/单流差异，非接管收益），valid_pairs=[] → **G7-8: NOT_DEMONSTRATED**（中位改善≥10% 且无单轮劣化>5% 且 on handover≥1 的合取未满足）。

## 3) 开关关对照（G7-3）

- off（switch=false 子集冷缓存）：http=200 bytes=29795825 sha_ok=True total=11.442s；日志无 A1 探测、无后台交接行、无 KindHandover 租约行（probe=0 handover=0 failure=0）。
- fb25614 二进制同 Blob（子集）：http=200 bytes=29795825 sha_ok=True total=11.203s。
- 头字节对照：三者 Content-Length/Content-Type/Accept-Ranges/Etag/X-Ml-Cache(MISS)/X-Ml-Source(dockerproxy.net) 一致（SHA 同为 973cd1c1…d55；仅 Date/X-Request-Id/耗时不同）。**G7-3: PASS**（开关关无探测/无租约 + 与 fb25614 头/字节/SHA 一致）。

## 4) 配置路径（G7-4）

- nokey 实例回读默认 false；经真实 API PUT parallel.seamless_switch=true 200 applied，回读 true 且文件落盘 seamless_switch: true，重启回读 true；文件 min_size_mb: 8（config-path.json）。Schema diff（fb25614..HEAD internal/store/schema,cmd/db-migrate,go.mod/go.sum）空，模板 schema 3.5.27。TestMainWiresSeamlessSwitch + TestSeamlessSwitchConfigLoad PASS（named-tests.txt，RC=0，go test . ./internal/config）。**G7-4: PASS**。

## 5) 资源补测（G7-6，沿用第二轮口径，判据字面与回收证据分开）

- 全新实例空载 60s before：VmHWM=29832KiB，FD n=63（socket=53，file_db=4 cache=2 other=2，anon=2）。
- 一次全量冷下载：http=200 bytes=29795825 sha_ok=True total=8.142s（X-Ml-Source=dockerproxy.net）。
- after1（+2s）：VmHWM=32380KiB，FD n=51（socket=41），delta=-12。
- after2（再等 100s，超 IdleConnTimeout=90s@internal/gateway/pin.go:239,250）：VmHWM=35588KiB，FD n=34（socket=24），delta=-29；RSS 增量(after2-before)=5.62MiB ≤64MiB。
- **字面判据（after2 与 before 差 ≤±2）：FAIL**（delta=-29 超带）。
- 回收证据（单独记，不改判据）：after1@2s delta=-12 且 after2@102s（>90s）socket 53→24、count 63→34，文件类 FD 不变（db=4/cache=2/other=2/anon=2）：空闲连接超时回收至基线以下（before 基线含启动探针空闲连接），非句柄泄漏；与第二轮 churn 同型。完整 fd 列表见 resource.json。**G7-6: FAIL**（字面）。

## 汇总（逐项判定）

- G7-1 源池：第二轮官方口径 PASS / 种子口径 FAIL（本轮沿用，未重测；见 round2 G7-round2.md §1）。本轮新增：fnnas/hub4/dockerproxy.cool 等同源 Range+Digest 子集源直连实测（GW-02 与同源性见上）。
- G7-2 开关开接管：**NOT_TRIGGERED**（min_size_mb=8 原配置，probe/handover 均为 0）。
- G7-3 开关关对照：**PASS**。
- G7-4 配置路径：**PASS**。
- G7-6 资源：**FAIL**（字面 ±2；回收证据单列 churn）。
- G7-8 speed N=3：**NOT_DEMONSTRATED**（valid_pairs=[]，on handover 全 0；原始中位改善 18.83% 不计提速）。
- G7-evidence：**FAIL**（G7-2 未触发 + G7-6 字面 FAIL；G7-3/G7-4 PASS）。G7-speed：**NOT_DEMONSTRATED**。不得记 G7 PASS。
- 仅代表隔离 staging 空DB路径；不代表生产全量验证/生产默认开启。本轮不改源码、不 push/tag/merge/部署、不读生产 DB/配置/密钥。

证据文件：config-path.json named-tests.txt takeover.json speed-pairs.jsonl resource.json G7-round3.md（本文件）；被取代轮 *-superseded-*.json/jsonl 原样保留。round1/round2 未覆盖。
