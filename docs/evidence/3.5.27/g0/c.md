# G0 全仓代码取证 — C 线复核 + 安全/协议补充

**取证员**：G0 C 线（只读事实取证）
**worktree**：`/opt/data/cache/scratch/3.5.27-review/wt-g0-c`（HEAD `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`）
**模式**：严格只读；未修改 worktree 任何文件，未提交、未迁移、未部署。取证期间 `git status --porcelain` 始终为空（启动与结束各核验一次）。
**证据性质**：静态 `file:line` + 调用链 + 状态转换 + 真实测试执行。所有命令输出均来自本 worktree 的 `HEAD` 内容；测试在 `HEAD` 的 `git archive` 干净导出副本上执行，审计 worktree 未被写入。
**原报告**：`/opt/data/cache/scratch/3.5.27-review/line-C/report.md`（F-01~F-04 为待复核项）
**清单**：`/opt/data/cache/scratch/3.5.27-review/g0/VERIFY-CHECKLIST.md`

---

## 0. 基线与工具链核验

| 项 | 冻结/期望 | 实测 | 结论 |
|---|---|---|---|
| worktree HEAD | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | `git rev-parse HEAD` = `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | OK |
| 工作树状态 | 干净 | `git status --porcelain` 空（开始/结束均核验） | OK |
| 应用版本常量 | 冻结基线为 3.5.26 | `internal/version/version.go:13 const Version = "3.5.26"` | OK（符合任务书 §1.2） |
| Schema 版本常量 | 3.5.17 | `internal/store/schema/schema.go:19 const Version = "3.5.17"` | OK |
| Go 工具链 | 任务书要求记录 | 宿主 `go: command not found`；但本机 Docker 可用且有缓存镜像 `golang:1.24-alpine`，`GOTOOLCHAIN=auto` 自动下载 `go1.27.3`（匹配 `go.mod` 的 `go 1.27.3`）| **已执行真实测试**（弥补原 C 线"无工具链"缺口） |

**测试执行说明（与原 C 线的关键差异）**：原 C 线报告称"本环境无 Go 工具链，未执行 `go test`"；本取证通过 Docker `golang:1.24-alpine` 容器 + `GOTOOLCHAIN=auto` 实际跑通测试。命令（在 `HEAD` 的 `git archive` 导出副本 `/opt/data/cache/scratch/3.5.27-review/g0-test-export` 内，容器 `ml-g0-test`）：

```
go test ./internal/v2auth/                          → ok (0.008s)
go test ./internal/gateway/ ./internal/store/ ./internal/probe/ \
        ./internal/safehttp/ ./internal/discover/ ./internal/api/
   → gateway ok(111.9s) / store ok(12.4s) / probe ok(0.7s) /
     safehttp ok(0.005s) / discover ok(0.004s) / api ok(15.0s)
go test ./internal/gateway/ -run 'TestMultiOriginSecondSourceFailoverKeepsDigest|TestRegistryBlobRangeSynthesizesDigest' -v
   → TestMultiOriginSecondSourceFailoverKeepsDigest PASS
     TestRegistryBlobRangeSynthesizesDigest PASS
go test ./internal/gateway/ -run 'TestStreamSwitch' -v
   → 6 个 TestStreamSwitch* 全部 PASS（见各条证据）
