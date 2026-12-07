# TOKEN-GEN 独立顾问 B 报告（只读，不构成批准/实施授权）

- 身份：顾问 B（deleg_d6fcb0b6 / sa-1-7bf08cc6）
- 基线：HEAD `beffcc24f34f0f4bbe508ef7505d9ffbac15d653`（`git rev-parse HEAD` 实测；`git status --short` 为空）
- 工作树：`/opt/data/cache/scratch/3.5.27-impl`
- 独立性：未读顾问 A 报告，未读任何 A 产物；只读项目代码/任务书/G0/G2 证据；唯一写入本文件；未改项目、未提交
- 问题口径（与 A 同题，独立重述）：FIP-011 / R-10 要求 Token cache 绑定 Endpoint / Policy / **Guard / Transport generation**；当前 `tokenKey` 只有 Endpoint/Policy/Cred 代际，没有 Guard/Transport 代际。需判定该缺口在 HEAD 是否真实、是否可达，并给出最小修复、测试与风险。

## 0. 结论

1. **契约缺口成立**：`tokenKey` 没有 Guard/Transport generation 字段；`registryAuthTransport` 也没有任何 generation 身份；`gateway.New()` 构造 `TokenGuard`/`tokenRT` 后不记录代际。FIP-011 的“cache key 增代际”未完成。
2. **HEAD 运行时不可达，严重度应按 P2/latent 计，而不是当前可利用的 P1**：
   - Token cache 是每个 `gateway.New()` 私有创建的（`internal/gateway/gateway.go:287`），不跨 Gateway 共享；
   - `TokenGuard`/`tokenRT` 在进程内只构造一次（`main.go:441`、`gateway.go:263-267`），全仓没有 Guard/Transport 热切换或重建入口；
   - 进程重启后内存 cache 自然清空。
   因此当前不存在“旧 Guard/Transport 代际复用旧 token”的实际路径。该缺口是**契约形状与未来共享/热切换正确性**问题，不是现网可利用漏洞。
3. **建议做最小 key 绑定，不建完整 §5.9 代际子系统**：在 `tokenKey` 增加 `GuardGen`/`TransportGen`，由 `gateway.New()` 在构造 Token Guard/Transport 时分配一个进程内唯一的“Token 装配代际”，并在 `registryAuthTransport` 中携带；测试证明不同代际不共享 token。完整配置代际切换（旧池关闭、线性化点、失败回滚）仍是 §5.9 的独立工作，不应在本决策内伪装完成。
4. 不建议只加两个恒为 0 的字段冒充闭合；也不建议把 generation 放进 `PolicySnapshot`（策略层不应知道 Transport 生命周期）。

## 1. 根因（file:line，HEAD `beffcc2`）

| # | 根因 | 位置 | 事实 |
|---|---|---|---|
| R1 | `tokenKey` 缺 Guard/Transport 代际 | `internal/gateway/registryauth.go:29-39` | 结构体只有 `SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen`；没有 Guard/Transport 字段。注释仍停留在“11a 两个 Gen 恒为 0”，未随 FIP-011 更新。 |
| R2 | `registryAuthTransport` 没有代际字段 | `internal/gateway/registryprivate.go:157-166` | 只有 `base/tokenRT/tokens/priv/neg/resolver/now/ua`；无法表达“当前 token 由哪一代 Guard/Transport 取得”。 |
| R3 | `tokenCacheKey()` 只复制策略快照字段 | `internal/gateway/registryprivate.go:175-187` | 入参只有 `PolicySnapshot + realm/service/scope`，返回的 key 不可能带 Transport 身份；调用点在 `:250-253`，`makeKey` 也没有 transport 上下文。 |
| R4 | `gateway.New()` 构造 Token Guard/Transport 后不记录代际 | `internal/gateway/gateway.go:263-267`、`:283-292` | `tokenGuard := o.TokenGuard`（为空回退 `guard`）；`tokenRT := tokenGuard.Client().Transport`；随后直接注入 `registryAuthTransport`，没有 generation 变量、没有递增点。 |
| R5 | `safehttp.Guard` 没有 generation/identity | `internal/safehttp/safehttp.go:39-49` | `Guard` 只有 `o Options` 与 `nets`；`New()` 不分配任何实例代际。若要把“Guard 代际”做成真实对象身份，这是最小缺口；但本报告的推荐方案不要求改 safehttp。 |
| R6 | Token 连接池已独立，但没有代际隔离证明 | `internal/gateway/gateway.go:267`、`internal/gateway/registryprivate.go:168-173` | `tokenEndpoint()` 优先返回 `tokenRT`；HEAD 生产路径 `tokenRT` 来自独立 `TokenGuard.Client().Transport`（`main.go:441`），所以 FIP-009 的“独立 Transport/连接池”已基本成立。缺的是“新代不得复用旧 cache”的 key 证明，而不是 Transport 仍共用。 |
| R7 | cache 私有性使缺口当前不可达 | `internal/gateway/gateway.go:287` | `tokens: newTokenCache(o.TokenCacheMax)` 在 `gateway.New()` 内创建；`tokenCache` 没有全局单例、没有注入入口。新 Gateway 必然新 cache，旧代 token 不可能被新代读到。 |

