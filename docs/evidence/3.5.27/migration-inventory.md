# 迁移清单（3.5.27 当前实现）

- 证据编号：G7-MIGRATION-INVENTORY-20261202
- 来源：`cmd/db-migrate/migrate_inplace.go`、`cmd/db-migrate/main.go`、`cmd/db-migrate/*_test.go`
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时点代码 HEAD：`af2ae52`（历史；最终发布提交 `0f5aad1`）
- 生成时间：2026-12-02T11:10Z
- 复核人：主控
- 结论：单一原地事务迁移模型，含一致性备份与进程级恢复证据。

## 支持基线

`3.4.6`、`3.5.4`、`3.5.5`、`3.5.7`、`3.5.11`、`3.5.14`、`3.5.26` → `3.5.27`。
`db-migrate migrate --db <库> --baseline <旧版本>`；不接受 `--out` 新库 staging 发布（`migrate_inplace.go:64-66`）。

## 执行步骤（原始顺序）

1. `createConsistentBackup`：目标库名 `<db>.backup-<unix>`，执行 `VACUUM INTO`，校验 backup integrity 与旧结构指纹（`migrate_inplace.go:375-394`）。
2. 事务外 `PRAGMA foreign_keys=OFF` 并确认（`:163-169`）。
3. 唯一 `_txlock=immediate` 连接 + `db.Begin()`（`:171-176`），打印 `step: begin immediate`。
4. 事务内：旧表改名 → Canonical DDL → 逐表复制 → `source_endpoints` 初始 Endpoint → `checks`/`source_health`/`source_health_scope`/`breaker_state` 回填 `endpoint_id` → 索引/序列 → 提交前 `schema.Hash` 校验（`:248-333`）。
5. 唯一 `tx.Commit()`（`:182`）；失败 `Rollback`。
6. 提交后只读重开，`schema.Verify`；恢复 `foreign_keys=ON`（`:188-213`）。

## 原始证据

```text
真实 3.5.26 库（4 Node、8 checks）迁移：
ok=true
backup copy.db.backup-1796185438
schema_hash=75687cb9…
verify: ok schema_version=3.5.27 baseline=3.5.26 hash=75687cb9…
integrity_check=ok
foreign_key_check=[]
mlold_*=0
sources 4→4, checks 8→8, source_endpoints 4, source_realm_policy 3
backup: schema_version=3.5.26, hash=bfc7f2f9…, checks=8
EXIT=0
```

来源：`3.5.27-evidence/G1-20261201/G1-TEST-EXECUTION-EVIDENCE.md:258`（实跑记录）；本仓库复算见 `transaction-boundary-audit.md`。

## 测试

- `TestMigrate3526To3527EndToEnd`：结构指纹预检、全链迁移、源库不变、verify、数据/端口/序列高水位保真。
- `TestInPlaceMigrationSingleTransaction` / `TestInPlaceFailureRollsBackOriginal` / `TestInPlaceForeignKeysRestored`。
- `TestT119_InPlaceProcessKill`：真实二进制在 `step: begin immediate` 后被杀，重开 integrity=ok、结构仍 3.5.26、行数完整、备份存在、重跑成功。日志 `g4/t119-af2ae52.log`。
- `go test ./cmd/db-migrate -count=1`：`ok ... 33.598s`（`g4/g4-dbmigrate-1b2ba6c.log`）。

退出码：以上命令 0；T119 `PASS`。

## 历史说明

staging 新库 + `os.Link` 发布是 3.5.27 早期实现，已被 `70ba900` 起的同库原地单事务取代；早期 T117“N/A”结论不再适用，T117 现以原地重建 + FK/索引校验通过。
