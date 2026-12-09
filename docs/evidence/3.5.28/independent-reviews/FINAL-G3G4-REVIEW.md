# 最终独立终审报告 — UI 增量复核 + 全范围 G3 + 带 G0 对照的正式 G4

- 审查者：未参与实施的独立终审 Reviewer（本轮唯一执行者，未与其他任务并发跑 race）。
- 被测树：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- G0 基线树：`/opt/data/cache/scratch/ml3528-g0-baseline`
- 日志目录：`/opt/data/cache/scratch/ml3528-final-g3g4-20261209/`
- 时间：2026-12-09（CST）
- 边界遵守：只读复核；未 commit/push/tag/release/deploy；未动生产容器/DB/DNS/路由；未读凭据；临时变异与临时 parity 测试均已还原，`git status --porcelain` 终检为空。

## 0. 三态结论

**ACCEPTED**（UI 增量复核通过；全范围 G3 通过；带 G0 对照的正式 G4 = `G4_PASS`）。

同意按 §26.7 将 G3/G4 重绑到最终候选 `c4955334cac0bfce49cd7df3326007815028a7d1`，并进入**发布授权阶段**。本裁定不构成 push/tag/release/deploy 授权。无阻断项。

## 1. 身份与范围核对

| 项 | 实测 | 证据 |
|---|---|---|
| 入场 HEAD | `c4955334cac0bfce49cd7df3326007815028a7d1` | `git rev-parse HEAD` |
| 入场/终检工作树 | 0 项（`git status --porcelain` 空） | 各日志 `DIRTY_ENTRIES: 0`；终检同 |
| 终检 HEAD | `c4955334cac0bfce49cd7df3326007815028a7d1` | 变异/parity 还原后复验 |
| G0 基线 HEAD | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`（干净） | `b*.log` |
| `git diff 3afcb2f..c495533` | 10 文件：3 代码/测试（`internal/api/web/index.html`、`internal/api/web/app.css`、`internal/api/endpoint_ui_edit_batch_test.go`）+ 7 docs（含 ERRATA、G5-UI-FIX-REPORT）+ 2 张重拍 PNG | `git diff --stat` |
| 工具链 | `go1.27.3 linux/amd64`；`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`，`GOTOOLCHAIN=local`，`GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`TMPDIR=/tmp`；非 race `CGO_ENABLED=0`，race `CGO_ENABLED=1` | 各日志头部 `ENV:` 行 |

## 2. UI 增量复核（逐项证据）

### 2.1 canonicalURL 与 NormalizeEndpoint 同口径

- 前端实现：`internal/api/web/index.html:1727-1736`（`canonicalURL(scheme, host)`），调用点 `:1747`。
- 后端口径：`internal/store/endpoints.go:63`（`NormalizeEndpoint`）、默认端口 `:91-101`（https→443/http→80）、域名尾点/小写 `:112`、Origin 组装 `:117`（`net.JoinHostPort` 自动为 IPv6 加括号）。
- 独立运行时对照（从**真实 index.html 抽取 canonicalURL 函数体**用 Node 执行，临时 Go 测试直接调 `NormalizeEndpoint`，日志 `08-parity-check.log`，输入/输出见 `parity-cases.json`）：

| 输入 | JS canonicalURL | Go NormalizeEndpoint.origin | 结论 |
|---|---|---|---|
| `https://quay.io:443` | `https://quay.io:443` | `https://quay.io:443` | MATCH |
| `https://quay.io` | `https://quay.io:443` | `https://quay.io:443` | MATCH（默认端口补齐，核心回归点） |
| `https://QUAY.IO.:443` | `https://quay.io:443` | `https://quay.io:443` | MATCH（小写 + 尾点） |
| `https://Mirror.Example.ORG:443` | `https://mirror.example.org:443` | 同 | MATCH（域名大小写） |
| `http://mirror.example.org:80` | `http://mirror.example.org:80` | 同 | MATCH |
| `http://mirror.example.org:8080` | `http://mirror.example.org:8080` | 同 | MATCH（非默认端口不改写） |
| `https://[::1]:443` | `https://[::1]:443` | 同 | MATCH（IPv6 括号） |
| `https://[2001:0db8:0:0:0:0:0:1]:443` | `https://[2001:db8::1]:443` | 同 | MATCH（IPv6 压缩） |
| `http://[::ffff:203.0.113.10]:80` | `http://[::ffff:cb00:710a]:80` | `http://203.0.113.10:80` | **MISMATCH** |

