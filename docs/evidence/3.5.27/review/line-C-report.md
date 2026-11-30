# Mirror Lens 3.5.27 三线独立只读审查 — C 线（安全与协议兼容）

**审查员**：C 线 / Agent C（身份、安全、API 与 Web，P0/P1 主线）
**基线**：worktree `/opt/data/cache/scratch/3.5.27-review/wt-C` @ `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
**模式**：严格只读（未修改 worktree 文件、未执行 git 写操作、未写数据库）
**取证方式**：静态代码取证（文件:行号、调用链、grep/nl 真实输出）。本环境无 Go 工具链（`go: command not found`），因此未执行 `go test`，所有证据均为静态锚点，见 §4 未确认事项。

---

## 1. 启动报告：三 SHA 核验与 worktree 状态

| 项 | 冻结值 | 实测值 | 结论 |
|---|---|---|---|
| 任务书 commit SHA | `1f72046f272b85e3551765f6a9647d6756d9ab18` | `git -C wt-C cat-file -t` → `commit`；`git show -s --format` → `1f72046f... docs(3.5.27): 补齐 R2.3-18 版本登记（文件头与 §22），不启动三线`；`git ls-tree -r` 含目标 blob（`docs/3.5.27-unattended-delivery.md`） | **OK** |
| 任务书 Blob SHA | `317d566b3aede8eea37b324cdc3bd71c509abb3d` | `git hash-object taskbook-frozen.md` → `317d566b3aede8eea37b324cdc3bd71c509abb3d` | **OK** |
| 代码基线 SHA | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | `git -C wt-C rev-parse HEAD` → `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | **OK** |
| 任务书 sha256 前缀 | `eb2717335ae11adf2a02` | `sha256sum taskbook-frozen.md` → `eb2717335ae11adf2a02f65b81ed21b34dbff3023956498dd92d4b21e1cd3e9b` | **OK** |
| worktree 状态 | 干净 | `git -C wt-C status --porcelain=v1` → 空输出 | **OK（干净）** |

三 SHA 全部通过，无 BLOCKED 条件。任务书只读副本仅读取 §2.5 / §3 / §10 / §11 / §8.5 / §24.6.4，未修改。

**基线形态判定（重要前提）**：`internal/store/schema/schema.go:15` 定义 `Version = "3.5.17"`；`internal/store/schema/canonical.sql` 中只有 `sources`（单实体、Node 级），**不存在** `endpoints`、`logical_nodes`、`source_id_aliases` 表。因此本基线是 **G1 之前的单实体模型**。任务书中标注「G1 待冻结」的 Endpoint 级语义（逐 Endpoint 授权、Endpoint 维度 X-ML-Source、合并向导、旧 ID 退役、Endpoint 级状态）在本基线中**尚无实现**，本报告只审计既有行为，不把「未实现」误报为「已实现且有缺陷」。

---

## 2. 独立性声明（原文照抄）

「本线实现执行隔离与证据隔离，不读取其他线中间报告；不宣称三个不同模型独立，同一模型可能存在共同判断偏差。」

---

## 3. 问题清单

本基线在任务书已冻结/既有威胁模型覆盖的安全边界上整体较完备（见 §3.0 正向核验）。未发现 P0/P1。以下为 P2/P3 级观察项与语义缺口。

### 3.0 正向核验（非问题，作为「已核实」背景）

