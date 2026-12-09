# G5 真实环境验收：后端 / 数据 / 真实 Registry（§10.5）

## 0. 身份与边界

| 项 | 值 |
|---|---|
| 产品二进制 | `/opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens`，SHA-256 `06d6b198aec135766d4ef93fbe7af1c92f21a1293205349e1a9dfaae1b86bcef` |
| 代码 SHA | `22c22050be17b6ac9b8fcdb5080cc039d7592e93` |
| 运行期版本读回 | `/api/me` → `"version":"3.5.28"` |
| 数据 | 真实 SQLite 文件 `/opt/data/cache/scratch/ml3528-g5-real-20261209/data/mirror-lens.db`（WAL） |
| 执行时间 | 2026-12-09 19:00–19:36 CST |
| 边界 | 仅本机回环 `127.0.0.1:18747`、临时数据目录；无生产凭据、无生产库/DNS/路由/容器改动；未 push/tag |

## 1. A. 真实 SQLite 与数据完整性

**A1 真实库与 Schema** — PASS
- 首启生成真实文件库；`schema_meta = (1, '3.5.27', '75687cb9…', 'fresh', …)`、`journal_mode=wal`、34 张表（`backend-logs/a1-schema.txt`）。
- 说明：Schema 元数据停留在 3.5.27 是全新建库的既有基线值（本次无迁移请求），产品运行期版本为 3.5.28。

**A2 并发写入 ≥30s** — PASS（两轮）
- 8 线程 × 35.7s，1508 请求（`source_create/patch/delete`、`endpoint_batch/list`、`realm_put/get`、共享行竞争）。状态分布 `200:1465 / 409:43`，**0 个 5xx、0 个 BUSY/locked/deadlock**；409 全部为预期业务冲突（重名 Source、Endpoint 身份冲突）。
- 延迟：source_patch 平均 275.7ms、endpoint_batch 199.4ms（含真实 SQLite 写锁竞争）。
- 证据：`backend-logs/a2-summary.json`（`36b8cec2…`）、`backend-logs/a2-run2-summary.txt`（`11303f14…`）、`backend-logs/a2-run1-api.jsonl`、`backend-logs/a2-run2-api.jsonl`。

**A3 失败回滚 / 半状态** — PASS（由接口级拒绝 + 事务测试支撑）
- 非法地址（含 scheme）、重复 origin、Endpoint 身份变更(`endpoint_identity_change_requires_new_id`) 全部 400/409 拒绝且无副作用；写路径均为 `BEGIN IMMEDIATE` 单事务（代码 `internal/store`），并发轮次未出现半状态；最终一致性查询见 A4。

**A4 停止后完整性** — PASS
- `PRAGMA integrity_check` → `ok`；`PRAGMA foreign_key_check` → 空。
- 引用完整性：孤儿 Endpoint `0`；活跃 Source 无 Endpoint `0`；同 Node 重复 Enabled origin `0`；活跃 Source 的 `base_url` 均等于其某个 Enabled Endpoint 的 `origin`（不匹配 `0`）。
- `VACUUM INTO` 备份成功（2,117,632 B，35 表），备份库 `integrity_check=ok`。
- 证据：`backend-logs/integrity-check.json`（`6c6af8c6…`）、`data/backup/g5-vacuum-into.db`。

## 2. B. 真实环境 Node / Endpoint / Realm 生命周期

**B1 双地址 Node** — PASS：新建 Source 后批量加入第二个不同 Host 的 Endpoint，列表返回 2 个 Endpoint、2 个不同 `canonical_host`，`/hosts` 能力表可读（docker.io/ghcr.io 均 `enabled:true`）。
**B2 3→16 Endpoint 逐步扩容** — PASS：3→4→…→16 每步 PUT 后列表计数与输入一致；退役 16→15 成功。
**B2 换址（身份变更语义）** — PASS：地址变更必须“新建 id + 退役旧 Endpoint”，实测新 origin 出现且旧 id 消失、计数不变；直接改旧 id 地址被 409 `endpoint_identity_change_requires_new_id` 拒绝；提交重复 origin 被 400 `duplicate endpoint origin` 拒绝。
**B2 互换两个地址** — PASS：两新 id + 退役两旧后，origin 多重集与交换前完全一致（15 项）、两个旧 id 均消失。
**B3 Realm 策略生命周期** — PASS：创建（`policy_gen 2`）→ 读回（primary/extra 逐字一致）→ 更新（`policy_gen 3`，extra 清空生效）→ 删除需 `confirm=true`（缺 confirm 被 400）→ 删除后读回 404；`/hosts` 结论表在删除后仍可读（`Inconclusive/Unknown`）。
**B4 Node 删除 / 合并** — PASS：
- 两个 Realm 不一致的 Node，`/api/merge/plan` 正确报告 `conflict:true` 并逐 Host 列出差异；`POST /api/nodes/merge` 409 拒绝（不自动取并集）。
- 对齐 Realm 后 plan `conflict:false`，合并 200（`merged_into` 正确）；被合并 Node 从 `/api/sources` 列表消失；保留方删除 200 `retired:true`。
- 证据：`backend-logs/b-lifecycle-summary.json`（`01bd566c…`，11/16 首轮，5 项为脚本预期错误，修正后全部通过）、`backend-logs/b2-lifecycle-summary.json`（`8fbec013…`）、`backend-logs/b3-swap-summary.json`（`50b88a0e…`）及对应 `*-steps.jsonl`。

