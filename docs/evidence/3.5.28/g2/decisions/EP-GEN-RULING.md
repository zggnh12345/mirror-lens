# EP-GEN 决策裁定（3.5.28 G2 阶段3）

- 基线：`96753a43601f30251e076709de4054a60cb05041`
- 双顾问：`deleg_ced04328`，报告 `EP-GEN-A.md` / `EP-GEN-B.md`，SHA-256 `ac5bf3bc…` / `5ed0dcb9…`
- 两份意见一致：单项 setter 在状态未变化时仍 bump gen，违反 EP-007。

## 裁定

1. `SetEndpointPreferred`：同事务预读 `node_id/enabled/preferred`；禁用或退役返回 `ErrEndpointNotFound`；目标值未变化时不写、不 bump；真实 0→1/1→0 才清旧首选并 bump 目标，旧/新各一次。
2. `SetEndpointEnabled`：预读 `node_id/enabled/preferred/origin`；退役行启用返回 `ErrEndpointNotFound`；已处于目标状态且无需清 preferred 时不写、不 bump；真实翻转才单条 UPDATE bump 一次，停用仍同时清 preferred。
3. 不使用多语句拆分会造成两次 bump 的写法；`recomputeBaseURLConn`、COMMIT、缓存失效保持不变。
4. 未改动批量接口（EP-BATCH 已在同一事务内按实际变化 bump）。

## 具名测试

- `TestEP_GEN_PreferredIdempotent`
- `TestEP_GEN_EnabledIdempotent`
- 回归 `TestEndpointCRUD`、`TestSelectEndpointWithinNodeOnly`、`TestEP_P1_10_EnableRetiredRejected`

## 未闭合

- 不写成 `CLOSED`，仍 `FIXED_PENDING_REVIEW`，须 G3 独立复核。
- 遗留破损数据（同 Node 多个 preferred）不在本批自愈；不扩大授权。