```

测试容器用毕已 `docker rm -f ml-g0-test` 清理。导出副本位于 worktree 之外，不影响审计基线。

**基线形态前提**：`canonical.sql` 只有 `sources` 单实体（Node 级），无 `endpoints` / `logical_nodes` / `source_id_aliases` 表。任务书标注「G1 待冻结」的 Endpoint 级语义（逐 Endpoint 授权、Endpoint 维度 X-ML-Source、合并向导、旧 ID 退役、Endpoint 级状态/代次）在本基线**尚无实现**。本报告只审计既有行为，不把"未实现"误报为"已实现且有缺陷"，也不把设计差异定性为生产 Bug。

---

## 1. C-F01 — `sources.origin`（Source Provenance）无枚举校验

- **问题 ID + 来源**：C-F01（清单 `[P2] 安全`）；原报告 F-01（P2）。
- **文件:行号 + 函数**：
  - `internal/store/store.go:34` `Source.Origin string json:"origin" // seed | discovered | manual`（结构体注释声明取值域）
  - `internal/store/store.go:458-461` `func (s *Store) AddSource`：仅当 `x.Origin == ""` 时默认 `"manual"`，**无任何枚举校验**；`:523-525` 直接 `INSERT ... origin ... x.Origin` 落库。
  - `internal/store/store.go:242-247` `scanSource`：`:244` 从 DB 读回 `&x.Origin` 后原样返回，无校验/归一化。
  - `internal/store/schema/canonical.sql:32-60` `CREATE TABLE sources`：`origin TEXT NOT NULL DEFAULT 'manual'`（:37），**无 `CHECK(origin IN (...))` 约束**（全表仅 `UNIQUE(base_url)` :59）。
  - `internal/api/api.go:658-664` `createSource` 写路径：服务端**不接受客户端 origin 字段**（请求结构 `:600-605` 仅 `name`/`endpoint`；`firstUnknownField` 白名单 :617），固定写 `Origin: "manual"`（:661）。
  - `internal/api/web/index.html:793` 回显：`{seed:'内置', discovered:'发现', manual:'自定义'}[x.origin] || x.origin`——未知值以 `|| x.origin` 兜底原样显示。
- **调用链 / 状态转换**：
  - 三条生产写入者，全部写死合法值：`api.go:661 "manual"`、`discover/seed.go:58 "seed"`、`discover/discover.go:73 "discovered"`。
  - 越界路径：`任意调用方 Store.AddSource(Source{Origin:"任意值"})` → `store.go:459` 仅判空 → `store.go:523 INSERT` → `sources.origin` 落库 → `scanSource :244` 读回 → API `json:"origin"` 序列化 → `index.html:793` 回显。
  - 全仓 `grep -rn "Origin:" ... --include=*.go | grep -v _test.go` 只有上述 3 个业务写入者（另有 `store/policy.go:105 SourceOrigin`、`schema.go:318 Origin` 为同名无关字段）。
- **相关测试及真实执行**：`go test ./internal/store/ ./internal/discover/ ./internal/api/` 全部 **ok**（真实执行，见 §0）。全仓无 `validOrigin` / `checkOrigin` / `CHECK.*origin` 校验函数或测试（grep 仅命中 `store.go:34` 注释）——**测试缺口**：没有任何用例断言"越界 origin 被拒绝"。
- **触发条件 / 影响范围**：Store 边界缺少强制约束；当前 3 个生产调用方均写合法值，故**生产路径暂无越界值**。任何新增调用方（离线导入、脚本、未来 API/迁移）可写入任意 provenance 字符串。因 `origin` 未参与认证/信任/拨号（原报告 §3.0 已核实，本取证复核：全仓无 `origin` 参与 v2auth/safehttp/调度决策），**当前无权限扩大风险**；影响限于可观测性/字段卫生与任务书 §3.1 三种身份分离。
- **结论**：**成立（P2，现状边界缺陷，非生产触发）**。核心事实（Store 与 API 均不校验枚举、DDL 无 CHECK、回显 `|| x.origin`）全部属实；原报告"生产路径暂无越界值"的限定也成立。
- **分类**：**设计缺口 + 测试缺口**（Store 边界缺少枚举守卫且无测试防线）。**不是**"已发生的生产 Bug"——既有 3 条写路径无越界值。定性为 G1 可顺带收口的低风险项：DDL 加 `CHECK(origin IN ('seed','discovered','manual'))` 或 `AddSource` 统一 validator，并去掉 Web 回显兜底。注意：加 CHECK 前需评估历史库兼容性（本取证未读取任何 DB，符合只读约束）。

---

## 2. C-F02 — 流式响应中途换源后 `X-ML-Source` 停留最初源