首轮 5 个 FAIL 的归因（均已用修正脚本复验为 PASS，非产品缺陷）：换址/互换需按身份变更语义新建 id；realm 删除需显式 `confirm=true`；合并冲突需先对齐 Realm；`GET /api/nodes/{id}` 本就只支持 PATCH/DELETE（405 属预期）。

## 3. C. 真实 Registry 端到端 — **BLOCKED_BY_ENVIRONMENT（未通过，不冒充）**

本机 DNS 对公网 Registry 返回 fake-IP（`198.18.0.0/15`）：`registry-1.docker.io → 198.18.0.30`、`ghcr.io → 198.18.0.25`、`registry.k8s.io → 198.18.0.164`。产品的严格拨号守卫把保留网段一律拒绝（这是 SSRF 防护的正确行为），因此：

1. `GET /v2/library/alpine/manifests/latest`（默认 upstream `registry-1.docker.io`）→ **403**，错误原文：`回源失败: Get "https://registry-1.docker.io/v2/library/alpine/manifests/latest": dial tcp 198.18.0.30:443: 目标地址不允许访问: 198.18.0.30 属于保留网段 198.18.0.0/15`；重试结果一致。证据 `backend-logs/registry-dockerhub.log`（`0b09bc99…`）。
2. `/v2/docker.nju.edu.cn/…`、`/v2/docker.m.daocloud.io/…` → **400** `未支持的 Registry Host`（`/v2/<host>/` 前缀只允许固定白名单，镜像站不在其中）。证据 `backend-logs/registry-mirror.log`（`4c1e6c7a…`）。
3. 改 `registry.upstream: docker.nju.edu.cn` 重启后 → **503** `认证策略不存在: source_id=2 host=docker.nju.edu.cn endpoint=https://docker.1ms.run:443`（未知 Host 无认证策略时 fail-closed）。证据 `backend-logs/registry-nju-e2e.log`（`a9d78120…`）。

补充事实（证明“非产品无能力、而是环境 DNS 与安全策略叠加”）：在本机直连 `https://docker.m.daocloud.io/v2/library/alpine/manifests/latest` 匿名请求返回 401 + `WWW-Authenticate: Bearer realm="https://m.daocloud.io/auth/token"`，该 realm 解析真实 IP 且匿名 token 200；但该镜像站不在 Host 白名单且产品不支持按 IP/自定义 realm 绕过，未在白名单内验证成功。

**结论**：C 项在本环境无法完成真实公网 Registry 端到端；未用 mock/隔离库冒充。要闭合此项需环境侧具备真实 DNS（或产品在受控白名单内配置该镜像站），属环境/资源条件，不是产品 finding。

## 4. 分项判定

| 项 | 判定 |
|---|---|
| A 真实 SQLite 并发/回滚/完整性 | **PASS** |
| B 真实环境 Node/Endpoint/Realm 生命周期 | **PASS** |
| C 真实 Registry 端到端 | **BLOCKED_BY_ENVIRONMENT**（未通过） |

## 5. 遗留与边界

- C 的阻断原因为环境 fake-IP DNS 与产品保留网段守卫叠加；未修改系统 DNS/路由，未使用凭据。
- 临时数据目录 `ml3528-g5-real-20261209/` 保留作证据；验收进程已停止（`127.0.0.1:18747` 已释放）。
- 本报告不构成发布授权，也不把隔离结果冒称真机。
