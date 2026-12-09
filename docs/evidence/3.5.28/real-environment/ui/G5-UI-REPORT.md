# G5 真实环境 UI/浏览器验收报告 — Mirror Lens 3.5.28

- 任务：任务书 §10.5 G5「真实环境 UI/浏览器」实机验收（桌面 + 移动）
- 执行时间：2026-12-09 18:45 – 20:00 (UTC+8)
- 执行方式：真实产品二进制 + 真实 Chromium 浏览器（Browser Use CLI，CDP 视口/UA 模拟）
- 报告目录：`/opt/data/cache/scratch/ml3528-g5-ui-20261209/`

---

## 0. 总判定

| 部分 | 判定 |
|---|---|
| A. 环境搭建 / setup / 登录 | **PASS** |
| B1. 桌面逐页加载（无 JS 错、无横向溢出） | **PASS** |
| B2. 桌面深/浅主题切换与可读性 | **PASS（带对比度缺陷，见 §7）** |
| B3. 桌面真实操作流（新建/换址/退役/策略增删） | **FAIL（换址一项失败，见 §6.1）** |
| B4. Node 删除 / 合并可达性与确认对话 | **PASS** |
| C1. 移动 390×844 逐页检查 | **部分 FAIL（可点区域 <44px，见 §6.2；溢出与降级 PASS）** |
| C2. 移动主题 + 操作子集（登录/列表/新建/删除） | **PASS** |

**总体：条件通过（CONDITIONAL PASS）——1 项功能性失败（UI 换址）、1 项移动端规范失败（触控尺寸），其余全部通过。**

---

## A. 环境

| 项 | 值 |
|---|---|
| 产品二进制 | `/opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens`（日志 `mirror-lens 3.5.28 commit=unknown built=unknown`） |
| 配置 | 由 `smoke-config.yaml` 复制到 `run/config.yaml`，`addr: "127.0.0.1:18741"` |
| 配置改动 | 仅一处：第 252 行 `allow_private: false → true`（精确 `sed -i`，用于放开 RFC1918 探测）；未改生产容器/数据库/DNS/路由 |
| 数据目录 | `run/`（临时 SQLite + 日志），验收后删除 |
| 进程 | PID **83310**（`/opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens -config ./config.yaml`），由本任务启动 |
| 健康检查 | `GET /healthz` → `{"busy":false,"ok":true,...}` |
| 首次 setup | `POST /api/setup` → 200（18:47:18），日志 `初始账号已设置: user=g***(4)`；启动期日志 `当前仍是默认密码 admin：登录后必须先设置新的账号和密码，其它接口一律拒绝` |
| 登录 | 临时账号 `g5ui`（临时口令仅存于 `/tmp/g5ui_pw.txt`，本报告不含明文；结束时删除）→ 登录后进入 `/#` 仪表盘 |

**SSRF 观察（正面证据）**：先尝试以 `127.0.0.1:18741` 作为加速源地址，UI 明确拒绝：

> 这个地址探测不了：目标地址不允许访问: 127.0.0.1 属于回环地址

即生产探测策略不放行 loopback（`probe.Configure` 永不开 `AllowLoopback`），与设计一致；改用测试域名 `g5-ui-a.test` 后正常建源。

---

## B. 桌面浏览器（视口 1440×900，UA Chrome/131 桌面）

### B1. 逐页加载：**PASS**

| 页面 | 视口/滚动宽度 | JS 错误 | 截图 |
|---|---|---|---|
| 仪表盘 `/#` | 1440 / scrollWidth 1425 = clientWidth 1425 | `[]` | `dashboard-1440x900-light.png`、`dashboard-1440x900-dark.png` |
| 加速源管理 `/#sourceManagement` | 1425 = 1425 | `[]` | `sources-1440x900-light.png`、`sources-1440x900-dark.png` |
| Endpoint 列表（源 #16 展开） | 1425 = 1425 | `[]` | `endpoints-1440x900-light.png`、`endpoints-1440x900-dark.png` |
| Realm 策略 `/settings → 策略` | 1425 = 1425 | `[]` | `realm-policy-1440x900-light.png`、`realm-policy-1440x900-dark.png` |