补充事实（用于定级）：
- `tokenCache.get()` 只按 `tokenKey` 命中（`registryauth.go:117-154`）；`invalidate()` 按完整 key 删除（`:157-162`）；`invalidateHost()` 按 Host 清理（`:165-179`）。key 缺代际时，若未来 cache 被共享/复用，旧 token 会被直接命中。
- 现有隔离测试只覆盖 Host / CredGen / Source / Endpoint / PolicyGen：`internal/gateway/tokencache_reuse_test.go:13-109`、`internal/gateway/registryauth_test.go:142-189,561-581`；没有 Guard/Transport generation 用例。
- G0 原文已指出“基线无独立 Guard，缺陷不可触发”（`docs/evidence/3.5.28/registry-token-path-inventory.md:128`）。HEAD 在 `e8bfdf1` 后已有独立 `TokenGuard`，但“无 generation 切换”这一不可达条件仍成立，所以结论从“无独立 Guard”更新为“有独立 Guard、无代际切换”。

## 2. 最小修复方案（推荐 M1：只做 key 绑定 + 装配代际）

目标：让 token cache key 在结构上包含 Guard/Transport 代际，并让代际有一个真实、可测试的来源；不引入完整配置热切换。

### 2.1 `internal/gateway/registryauth.go`

`tokenKey` 增加两个字段（保持结构体可比较，可直接作 map key）：

```go
type tokenKey struct {
    SourceID     int64
    EndpointID   int64
    EndpointGen  int64
    Host         string
    Realm        string
    Service      string
    Scope        string
    CredGen      int64
    PolicyGen    int64
    GuardGen     uint64
    TransportGen uint64
}
```

同步更新 `:25-28` 注释：说明这两个字段标识 Token Guard/Transport 装配代际，0 仅用于测试/旧构造，生产由 `gateway.New()` 分配非零值。

### 2.2 `internal/gateway/registryprivate.go`

1. `registryAuthTransport` 增加字段：

```go
type registryAuthTransport struct {
    base         http.RoundTripper
    tokenRT      http.RoundTripper
    tokens       *tokenCache
    priv         PrivateAuthOptions
    neg          *negCache
    resolver     v2auth.PolicyResolver
    now          func() time.Time
    ua           string
    guardGen     uint64
    transportGen uint64
}
```

2. 把 `tokenCacheKey` 从自由函数改为方法（或保留自由函数并增加两个 `uint64` 参数；方法改动更集中）：

```go
func (t *registryAuthTransport) tokenCacheKey(p v2auth.PolicySnapshot, realm, service, scope string) tokenKey {
    return tokenKey{
        SourceID:     p.SourceID,
        EndpointID:   p.EndpointID,
        EndpointGen:  p.EndpointGen,
        Host:         p.LogicalHost,
        Realm:        normalizeRealmKey(realm),
        Service:      service,
        Scope:        scope,
        CredGen:      p.CredGen,
        PolicyGen:    p.PolicyGen,
        GuardGen:     t.guardGen,
        TransportGen: t.transportGen,
    }
}
```

3. `:250-253` 改为 `return t.tokenCacheKey(p, ch.Realm, ch.Service, scope)`。`401` 失效重取使用同一个 `key`（`:319-320`），自然仍按代际隔离。

> 不把 generation 放进 `PolicySnapshot`：`PolicySnapshot` 是策略解析结果，Guard/Transport 是 Gateway 装配对象，放进去会造成层间反向依赖，且 `ResolveTarget` 无法知道当前 Transport。

### 2.3 `internal/gateway/gateway.go`

1. 在包级增加（`sync/atomic` 已在 `gateway.go:21` 导入）：

```go
var tokenAssemblyGeneration atomic.Uint64
```

2. `Options` 增加可选覆盖字段（便于测试和未来装配器显式传代际）：

```go
// TokenGeneration 标识 TokenGuard/Transport/连接池的装配代际；
// 0 表示由 New 分配进程内唯一值。任何 Guard/Transport 替换都必须
// 重建 registryAuthTransport 或显式递增该值，禁止原地换 RT 不换代际。
TokenGeneration uint64
```

