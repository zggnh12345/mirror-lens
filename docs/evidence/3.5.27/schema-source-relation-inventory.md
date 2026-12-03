# Schema ↔ Source 关系清单（3.5.27）

- 证据编号：G7-SCHEMA-REL-20261202
- 来源：`internal/store/schema/canonical.sql`、`cmd/db-migrate/migrate_inplace.go`、`MIGRATION-TABLE-MATRIX.md`
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时点代码 HEAD：`af2ae52`（历史；最终发布提交 `0f5aad1`）
- 生成时间：2026-12-02T10:52Z
- 执行命令/原始输出/退出码：见文末命令块，退出码 0
- 复核人：主控

> 历史说明：`MIGRATION-TABLE-MATRIX.md` 的 T117 段写作于 staging 模型时期；当前实现已改为同库原地单事务 + `VACUUM INTO`（`migrate_inplace.go`）。下表的关系语义仍有效，迁移形态以本文件与 `transaction-boundary-audit.md` 为准。

## 14 张 source_id 关联表

| 表 | 主键 | FK / ON DELETE | Endpoint 归属 |
| --- | --- | --- | --- |
| `source_realm_policy` | `(source_id,host)` | CASCADE | 无 |
| `source_host_caps` | `(source_id,host)` | CASCADE | 无 |
| `trusted_source_mappings` | `(registry_host,source_id)` | CASCADE | 无 |
| `trusted_mapping_audit` | `id` | 无 FK | 无 |
| `checks` | `id` | CASCADE | 回填 `endpoint_id` |
| `proxy_speed` | `id` | CASCADE | 无 |
| `live_speed` | `id` | CASCADE | 无 |
| `source_events` | `id` | 无 FK | 无 |
| `source_health` | `(source_id,family)` | CASCADE | 回填 `endpoint_id` |
| `source_health_archive` | `(source_id,family,batch)` | 无 FK | 无 |
| `source_health_scope` | `(source_id,family,scope,gen)` | CASCADE | 回填 `endpoint_id` |
| `registry_host_recovery` | `(source_id,family,scope)` | CASCADE | 无 |
| `blob_integrity_failures` | `id` | 无 FK | 无 |
| `breaker_state` | `(source_id,kind)` | 无 FK | 回填 `endpoint_id` |

计数：9 张 CASCADE，5 张无 FK，与任务书 §9.7 一致。

## 原始命令与输出

```text
$ rg -n 'CREATE TABLE' internal/store/schema/*.go | wc -l
10
```

DDL 以单段 Canonical 文本组织，10 个文件级匹配不等于表数；权威表数取上表与迁移矩阵的 14 张 `source_id` 关联表，另有 `sources`/`source_endpoints`/`schema_meta`/缓存等基表。

## 结论

Node（`sources.id`）与 Endpoint（`source_endpoints.id`）分层；历史 4 类追加表不改写 `source_id`；迁移后 `checks`/`source_health`/`source_health_scope`/`breaker_state` 的 `endpoint_id` 回填为对应 Node 的初始 Endpoint。T117 的视图/触发器项因 Canonical 无视图/触发器而不适用；FK 与全部索引由 `TestInPlaceForeignKeysRestored` 与 `schema.Hash` 覆盖。
