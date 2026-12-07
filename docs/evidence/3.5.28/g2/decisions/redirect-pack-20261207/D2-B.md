# D2 独立顾问 B 报告：Redirect Host 规范化与 IDNA

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`e2bb9ed`
- 代码快照：`f67fbe6`
- 性质：只读分析；未修改生产代码、`go.mod`、配置或测试；未读取本轮另一顾问报告（D2-A）。
- 结论性质：本报告只给建议，不是裁定，不推进任何 DEC。

## 0. 结论摘要（建议，非裁定）

**建议采用方案 C（分阶段）：当前保持 ASCII-only fail-closed，不引入 `golang.org/x/net/idna`；先把 443/IP/尾点/大小写/exact-suffix 规范化做完，并把 IDNA 单列为后续依赖 DEC。** 只有在以下条件同时满足后再引入依赖：

1. D1 allowlist 已有真实、可取证的非空条目，且确实存在 Unicode/IDN 目标需求；
2. 所有者明确扩大 G2 文件级授权，允许修改 `go.mod`/`go.sum` 并接受新增直接/间接依赖；
3. 依赖版本、Unicode 表版本、严格 IDNA profile、URL/SNI/证书一致性测试和回滚方案先冻结。

不建议现在直接选方案 B（立即加依赖并允许 Unicode Host）：它不会改善当前空 allowlist 下的实际放行能力，却会先行突破 G2 的依赖边界，并把“策略层规范化”和 `net/http` 传输层已有的 IDNA 转换变成两套 canonicalizer。

## 1. 事实基线

### 1.1 当前代码对非 ASCII Host 的行为

| 事实 | 证据 |
|---|---|
| 重定向入口先对来源和目标调用 `endpoint.FromURL`，任一侧失败即返回 `ErrPolicyMissing`。 | `internal/gateway/gateway.go:705-713` |
| `endpoint.FromURL` 最终进入 `CanonicalHost`/`canonicalDomain`；域名标签只接受 `a-z`、`0-9`、`-`，其他字节（含 UTF-8 非 ASCII）直接报“Host 含非法字符”。 | `internal/endpoint/endpoint.go:171-204`、`:219-247`，关键判断在 `:238-244` |
| 现有测试明确把 Unicode Host 作为拒绝用例。 | `internal/endpoint/endpoint_test.go:80`（`"https://例子.测试" // 既有规则不接受非 ASCII`） |
| 该测试在 HEAD 实际通过（本次只读运行 `go test ./internal/endpoint -run 'TestParseRejects|TestCanonicalHostCompat' -count=1`）。 | 运行输出：`--- PASS: TestParseRejects/https://例子.测试` |
| 即使绕过 gateway 的首层检查，`RedirectPolicy` 也会再次 `FromURL`；非 ASCII 目标仍会在策略层被拒绝。 | `internal/v2auth/identity.go:246-253` |
| 当前 CDN 分支只校验 GET/HEAD、HTTPS、跳数、userinfo；没有 443-only、IP literal 拒绝、exact/suffix allowlist。 | `internal/v2auth/identity.go:243-245`、`:254-281` |
| 当前没有任何 `normalizeRedirectHost`、`internal/redirecttrust`、`redirect_target_untrusted` 实现。 | 全仓检索无命中（本次只读 `grep -rn`） |

结论：**现状是“ASCII-only fail-closed”，且失败点发生在策略分类之前**。Unicode Location 不会进入 allowlist 匹配，也不会进入拨号。

### 1.2 任务书对 IDNA 的要求

R0.28 的 allowlist 唯一规范化管道要求：

- 取 `to.Hostname()`、去一个尾点后，“仅 ASCII：转小写；含非 ASCII：IDNA ToASCII 严格转换；IDNA 失败、空标签、非法连字符、超长标签一律拒绝”。见 `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1551`。
- G0 必须对 IDNA 等价域取证。同文件 `:1562`。
- 测试矩阵 S-34 要求“IDNA 规范化后比较”。同文件 `:2362`。
- S-37 要求 `RegistryRequestIdentity.Valid()` 拒绝非法 IDNA/非 ASCII 标签规范化失败。同文件 `:2365`。

因此存在明确的规范冲突：**任务书要求 IDNA ToASCII，当前实现和测试要求非 ASCII 拒绝**。D2 正是这个冲突的依赖/范围裁决点。

