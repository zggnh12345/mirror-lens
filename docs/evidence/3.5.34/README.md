# Mirror Lens 3.5.34 证据归档

- 任务书：`docs/3.5.34-unattended-delivery-R0.1.md`（提交 `cebd96d`，SHA-256 `537c8886ce143210b40de053fa70d2e59f9abaa7be66c2d95fff8b7e30ea88bc`）
- 代码基线：`34967317b7fbf80b76ba2f1904e9b82bff119562`（main）
- 实现提交：`8d3564e`（调度代次/缓存）、`fd49dba`（信任中转 pin 迁移/可见性）、`f311179`（HTTP/2 健康检查/降级）、`b588933`（版本 3.5.34）；
  独立复核修正：`009d2d9`（WARN 告警、真实 socket 测试、启动漂移巡检、fail-closed 覆盖）、`910c61c`（GET http.NoBody 降级）、`37d2455`（G5 运行日志输出）
- 复核二轮修正：`114847b`（stream 重选测试直达 upstreamRequestFrom、并发迁移、漂移 goroutine 仅 WithConfig 生产启动）
- G6 性能补齐：补充任务书 `docs/3.5.34-unattended-delivery-R0.2-G6.md`/`R0.3-G6.md`/`R0.4-G6.md`；性能修复 `9dd1e18`（`tried` map 按需分配）、`1f63e61`（回调合并为单指针保持 Engine 尺寸类）
- 门禁绑定 HEAD：`1f63f705de048d411f6fa9cfbeccd64bd6f7980d`（代码 HEAD `1f63e610fe370ccf5124eb44568760d76479f728`）
- 工具链：`go1.27.3 linux/amd64`；门禁运行 `TMPDIR=/tmp`

## G0 取证

- `g0/http2-production-log-analysis.txt`：生产日志样本中 18 条 `timeout awaiting response headers` 的时间段、
  来源与重复请求统计（18 条集中在 12-18 16:22:35–16:31:18；同请求最多重复 3 次）。
- `g0/http2-wedge-repro.log`：Go 1.27.3 本地静默 TCP 代理 + HTTP/2 复现：默认反复
  `http2: timeout awaiting response headers`（conns=1）；`SendPingTimeout` 使其摘除并新连接成功；
  只设 `PingTimeout` 无效；HTTP/1.1 下一次请求即可新开连接。
- `g0/http2-wedge-probe.go.txt`：复现探针源码（说明性副本，不参与编译）。

## G4 门禁（HEAD 1f63f70，代码 HEAD 1f63e61，日志见 g4/）

- `gofmt.log`：`gofmt -l .` 无输出，RC=0
- `vet.log`：`go vet ./...` RC=0
- `build.log`：`go build ./...` RC=0
- `test.log`：`go test ./... -count=1` RC=0（36 个包 ok，8 个无测试包，含 3 个 tools）
- `race.log`：`go test -race ./... -count=1` RC=0（36 个包 ok，8 个无测试包）
- `count20_*.log`：受影响具名测试 `-count=20` 全 RC=0（scheduler/runner/gateway/api/store/safehttp）。
  说明：`-count=20` 按本次新增与关键回归测试具名执行；全套 gateway 单轮约 126s、api 约 32s，
  整包 20 轮不现实，未伪称整包 20 轮。
- `binary.log`：`CGO_ENABLED=0` 静态构建成功；`readelf -l` 无 interpreter；`--version` 输出
  `mirror-lens 3.5.34`；二进制 SHA-256 `0ca3db9133725af8a985da065edc8f4a10513fbf166bfed93b3c683a528f7946`（构建产物不入库/不入交付包）。
- `version-assertions.log`：Go 文件中无 `3.5.33` 残留；版本常量与断言为 `3.5.34`。
- `callsite-classification.txt`：写口分类与 ArchiveSource/Wake 既有语义确认。
- 注：`count20_*.log` 为受影响具名测试子集（非整包 20 轮），每份日志头部保留完整 CMD；整包网关单轮约 126s、API 约 32s，本环境不伪造整包 20 轮。

## G5 受控验收证据（标题见 g5/）

- `h2-silent-fallback.log`：真实 `ServeRaw` gateway 入口（Guard + PTransport + SNI router）与钉住客户端，
  经真实 TLS/HTTP2 socket + 静默代理；日志记录 `上游 HTTP/2 连接失效（GET 127.0.0.1:...），已降级 HTTP/1.1 重试一次`，
  同一请求成功且不落官方源。
- `probe-health-inflight.log`：运行期 `InvalidateCandidates` 不推进 epoch，在途请求拿到完整响应；
  同时验证全部候选失败时 fail-closed、不重复派发已尝试源。
- `legacy-pin-migration.log`：空 `pin_host` confirmed 旧行仅 IP 一致才保持 confirmed（INFO），
  不一致/非公网转 pending（WARN），解析失败进迁移窗口（WARN），confirmed 不因 DNS 漂移自动改 pin；
  窗口内 unresolved 为 warning 语义而非 paused。
- `rollback-old-store-read.log`：在基线 `34967317...` 工作树用旧版 `store.ListTrustedRelays` 读取含
  confirmed/pending 迁移行的库，状态与 IP 均可读（回滚兼容验证）；注入测试源码与命令归档在
  `rollback-old-store-read.go.txt`。