- **三种身份分离**：`RegistryIdentity` = plan 的逻辑 Host（`gateway.go:771-782`）；`Endpoint Origin` = `endpoint.Endpoint`（Scheme+CanonicalHost+EffectivePort），用于 `.part` 绑定（`stream.go:1014-1022`）、Realm 全等判定（`v2auth/policy.go:90-130`）、重定向 Origin 判定（`v2auth/identity.go:246-258`）；`sources.origin` = 纯 provenance 字符串（`canonical.sql:37`、`store.go:34`）。全仓 grep 确认 `sources.origin` 只出现在展示/过滤/持久化，**未参与任何认证、信任或拨号决策** —— 无混用。
- **probe ServerName/verifyChain 只用裸 Host**：`probe.go:236-286`：`ep.Host()`/`ep.Port()` 分离，`ServerName: host`（:261），拨号目标用 `net.JoinHostPort(host, port)` 或解析出的 IP，`verifyChain(cs, host)`（:283）。`InsecureSkipVerify: true`（:262）只用于「读叶子证书做诊断」，`verifyChain`（:214-227）用系统根 + 对端其余证书仅作 intermediates 独立验证，`x509.HostnameError` 单列（:164-166）。符合 §3.4，且正是任务书 §2.5 描述的现状（G1 的 SNI/IP/端口细化待冻结）。
- **trusted_source_mappings 是 Host×Source 关系**：`canonical.sql:96-109` `PRIMARY KEY(registry_host, source_id)`；`store/trustedmap.go:256-259` `ON CONFLICT(registry_host, source_id) DO UPDATE`，无「合并取并集」语义。符合 §3.3 四判定中的「信任授权 Node×Host，不能推出网络可达」。
- **凭据 Host 级、不跨 Node/Endpoint 共享**：`v2auth/identity.go:110-137` `AuthorizeCredential` 同时要求 `IdentityOfficial`、`sourceID==0`、`policy.Official`、snap/policy/identity 三方 Host 相等、`CredGenKnown`、gen 相等、mode 合法；候选身份（`NewCandidateIdentity`）永不拿到官方凭据。`registryprivate.go:371-410` `credential()` 额外校验 `targetHost == policy.LogicalHost`。Token 缓存键含 `SourceID/Host/Realm/Service/Scope/CredGen/PolicyGen`（`registryauth.go:23-31`）。符合 §3.3。
- **Realm / 重定向安全**：`v2auth/policy.go:90-130` HTTP Realm 必须 `AllowPlainHTTP` 且完整 Origin 全等，HTTPS 按 CanonicalHost + Scheme 比较，userinfo 一律拒绝；`v2auth/identity.go:225-287` HTTPS→HTTP 降级先行拒绝、Token 重定向仅同源、CDN StripAuth。符合 §3.3/§3.4。
- **DNS rebinding / 私网防护**：`safehttp/safehttp.go:1-3,103-171,260-288` 拨号层 Control 校验解析后真实 IP，`AllowPrivate` 只放行 RFC1918/ULA，回环始终拒绝；`gateway/pin.go` Pin 用 `CheckIPStrict`。
- **缓存身份与跨源 .part 隔离**：CacheKey 由协议/资源身份决定（`gateway.go:476,1793`），不含 Source/Endpoint ID；`stream.go:1014-1022` `pickPartial` 仅接受 URL 等于当前上游的 `.part`，否则丢弃；`stream.go:732-741` 换源后未完成的 `.part` 一律丢弃（策略 A）；`gateway.go:833`、`fallbackTargets:907-920` 重验证（prev!=nil）只回官方，不让镜像「验证」旧内容；服务端对外 ETag 用内容 SHA256（`gateway.go:1872-1873`）。符合 §10。
- **X-ML-Source 现状语义符合冻结描述**：`gateway.go:421-425`、`registry.go:496-499` 写镜像源名；`registry_head_test.go:177,215,335,357` 断言回官方时为空；不含 Endpoint 维度。符合任务书 §2.5「现有语义（R2.3-17）」。
- **Gateway 回源两级选择**：`replica.go:212-245` `replicaTargets` 先按可信副本映射（`trusted_registry_replicas`）再按 Source 映射，带 generation，候选必须来自可信映射。

---

### F-01 — P2 — `sources.origin`（Source Provenance）无枚举校验，越界值可落库并回显

- **文件:行号**：`internal/store/schema/canonical.sql:37`；`internal/store/store.go:458-461`；`internal/api/web/index.html:793`。
- **执行路径**：`AddSource(store.Source{...})` → `store.go:459-461` 仅把空值默认成 `"manual"`，未校验取值域 → 直接写入 `sources.origin`（DDL 无 CHECK 约束）→ Web 列表 `index.html:793` 以 `{seed:'内置', discovered:'发现', manual:'自定义'}[x.origin] || x.origin` 回显任意值。
- **复现/验证证据**（静态取证，命令+真实输出）：
  ```
  $ cd wt-C && grep -rnE 'origin.*(seed|discover|manual)|check.*origin|validOrigin' internal/ --include=*.go | grep -v _test.go
  internal/api/api.go:661:  Origin:   "manual", Enabled: true, Status: "pending",
  internal/discover/discover.go:73:  Origin:    "discovered",
  internal/discover/seed.go:58:    Origin:   "seed", Enabled: true, Status: "pending", Note: note,
  internal/store/store.go:459:  if x.Origin == "" {
  internal/store/store.go:460:    x.Origin = "manual"
  ```
  ```
  $ grep -niE 'CHECK.*origin|origin.*CHECK|origin.*IN' internal/store/schema/canonical.sql
  29:  checksum_origin TEXT NOT NULL DEFAULT ''
  ```
  ```
  $ nl -ba internal/store/store.go | sed -n '458,461p'
   458 func (s *Store) AddSource(x Source) (int64, error) {
   459   if x.Origin == "" {
   460     x.Origin = "manual"
   461   }
  ```
