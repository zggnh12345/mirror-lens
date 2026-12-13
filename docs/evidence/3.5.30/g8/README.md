# G8 实机降级读回（3.5.30 → 3.5.29，async-final 最终候选）

脚本：`/opt/data/cache/scratch/ml3530-g6slots/scripts/g8_downgrade_e2e.py`
二进制：`ab-bin-async-g6-final3`（3.5.30 候选，`code_digest.cand=4d288a…`）、同目录 `g6f-server-base`（3.5.29）。
- 二进制 SHA-256：见 `binary-identity.txt`（cand `5a3d4da9…`、base `1a327180…`），与 G6 campaign 的 `binary_sha256` 一致。

## 场景

1. 3.5.30 服务在隔离目录写入：blob A 完整下载（256MiB）；blob B 只下 96MiB 后断开，
   留下 `.part` + v2 双槽 meta（崩溃残留）。
2. 停 3.5.30 服务，复制数据目录，删除测试垫片非幂等写入的 `g6f-cand` 源行
   （生产 seed 对重复源幂等，垫片 `AddSource` 不是），缓存/恢复文件原样保留。
3. 3.5.29 在同一数据上启动。

## 结果

| 检查 | 结果 |
|---|---|
| 3.5.30 完整下载 A | 200，256MiB，SHA 一致（`cand_full_ok=true`） |
| 3.5.30 部分下载 B | 200，已写 100,663,296 B |
| 3.5.29 启动（3.5.27 schema + 3.5.30 数据） | 成功（`cand_stopped=true`、`base_started=true`） |
| 3.5.29 读缓存 A | 200，256MiB，SHA 一致 |
| 3.5.29 读 B（候选残留） | 200，256MiB，SHA 一致（整份重下） |
| 恢复命名空间 | 启动前后 258 项，逐项一致，未删除/未破坏 |

判定：`ok=true`。证据：`g8-downgrade-result.json`、`g8-downgrade.log`。

## 说明与残余风险

- 3.5.29 不认识 `blob-recovery-v1` 的 v2 meta，也不读它；残留文件保留，不影响服务。
- 测试垫片 `harness/formal/server-v4/main.go` 的 `AddSource` 非幂等（生产 `discover/seed.go` 幂等），
  故副本中移除了该源行；这是测试装置差异，不是产品缺陷。
- 未覆盖：降级时若有**正在下载**的连接（进程内）——必须先停服再换二进制；runbook 已要求停机。
- 未覆盖：多源/凭据差异的配置迁移；本测试只用单源。
- `legacy-final6-*` 为旧身份 `e1cd9ad1…` 证据，原样保留。
