# Mirror Lens 3.5.28 G2-C3（R-06）工程实现建议

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`7116a47`（生产代码口径等价 `e2789f6`）
- 审查方式：只读；未修改仓库、未写代码、未提交、未运行测试
- 所有者裁决：`D1=1 / D2=1 / D3=4 / D4=1`
- 结论：**可实施，零 Schema、零新依赖、零 `main.go` 改动**；但上线动作被“首批 CDN 条目逐项取证并批准”阻塞。在空表状态下部署，所有官方跨 Origin 重定向都会按设计返回 503。

---

## 1. 结论先行

1. 新增唯一权威代码数据源 `internal/redirecttrust`：不可变 `Table` + 精确 Host 条目；默认空表；空表、未命中、表无效一律拒绝。
2. 只改官方 `SourceID=0` 的跨 Origin 分支：`classifyOfficialRedirect()` 在返回 `RedirectTargetCDN` 前必须命中 `(scope=official, source_id=0, logical_host, kind=cdn)`，未命中返回 `ErrPolicyMissing + ErrRedirectTargetUntrusted`。
3. 目标 Host 规范化复用现有 `endpoint.FromURL` / `endpoint.CanonicalHost`，保证 allowlist 输入、比较对象、实际出站目标是同一个 `endpoint.Endpoint`；不新增 IDNA，不做通配符/后缀匹配，端口只允许 443。
4. 存储采用**编译期 Go 数据表**，不新增配置键、不新增 DB 表、不改 `go.mod`。条目必须带证据字段，新增条目走代码评审，符合 D1“逐项批准、按 Registry 灰度”。
5. 现有 `TestR01` 与 `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN` 的“`cdn.example` 放行”断言必须改为“空表拒绝”，另加注入测试表后的放行断言；测试 Host 只存在于测试构造的表中，绝不进入生产表。
6. 最大风险是可用性而非安全：空表上线会让 Docker Hub / GHCR 等真实 CDN 302 全部 503。工程上不做隐藏开关，回滚方式是回退二进制；上线前必须由所有者按 Registry 给出首批条目与证据。

---

## 2. 现状锚点（均为当前 HEAD 只读核对）

| 位置 | 现状 | 对 C3 的含义 |
|---|---|---|
| `internal/gateway/gateway.go:695` | `applyRedirectPolicy(r, via, _ bool, resolver)` 是 Registry 重定向唯一裁决入口 | 需要把 trust table 传进来，或新增带 trust 的入口 |
| `internal/gateway/gateway.go:718-728` | 先 `endpoint.FromURL(r.URL)` 得到 `toEP`，官方分支调用 `classifyOfficialRedirect(ctx, rid, toEP)` | 复用这个 `toEP`，不要再解析一次 URL |
| `internal/gateway/gateway.go:747-765` | 官方非 O 目标直接按 `RedirectTargetCDN` 放行，日志写 `legacy.cdn.official` / `legacy_cdn` | C3 的插入点；日志与 basis 必须改 |
| `internal/gateway/gateway.go:756` | 日志明确写“按 legacy CDN 放行” | C3 后该日志只能出现在 allowlist 命中路径 |
| `internal/gateway/gateway.go:185-240` | `Options` 无 Redirect trust 字段 | 增加一个可选字段即可，零 `main.go` 改动 |
| `internal/gateway/gateway.go:242-303` | `New()` 组装策略；`CheckRedirect` 在 `:300-302` 调用 `applyRedirectPolicy` | 在此处把 `Options.RedirectTrust` 归一为默认空表并捕获 |
| `internal/gateway/redirect_classify.go:41-47` | `classifyOfficialRedirect` 只要 `to.Origin() != rid.OfficialOrigin()` 就返回 `CDN + LegacyCDN`，不查任何表 | R-06 的核心缺口 |
| `internal/gateway/redirect_classify.go:35-37` | `redirectTargetError` 已建立 `ErrPolicyMissing + marker` 的双 `%w` 风格 | C3 可沿用并附带 `DenyError` 原因 |
| `internal/v2auth/identity.go:416-472` | `RedirectPolicy(RedirectCDN, ...)` 只校验跳数、GET/HEAD、HTTPS、userinfo；**不校验 443、不查 allowlist** | 不能把 `RedirectPolicy` 当授权；allowlist 必须自己校验端口 |
| `internal/v2auth/redirect_state.go:82-86` | `RedirectTargetBasis` 只有 `None` 与 `legacy_cdn` | 新增 `cdn_allowlist` basis 即可，`Validate()` 只要求非 None |
| `internal/v2auth/redirect_state.go:190-199` | CDN/External 跳要求 `no-reauth && cleared && basis != None` | 命中 allowlist 后仍走同一状态写入，不改不变量 |
| `internal/gateway/gateway.go:2368-2380` | `markPolicyMissing` 写 `X-ML-Error: auth_policy_missing`；`statusFor` 把 `ErrPolicyMissing` 映射为 503 | C3 拒绝自动获得对外 503，无需新错误码 |
| `internal/config/`、`internal/store/` | 无 Redirect trust 配置键、无 DB 表 | 走编译期表可保持零 Schema |
| `internal/registryhost/registryhost.go` | 回源 Host 白名单，含 Docker Hub 别名与 `*.pkg.dev` 受限匹配 | **不得**当 Redirect allowlist；只用于 `rid.LogicalHost()` 口径 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md` | 运行时条目 `0 条`；测试占位全部 `UNVERIFIED` | C3 代码落地后仍是 0 条，直到所有者逐项批准 |

补充事实：

- `R0.26 §5.7.2.1` 写有 IDNA ToASCII 管道，但所有者 `D2=1` 明确本轮 **ASCII-only、不新增 IDNA 依赖**；本报告按 D2 执行，不把 IDNA 写成目标。
- `R0.26 :1542` 要求运行时 allowlist 有唯一权威代码数据源；`redirect-trust-allowlist.md` 只是 G0 取证，不是运行时配置源。
- `R0.26 :1632-1655` 把逐跳状态描述在 `internal/gateway/redirectstate.go`，当前实际是 `internal/v2auth/redirect_state.go`。C3 不应为此迁移文件；只需在文档口径中记录差异，避免评审按旧路径找不到代码。

---

## 3. 代码放置与类型设计

### 3.1 包边界

建议新增独立包：`internal/redirecttrust`。

依赖方向：

```
internal/redirecttrust  ->  internal/endpoint, internal/registryhost
internal/gateway        ->  internal/redirecttrust
internal/v2auth         ->  不依赖 redirecttrust
```

不放在 `internal/v2auth`：allowlist 是 Redirect 出站信任数据，不是认证身份/策略。不放在 `internal/gateway`：任务书要求唯一权威模块，放 gateway 内容易被其他出口复制。不放在 `internal/registryhost`：那是回源准入，语义与规则都不同。

### 3.2 类型与 API（设计签名，不落地代码）

```go
package redirecttrust