- 错误采集：`Page.addScriptToEvaluateOnNewDocument` 注入 `error / unhandledrejection / console.error` 收集器，每次导航后读取 `window.__errs`。
- 结论：四页均无水平滚动条、无 JS 报错。

### B2. 深色/浅色主题：**PASS（带对比度缺陷）**

- 两主题下四页各截一张，共 8 张（见 §8），无白底黑字溢出、无黑底文字不可见。
- 文字对比度实测（WCAG 相对亮度比，正文/背景取最近不透明祖先）：

| 选择器（样例文字） | 字号 | 浅色 | 深色 | AA(4.5) |
|---|---|---|---|---|
| `h1` / `h2`（Mirror Lens / 运行总览） | 15px / 22px | 14.84 | 15.66 | 双过 |
| `.row .site`（docker.1ms.run） | 13.5px | 15.95 | 14.23 | 双过 |
| `.btn`（去设置） | 12px | 15.95 | 14.23 | 双过 |
| `.side-link`（▦运行总览） | 12.5px | 5.98 | 9.96 | 双过 |
| `.note`（自动发现 · AnyE 状态页） | 11.5px | 4.68 | 7.42 | 双过 |
| `.st`（在线） | 10px | **3.17** | 7.80 | 浅色不过 |
| `p` / `.hint`（这个周期还没有代理流量） | 10.5px | **2.61** | 6.43 | 浅色不过 |
| `.badge`（0） | 10px | **3.72** | **2.60** | 双不过 |

- 判定：**可读性 PASS**（无不可见文字、无溢出）；上述低于 AA 的项列为次级缺陷（§7）。

### B3. 真实操作流：**5/6 PASS，换址 FAIL**

| # | 步骤 | 页面反馈 | 刷新后持久化 | 判定 |
|---|---|---|---|---|
| 1 | 新建 Source：`g5-ui-a.test` / `G5源A` | toast `已加入，正在后台识别支持的协议`；列表出现 #16 | API `/api/sources` 返回 `id:16 base_url:https://g5-ui-a.test:443 origin:manual` | **PASS** |
| 2 | 新建 3 个 Endpoint（`[data-ep-add]` + 地址输入，走 `PUT /api/sources/16/endpoints`） | toast `Endpoint 已添加`；行内出现 #17/#18/#19/#20 | 现存 active：`#16 https://g5-ui-a.test:443`（首选）、`#19 https://ep3.g5-ui.test:5002`、`#20 https://ep1b.g5-ui.test:5000`、`#23 https://g5-ui-c.test:443` | **PASS**（≥3 个） |
| 3 | 换址一个：源 #16 → `编辑地址/协议/归属` → host 改 `g5-ui-a2.test` → 保存 | 弹层保持打开，`#editMsg` 显示 **`endpoint_change_requires_endpoints_api`**，toast 无成功提示 | `base_url` 仍为 `https://g5-ui-a.test:443`（**未变更**） | **FAIL** |
| 4 | 退役一个 Endpoint（#18） | confirm `退役这个 Endpoint？历史保留，ID 不复用。` → toast；行消失 | 刷新后 active 仍为 16/19/20，`retired_endpoint_ids:[17,18]` | **PASS** |
| 5 | 创建 Realm 策略（#16 · docker.io → `https://g5-ui-a.test`） | toast `策略已保存`；行显示 `#16 · cap=-1 https://g5-ui-a.test` | 刷新 `/settings` 后策略仍在；审计出现 `12-09 19:19 · #16` | **PASS** |
| 6 | 删除 Realm 策略 | confirm `只删除所选 Endpoint 的该 Host 策略？删除后该 Endpoint 会 fail closed，直到重新配置。` → toast `策略已删除` | 行变为 `#16 · cap=-1 无策略（fail closed）` | **PASS** |

换址失败证据截图：`source-readdress-1440x900-light.png`。