### 1.3 G2 授权与依赖边界

| 事实 | 证据 |
|---|---|
| G2 的生产文件范围仅限“G0 findings 所涉生产文件”，Schema 仅限已冻结项；授权模板没有授权新增依赖。 | `docs/evidence/3.5.28/g2/G2-AUTHORIZATION.md:11`、`:16-17` |
| 决策流程要求双独立顾问、主控回源裁定后实施。 | `docs/evidence/3.5.28/g2/G2-AUTHORIZATION.md:20` |
| 现有裁定已明确：`go.mod` 无 `golang.org/x/net`；新增依赖超出当前 G2 文件级授权；暂不允许 Unicode Host，保持 fail-closed，是否加依赖待裁决。 | `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:12` |
| 执行队列把“新增 Schema/依赖”列为自动停止条件，只能出证据与方案。 | `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:44` |
| `go.mod` 直接依赖只有 `goleak`、`x/crypto`、`yaml.v3`、`modernc.org/sqlite`；无 `x/net`。 | `go.mod:5-10` |
| `go.sum` 无 `golang.org/x/net`、无 `golang.org/x/text`。 | 本次只读 `grep -n "golang.org/x/net\|golang.org/x/text" go.sum` 零命中 |
| 本机模块缓存仅有 `golang.org/x/crypto@v0.58.0`、`golang.org/x/sys@v0.49.0`，没有 `x/net`/`x/text` 可供离线构建。 | `ls "$(go env GOMODCACHE)/golang.org/x"` |

结论：**方案 B 在本轮不是“改一个 import”，而是同时突破 G2 的依赖边界、改变构建可复现性，并需要联网取模块。** 这属于 D2 要裁决的范围，不能在实施中自行决定。

## 2. 方案比较

### 方案 A：保持 ASCII-only fail-closed

**做法**：继续拒绝任何非 ASCII 目标 Host；在重定向专用规范化函数中补齐 443-only、IP literal 拒绝、去一个尾点、小写、exact/显式 suffix 标签边界；不引入依赖。

**优点**

- 无新增直接/间接依赖，无 `go.mod`/`go.sum` 变更，不触碰 G2 授权边界。
- 无 IDNA 解析器供应链、Unicode 表漂移、bidi/joiner/confusable 处理面。
- 当前所有非 ASCII 重定向在策略层前失败，行为最简单、最容易证明 fail-closed。
- 回滚成本为零：不改依赖，代码变更也可单独 revert。
- 容器 Registry/CDN 生态的 allowlist 逻辑 Host 与常见 CDN 都是 ASCII；在 D1 仍为空表时，IDNA 不会带来任何生产放行收益。

**缺点**

- 不满足 R0.28 `:1551` 与 S-34 `:2362` 的 IDNA ToASCII 条款；R-09 的 IDNA 子项不能关闭。
- 合法的 U-label 重定向目标会被拒绝（可用性损失）；若未来确有 IDN 镜像/CDN，需要另行实现。
- 必须在证据中明确记为“经所有者接受的规范偏差/延后”，不能把 R-09 写成已关闭。

**安全评价**：最强 fail-closed。A-label（`xn--...`）仍按 ASCII 正常处理；U-label 一律拒绝，不存在 homograph 放行面。

**测试**

- 非 ASCII U-label 在 `applyRedirectPolicy` 返回 `ErrPolicyMissing`，且不解析策略、不拨号。
- A-label exact 命中；A-label 大小写/尾点规范化；域名后缀标签边界。
- `:8443`、IP literal、userinfo、空标签、超长标签均拒绝。
- 可复用并扩展 `internal/endpoint/endpoint_test.go:80` 的拒绝用例。

**回滚**：无依赖回滚；仅 revert 规范化代码/测试。

### 方案 B：立即引入 `golang.org/x/net/idna`，允许 Unicode Host

**做法**：在重定向信任模块中引入 `golang.org/x/net/idna`，将目标 Host（以及 allowlist pattern）严格 `ToASCII`，把 URL Host 重写为 A-label 后再做 `endpoint.FromURL`、策略匹配、拨号/SNI/证书校验。

**优点**

