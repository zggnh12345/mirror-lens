# 独立复核报告：提交 3afcb2f（相对 22c2205）UI 换址与移动端触控修复

## 0. 裁定

**CHANGES_REQUIRED**

本提交的主路径（真实换址 = 新 Endpoint ID + 退役旧 ID）实现正确，独立门禁全部通过；但存在一个可稳定复现的功能回归（未改地址直接保存会把当前 Endpoint 退役并新建同 Origin 的新 ID），且移动端 44px 修复只覆盖了“关键控件”子集，原 G5 失败项未完全闭合。证据目录中两张复验截图还存在尺寸/页面标签与报告不一致的问题。上述问题修复并重新取证前，**不同意**将 3afcb2f 作为 3.5.28 最终代码 SHA 用于 G3/G4 重绑。

- 审查对象：`3afcb2ff3d60923297bfaa4103b4adad0ee48926`
- 修复前基线：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 仓库：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- 审查方式：只读 git diff + 独立重跑 Go 门禁 + 临时 store 契约测试（已删除，未改任何 git 跟踪文件）
- 审查时间：2026-12-09

---

## 1. 变更范围与逐文件判断

`git show --stat 3afcb2f` 为 35 个文件；其中代码/测试 4 个，其余为 G5 UI 报告与 29 张截图。

| 文件 | 判断 | 说明 |
|---|---|---|
| `internal/api/web/index.html` | **有缺陷** | 换址主路径正确；未改地址时的幂等保护失效（见 §3.1） |
| `internal/api/f5_endpoint_test.go` | 基本合理 | 旧文案随 P0-02 收口更新，行为依据成立；冻结文案变更缺少显式裁决记录（见 §4） |
| `internal/api/web/app.css` | **部分闭合** | 关键控件 44px；行内星标/开关/`.seg`/`.ren` 仍 <44px（见 §5） |
| `internal/api/endpoint_ui_edit_batch_test.go` | 测试强度不足 | 仅静态字符串断言；测试名“AtLeast44”与实际覆盖不符 |
| `docs/evidence/.../G5-UI-REPORT.md` | 原始报告，保留合理 | 27 张原始截图 + 2 张修复截图 = 29，数量一致 |
| `docs/evidence/.../G5-UI-FIX-REPORT.md` | **证据有两处不一致** | 两张复验截图的尺寸/页面描述与文件实际不符（见 §6） |

未发现：CSRF 缺失、协议注入、Path/UserInfo 绕过、Secret 泄漏、Schema/迁移改动、后端行为改动。

---

## 2. 独立门禁结果（未采信实施者日志）

环境：

```text
GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go
GOTOOLCHAIN=local
GOPATH=/opt/data/cache/scratch/g0-gopath
GOCACHE=/opt/data/cache/scratch/g0-gocache
TMPDIR=/tmp
```

| 命令 | 结果 | 退出码 |
|---|---|---|
| `gofmt -l .` | 无输出 | `0` |
| `go build ./...` | 通过 | `0` |
| `go vet ./...` | 通过 | `0` |
| `go test ./... -count=1` | 36 个包 ok（`internal/api` 27.615s，`internal/gateway` 111.642s，`cmd/db-migrate` 49.302s） | `0` |
| `CGO_ENABLED=1 go test -race ./internal/api -count=1` | `ok ... 333.171s` | `0` |

补充：审查中临时新增 `internal/store/zz_review_tmp_test.go` 做契约反例，运行后已删除；`git status --short` 为空，工作树未被污染。

---

## 3. 换址契约独立验证

### 3.1 主路径正确

`index.html:1725-1749` 的实际流程：

- `GET /api/sources/{id}/endpoints` 读取集合（`index.html:1726`）；
- 目标 Endpoint 取启用且 `origin == base_url` 的项，回退 preferred/首个启用项（`index.html:1728-1735`）；
- 其余 Endpoint 原样保留，目标项移除后追加 `id:0` 新项（`index.html:1740-1745`）；
- `PUT /api/sources/{id}/endpoints` 提交完整集合（`index.html:1746`）；
- 提示由 `retired_endpoint_ids` 驱动（`index.html:1748-1749`）。