任务点名的三维度（默认端口、IPv6、尾点）**全部同口径**。唯一差异是 IPv4-mapped IPv6：Go 按 `NormalizeEndpoint` 注释「IPv4-mapped IPv6 视为 IPv4」转为 IPv4，JS 的 `URL.hostname` 给出十六进制映射形态。判定为**非阻断残余边界**（见 §7），因为：该地址形态极罕见；后端在 PUT 时仍按自身口径规范化，不产生非法数据；实施者声明的三维度均成立；该分支相对修复前仍严格收敛（修复前所有默认端口源都 churn）。

### 2.2 no-op 分支无副作用且按钮复位

- 代码：`internal/api/web/index.html:1747-1750`，`target.origin === nextURL` 时仅 `closeSheets()`、`toast('地址未变化')`、`EDIT_ID = null`、`btn.disabled = false`、`return`；不调用 PUT、不调用 `load(true)`、不触碰 Endpoint 集合。
- 静态锁：`internal/api/endpoint_ui_edit_batch_test.go:29-31` 要求 `canonicalURL`、`var nextURL = canonicalURL(...)` 与含 `btn.disabled = false` 的 no-op 语句逐字存在。
- 变更路径保留：`index.html:1749` 之后仍走 GET/PUT `/api/sources/{id}/endpoints`（`:1757`）、`retired_endpoint_ids`（`:1759`），换址语义为「新 ID + 退役旧 ID」，未被 no-op 分支吸收。
- 判别力：变异 A（把 canonicalURL/no-op/按钮复位回退到修复前）使 `TestEndpointUIEditAddressUsesBatchAPI` rc=1，见 §5。

### 2.3 CSS 选择器真实存在、仅移动端生效、桌面无回归

- 样式块：`internal/api/web/app.css:1769-1785`，全部规则位于 `@media (max-width: 860px)` 内（`:1770`）；diff 未改动块外桌面基础规则（桌面 `.iconbtn` `:61`、`.search` `:87`、`.btn` `:98`、`.seg button` `:307`、`.btn.sm` `:361`、`.gchip` `:498`、`.ren` `:525` 均不在本 diff 内），桌面布局不受影响。
- 选择器真实性（在 `internal/api/web/` 实测）：
  - `.mobile-nav`：`index.html` 2 处；
  - `.tabs button`：`settings.html:27` `<nav class="tabs">`；
  - `.filters button`：`index.html` 3 处；
  - `.btn` / `.btn.sm`：`index.html` 12 处 `btn sm`；
  - `.iconbtn`：`index.html` 10 处；
  - `.ren`：`index.html` 2 处；
  - `.seg button`：`settings.html:84,850-854`（含动态生成 `.segbtn` 所在容器）；
  - `.search` / `.gs`：`index.html` 1 / 2 处；
  - `.ovc .ovclr`：`index.html:101`；
  - `.gchip`：`index.html:981-988`（动态生成，5 处）；
  - `.sw` / `.pref`：`index.html` 5 / 2 处（开关与收藏星按钮）。
- `.star` 删除的正确性：`index.html` 无 `.star` 交互元素；仅 `settings.html:162` 有静态 `<span class="star">★</span>` 说明文字（非交互目标）。移除死选择器不影响任何触控命中区。
- 命中区尺寸：`.sw::before` `inset:-11px -3px`（约 46×45），`.pref::before` `inset:-13px -12px`（约 45×45），与原视觉框 24×24 相比均 ≥44；`z-index:3` 位于透明 input 之上但伪元素点击冒泡到 label/button，开关/收藏功能不变。
- 静态锁：`internal/api/endpoint_ui_edit_batch_test.go:57-66` 逐项断言 `.seg button{min-height:44px}`、`.ren{width:44px;...}`、`.search,.gs`、`.ovc .ovclr`、`.gchip`、`inset:-11px -3px`、`inset:-13px -12px`。