- 满足 R0.28 `:1551`、S-34 `:2362` 的 IDNA 条款；U-label 与 A-label 可按同一 canonical form 比较。
- 对真实 IDN 目标具备可用性；严格 profile 可拒绝空标签、非法连字符、超长、bidi/joiner 等非法输入。
- 若只在一个隔离包内使用，影响面可限制在重定向目标规范化，不改变 Registry 回源 Host 身份与凭据键。

**缺点**

- `golang.org/x/net/idna` 不是孤立模块：其源码 import `golang.org/x/text/secure/bidirule`、`golang.org/x/text/unicode/bidi`、`golang.org/x/text/unicode/norm`（见本机 Go 1.27.3 自带 vendored 副本 `idna.go` 的 import 段）。因此至少新增 `x/net` 直接依赖 + `x/text` 间接依赖，`go.mod`/`go.sum` 都要改。
- 需要固定版本与 Unicode 表版本；升级会改变映射/校验结果，必须重新跑等价性与边界测试。
- 与 `net/http` 传输层自带的 IDNA 转换形成“双 canonicalizer”风险：策略层和拨号层若使用不同 profile/表版本，可能出现策略匹配的 Host 与实际拨号/SNI 的 Host 不一致。
- 允许 U-label 会引入 homograph/confusable 的审计与日志歧义；虽然 exact allowlist 仍可阻断未列条目，但人类审计更容易误判。
- 仍受 D1 空 allowlist 限制：没有真实条目时，B 方案不会让任何 CDN 目标真正放行；先加依赖的收益很低。
- 违反当前 G2 授权边界，按 `G2-EXECUTION-QUEUE.md:44` 必须停止并只出方案。

**安全评价**：IDNA 是规范化，不是信任判断；安全性仍取决于 exact/suffix allowlist、443-only、IP 拒绝和证书校验。若策略层规范化后不重写 URL，传输层仍可能用另一套 IDNA 结果；若重写，必须保留原始 Host 供审计，并确保不改变 query（签名 URL 的 query 必须原样保留）。

**测试**

- `ToASCII` 等价性：U-label 与 A-label 命中同一条 allowlist。
- 严格拒绝：空标签、非法连字符、超长标签/域名、非法 punycode、bidi/joiner、Unicode 点变体、全角数字 IP、userinfo、非 443 端口、IP literal。
- 重写一致性：`r.URL.Host`、`r.Host`（非空时）、实际 `DialContext` 地址、Host header、SNI、证书 SAN 全部为同一 A-label。
- 本地 TLS 服务器证书 SAN 为 A-label，重定向到 U-label，断言握手成功且证书校验通过。
- 多跳链每跳重新规范化；query 签名保持不变；审计保留原始 U-label 与规范化 A-label。

**回滚**：revert 隔离提交 + `go.mod`/`go.sum` 变更；恢复 ASCII-only 拒绝；清理模块缓存不是必须，但构建机需要可重复的 `go.sum`。若改动跨多个包，回滚面会扩大，因此必须单包隔离。

### 方案 C：分阶段（推荐）

**做法**：本轮按方案 A 落地/冻结 ASCII-only；在重定向信任模块中预留 `normalizeRedirectHost` 的接口与测试，但实现只做 ASCII 规范化并拒绝非 ASCII；IDNA 作为独立 DEC 延后。等 D1 有真实条目、所有者明确授权依赖后，再按方案 B 的隔离边界加 `x/net/idna`。

**理由**

- 不阻断当前 G2 的 443/IP/尾点/exact-suffix 等真实安全缺口修复。
- 不提前承担依赖与双 canonicalizer 风险。
- 为未来 IDNA 保留清晰的替换点，避免以后在 gateway/identity/registryhost 多处各写一套。
- 与 `REDIRECT-RULING.md:12` 的“暂不允许 Unicode Host，保持 fail-closed；是否加依赖待裁决”一致。

**代价**：S-34 的 IDNA 子项在本轮仍不能通过；必须由所有者接受该阶段性偏差，或明确把 IDNA 纳入后续依赖 DEC。

## 3. 依赖边界（若未来选 B）

### 3.1 依赖图与构建边界

