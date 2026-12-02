# 事务边界审计（3.5.27）

- 证据编号：G7-TX-AUDIT-20261202
- 来源：HEAD `af2ae52`；`cmd/db-migrate`、`internal/store`
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时间：2026-12-02T10:50Z
- 执行命令/原始输出/退出码：见下方命令块，退出码 0
- 复核人：主控

## 原始命令与输出

```text
$ rg -l 'net/http|http\.NewRequest|http\.Client' internal/store --glob '*.go'
（无输出）
$ rg -l 'net/http|http\.NewRequest|http\.Client' cmd/db-migrate --glob '*.go'
（无输出）
$ rg -n 'BEGIN IMMEDIATE|BeginTx|\.Begin\(' internal --glob '*.go' | wc -l
56
```

退出码：0。

## 迁移事务

`cmd/db-migrate/migrate_inplace.go`：

- `createConsistentBackup`（:377）先 `VACUUM INTO`，校验 integrity 与结构指纹；
- 事务外 `PRAGMA foreign_keys=OFF`（:164），确认生效（:167）；
- 唯一 `db.Begin()`（:172）→ `migrateInTx` 完成旧表改名、Canonical DDL、复制、回填、序列重建、提交前校验；
- `tx.Commit()`（:182）失败时 `Rollback` 并恢复 `foreign_keys=ON`；
- 提交后关闭并只读重开，`schema.Verify`（:213）确认落盘。

## Store 侧

- 地址变更 `ChangeEndpoint`、合并 `merge.go`、删除/归档、探测提交等均在 `BEGIN IMMEDIATE`/单事务内完成；网络请求由 Gateway/Runner 在事务外发起。
- 探测结果写回按 `(source_id/endpoint_id, generation)` CAS；迟到结果拒绝（T41–T47、T110）。
- 无在 DB 事务内发起网络请求的 import/调用点（上方 rg 为空）。

## 验证

- `TestInPlaceMigrationSingleTransaction`：commit hook 时事务内 Canonical hash 完整，外部连接仍见 3.5.26。
- `TestInPlaceFailureRollsBackOriginal`：复制失败后原库仍 3.5.26、备份可用。
- `TestT119_InPlaceProcessKill`：真实进程在事务中 SIGKILL，重开 integrity=ok、结构仍 3.5.26，重跑成功。
- `go test ./cmd/db-migrate -count=1`：`ok ... 33.598s`。

## 结论

迁移与关键写路径满足“单事务 + 网络在事务外”的冻结边界；无跨事务半迁移路径。