type Scope string
const (
    ScopeOfficial  Scope = "official"
    ScopeCandidate Scope = "candidate"
)

type Kind string
const (
    KindCDN      Kind = "cdn"
    KindExternal Kind = "external" // C3 只定义，不接线
)

type Key struct {
    Scope       Scope
    SourceID    int64
    LogicalHost string // RegistryRequestIdentity.LogicalHost()，已规范化
    Kind        Kind
}

type Entry struct {
    Scope       Scope
    SourceID    int64
    LogicalHost string // Registry 逻辑 Host，第 1 个规范化函数
    Kind        Kind
    HostPattern string // 精确目标 Host，第 2 个规范化函数
    Evidence    string // 证据文件/条目/日期，不允许空
}

type Table struct {
    byKey map[Key][]string // 值已规范化、已去重
}

type Match struct {
    Pattern string // 命中的 HostPattern，用于审计日志
}

type DenyReason string
const (
    DenyEmptyTable  DenyReason = "empty_table"
    DenyNoMatch     DenyReason = "no_match"
    DenyBadScheme   DenyReason = "bad_scheme"
    DenyBadPort     DenyReason = "bad_port"
    DenyIPLiteral   DenyReason = "ip_literal"
    DenyInvalidHost DenyReason = "invalid_host"
)

type DenyError struct {
    Reason      DenyReason
    Key         Key
    TargetHost  string
}

func New(entries []Entry) (*Table, error)
func Default() *Table // 生产表；当前为空表，永不返回 nil
func (t *Table) MatchOfficialCDN(logicalHost string, to endpoint.Endpoint) (Match, error)
```

设计约束：

- `Table` 构造后只读；`MatchOfficialCDN` 是纯函数，无 I/O、无时钟、无锁、无懒加载；并发安全。
- `Match` 的 key 固定为 `{ScopeOfficial, 0, logicalHost, KindCDN}`；C3 不提供“外部”或“候选”查询入口，避免误接线。
- `Key`/`Entry` 导出便于审计与测试；`Table.byKey` 不导出。
- `DenyError` 只描述拒绝原因，不携带 URL query/path，避免把签名参数写进错误或日志。

### 3.3 生产表位置

建议 `internal/redirecttrust/table.go`：

```go
var productionTable = mustNew(nil) // 当前 0 条；新增条目必须附 Evidence

func Default() *Table { return productionTable }
```

- 当前 `nil` 即空表；`mustNew` 在初始化时校验条目，非法条目直接 panic（构建/启动失败），不把坏数据带进运行时。
- 将来新增条目只改这个文件；`main.go`、配置文件、DB 均不需要动。
- 生产表禁止出现 `.example` / `.test` / `localhost` / 测试 IP；用测试守卫保证（见 §5.4）。

### 3.4 两个规范化函数，绝不交叉使用

| 操作数 | 规范化函数 | 原因 |
|---|---|---|
| `Entry.LogicalHost`、`rid.LogicalHost()` | `registryhost.Normalize()` | Registry 身份口径，含 Docker Hub 别名；与 `RegistryRequestIdentity` 构造时一致 |
| `Entry.HostPattern`、`to.Host()` | `endpoint.CanonicalHost()` | 目标 Origin 口径；与实际拨号对象同一套规范化；ASCII、小写、去一个尾点、标签校验 |
| 目标完整 Origin | `endpoint.FromURL()` | 现有生产入口；拒绝 userinfo、空端口、非法端口、非 http/https、裸 IPv6 等 |

禁止：

- 用 `registryhost.Normalize()` 规范化 Redirect 目标 Host；
- 用 `endpoint.CanonicalHost()` 规范化 `rid.LogicalHost()`；
- 在调用 `Match` 前自行 `TrimSuffix`、`ToLower`、`SplitHostPort`；
- 用 `to.Host`（含端口）做匹配。

---

## 4. 匹配算法（D2 = ASCII-only，D1 = exact-only）

### 4.1 条目构造 `New`

对每个 `Entry`：

1. `Scope` 只能是 `official` / `candidate`；`official` 必须 `SourceID==0`，`candidate` 必须 `SourceID>0`。
2. `Kind` 只能是 `cdn` / `external`；C3 生产数据只用 `cdn`。
3. `LogicalHost` 非空，经 `registryhost.Normalize()` 后必须成功；用规范化结果作为 key 的一部分。
4. `HostPattern` 非空；显式拒绝 `*`、`*.`、`/`、`\`、`@`、`?`、`#`、`:`、`[`、`]`（不允许通配符、端口、URL 片段）。
5. `endpoint.CanonicalHost(HostPattern)` 成功；再 `netip.ParseAddr(host)`，成功即 IP 字面量，拒绝（IPv4 / IPv6 / IPv4-mapped / FakeIP 段都覆盖）。
6. `Evidence` 非空；空证据视为非法条目，防止“先加白名单再补证据”。
7. 同一 `(Key, HostPattern)` 重复条目返回错误（不静默去重），让复制粘贴错误在 CI 暴露。

