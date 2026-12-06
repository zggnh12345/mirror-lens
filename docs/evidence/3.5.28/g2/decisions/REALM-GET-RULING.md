# REALM-GET 决策裁定（3.5.28 G2 阶段3）

- 基线：`96753a43601f30251e076709de4054a60cb05041`
- 双顾问：`deleg_9bceae35`，报告见 `REALM-GET-A.md`、`REALM-GET-B.md`（SHA-256 分别 `0e1a0f03…`、`6f53184e…`）
- 两项独立意见一致：GET 归属/退役旁路确认；HTTPS 端口存在跨版本裁定冲突。

## 裁定

1. **立即实施**：`GetEndpointRealmPolicy` 在读路径复用 `endpointRealmTarget` 归属/退役校验。GET 不开写事务，用 `*sql.DB`/`*sql.Conn` 共用的 `realmQueryRower` 接口；错误按现有映射返回（跨 Node 404、退役 409、Node 不存在 400）。
2. **BLOCKED，不自行改**：HTTPS Realm 的完整 Origin/端口语义。EP-006 已批准保留端口，但 3.5.24 冻结裁定②明确按 CanonicalHost 去端口；两位顾问均指出这是跨版本裁定冲突。按执行约束「发现新 DEC 冲突 BLOCKED，不得自行改变冻结规则」处理：本批不改 `v2auth.PolicySnapshot.Allows`，也不改 `store.normalizeRealm` 的端口归一化，仅登记冲突待所有者裁决。
3. 不把 GET 修复写成任何 finding `CLOSED`；状态仍 `FIXED_PENDING_REVIEW`，须 G3 独立复核。

## 证据

- 具名测试：`TestREALM_GET_CrossNodeRejected`、`TestREALM_P1_02_NoFanoutToRetired`（退役断言改为 `ErrRealmEndpointRetired`）。
- 门禁：`go test ./internal/store -run 'REALM_' -count=1` 全绿；全仓门禁在批次完成后另跑。