- **问题 ID + 来源**：C-F02（清单 `[P2] 安全`）；原报告 F-02（P2）。
- **文件:行号 + 函数**：
  - `internal/gateway/stream.go:551-557`（`fillStream` 写头段）：`if plan.Source != "" { h.Set("X-ML-Source", plan.Source) }` → `g.cacheHeadersPlan(h, plan)` → **`w.WriteHeader(http.StatusOK)`（:557，响应头提交）**。
  - `internal/gateway/stream.go:322-324`（`fetchViaSource` 成功设初始源）：`plan.Source = t.c.Name; plan.Upstream = t.u`。
  - `internal/gateway/stream.go:561` 面板任务：`task := g.tasks.start(..., oneSource(tgt))`（**以初始 target 建任务**）；`defer task.finish(...)`（:562）——任务源列表全程不随换源更新。
  - `internal/gateway/stream.go:694` → `g.trySwitchWithSpeed(...)`；`:722-727` 换源后 `tgt = ntgt`；`plan.Upstream = ntgt.u; plan.Source = ntgt.c.Name`（:725-726）——**更新了 plan.Source，但响应头已提交，Go `net/http` 在 `WriteHeader` 后对 Header 的修改不再发送给客户端**。
  - `internal/gateway/stream.go:1430-1435` `oneSource(t *fetchTarget)`：固定返回 `[]string{t.c.Name}`（初始源），无更新路径。
  - 对照（缓冲/非流式路径正确）：`internal/gateway/gateway.go:421-425 setSource()` → `w.Header().Set("X-ML-Source", plan.Source)`；调用点 `gateway.go:506,580`、`git.go:72`、`registry.go:198`（均在写头前）；`registry.go:497-498 writeHeadOK` 命中镜像源时设头。
  - 测试：`internal/gateway/registry_multi_origin_test.go:693-694` `TestMultiOriginSecondSourceFailoverKeepsDigest` 断言回退后第二源 `X-ML-Source == goodSrv.URL`（缓冲路径，**真实执行 PASS**）；`registry_head_test.go:177,215,335,357` 断言回官方时空值。
- **调用链 / 状态转换**：`fillStream` → 初始 `plan.Source = 源A`（:322）→ `h.Set("X-ML-Source",源A)` + `WriteHeader(200)`（:551-557，**头固化**）→ 流式体中 `streamWatch` 判慢 → `trySwitchWithSpeed` 选中源B → `plan.Source = 源B`（:726，**仅内存生效**）→ 客户端收到的仍是 `X-ML-Source: 源A`；面板任务 `oneSource(tgt)` 也停在源A。
- **相关测试及真实执行**：
  - `go test ./internal/gateway/` **ok**（111.9s，真实执行）。
  - `go test ./internal/gateway/ -run TestMultiOriginSecondSourceFailoverKeepsDigest -v` → **PASS**（缓冲路径正确）。
  - `go test ./internal/gateway/ -run TestStreamSwitch -v` → 6 个用例全部 **PASS**（`TestStreamSwitchToVerifiedSource` 等），但这些用例**只断言换源内容/校验器/`.part` 丢弃，不断言流式响应头 X-ML-Source**——构成**测试缺口**：全仓无任何流式路径换源后响应头/任务源列表的断言（grep `X-ML-Source` 在 `*_test.go` 无 `stream*_test.go` 命中）。