> C3 不实现 `match_type` 字段，也不实现后缀/通配符。D1 明确禁止通配符；exact 是唯一类型。若未来所有者批准 `*.suffix`，再新增字段与 DEC，不在本轮预留“可配置但默认关闭”的隐式入口。

### 4.2 目标校验与匹配顺序 `MatchOfficialCDN`

先校验目标，再查表，保证“非法目标”与“表空”可区分，且非法目标在任何表状态下都拒绝：

1. `to.IsZero()` → `DenyInvalidHost`。
2. `to.Scheme() != endpoint.HTTPS` → `DenyBadScheme`。
3. `to.Port() != 443` → `DenyBadPort`（`endpoint.FromURL` 已把缺省端口补成 443；显式 `:443` 也是 443；`:8443`、`:80` 等一律拒绝）。
4. `to.Host() == ""` → `DenyInvalidHost`。
5. `netip.ParseAddr(to.Host())` 成功 → `DenyIPLiteral`。这一步拒绝 IPv4、IPv6、IPv4-mapped IPv6、FakeIP 段；不依赖 DNS 结果，DNS 解析到内网仍由 `safehttp` 拨号层负责。
6. `logicalHost` 非空，且 `registryhost.Normalize(logicalHost) == logicalHost`；不相等 → `DenyInvalidHost`。这防止调用方传 CDN 目标 Host 或未规范化身份；不在这里重新推导身份。
7. `t == nil || len(t.byKey)==0` → `DenyEmptyTable`。
8. 组装 key；无该 key → `DenyNoMatch`（不是空表）。
9. 在 key 的 `[]string` 中逐项精确比较 `to.Host() == pattern`；命中返回 `Match{Pattern: pattern}`，否则 `DenyNoMatch`。

关键性质：

- 无后缀匹配：`cdn.example` 不匹配 `a.cdn.example`、`cdn.example.evil`、`badcdn.example`。
- 无跨键回退：不同 `scope` / `source_id` / `logical_host` / `kind` 不互相命中。
- 无“任意 HTTPS”兜底：allowlist 未命中不会落到 `RedirectPolicy` 的 HTTPS 检查后放行。
- 无 IDNA：`endpoint.CanonicalHost` 对非 ASCII 直接报错；非 ASCII 目标在 `endpoint.FromURL` 阶段即被拒绝，非 ASCII 条目在 `New` 阶段被拒绝。D2 不引入 `golang.org/x/net/idna`。
- 大小写/尾点：全部由 `endpoint.CanonicalHost` 统一处理；目标与条目使用同一函数，不会出现“条目去了尾点、目标没去”的不一致。

### 4.3 方法校验

方法校验不在 `redirecttrust` 重复实现，继续由 `v2auth.RedirectPolicy(RedirectCDN, ...)` 的 `:466-468` 负责（只允许 GET/HEAD）。执行顺序保持现状：先分类/allowlist，再 `RedirectPolicy`；allowlist 命中但方法非法仍然拒绝。

---

## 5. 接线与最小 diff

### 5.1 文件级改动清单

