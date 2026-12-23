# G7 第二轮（官方源可用性探测 + 资源补测）3.5.37 空DB无口令路径

HEAD=6b5c33fef2745487c20f5eed760483efb8484fdd  ts=2026-12-23T13:45:31+0800
口径：全新空DB独立目录(模板DB拷贝,seed 26源)+127.0.0.1高端口+CGO静态二进制(3.5.37, sha256以resource/takeover实例复用同一bin为准,见round1 staging-build)。未读生产DB/配置/密钥(仅docker inspect StartedAt/镜像只读快照)。上游仅只读GET/HEAD: 种子manifest/1B Range/8MiB Range + 官方匿名token(public pull scope)manifest/Range; CDN签名query与token不落盘(URL脱敏去query)。地址脱敏: redirect_chain去userinfo/query。

## 1) 源池补测 (G7-1)

| id | 源 | manifest | 1B Range | 8MiB×3(仅manifest=200) | digest头/匹配 | TTFB中位s | 速率中位MiB/s | RangeCap | 合格 |
|---|---|---|---|---|---|---|---|---|---|
| 1 | docker.m.daocloud.io | 401 | 401 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 2 | docker.1ms.run | 401 | 401 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 3 | dockerproxy.net | 500 | 200 CR=None cap=0 | skipped(manifest≠200) | - match=None | None | None | None | no |
| 4 | docker.xuanyuan.me | 403 | 403 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 5 | hub1.nat.tf | 502 | 502 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 6 | docker.1panel.dev | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 7 | docker.1panel.top | 429 | 429 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 8 | docker.fxxk.dedyn.io | 401 | 401 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 9 | dockerproxy.cn | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 10 | dockerpull.org | 404 | 404 CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 11 | docker.1panel.work | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 12 | docker.anye.icu | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 13 | docker.hpcloud.cloud | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 14 | docker.rainbond.cc | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |
| 15 | docker.unsee.tech | None | None CR=None cap=None | skipped(manifest≠200) | - match=None | None | None | None | no |

官方源:

| 源 | token/manifest | blob层digest/size | 1B | 8MiB | 合格 |
|---|---|---|---|---|---|
| registry-1.docker.io | token=200 manifest=200/200 ct=application/vnd.oci.image.index.v1+json | blob=sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55 size=29795825 | 1B http=206 CR=bytes 0-0/29795825 cap=1 | 8MiB×3=[206, 206, 206] median=3.3034MiB/s cap=1 | YES |
| ghcr.io | token=403 manifest=None/None ct=None | blob=None size=None | 1B http=None CR=None cap=None | 8MiB×3=[] median=NoneMiB/s cap=None | no |

合格判据: 8MiB Range三连中至少一连206且Content-Range以bytes 0-开头 + 中位速率≥1MiB/s(RangeCap=1)。G7-1判定: **PASS(官方源口径)/FAIL(种子源口径)** (覆盖完整=True, 15/15行在册=True; 合格种子=[], 合格官方=['registry-1.docker.io'])。按任务书字面判据(种子15源无合格Range源→FAIL(环境不可达)): 种子源仍无合格源记FAIL; 官方registry-1.docker.io补测合格(见下行)使严口径下源池整体可达。不合并掩盖: 两口径并列。

## 2) 资源补测 (G7-6, §7.3)

- 新实例空载60s后 before: VmHWM=31536KiB, FD n=75 socket=65 file(db=4,cache=2,log=0,other=2) anon=2 other=0
- 一次全量冷下载: http=200 bytes=29795825 sha_ok=True ttfb=4.164s total=11.896s err=None
- after1(结束+2s): VmHWM=33828KiB, FD n=56 socket=46 file(db=4,cache=2,log=0,other=2) anon=2 other=0, delta=-19
- after2(再等100s, 超IdleConnTimeout=90s@internal/gateway/pin.go:239,250): VmHWM=37320KiB, FD n=12 socket=2 file(db=4,cache=2,log=0,other=2) anon=2 other=0, delta=-63
- RSS VmHWM增量(after2-before)=5.65MiB; FD判定(after2与before差≤±2): **FAIL**。 after1@2s delta=-19(socket 65->46,下载结束连接已开始回收,非新增泄漏) + after2@102s(>90s IdleConnTimeout, pin.go:239,250)全部回收至 socket 65->2: 连接池churn/空闲连接超时回收, 非句柄泄漏; 但§7.3字面判据after2-before≤±2仍FAIL(before基线含启动探针空闲连接65个socket,回收后跌破基线), 如实记FAIL+churn说明
- 每采样点完整fd列表见 resource.json(fds before/after1/after2三段, socket/文件分类计数如上)。进程停止后已退出核验=True; 生产StartedAt/镜像前后: 2026-12-22T02:01:10.977269732Z|ghcr.io/zggnh12345/mirror-lens:3.5.36 -> 2026-12-22T02:01:10.977269732Z|ghcr.io/zggnh12345/mirror-lens:3.5.36。

## 3) G7-2 开关开冷Blob接管 / G7-8 N=3配对

模式=full-pool(official-only or single qualified seed) surgery_pair=None (min_size_mb=64强制单流, amendment-2)。
- G7-2开关开冷拉1轮: bytes=29795825 sha_ok=True handover_count=0 probe=[] abandon=[]。判定: **NOT_TRIGGERED**。
- G7-8 N=3交错配对(on/off,off/on,on/off,每轮冷缓存+模板DB拷贝): valid_pairs=[] median改善=None% worst退化=None% → **NOT_DEMONSTRATED** (判据: 中位改善≥10%且单对退化≤5%且on轮handover≥1)。逐轮明细见takeover.json。

## 4) 与第一轮对照

| 项 | 第一轮(round1-empty-db) | 第二轮(round2-official) |
|---|---|---|
| G7-1 源池 | FAIL(15行齐但manifest多401/403/404/429/502/超时,8MiB未跑,仅dockerproxy 200全量RangeCap=0) | PASS(官方)/FAIL(种子,见§1两口径) |
| G7-2 接管 | NOT_TRIGGERED(on-full并行退回单流handover=0;subsetA探测后目标401放弃) | NOT_TRIGGERED |
| G7-6 资源/FD | FAIL(before74→after83@2s delta+9,VmHWM 31404→35228KiB;未等IdleConnTimeout) | FAIL(before=75 after1=56(+2s,delta-19) after2=12(+102s,delta-63)) |
| G7-8 speed | NOT_DEMONSTRATED(valid_pairs=0,on轮handover全0) | NOT_DEMONSTRATED |

## 汇总

- G7-1: **PASS(官方源口径)/FAIL(种子源口径)**
- G7-2: **NOT_TRIGGERED**
- G7-6: **FAIL** (2s内超限记连接池churn: after1@2s delta=-19(socket 65->46) + after2@102s(>90s IdleConnTimeout, pin.go:239,250)全部回收至 socket 65->2: 连接池churn/空闲连接超时回收, 非句柄泄漏; 但§7.3字面判据after2-before≤±2仍FAIL(before基线含启动探针空闲连接,回收后跌破基线), 如实记FAIL+churn说明)
- G7-8: **NOT_DEMONSTRATED**
- 仅代表隔离staging空DB路径; 不代表生产全量验证/生产默认开启。本轮不改源码、不push/tag/merge/部署、不读生产DB/配置/密钥。
- 证据文件: source-matrix.jsonl official-probes.json resource.json takeover.json G7-round2.md(本文件). round1证据未覆盖。
