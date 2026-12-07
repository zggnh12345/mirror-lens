# REVIEW-C3-EVIDENCE — Mirror Lens 3.5.28 G2-C3 独立证据与验收复核

- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 代码 SHA：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`
- 文档 HEAD：`aa161350c18b19ed48cae509a6fef57584cd1afa`
- 方式：只读；仓库零修改、无 commit/push/tag；独立重跑与反事实只写 `/tmp`
- 环境：`PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`、`TMPDIR=/tmp`（Go 1.27.3 linux/amd64）
- 复核日期：2026-12-07（CST）
- 范围：C3 提交 `c516778` + `ca97e60` 与文档 `aa16135`；判定 R-06 是否可关闭（本报告只代表「证据/验收」一路）

## 结论

**verdict = PASS**

- P0 = 0
- P1 = 0
- P2 = 0
- 非阻塞观察 O-C3-01～O-C3-06（见 §8，不计 finding，不影响 R-06 判定）

**R-06 建议：可在本证据/验收线判定为可关闭。** 前置条件与 C3-ALLOWLIST §5 一致：仍须另一路「安全/契约」独立复核对 `ca97e60`、三份日志与本报告口径判定 PASS。关闭范围只含「官方 B 类 CDN allowlist / 空表 fail-closed / exact-only / ASCII-only」；C/External 接线不在 R-06 内，R-09 的 IDNA 子项仍为未完成，不得因 R-06 关闭而宣称 R-09 全关。

**上线可用性提示（非缺陷，属 D1=1 的既定语义）：** 生产表为空，所有官方跨 Origin CDN 302 在部署后会返回 `503 auth_policy_missing`，直到所有者按 Registry 逐项批准条目。`docs/evidence/3.5.28/g2/C3-ALLOWLIST.md:47` 已如实写明。

---

## 1. 提交范围

```text
$ git rev-parse --abbrev-ref HEAD
feat/3.5.28-g2
$ git rev-parse HEAD
aa161350c18b19ed48cae509a6fef57584cd1afa
$ git status --porcelain
(空)
```

```text
$ git show --stat --oneline c516778
c516778 feat(3.5.28): add redirect trust allowlist with empty production table
 internal/redirecttrust/redirecttrust.go      | 222 +++++++++++++++++++++++++++
 internal/redirecttrust/redirecttrust_test.go | 210 +++++++++++++++++++++++++
 internal/redirecttrust/table.go              |  22 +++
 3 files changed, 454 insertions(+)

$ git show --stat --oneline ca97e60
ca97e60 feat(3.5.28): enforce CDN allowlist for official cross-origin redirects
 internal/gateway/g2_redirect_test.go     |  19 +--
 internal/gateway/gateway.go              |  43 ++++++-
 internal/gateway/redirect_c2_test.go     |  21 ++--
 internal/gateway/redirect_c3_test.go     | 209 +++++++++++++++++++++++++++++++
 internal/gateway/redirect_classify.go    |  18 ++-
 internal/gateway/redirect_policy_test.go |  40 +++---
 internal/v2auth/redirect_state.go        |   7 +-
 7 files changed, 298 insertions(+), 59 deletions(-)
