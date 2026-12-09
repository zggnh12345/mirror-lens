# G5 UI 实机验收缺陷修复与复验（3.5.28，终版）

执行时间：2026-12-09 20:15–21:52 CST
修复前代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
终版二进制：`/opt/data/cache/scratch/ml3528-g5fix-20261209/bin/mirror-lens-v5`
终版二进制 SHA-256：`f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc`
环境：本机回环 `127.0.0.1:18743`，独立临时数据目录（验收后删除）；无生产凭据、无生产 DB/DNS/路由/容器改动。

## 一、修复项 1：UI 换址不可用（§10.5 换址）

原症状：编辑地址保存返回 `endpoint_change_requires_endpoints_api`，`base_url` 不变；
前端仍走已废弃的 `PATCH /api/sources/{id}` + `{endpoint:{scheme,address}}`。

修复（`internal/api/web/index.html` `btnEditGo`）：
- `GET /api/sources/{id}/endpoints` 读取集合，`PUT /api/sources/{id}/endpoints` 提交；
- 目标取 `origin == base_url` 的启用项，回退 preferred/首个启用项；其余 Endpoint 原样保留；
- 换址语义 = 新 ID + 退役旧 ID，保持 preferred 唯一，`base_url` 由后端同事务重算；
- 提示由 `retired_endpoint_ids` 驱动；HTTP 明文确认与入参校验保留。

独立复核发现的回归已修：浏览器把 `https://host:443` 的 `:443` 归一为空，原同址守卫
`target.origin === scheme+'://'+host` 失效，未改地址保存会退役旧 Endpoint 并新建同 Origin 的新 ID。
现用 `canonicalURL()` 按后端 `NormalizeEndpoint` 同口径补齐默认端口（含 IPv6 括号、尾点归一），
同址保存走无副作用的「地址未变化」分支，并显式恢复保存按钮可用态。

F5 冻结文案随 P0-02 收口更新（旧文案绑定已废弃的 `endpoint_changed`，且「全部 Realm 策略已清除」
在批量路径下不成立：批量保存会为新 Endpoint 按 Host 初始化 Realm，旧 Endpoint 仅退役）。

## 二、修复项 2：移动端触控

原症状：390×844 下 77 个可交互元素中 0 个 ≥44×44（最小 19×19，中位 36×23）。

修复（`internal/api/web/app.css`，仅 `max-width:860px`）：
- `.mobile-nav a`、`.tabs button`、`.filters button`、`.btn`/`.btn.sm`、`.iconbtn`、`.ren`、
  `.seg button`、`.search`、`.gs`、`.ovc .ovclr`、`.gchip` 均 ≥44px；
- 视觉紧凑的开关（`.sw`）与收藏星（`.pref`）保留原外观，用 `::before` 扩大命中区至
  46×45 / 45×45；已删除不存在的 `.star` 死选择器。

终版复验（390×844，DPR2，禁用浏览器缓存，真实 Chromium）：
- `scrollWidth == clientWidth == 390`，无横向溢出；
- 158 个可见交互元素中，只有 39 个收藏星与 43 个开关的**视觉框** <44px，
  其命中区均 ≥44×45；其余全部 ≥44px；
- 桌面（1440×900）规则不生效，未引入桌面回归。

## 三、真实浏览器操作复验

1. 创建 `g5v2-src`（`lscr.io`）→ 源列表展开 → 「编辑地址/协议/归属」：
   - 未改地址直接保存：**0 次 PUT**，Endpoint ID 27 不变，按钮恢复可用，提示「地址未变化」；
   - 改 `lscr.io → quay.io`：1 次 PUT 200，旧 ID 27 退役，新 ID 40 `https://quay.io:443`，
     `base_url` 同步为 `https://quay.io:443`，弹窗关闭，页面与 API 一致。
2. 桌面截图 `screenshots/ui-desktop-source-after-readdress.png`：**1440×900**，
   源管理列表展开 `g5v2-src`，显示 `quay.io:443`，无弹窗遮挡。
3. 移动截图 `screenshots/ui-mobile-390x844-source.png`：**780×1688**（390×844 @DPR2），
   源管理列表可见 `g5v2-src` 行及展开区，无横向溢出、无弹窗遮挡。

## 四、自动化回归

新增/更新静态契约测试（`internal/api/endpoint_ui_edit_batch_test.go`）：
- `TestEndpointUIEditAddressUsesBatchAPI`：禁 PATCH 编辑地址，要求 GET/PUT endpoints、
  `retired_endpoint_ids`、默认端口归一、同址 no-op 且按钮复位；
- `TestMobileTouchTargetsAtLeast44`：锁住全部 44px 选择器与开关/收藏命中区尺寸。
`TestF5WebMessage` 更新为新逐字文案与退役结果驱动。
终版 `go test ./internal/api -run 'TestEndpointUI|TestMobileTouch|TestF5WebMessage' -count=1`：ok。

## 五、残余与边界

- 截图中的中文部分显示为方框，是取证容器字体缺失，不是产品缺陷；英文/数字与状态可核验。
- 首轮 G5 UI 报告的未覆盖项（竞速/跨源/分组/凭据/审计交互、非 Chromium、真机触摸、
  读屏、IPv6 明文源、多用户权限矩阵）仍为未覆盖，不冒充通过。
- 本轮仅 UI 静态资源与对应契约测试变更；无后端行为、Schema、迁移改动。