与后端实现一致：

- `internal/api/endpoints.go:47-121` PUT 解析完整集合，调用 `BatchUpdateEndpoints`，返回 `retired_endpoint_ids`；
- `internal/store/endpoint_batch.go:234-260` 先退役未出现在集合中的旧行，再插入 `id=0` 新行；
- `internal/store/endpoint_batch.go:265-267` 通过 `recomputeBaseURLConn` 同步 `base_url`；
- `internal/store/endpoint_batch.go:169-207` 校验显式 enabled/preferred、重复 Origin、IdentityChange 和 preferred 唯一性。

独立临时测试（4 条，均 PASS）：

- `TestReviewUIReaddressMultiPreferredPreserved`：多 Endpoint、目标 preferred，换址后 `retired=1`、`active=2`、`preferred=1`、`base_url=https://new.example:443`；
- `TestReviewUIReaddressNonPreferredKeepsOtherPreferred`：非 preferred 目标换址时，原 preferred 仍唯一保留；
- `TestReviewUIReaddressTargetMissingKeepsPreferredUnique`：目标缺失时保留全部旧项 + 新增项，preferred 不超过 1；
- `TestReviewUIReaddressNoopDefaultPortChurnsIdentity`：见下。

### 3.2 功能回归：未改地址保存会退役并新建同 Origin 的 Endpoint

这是本次复核发现的**确定性功能回归**，位于 `index.html:1736-1739`：

```js
var nextURL = scheme + '://' + host;
if (target && target.origin === nextURL){
  closeSheets(); toast('地址未变化'); EDIT_ID = null; return;
}
```

`base_url` / `Endpoint.origin` 由 `NormalizeEndpoint` 生成，始终带显式端口（`internal/store/endpoints.go:117`，例如 `https://quay.io:443`）。编辑弹层回填时使用 `new URL(sx.base_url)` 的 `hostname + (u.port ? ':' + u.port : '')`（`index.html:1374-1376`）；浏览器 URL 规范会把默认端口 `:443` 归一为空：

```text
node -e "const u=new URL('https://quay.io:443'); console.log(JSON.stringify(u.port))"
# 输出 ""
```

因此未改任何内容直接点“保存”时：

- `target.origin` = `https://quay.io:443`
- `nextURL` = `https://quay.io`
- 守卫条件为 false，走 PUT；
- 后端把旧 Endpoint 退役、再插入一个规范化后 Origin 完全相同的新 Endpoint（`internal/store/endpoint_batch.go:234-260`）。

独立 store 测试 `TestReviewUIReaddressNoopDefaultPortChurnsIdentity` 已复现：`target.origin=https://ep-p1.example:443`，提交 `https://ep-p1.example` 后 `retired_endpoint_ids` 包含旧 ID，返回成功。

影响：

- 点击“保存”但未改地址会显示“地址已更新：旧 Endpoint 已退役…”，身份被无谓更换；
- 旧 Endpoint 的探测健康/历史代次被切换，新 Endpoint 重新初始化 Realm（`endpoint_batch.go:261`）；
- 与修复前 PATCH 的同址幂等语义（`f5_endpoint_test.go:38-52`）相反，属于回归；
- `地址未变化` 分支对默认端口源实际不可达。

修复建议：在比较前把 `nextURL` 规范化为带显式默认端口的 Origin（例如用 `new URL(nextURL)` 取 `protocol//hostname:port`，或直接比较 `target.origin === new URL(nextURL).origin`，并对 IPv6/尾点做同等归一）；同时补一个默认端口 no-op 用例。

### 3.3 CSRF / URL 校验 / HTTP 明文

