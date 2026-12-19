# Mirror Lens 3.5.34 证据归档

- 任务书：`docs/3.5.34-unattended-delivery-R0.1.md`（提交 `cebd96d`，SHA-256 `537c8886ce143210b40de053fa70d2e59f9abaa7be66c2d95fff8b7e30ea88bc`）
- 代码基线：`34967317b7fbf80b76ba2f1904e9b82bff119562`（main）
- 实现提交：`8d3564e`（调度代次/缓存）、`fd49dba`（信任中转 pin 迁移/可见性）、`f311179`（HTTP/2 健康检查/降级）、`b588933`（版本 3.5.34）
- 门禁绑定 HEAD：`b588933710dc585cd501ea7495b7ef4e9abd765c`
- 工具链：`go1.27.3 linux/amd64`；门禁运行 `TMPDIR=/tmp`

## G0 取证

- `g0/http2-production-log-analysis.txt`：生产日志样本中 18 条 `timeout awaiting response headers` 的时间段、
  来源与重复请求统计（18 条集中在 12-18 16:22:35–16:31:18；同请求最多重复 3 次）。
- `g0/http2-wedge-repro.log`：Go 1.27.3 本地静默 TCP 代理 + HTTP/2 复现：默认反复
  `http2: timeout awaiting response headers`（conns=1）；`SendPingTimeout` 使其摘除并新连接成功；
  只设 `PingTimeout` 无效；HTTP/1.1 下一次请求即可新开连接。
- `g0/http2-wedge-probe.go.txt`：复现探针源码（说明性副本，不参与编译）。

## G4 门禁（HEAD b588933，日志见 g4/）

- `gofmt.log`：`gofmt -l .` 无输出，RC=0
- `vet.log`：`go vet ./...` RC=0
- `build.log`：`go build ./...` RC=0
- `test.log`：`go test ./... -count=1` RC=0
- `race.log`：`go test -race ./... -count=1` RC=0
- `count20_*.log`：受影响具名测试 `-count=20` 全 RC=0（scheduler/runner/gateway/api/store/safehttp）。
  说明：`-count=20` 按本次新增与关键回归测试具名执行；全套 gateway 单轮约 126s、api 约 32s，
  整包 20 轮不现实，未伪称整包 20 轮。
- `binary.log`：`CGO_ENABLED=0` 静态构建成功；`readelf -l` 无 interpreter；`--version` 输出
  `mirror-lens 3.5.34`；二进制 SHA-256 已记录（构建产物不入库/不入交付包）。

## 范围与回滚

- 无 Schema 变更、无新配置键；`ResponseHeaderTimeout` 保持 20s；HTTP/2 全局开启、无按源例外。
- 三个问题的提交分别可 `git revert`；问题 2 的迁移只写 `sources.pin_host`/pin 状态列，旧版可读。

## 残余风险（如实登记）

- 12-18 16:22 那条 HTTP/2 连接最初为何静默（中转边缘或网络路径）尚未证实；本版关闭的是
  「静默后被 Go 1.27.3 持续复用」这一放大路径与降级能力。
- 未进行生产部署、未推送、未打 tag、未合并 main（超出本次授权）。