- **影响范围**：内部调用者（`seed`/`discover`）当前写入固定合法值，故生产路径暂无越界值；但 Store 边界缺少强制约束，任何新增调用方（导入、脚本、未来 API）可写入任意 provenance 字符串。因 `origin` 未参与认证/信任/拨号（见 §3.0），**当前无权限扩大风险**；主要影响是可观测性与 §3.1「三种身份必须分离」的字段卫生。
- **修订建议**：在 DDL 增加 `CHECK(origin IN ('seed','discovered','manual'))`（或在 `AddSource`/`UpdateSource` 统一 validator 中拒绝越界值），并在 Web 回显中去掉 `|| x.origin` 兜底，改为显示「未知来源」。此为 G1 可顺带收口的低风险改动，不得与 Endpoint 语义混在一起。
- **不确定性**：无法确认是否存在历史库中已有越界 `origin` 值（未读取任何数据库，符合只读约束）；若存在，加 CHECK 前需评估迁移兼容性。

---

### F-02 — P2 — 流式响应中途换源后，`X-ML-Source` 与面板任务来源仍停留在最初选中的源

- **文件:行号**：`internal/gateway/stream.go:551-557`（写头 + `WriteHeader`）、`:562`（任务 `oneSource(tgt)`）、`:724-727`（换源更新 `plan.Source`）、`:1430-1436`（`oneSource`）。
- **执行路径**：`fillStream` → 初始 target 设 `plan.Source = t.c.Name`（:321-324）→ `w.Header().Set("X-ML-Source", plan.Source)` + `w.WriteHeader(200)`（:551-557，响应头已提交）→ 流式体中 `streamWatch` 触发中途换源，`plan.Source = ntgt.c.Name`（:726），但 Go `http.ResponseWriter` 在 `WriteHeader` 后对 Header 的修改不再发送 → 客户端看到的 `X-ML-Source` 仍是初始源；面板任务在 :562 以 `oneSource(tgt)`（初始 target）创建，换源后未更新。
- **复现/验证证据**（静态取证，命令+真实输出）：
  ```
  $ nl -ba internal/gateway/stream.go | sed -n '551,557p;724,727p'
   551   if plan.Source != "" {
   552     h.Set("X-ML-Source", plan.Source)
   553   }
   554   // 边下边发也要写清缓存语义，否则边缘只能按默认策略猜，
   556   g.cacheHeadersPlan(h, plan)
   557   w.WriteHeader(http.StatusOK)
   724   // 续传元数据必须绑定真正在供数的源，不能停在初始地址。
   725   plan.Upstream = ntgt.u
   726   plan.Source = ntgt.c.Name
  ```
  ```
  $ grep -n 'X-ML-Source\|plan.Source' internal/gateway/stream.go
  322: plan.Source = t.c.Name
  551: h.Set("X-ML-Source", plan.Source)
  552: ... (同上)
  726: plan.Source = ntgt.c.Name
  1140: plan.Source = src
  1183: w.Header().Set("X-ML-Source", src)
  ```
  对照缓冲型 Manifest 路径是**正确**的：`internal/gateway/registry_multi_origin_test.go:693-695` 断言回退后 `X-ML-Source` 指向真正服务的第二源。
- **影响范围**：仅影响**流式透传路径**（raw/blob pass-through）的可观测性；不影响缓存身份、认证或响应体正确性。任务书 §2.5/§11 明确要求「Gateway 重试后必须准确反映最终来源」「实际回源 Endpoint 的记录应反映最终完成响应的 Endpoint」，本基线在流式路径尚未满足。
- **修订建议**：此项属任务书 §2.5/§11 标注的 **G1 观测性待冻结设计项**（「未冻结前不得擅自变更既有 X-ML-Source 行为」）。建议 G1 冻结时明确：①流式响应是否允许在首字节后追加/改写来源标识（HTTP 头不可变，可能需要 trailer 或日志侧记录）；②面板活跃任务的来源列表是否随换源更新；③字段语义表示「最初选中」还是「最终成功」。**本线不要求在冻结前改代码**。
- **不确定性**：无 Go 工具链，未能执行 `go test -run TestMultiOriginSecondSourceFailoverKeepsDigest` 等用例验证流式换源的实际 Header 字节；结论基于 Go `net/http` 的 `WriteHeader` 后 Header 不可变语义 + 静态调用顺序。需在 G1 阶段用真实流式换源测试确认。

