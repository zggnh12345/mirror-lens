# Mirror Lens 3.5.27 发布说明

**版本：** 3.5.27
**程序版本：** `internal/version/version.go` 为唯一权威来源，已设为 `3.5.27`。
**Schema：** CanonicalSchemaHash `75687cb9ab847d2303df59e373a5c6bdd3a27cf726ea71b5b7936b6494a47814`；提供 3.4.6/3.5.4/3.5.5/3.5.7/3.5.11/3.5.14/3.5.26 → 3.5.27 同库原地单事务迁移 + `VACUUM INTO` 备份。
**发布状态：** 已发布并部署到生产（gateway.example.net）。Git tag `v3.5.27` 与生产镜像指向发布提交 `0f5aad11cda67123a65c9308903eb5fce09ea913`；`main` 在其上仅追加发布后文档修正，不改变发布制品。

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

- G3 §14 26 项：PASS（26 PASS / 0 FAIL；1 项非阻塞已修复，见 `docs/3.5.27-independent-review.md` 二次独立复核节）。
- G4 全仓 build/vet/test/race、count=20、版本门禁与容器构建：PASS（`docs/evidence/3.5.27/g4/`）。
- G5 隔离双 Realm + 真实 Registry 双 Endpoint 故障回退：16.1 PASS；16.2 在最终发布镜像 `0f5aad1` 上用所有者自有 GHCR 完成，含缓存 hit/miss，PASS_WITH_BOUNDARY（`g5/final-ghcr.md`、`g5/final-ghcr-0f5aad1.log`）。
- G6 性能：PASS；在最终代码内容上重跑，4 副本 1.268 ms 对比 3.5.26 1.29 ms（-1.7%），原 +18% 旧数据已关闭（`docs/3.5.27-performance-report.md` §7）。
- T01–T120：PASS 120 / COVERED 0 / N/A 0 / UNVERIFIED 0；原 27 项 COVERED 已由具名测试或浏览器实机证据收敛。
- 发布状态：`RELEASE_READY=true`（已发布并部署）；Tag/Release/生产切换完成，Git 工作树干净。

## 已知限制

- G5 最终 16.2 在所有者自有 GHCR 上完成；故障通过停止 TCP 透传代理注入，DNS 走 fake-ip，不是 Registry 服务宕机或裸公网直连。
- 跨 Schema 升级必须先停服、备份、离线 `db-migrate migrate --baseline 3.5.26`、验证后再启动；不得只拉新镜像重启，也不得用 Watchtower 自动更新。