- **CSRF**：`api()` 对非 GET/HEAD 请求自动附加 `X-CSRF-Token`（`index.html:427-431`），PUT 经 `api()` 发出，未发现 CSRF 缺失。
- **不得带协议**：前端显式拒绝 `scheme://` 形式（`index.html:1721`）。
- **服务端 URL 校验**：`internal/store/endpoints.go:63-118` 拒绝 userinfo、非根 path、query/fragment、非 http/https，端口范围校验；前端漏网的 `/path`、`@user`、`?query` 会被服务端 400 拒绝。
- **HTTP 明文确认**：`index.html:1722` 在选择 http 时强制 `confirm`，且 `index.html:1713-1715` 有警告展示。
- **tls_server_name**：保留项沿用 `e.tls_server_name`（`index.html:1741`）；新 Endpoint 置空，表示使用新 Origin Host。换址后不复用旧 SNI 与“新身份”语义一致；但若只改 scheme（同 Host）而旧 Endpoint 有自定义 SNI，会丢失 SNI，属于可接受的边界，建议在 UI 或文档中说明。

---

## 4. F5 文案变更的收口判断

旧文案（`3.5.26-unattended-delivery.md:313`）绑定的是 PATCH 成功响应 `endpoint_changed`：

> 地址已更新。该源原有的全部 Realm 策略已清除……

P0-02 裁决（`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md:749-756`）已把地址变更从 PATCH 迁到 `PUT /api/sources/{id}/endpoints`；`internal/api/api.go:986-1008` 对非集合内地址返回 `400 endpoint_change_requires_endpoints_api`，PATCH 路径的 `endpointChanged` 永远为 false（`api.go:965,1095`）。因此旧文案在 PATCH 路径上已不可达；UI 若继续保留，会与实际行为不符。

批量路径的实际行为：

- 新 Endpoint 会按 Host 初始化 Realm（`endpoint_batch.go:261,376-470`）；
- 旧 Endpoint 仅退役，历史保留（`endpoint_batch.go:234-242`）；
- 当前新文案“旧 Endpoint 已退役（历史保留，ID 不复用），请按需重新配置 Realm”与实际行为一致，没有夸大“全部清除”。

结论：**行为上合理收口**，不是掩盖回归。但治理上有两点需要补记：

1. 旧文案在 3.5.26 验收台账中仍被列为 F5 冻结文案，本次直接改测试常量，未见单独的所有者裁决/变更记录；
2. 新文案说“请按需重新配置 Realm”，实际会从旧 preferred Endpoint 复制 Realm 策略（`endpoint_batch.go:423-447`），并非全部需要重配。文案用“按需”尚可，但建议在变更记录中说明“继承 preferred、非全部清除”，避免后续审计误读。

此项本身不构成阻断，但与 §3.2 的 no-op 提示叠加时，会出现“地址没变却提示地址已更新”的误导。

---

## 5. 移动端 CSS 复核

新增块位于 `internal/api/web/app.css:1769-1779`，仅在 `@media (max-width:860px)` 生效：

- `.mobile-nav a`、`.tabs button`、`.filters button`：`min-height:44px`、`min-width:46px`；
- `.btn` / `.btn.sm`：`min-height:44px`、`min-width:44px`；
- `.iconbtn`：44×44；
- `.seg button`：`min-height:40px`；
- `.sw::before,.pref::before`：`inset:-10px -3px; z-index:3`；
- `.ren,.star`：24×24（`.star` 在 HTML/CSS 中不存在，是无效选择器）。

选择器真实性核对：

- `index.html:50` 存在 `.mobile-nav`；
- `index.html:21,24,28,239...` 存在 `.iconbtn`；
- `index.html:368,660,882,925,1079` 存在 `.sw`；
- `index.html:881,924` 存在 `.pref`；
- `index.html:917` 存在 `.ren`；
- **`.star` 不存在**（只有 `.pref` 星标）；对应规则为死代码。

原 G5 失败项是“390×844 下 77 个可交互元素 0 个 ≥44×44”（`G5-UI-REPORT.md:118`）。本次只对“关键控件”测量 21 个 0 个 <44（`G5-UI-FIX-REPORT.md:37-38`），但修复报告自己也承认：

- 行内星标命中区约 41×39；
- 开关命中区约 46×43；
- `.ren` 24×24；
- `.seg button` 40px 高。