---

### F-03 — P2 — CDN 307 落地响应缺 `Docker-Content-Digest` 时，按请求路径合成该头（「声明」而非「验证」）

- **文件:行号**：`internal/gateway/stream.go:1173-1180`。
- **执行路径**：`serveBlob`/透传出口 → `copyHeader` 从上游复制 `Docker-Content-Digest` → 若为空且 `blobDigestFromPath(r.URL.Path)` 可解析 → 以**请求 URL 中的 digest** 写入响应头，并附 `X-ML-Digest: request` 标明来源。
- **复现/验证证据**（静态取证，命令+真实输出）：
  ```
  $ nl -ba internal/gateway/stream.go | sed -n '1173,1180p'
  1173   // 307 到 CDN 后落地响应常缺 Docker-Content-Digest，按请求路径补。
  1174   // 这不是校验结果：X-ML-Digest: request 标明来源，
  1175   // 免得把「补齐」读成「已验证」。
  1176   if w.Header().Get("Docker-Content-Digest") == "" {
  1177     if d := blobDigestFromPath(r.URL.Path); d != "" {
  1178       w.Header().Set("Docker-Content-Digest", d)
  1179       w.Header().Set("X-ML-Digest", "request")
  1180     }
  ```
- **影响范围**：若下游客户端/监控只消费 `Docker-Content-Digest` 而忽略 `X-ML-Digest: request`，可能把「按请求路径声明的 digest」误当成「已对响应体验证的 digest」，在源内容错配/污染时放松校验。与 §10.2/§10.3「Manifest digest / Blob digest 必须验证」的精神有张力。代码已用 `X-ML-Digest: request` 做了明确区分，**属于有意兼容行为**，风险条件性成立。
- **修订建议**：G1 冻结时明确 `X-ML-Digest: request` 是否为对外契约；若否，考虑在文档/测试中锁定「该头仅来自请求路径、不代表验证」，并审计内部是否有任何代码把该头当验证结果消费。不建议在冻结期直接删除该兼容行为。
- **不确定性**：未追踪所有下游消费者（外部客户端不可控）；未确认 `blobDigestFromPath` 是否对路径做严格格式校验（仅核对了调用点）。

---

### F-04 — P2 — HTTP 源「显式授权」只有 Web 端 `confirm()`，服务端/API 路径无持久化授权标记

- **文件:行号**：`internal/api/web/index.html:1517`；`internal/api/api.go:635-664`；`internal/probe/probe.go:308-322`（`isPlainHTTP`/`tlsEndpoint` 只判 scheme，不做授权）。
- **执行路径**：Web 新增源表单 → `index.html:1517` 在 `scheme === 'http'` 时弹 `confirm('已选择 HTTP：认证信息与传输内容将以明文传输…确认继续？')`，用户取消则 `return`；绕过 Web 直接 `POST /api/sources` → `api.go:635` 仅校验 `scheme ∈ {http,https}`，:638 `parseEndpointAddress`，:661 直接 `AddSource`，**无 HTTP 授权检查、无持久化授权位**。
- **复现/验证证据**（静态取证，命令+真实输出）：
  ```
  $ grep -rniE 'allow_http|http_sources|plain_http|require.*confirm|confirmation' internal/config/*.go internal/api/api.go internal/probe/*.go | grep -v _test.go
  (无输出)
  ```
  ```
  $ grep -n "scheme === 'http'" internal/api/web/index.html
  1517:  if (scheme === 'http' && !confirm('已选择 HTTP：认证信息与传输内容将以明文传输，可能被窃取或篡改。确认继续？')) return;
  ```
  ```
  $ nl -ba internal/api/api.go | sed -n '635,636p;658,664p'
  635  writeJSON(w, 400, ... "scheme 只能是 http 或 https" ...)
  658  id, err := s.st.AddSource(store.Source{
  661    Origin: "manual", Enabled: true, Status: "pending",
  ```
