# OB-03 文档关闭证据

所有者裁决：Discover 固定公网 feed，始终使用 public-only Guard；按独立安全边界文档关闭。

## 核验事实（本地未推送 HEAD b016ff8 之后）

1. **feed 编译期固定**：`internal/discover/sources.go:7` 定义未导出 `var feeds = []feed{...}`，共 8 条固定 URL；`internal/discover/discover.go:101,104` 直接遍历该切片。
2. **无用户自定义入口**：全仓 Go 代码中 `feeds` 仅出现在 `internal/discover/{sources.go,discover.go,ssrf_test.go}`；测试仅在包内临时替换，配置文件、API、CLI 均无 feed URL 字段或 setter。
3. **固定出站 Guard**：`internal/discover/discover.go:19` `var feedGuard = safehttp.Default()`；`internal/safehttp/safehttp.go:98` `Default() = New(Options{})`，即 `AllowPrivate=false`、`AllowLoopback=false`。
4. **拨号层实际 IP 检查**：`safehttp.go` 的 `dialerFor` 在 `Control` 中解析实际连接 IP 并调用 `CheckIP`；私网/回环/组播/链路本地一律拒绝。
5. **每跳重定向重检**：`safehttp.go:315-324` 的 `CheckRedirect` 先查外层 10 跳守卫、再查本客户端上限，并对每跳 `req.URL` 调用 `check`。
6. **与 probe.allow_private 隔离**：`probe.allow_private` 只进入 `internal/probe/probe.go:102` 的探测客户端；Discover 的 `feedGuard` 不读取该配置，也不继承其放宽值。

## 边界
- 仅说明当前 Discover 边界；不为此增加内网放行能力。
- 未来若引入可配置 feed，必须重新审查出站边界并重开 OB-03。
- 此关闭不含 P2-4/P2-6（FakeIP 生产链已裁决延期/范围外）。
