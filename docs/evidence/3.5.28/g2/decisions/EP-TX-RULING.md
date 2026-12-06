# EP-TX 决策裁定（3.5.28 G2 阶段3）

- 基线：`96753a43601f30251e076709de4054a60cb05041`
- 双顾问：`deleg_d0b852fb`，报告 `EP-TX-A.md` / `EP-TX-B.md`，SHA-256 `b38b2451…` / `6974d913…`
- 两份独立意见一致：三项缺口均成立，建议同连接 `BEGIN IMMEDIATE`、Store 边界准入、caps-before-realm，且不改 schema/API/冻结文档。

## 裁定

1. AddSource 从普通 `s.db.Begin()` 改为 `beginImmediate(ctx, s.db)`，同一 `*sql.Conn` 贯穿所有写入，`COMMIT` 显式执行，失败即 `ROLLBACK`。
2. 初始与附加 Endpoint 在 `NormalizeEndpoint` 成功后调用 `CheckEndpointAdmission`，FakeIP4/FakeIP6 字面量 fail closed。`AllowPrivate` 不覆盖。
3. `source_host_caps` 写入前移到 Realm 之前；Realm 的 host 集合改为从该 Node 全部 caps host 读取，不再硬编码 docker.io/ghcr.io/RepoHost。
4. 零 Endpoint 兼容路径不写 `policy_change` 成功事件；有 Endpoint 才在同事务记录。
5. 共享 `setRealmPolicyOn` 的 Conn 变体，避免复制 SQL；`recordPolicyChangeOn` 复用既有语义。
6. 辅助方法 `upsertHostCapsConn` 已存在于 store.go，本批复用不重复定义。

## 具名测试

- `TestAddSourceRejectsFakeIPLiteral`
- `TestAddSourceUsesBeginImmediate`
- `TestAddSourceRealmHostsFromCaps`
- 既有 `TestAddSourceAdditionalEndpointRollback`、`TestAddSourceSeedsPolicyAndEvent`、`TestAddSourceRollsBackWhenPolicyInsertFails` 回归

## 未闭合

- 不把本批写成 finding `CLOSED`；仍 `FIXED_PENDING_REVIEW`，须独立复核。
- 顾问指出的共享 Realm 初始化 helper、六表失败注入测试未全做；如实保留为 residual，不借本批扩大闭合。