- **触发条件 / 影响范围**：仅**流式透传路径**（raw/blob pass-through，`fillStream`）且发生**中途换源**时。影响可观测性（`X-ML-Source` 报最初源、面板任务来源停留初始源）；**不影响缓存身份、认证或响应体正确性**（换源经 `switchAcceptable` 验证，`watch.go:338-375`）。任务书 §2.5/§11 明确"Gateway 重试后必须准确反映最终来源""实际回源 Endpoint 的记录应反映最终完成响应的 Endpoint"（§2.5:652、§11:2081），但同段把 X-ML-Source 语义扩展列为 **G1 待冻结观测性设计项**，且"未冻结前不得擅自变更既有 X-ML-Source 行为"。
- **结论**：**部分成立（P2）**。事实成立：流式换源后 `plan.Source` 更新但头已提交无法改、面板任务停留初始源，与 §2.5/§11 目标存在差距。但：(1) 任务书明确把此语义列为 G1 待冻结设计项，未冻结前**不应改既有行为**，故当前不构成"生产 Bug"；(2) 无 Go `net/http` 运行时证据显示实际返回的 Header 字节（静态取证基于 `WriteHeader` 不可变语义，虽已跑通测试但无专门流式换源头断言）。原 C 线结论方向正确，本取证**补上了真实测试执行**并确认"无流式头断言测试"这一测试缺口。
- **分类**：**设计缺口（G1 待冻结观测性项）+ 测试缺口**。**不是**当前生产代码缺陷。修订建议：G1 冻结时明确流式响应是否允许首字节后追加/改写来源标识（HTTP 头不可变，可能需 trailer 或日志侧记录）、字段语义表示"最初选中"还是"最终成功"；冻结前不改代码。

---

## 3. C-F03 — CDN 307 缺 `Docker-Content-Digest` 时按请求路径合成

- **问题 ID + 来源**：C-F03（清单 `[P2] 安全`）；原报告 F-03（P2）。
- **文件:行号 + 函数**：
  - `internal/gateway/stream.go:1165-1181`（透传出口 `copyHeader` 后）：`:1165-1172` 从上游复制 `Docker-Content-Digest` 等头；`:1173-1181` 若 `Docker-Content-Digest` 为空且 `blobDigestFromPath(r.URL.Path)` 返回非空 → `w.Header().Set("Docker-Content-Digest", d)` + `w.Header().Set("X-ML-Digest", "request")`。
  - `internal/gateway/stream.go:1290-1302` `blobDigestFromPath(p)`：`strings.LastIndex(p,"/blobs/")`；要求 `sha256:` 前缀、不含 `/?#`、`len == len("sha256:")+64`（即 64 位 hex 长度），返回该 digest。**有格式校验（严格长度/前缀/非法字符），但不对响应体做哈希验证**。
  - 测试：`internal/gateway/registry_test.go:216-229` `TestRegistryBlobRangeSynthesizesDigest`——上游 `noDigestHeader=true` 模拟 307 到 CDN 无摘要头，断言补上的 `Docker-Content-Digest == f.up.blobDigest()`（**真实执行 PASS**）。
- **调用链 / 状态转换**：上游 307→CDN 落地响应无 `Docker-Content-Digest` → `copyHeader` 不写入该头 → `w.Header().Get("Docker-Content-Digest") == ""` → `blobDigestFromPath(请求 URL 路径)` 解析出请求 digest → 以**请求 URL 中的 digest** 写响应头 + `X-ML-Digest: request` 标注来源。**语义是"按请求声明补齐"，不是"对响应体验证"**——代码注释 :1173-1175 已明确声明。
- **相关测试及真实执行**：
  - `go test ./internal/gateway/ -run TestRegistryBlobRangeSynthesizesDigest -v` → **PASS**（真实执行）。
  - `go test ./internal/gateway/` 全包 **ok**。
  - 原 F-03 §4 不确定性第 4 点"`blobDigestFromPath` 未逐行审计"——**本取证已补齐**：`stream.go:1292-1302` 确认有格式校验（前缀/长度/非法字符），无路径穿越形式（`/?#` 被拒）。但**仍不验证响应体内容**，仅声明。
