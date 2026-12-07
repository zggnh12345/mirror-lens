# U3 批 6–9 独立复核报告（B6-B9-REVIEW）

## 0. 结论

- **Verdict：PASS（P0=0 / P1=0 / P2=3）**。三项 P2 均为台账证据绑定/文字陈旧，不阻断代码结论与关闭动作。
- 核验范围：`G0-REALM-P2-05`、`G0-REALM-P2-02`、`G0-REALM-P2-03`、`G0-REALM-P2-04`、`G0-REALM-P2-06`、`EP-P1-05`（SetStatusWhy 部分修复）、`G0-REALM-P1-05`（AddEndpoint 复用统一 helper）。
- 代码/测试：9 项具名测试全 PASS；`go test ./... -count=1` RC=0（123s，全部包 ok）；复核人自建 6 项变异**全部 FAIL**，且失败断言逐项对应目标语义。
- **可关闭 6 项**：`G0-REALM-P2-02`、`G0-REALM-P2-03`、`G0-REALM-P2-04`、`G0-REALM-P2-05`、`G0-REALM-P2-06`、`G0-REALM-P1-05`。
- **不可关闭**：`EP-P1-05` 仍为 `PARTIAL_PENDING_REVIEW`（AddSource 统一 helper/`skipped_no_endpoint` 未做），其 SetStatusWhy 子修复已验证但不足以关闭整项。
- 关闭后计数应为 `FIXED_PENDING_REVIEW 48→42`、`CLOSED 15→21`，总数 81 不变；`PARTIAL_PENDING_REVIEW` 仍为 2（EP-P1-05、R-10）。

## 1. 冻结快照与只读纪律

- 复核对象：`/opt/data/cache/scratch/3.5.27-impl`，分支 `feat/3.5.28-g2`，**固定 `2da43984683348f468ae8464332619b958f3d323`**（tree `e17d953876905f9fa8948900916e6ff53a4f32cf`，`fix(3.5.28): U3 batch 9 shared realm init in AddEndpoint`）。开始时 `git status` 干净、HEAD 即该提交。
- 隔离方式：`git archive 2da4398` 导出到 `u3-review/snap-2da4398`；全部测试、变异在仓库外副本进行。原仓库未写入、未提交、未推送。
- 复核期间仓库 HEAD 被并发推进到 `55713d86cd74aa1fc5603fc9d114bac387cd102b`（`docs/evidence/3.5.28/g2/U3-BLOCKERS.md`，仅文档）。该提交**不是** `2da4398` 的祖先，按任务要求**未计入**本报告。
- 证据基线 SHA-256：`u3-audit/AUDIT-REALM-BATCH.md` = `22b8fda09e00b70e9ffb11f6508614501442a5718cdfaf480dd69046ee95a43a`；快照内 `G2-FINDINGS-MATRIX.md` = `9924aa2957d48572603d073f638d6b68daaa67b83dae1d830b387282258a27cc`；`G2-CURRENT-STATE.md` = `21614f8e8ef160492801c1c69aee3ae5a305c8abdd67bf8c396aabff7b070505`；`G2-LEDGER.md` = `7327e59a43c7c25a8c9fbd84fd3e2fa0ef7ab0bc596ccc76a17cfbd955f19d12`。
- 测试环境：`PATH=/opt/data/cache/tools/go/bin`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`GOTOOLCHAIN=local`、`TMPDIR=/tmp`；`go version` = `go1.27.3 linux/amd64`。归档副本无 `.git`，额外加 `GOFLAGS=-buildvcs=false`。

## 2. 核验①：diff 范围、状态与计数

四批提交的文件边界（均含 3 份台账文档）：

| 批次 | 提交 | 生产/测试文件 |
|---|---|---|
| B6 | `0add1cf` | `internal/store/{endpoint_batch,endpoints,host,hostcaps,merge,policy,store}.go` + 新增 `realm_p2_05_test.go` |
| B7 | `3dc2733` | `internal/store/{host,hostcaps,lifecycle_test,policy}.go`、`internal/api/{endpoints,policy}.go` + 新增 `realm_p2_02_04_06_test.go`、`api/realm_p2_02_test.go` |
| B8 | `7745572` | `internal/store/store.go` + 新增 `ep_p1_05_test.go` |
| B9 | `2da4398` | `internal/store/endpoints.go` + 新增 `realm_p1_05_test.go` |