### 2.4 截图尺寸 / 内容与报告一致性

| 文件 | 实测像素 | 报告声明 | 结论 |
|---|---|---|---|
| `screenshots/ui-desktop-source-after-readdress.png` | 1440×900（PNG IHDR 直读） | `G5-UI-FIX-REPORT.md:50` 1440×900 | 一致 |
| `screenshots/ui-mobile-390x844-source.png` | 780×1688（PNG IHDR 直读） | `G5-UI-FIX-REPORT.md:52` 390×844 @DPR2 | 一致 |

- 内容（vision 实看）：桌面图为源管理列表，`g5v2-src` 展开且显示 `quay.io:443`，无弹窗遮挡，报告 `:51` 描述成立；移动图为源列表，`g5v2-src` 行及其展开区可见，无横向溢出、无弹窗遮挡，报告 `:53` 描述成立。
- 终版二进制 SHA：实测 `sha256sum /opt/data/cache/scratch/ml3528-g5fix-20261209/bin/mirror-lens-v5` = `f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc`，与报告 `:6` 逐字一致。
- 中文显示为方框系取证容器字体缺失，报告 `:66` 已注明，非产品缺陷。

## 3. 候选树独立门禁（严格顺序执行，无并发）

统一 runner：`run_gate.sh`（每份日志含 CMD/CWD/HEAD/DIRTY_ENTRIES/START/END/GO_VERSION/ENV/RC）。

| # | 命令 | rc | 结果 | 原始日志 |
|---|---|---|---|---|
| 01 | `gofmt -l .` | 0 | 输出为空 | `01-gofmt.log` |
| 02 | `go build ./...` | 0 | 通过 | `02-build.log` |
| 03 | `go vet ./...` | 0 | 通过 | `03-vet.log` |
| 04 | `go test ./... -count=1 -timeout=90m` | 0 | **36 ok / 0 FAIL** | `04-test.log` |
| 05 | `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` | 0 | **36 ok / 0 FAIL**，无 `WARNING: DATA RACE`，无计时门禁失败 | `05-race.log` |
| 06 | 6 项 UI 具名测试 `-run ... -count=1 -v` | 0 | **6/6 PASS** | `06-ui-named.log` |

（`.rc` 文件逐项保存退出码：`01-gofmt.rc` … `06-ui-named.rc`。）

关于性能计时门禁：本轮独占执行，race 首跑即 rc=0（`internal/store` 129.214s、`TestDockerCandidateLatency` 未超阈），无需触发「失败后独占重跑」流程；未删除任何日志。

## 4. G0 基线对照（正式 G4）

| 门禁 | 候选 rc / 包数 | G0 基线 rc / 包数 | 结论 | 基线日志 |
|---|---|---|---|---|
| gofmt | 0 / 空 | 0 / 空 | 同类 | `b01-gofmt.log` |
| build | 0 | 0 | 同类 | `b02-build.log` |
| vet | 0 | 0 | 同类 | `b03-vet.log` |
| test 全仓 | 0 / 36 ok | 0 / 35 ok | 候选新增包 `internal/redirecttrust` 全 PASS；无基线没有的失败 | `b04-test.log` |
| race 全仓 | 0 / 36 ok | 0 / 35 ok | 同上；两边均无 DATA RACE、无 FAIL | `b05-race.log` |

逐包集合比对：候选相对基线多出的可测包仅 `internal/redirecttrust`（test 0.002s / race 1.019s，均 ok）；其余包名与结果集合一致。基线 35/35 ok、候选 36/36 ok，故「候选新增测试全 PASS、无基线没有的确定性失败」成立 ⇒ **G4_PASS**。

## 5. 判别力检查（临时反向修改，已还原）

| 变异 | 目标测试 | 结果 | 还原 |
|---|---|---|---|
| A：`canonicalURL`→`scheme+'://'+host`，并删除 no-op 分支的 `btn.disabled = false`（`index.html:1747-1750` 回退为修复前形态） | `TestEndpointUIEditAddressUsesBatchAPI` | rc=1；报缺少 `"var nextURL = canonicalURL(scheme, host)"` 与 `"toast('地址未变化'); EDIT_ID = null; btn.disabled = false; return;"` | 已还原；`git status` 空 |
| B：`.seg button{min-height:44px}` → `40px`（`app.css:1778`） | `TestMobileTouchTargetsAtLeast44` | rc=1；报缺少 `.seg button{min-height:44px}` | 已还原；`git status` 空 |