| 文件 | 改动 | 估算 |
|---|---|---|
| `internal/redirecttrust/redirecttrust.go` | 新增类型、`New`、`Default`、`MatchOfficialCDN`、规范化辅助 | 新增 220–280 行 |
| `internal/redirecttrust/table.go` | 生产空表 + `mustNew` | 新增 15–30 行 |
| `internal/redirecttrust/redirecttrust_test.go` | 单元测试矩阵 | 新增 350–450 行 |
| `internal/gateway/gateway.go` | `Options` 加 `RedirectTrust *redirecttrust.Table`；`New()` 归一默认空表；`CheckRedirect` 调带 trust 的入口；新增 `applyRedirectPolicyWithTrust`；保留四参 `applyRedirectPolicy` 作为“默认空表”兼容入口；CDN 命中日志改文案/字段 | +20–30 行，改 2 处 |
| `internal/gateway/redirect_classify.go` | `classifyOfficialRedirect` 增加 `trust` 参数；非 O 分支查表；命中返回 `CDN + cdn_allowlist`；未命中返回 `ErrPolicyMissing + ErrRedirectTargetUntrusted + DenyError`；`RedirectTarget` 加 `TrustPattern string` | +20–30 行 |
| `internal/gateway/redirect_c3_test.go` | 新增 Gateway 级 allowlist 正/负测试 | 新增 250–350 行 |
| `internal/gateway/g2_redirect_test.go` | 改 `TestR01`；新增空表/注入表用例 | 改 1 个，增 2–3 个 |
| `internal/gateway/redirect_c2_test.go` | 改 `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN`；改 `TestOfficialLegacyCDNChainContinuesWithoutPolicy` | 改 2 个 |
| `internal/v2auth/redirect_state.go` | 新增 `RedirectBasisCDNAllowlist RedirectTargetBasis = "cdn_allowlist"` | +1 行 |
| `internal/metrics/auth.go` | 可选：3 个固定名计数器 | +15–25 行 |
| `main.go` / `internal/config` / `internal/store` / `go.mod` | **零改动** | 0 |

总计生产代码约 300 行、测试约 650 行；属于可评审的小步改动。

### 5.2 `gateway.go` 接线细节

1. `Options`（`:185` 附近）新增：

   ```go
   // RedirectTrust 是官方跨 Origin Redirect 的唯一信任表；nil 表示空表。
   // 该字段只用于测试注入与未来装配，生产默认走 redirecttrust.Default()。
   RedirectTrust *redirecttrust.Table
   ```

2. `New()`（`:242` 之后、`CheckRedirect` 之前）：

   ```go
   trust := o.RedirectTrust
   if trust == nil {
       trust = redirecttrust.Default()
   }
   ```

3. `CheckRedirect`（`:300-302`）改为调用：

   ```go
   return applyRedirectPolicyWithTrust(r, via, false, policies, trust)
   ```

4. 保留四参入口作为**默认空表**兼容层：

   ```go
   func applyRedirectPolicy(r *http.Request, via []*http.Request, b bool, resolver v2auth.PolicyResolver) error {
       return applyRedirectPolicyWithTrust(r, via, b, resolver, redirecttrust.Default())
   }
   ```

   这样候选路径/非官方测试的 20 多个调用点不用机械改动；任何忘记传表的调用仍然 fail closed。若仓库 lint 不允许“仅测试使用”的函数，可改为直接扩参并机械更新全部调用点（约 26 处，纯编译修复）。

5. `classifyOfficialRedirect` 调用处（`:728`）改为：

   ```go
   target, cerr := classifyOfficialRedirect(r.Context(), rid, toEP, trust)
   ```

6. CDN 分支日志（`:756-764`）改为 allowlist 语义：

   ```go
   slog.InfoContext(..., "官方跨 Origin 按 CDN allowlist 放行",
       "source_registry", rid.LogicalHost(),
       "source_id", rid.SourceID(),
       "current_origin", fromEP.Origin(),
       "candidate_origin", toEP.Origin(),
       "matched_rule", "allowlist.official.cdn",
       "host_pattern", target.TrustPattern,
       "basis", string(v2auth.RedirectBasisCDNAllowlist))
   ```

7. 拒绝路径不进入 CDN 分支；在 `cerr != nil` 处用 `errors.As` 取 `*redirecttrust.DenyError`，记录 `deny_reason` 与 `host`（只记 Host，不记 URL/query）。

### 5.3 `redirect_classify.go` 改动细节

```go
func classifyOfficialRedirect(
    ctx context.Context,
    rid v2auth.RegistryRequestIdentity,
    to endpoint.Endpoint,
    trust *redirecttrust.Table,
) (RedirectTarget, error)
```

- 保留 `rid.Valid()` 与 `SourceID()==0` 检查。
- O 分支完全不变：仍比较 `to.Origin() == rid.OfficialOrigin()`，仍读 `InitialOfficialSnapshot`，仍不查表。
- 非 O 分支：

  ```go
  m, terr := trust.MatchOfficialCDN(rid.LogicalHost(), to)
  if terr != nil {
      return RedirectTarget{}, fmt.Errorf(
          "%w: %w: %w",
          v2auth.ErrPolicyMissing, ErrRedirectTargetUntrusted, terr,
      )
  }
  return RedirectTarget{
      Class:       v2auth.RedirectTargetCDN,
      Basis:       v2auth.RedirectBasisCDNAllowlist,
      TrustPattern: m.Pattern,
  }, nil
  ```

- 不再返回 `RedirectBasisLegacyCDN`。该常量保留给历史状态测试，但生产分类不再产生。
- `bindRedirectTarget` 不变：CDN 仍要求 `HasSnapshot==false`、`Basis != None`，写入 `no-reauth + cleared + basis`；新增 basis 自动满足 `Validate()`。
- `classifyCandidateRedirect`、`sameEndpointPolicy`、`bindRedirectTarget` 一概不动。

### 5.4 失败关闭与对外表现