- 直接依赖：`golang.org/x/net`（仅使用 `idna` 子包）。
- 间接依赖：`golang.org/x/text`（至少 `secure/bidirule`、`unicode/bidi`、`unicode/norm`）。
- `go.mod` 需要新增 `require golang.org/x/net vX.Y.Z`，`go.sum` 增加两个模块的校验行；若 `go mod tidy`，还可能调整现有 indirect 列表。
- 必须固定精确版本与 `go.sum`，禁止 `latest`；在隔离构建机验证离线可复现（当前模块缓存无 `x/net`/`x/text`）。
- Go 1.27.3 的 `net/http` 内部 vendored 了 `golang.org/x/net/idna`，但那是标准库私有 vendor，**没有公开 import 路径**；不能通过 `//go:linkname` 或复制 vendor 源码来规避依赖声明，否则是更差的供应链/维护方案。

### 3.2 代码边界

推荐只允许一个新的重定向信任模块（例如 `internal/redirecttrust`）import `idna`：

- `normalizeRedirectHost(raw)`：拒绝 userinfo、要求 HTTPS、仅 443、取 Hostname、去一个尾点、ASCII 走小写、非 ASCII 走严格 `ToASCII`、拒绝 IP literal、校验标签/长度。
- allowlist pattern 加载时使用**同一个**函数；运行时目标也使用同一个函数。
- 在 `applyRedirectPolicy` 之前把 `r.URL.Host` 重写为规范化 A-label（并同步 `r.Host` 若非空），再调用 `endpoint.FromURL`；否则 `internal/endpoint/endpoint.go:238-244` 仍会先拒绝 U-label。
- **不得**修改 `internal/registryhost.Normalize`/`checkHost` 来接受 Unicode：它服务于 Registry 回源身份与凭据键，改动会波及 `CredentialHostKey`、allowlist 选择、源准入，超出 D2 范围。
- **不得**修改 `v2auth.normalizeIdentityHost` 的语义；身份 Host 与目标 Host 是两条独立管道（R0.28 `:1559`、`:1565-1566` 的职责区分）。
- 保留原始 U-label 仅用于日志/审计；策略匹配、拨号、SNI、Host header 用 A-label。

### 3.3 双 canonicalizer 风险

`net/http` 在拨号前会把 URL Host 转成 A-label：本机 Go 1.27.3 的 `net/http/transport.go:3210-3224`（`idnaASCIIFromURL`/`canonicalAddr`）和 `request.go:791-804`（`idnaASCII` 使用 `idna.Lookup.ToASCII`）可证；本次实测 `DialContext` 收到 `xn--bcher-kva.example:<port>`，Host header 也是 A-label。这个转换发生在传输层，且 profile 是 `idna.Lookup`（不带 `VerifyDNSLength`/`BidiRule`）。

如果策略层用更严格的 profile 或不同版本的 `x/net/idna`，而 URL 仍保留 U-label，那么“allowlist 匹配用的 Host”和“实际拨号/SNI 的 Host”可能不是同一个 canonical form。缓解措施只有一个：**策略层规范化后把 URL Host 重写为 A-label**，让传输层看到纯 ASCII，避免二次映射；并加测试断言 `URL.Host == DialContext addr host == Host header == SNI == 证书 SAN`。

## 4. SNI 与证书匹配

### 4.1 现状

- Gateway 的 TLS 拨号在 `internal/gateway/sni.go:24-38`：`addr` 由 `net/http` 传入，`serverName` 默认取 `addr` 的 host；若 `PolicySnapshot.TLSServerName` 非空则覆盖。
- `TLSServerName` 入库时由 `internal/store/endpoint_batch.go:34-61` 规范化为小写 ASCII DNS 名，拒绝非 ASCII、IP、端口、空标签。
- `crypto/x509` 的 `VerifyHostname` 对候选名只按 ASCII 主机名做通配/精确匹配；非 ASCII 候选名不会走通配，通常只能与证书中字面 Unicode SAN 精确匹配，而公共 CA 的 SAN 是 A-label。

### 4.2 实测与含义

本次只读探针（不修改仓库）：

```text
url.Parse("https://bücher.example/v2/x") -> host="bücher.example", hostname="bücher.example"
证书 SAN = "xn--bcher-kva.example"
VerifyHostname("xn--bcher-kva.example") = nil
VerifyHostname("bücher.example")       = x509: certificate is valid for xn--bcher-kva.example, not bücher.example
```

