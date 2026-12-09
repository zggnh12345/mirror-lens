# 所有者裁决：§3.9 迁移镜像不变式

状态：`RATIFIED_IMPLEMENTED_PENDING_G3`
裁决者：主控（按所有者 2026-12-09 授权自行裁决）
绑定代码：见同目录 `FINAL-SHA.txt`（提交后在 G3 报告中逐字复述）

## 1. 裁决

采纳并落地以下不变式，不再保留“迁移不回写 sources.base_url”为残余：

> 迁移完成后，任一非退役 `source_endpoints` 行的 `origin` 必须等于其 `sources.base_url`；
> `sources.base_url` 是 Endpoint 的兼容镜像，规范形式为 `scheme://host[:port]`（默认端口显式化、Host 小写、无 path/query/userinfo）。

## 2. 实现

- `cmd/db-migrate/migrate_inplace.go`
  - `backfillEndpointsTx`：生成 Endpoint 后在同一事务内 `UPDATE sources SET base_url=<origin>`。
  - 回填后调用 `refreshTableContentHashTx(tx, plan, "sources")`，用 `EquivCols` 重算
    `ContentHash`，而不是把整张 `sources` 标为 `Mutated` 跳过校验。
- 迁移仍保持单事务、`verifyDataTx` 逐表行数/内容 hash/主键唯一性校验不变。

## 3. 证据（G3 需在最终 SHA 复跑）

| 具名测试 | 断言 |
|---|---|
| `TestMigrate355Fidelity` | 共有列指纹排除 `base_url` 后仍一致；无分叉 |
| `TestMigrate346EndToEnd` / `TestMigrate354EndToEnd` | legacy 期望为 `https://docker.example:443` 等规范值 |
| `TestMigrate3526PreservesEndpointIdentity`（main_3526_test.go） | 3.5.26 升级后 `sources.base_url = source_endpoints.origin`，分叉计数 0 |
| `TestEP_P2_03_*`（ep_p2_03_test.go） | 拒绝用例不改写 `base_url`；合法用例 `base_url == origin` |

## 4. 影响面与风险

- 只改迁移产物，不改运行时 Schema、不新增列。
- 旧库中 `base_url` 的“原始字节”不再保留；等价性测试改为“业务列 + 规范镜像”双条件，
  这是与旧断言唯一冲突点，已作为有意口径变更登记。
- 失败路径：Endpoint 生成失败 → 整个迁移事务回滚，`base_url` 不会半更新。