- 空表 / 未命中 / 目标非法：`classifyOfficialRedirect` 返回错误，`CheckRedirect` 中止，`http.Client.Do` 返回 `*url.Error`；`errors.Is(err, v2auth.ErrPolicyMissing)` 与 `errors.Is(err, ErrRedirectTargetUntrusted)` 都为真。
- 现有 `statusFor`（`gateway.go:2374-2380`）把 `ErrPolicyMissing` 映射为 `503`；`markPolicyMissing`（`:2368-2371`）写 `X-ML-Error: auth_policy_missing`。C3 不新增对外错误码，避免 API 变更。
- 拒绝原因只进服务端日志/指标（`empty_table`、`no_match`、`bad_port`、`ip_literal` 等），不把内部原因直接暴露给客户端。
- 不影响：
  - 官方同 Origin（O）：不查表，仍恢复初始官方快照；
  - 候选同 Origin Active（A）：仍 `ResolveTarget` 并写目标快照；
  - 候选 disabled/retired/unknown：仍按 C2 拒绝；
  - 候选跨 Origin：仍在 `:771-797` 前置于 allowlist，维持 GW-02，不查表；
  - B→O 回到官方 Origin：仍走 O 分支，不需要 allowlist；
  - B→B 多跳：每跳都重新查同一 `rid.LogicalHost()` 的 CDN 表；第二跳 Host 未批准则拒绝。

### 5.5 存储/配置方案对比

| 方案 | 改动 | 成本 | 结论 |
|---|---|---|---|
| **A. 编译期 Go 表（推荐）** | 新增 `internal/redirecttrust/table.go`，条目 `[]Entry` | 0 Schema、0 配置键、0 依赖；新增条目=代码评审+发版 | 唯一满足“唯一权威代码数据源 + 逐项批准 + 可审计”的最小方案 |
| B. 静态 YAML 配置 | `internal/config` 新增 `registry.redirect_trust`，启动加载/校验 | 需新配置键、校验、文档、`config.example.yaml`；且与任务书“配置文件不得各自维护副本”冲突 | **需所有者裁决**；不推荐本轮 |
| C. DB 表 + 管理接口 | 新表、迁移、管理 API/UI、审计 | 新 Schema + 迁移 + 权限/审计；触发“自动停止”条件 | **需所有者裁决**；不在 C3 |
| D. 环境变量 | 启动时解析 | 同上且更难审计，易被运维放宽 | 拒绝 |

默认采用 A。`Default()` 返回空表；新增条目只改 `table.go` 的 `productionEntries`，不改任何装配代码。

### 5.6 按 Registry 灰度

- key 含 `logical_host`，天然支持“只给 `docker.io` 加条目，`ghcr.io` 继续拒绝”。
- 建议首批只批准一个 Registry 的完整重定向链（含所有 CDN 跳），观察 `auth_policy_missing` / 新的 allowlist 指标，再扩下一个 Registry。
- 不要用“全局默认允许某 CDN 后缀”实现灰度；那会绕开逐项批准。

---

## 6. 测试计划

### 6.1 `internal/redirecttrust` 单元测试（具名）

| 测试名 | 断言 |
|---|---|
| `TestNewRejectsWildcardAndSuffixEntries` | `*.cdn.example`、`cdn*.example`、`cdn.example/path`、`cdn.example:443` 全部构造失败 |
| `TestNewRejectsIPAndNonASCIIEntries` | IPv4、IPv6、IPv4-mapped、`例子.example` 构造失败 |
| `TestNewNormalizesEntryHostAndLogicalHost` | `CDN.Example.` → `cdn.example`；`registry-1.docker.io` → `docker.io`；重复条目报错；空 `Evidence` 报错 |
| `TestEmptyTableFailsClosed` | `Default().MatchOfficialCDN("docker.io", https://cdn.example)` → `DenyEmptyTable` |
| `TestExactMatchOnly` | 命中 `cdn.example`；拒绝 `a.cdn.example`、`cdn.example.evil`、`badcdn.example` |
| `TestKeyIsolation` | 四个子测试：不同 `scope`、不同 `source_id`、不同 `logical_host`、不同 `kind` 均不得命中 |
| `TestRejectsBadScheme` | `http://cdn.example:443`、`ftp://...` → `DenyBadScheme` |
| `TestRejectsNon443Port` | `:8443`、`:80`、`:444` → `DenyBadPort`；缺省与显式 `:443` 通过 |
| `TestRejectsIPLiteral` | `198.18.0.1`、`[2001:db8::1]`、`[::ffff:198.18.0.1]` → `DenyIPLiteral` |
| `TestRejectsNonCanonicalLogicalHost` | 传 `CDN.EXAMPLE` 或 `registry-1.docker.io` 当 logical host → `DenyInvalidHost`（调用方必须传 `rid.LogicalHost()`） |
| `TestMatchIsConcurrentSafe` | `t.Parallel` + `-race` 并发调用，无数据竞争 |
| `TestProductionTableEntriesValid` | 当前生产表 0 条；首批条目合并后，断言所有条目均为 `official/cdn/sourceID=0`、证据非空、无测试 Host；空表行为由 `TestEmptyTableFailsClosed` 覆盖 |

### 6.2 Gateway 级测试（新文件 `redirect_c3_test.go`）

