# §7.4 HTTP/2 具名测试独立审查（3.5.37）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`；审查前 HEAD `1c29547`，新提交后 HEAD `3e149e67493682aaf150137755a7b04423cd6e6a`（`test(3.5.37): 补 §7.4 HTTP/2 无 Hijack 具名测试。`）；工作区干净（`git status --porcelain` 空）。
- 审查范围：冻结任务书 `docs/3.5.37-unattended-delivery-taskbook.md` §7.4（`:357-365`）、§3.11（`:223-227`）、§7.3（`:335-356`）；SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（与冻结值一致）。
- 审查方式：只读（未改仓库任何文件；测试与日志落 scratch）。
- 结论：**PASS**

---

## ① 具名测试存在、非 skip、真实 TCP h2 客户端

- `internal/gateway/http2_no_hijack_test.go:86` 存在 `func TestHTTP2NoHijackAbortAndOrdering(t *testing.T)`；全文件无 `t.Skip`/`SkipNow`/`TODO`/`FIXME`（`grep` 零命中）。
- 真实 TCP + TLS/ALPN h2：`h2NoHijackServer`（`:42-67`）用 `httptest.NewUnstartedServer` + `srv.EnableHTTP2 = true` + `StartTLS()` 起真实 TCP 监听服务，handler 经 `g.ServeRegistry(nw, r)` 进入完整网关链；`h2NoHijackClient`（`:69-77`）取 `srv.Client().Transport` 设 `ForceAttemptHTTP2 = true`，经 `cli.Do(req)` 真实 TCP 请求。**非 `httptest.ResponseRecorder`**。
- 实跑输出确认 `resp.Proto = HTTP/2.0`（`:106-108`、`:163-165` 断言 `ProtoMajor == 2`；日志 `http2_no_hijack_test.go:127,188`）。
- 无 Hijack 判别：`noHijackH2Writer`（`:21-37`）包住原生 h2 writer，自身不实现 `http.Hijacker`，`Unwrap()` 落到同样无 Hijacker 的原生 h2 writer；`:46-48`、`:124-126`、`:176-178` 断言 `supportsHijack(nw)==false`（对应 `abortconn.go:65-79` 沿 Unwrap 链判定），故 `abortResponse`（`abortconn.go:21-24`）必返回 `ok=false`，`abortBlobResponse`（`abortconn.go:53-62`）只能走 `panic(http.ErrAbortHandler)`，命中 §3.11 无 Hijack 路径。

## ② 三条断言实跑有判别力

1. **字节连续 / 整份 SHA**：`:90-127` 上游 `upN.setPhase(2)` 完整 200，客户端 `io.ReadAll` 后 `bytes.Equal(got, blobBytes)`（`:117-119`）与 `sha256.Sum256(got)` 对比 `sha256Hex(blobBytes)`（`:120-123`），另断言 200、连续字节数 31、SHA `4165341f...f25`。任一声称不符即 `t.Fatalf`。
2. **ErrAbortHandler 不死锁**：`:136-188` 上游 `upA.setPhase(0)` 声明全长只吐前半段后真实断流（`gateway_3530_test.go:644,685-694`），触发网关 `abortBlobResponse`（`stream.go:1214,1492,1550,1574,1584,1604,1618,1632`）。handler 包装层 `:49-60` `recover()` 后经 `doneCh` 上报并在 ServeHTTP goroutine 重新 `panic(rec)`；`:180-187` 要求 3s 内收到且 `rec == http.ErrAbortHandler`，否则报「死锁」或「实际 rec=…」。同时 `:167-175` 要求客户端读错误非 nil、非纯 `io.EOF`、实读字节 `< len(blobBytes)`，排除静默成功/伪 EOF。实跑：`实读=15/31 读错误=stream error: stream ID 1; INTERNAL_ERROR; received from peer 收尾=ErrAbortHandler`。
3. **goroutine / FD 回基线**：`:145` 请求前取 `runtime.NumGoroutine()` 与 `g5CountFDs()`（`/proc/self/fd`，`g5_acceptance_test.go:106-113`）；`:191-205` 清空闲连接后等 2s，按 §7.3 统一表阈值 goroutine ±4（`:197-202`，超阈值 dump goroutine stack）、FD ±2（`:203-205`）。实跑 `goroutine 13→13 (Δ0), FD 19→19 (Δ0)`。

## ③ 未改冻结契约与门槛数值

- `git diff --stat 1c29547..3e149e6`：仅 `internal/gateway/http2_no_hijack_test.go | 207 +++++`（纯新增），`git show 3e149e6 -- ':!internal/gateway/http2_no_hijack_test.go'` 为空。
- 任务书、cache、config、store、Schema 与 §7.3 资源门槛数值（±4 / ±2 / ≤64 MiB）零改动；任务书 SHA-256 仍为冻结值。

## ④ 独立实跑

命令：`go test ./internal/gateway -run TestHTTP2NoHijackAbortAndOrdering -count=1 -v`（`$GO=/opt/data/cache/scratch/toolchain/go/bin/go`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`GOFLAGS=-buildvcs=false`）

```
=== RUN   TestHTTP2NoHijackAbortAndOrdering
    http2_no_hijack_test.go:127: ① 正常响应: h2=HTTP/2.0 字节数=31 连续一致 SHA=4165341f4fe8bf7f8dae8d82258ba573db1ec0eb999f6a385c49bc98f8254f25
    http2_no_hijack_test.go:188: ② abort 路径: h2=HTTP/2.0 实读=15/31 读错误=stream error: stream ID 1; INTERNAL_ERROR; received from peer 收尾=ErrAbortHandler
    http2_no_hijack_test.go:206: ③ 资源回收(2s): goroutine 13→13 (Δ0), FD 19→19 (Δ0)
--- PASS: TestHTTP2NoHijackAbortAndOrdering (2.25s)
PASS
ok  github.com/zggnh12345/mirror-lens/internal/gateway 2.252s
RC=0
```

稳定性复核：再次 `-count=1 -v` PASS（RC=0）；`-count=3 -v` 三次全 PASS（RC=0，每次 Δ0/Δ0）。日志：`stage-evidence/g5/review-http2-gotest.log`、`review-http2-gotest-2.log`、`review-http2-gotest-count3.log`。