日志 `07-mutation.log`；备份 `index.html.backup`、`app.css.backup`（仅存于日志目录，未入仓）。判别力 **VERIFIED**。

## 6. 81 项台账 / P0-P1 / UI 6 项 / G5 C 类核对

- 台账：`docs/evidence/3.5.28/g3/81-FINAL-LEDGER.csv`，81 数据行。复算：63 行 `ACCEPTED`（note=`CLOSED`）+ 15 行 `CLOSED` = **78 CLOSED**；3 行 `DEFERRED_BY_OWNER_SCOPE`（`R-10`、`P2-4`、`P2-6`）；合计 81。与「78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE」一致。
- P0（3 项：`EP-P0-01`、`EP-P0-02`、`G0-REALM-P0-01`）与 P1（27 项：`EP-P1-01..10`、`G0-REALM-P1-01..11`、`P1-1..6`）**全部终态 CLOSED，未关闭数 0**。
- UI 6 个具名测试在最终 SHA 实跑 PASS（日志 `06-ui-named.log`，rc=0）：`TestEndpointUIEditAddressUsesBatchAPI`、`TestMobileTouchTargetsAtLeast44`、`TestF5WebMessage`、`TestEndpointChangedFlag`、`TestEndpointUIContract`、`TestUIFormNoLegacyControls`。
- G5 后端 C 类：`docs/evidence/3.5.28/real-environment/G5-BACKEND-REPORT.md:48`、`:66` 仍为 **BLOCKED_BY_ENVIRONMENT（未通过，不冒充）**，未写成 PASS。
- 事实登记：`docs/evidence/3.5.28/g2/g1-postreview/ERRATA-3afcb2f.md` 已登记 P1/P2 处置，且明确「结果未回前不得写 `G1_POSTREVIEW_ACCEPTED` 或 `RELEASE_READY=true`」；本报告为其所派发的独立结果。

## 7. 未覆盖项 / 残余（均非阻断）

1. **IPv4-mapped IPv6 归一差异**：`canonicalURL` 对 `::ffff:a.b.c.d` 给出十六进制映射形态，Go `NormalizeEndpoint` 转为 IPv4（§2.1 表中唯一 MISMATCH）。建议在后续版本把 JS 侧 IPv4-mapped IPv6 也折叠为 IPv4；本轮不影响任务点名的三维度与全部实跑门禁。
2. **移动端可视框与命中区**：158 个可见交互元素中 39 个收藏星 + 43 个开关的**视觉框** <44px，靠 `::before` 把命中区扩到 ≥44；未在真机触摸、非 Chromium 浏览器、读屏器上实测。
3. **G5 C 类真实 Registry 端到端**：仍 `BLOCKED_BY_ENVIRONMENT`（DNS 落入 198.18.0.0/15 与保留网段守卫叠加），不以 mock 冒充 PASS。
4. **ENV-01**：`TMPDIR=/opt/data` 下 `TestMigrateModePreserved` 的 700/640 权限差异属环境面；本轮统一 `TMPDIR=/tmp`，不把 `/opt/data` 口径写成 PASS。
5. **取证字体**：截图中文显示为方框（容器字体缺失），报告已注明。
6. 本裁定**不授权** push/tag/release/deploy；发布授权阶段仍需按流程另行批准。

## 8. 最终裁定

- UI 增量复核：通过（三维度同口径、no-op 无副作用且按钮复位、CSS 选择器真实且桌面无回归、截图尺寸/内容/二进制 SHA 一致）。
- 全范围 G3：`go fmt/build/vet/test/race` 全 rc=0，36 包 ok，UI 6 项 PASS。
- 正式 G4（带 G0 对照）：`G4_PASS`，无基线没有的确定性失败。
- 结论：**ACCEPTED**；同意按 §26.7 将 G3/G4 重绑到 `c4955334cac0bfce49cd7df3326007815028a7d1` 并进入发布授权阶段；**无阻断项**。