### B4. Node 删除 / 合并：**PASS**

- **删除**：确认框文案完整 —— `退役后不再探测/调度，历史与凭据保留；旧 ID 仍可查询。确定？`；点「取消」不改变状态（源仍存在）。真实执行见 C2（移动端 `G5源B` 删除成功）。
- **合并**：`合并到其他 Node…` 打开 `#mergeBox`，包含
  - 描述：`把 Node #18（G5源C）并入保留 Node。被合并方将退役，旧 ID 返回 410 并指向保留方；历史与凭据保留。`
  - Host 逐项对比表（Realm / Caps / Trust 三列 + `冲突` 标记）
  - 阻断提示：`冲突 Host：docker.io, ghcr.io；需逐 Host 对齐后重新核对。`
  - 复选框：`我已逐 Host 核对 Trust / Realm / Caps；冲突会被拒绝，不会自动取并集。`
  - `取消` / `确认合并`
- **门禁生效**：存在 Host 冲突时 `确认合并` 按钮 `disabled=true`（仅勾选复选框仍禁用），符合「不会自动取并集」。
- **真实合并执行**（两侧冲突 Host 移除后）：`确认合并` 可用 → toast **`已合并到 #16`** → `G5源C(#18)` 从列表消失，其 Endpoint `#23` 归属转入 #16；旧 ID `GET/PATCH/DELETE /api/sources/18` 一律返回 **HTTP 410 Gone**，UI `api()` 报错文案 `该 Node 已合并退役，请使用新 ID`。
- 截图：`node-merge-dialog-1440x900-light.png`、`node-delete-confirm-1440x900-light.png`、`node-merge-result-1440x900-light.png`。

---

## C. 移动浏览器（视口 390×844，DPR 2，UA iPhone Safari 17）

### C1. 逐页检查

| 检查项 | 结果 | 判定 |
|---|---|---|
| 仪表盘 `/#` | `scrollWidth 390 = clientWidth 390`，`errs []` | **PASS** |
| 源列表 `/#sourceManagement` | 390 = 390，`errs []` | **PASS** |
| Endpoint 列表（展开） | 390 = 390，行宽 336 ≤ 336，`errs []` | **PASS** |
| Realm 策略 `/settings → 策略` | 390 = 390，`errs []` | **PASS** |
| 表格/横向滚动降级 | 源列表行卡片化（366×73）；设置页 tabs `overflow-x: auto`（scrollWidth 405 > 366，可横滑）；Endpoint 行不溢出 | **PASS** |
| 可点区域 ≥ 44px | 仪表盘/源列表各 **77** 个可交互元素，**满足 44×44 的 0 个**；最小 19×19，中位 36×23；底部导航 35×30 / 47×30；头部 iconbtn 36×36；主按钮 41×30 | **FAIL** |

### C2. 移动端主题 + 操作子集

| 步骤 | 结果 | 判定 |
|---|---|---|
| 登录 | 设置页「退出登录」→ `/login`（截图 `login-390x844-dark.png`）→ 填账号口令 → `requestSubmit` → 跳转 `/`，`errs []` | **PASS** |
| 列表 | 源列表正常渲染，卡片化 | **PASS** |
| 新建 | `#btnAdd` → `g5-ui-b.test` / `G5源B` → toast `已加入…` → API `id:17` → 列表出现 | **PASS** |
| 删除 | `[data-del]` → confirm `退役后不再探测/调度，历史与凭据保留；旧 ID 仍可查询。确定？` → 列表与 API 中均消失 | **PASS** |
| 主题 | 浅色/深色各页截图（dashboard/sources/endpoints/realm-policy + login dark） | **PASS** |
| JS 错误 | 全程 `errs []` | **PASS** |

移动截图：`dashboard/sources/endpoints/realm-policy/login/sources-created/sources-deleted` 的 `390x844` 系列。

---

## 6. 失败项

