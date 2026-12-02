# Gateway → Endpoint 请求流（3.5.27）

- 证据编号：G7-GATEWAY-FLOW-20261202
- 来源：HEAD `af2ae52` 代码回源
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时间：2026-12-02T10:48Z
- 执行命令/原始输出/退出码：见下方命令块，退出码 0
- 复核人：主控

## 路径

1. `internal/gateway/gateway.go:456 serve` 接收 registry/raw/GH 请求，解析 adapter plan。
2. `gateway.go:843 targets` 取候选目标；`gateway.go:890 parallelTargetsN` 仅在多 Endpoint Node 上并行挑选，单 Endpoint 保持 `base_url` 快路径。
3. `internal/scheduler/scheduler.go` 的 `Candidates`/`Rewrite` 按 Node 候选、Node 内 Endpoint 选择（preferred、健康、TLS/端口）排序；不会跨 Node 共享故障。
4. `gateway.go:1609 openUpstreamAs` 统一拨号、TLS SNI、重定向与凭据边界；`internal/gateway/registryprivate.go` 处理匿名优先、Bearer Challenge、Realm 门禁与 token 缓存。
5. `internal/gateway/registryauth.go` 的 token key 含 EndpointID/EndpointGen/CredGen/PolicyGen，避免跨 Endpoint/代次复用。
6. `withRegistryPolicy`（`gateway.go:756`）按 source/host 绑定 Realm 白名单，`v2auth.PolicySnapshot.Allows` 对未授权 Realm fail-closed。

## 验证锚点

- 隔离双 Bearer Realm + preferred A/B + 故障回退：`docs/evidence/3.5.27/g5/isolated-matrix.md`
- 真实公网 Docker Hub 双 TCP 透传 Endpoint + 停 B 回退/恢复：`docs/evidence/3.5.27/g5/real-external.md`
- IPv6 Realm 方括号修复：`00358a2`；测试 `TestAllowsIPv6RealmCanonicalForms`、`TestResolveTargetIPv6RealmMatchesChallenge`
- 单 Endpoint 快路径性能：`docs/3.5.27-performance-report.md` §1–2
- Token/Redirect/拨号安全：T65–T69、T66–T68 具名测试

## 原始命令

```text
$ rg -n 'func .*targets\(|func .*parallelTargetsN\(|func .*openUpstreamAs\(' internal/gateway
internal/gateway/gateway.go:843:func (g *Gateway) targets(plan *adapter.Plan, prev *store.CacheEntry) []fetchTarget {
internal/gateway/gateway.go:890:func (g *Gateway) parallelTargetsN(plan *adapter.Plan, want int) []fetchTarget {
internal/gateway/gateway.go:1609:func (g *Gateway) openUpstreamAs(...)
```

退出码：0。

## 结论

Gateway 的 Node 候选 → Node 内 Endpoint 选择 → 独立认证/拨号边界成立；隔离与真实外网均验证了 preferred、故障回退和 digest 完整性。