即：按原 G5 的“可点区域不小于 44px”字面标准，**未完全闭合**；按 WCAG 2.5.8 AA 24px 则达标。是否接受取决于验收口径，但不应把“21 个关键控件 0 个 <44”表述为“77 个全部达标”。

回归/穿透风险：

- 媒体查询 `max-width:860px` 不影响 >860px 桌面布局；
- `::before` 的 `z-index:3` 位于 `.sw` 的透明 input（`z-index:2`）之上，但点击伪元素会冒泡到 label/button，开关仍可切换；横向扩展仅 3px，列表项 gap 通常 ≥8px，未发现明显点击穿透；
- `.pref::before` 垂直扩展 10px，可能覆盖相邻行边缘，但行高较大，风险低；
- `.btn{min-width:44px}` 可能让 860px 以下的密集按钮换行，属预期触控取舍；
- `.star` 规则无效，`.ren` 从 19px 改 24px 会轻微改变移动端行密度，不构成桌面回归。

---

## 6. 证据目录与截图一致性

数量/命名：

- `screenshots/` 实际 29 张 PNG，与任务描述一致；
- 原 G5 报告称 27 张，加修复 2 张 = 29，数量自洽；
- 命名总体遵循 `页面-视口-主题.png`。

发现两处不一致：

1. `G5-UI-FIX-REPORT.md:52` 称 `ui-desktop-source-after-readdress.png` 为“1440×900 换址后源面板”。实际文件尺寸为 **780×380**，内容仍是带灰色遮罩的“编辑地址”弹窗，输入框显示 `public.ecr.aws`，没有保存后的源列表、没有新 Endpoint ID、没有旧 ID 退役记录、没有 toast。该截图不能证明报告 §三.4 的“新 ID 41、旧 40 退役、UI 与 API 一致”。
2. `G5-UI-FIX-REPORT.md:53` 称 `ui-mobile-390x844-source.png` 为“390×844 源列表”。实际内容为 **OVERVIEW 仪表盘统计卡**（两列大数字卡、Docker/GitHub 标签），不是源列表。尺寸 780×1688（DPR2）本身正确。

另外，截图中的中文大量显示为方框（字体缺失），这是取证环境问题，不是代码缺陷；但会削弱截图对中文文案/按钮的可核验性。

结论：修复报告的文字结论（换址成功、无横向溢出、关键控件达标）主要来自实施者的运行时测量，**现有两张复验截图不足以独立佐证**；其中一张的标签和尺寸描述错误，属于证据质量问题，应在最终交付前重拍并更正。

---

## 7. 缺陷与风险清单

### 阻断/需修改

1. **P1（功能回归）未改地址保存会 churn Endpoint 身份**
   - 位置：`internal/api/web/index.html:1736-1739`
   - 证据：默认端口被浏览器归一，`target.origin` 带 `:443`、`nextURL` 不带；store 临时测试复现旧 ID 被退役。
   - 影响：no-op 保存产生新 ID、重置健康/代次、提示“地址已更新”，违背同址幂等。

2. **P1（验收未闭合）移动端 44px 只覆盖关键控件**
   - 位置：`internal/api/web/app.css:1769-1779`
   - 证据：`.ren` 24×24、`.seg button` 40px、`.pref` 命中区约 41×39、`.sw` 约 46×43；`.star` 选择器不存在。
   - 影响：原 G5 “77 个可交互元素 0 个 ≥44”未按字面闭合；若验收口径要求全部交互目标 ≥44，则不可接受。

### 非阻断但应修正

3. **P2 证据与报告不一致**
   - `ui-desktop-source-after-readdress.png` 780×380，非 1440×900；内容是编辑弹窗而非换址后源面板；
   - `ui-mobile-390x844-source.png` 是仪表盘 OVERVIEW，不是源列表。

