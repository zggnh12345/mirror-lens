# Mirror Lens 3.5.28 G2-C3（R-06）安全与契约独立复核

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`（只读；复核前后 `git status --porcelain` 均为 0 行）
- 分支：`feat/3.5.28-g2`
- 代码 HEAD：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`
- 文档 HEAD：`aa161350c18b19ed48cae509a6fef57584cd1afa`
- 基线：`7116a4799bb1392989bd9da5fe45f527f64a4fea`（C2 关闭 R-03 后）
- 复核日期：2026-12-07（CST）
- 方法：读码 + `git diff` 逐文件核对 + 本地独立执行（build/vet/gofmt/测试/`-race`）+ `go test -overlay` 对抗性探针（不写入仓库）

## 0. 结论

**PASS**。P0 = 0，P1 = 0，P2 = 0。

R-06 在本批范围内（官方 `SourceID=0` 的 B 类 CDN allowlist）实现完整、fail-closed、键隔离正确，无 fail-open 路径，无新增依赖/配置/Schema。**建议允许 R-06 转 `CLOSED`，关闭范围严格限定为“官方 B 类空表 allowlist + 拒绝路径”**；C/External 接线、任何非空生产条目仍须另立批次与所有者裁决。

## 1. 变更面与依赖（要求 1）

`git diff --stat 7116a47 ca97e60`：10 个文件，752 insertions / 59 deletions，全部落在预期范围：

| 文件 | 性质 |
|---|---|
| `internal/redirecttrust/redirecttrust.go` | 新增 allowlist 模块 |
| `internal/redirecttrust/table.go` | 新增空生产表 |
| `internal/redirecttrust/redirecttrust_test.go` | 新增单测 |
| `internal/gateway/redirect_classify.go` | 官方非 O 分支接线 |
| `internal/gateway/gateway.go` | `Options.RedirectTrust` + `CheckRedirect` + 拒绝日志 |
| `internal/gateway/redirect_c3_test.go` | 新增 Gateway 测试 |
| `internal/gateway/{g2_redirect,redirect_c2,redirect_policy}_test.go` | 旧 legacy CDN 断言改为 allowlist/fail-closed 断言 |
| `internal/v2auth/redirect_state.go` | 仅新增 `RedirectBasisCDNAllowlist` 常量 |

- `git diff 7116a47 aa16135 -- go.mod go.sum` 输出为空；`git diff 7116a47 ca97e60 -- go.mod go.sum vendor` 亦为空。
- `internal/redirecttrust` 仅 import 标准库 + `internal/endpoint`、`internal/registryhost`，无 `golang.org/x/net/idna` 等新依赖。
- 无新增配置键：`RedirectTrust` 只是 `Options` 结构体字段（`internal/gateway/gateway.go:196-199`），`internal/config`、`internal/api` 中无任何 `redirecttrust`/`redirect_trust` 解析。
- 无 Schema/迁移改动、无管理接口、无运行时开关。

## 2. 空生产表与条目构造（要求 2）

- `internal/redirecttrust/table.go:9` `var productionEntries = []Entry{}`；`:11` 启动时 `mustNew`；`:14` `Default()` 永不为 nil。独立运行确认 `Default().Len() == 0`（`TestEmptyTableFailsClosed`、`TestRedirectTrustEmptyTableFailsClosed` 均通过）。
- `New()` 对每条目整表校验、任一非法即返回错误，不静默跳过（`redirecttrust.go:89-121`）：
  - scope/source_id 互校：official 必须 `SourceID==0`，candidate 必须 `>0`，未知 scope 拒绝（`:124-135`）；
  - kind 仅 `cdn`/`external`（`:136-140`）；
  - `logical_host` 必须经 `registryhost.Normalize` 且非空（`:141-144`）；
  - `host_pattern` 空、含 `* \ / @ ? # : [ ] 空白` 一律拒绝（`:145-151`）——覆盖通配符、后缀写法、端口、path、query、userinfo；
  - `endpoint.CanonicalHost` 二次规范化失败拒绝（`:152-155`）；
  - `netip.ParseAddr` 命中即 IP 拒绝（`:156-158`，含 IPv4/IPv6/mapped）；
  - `Evidence` 去空白后为空拒绝（`:159-161`）；
  - 四元组+pattern 去重，重复报错（`:97-101`）。