因此：

- **只允许 Unicode Host 但不做 A-label 转换**，自定义 SNI/证书路径会失败；这不是“更宽松”，而是功能损坏。
- 走 `net/http` 标准传输时，URL Host 会在拨号前被转成 A-label，证书可以匹配；但这属于传输层行为，不能替代策略层的 allowlist 规范化。
- 若 `TLSServerName` 被配置成 U-label，`sni.go:35-38` 会直接用它做 `ServerName`，证书校验会失败；现有入库规范化已拒绝这种配置，不能为 IDNA 放宽。
- 若方案 B 只在 allowlist 匹配时转 A-label、却不重写 URL Host，SNI/证书可能仍靠传输层转换“碰巧工作”，但策略与拨号不一致，属于不可接受的双标准。

## 5. 安全风险

| 编号 | 风险 | 影响 | 缓解 |
|---|---|---|---|
| R1 | 未批准新增依赖 | 违反 G2 文件级授权与自动停止条件；`go.mod`/`go.sum` 变更不可回滚为“单事务” | 暂不引入；等所有者显式扩大授权并登记依赖版本/hash |
| R2 | 双 canonicalizer | 策略层与 `net/http` 使用不同 IDNA profile/表版本，allowlist 判断与实际拨号/SNI 不一致 | 规范化后重写 URL Host 为 A-label；固定同一版本；加端到端断言 |
| R3 | 规范化顺序错误 | 先做 suffix/尾点/端口再 IDNA，Unicode 点变体或全角数字可能改变标签/端口语义 | 严格按 R0.28 `:1541-1557` 顺序；IDNA 后再校验标签/IP/长度 |
| R4 | Homograph/confusable | 日志/审计中人眼误判；若 allowlist 配置成 U-label，可能产生歧义 | allowlist 只存 A-label；审计同时记录原始与规范化值；exact/suffix 严格标签边界 |
| R5 | 非严格 IDNA profile | 未启用 BidiRule/VerifyDNSLength/ValidateLabels，接受非法标签或超长域名 | 使用严格 profile（MapForLookup + BidiRule + VerifyDNSLength 等）并测试 |
| R6 | IP/端口处理 | 先丢端口再匹配，或 IDNA 后全角数字变成 IPv4 形态 | 基于原始 URL 先校验 443；规范化后再次拒绝 IP literal |
| R7 | 空 allowlist（D1） | 即使支持 Unicode，生产 B/C 仍全部 fail closed；先加依赖无收益 | 与 D1 解耦；D1 未有真实条目时不投入 IDNA |
| R8 | 规范偏差 | ASCII-only 不满足 S-34，R-09 无法整体关闭 | 在证据中标记“IDNA 延后/需所有者接受”，不伪称关闭 |
| R9 | 可用性回退 | 合法 IDN 目标被拒 | 记录观测；有真实需求时再走 B |
| R10 | SNI 覆盖 | 配置 `TLSServerName` 为 U-label 会导致证书失败 | 保持现有 ASCII 入库校验；IDNA 不放宽 SNI 配置 |

## 6. 测试方案

### 方案 A（当前）

建议新增/明确的具名测试（不修改仓库，仅方案）：

1. `TestRedirectHostRejectsNonASCII`：`https://例子.测试`、`https://bücher.example` 在 `applyRedirectPolicy` 返回 `ErrPolicyMissing`，且 resolver 调用次数为 0。
2. `TestRedirectHostAcceptsALabelExact`：`https://xn--bcher-kva.example` 按 ASCII 正常处理。
3. `TestRedirectHostRejectsPortAndIP`：`:8443`、`:80`、IPv4/IPv6 字面量拒绝。
4. `TestRedirectHostTrailingDotAndCase`：一个尾点、大小写归一。
5. `TestRedirectHostSuffixLabelBoundary`：`badexample.com` 不匹配 `*.example.com`。

现有 `internal/endpoint/endpoint_test.go:80` 可作为非 ASCII 拒绝的底层证据，但重定向层仍需自己的具名测试，因为 R-09 要求的是重定向目标规范化管道。

### 方案 B/C 的 IDNA 部分