| 测试名 | 场景与断言 |
|---|---|
| `TestOfficialCrossOriginRedirectRequiresAllowlist` | 空表；`registry-1.docker.io` → `https://evil.example`；`errors.Is` 同时命中 `ErrPolicyMissing` 与 `ErrRedirectTargetUntrusted`；hop state 不推进（仍 initial/0） |
| `TestRedirectTrustEmptyTableFailsClosed` | 空表；目标 `https://cdn.example/blob`；拒绝，且 `DenyError.Reason==empty_table` |
| `TestRedirectTrustKeyIsolation` | 表只有 `ghcr.io` 或 candidate 条目；官方 `docker.io` 请求仍拒绝；候选跨 Origin 仍 GW-02 拒绝且不查表 |
| `TestRedirectTrustRejectsFakeIPAndNon443` | 表命中 Host 但目标为 `198.18.0.1` / `:8443`；拒绝；原因分别为 `ip_literal` / `bad_port` |
| `TestOfficialCrossOriginAllowlistHitStripsAndMarksCDN` | 注入 `official/0/docker.io/cdn/cdn.example`；放行；Authorization/Cookie 清除；hop class=CDN、no-reauth、cleared、basis=`cdn_allowlist`、`TrustPattern=="cdn.example"` |
| `TestOfficialCrossOriginAllowlistMissDenied` | 表有 `cdn.example`，请求 `cdn.example.evil`；拒绝，不走 DNS |
| `TestOfficialCrossOriginAllowlistDoesNotCrossRegistry` | 表有 `docker.io` 条目，请求身份 `ghcr.io`；拒绝 |
| `TestOfficialCrossOriginAllowlistRejectsNonGET` | 表命中但方法 POST；`RedirectPolicy` 拒绝，不因 allowlist 命中放行 |
| `TestOfficialSameOriginDoesNotConsultAllowlist` | 空表；O 跳转仍放行并恢复初始快照（现有 C2 行为） |
| `TestOfficialCDNMultiHopRequiresEveryHost` | 表含 `cdn1.example` 不含 `cdn2.example`；首跳放行，第二跳拒绝；两跳都用 `docker.io` key，不把 `cdn1.example` 当新身份 |
| `TestOfficialCDNMultiHopAllApproved` | 表含两跳；两跳均放行，第二跳仍 no-reauth 无策略 |
| `TestCandidateCrossOriginStillDeniedWithTable` | 即使表里有 candidate 条目，候选跨 Origin 仍在 GW-02 处拒绝，`ResolveTarget` 调用数为 0 |
| `TestOfficialCrossOriginEmptyTrustClientFailsClosed` | 用 `http.Client` + `roundTripFunc` 返回 302 到 `https://cdn.example`；`Do` 返回的错误可 `errors.Is(ErrPolicyMissing)`，证明真实 Redirect 链也失败关闭 |
| `TestOfficialCrossOriginDenialLogHasNoQueryOrCredentials` | 捕获日志；不含 `sig=`、Authorization、Cookie；只含 Origin/Host 与 `deny_reason`（可选） |

### 6.3 现有测试的修改

1. `internal/gateway/g2_redirect_test.go:129 TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth`
   - 改为 `TestR01_OfficialCrossOriginRedirectDeniedWithoutTrust`：空表 + `https://cdn.example` → 拒绝，断言 `ErrPolicyMissing`/`ErrRedirectTargetUntrusted`，不推进 hop。
   - 新增 `TestOfficialCrossOriginAllowlistedCDNStripsAndMarksNoReauth`：通过 `applyRedirectPolicyWithTrust` 注入 `official/0/docker.io/cdn/cdn.example`，保留原“清 Authorization/Cookie + no-reauth + basis”断言，但 basis 改为 `cdn_allowlist`。
   - 原测试的 `https://cdn.example` 只能存在于测试表；生产表不得出现。

2. `internal/gateway/redirect_c2_test.go:58 TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN`
   - 改为 `TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist`：空表拒绝；注入表后放行且 basis=`cdn_allowlist`；不再断言 `legacy_cdn`。

3. `internal/gateway/redirect_c2_test.go:135 TestOfficialLegacyCDNChainContinuesWithoutPolicy`
   - 改为 `TestOfficialAllowlistedCDNChainContinuesWithoutPolicy`：表含 `cdn1.example` 与 `cdn2.example`（均 `docker.io`/official/cdn）；保留“第二跳从初始 context 读回共享链、无策略、no-reauth”的断言。
   - 增加反向子测试：只含 `cdn1.example` 时第二跳拒绝。

4. `TestOfficialBackToOriginStripsHeaders`、`TestClassifyRedirectTargetOfficialOriginWins`、候选 A/disabled/retired/unknown、`TestGW02_CandidateCrossOriginRedirectRejected` 不改语义；若采用四参兼容层则无需改调用。

5. `internal/v2auth` 状态测试：新增 `TestRedirectHopStateAcceptsCDNAllowlistBasis`；保留 `legacy_cdn` 兼容测试，证明旧状态仍可 `Validate`，但生产不再产生。

### 6.4 测试夹具与“测试 Host 不进生产表”

- 统一用 `.example` / `.test` 保留域；绝不使用真实 CDN 域名做夹具。
- 新增 `testTrustTable(t, entries...)` 辅助：内部调用 `redirecttrust.New`，`Evidence` 填 `"test-fixture"`；只注入到测试构造的 Gateway/调用，不写生产 `table.go`。
- `TestProductionTableEntriesValid` 是生产表守卫：断言条目字段合法且不含测试 Host；一旦有人把 `cdn.example` 写进生产表，测试立即失败。当前阶段该表为空，空表拒绝另由 `TestEmptyTableFailsClosed` 覆盖。
- 单元测试用表可直接 `New([]Entry{...})`，不经 `Default()`，避免污染全局。