3. `New()` 在 `tokenRT := tokenGuard.Client().Transport`（`:267`）之后：

```go
gen := o.TokenGeneration
if gen == 0 {
    gen = tokenAssemblyGeneration.Add(1)
}
```

4. 构造 `registryAuthTransport`（`:284-292`）时写入：

```go
guardGen:     gen,
transportGen: gen,
```

说明：Token Guard 与 `tokenRT`/cache 是同一装配单元，当前用一个代际同时填入 `GuardGen`/`TransportGen` 是刻意的；未来若 Guard 与 Transport 可独立替换，再把两个值拆成独立计数器，key 结构无需再改。

### 2.4 不做什么

- 不改 `safehttp.Guard`（M1 不需要；若主控要求“Guard 对象自身带代际”，见 §2.5 M2）。
- 不改 `main.go`（`TokenGeneration` 留 0，由 `New()` 分配）；若未来配置热加载，由装配器传入新值。
- 不改 schema、API、UI、`PolicySnapshot`、`tokenCache` 的 LRU/过期语义。
- 不把 finding 写成 `CLOSED`；实施后仍 `FIXED_PENDING_REVIEW`，须 G3 独立复核。

### 2.5 备选 M2（更严格，但动共享安全原语）

若主控认为“代际必须由 Guard 对象自身拥有，而不是 Gateway 装配计数器”：

1. `internal/safehttp/safehttp.go`：`Guard` 增加 `gen uint64`；包级 `var guardGeneration atomic.Uint64`；`New()` 中 `g.gen = guardGeneration.Add(1)`；新增 `func (g *Guard) Generation() uint64`。
2. `internal/gateway/gateway.go`：`guardGen := tokenGuard.Generation()`；`tokenRT` 用本地包装类型携带独立 `transportGen`（例如 `type tokenTransport struct { http.RoundTripper; gen uint64 }`，构造时 `atomic.AddUint64`）。
3. key 分别填 `guardGen`/`transportGen`。

M2 的语义更贴近“Guard generation”，但会修改被 Probe/Pin/Gateway 共用的 `safehttp`，测试面更大；除非所有者明确要求对象级代际，否则 M1 已足够满足 FIP-011 的 cache key 绑定。

## 3. 涉及文件

| 文件 | 改动 |
|---|---|
| `internal/gateway/registryauth.go` | `tokenKey` 增加 `GuardGen`/`TransportGen`；更新注释 |
| `internal/gateway/registryprivate.go` | `registryAuthTransport` 增加 `guardGen`/`transportGen`；`tokenCacheKey` 改为方法并在 `:250-253` 调用 |
| `internal/gateway/gateway.go` | 包级 `tokenAssemblyGeneration`；`Options.TokenGeneration`；`New()` 分配并注入两个 gen |
| `internal/gateway/registryauth_test.go` | 更新 `TestTokenKeyIncludesEndpoint` 的调用方式；新增 key 代际单测 |
| `internal/gateway/tokencache_reuse_test.go` | 新增共享 cache 的跨代际行为测试（或放同文件） |

无需改：`main.go`、`internal/safehttp`（M1）、`internal/v2auth`、`internal/store`、schema、API、UI。

## 4. 测试（具名，需实跑）

### 4.1 新增

1. `TestTokenKeyIncludesGuardTransportGenerations`（`internal/gateway/registryauth_test.go`）
   - 同一 `PolicySnapshot`/realm/service/scope，`guardGen=1,transportGen=1` vs `guardGen=2,transportGen=1` vs `guardGen=1,transportGen=2`；
   - 断言三个 key 两两不等；同 gen 重复构造 key 相等；
   - 证明两个字段都真正参与 key，而不是只加字段不参与比较。

2. `TestTokenCacheSeparatesGuardTransportGenerations`（`internal/gateway/tokencache_reuse_test.go`）
   - 共享一个 `newTokenCache()`；
   - 两个 `bearerTransport` 使用相同 `base`、相同匿名 `PolicySnapshot`，但 `guardGen/transportGen` 分别为 1/1 与 2/2；
   - 第一次 gen1 请求 → `tokenHits=1`；gen2 请求 → `tokenHits=2`；再次 gen2 → 仍 `tokenHits=2`（同代命中）；
   - 断言两次 `Authorization` token 不同。该用例是“旧代 token 不被新代复用”的直接证据。

3. `TestTokenGenerationAssignedByGatewayNew`（可选，白盒）
   - 连续 `gateway.New()` 两次（最小 Options），通过类型断言取 `*registryAuthTransport`，断言 `guardGen/transportGen` 非 0 且两次不同；
   - 若 `Options.TokenGeneration=7`，断言两者均为 7；
   - 防止未来把分配逻辑删成常量 0。