- **触发条件 / 影响范围**：仅当上游 307 到 CDN 且落地响应缺 `Docker-Content-Digest` 时。下游客户端/监控若只消费 `Docker-Content-Digest` 而忽略 `X-ML-Digest: request`，可能把"按请求路径声明的 digest"误当"已验证 digest"，在源内容错配/污染时放松校验。代码已用 `X-ML-Digest: request` 明确区分，**属有意兼容行为**。
- **结论**：**成立（P2，条件性成立）**。合成代码位置、语义（声明非验证）、`blobDigestFromPath` 格式校验、`X-ML-Digest: request` 缓解标记全部核实；测试用例真实存在且 PASS。原 C 线结论成立，本取证把"未逐行审计 blobDigestFromPath"的不确定性消除。
- **分类**：**设计缺口（有意兼容行为，非生产 Bug）**。修订建议：G1 冻结 `X-ML-Digest: request` 是否为对外契约；审计内部是否有代码把该头当验证结果消费。本取证补充：全仓 grep `X-ML-Digest` 仅 `stream.go:1179` 一处写入，**无内部消费点**，故对内无"误当验证"风险；风险仅在外部客户端。

---

## 4. C-F04 — HTTP 源"显式授权"仅 Web `confirm()`，服务端/API 无持久化授权标记

- **问题 ID + 来源**：C-F04（清单 `[P2] 安全`）；原报告 F-04（P2）。
- **文件:行号 + 函数**：
  - `internal/api/web/index.html:1517`：`if (scheme === 'http' && !confirm('已选择 HTTP：认证信息与传输内容将以明文传输，可能被窃取或篡改。确认继续？')) return;`——**客户端侧确认，唯一"显式授权"入口**。
  - `internal/api/api.go:600-605` `createSource` 请求结构：仅 `name` + `endpoint{scheme,address}`，**无 allow_http / 授权字段**；`:617-620` `firstUnknownField` 白名单拒绝多余字段；`:633-636` 仅校验 `scheme ∈ {http,https}`；`:638-642` `parseEndpointAddress`；`:658-664` 直接 `AddSource`，**无 HTTP 授权检查、无持久化授权位**。
  - `internal/store/store.go:23-60` `Source` 结构体 + `canonical.sql:32-60 sources` 表：**无 `allow_http` / `allow_plain_http` / 持久化授权字段**。
  - `internal/probe/probe.go:237,310-322` `tlsEndpoint` / `isPlainHTTP`：只判 scheme（`isPlainHTTP` 对 HTTP 源跳过 TLS 探测），**不做授权判定**。
  - 凭据独立保护：`internal/api/credentials.go:26-35 credWriteAllowed` 要求 `r.TLS != nil` 或 `X-Forwarded-Proto: https` 或 `ML_ALLOW_HTTP_CREDENTIALS=1`；`:127-128,224-225,262-263` 不符返回 403 `https_required`。
  - 运行时 `AllowPlainHTTP`（非持久化）：`internal/v2auth/policy.go:35-37`（注释明确"不是 DB 字段"）；`internal/gateway/gateway.go:788 p.AllowPlainHTTP = se.Scheme() == endpoint.HTTP`（由实际回源 scheme 派生）；`internal/store/policy.go:79,104` 运行时上下文。
