# U3 批 1 独立复核报告（B1-REVIEW）

- 复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.28-g2`，HEAD `c8c5fa773df1ea79aa41226f1855c92bfbe7c171`（提交说明：`feat(3.5.28): U3 batch 1 docs alignment and R-11/EP-P2-05 evidence`）
- 复核性质：只读；未提交、未推送、未改生产代码。反向变异在仓库外的临时副本中完成。
- 范围：EP-P2-05、R-11、Resolver P2-1/P2-2/P2-3，以及配套台账状态/计数。
- 证据基线：`u3-audit/AUDIT-ENDPOINT-BATCH.md` §5（SHA-256 `a72c635e28b2580bd81def810368c03a108a1f381163de7c2e88100d38ab9f56`）、`AUDIT-REDIRECT-BATCH.md` §5（`5bf16f3231483b3e2d65fc30e9781448d69fc193462c95b2d744aefe315a700e`）、`AUDIT-RESOLVER-BATCH.md` §1–3（`7b276f482c29b5505e1e8e7963f2f731269c182c53c8b1506f353c59dd748df1`）。
- 复核时点：HEAD 与 `git status --short` 初始为空；复核过程中生产树出现**非本复核产生**的并发改动（收尾时 `git status --short`：`M internal/store/endpoints.go`、`M internal/store/host.go`、`?? internal/store/ep_p1_0304_test.go`，疑为 EP-P1-03/04 的其它批次）。本次所有测试与变异基线均为初始干净 HEAD `c8c5fa7`，副本在并发改动前复制；复核人未回写、未回滚这些并发改动。

## 1. 结论

**Verdict：PASS（P0=0 / P1=0 / P2=5，非阻塞）**

五项核心技术核验全部满足：diff 主体限定在委托范围；两条具名测试实跑 PASS；两处反向变异均使对应具名测试 FAIL（R-11 返回 503 `auth_policy_missing`，EP 首选用例 FAIL）；Resolver 三项仅文档/注释变化、零行为变化；81 项台账状态计数与矩阵逐行重算一致（17/37/3/9/15）。下列 P2 为证据口径与台账可追溯性问题，应在转 `CLOSED` 前一并回填，但不构成本批返工。

## 2. 核验 ①：diff 范围

`git show --format= --no-ext-diff HEAD` 共 9 文件（+137/-29）：

| 文件 | 归属 |
|---|---|
| `internal/store/endpoints.go`（注释）、`internal/store/ep_p2_05_test.go`（新增两条具名测试） | EP-P2-05 |
| `internal/gateway/r11_verify_logical_upstream_test.go`（新增） | R-11 |
| `internal/config/config.go`（删注释）、`config.example.yaml`（两处注释）、`internal/gateway/pin.go`（两处注释） | Resolver P2-1/P2-2/P2-3 |
| `G2-FINDINGS-MATRIX.md`、`G2-CURRENT-STATE.md`、`G2-LEDGER.md` | 台账状态/计数 |

范围外夹带 1 处：`G2-FINDINGS-MATRIX.md` 的 `R-09` 行由“未逐项实施/无实现证据”改为“官方 B 类 exact/ASCII 管道已实现，`*.suffix`/IDNA/C-External 受 D1/D2/D3 冻结”。该表述与 `AUDIT-REDIRECT-BATCH.md` §3 一致，状态仍 `OPEN_G2`、计数不变，属良性事实纠正（见 P2-04）。未发现生产逻辑改动（Resolver 三项仅注释/示例文本变化；EP 仅注释；R-11 仅新增测试）。

## 3. 核验 ②：具名测试实跑

环境：`PATH=/opt/data/cache/tools/go/bin:$PATH GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache GOTOOLCHAIN=local TMPDIR=/tmp`，Go `go1.27.3 linux/amd64`。

| 命令 | 结果 |
|---|---|
| `go test ./internal/store -run TestEP_P2_05 -count=1` | `ok ... 0.137s`，RC=0 |
| `go test ./internal/gateway -run TestR11_VerifyCredentialCarriesLogicalUpstreamSnapshot -count=1` | `ok ... 0.030s`，RC=0 |
| `gofmt -l`（5 个改动 Go 文件） | 无输出，RC=0 |
| `go vet ./internal/store ./internal/gateway` | RC=0 |

未执行全量 `-count=20`/`-race`/容器门禁；本报告不把定向 PASS 外推为全仓门禁 PASS。

## 4. 核验 ③：复核人反向变异（临时副本，生产树零注入）

副本：`u3-review/mut-EP`、`u3-review/mut-R11`、`u3-review/mut-EP2`（均为干净 `c8c5fa7` 的副本，附加 `GOFLAGS=-buildvcs=false`）。

1. **EP 单行翻转**：`internal/store/endpoints.go:442` `return out[i].Preferred` → `return !out[i].Preferred`。
   `go test ./internal/store -run TestEP_P2_05 -count=1` → **RC=1**：`--- FAIL: TestEP_P2_05_SelectEndpointReturnsPreferredFirst ... NodeEndpoints 首项必须 preferred，得到 id=1 want 2`。日志 `logs/mut-EP.log`，SHA-256 `9fbd0b6890ba5d6de15fc91c36c976884151b6c68950ad4bae71ff096a25986b`。
   说明：`TestEP_P2_05_NoPreferredFallsBackToSmallestID` 在单行翻转下仍 PASS（两行均 `Preferred=false`，不走被翻转分支），因此审计 §5“两例必须 FAIL”只在完整替换比较器体时成立。
2. **EP 完整比较器替换**（为核对审计措辞）：整个 `sort.SliceStable` 比较器替换为 `return !out[i].Preferred`。
   同一命令 → **RC=1**，两例均 FAIL：`... id=1 want 2` 与 `无 preferred 时首项应为最小 ID，得到 2 want 1`。日志 `logs/mut-EP2-full.log`，SHA-256 `caeb4650a1df2caa2e5fe08266faee5e5d2a1e197a185c82441ca748c76c353d`。
3. **删 LogicalUpstream**：`internal/gateway/registryprivate.go:622` 删除 `LogicalUpstream: &url.URL{Scheme: "https", Host: host},`。
   `go test ./internal/gateway -run TestR11_VerifyCredentialCarriesLogicalUpstreamSnapshot -count=1` → **RC=1**：`--- FAIL: ... verify 应成功，得到 status=503 code="auth_policy_missing"`。日志 `logs/mut-R11.log`，SHA-256 `ea203db9133445bd0b079869f2607138b05c5b89ea581fcc74b6ef80ec260dfc`。

结论：EP 与 R-11 的两条具名测试均具反事实判别力；R-11 测试直接证明删除 `LogicalUpstream` 会使官方身份构造 fail closed，非空转。

## 5. 核验 ④：Resolver P2-1/2/3 文档/代码一致性

- **P2-1**：`internal/config/config.go` `Relay` 仅 `PinGraceHours`/`ResolverTimeout`，无 `Resolver` 字段；`internal/api/relay_pin.go:19-21` 固定 `net.DefaultResolver`。本次删除 `config.go` 中两行承诺 `relay.resolver` 的注释，并把 `config.example.yaml:224` 改为“当前仅使用系统 DNS；没有可配置的钉住解析专用 DNS 字段”。一致，零行为变化。
- **P2-2**：`config.example.yaml:131` 改为“auto = 双栈竞速：两族各发一条，先握手成功者优先”，与 `internal/config/config.go:166-167`、`internal/config/docs.go:51`、`internal/safehttp/safehttp.go:31-36/256-259` 一致；未改 `orderIPs` 或拨号路径。零行为变化。
- **P2-3**：`internal/gateway/pin.go:65-66/103-104` 改为“走 `fallbackClient()`（`safehttp.Default().StrictClient()`，public-only，不继承 Gateway Guard 放宽开关）”，与 `pin.go:83-92`（`safehttp.Default().StrictClient()`）、`clientFor` 实际调用一致；未删 `privClient` 死字段（审计建议为可选、独立 commit），未改回落行为。

三项 diff 均为注释/YAML 文本，无配置键、Schema、拨号或回落逻辑变化。

## 6. 核验 ⑤：台账状态与计数

脚本逐行解析 `G2-FINDINGS-MATRIX.md` 全部 81 行（P0=7 / P1=49 / P2=25），按末列状态计数：

| 状态 | 矩阵实算 | G2-CURRENT-STATE §2 |
|---|---:|---:|
| OPEN_G2 | 17 | 17 |
| FIXED_PENDING_REVIEW | 37 | 37 |
| PARTIAL_PENDING_REVIEW | 3 | 3 |
| COVERED_BY_P0_POTENTIAL | 9 | 9 |
| CLOSED | 15 | 15 |
| 合计 | 81 | 81 |

子系统逐行重算亦完全一致：Endpoint 0/1/8/3/5、Gateway 0/1/2/0/2、Realm 9/0/5/3/1、Redirect/Token 2/1/3/0/6、Resolver/IP 2/0/10/0/0、SNI 0/0/4/1/0、Trust/Pin 0/0/3/0/1、Trust/SNI/出站 4/0/0/0/0、出站 0/0/1/1/0、取消 0/0/1/1/0。`G2-CURRENT-STATE.md` §3 的 EP-P2-05、R-11、P2-1/2/3/4/6 行状态与矩阵一致；`G2-LEDGER.md` 新增第 36 行登记本批。

## 7. 发现（均为 P2，非阻塞）

- **P2-01** 审计 §5 反事实措辞不精确：单行翻转比较器只杀掉首选用例；两例均 FAIL 需完整替换比较器体。建议修订审计原文或注明两种变异口径（证据 `logs/mut-EP.log`、`logs/mut-EP2-full.log`）。
- **P2-02** `G2-FINDINGS-MATRIX.md` 中 EP-P2-05 行“具名测试”仍为“待补防回归测试”、R-11 行为“待补 S-42 具名测试”，与已落盘的两组测试不符；转 `CLOSED` 前须回填实际测试名与变异证据。
- **P2-03** 可追溯性台账不完整：`G2-LEDGER.md` 第 36 行 Commit 列写“文档 + 测试”（未记 `c8c5fa7`）、具名测试列写“U3-B1”（未列测试名）、文件列含未改动的 `internal/gateway/privateauth_test.go`；`G2-CURRENT-STATE.md` 文首仍写“当前代码/测试快照 `7214b5f`”（未标注本批 `c8c5fa7` 待复核），§3 的“变异证据”未给日志路径/哈希。
- **P2-04** 委托 5 项之外夹带 `R-09` 行事实纠正；内容与 `AUDIT-REDIRECT-BATCH.md` §3 一致且状态/计数不变，但应在台账说明或剥离以保持范围严格。
- **P2-05** 治理前提缺留痕：`AUDIT-RESOLVER-BATCH.md` §0.2/§1–3 明确 Resolver 5 项按所有者指令“保持关闭”，文档批需先解除冻结或明确拆出；仓库内未检索到该解除授权的逐字记录。三项改动为零行为风险且已被纳为本批范围，但转 `CLOSED` 前建议补登记授权依据；若无法提供，按流程阻断升级为 P1。

## 8. 可关闭清单

技术证据充分、建议由所有者/主控按治理流程转 `CLOSED` 的 5 项：

1. `EP-P2-05`（G0 误判；比较器自 3.5.27 起即 preferred-first；两条具名测试 + 反事实 FAIL）
2. `R-11`（`VerifyCredential` 已设置 `LogicalUpstream`；S-42 具名测试 + 删除后 503 FAIL）
3. `P2-1`（删除不存在的 `relay.resolver` 注释/示例）
4. `P2-2`（`ip_family` auto 文案改为双栈竞速）
5. `P2-3`（`pin.go` 注释对齐 strict fallback）

关闭前置：回填 P2-02/P2-03 的台账证据字段并归档变异日志；P2-1/2/3 另需满足 P2-05 的授权留痕。保持 `P2-4`/`P2-6` 为 `OPEN_G2`，不变。

## 9. 复核边界

仅覆盖上述 5 项、指定两条定向测试、两项反向变异、Resolver 注释一致性与矩阵计数；未跑全量测试/竞态/容器构建，未验证远端推送状态，未复核其它 finding 的实质实现。报告 SHA-256 见同目录 `B1-REVIEW.sha256`（按文件二进制字节计算）。