```

```text
$ git diff --name-status ca97e60 aa16135
A  docs/evidence/3.5.28/g2/C3-ALLOWLIST.md
M  docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md
M  docs/evidence/3.5.28/g2/G2-CURRENT-STATE.md
M  docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md
M  docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md
M  docs/evidence/3.5.28/g2/G2-LEDGER.md
A  docs/evidence/3.5.28/g2/c3-design/ADVICE-C3-ENG.md
A  docs/evidence/3.5.28/g2/c3-design/ADVICE-C3-SEC.md
M  docs/evidence/3.5.28/g2/decisions/REDIRECT-OWNER-DECISION-PACK.md
A  docs/evidence/3.5.28/g2/logs/c3-gate.log
A  docs/evidence/3.5.28/g2/logs/c3-named-tests.log
A  docs/evidence/3.5.28/g2/logs/c3-static-guard.log
```

- 12 个文件全部在 `docs/evidence/3.5.28/g2/` 之下；`git diff ca97e60 aa16135 -- '*.go' go.mod go.sum '*.sql' '*.yaml' '*.yml'` 输出为空。
- 父提交链正确：`c516778^ = 7116a47`、`ca97e60^ = c516778`、`aa16135^ = ca97e60`。
- `git diff 7116a47 ca97e60 -- go.mod go.sum` 为空：无新依赖；无 Schema/配置变更。
- 代码提交只含预期文件（allowlist 包 3 文件、gateway/v2auth 接线、C3 测试与受影响的 C2/R01 夹具更新）。

## 2. 日志 SHA、HEAD 与计数

| 日志 | 实测 SHA-256 | 文档声称 | 首行 HEAD | 结果 |
|---|---|---|---|---|
| `logs/c3-gate.log` | `978c166348b38104a1ae5eaaddd517bba09eac75e43963a3a408685f5232893` | 同 | `HEAD=ca97e608b0ab56bea3bd2ce36568d3366500d7ec` | 6 个 `EXIT: 0`，无 `EXIT: 非 0` |
| `logs/c3-named-tests.log` | `1603abbf8d043a82e23bcb4c4fceadc856b7d1f6324d4ef8b2bf81ff08ab0177` | 同 | `HEAD=ca97e608b0ab56bea3bd2ce36568d3366500d7ec` | `=== RUN` 31、`--- PASS` 31、`--- FAIL` 0、`SKIP` 0、`EXIT: 0` 31、`PASS_COUNT=31` |
| `logs/c3-static-guard.log` | `967650cf78ba8fbf7a6c8f7189a60a10e4018c81273ba382b19a745ccd6bebbc` | 同 | `HEAD=ca97e608b0ab56bea3bd2ce36568d3366500d7ec` | 3 项 `NO_MATCH=OK`/`PRODUCTION_ENTRIES=0` |

`c3-gate.log` 的 6 项为：`gofmt -l .`、`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./... -count=1`（40 个包全 `ok`，gateway 118.305s）、`go test ./internal/redirecttrust -race -count=1`（1.010s）。三份日志首行均锚定 `ca97e60`，且其后代码树未再变化（`aa16135` 仅 docs）。

## 3. 独立重跑 31 项具名测试

按 `/opt/data/cache/scratch/run-c3-named-tests.sh` 的同一 `go test` 行逐项重跑，输出写 `/tmp/c3-review-named-tests.log`（未覆盖仓库日志）：

```text
passcount=31  runs=31  fails=0  skips=0  unique-tests=31  EXIT: 0=31  EXIT: 非0=0
```

- 14 项 `./internal/redirecttrust` + 17 项 `./internal/gateway`，与日志/脚本清单逐名一致。
- 无 `t.Skip`、无环境门控、无 `t.Parallel` 掩盖；所有断言体在测试内直接执行。
- 追加回归（仓库外）：`go test ./internal/gateway -run '^(TestGW02|TestClassifyRedirectTarget|TestOfficial|TestCandidate|TestRedirect|TestR01|TestR02|TestD3|TestApplyRedirectPolicy|TestOpenUpstream)' -count=1 -v` → 39 PASS / 0 FAIL；`go test ./internal/redirecttrust -race -count=1` → `ok 1.012s`。

## 4. 独立反事实（overlay）

用 `go test -overlay` 把 `internal/gateway/redirect_classify.go` 的非 O 分支改回旧行为（直接返回 `CDN + legacy_cdn`，不查表），overlay 与日志只写 `/tmp/c3-overlay/`，仓库未修改：

```json
{"Replace":{"/opt/data/cache/scratch/3.5.27-impl/internal/gateway/redirect_classify.go":"/tmp/c3-overlay/redirect_classify.go"}}
```

```text
$ go test ./internal/gateway -overlay /tmp/c3-overlay/overlay.json \
    -run '^(TestOfficialCrossOriginRedirectRequiresAllowlist|TestRedirectTrustEmptyTableFailsClosed|TestOfficialCrossOriginAllowlistMissDenied)$' -count=1 -v
RC=1
--- FAIL: TestOfficialCrossOriginRedirectRequiresAllowlist
    redirect_c3_test.go:50: 空表必须失败关闭且可区分，得到 <nil>
--- FAIL: TestRedirectTrustEmptyTableFailsClosed
    redirect_c3_test.go:92: 生产空表必须拒绝，得到 <nil>
--- FAIL: TestOfficialCrossOriginAllowlistMissDenied
    redirect_c3_test.go:100: 子域/伪装 Host 不得命中，得到 <nil>