- **影响范围**：在 G1 之前 Node==Source 只有一个 base_url，Web confirm 是唯一「显式授权」入口；但 API 直连可无确认创建 HTTP 源。相较任务书 §3.4「HTTP 必须保持显式授权，不得因同 Node 的 HTTPS Endpoint 可用就推断另一个 HTTP Endpoint 安全」以及用户指定的「HTTP 降级必须逐 Endpoint 显式授权（Web confirm）」，本基线的授权是**客户端侧的、非持久化的、API 可绕过的**。注意：凭据本身有独立保护（`credentials.go:35` `credWriteAllowed` 要求 HTTPS，HTTP 需 `ML_ALLOW_HTTP_CREDENTIALS=1`），所以**不会因 HTTP 源导致凭据明文外发**；风险限于 HTTP 传输内容本身。
- **修订建议**：G1 冻结逐 Endpoint 授权位时，明确 HTTP 授权是否为持久化字段（如 `endpoint.allow_http` + 确认审计），并要求 API 写入与 Web 表单走同一服务端校验；Web confirm 保留为 UX，不作为唯一安全边界。
- **不确定性**：任务书把「Web confirm」列为授权机制，可能意味着 UI 确认即被视为充分授权；API 是否必须强制属 G1 冻结项。因无 Go 工具链，未执行端到端请求验证，结论基于静态路由与表单代码。

---

## 4. 无法确认事项（单列）

1. **G1 能力在本基线不存在，无法审计其实现**：无 `endpoints` / `logical_nodes` / `source_id_aliases` 表（已由 `grep -niE 'source_id_aliases|CREATE TABLE endpoints|logical_nodes' internal/store/schema/*.go internal/store/*.go` 空输出确认）。因此以下任务书项目**无法确认**：逐 Endpoint 端口/地址类型表单、合并向导冲突逐项确认、旧 ID 301/410 退役、Node/Endpoint 双层状态机、Endpoint 级 generation、逐 Endpoint HTTP 授权、X-ML-Source 的 Node/Endpoint ID 扩展。报告不把这些缺失当作缺陷，也不宣称其正确。
2. **未执行任何测试**：本环境 `go: command not found`（`go version` 输出 `/usr/bin/bash: line 17: go: command not found`），无法运行 `go test`。所有证据是静态取证；F-02/F-03/F-04 的运行时表现建议由具备工具链的线复验。
3. **历史库数据**：严格只读，未打开任何 SQLite 数据库，无法确认历史库中是否存在越界 `sources.origin`、重复 Origin、或 Pending/Quarantined 凭据记录的实际分布。
4. **`blobDigestFromPath` 的严格性**：仅核对调用点（F-03），未逐行审计其解析逻辑是否拒绝畸形/路径穿越形式的 digest。
5. **X-ML-Source G1 语义**：字段是否扩展 Node/Endpoint 维度、表示最初还是最终 Endpoint，仍待 G1 冻结；本线按任务书要求未修改既有行为。
6. **seed/discovered 源是否自动获得 trusted**：`discover/seed.go` 与 `discover/discover.go` 写入固定 provenance，但完整信任链路（是否自动置 `trusted=1` 或写入 `trusted_source_mappings`）未在本线逐条追踪；本报告的信任边界结论限于显式映射表本身。
7. **README/文档一致性**：未逐页核对 `docs/evidence/3.5.27/gateway-endpoint-flow.md` 等产出物是否存在（§2.5 要求），因该文件属文档产出非代码取证范围。

---

## 5. 结论

- 三 SHA **全部通过**（OK），worktree 干净，无 BLOCKED。
- 未发现 P0/P1。
- 既有安全边界（三身份分离、Host 级凭据、Realm/重定向、probe TLS、缓存身份、跨源 `.part` 隔离、X-ML-Source 现状语义、Gateway 两级选择）经代码核实**符合冻结口径**。
- 发现 **4 项 P2/P3** 观察项：F-01（provenance 无枚举校验）、F-02（流式换源后来源标注停留初始源）、F-03（digest 按路径合成，有 `X-ML-Digest: request` 缓解）、F-04（HTTP 授权仅 Web confirm、API 可绕过）。其中 F-02/F-03 与任务书标注的 G1 待冻结设计项重叠，本报告**未建议冻结前改动代码**。
- 产出文件：`/opt/data/cache/scratch/3.5.27-review/line-C/report.md`（本文件）。
