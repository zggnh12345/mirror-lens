# G5-real（3.5.39，真机验收）

- candidate: b4a4541（代码 HEAD 6967bf5）
- 镜像：`mirror-lens:3.5.39-cand`（id sha256:81447297…，labels version=3.5.39 / revision=6967bf52d39afd199d03a2bfe98896e7b10f82ab）
- 运行时：命名卷 + 临时容器 `ml-3539-accept`（网络 ml3539net，18081，不 bind mount，未触碰生产 `mirror-lens`）
- 数据：合成空库 + 内置候选源 seed（未读生产副本，§2.4）

| 项 | 结果 | 证据 |
|---|---|---|
| 启动与版本 | PASS | `--version` 3.5.39；`/healthz` 200；`/api/me` version=3.5.39 |
| `/metrics` 鉴权 | PASS | 匿名 200（`RequireToken=false`），新序列齐备 |
| 真实网络 | PASS | docker.io alpine index/manifest/blob 200，digest 一致，MISS→HIT |
| 真实浏览器 | PASS | 注入 cookie 后总览/设置/跨站竞速 DOM+截图（`browser-*.txt/png`），DOM 含 `v3.5.39` |
| F04 noop | PASS | `/api/cross-runs` 2 条 `outcome=noop`；`cross_run_total{outcome="noop"}=2` |
| F05 stage指标 | PASS | `source_requests_by_stage_total{fetch/ok, probe/fail/connect}` |
| F06 stale出口 | PASS | 登录 200 `{items:[]}`、未登录 401（guard） |
| F07 候选维度 | PASS | `source_candidate_count_by_mode{normal}` count=3 |
| 回归 | PASS | 面板可用、源 7 usable、无 panic（runtime-logs） |

清理：容器/卷/网络/cookie 验收后删除；候选镜像保留；生产未动。