- 测试覆盖：`TestNewRejectsWildcardAndSuffixEntries`、`TestNewRejectsIPAndNonASCIIEntries`、`TestNewRejectsDuplicateAndEmptyEvidence`、`TestNewRejectsBadScopeAndKind`、`TestProductionTableEntriesValid`（生产表禁止 `.example`/`.test`/`localhost`）。

## 3. 匹配语义（要求 3）

`Table.MatchOfficialCDN`（`redirecttrust.go:185-222`）顺序与判定：

| 检查 | 行号 | 结果 |
|---|---|---|
| `logical_host` 必须是已规范化的 Registry 身份 Host（`lh != logicalHost` 即拒） | 187-191 | `invalid_host` |
| 零值/空 Host | 196-198 | `invalid_host` |
| 非 HTTPS | 199-201 | `bad_scheme` |
| 有效端口 ≠ 443（含 `:8443`/`:80`/`:444`；`:443` 与缺省均归一为 443） | 202-204 | `bad_port` |
| IP 字面量（含 FakeIP 段与 v4-mapped） | 205-207 | `ip_literal` |
| nil / 空表 | 208-210 | `empty_table` |
| 四元组键不存在 | 211-214 | `no_match` |
| 精确字符串比较，无后缀/通配符 | 216-220 | 命中才返回 `Match` |

- 键固定为 `(official, 0, logical_host, cdn)`（`:186`），`Key` 含四个字段，`byKey` 只做整键查找（`:102-103`、`:211`），**不存在跨 scope/source_id/logical_host/kind 回退**。
- 无 IDNA：`endpoint.canonicalDomain` 仅接受 `[a-z0-9-]` 标签、拒绝空标签/超长/首尾连字符，非 ASCII 与 Unicode 点直接失败（`internal/endpoint/endpoint.go:219-250`）；`xn--` 仅作为普通 ASCII 名精确匹配，不做 punycode 转换。
- userinfo 在更上游 `endpoint.FromURL` 即拒绝（`endpoint.go:140-142`），不会进入匹配。
- 空表时先判非法目标再报 `empty_table`，非法目标在任何表状态下都被拒（`:196-210`），不会因空表把 `bad_port` 混成 `no_match`。
- 独立对抗性探针（`go test -overlay`，不落盘到仓库）确认：`cdn.example./CDN.Example` 归一后精确命中；`cdn..example`、`cdn.example%2e`、`:443`、`*.x` 在构造期即拒绝；空表下任意 https 目标均拒绝。

## 4. 接线边界（要求 4）

- 生产 `CheckRedirect` 走 `applyRedirectPolicyWithTrust(..., trust)`（`gateway.go:308-315`）；`trust` 缺省为 `redirecttrust.Default()`（`:272-275`），兼容入口 `applyRedirectPolicy` 仅测试使用（`:704-707`）。
- **官方 O 不查表**：`classifyOfficialRedirect` 先比较 `to.Origin() != rid.OfficialOrigin()`（`redirect_classify.go:49`），同 Origin 直接按初始官方快照返回 O，不触发 `MatchOfficialCDN`；`TestOfficialSameOriginDoesNotConsultAllowlist` 断言即使传入空表也放行。
- **官方非 O 只查表，无 legacy 兜底**：非 O 分支只调用 `trust.MatchOfficialCDN` 并返回 `CDN + cdn_allowlist`（`redirect_classify.go:49-59`）；原 `RedirectBasisLegacyCDN` 返回路径已删除，生产代码中不再存在 `legacy_cdn` 产生点（全仓 grep：仅 `redirect_state.go:86` 常量与测试引用）。
- **允许后行为**：清 `Authorization`/`Cookie`，保留签名 query，写 `no-reauth + cleared + basis=cdn_allowlist`（`gateway.go:782-796`、`bindRedirectTarget` `redirect_classify.go:134-141`）；方法限制由 `v2auth.RedirectPolicy(RedirectCDN,...)` 继续执行（非 GET/HEAD 拒绝，`TestOfficialCrossOriginAllowlistedNonGETDenied`）。
- **候选跨 Origin 仍 GW-02**：候选分支在分类之前 `if !sameOrigin { ... return }`（`gateway.go:802-829`），不调用 `classifyCandidateRedirect`/`ResolveTarget`；`TestCandidateCrossOriginStillDeniedWithTable` 断言 `calls == 0`（`calls` 同时由 `Resolve`/`ResolveTarget` 递增，`g2_redirect_test.go:28-53`）。
- **A/disabled/retired/Unknown 不变**：C3 diff 未触碰 `classifyCandidateRedirect`（`redirect_classify.go:73-120`）与候选同 Origin 分支；相关 C2 测试原样通过。
- **B→B 每跳查表**：每跳都重新按 `rid.LogicalHost()` 查同一 `logical_host`；`TestOfficialCDNMultiHopRequiresEveryHost` 证明第二跳未批准即拒绝，`TestOfficialAllowlistedCDNChainContinuesWithoutPolicy` 证明两跳均批准时继续无认证。
- **C/External 未接线**：`MatchOfficialCDN` 只接受 `KindCDN`；`RedirectTargetExternal` 无生产产生点。