1. `TestIDNAToASCIIEquivalence`：U-label 与 A-label 命中同一条 allowlist。
2. `TestIDNAStrictRejectsInvalid`：空标签、非法连字符、超长标签/域名、非法 punycode、bidi/joiner、Unicode 点变体、全角数字、userinfo、非 443 端口、IP literal。
3. `TestIDNARewritesURLBeforePolicyAndDial`：`r.URL.Host`、`r.Host`（非空）、`DialContext` 地址、Host header、SNI 全部为同一 A-label。
4. `TestIDNACertificateMatch`：本地 TLS 服务器证书 SAN 为 A-label，重定向到 U-label，握手/证书校验成功。
5. `TestIDNAPreservesQuerySignature`：只改 Host，不改 `RawQuery`/签名参数。
6. `TestIDNAMultiHopUsesInitialLogicalHost`：多跳链每跳规范化，但 allowlist 仍按初始 `RegistryRequestIdentity.LogicalHost()` 选择。
7. `TestIDNARejectsUserinfoAndPortBeforeHostname`：验证 R0.28 `:1544-1556` 的顺序要求。

当前 `internal/gateway`、`internal/v2auth`、`internal/registryhost`、`internal/safehttp` 的重定向测试中没有 IDNA/Unicode 用例（本次只读 grep 零命中）；S-34/S-37 仍不能作为已执行证据。

## 7. 回滚

- **方案 A**：无依赖回滚。规范化代码若单独提交，revert 即回到当前行为；不存在 Schema/配置迁移。
- **方案 B**：必须把改动限制在“单个 redirecttrust 包 + gateway 重定向调用点 + 测试”内；回滚时同一提交 revert，并恢复 `go.mod`/`go.sum` 到当前快照。若依赖被其他包引用，回滚面扩大，故必须禁止跨包 import。
- **方案 C**：先落 ASCII 实现，回滚面最小；未来 B 的替换点通过 `normalizeRedirectHost` 接口隔离，切换时不需要改 allowlist 数据形状或 Schema。
- 任何方案都不得新增 Schema/配置键；D2 的回滚应能用一次提交完成，不能依赖数据迁移。

## 8. 待所有者裁决的问题（本报告不裁决）

1. 是否接受“本轮 ASCII-only，IDNA 延后”的规范偏差？若不接受，D2 必须先批准依赖，而不是在 U4 中自行加。
2. 是否授权 `golang.org/x/net`（及间接 `golang.org/x/text`）进入 G2 生产构建？版本、`go.sum`、离线构建和供应链审查由谁签字？
3. 若授权，选择哪个 IDNA profile（`idna.Lookup` 还是更严格的 `MapForLookup + BidiRule + VerifyDNSLength`）？是否要求把 URL Host 重写为 A-label？
4. D1 的真实 allowlist 条目是否包含 IDN 目标？若没有，D2 应继续延后，避免无收益依赖。
5. 是否接受 `RegistryRequestIdentity`/`CredentialHostKey` 继续只接受 ASCII，而仅重定向目标支持 IDNA？本报告建议保持这条边界。

## 9. 证据与复现

- `go.mod:5-10`：直接依赖列表，无 `x/net`。
- `go.sum`：无 `golang.org/x/net`、无 `golang.org/x/text`。
- `internal/endpoint/endpoint.go:238-244`：域名标签非 `a-z0-9-` 即拒绝。
- `internal/endpoint/endpoint_test.go:80`：Unicode Host 拒绝用例。
- `internal/gateway/gateway.go:705-713`：重定向先做 `FromURL`，失败返回 `ErrPolicyMissing`。
- `internal/v2auth/identity.go:246-253`、`:274-281`：策略层再次 `FromURL`，CDN 分支仅 method/scheme/hop。
- `internal/gateway/sni.go:24-38`：SNI 取拨号地址 host 或 `TLSServerName`。
- `internal/store/endpoint_batch.go:34-61`：`TLSServerName` 只接受小写 ASCII DNS 名。
- `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:12`：现行 D2 裁定状态。
- `docs/evidence/3.5.28/g2/G2-AUTHORIZATION.md:11`、`:16-17`、`:20`：G2 文件级授权与决策流程。
- `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:44`：新增依赖自动停止。
- `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1551`、`:1562`、`:1567`、`:2362`：IDNA ToASCII 与 S-34 要求。

本报告未修改仓库；`git status --short` 在分析前后均为空。