- 无 Schema / `canonical.sql` / 配置 / 迁移文件变更；未删改既有测试断言（`lifecycle_test.go` 改为直接查持久行 + 断言 404，属适配新语义）。
- 机械重算快照内 `G2-FINDINGS-MATRIX.md` 81 行：`OPEN_G2=9`、`FIXED_PENDING_REVIEW=48`、`PARTIAL_PENDING_REVIEW=2`、`COVERED_BY_P0_POTENTIAL=7`、`CLOSED=15`，与 `G2-CURRENT-STATE.md` §2 总表及 10 行子系统表**逐项一致**（脚本与原始输出：`logs/B6-B9-ledger-check.log`，SHA-256 `ff240312a7b301d2f981cf136ecafd8a33d181ee79ff927cbed9492fc4031148`）。
- 7 个目标 ID 在矩阵与当前状态表的状态一致：5 个 Realm P2 与 `G0-REALM-P1-05` 为 `FIXED_PENDING_REVIEW`，`EP-P1-05` 为 `PARTIAL_PENDING_REVIEW`；`G0-REALM-P1-06` 仍 `OPEN_G2`，与残留实现一致。

关键代码事实（快照行号）：

- `endpoints.go:171/174` 定义唯一 SQL 谓词 `endpointActiveSQL`/`endpointActiveAliasSQL`；非测试 Go 文件中仅这两处内联 `instr(...,'#retired-')`，其余生产 SQL 均引用常量；`merge.go:384` 改用 `activeEndpointCountConn`，`dup` 查询亦带活动谓词。
- `policy.go:73/329` `Resolve`/`GetRealmPolicy` 增 `JOIN sources ... s.retired=0 AND s.status<>'archived'`；API `policy.go:70-74` 将 `ErrPolicyMissing` 映射 404。`policy.go:789` 与 `:837` 的 `ListRealmPolicies`/`ListPolicyHosts` 增 `s.retired=0`。
- `api/policy.go:104-122` `realmPolicyAuditDetail` 写 `endpoint=/host=/gen=/old=/new=`；PUT/PATCH/DELETE 三处调用均已接线，DELETE 前读取旧策略。
- `host.go:404-425` `withSourceLive` 改 `beginImmediate(ctx, s.db)` + `*sql.Conn`，`SetRepoHost` 全段无 `s.db.Begin()`/`tx.Exec(`；`hostcaps.go:164` 提供 `upsertHostCapsOn` 兼容 Conn。
- `store.go:995-1035` `SetStatusWhy` 改 `BEGIN IMMEDIATE` 共享连接，归档代次 bump 加 `endpointActiveSQL`；`endpoints.go:262` 删除内联 `INSERT ... SELECT`，改调 `initializeEndpointRealms`，helper 只取 preferred、缺默认返回 `ErrRealmPolicyMissing` 整笔回滚。

## 3. 核验②：具名测试与全量测试实跑

| 命令（快照目录内） | 结果 | 日志 SHA-256 |
|---|---|---|
| `go test ./internal/store -run '^(TestRealmP105…|TestEP_P1_05…|TestRealmP203…|TestRealmP204…|TestRealmP205…×3|TestRealmP206…)$' -count=1 -v` | 8/8 PASS（含 P203 两个子测试），RC=0 | `35c87be526f5923f5ceee15b25863c5abef3dd94fb8eb5f1510b882ccbb09f18` |
| `go test ./internal/api -run '^TestRealmP202AuditContainsEndpointHostGenOldNew$' -count=1 -v` | 1/1 PASS，RC=0 | `4256c7037bcc91032710f40302a9c55f5d393ec7c452eb5786b84d4b078b503e` |
| `go test ./... -count=1 -timeout 30m` | 全部包 `ok`，RC=0，ELAPSED=123s | `b7f51aaf7673fd9a3deda879c81e2a8ab92668f96196b2984f7d095cb3b5cdfc` |