### 6.5 建议门禁命令

```bash
cd /opt/data/cache/scratch/3.5.27-impl

gofmt -l internal/redirecttrust internal/gateway internal/v2auth internal/metrics
go vet ./internal/redirecttrust ./internal/gateway ./internal/v2auth
go test ./internal/redirecttrust -race -count=1
go test ./internal/gateway ./internal/v2auth -count=1
go test ./internal/gateway -run 'TestR01|TestOfficial|TestClassifyOfficial|TestRedirectTrust|TestGW02' -count=1
```

合并前额外静态门禁：

```bash
# 生产表不得出现测试/真实 CDN 域名（当前应为 0 条）
rg -n 'cdn\.example|evil\.example|\.test"|localhost' internal/redirecttrust --glob '!*_test.go'
# 生产代码不得新增 IDNA 依赖或通配符匹配
rg -n 'idna|golang.org/x/net|\*\.' internal/redirecttrust --glob '!*_test.go'
```

### 6.6 验收口径映射 R-06

- R-06 运行时 `(scope, source_id, logical_host, kind)` allowlist：`redirecttrust.Key` + `Entry` + `MatchOfficialCDN`。
- 空表/未命中/加载失败 fail closed：`Default()` 空表、`New` 校验失败 panic、`Match` 全部拒绝路径。
- ASCII-only、无 IDNA：`endpoint.CanonicalHost` + `New` 非 ASCII 拒绝；无新依赖。
- 官方 B 类跨 Origin 才查表；O/A/候选跨 Origin 不变：分支边界与测试。
- 不虚构 CDN 条目：生产表 0 条 + 证据字段 + 防泄漏测试。

---

## 7. 日志、指标与门禁建议

### 7.1 日志

命中（Info）：

- `request_id`
- `source_registry`（`rid.LogicalHost()`）
- `source_id`（应为 0）
- `current_origin`（`fromEP.Origin()`）
- `candidate_origin`（`toEP.Origin()`）
- `matched_rule="allowlist.official.cdn"`
- `host_pattern`（`target.TrustPattern`）
- `basis="cdn_allowlist"`

拒绝（Warn）：

- 同上身份与 Origin 字段
- `deny_reason`（`empty_table` / `no_match` / `bad_port` / `ip_literal` / `bad_scheme` / `invalid_host`）
- `host`（只记 `to.Host()`，不记完整 URL）

禁止记录：`Authorization`、`Cookie`、`r.URL.RawQuery`、签名参数、完整 URL（CDN 签名 query 可能含凭据）。现有代码只记 `Origin()`，保持这个习惯。

### 7.2 指标（可选，但建议）

在 `internal/metrics/auth.go` 增加固定名计数器（不引入 label 基数）：

- `auth_redirect_trust_denied_total`：非空表的未命中/非法目标；
- `auth_redirect_trust_empty_total`：空表拒绝；
- `auth_redirect_trust_hit_total`：allowlist 命中。

用途：灰度时区分“表没配”与“配了但目标不匹配”，避免把 503 洪峰误判为上游故障。若本轮要求最小 diff，可只加前两个；日志已能排障。

### 7.3 门禁

- 代码评审必须看到：新增条目 diff 与证据文件/所有者批准一一对应；无证据条目不允许合并。
- CI：`gofmt`、`go vet`、`redirecttrust -race`、gateway/v2auth 定向测试。
- 发布门禁：空表发布需所有者书面确认“接受官方跨 Origin 503”；否则必须先合并首批条目。
- 观测门禁：灰度期 503 中 `X-ML-Error=auth_policy_missing` 的比例、命中/拒绝计数、真实 Registry 拉取成功率。

---

## 8. 风险与回滚

### 8.1 行为回归（最高风险）

- 空表上线 → 所有官方跨 Origin 302（Docker Hub / GHCR / Quay 等大层）立即 503。这是 D1 的预期语义，不是 bug。
- 多跳链必须每一跳都批准；只批准首跳会在第二跳 503。证据必须覆盖完整链。
- 显式非 443 端口的 CDN 会被拒绝；若真实 CDN 使用非 443，需要所有者先裁决是否允许（当前 D1/D2 不允许）。
- 官方 Manifest 若发生跨 Origin 302，也会被 allowlist 约束；当前代码在 Redirect 阶段不消费 `isBlobPlan`，无法只对 Blob 生效。这是 fail-closed 的必然结果，需在发布说明中写明。
- 测试环境若依赖 `cdn.example` 放行，会随 C3 改变；测试必须显式注入表，不得改生产表。

### 8.2 误判/漏判

- 误判拒绝：条目 Host 与真实目标大小写/尾点/端口不一致。缓解：条目与目标都走 `endpoint.CanonicalHost`；证据记录实际 302 的 `Location` Origin（含端口）。
- 漏判放行：不存在“任意 HTTPS”兜底；`Match` 只在 exact 命中时返回 nil。`RedirectPolicy` 不能替代授权。
- DNS 重绑定/内网地址：allowlist 只校验字面 Host；实际拨号仍由 `safehttp` 负责。不得因 C3 放宽 `safehttp`。
- IDNA 站点：D2 明确拒绝；非 ASCII 目标不会进入表匹配。

