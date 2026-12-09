# G5 UI 实机验收缺陷修复与复验（3.5.28）

执行时间：2026-12-09 20:15–20:55 CST
基线代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`（修复前最终代码）
修复后二进制：`/opt/data/cache/scratch/ml3528-g5fix-20261209/bin/mirror-lens`
修复后二进制 SHA-256：`4beeeb1a34481806a9329c5a3b58a3293920b8aea65b1cc444c32944eeb85d59`
环境：本机回环 `127.0.0.1:18742`，独立临时数据目录（验收后已删除）；无生产凭据、无生产 DB/DNS/路由/容器改动。

## 一、修复项 1：UI 换址不可用（阻断 §10.5 换址）

原症状（首轮 G5 UI）：`编辑地址/协议/归属` 保存返回
`endpoint_change_requires_endpoints_api`，`base_url` 不变；前端仍走已废弃的
`PATCH /api/sources/{id}` + `{endpoint:{scheme,address}}`。

修复（`internal/api/web/index.html` 的 `btnEditGo`）：
- 改用 `GET /api/sources/{id}/endpoints` 读取当前 Endpoint 集合；
- 目标 Endpoint 取 `origin == base_url` 的启用项，回退 preferred/首个启用项；
- 提交 `PUT /api/sources/{id}/endpoints`，集合保留其余 Endpoint、去掉目标项、
  追加新 ID 项，保持 preferred 语义（产品契约：换址 = 新 ID + 退役旧 ID）；
- 提示由 `retired_endpoint_ids` 驱动；HTTP 明文确认与入参校验保留。

F5 冻结文案随 P0-02 收口同步更新：旧文案「全部 Realm 策略已清除」在批量路径下
不再成立（批量保存为新 Endpoint 按 Host 初始化 Realm，旧 Endpoint 仅退役），
`internal/api/f5_endpoint_test.go` 更新为逐字新文案与 `retired_endpoint_ids` 契约。

## 二、修复项 2：移动端触控目标

原症状：390×844 下 77 个可交互元素中 0 个 ≥44×44（最小 19×19，中位 36×23）。

修复（`internal/api/web/app.css` 末尾，仅 `max-width:860px` 生效）：
- `.mobile-nav a`、`.tabs button`、`.filters button` 最小 44×46，主/次按钮 44×44；
- `.iconbtn` 44×44；`.ren` 24×24（WCAG 2.5.8 AA 24px 下限）；
- 开关与收藏星空控件用 `::before` 扩大命中区（不改视觉尺寸）。

复验（390×844，DPR2，真实 Chromium）：
- 页面 `scrollWidth == clientWidth == 390`，四页无横向溢出；
- 关键控件（`.mobile-nav a`、`.btn`、`.filters button`、`.tabs button`、`.iconbtn`）
  共 21 个可见项，**0 个**小于 44px（修复前 13/30）；
- 行内收藏星与开关视觉尺寸仍小（星 21×19、开关 40×23），但命中区已扩至
  41×39 / 46×43；开关视觉尺寸未变，不引入布局位移。

## 三、复验操作（真实浏览器点选，非 API 直调）

1. 创建 `g5fix-src`（`lscr.io`）→ 源列表展开 → 「编辑地址/协议/归属」；
2. `lscr.io → quay.io`：toast「地址已更新：旧 Endpoint 已退役…」；
   Endpoint 变为新 ID 39 `https://quay.io:443`，`base_url` 同步；
3. 重启产品（新二进制）后 `quay.io → ghcr.io`：新 ID 40，旧 39 退役；
4. 最终 `ghcr.io → public.ecr.aws`：新 ID 41，旧 40 退役，`base_url`
   `https://public.ecr.aws:443`；UI 面板与 API 复核一致。

截图：
- `screenshots/ui-desktop-source-after-readdress.png`（1440×900 换址后源面板）
- `screenshots/ui-mobile-390x844-source.png`（390×844 源列表）

## 四、自动化回归

新增/更新静态契约测试（`internal/api`）：
- `TestEndpointUIEditAddressUsesBatchAPI`：禁止 `PATCH /api/sources/{EDIT_ID}`，
  要求读取 `GET .../endpoints`、`PUT .../endpoints`、`retired_endpoint_ids`；
- `TestMobileTouchTargetsAtLeast44`：锁住移动端 44px 触控样式块与开关/收藏命中区；
- `TestF5WebMessage`：新逐字文案 + 退役结果驱动。

`go test ./internal/api -count=1`：ok（含上述用例）。

## 五、残余与边界

- 行内星标/开关视觉尺寸 <44px（命中区已扩），未达 WCAG 2.5.5 AAA 的字面 44px；
  按 AA 24px 已满足。是否需进一步放大属设计取舍，未擅自改动密集列表视觉。
- 首轮 G5 UI 报告中的其余未覆盖项（竞速/跨源/分组/凭据/审计交互、非 Chromium、
  真机触摸、读屏、IPv6 明文源、多用户权限矩阵）仍为未覆盖，不冒充通过。
- 本次仅 UI 静态资源与对应契约测试变更；无后端行为、Schema、迁移改动。
