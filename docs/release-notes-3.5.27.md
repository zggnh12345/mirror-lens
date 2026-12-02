# Mirror Lens 3.5.27 发布说明（本地实施中，未发布）

**版本：** 3.5.27
**程序版本：** `internal/version/version.go` 为唯一权威来源，已设为 `3.5.27`。
**Schema：** CanonicalSchemaHash `75687cb9ab847d2303df59e373a5c6bdd3a27cf726ea71b5b7936b6494a47814`；提供 3.4.6/3.5.4/3.5.5/3.5.7/3.5.11/3.5.14/3.5.26 → 3.5.27 同库原地单事务迁移 + `VACUUM INTO` 备份。
**发布状态：** 分支 `feat/3.5.27-impl`，HEAD `af2ae52`；**未推 main、未打 Tag、未创建 Release、未部署生产**。

## 本版本变化

- Node/Endpoint 分层：新增 `source_endpoints`、Endpoint 独立 ID/代次/健康/探测；`sources` 保持 Node 身份与历史 `source_id`。
- 单 Node 单票：Round 以 Node 为成员，重复注册拒绝；多 Endpoint 不增加分母/票数。
- 迁移：同库原地 `BEGIN IMMEDIATE` 单事务完成 DDL、复制、Endpoint 回填、索引与 `schema_meta`；迁移前 `VACUUM INTO` 一致性备份，失败回滚旧版；真实进程 SIGKILL 后可恢复。
- Gateway：Node 内 Endpoint 选择 & 故障切换；Endpoint 级 Realm/token/凭据隔离；IPv6 Realm origin 保留方括号并兼容旧无方括号持久值。
- API/Web：Endpoint CRUD、逐 Endpoint 状态/诊断、人工合并向导；不自动合并 Node。
- 安全：Bearer Challenge 白名单 fail-closed；跨 Host 重定向剥离认证；TLS 固定/SNI/拨号校验保持。

## 升级说明

1. 停服务，确认旧库无未合并 `-wal`/`-shm`。
2. `db-migrate migrate --db <库> --baseline <旧版本>`；工具先生成 `<db>.backup-<unix>`，再执行单事务迁移。
3. 迁移后 `db-migrate verify --db <库>`，并保留 `secret.key`/`registry_creds.enc` 与库同一备份单元。
4. 回退：停止服务，恢复迁移前备份库及配对密钥文件；不得把新库与旧 key 拼接。

## 验证状态

- G4 全仓 build/vet/test/race：PASS（`docs/evidence/3.5.27/g4/`）。
- G5 隔离双 Realm + 真实 Docker Hub 双 Endpoint 故障回退：PASS（`g5/`）。
- G6 性能：PASS（`docs/3.5.27-performance-report.md` §5）。
- G3 独立复核：见 `docs/3.5.27-independent-review.md`（以该文件最终结论为准）。
- T01–T120：PASS 83 / COVERED 37 / N/A 0 / UNVERIFIED 0；COVERED 缺口在台账末尾逐条列明。

## 已知限制

- T118 真实 `tx.Commit()` 返回错误分支未单独注入（预提交失败已覆盖）。
- T27 多 Endpoint 场景“新 Endpoint 健康为空”未单独构造（Stage A 单 Endpoint 行为等价）。
- 缓存 key 的 Endpoint 维度无专项测试（T70/T71 COVERED）；现有故障隔离/digest 测试通过。
- 生产部署、生产数据库迁移、Tag/Release 均未执行。