- **调用链 / 状态转换**：Web 表单选 HTTP → `index.html:1517 confirm()` → 用户取消则 `return`（拦截）；用户确认 → `POST /api/sources` → `api.go:633` scheme 校验、:658 `AddSource` → 落库。**绕过路径**：直接 `POST /api/sources` 不带 confirm（API 无此概念）→ 同样通过 scheme 校验 → `AddSource` 创建 HTTP 源，**无授权检查、无授权位落库**。
- **相关测试及真实执行**：`go test ./internal/api/ ./internal/probe/ ./internal/v2auth/` **ok**（真实执行，见 §0）。全仓 `grep -rniE 'allow_http|http_sources|plain_http|require.*confirm|confirmation' internal/config/*.go internal/api/api.go internal/probe/*.go | grep -v _test.go` 无"授权标记"命中——**测试缺口**：无"API 直连创建 HTTP 源应被拒"的断言。
- **触发条件 / 影响范围**：Node==Source 单 base_url 的 G0 基线中，Web confirm 是唯一授权入口；API 直连可无确认创建 HTTP 源。**关键缓解**：凭据写入有独立 HTTPS 门禁（`credWriteAllowed`），故**不会因 HTTP 源导致凭据明文外发**；风险限于 HTTP 传输内容本身的明文/被篡改。任务书 §3.4 "HTTP 必须保持显式授权，不得因同 Node 的 HTTPS Endpoint 可用就推断另一个 HTTP Endpoint 安全"、§0.5 不变量 7 "HTTP 必须逐 Endpoint 显式授权"——本基线授权是**客户端侧、非持久化、API 可绕过**。注意：用户指定授权机制"Web confirm"可能意味着 UI 确认即被视为充分授权，API 是否强制属 G1 冻结项。
- **结论**：**成立（P2）**。Web confirm 唯一授权、服务端/API 无 allow_http 持久化字段、API 直连可绕过、凭据有独立 HTTPS 保护——全部核实。本取证**补上了真实测试执行**并确认无授权断言测试。
- **分类**：**设计缺口 + 测试缺口**（G1 待冻结的逐 Endpoint 授权语义未在基线实现）。**不是**"已发生的生产安全事件"——既有 Web 流程有 confirm，凭据传输另受 HTTPS 门禁。修订建议：G1 冻结逐 Endpoint 授权位（如 `endpoint.allow_http` + 确认审计），要求 API 写入与 Web 表单走同一服务端校验，Web confirm 仅作 UX 而非唯一安全边界；冻结前不改代码。

---

## 5. 补充风险：三线未覆盖但与目标设计直接相关

> 说明：以下为对 §3（信任边界/Realm/认证/凭据隔离/缓存身份/Gateway 协议兼容）及三种身份分离、跨 Endpoint 数据污染、X-ML-Source 语义的主动取证。因本基线是 G1 之前单实体模型，多数"逐 Endpoint 隔离"能力**尚未实现**，归为设计缺口/待冻结，不误报为生产 Bug。

### S-01 — 三种身份分离现状：CODE_PROVEN，无混用（正向核验，非问题）
- 证据：`sources.origin` = provenance（`canonical.sql:37`、`store.go:34`），全仓无参与认证/信任/拨号；`Endpoint Origin` = `endpoint.Endpoint`（Scheme+CanonicalHost+EffectivePort），用于 `.part` 绑定（`stream.go:1014-1022`）、Realm Origin 判定（`v2auth/policy.go:90-130`）、重定向 Origin（`v2auth/identity.go:246-258`）；`RegistryIdentity` = plan 逻辑 Host（`gateway.go:771-788`）。
- 结论：**成立（无风险）**。三类身份在冻结基线中语义分离，符合任务书 §3.1。生产代码无缺陷。
- 分类：正向事实（无缺口）。

### S-02 — 缓存身份与 Endpoint 身份隔离现状：CODE_PROVEN（正向核验，非问题）
- 证据：`internal/store/epoch.go:111-134` `RegistryCacheKey`/`ManifestCacheKey`——Manifest 键 `ep.Origin()+"/"+repo+":"+ref+"|accept="`，只取规划期 Registry Endpoint（Scheme+CanonicalHost+EffectivePort），**不含 Source ID/Endpoint ID/Node ID**（`epoch.go:124-126` 注释明示）；Blob 键 `docker:b:<epoch>:sha256:...`（:110）按内容 digest。服务对外 ETag 用内容 SHA256（`gateway.go:1872-1873`，跨源稳定）。
- 结论：**成立（无风险）**。缓存身份与"实际回源 Source/Endpoint"已隔离，符合 §10.1。Endpoint 级隔离增强属 G1 待冻结。
- 分类：正向事实（无缺口）。

