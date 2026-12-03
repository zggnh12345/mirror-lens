# T92 Host Ownership Matrix —— 实现修正版证据

- 日期：2026-12-02
- 原证据：`/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/HOST-OWNERSHIP-MATRIX.md`（14449 bytes，保留不动）
- 修正版：`/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/HOST-OWNERSHIP-MATRIX-v2.md`（14492 bytes）
- 代码内嵌副本：`internal/store/schema/t92_host_ownership_matrix.md`（14492 bytes）

## 为什么新增 v2

原矩阵记录的是 G1 冻结时的物理状态：`source_realm_policy` PK 仍为 `(source_id, host)`、`registry_host_recovery` 无 `endpoint_id`、健康/熔断表 PK 未含 `endpoint_id`。3.5.27 实现随后按设计冻结 §3/§5 修复了这些 DDL：

- `source_realm_policy` → `PRIMARY KEY(endpoint_id, host)`，`endpoint_id` FK CASCADE；
- `registry_host_recovery` → PK 含 `endpoint_id`；
- `checks` 去掉 `source_id` CASCADE，保留历史行。

因此原矩阵与新 Schema 已不一致。为避免改写历史证据，保留原文件，新增 v2 作为实现修正版，并让 `TestT92_EmbeddedMatrixMatchesEvidenceDoc` 对 v2 做逐字节校验。

## 验证

```text
=== RUN   TestT92_EmbeddedMatrixMatchesEvidenceDoc
    t92_host_ownership_test.go:340: embed 矩阵副本与证据文档字节一致（14492 bytes）
--- PASS: TestT92_EmbeddedMatrixMatchesEvidenceDoc (0.01s)
```

命令需同时挂载代码树与证据目录，否则测试按设计跳过外部比对：

```bash
docker run --rm \
  -v /vol1/1000/docker/hermes/data/cache/scratch/3.5.27-impl:/src \
  -v /vol1/1000/docker/hermes/data/cache/scratch/3.5.27-evidence:/opt/data/cache/scratch/3.5.27-evidence:ro \
  -w /src golang:1.27 \
  go test ./internal/store/schema -run TestT92_EmbeddedMatrixMatchesEvidenceDoc -count=1 -v
```

## 边界

- 原矩阵仍是 G1 评审时的历史快照，不删除、不改写。
- v2 只记录 3.5.27 实现后的矩阵结论；差异 D1/D2 已消除，D3 的说明与当前 DDL 一致。