未观察到 `G2-GATE-FLAKE-01`（`TestT52ReserveRCommitRace`）或 gateway 1s 阈值抖动；本次全量单轮通过，不外溢为稳定性门禁结论。

## 4. 核验③：复核人自建变异（6/6 必须 FAIL）

副本：`u3-review/mutants-b6b9/mut*`，由同一快照复制后各改一处；变异脚本 `mutate_b6b9.py`，原始日志在 `logs/B6-B9-mut*.log`。

| # | 变异 | 对应具名测试 | 关键失败断言 | RC | 日志 SHA-256 |
|---|---|---|---|---|---|
| 1 | `merge.go` 的 `activeEndpointCountConn` 改回 `SELECT count(*)` | `TestRealmP205MergeQuotaIgnoresTombstone` | `墓碑不应占用合并配额: merge: 保留方 node 1 的 Endpoint 数已达上限 16` | 1 | `3781eab97cc50f991ff05933861e5949ecba6ed3f5f9fee1f7fbe9cc7047e08d` |
| 2 | `GetRealmPolicy` 去掉 `s.retired=0/status<>'archived'` JOIN（不动 `Resolve`） | `TestRealmP203GetPolicyRejectsRetiredAndArchivedNode` | retired/archived 两个子测试均 `必须返回策略不存在，得到 <nil>` | 1 | `b8abd08c9c135b863e952611a379f55f1377e432403c72c54b15b871dda5c918` |
| 3 | `ListRealmPolicies` 去掉 `AND s.retired=0` | `TestRealmP206ListExcludesRetiredNode` | `退役节点必须从集合摘要排除: <nil> [{SourceID:1 …}]` | 1 | `afddb2a25485ca9bc2a9bf36d231b3fd8c0f488f44be69b866f39d10fc4d12fb` |
| 4 | `realmPolicyAuditDetail` 删除 `endpoint=` 字段 | `TestRealmP202AuditContainsEndpointHostGenOldNew` | `审计明细缺 "endpoint=1": "host=quay.io gen=2 …"` | 1 | `f62ebdee1c926d12164f715434cdd82d9158dc4e72ff5d16484362df73b2b54a` |
| 5 | `SetStatusWhy` 的 Realm bump 去掉 `endpointActiveSQL` | `TestEP_P1_05_SetStatusWhyUsesImmediateAndSkipsRetiredRealm` | `退役 Endpoint 的 Realm 代次不得被归档 bump，得到 2` | 1 | `712e991691e91b92224725325ad419c10152cf0e849c0a9de856d439e89e197c` |
| 6 | `AddEndpoint` 删除 `initializeEndpointRealms` 调用 | `TestRealmP105AddEndpointUsesSharedRealmInit` | `新 Endpoint 未继承 preferred 的 Realm: sql: no rows in result set` | 1 | `a9132be58453a87a6c03df5c903ce9bf86c0fda4eee1dae6e2ec129cfb50950c` |

六项失败均为断言失败而非编译/环境错误，证明对应测试对修复分支具有判别力。

## 5. 核验④：EP-P1-05 仍 PARTIAL 是否正确

**正确，保持 PARTIAL。** 代码事实：

- `internal/store/store.go:701` 仍是 `policySeedForSource(x.BaseURL, ph, true)` + `setRealmPolicyConn`，**未**调用 `initializeEndpointRealms`；`AddSource` 中无 `skipped_no_endpoint` 派生结果（`:707-712` 仅在 `endpointCount>0` 写成功事件）。这与 `R0.26:575/602` 的“统一 helper + 零 Endpoint 显式跳过”残留一致。
- 快照内生产代码调用 `initializeEndpointRealms` 的只有 `endpoint_batch.go:261`（批量入口）与 `endpoints.go:262`（AddEndpoint），后者正是 B9 的修复；不能替代 AddSource。
- 矩阵与当前状态表均把 `EP-P1-05` 标为 `PARTIAL_PENDING_REVIEW`、备注“AddSource helper 统一仍待裁决”，`G0-REALM-P1-06` 仍 `OPEN_G2`；台账没有提前关账。
- 因此 SetStatusWhy 的 `BEGIN IMMEDIATE` + 退役过滤虽已验证（变异 5 FAIL），但只能算子修复通过，不能把 `EP-P1-05` 升为 FIXED/CLOSED。