FAIL github.com/zggnh12345/mirror-lens/internal/gateway
```

3/3 目标测试 FAIL，超过「至少两项」要求；反事实证明这 3 项确实依赖查表与空表拒绝，不是空转。反事实后 `git status --porcelain` 仍为空。

## 5. 测试真实性逐项

- **TestOpenUpstreamCDN302（`internal/gateway/redirect_policy_test.go:258-330`）**：真实 `http.Client` + `CheckRedirect` 注入 `applyRedirectPolicyWithTrust(..., trust)`，`trust` 由 `testOfficialTrust(t, "registry.example", "cdn.example")` 构造；`DialContext` 把 `registry.example`/`cdn.example` 映射到两个 `httptest.NewTLSServer`，经 `g.openUpstreamAs` 端到端执行 302。断言首跳收到 `Authorization`、CDN 收不到 `Authorization`/`Cookie`、签名 query `sig=abc` 原样保留、最终 200。**非直接调分类函数，真实性成立。**
- **TestRedirectCDN302FixtureFailsClosed（`redirect_policy_test.go:208-255`）**：真实 `http.Client` 的 `CheckRedirect` 走 `applyRedirectPolicy`（生产默认空表）；目标为 `https://127.0.0.1:<随机端口>`，断言 `errors.Is(err, v2auth.ErrPolicyMissing)`、首跳带 auth、CDN 从未被访问（auth/cookie/query 均空）。旧行为（legacy 放行）下该测试会因 `err==nil` 且 CDN 被访问而失败，具备判别力；但需注意它命中的是 IP/非 443 拒绝，而非专门验证「空表」原因（空表拒绝由 `TestRedirectTrustEmptyTableFailsClosed` 单独覆盖）。
- **TestProductionTableEntriesValid（`internal/redirecttrust/redirecttrust_test.go:177-191`）**：对 `Default().Entries()` 做循环校验；当前生产表 0 条，循环零次，**空表下为空转（vacuous）**，不具独立判别力。但「生产表 0 条」由 `TestEmptyTableFailsClosed`（`redirecttrust_test.go:110-112`）与 `TestRedirectTrustEmptyTableFailsClosed`（`redirect_c3_test.go:86-88`）显式断言，静态守卫也断言 `PRODUCTION_ENTRIES=0`，故不构成证据缺口（见 O-C3-02）。
- **TestKeyIsolation（`redirecttrust_test.go:132-140`）**：同一表中放入 `(candidate,7,docker.io,cdn)`、`(official,0,ghcr.io,cdn)`、`(official,0,docker.io,external)` 三条，查询 `(official,0,docker.io,cdn)` 得 `DenyNoMatch`。覆盖了 scope（candidate 不行）、logical_host（ghcr 不行）、kind（external 不行）；`source_id` 只通过 candidate 条目与 scope 联合覆盖——official 条目的 source_id 按构造只能为 0（`redirecttrust.go:126-128` 强制），不存在「official 非 0」可比对，故对 C3 范围足够（见 O-C3-03）。

## 6. 静态守卫（独立重跑）

```text
# internal/redirecttrust 非测试代码
grep -rn -E 'cdn\.example|evil\.example|localhost' internal/redirecttrust | grep -v _test.go   → NO_MATCH
grep -rn -E 'idna|golang\.org/x/net|\*\.' internal/redirecttrust/*.go | grep -v _test.go      → NO_MATCH
imports: "fmt" "net/netip" "sort" "strings" + internal/endpoint + internal/registryhost
internal/redirecttrust/table.go:9  var productionEntries = []Entry{}   → 0 条
```

- 无 `golang.org/x/net`、无 `idna`/`ToASCII`/`punycode`、无通配符/后缀匹配。
- 非测试代码不出现 `cdn.example`/`evil.example`/`localhost`；测试夹具 Host 共 32 处，全部仅在 `*_test.go`。
- 条目构造拒绝 `* \ / @ ? # : [ ]`、端口、IP 字面量（含 IPv4/IPv6/IPv4-mapped）、非 ASCII（`redirecttrust.go:145-160`）；目标匹配拒绝非 HTTPS、非 443、IP 字面量（`:196-207`）。
- ASCII-only 由 `endpoint.CanonicalHost`/`canonicalDomain` 保证：小写、去一个尾点、仅 `a-z0-9-` 标签（`internal/endpoint/endpoint.go:219-244`）；userinfo 由 `endpoint.FromURL` 拒绝（`:140-142`）。

## 7. 口径与文档一致性