## 5. 失败关闭、错误链与日志（要求 5）

- 错误链：`fmt.Errorf("%w: %w: %w", v2auth.ErrPolicyMissing, ErrRedirectTargetUntrusted, terr)`（`redirect_classify.go:52`），同时保留 `*DenyError` 供审计；`errors.Is` 三层均可判别（`TestOfficialCrossOriginRedirectRequiresAllowlist`）。
- `statusFor` 对 `ErrPolicyMissing` 返回 `503`（`gateway.go:2405-2411`），并设 `X-ML-Error: auth_policy_missing`（`:2399-2403`）。拒绝发生在发送请求之前，目标侧不会收到任何请求（`TestRedirectCDN302FixtureFailsClosed` 用真实 `http.Client` 验证 CDN 未被访问）。
- 拒绝日志字段仅：`request_id`、`source_registry`（`rid.LogicalHost()`）、`source_id`、`current_origin`、`candidate_origin`、`deny_reason`、`host`、`matched_rule`（`gateway.go:749-758`）。Origin 由 `endpoint.Origin()` 生成，只含 scheme/host/port。
- 无 URL/path/query、无 `Authorization`/`Cookie`/Token、无原始 `err.Error()`；`DenyError.Error()` 只含 reason/host/logical_host/kind（`redirecttrust.go:76-79`）。代码中其它回源失败日志使用 `logging.SafeErr`（`stream.go:1153`），URL 会被 `ScrubURLs`。
- 日志值均来自已校验的 ASCII canonical Host/常量枚举，无换行或控制字符注入面。
- 已额外核查：503 响应体经 `http.Error(..., "%v", err)` 可能回显 `url.Error` 中的重定向 URL（含签名 query）。该 URL 与放行时返回给同一客户端的 `Location` 完全相同，**不构成新增信息泄露**；日志侧无此问题。

## 6. `RedirectBasisCDNAllowlist` 是否削弱 `Validate()`（要求 6）

**未削弱。** 判定依据：

- `git diff` 对 `internal/v2auth/redirect_state.go` 只新增常量 `RedirectBasisCDNAllowlist`（`:87`），`Validate()` 一行未改。
- CDN/External 分支仍要求 `basis != RedirectBasisNone`（`redirect_state.go:191-200`），并继续强制 `no-reauth && cleared`、禁止携带 policy/snapshot；official/candidate 分支仍禁止任何 basis（`:181-190`）。空 basis 仍被拒绝（C2 测试 `TestRedirectHopStateRejectsInvalidNoReauthCombinations` 未修改且通过）。
- 授权判定发生在 `classifyOfficialRedirect` 的查表，basis 是**输出标签**而非输入；不存在“设置某个 basis 跳过查表”的路径。
- 对抗性探针确认：`basis=""` 拒绝；`legacy_cdn`、`cdn_allowlist`、任意字符串均通过 `Validate()`。这是 C2 既有行为（`Validate` 从不校验 basis 枚举），C3 未引入回归；且生产唯一写入点 `bindRedirectTarget` 只写 `classifyOfficialRedirect` 返回的 basis，无可利用绕过。见 §9 观察 O2。

## 7. 文档口径（要求 7）

