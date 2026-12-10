# Mirror Lens 3.5.28 Release Notes

## 版本

`3.5.28`（`internal/version/version.go` 常量与二进制 `--version` 读回一致）。

最终代码 SHA：`74b20682f33531a369888b3c35c90e366bb0af15`（tag `v3.5.28`）。

## 本版包含

- **四工作区 UI**：`/` 运行总览、`/sources` 源管理、`/race` 同站竞速、`/cross` 跨站竞速；旧 `#` 书签兼容；桌面 1440×900 除 `/sources` 外不纵向滚动，移动 390×844 无横向溢出。
- **节点设置**：齿轮四 tab（基本/地址/能力/高级）、统一草稿保存与关闭确认；Endpoint 集合 PUT、任意单/双/多地址变更与互换、SNI、零 Endpoint 与全禁用确认；Host 内置 Realm、Realm 代次 CAS、Trust 重新确认。
- **设置中心**：凭据列表与添加弹窗（密码永不回显、空密码省略、显式删除）、no_seed 正向开关、加速统计条移除、术语统一、暗色与 44px 触控。
- **Endpoint 维度管理**：单 Node 多 Endpoint（最多 16）、新建/退役/换址（新 ID + 旧 ID 退役）/互换、Realm 按 Endpoint ID 归属、gen 代次、失败回滚、批量 `BEGIN IMMEDIATE` 单事务。
- **安全**：FakeIP literal 在所有写入入口 fail-closed 拒绝；保留网段拨号守卫；CSRF/会话、Host 白名单、认证策略 fail-closed。

## 质量门禁

- 正式 G4（§10.4）在干净 HEAD `74b2068` 重跑：`gofmt` / `git diff --check` / `build` / `vet` / `test` / `race` 全部退出 0；3090 测试通过、0 失败、8 个需显式启用的 skip。
- 真实产品隔离实例（登录态）：四业务路由与首屏 API 84 请求 0 失败；真实浏览器业务页首屏、桌面/移动布局、亮/暗主题、节点设置弹窗均验证。
- 独立 G3 复核：对最终 SHA 补签 `CODE_LEVEL_PASS_WITH_RESERVATIONS`（代码级 PASS）。

## 本版不包含

**FakeIP Resolver / Canary / Dial 生产实现不在本版范围内。** 仅交付隔离验收计划与契约、测试矩阵；P2-4/P2-6 为 `DEFERRED_BY_OWNER_SCOPE`。不得以隔离模拟结果声称真机通过。

## 已知限制与残余

- **P1-1（Host 写接口无并发代次/CAS）**：后端既有契约，本版未扩展；多管理员并发改同一 Host 时后者覆盖前者且无冲突提示。数据完整性由 `BEGIN IMMEDIATE` 串行写保证。登记为已知残余，需所有者裁定是否后续版本闭合。
- 存储层 EP-P2-01/02 等残余、B3 漂移溯源、B6 延期项按审计保持开放，未写入 CLOSED。
- G5 C 类公网 Registry 端到端 `BLOCKED_BY_ENVIRONMENT`：本环境 DNS 对白名单 Host 返回 fake-IP `198.18.0.0/15`，被保留网段守卫正确拒绝；非白名单镜像站无法建立认证策略。该项不是任务书 §10.5 门禁。
- 未做：双 IP、真机触摸、读屏、生产/公网源 REAL_PASS。

## 边界

本 release notes 是交付说明；发布与生产切换由所有者授权执行。