- `stream-reselect-counterfactual.log`：临时禁用 `stream.go` 跨代 `tried` 跳过后两用例均失败
  （`hitsA=2`、`origin-body`），证明测试覆盖的是 `stream.go` 重选路径而非 `/raw/` mock 路径。

## G6 性能对照（`g6/PERFORMANCE.md`）

- R0.2 试跑同版 A/A 噪声超门限，判无效留痕 `g6/r02-invalid/`；R0.3 正式对照因 `BenchmarkG6RoundLifecycle100` B/op +16（p_adj=0.007）判 FAIL 并留痕 `g6/r03-attempt1-fail/`；修复 `9dd1e18`、`1f63e61` 后 R0.4 重跑：24 项单侧检验 Holm 校正无显著变慢（最小 p_adj=0.210，其次 0.905），`PASS`。
- 基线/候选 7 轮交错原始日志 `g6/r03-aa.log`、`g6/r04-formal.log`，解析脚本/结果 `g6/analyze_r03.py`、`g6/r04-analysis.json`，二进制 SHA `g6/BINARIES-SHA256.txt`，冻结记录 `g6/R04-FREEZE.txt`。
- 硬门槛：只允许提升或持平、任何指标不允许降低、不设固定百分比容忍带；点估计波动不写成提升。


## G5 全量实机验收（`g5-real/README.md`，所有者 2026-12-19「授权」）

- 真实 NAS Docker 宿主机上的隔离 staging 容器 `ml-accept-3.5.34`（镜像 `mirror-lens:3.5.34-acceptance`，代码 HEAD `1f63e61`，label revision/version 匹配），无宿主 bind mount；生产容器保持 `3.5.33` 未动，未做生产切换/部署。
- 数据：生产 `mirror-lens.db`/`secret.key`/`config.yaml` 流式复制到 staging 卷（副本 integrity_check=ok）；仅在 staging 副本重置管理员密码（值不记录）并造两条 legacy 空 `pin_host` confirmed 行验证迁移两条分支。
- 结果：容器 `--version`=3.5.34 commit 1f63e61、`/healthz` ok；凤凰城 INFO 保持 confirmed、春川 WARN 转 pending，API/DB/真实浏览器面板告警一致；真实网络 Docker Hub manifest + 3.87MB layer 由 `X-Ml-Source: 凤凰城` 供货且 SHA-256 匹配，第二次 `X-Ml-Cache: HIT`；真实运行日志出现 HTTP/2 静默失效后 HTTP/1.1 降级重试；探测活跃期间 8/8 manifest 200，无 UPSTREAM_TIMEOUT/panic；面板总览/设置/加速器真实浏览器加载。
- 证据：`g5-real/environment.txt`、`startup-version-health.log`、`migration-and-trusted.txt`、`browser-ui.txt`、`browser-settings-trusted.png`、`real-network-proxy.log`、`runtime-logs.txt`。验收后 staging 容器/卷与临时副本已清理。

## 范围与回滚

- 无 Schema 变更、无新配置键；`ResponseHeaderTimeout` 保持 20s；HTTP/2 全局开启、无按源例外。
- 三个问题的提交分别可 `git revert`；问题 2 的迁移只写 `sources.pin_host`/pin 状态列，旧版可读。

## 残余风险（如实登记）

- 12-18 16:22 那条 HTTP/2 连接最初为何静默（中转边缘或网络路径）尚未证实；本版关闭的是
  「静默后被 Go 1.27.3 持续复用」这一放大路径与降级能力。
- 未进行生产部署、未推送、未打 tag、未合并 main（超出本次授权）。

## 独立复核记录

- `reviews/REVIEW-1.md`：首轮只读复核（CHANGES_REQUIRED），发现 WARN 级别、真实 socket 测试、启动漂移巡检、G5 证据等缺口。
- `reviews/REVIEW-2.md`：二轮只读复核（CHANGES_REQUIRED），指出 `stream.go` 重选验收测试误走 `/raw/` 路径未覆盖 `upstreamRequestFrom`。
- `reviews/REVIEW-3-PASS.md`：三轮只读复核（VERDICT: PASS，无 P0/P1 发布阻断）；确认 R1 关闭、无回归、证据与 114847b 绑定一致，残余 P2/P3 列为非阻断。
- `reviews/REVIEW-5-PASS.md`：五轮只读复核（VERDICT: PASS，无 P0/P1 阻断）；独立核对实机证据来自真实 NAS 环境、生产容器未动、真实 Docker Hub 摘要/层哈希与日志一致、真实浏览器/迁移/降级证据自洽；P2/P3 为证据完善建议（派生镜像来源说明、截图字体/面板、宿主信息、8/8 逐请求对齐、未覆盖边界登记），不阻断。
- `reviews/REVIEW-4-PASS.md`：四轮只读复核（VERDICT: PASS，无 P0/P1 阻断）；复核 G6 性能补齐（R0.2 无效/R0.3 FAIL/R0.4 PASS）、两处性能修复、G4/G5 重跑与证据哈希；P2/P3 文档性建议已在复核后修正（恢复 callsite/rollback 源码、修正 p_adj 数值与包数表述、补充口径修订说明）。
- 评审基线 HEAD 620b097（仅 docs/evidence 变更；代码 HEAD 1f63e61）；其后本目录新增 REVIEW-4 与文档修正均为 docs-only 变更，代码摘要不变。