## 6. Findings（P2，不阻断）

1. **P2-R1：4 个修复提交锚点不在冻结快照祖先链上。** 矩阵/当前状态引用 `9814c6d`（P2-05）、`01a0161`（P2-02/03/04/06）、`67abd88`（EP-P1-05）、`d157550`（G0-REALM-P1-05）；`git merge-base --is-ancestor` 对 `2da4398` 均为否。已核对各引用与分支等价提交 `0add1cf`/`3dc2733`/`7745572`/`2da4398` 的 `git diff --stat -- internal/` **为空**，仅两份文档回填 SHA 不同，故不影响代码判定。建议把锚点改为分支提交或注明等价重放关系（与 B2-B4 报告 P2-01 同类）。
2. **P2-R2：`G2-CURRENT-STATE.md` §3 四行具名测试名写错。** 第 88–92 行写 `TestRealmP2002*`/`TestRealmP2003*`/`TestRealmP2004*`/`TestRealmP2006*`，实际测试名为 `TestRealmP202AuditContainsEndpointHostGenOldNew`、`TestRealmP203GetPolicyRejectsRetiredAndArchivedNode`、`TestRealmP204SetRepoHostUsesImmediate`、`TestRealmP206ListExcludesRetiredNode`（矩阵行名正确）。建议按实改名。
3. **P2-R3：台账头部聚合/基线文字陈旧。** `G2-FINDINGS-MATRIX.md:4` 仍写 `当前 CLOSED=8`，与同文件 81 行重算及当前状态表 `CLOSED=15` 冲突；`G2-CURRENT-STATE.md:6` 的“当前代码/测试快照”仍为 `e299109`，未包含 U3 批 6–9。建议改为 15 与 `2da4398`（或明确标注为历史时点）。

观察（非 finding）：`G2-LEDGER.md` 新增 U3-B6–B9 行按 44/43/42/41 倒序排列，不影响内容；本次未跑 `-race`、容器构建、真实验收，不外溢为发布结论。

## 7. 可关闭清单（前置：按治理流程修正上述 P2 台账文字）

| Finding | 代码/测试/变异 | 台账状态 | 判定 |
|---|---|---|---|
| `G0-REALM-P2-02` | PASS（审计字段 5 项齐备；变异 4 FAIL） | FIXED_PENDING_REVIEW | 可关闭 |
| `G0-REALM-P2-03` | PASS（retired/archived 均返回 ErrPolicyMissing→404；变异 2 FAIL） | FIXED_PENDING_REVIEW | 可关闭 |
| `G0-REALM-P2-04` | PASS（BEGIN IMMEDIATE 共享 Conn、静态守卫 + 调用实跑；相邻 ResetHostCaps 不在本项范围） | FIXED_PENDING_REVIEW | 可关闭 |
| `G0-REALM-P2-05` | PASS（唯一谓词/活动计数、merge 配额；变异 1 FAIL） | FIXED_PENDING_REVIEW | 可关闭 |
| `G0-REALM-P2-06` | PASS（集合摘要与 Host 汇总排除 retired Node；变异 3 FAIL） | FIXED_PENDING_REVIEW | 可关闭 |
| `G0-REALM-P1-05` | PASS（AddEndpoint 复用统一 helper、只继承 preferred、缺默认整笔回滚；变异 6 FAIL） | FIXED_PENDING_REVIEW | 可关闭 |
| `EP-P1-05` | SetStatusWhy 子项 PASS（变异 5 FAIL）；AddSource helper 未做 | PARTIAL_PENDING_REVIEW | **不可关闭** |

## 8. 限制与边界

- 仅复核 `2da4398` 的归档快照；`55713d8` 及任何后续改动、工作区并发改动均未纳入。
- 变异为本复核人在仓库外副本自造，不替代仓库内既有用例；全量测试为单轮 `-count=1`，未做竞态/性能门禁。
- 本报告不推进 DEC、不改仓库台账状态、不授权合并或发布。
报告正文 SHA-256（对本行之前全部字节，UTF-8）: 03669de13efbe5f0e14599c2c3f9f6c022f3aec646f4e2cccf496c7a6af4d88c