### S-03 — 跨 Endpoint `.part` / Range / ETag 污染：现有防护 CODE_PROVEN（正向核验，非问题）
- 证据：
  - `.part` 绑定当前上游：`stream.go:1014-1024 pickPartial` 仅接受 `p.URL == u.String()` 的 `.part`，否则 `DropPartial`；换源后未完成 `.part` 一律丢弃（`stream.go:732-733 crossSource=true` + `1005-1008 unverified→DropPartial`）。
  - Range/ETag 换源校验：`watch.go:338-375 switchAcceptable`——中途接管**只接受 206**（200 一律拒绝，:351-356）；`Content-Range` 严格匹配 `start==sent && end==total-1 && tot==total`；验证器强 ETag 必须一致（`verifierMatch watch.go:203-209`），一侧有强 ETag 另一侧无时只有完整 64 位 SHA-256 才允许兜底（`verified=false`），双方无验证器必须有可信 ExpectSHA。
  - `midparallel.go:156-161`、`parallel.go:239` 并行 Range 同样严格校验区间。
  - 测试：`TestStreamSwitchRejectsVersionChange`（ETag v1↔v2 拒绝）、`TestStreamSwitchUnverifiedDropPartial`、`TestStreamSwitchDropsPartialAfterVerifiedSwitch`、`TestStreamSwitch200FirstBlockBeyondSent` —— **真实执行全部 PASS**。
- 结论：**成立（无风险）**。当前跨源拼接/续传/ETag 复用有严格防线，符合 §3.5 默认规则。注意：这些保护针对"同一 URL 换源"，3.5.27 多 Endpoint 下不同 Endpoint 的 URL/ETag 隔离属 G1 待冻结细化。
- 分类：正向事实（无缺口）；测试充分。

### S-04 — Realm / 认证 / 凭据隔离现状：CODE_PROVEN（正向核验，非问题）
- 证据：`v2auth/policy.go:90-130 PolicySnapshot.Allows`——HTTP Realm 必须 `AllowPlainHTTP` 且完整 Origin 全等（:106-110），userinfo 一律拒绝（:94-96），HTTPS 按 CanonicalHost+Scheme 比较；`v2auth/identity.go:110-140 AuthorizeCredential` 同时要求 `IdentityOfficial`、`sourceID==0`、`policy.Official`、三方 Host 相等、`CredGenKnown`、gen 相等；`registryauth.go:29-35 tokenKey` 含 SourceID/Host/Realm/Service/Scope/CredGen/PolicyGen；`identity.go:225-286 RedirectPolicy` 拒绝 HTTPS→HTTP 降级、Token 重定向仅同源、CDN StripAuth。
- 相关测试：`v2auth` 全包 **ok**（真实执行）；`TestAuthorizeCredentialRequiresOfficial`、`TestAllowsRealmMatrix`、`TestRedirectPolicyOriginMatrix` 等存在。
- 结论：**成立（无风险）**。凭据为 Host 级、不跨 Node/Endpoint 共享，符合 §3.3 四判定。G1 的多 Endpoint 逐端点凭据授权细化待冻结。
- 分类：正向事实（无缺口）。

### S-05 — DNS rebinding / 私网 / TLS 拨号边界：CODE_PROVEN（正向核验，非问题）
- 证据：`safehttp/safehttp.go:3-4,101-171,183,234-291`——拨号层 `Dialer.Control` 校验解析后真实 IP（防 rebinding），`AllowPrivate` 只放行 RFC1918/ULA、回环始终拒绝，`CheckIPStrict`/`StrictDialer` 供 Pin 等严格路径；`probe/probe.go:236-286 tlsInfo`——`ServerName: host`（:261）用裸 Host 而非 URL Authority，`InsecureSkipVerify:true` 仅用于读叶子证书诊断，独立 `verifyChain(cs, host)`（:283）用系统根验证链。
- 结论：**成立（无风险）**。符合 §3.4。IP literal / SNI / 端口细化属 G1 待冻结。
- 分类：正向事实（无缺口）。