### 6.1 【功能失败】B3 换址（源地址修改）在 UI 上不可用
- 现象：`编辑地址/协议/归属` → 修改 host → 保存 → `#editMsg = endpoint_change_requires_endpoints_api`，弹层不关闭，`base_url` 不变。
- 根因（代码侧）：UI 仍以 `PATCH /api/sources/{id}` 携带 `endpoint:{scheme,address}`；服务端已要求地址集合改走 `PUT /api/sources/{id}/endpoints`（见 `docs/3.5.28-ui-fixes.md`，产品二进制内含 `endpoint_change_requires_endpoints_api` 字符串）。
- 影响：用户无法在面板内修改源地址；唯一路径是「删除 + 新增」，会丢失原 Endpoint ID/历史。
- 附带问题：服务端原始错误码直接暴露给用户，未做本地化/友好化。

### 6.2 【规范失败】C1 移动端可点区域 < 44px
- 数据：77 个可交互元素中 0 个 ≥44×44；最小 19×19，中位 36×23；底部导航 35×30、47×30（高度仅 30px）。
- 影响：单手误触率高，不满足任务书「可点区域不小于 44px」。

## 7. 次级问题（不阻断）
1. 浅色主题：10.5px 辅助文字对比度 **2.61**、状态文字 **3.17**、badge **3.72**，低于 WCAG AA 4.5；深色 badge **2.60**。
2. Endpoint 新增依赖 `window.prompt()` 输入地址（无编辑弹层），移动端体验差，且无「编辑单条 Endpoint」入口（换址因此无替代路径）。
3. 合并对话框在冲突时仅禁用按钮，未说明「需先移除/对齐 Host」的可执行路径。
4. 探测失败原因以原始 JSON 塞在状态 `title` 中（如 `dial tcp: lookup g5-ui-a.test ... no such host`），可读性差。
5. 自动发现源（5 个 GitHub 源）在本机 DNS 下抓取失败（`198.18.0.9 属于保留网段` 拦截），属环境限制，非 UI 缺陷。

## 8. 截图清单（`/opt/data/cache/scratch/ml3528-g5-ui-20261209/screenshots/`，命名 `页面-视口-主题.png`）

桌面 1440×900：`dashboard`、`sources`、`endpoints`、`realm-policy` 各 ×(light/dark)；`endpoints-after-flow`、`realm-policy-created`、`realm-policy-deleted`、`node-merge-dialog`、`node-merge-result`、`node-delete-confirm`、`source-readdress`、`login`（均 light）。
移动 390×844（PNG 实际 780×1688，DPR2）：`dashboard`、`sources`、`endpoints`、`realm-policy` ×(light/dark)；`login`(dark)、`sources-created`(dark)、`sources-deleted`(dark)。
共 27 张 PNG，尺寸已逐一核对与视口一致。

## 9. 未覆盖项
- 竞速赛、跨镜像源、分组、凭据、审计页的完整交互（仅进入「设置 → 策略」页）。
- 非 Chromium 浏览器（Firefox / Safari）、真实移动设备与真实触摸事件、横竖屏切换。
- 可访问性：键盘导航、焦点可见性、读屏、`prefers-reduced-motion`。
- 真实回源/代理流量链路、并发多标签会话、IPv6 地址族、HTTP 明文源、TLS SNI/证书相关 UI。
- 多用户/权限矩阵（仅单临时 admin 账号）。
- 自动发现源真实可达性（受限于本机 DNS/出口，见 §7.5）。

## 10. 环境边界与清理
- 仅使用本机回环 `127.0.0.1:18741` 与临时数据目录 `run/`；未读取/复用任何既有凭据，全部使用本次新建的临时账号。
- 未修改生产容器/数据库/DNS/路由；未 push/tag；未写入任何 git 跟踪文件（本报告与截图均在 `ml3528-g5-ui-20261209/` 下）。
- 进程停止方式：按记录的 PID 精确 `kill -TERM 83310`（不使用 `pkill -f` 等模糊匹配）。
- 清理：删除 `run/`（含临时 SQLite 与日志）与 `/tmp/g5ui_pw.txt`；保留本报告与 `screenshots/`。
