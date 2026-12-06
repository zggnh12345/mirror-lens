# EP-BATCH 决策裁定（3.5.28 G2 阶段3）

- 基线：`96753a43601f30251e076709de4054a60cb05041`
- 双顾问：`deleg_a2555738`，报告 `EP-BATCH-A.md` / `EP-BATCH-B.md`，SHA-256 `c4efb1e7…` / `488b0e70…`
- 两份意见一致确认六项核心缺口，B 另指出自动 preferred、保留状态未实现、响应形状未冻结。

## 裁定

1. `EndpointUpdate` 增加显式 `enabled` / `preferred` JSON boolean；API 用原始 JSON 校验必须显式提交，未知字段 400。
2. 批量写入在 `BEGIN IMMEDIATE` 内校验：preferred 必须 enabled、最终最多一个 preferred；保留行仅在实际状态/SNI 变化时 bump 一次 gen，无变化不 bump。
3. 新 Endpoint 的 Realm 初始化改为共享 helper：Host 集合来自 `source_host_caps` 全部行（含 disabled）；继承只取当前 preferred Endpoint 的同 Host 策略，缺策略时不回退其它 Endpoint；无继承走 `v2auth.DefaultRealmsFor` + MCR 特例 + EP-006 BaseURL primary/extra；仍无策略则 `realm_policy_missing` 整笔回滚；继承保留源 `policy_gen`，默认行 gen=1。
4. `BatchUpdateEndpoints` 返回 `EndpointBatchResult`：`endpoints`、`retired_endpoint_ids`、`routable`、`base_url_mirror`、`policy_initialization`；API PUT/GET 返回这些派生字段，不再由前端推导。
5. `endpointErrStatus` 映射新错误为 400，`realm_preferred_conflict` 为 500。

## 具名测试

- `TestEP_BATCH_ExplicitStateSinglePreferred`
- `TestEP_BATCH_StateChangeBumpsGenOnce`
- `TestEP_BATCH_ResultDerivedFields`
- 迁移既有 `TestEP_P1_08_*` 到显式 boolean 与新结果结构

## 未闭合

- 本批不把 finding 写成 `CLOSED`，状态仍 `FIXED_PENDING_REVIEW`；须 G3 独立复核。
- 未改 UI 批量提交路径；未把 AddEndpoint/AddSource 完全并入同一 Realm helper（EP-TX 已改 AddSource 走 caps 派生，但与本 helper 尚未物理共用）；如实列为 residual。
- 完整六表失败注入、API 原始 JSON 显式 boolean 的专项 HTTP 测试未在本批追加；本批具名测试覆盖 Store 契约与包级回归。