### S-06 — `X-ML-Source` 语义现状与 Gateway 协议兼容（补充观测，关联 C-F02）
- 证据：
  - 现有语义（任务书 §2.5:651 冻结现状）：镜像回源写镜像源名（`gateway.go:423`、`registry.go:498`）、回官方为空（`registry_head_test.go:177,215,335,357` 断言）、并行回源写多源名逗号拼接（`parallel.go:261`）——**当前不含 Node/Endpoint 维度**。
  - 缓冲路径（Manifest/HEAD）在重试后能反映最终源：`registry_multi_origin_test.go:693-694`（第二源）、`:724`（优先源）、`:754`（超时后快速源）断言，**真实执行 PASS**。
  - 流式路径换源后停留最初源（见 C-F02）。
- 结论：**部分成立（观测性设计项，G1 待冻结）**。既有语义符合任务书冻结描述；缓冲路径兼容性正确；流式路径差距见 C-F02。协议兼容风险：若 G1 新增 Node ID/Endpoint ID 到响应头，须先确认不破坏既有客户端/监控依赖（任务书 §2.5:652 明确列为待冻结约束）。
- 分类：**设计缺口（观测性，G1 待冻结）**，非生产 Bug。

### S-07 — `--` 与斜杠前缀路径规范化（Gateway 协议兼容，补充正向核验）
- 证据：`internal/registryhost` 为独立逻辑 Host 身份层，规范化贯穿 store/gateway/api/config/probe/runner；`v2auth/identity.go:225-286` 拒绝 userinfo、HTTPS→HTTP 降级、跨源 Token 重定向。
- 结论：本取证未发现该维度与 C 线 4 项直接相关的新风险；属 G1 架构审查清单（见 skill reference `multi-endpoint-design-review.md` §7）。记为**未展开（非本任务 C 线范围）**。
- 分类：证据不足（未在本任务范围展开）。

---

## 6. 汇总表

| ID | 结论 | 分类 | 核心证据 | 真实测试 |
|---|---|---|---|---|
| C-F01 | **成立（P2，边界缺陷，生产未触发）** | 设计缺口 + 测试缺口 | `store.go:458-461/523`、`canonical.sql:37`、`api.go:661`、`index.html:793` | store/discover/api 全 ok；无越界断言测试 |
| C-F02 | **部分成立（P2，G1 待冻结观测项）** | 设计缺口 + 测试缺口 | `stream.go:551-557/561/722-727/1430`、`gateway.go:423` | gateway 全 ok；缓冲路径 PASS；无流式头断言 |
| C-F03 | **成立（P2，条件性/有意兼容）** | 设计缺口（有意兼容） | `stream.go:1165-1181/1292-1302`、`registry_test.go:216-229` | `TestRegistryBlobRangeSynthesizesDigest` PASS |
| C-F04 | **成立（P2，设计缺口）** | 设计缺口 + 测试缺口 | `index.html:1517`、`api.go:600-664`、`store.go:23-60`、`credentials.go:26-35` | api/probe/v2auth 全 ok；无授权断言测试 |

补充风险条数：**7 条**（S-01~S-07），其中正向核验（无风险）5 条、观测性设计项 1 条（S-06）、未展开 1 条（S-07）。

---

## 7. 结论与边界声明

- 4 项 C 线安全观察项：C-F01 / C-F03 / C-F04 **成立**，C-F02 **部分成立**（与 G1 待冻结观测性设计项重叠）。全部为 P2，无 P0/P1。
- 原 C 线报告 4 项定性方向**全部复核成立**；本取证的关键增量：①**实际执行了 Go 测试**（原报告因无工具链未执行）；②补齐 `blobDigestFromPath` 逐行审计（C-F03 不确定性消除）；③明确各点的测试缺口与分类。
- 所有项均定性为**设计缺口 / 测试缺口 / 有意兼容行为**，**无一项定性为"已发生的生产代码 Bug"**——符合任务书 §0.5 阶段边界："尚不能据此认定 3.5.27 生产实现存在新增代码缺陷"。
- 严格只读：审计 worktree 全程未写入、未提交；测试在 worktree 外的 `git archive` 导出副本上运行，容器已清理；未读取任何生产数据库。
- 交付路径：`/opt/data/cache/scratch/3.5.27-review/g0/c.md`（本文件）。