4. **P3 测试强度不足/命名过度**
   - `TestMobileTouchTargetsAtLeast44` 只检查 CSS 字符串，未覆盖 `.seg` 40px / `.ren` 24px；
   - `TestEndpointUIEditAddressUsesBatchAPI` 依赖精确字符串，且未覆盖默认端口 no-op；
   - 两个测试都无法发现 §3.2 的运行时回归。

5. **P3 F5 冻结文案变更缺少显式裁决记录**
   - 行为上合理，但 3.5.26 台账仍记旧文案；建议在 G2/G3 台账补一条“随 P0-02 收口，旧文案不可达”的所有者/审查记录。

### 安全结论

未发现 CSRF、协议注入、URL 绕过、Secret 泄漏或权限回归。`api()` 对 PUT 自动带 `X-CSRF-Token`；服务端对 userinfo/path/query/fragment 有明确拒绝；HTTP 明文有二次确认。

---

## 8. 未覆盖项

- 未在真实浏览器重跑 390×844 的 77 元素尺寸测量；只做静态 CSS/选择器核对，引用实施者测量值。
- 未重跑桌面 1440×900 全页面视觉对比；CSS 规则限定 `max-width:860px`，未发现桌面选择器被覆盖。
- 未验证 Firefox/Safari 对 `::before` 命中区、`new URL` 默认端口归一的行为差异；Chromium 下已用 Node URL 规范确认。
- 未构造并发 GET/PUT 竞争；store `BeginImmediate` 与单连接限制降低风险，但本次未做并发反例。
- 未验证真实 Realm 继承在多 Host、自定义策略下的 UI 展示；代码路径显示从旧 preferred Endpoint 复制，文案“按需重配”可接受。

---

## 9. 最终意见

- 主修复方向正确：真实换址已走 `GET/PUT /endpoints`，新 ID + 退役旧 ID 与 `BatchUpdateEndpoints` 语义一致；preferred 唯一性、空集合确认、IdentityChange 拒绝均有后端保障；CSRF/URL/HTTP 明文边界未见问题。
- 但 §3.2 是可稳定触发的功能回归，§5 是原验收项未完全闭合，§6 是证据失真。三者合计不支持“直接作为 3.5.28 最终代码 SHA”。
- **建议裁定：CHANGES_REQUIRED。**
- 修复 §3.2（默认端口归一/同址比较）与 §5（明确 44px 口径并补齐或取得书面豁免）后，重跑 `gofmt/build/vet/test` 与 `go test -race ./internal/api`，重拍 §6 两张截图并更正报告，再申请 G3/G4 重绑。

---

## 附：关键证据索引

| 证据 | 位置 |
|---|---|
| 新换址流程 | `internal/api/web/index.html:1725-1749` |
| no-op 守卫缺陷 | `internal/api/web/index.html:1736-1739` |
| CSRF 头 | `internal/api/web/index.html:427-431` |
| 协议拒绝 / HTTP 确认 | `internal/api/web/index.html:1721-1722` |
| 批量 PUT 服务端 | `internal/api/endpoints.go:47-121` |
| 退役/插入/重算 base_url | `internal/store/endpoint_batch.go:234-267` |
| preferred/重复/身份校验 | `internal/store/endpoint_batch.go:169-207` |
| Origin 规范化（显式端口） | `internal/store/endpoints.go:63-118` |
| F5 新文案 | `internal/api/f5_endpoint_test.go:55-73` |
| 移动端触控块 | `internal/api/web/app.css:1769-1779` |
| `.ren` / `.seg` / `.sw` 基础尺寸 | `internal/api/web/app.css:525,308,217` |
| `.star` 不存在 | `index.html` 无 `.star`，仅 `.pref`（`:881,924`） |
| G5 原始 77 元素失败 | `docs/evidence/3.5.28/real-environment/ui/G5-UI-REPORT.md:118` |
| 修复报告自述残余 | `docs/evidence/3.5.28/real-environment/ui/G5-UI-FIX-REPORT.md:37-40` |
| 截图尺寸/内容不一致 | `ui-desktop-source-after-readdress.png` 780×380；`ui-mobile-390x844-source.png` 为 OVERVIEW |
