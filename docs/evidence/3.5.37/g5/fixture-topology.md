# G5 fixture-topology

- 任务书 SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（冻结值未改）；G5 只读，未改仓库源码。
- G5 运行记录 HEAD `368873bd85b991666d6ab5803cc522009e13ed0d`（G4 冻结 HEAD）；验收期间外部并发提交：`c9d6e43`（临时回退让行闸）→ `b27a4ed`（临时删除 §7.4 HTTP2 测试）→ `e39c716`（回退 368873b 的循环等待修复，当前 HEAD）。当前 HEAD 与 368873b 差 57 行（`internal/gateway/parallel.go`），具名测试与 §7.4 于当前 HEAD `e39c716` 复跑全绿；race 专项与 G5Runtime 资源实跑于 `c9d6e43`，需在当前 HEAD 复跑确认（见 `g5-summary.md` OPEN）。

## 真实 TCP socket 面（抽查）

| 夹具 | 文件:行 | 拓扑 | 结论 |
| --- | --- | --- | --- |
| `g5RealServer` | `internal/gateway/g5_acceptance_test.go:305-337` | `httptest.NewServer`（真实 TCP 监听）+ `g5Client()` `http.Client`（`DisableKeepAlives:true`，`internal/gateway/g5_acceptance_test.go:352-357`）经 `srv.URL+path` 真实 TCP 请求 | 真实 TCP，非 Recorder |
| `h2NoHijackServer` / `h2NoHijackClient` | `internal/gateway/http2_no_hijack_test.go@368873b:42-77` | `httptest.NewUnstartedServer` + `EnableHTTP2=true` + `StartTLS()` + `ForceAttemptHTTP2=true`，断言 `resp.ProtoMajor==2`，`noHijackH2Writer` 无 Hijacker | 真实 TCP/TLS/ALPN h2，非 Recorder |
| `abortconn_test.go` | `internal/gateway/abortconn_test.go:46,105` | `httptest.NewServer` + `http.Get`；`abortResponse` 经 `http.NewResponseController(w).Hijack()` + `(*net.TCPConn).SetLinger(0)`（`internal/gateway/abortconn.go:29-38`）产生 RST | 真实 TCP + Hijack/RST |
| `TestR04H2AbortHandler` / `TestR04H2EndToEnd` | `internal/gateway/gateway_3530_test.go:437`、`gateway_3530_h2_test.go:41` | `httptest.NewUnstartedServer` + TLS/h2；`panic(http.ErrAbortHandler)` 路径 | 真实 TCP/h2 |
| T01–T24 具名夹具（抽查） | `internal/gateway/p3_named_test.go:59,91,130,145`、`p2b_named_test.go:42,100,156,192,244,289,336,378,502,564,606,674`、`p2a_delivery_test.go:118,246`、`handover_controller_test.go:259` | 单元级状态机/账本/控制器/流内容夹具，未见 `httptest.NewServer` / 真实 TCP 连接；部分使用 `ResponseRecorder` 系旧夹具（如 `internal/gateway/gateway_test.go:104`、`digest_consensus_test.go:104`） | 具名 T 用例本身不是统一真实 TCP 客户端夹具；§7.1「客户端必须经真实 TCP」由 G5Runtime/HTTP2/abortconn 夹具承载 |

## 断流两路径

1. **RST / hijack + SetLinger(0)**：生产 `internal/gateway/abortconn.go:29-38`；`TestAbortResponseResetsConnection` / `TestAbortResponseCloseOnce`（`internal/gateway/abortconn_test.go:46,105`）实跑 PASS；`G5RuntimePostHandoverAbortRealTCP` / `G5RuntimeTruncatedContentLengthRealTCP` 客户端实测 `read: connection reset by peer`（`g5-runtime.log`）。测试侧未见显式 `SetLinger(0)` 注入（由生产 `abortResponse` 触发）。
2. **panic(http.ErrAbortHandler)**：生产 `internal/gateway/abortconn.go:53-62`（仅 `http.ServerContextKey` 存在时 panic）；`TestHTTP2NoHijackAbortAndOrdering` 实测 `rec==http.ErrAbortHandler`、`12x/31` 读错误 `stream error: ... INTERNAL_ERROR`；`TestR04H2AbortHandler` 实跑 PASS。

## 注入阈值登记（§7.1/§3.3）

- T20 `TestDrainTimeoutEntersQuarantined`：`internal/gateway/p2b_named_test.go:505` `drainTimeout=50*time.Millisecond` + `p2bClock.advance(100ms)`（fake clock，未 sleep 等 30s）。
- T07 `TestProbeSuccessDrainTimeoutNoEarlyCommit`：`internal/gateway/handover_controller_test.go:259-327` 注入短 drainTimeout + fake clock（生产默认 30s 未改）。
