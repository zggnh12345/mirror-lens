# T81/T84/T85/T90/T103 浏览器实机补齐证据

- 日期：2026-12-03
- 构建：本机源码构建 `mirror-lens 3.5.27`，监听 `127.0.0.1:18081`，数据目录为临时目录
- 数据：27 个 Node；自定义 Node `UI GAP`（id=27）含 2 个 Endpoint：
  - `#27 https://ui-gap-a.invalid:443`，gen 1，enabled
  - `#29 https://ui-gap-b.invalid:443`，gen 1，enabled
- 方式：真实 Chromium 登录后展开 Node 详情与 Endpoint 管理器，执行 UI 开关并用 API 回读；截图见 `gap-closure.png`

## 观察结果

1. Node 列表：`UI GAP` 只出现一次，地址列只显示主地址 `ui-gap-a.invalid:443`；第二个 Endpoint 未作为独立 Node 出现。
2. Node 详情：展开后显示 `Endpoint`、`管理 Endpoint`、`上限 16`，表示每 Node 上限在 UI 可见。
3. Endpoint 管理器逐条显示两个 Endpoint，均带独立状态 `Endpoint 未探测` 与 `#id · gen N`：
   - `https://ui-gap-a.invalid:443` / `Endpoint 未探测` / `#27 · gen 1` / `★`
   - `https://ui-gap-b.invalid:443` / `Endpoint 未探测` / `#29 · gen 1` / `☆`
4. T81/T90：通过 UI 开关把 Endpoint `#29` 停用，DOM 复选框变 `unchecked`；API `GET /api/sources/27/endpoints` 回读为 `[(27, True), (29, False)]`。再通过 UI 打开，DOM 复选框变 `checked`；API 回读为 `[(27, True), (29, True)]`。UI 与 API 状态双向一致。

## 边界

- 本机真实进程 + 真实浏览器，不是公网 Provider 验收；`*.invalid` 域名仅用于展示独立 Endpoint 状态。
- 本证据只证明 UI 读取运行期 Endpoint 列表、状态、gen、上限，并通过真实开关写回后端；不替代 G5 真实 Registry 验收。
- 账号、口令、cookie、CSRF token 与会话值均未保存。
