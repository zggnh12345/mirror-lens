# T86/T87/T112 浏览器实机验收

- 日期：2026-12-02
- 构建：`mirror-lens 3.5.27`（本地源码构建，数据目录 `/tmp/mlui`，仅本机 `127.0.0.1:18080`）
- 数据：1 个 Node（`UI Preview`），1 个 Endpoint（`https://ui-preview.example:443`，gen=1），人为写入 3 次失败探测
- 方式：真实 Chromium 打开页面，登录后点击源卡片 → “管理 Endpoint”，读取 DOM 与 tooltip；截图见 `endpoint-health.png`

## 观察结果

1. Source 行显示 `Endpoint 异常`（`SPAN.st.bad`），与旧协议族 `status=待检测` 分层共存，没有覆盖旧字段。
2. Endpoint 行通过“管理 Endpoint”展开后显示 `https://ui-preview.example:443`、`Endpoint 异常`、`#1 · gen 1`。
3. Endpoint 状态的 tooltip 含运行期字段：
   - `最近探测 12/2/2026, 9:19:46 PM`
   - `连续失败 6 次`
   - `原因：{... "latency_ms":3 ... "reason":"transport_error" ... "transport":"dns"}`
4. DOM 证据（节选）：

```
<div class="eprow">
  <span class="epu" title="https://ui-preview.example:443">https://ui-preview.example:443</span>
  <span class="st bad" title="最近探测 12/2/2026, 9:19:46 PM
连续失败 6 次
原因：{&quot;version&quot;:2,&quot;native&quot;:{...,&quot;latency_ms&quot;:3,...,&quot;transport&quot;:&quot;dns&quot;},...}">Endpoint 异常</span>
  <span class="why">#1 · gen 1</span>
  ...
</div>
```

## 边界

- 这是本机真实进程 + 真实浏览器，不是公网 Provider 验收；上游 `ui-preview.example` 故意不存在，只用于触发 Endpoint 失败态。
- 页面上的“待检测”仍来自旧 `Source.Status`，`Endpoint 异常`来自新五态聚合；两者同时出现正是分层要求。
- 截图与 DOM 证明 UI 读取了运行期健康字段，不是静态占位文本。