- `R-06=FIXED_PENDING_REVIEW` 一致，无提前 CLOSED：`C3-ALLOWLIST.md:7`、`G2-CURRENT-STATE.md:83`、`G2-ACCEPTANCE.md:9-10`、`G2-FINDINGS-MATRIX.md:65`、`G2-EXECUTION-QUEUE.md:46`、`REDIRECT-OWNER-DECISION-PACK.md:184`；全仓未见 R-06 已转 `CLOSED` 的表述（只有“复核通过后才转 `CLOSED`”的条件句）。
- 关闭范围仅官方 B：`C3-ALLOWLIST.md:12-17`、`:72-74` 明示 C/External 不在 R-06 关闭范围、需另立批次。
- 未夸大：文档明确“空表上线后所有官方跨 Origin CDN 302 都会 503”（`:47`），并明确“本批代码不含任何真实 CDN Host”（`:51`）；证据日志 SHA-256 与文件实算一致：
  - `c3-gate.log` = `978c166348b38104a1ae5eaaddd517bba09eac75ce43963a3a408685f5232893`
  - `c3-named-tests.log` = `1603abbf8d043a82e23bcb4c4fceadc856b7d1f6324d4ef8b2bf81ff08ab0177`（31 段 / 31 PASS / 31 EXIT 0）
  - `c3-static-guard.log` = `967650cf78ba8fbf7a6c8f7189a60a10e4018c81273ba382b19a745ccd6bebbc`
  - `ADVICE-C3-SEC.md` = `249fddb84a4cdbe7923deef1ed43630b16cc9d73b1d216b2ec04429901d694b8`（文档引用 `249fddb8…d694b8` 一致）
  - `ADVICE-C3-ENG.md` = `c250e29d14c240566aa011ed1792316f2884caf1886df5446a4b785b2e682b7c`（引用 `c250e29d…82b7c` 一致）
- 提交引用一致：`c516778`（包+空表）、`ca97e60`（接线+测试）均存在且为 `aa16135` 的祖先。

## 8. 独立执行结果

| 命令 | 结果 |
|---|---|
| `go test ./internal/redirecttrust/... ./internal/gateway/... ./internal/v2auth/...` | 全部 `ok`（gateway 113.0s） |
| `gofmt -l internal/redirecttrust internal/gateway internal/v2auth` | 无输出 |
| `git diff --check 7116a47 ca97e60` | 无输出 |
| `go vet ./internal/redirecttrust ./internal/gateway ./internal/v2auth` | 无输出 |
| `go test ./internal/redirecttrust -race -count=1` | `ok`（门禁日志同项亦为 EXIT 0） |
| `git status --porcelain`（复核后） | 0 行（未修改仓库） |

## 9. 非阻断观察（不计入 P0/P1/P2，不构成 R-06 关闭阻碍）

- **O1 指标缺口**：官方 allowlist 拒绝路径直接 return（`gateway.go:745-763`），未递增任何计数器；现有 `auth_policy_missing_total` 的 HELP 是“策略解析器拒绝生成快照的次数”，语义不覆盖本路径，故不算错记。建议后续补 `auth_redirect_untrusted_total`（ADVICE-C3-SEC §5.3 的建议项），当前 warn 日志可满足审计。
- **O2 `Validate()` 不校验 basis 枚举**：`redirect_state.go:198-200` 仅判空，任意字符串均可通过（C2 既有，非 C3 回归）。建议后续改为显式白名单（CDN 仅 `legacy_cdn`/`cdn_allowlist`，External 仅未来常量），并让 class 与 basis 一一对应。
- **O3 纯数字/十六进制 HostPattern**：`endpoint.CanonicalHost` 会把 `2130706433`、`0x7f000001` 当作合法单标签 ASCII 域名，故条目校验不拒（实测 `New()` 接受并可在同名目标上命中）。它们不是 `netip` 字面量；生产表为空且条目须逐项取证批准，且解析后的私网/FakeIP 仍由 SafeHTTP 拨号层拒绝（`internal/safehttp/p2_2_red_test.go:16,72-113`）。建议后续在条目校验中拒绝“全数字单标签”。
- **O4 文档陈旧**：`G2-LEDGER.md:16`（R-01 历史行）仍写“当前官方跨 Origin 仍默认放行，空表 fail-closed 尚未落地”，与 C3 后事实不符；属历史行未刷新，建议下次文档提交顺手修正，不影响 R-06 状态口径。

## 10. 关闭建议与残余风险

- **建议：R-06 可转 `CLOSED`**，前提是另一路证据/验收复核同样 PASS；关闭范围仅“官方 B 类空表 allowlist、exact-only、ASCII-only、443-only、fail-closed 与拒绝路径”。
- 残余风险（设计内、已由 D1=1 接受）：生产表 0 条意味着所有官方跨 Origin CDN 302 立即 `503`，直到按 Registry 逐项批准条目；这是可用性风险而非安全缺陷。
- 不在本批范围、不得据本报告关闭：C/External 接线、候选 allowlist、任何非空生产条目、IDNA/Unicode、运行时配置或 DB 表。