- **R-06 状态**：`C3-ALLOWLIST.md:7`、`G2-CURRENT-STATE.md:6,83,135-136`、`G2-ACCEPTANCE.md:9-10,96,106`、`G2-FINDINGS-MATRIX.md:65` 均为 `FIXED_PENDING_REVIEW`，矩阵末列为「未复核」。全仓 grep 未发现 `R-06` 当前态写成 `CLOSED`；`c3-design/ADVICE-C3-SEC.md:580` 的 `R-06: CLOSED` 位于「关闭后状态建议」，不是状态声明。
- **81 项与分布**：脚本按行解析 `G2-FINDINGS-MATRIX.md`：P0 声明 7/数据行 7、P1 声明 49/数据行 49、P2 声明 25/数据行 25，合计 81；末列状态实测 `OPEN_G2=27`、`FIXED_PENDING_REVIEW=33`、`PARTIAL_PENDING_REVIEW=5`、`COVERED_BY_P0_POTENTIAL=9`、`CLOSED=7`，与 `G2-CURRENT-STATE.md:41-47` 的 27/33/5/9/7（合计 81）完全一致。
- **G2-GATE-FLAKE-02**：`C3-ALLOWLIST.md:68` 与 `G2-CURRENT-STATE.md:144` 均如实登记「全量并行 1.019s 超 1s 阈值失败一次、单独 3/3 通过（0.66–1.06s）、未改阈值、非 C3 引入」。独立单跑 3 次复现为 `PASS 0.66s / 0.66s / 0.65s`，与「单独通过」一致；归档中无该次失败的原始日志，见 O-C3-05。该测试阈值在 `internal/gateway/replica_test.go:342`，夹具等待 300ms+300ms，负载敏感解释与代码一致。

## 8. 非阻塞观察（不计 P0/P1/P2）

- **O-C3-01（文档陈旧，建议同步）**：`G2-ACCEPTANCE.md:5` 仍写「当前代码/测试 HEAD：`e2789f6`」，而当前代码 HEAD 是 `ca97e60`；同文件 §1 已实施提交表（`:40-48`）止于 `e2789f6`，未登记 `c516778`/`ca97e60`。文件 `:9-10,96,106` 已写 C3/R-06 新状态，属页首与台账漏更新。处理方式参照 C2 复核的 O-R3-01，不阻断。
- **O-C3-02（测试卫生）**：`redirecttrust_test.go:177-191` 的 `TestProductionTableEntriesValid` 在空表下空转；若要求该测试独立成立，可补 `len(Default().Entries()) != 0 → Fatal`。当前 0 条属性已由另外两处断言与静态守卫覆盖。
- **O-C3-03（覆盖粒度）**：`TestKeyIsolation` 的 `source_id` 轴只与 candidate scope 联合覆盖；official 的 source_id 恒为 0，不存在独立可测值，C3 范围内可接受。
- **O-C3-04（审计日志字段硬编码）**：`internal/gateway/gateway.go:794` 放行日志写死 `basis=cdn_allowlist`，未用 `target.Basis`；当前生产只产生该 basis，故无实际错报，但未来新增 basis 时会漂移。
- **O-C3-05（flake 证据）**：G2-GATE-FLAKE-02 只有文字登记，未归档那次失败的原始输出，无法从证据树独立复核「1.019s 失败」；建议补存原始失败日志或标 `UNRECOVERABLE`。不影响本次 31/31 与门禁结论。
- **O-C3-06（G0 文档未加 C3 后指针）**：`docs/evidence/3.5.28/redirect-trust-allowlist.md` 仍是 G0 时点文本（C-01/C-04 仍写「allowlist 不存在」「不 fail closed」），与 C3 已实现状态相反；`ADVICE-C3-SEC.md:458-465`（第 3 条在 `:464`）曾要求更新该文件。建议按历史快照保留正文并加「C3 后状态更新」指针，指向 `C3-ALLOWLIST.md`。

## 9. 复核结论

- 提交边界、日志 SHA/HEAD、6 项门禁、31/31 具名测试、静态守卫、81 项与 27/33/5/9/7 计数均与文档一致。
- 31 项测试独立重跑 31/31 PASS、0 SKIP、0 FAIL；反事实 3/3 目标测试 FAIL，证明查表/空表断言真实执行。
- 空表 fail closed、exact-only、ASCII-only、443-only、IP/userinfo/non-ASCII 拒绝、O/A/GW-02 不变、拒绝与放行日志不含 URL/query/凭据，均成立。
- **判定：PASS；R-06 在本证据/验收线可关闭，仍待另一路安全/契约复核。**