### 4.2 回归

- `TestTokenCacheSeparatesHosts`（`tokencache_reuse_test.go:13`）
- `TestTokenCacheSeparatesCredGenerations`（`:62`）
- `TestBearerTransportTokenCacheSeparatesPolicyGenerations`（`registryauth_test.go:191`）
- `TestTokenKeyIncludesEndpoint`（`:561`，需随方法签名更新）
- `TestTokenCacheHardLimit`（`registryauth_test.go:24`）
- `TestR02_NoReauthSkipsTokenFetch`（`g2_redirect_test.go:100`）

### 4.3 门禁

```sh
TMPDIR=/tmp go test ./internal/gateway -run 'TestToken|TestBearerTransportTokenCache|TestR02' -count=1
TMPDIR=/tmp go test ./internal/gateway -count=1
TMPDIR=/tmp go test -race ./internal/gateway -count=1
go vet ./...
```

基线实测：`TMPDIR=/tmp go test ./internal/gateway -run 'TestToken|TestBearerTransportTokenCache|TestR02' -count=1` → `ok`（0.083s），说明现有 token 路径测试在当前 HEAD 是绿的，新增用例不会与既有失败混淆。

## 5. 风险与边界

1. **当前不可达，修复是防御性/契约性**：cache 私有 + 无热切换，使缺口在 HEAD 不能触发。若主控要求“只修可利用缺陷”，本项可仅登记 residual；但 FIP-011 已批准且 G2 台账把“TOKEN-P1 Guard/Transport 代际失效”列为未完成，按契约应补 key。
2. **代际语义是“装配代际”，不是完整 §5.9 配置代际**：M1 的计数器在 `gateway.New()` 分配，能保证新 Gateway/新 Token 装配不共享旧 key；但它不覆盖配置热加载的“新代完整构造→线性化切换→旧池关闭→失败回滚”。后者是 R0.26 §5.9 的独立子系统，当前基线根本不存在，不能在本批伪装完成。
3. **原地替换风险**：若未来代码原地替换 `registryAuthTransport.tokenRT` 或 `tokenGuard` 而不重建 transport/不递增 gen，key 仍会复用。缓解：在 `registryAuthTransport` 上加注释与唯一构造入口约束；新增 setter 时必须同时更新 `guardGen/transportGen` 并 `tokens.clear()`。当前无 setter，风险为未来维护风险。
4. **共享 cache 的假设**：M1 的价值在“未来 cache 被共享/复用”时成立；当前每 Gateway 私有 cache，测试用共享 cache 是为了证明 key 语义，不是生产已共享。报告需明确，避免被误读为现网漏洞。
5. **uint64 与测试字面量**：现有大量测试用 `&bearerTransport{base: base, tokens: newTokenCache()}`，新字段零值 0；生产 `New()` 永不为 0。测试中若两个 transport 共享 cache 且都为 0，仍会共享 token（与修复前一致），不要用这种构造写“跨代隔离”用例。
6. **`tokenKey` 结构体变大**：仍是可比较类型，map key 成本可忽略；不会改变 LRU/过期/并发语义。
7. **不涉及 Token 内容/凭据**：本修复只改 key，不改变 `fetchToken()` 的 Basic/Bearer、Redirect 3 跳、Authorization/Cookie 清理；`TestR02` 与 `allows` 系列应保持不变。
8. **未覆盖**：`negCache` 的 key 仍只有 `Host|Mode|CredGen`（`registryprivate.go:276`），没有 PolicyGen/Guard/Transport 代际；它同样是 per-Gateway，当前不可达。若主控要求“认证缓存整体代际化”，应另列 residual，不要在本最小修复中顺手扩大。
9. **不改 `safehttp` 的代价**：M1 的 `GuardGen` 实际是 Gateway 装配计数器，不是 `safehttp.Guard` 的对象身份。若 G3 复核严格要求“Guard 对象自身 generation”，需升级 M2；这属于复核口径风险，不是运行时风险。

## 6. 建议裁定句

> TOKEN-GEN 缺口成立但当前不可达（P2/latent）。最小修复为：`tokenKey` 增加 `GuardGen`/`TransportGen`；`registryAuthTransport` 携带这两个值；`gateway.New()` 用进程内原子计数器分配 Token 装配代际（`Options.TokenGeneration` 可覆盖）；新增 key 与共享 cache 跨代隔离测试。完整 §5.9 配置代际切换不在本批实施，登记 residual。实施后状态 `FIXED_PENDING_REVIEW`，不写 `CLOSED`。

报告文件：`/opt/data/cache/scratch/g2-phase3/advisors/B/TOKEN-GEN.md`（唯一写入；未修改项目、未提交）。