### 8.3 性能与并发

- 每次重定向多一次 map 查找 + 少量字符串比较；相对 TLS/网络可忽略。
- `Table` 构造后只读；无锁、无原子、无懒加载；并发请求安全。
- `-race` 覆盖并发 `Match` 测试；生产不需要额外同步。

### 8.4 回滚

- 无 Schema、无配置、无数据迁移；回滚 = 回退 C3 提交/部署上一版二进制。
- 不建议增加“运行时关闭 allowlist”的隐藏开关：那会恢复任意 HTTPS 放行，违反 D1，也会让事故回滚变成安全回退。
- 若必须紧急恢复业务，只能由所有者明确批准“临时回退到 legacy CDN 二进制”，并记录为安全例外；代码中不提供开关。
- 回滚后 hop state basis 不会污染持久化数据（状态只在请求 context 内）；缓存中的响应不受影响。

### 8.5 自动停止条件（出现即停并送所有者）

- 需要新增 DB Schema、配置键或新依赖（尤其 IDNA）。
- 需要通配符/后缀/宽泛 HTTPS 才能让真实 CDN 工作。
- 需要改候选跨 Origin（GW-02）、O/A 语义或 `RedirectPolicy` 的认证行为。
- 需要把测试 Host 或未取证 CDN Host 写入生产表。
- 无法在不改变 C1/C2 语义的前提下回滚。

---

## 9. 实施顺序（建议 3 个可独立评审的提交）

1. **提交 1：纯新增，不改行为**
   - 新增 `internal/redirecttrust` 包、生产空表、单元测试；
   - 新增 `RedirectBasisCDNAllowlist` 常量与状态测试；
   - 此提交不接线，生产行为与 `7116a47` 完全一致。

2. **提交 2：接线，行为切换**
   - `Options.RedirectTrust`、`New()` 默认空表、`CheckRedirect` 调 `WithTrust`；
   - `classifyOfficialRedirect` 查表；日志/basis/错误映射；
   - 修改 `TestR01`、`TestClassify...NonOrigin`、`TestOfficialLegacyCDNChain`；
   - 新增 `redirect_c3_test.go`；
   - 这是行为变更点，必须单独评审、单独回滚。

3. **提交 3：观测与文档**
   - 可选指标；
   - 更新 `docs/evidence/3.5.28/redirect-trust-allowlist.md` 的运行时章节（仍为 0 条，或经批准后的条目）；
   - 在 G2 状态文档记录 R-06 的实现提交与测试结果；
   - 不合并 `main`、不打 tag、不发布。

上线顺序（与代码提交分离）：

1. 所有者按 Registry 给出首批条目与证据；
2. 代码评审合并条目；
3. 灰度一个 Registry，观察 503/命中/拒绝；
4. 扩到下一个 Registry；
5. 全部批准后再考虑关闭 R-06。

如果所有者要求“先以空表发布”，则发布说明必须明确：官方跨 Origin 重定向全部 503，直到条目合并。这不是工程可以自行决定的事项。

---

## 10. 需所有者先裁决/确认的项

| 项 | 为什么需要裁决 | 建议 |
|---|---|---|
| 首批 CDN 条目与证据（按 Registry） | 没有条目，空表上线会让所有官方跨 Origin 503；D1 要求逐项批准 | 先给一个 Registry 的完整链（含所有跳），再灰度 |
| 是否接受空表发布 | 可用性影响大，属于发布策略而非代码正确性 | 若不能接受，必须先合并首批条目再发布 |
| C 类（显式外部）是否纳入 C3 | 本任务边界明确“只做官方 B 类”；R0.26 提到 B/C 分离 | 本轮不接线；`KindExternal` 只定义不查询，任何非 O 未命中 CDN 表的目标按未信任拒绝（语义等价 Unknown） |
| 是否新增对外错误码/响应头 | 当前 503 + `auth_policy_missing` 已可表达 | 保持现状，原因只进日志/指标；新增对外错误码需 API 变更裁决 |
| 是否允许 suffix/通配符 | D1 明确禁止；任务书提到 `match_type` | 本轮 exact-only，不预留隐式开关；未来如需要另立 DEC |
| 逐跳状态文件位置口径 | 任务书写 `gateway/redirectstate.go`，实际在 `v2auth/redirect_state.go` | C3 不迁移；在任务书/证据文档中记录实际路径，避免评审误判缺失 |

---

## 11. 最终结论

**可实施。** 推荐的最小方案是：

- 新增 `internal/redirecttrust` 编译期空表；
- 官方非 O 分支 exact allowlist 命中才放行；
- `endpoint.FromURL`/`endpoint.CanonicalHost` 作为唯一目标规范化与 443/ASCII/IP 门禁；
- 空表/未命中统一返回 `ErrPolicyMissing + ErrRedirectTargetUntrusted`，对外 503；
- 零 Schema、零配置键、零新依赖、零 `main.go` 改动；
- 用注入测试表覆盖正/负路径，生产表保持 0 条直到所有者逐项批准。

**需先裁决的只有发布策略与首批条目**：代码可以在空表状态下合并并通过全部测试，但不能在没有所有者确认的情况下把“所有官方跨 Origin 503”带到生产。若要求生产可用，必须先完成至少一个 Registry 的逐项取证、批准与灰度。
