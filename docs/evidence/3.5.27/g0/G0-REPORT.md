# Mirror Lens 3.5.27 G0 全仓代码取证报告

- 阶段：G0 全仓代码事实取证（非修复、非设计冻结）
- 冻结基线：commit `1f72046f272b85e3551765f6a9647d6756d9ab18` / blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / code `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 基线核验：从远端对象重新核验三 SHA 全部一致，无 BLOCKED
- 取证方式：4 个独立只读 subagent + 独立 worktree（wt-g0-a-p0/a-rest/b/c），主控回到冻结代码与真实测试独立复核

## 1. 执行摘要

G0 对三线审查提出的 21 项问题（P0×3、P1×7、P2×11）逐项完成代码事实取证。结论：**成立 15 项、部分成立 6 项、不成立 0 项、证据不足 0 项**。所有问题均按"设计缺口 / 设计待冻结 / 测试缺口 / 迁移风险"分类，**没有一项被定性为 3.5.26 现行生产缺陷**——它们都是 3.5.27 目标模型与现有实现的差异，属 G1 待冻结输入。

## 2. 测试执行结果（真实）

- 命令：`go test ./internal/store/... ./internal/runner/... ./internal/api/... ./internal/probe/... ./internal/cache/... ./internal/gateway/...`（golang:1.27-alpine，go1.27.4 ≥ go.mod 1.27.3）
- 结果：`TEST_RC=0`，7 个包全部 ok：store 13.964s、store/schema 0.553s、runner 8.010s、api 15.812s、probe 0.736s、cache 0.022s、gateway 112.706s
- B 线额外用 `-overlay` 虚拟注入 4 个取证探针（不落 worktree 磁盘），主控用正确宿主路径重跑：`RC=0`，4 探针全 PASS。其中 B-02（register#2 覆盖 first→second）、B-03（双提交均 accepted/committed，fn calls=2）为**直接调用生产函数的直接验证**；B-01 的 `TestG0ForensicPrescreenShrinksDenominator` 是**生产函数组合探针**（直接调 `epochSnapshot` + 手工模拟调用方代次比较 + 手工构造票 + 调 `consensus`），**未执行完整 `Engine.Run()` 端到端链路**，其证据强度为「函数组合探针 + `runner.go:375-385` 静态调用点」，不得描述为端到端动态验证（详见 b.md B-01）。
- **未执行（不得扩大解释）**：`cmd/db-migrate` 的 Go 测试、`go test ./...` 全仓、`go vet ./...`、`-race` 全量、迁移进程被强制终止后的恢复测试、WAL 环境完整迁移演练，本轮均未执行。报告只能称「指定核心包测试通过」，不能延伸为「全仓测试与迁移实现全部验证通过」。
- 重要边界：**测试全绿不等于缺陷不存在**。G0 发现的多是尚未实现的设计，现有测试本就不覆盖；不得用"测试未失败"反推"无缺陷"。

## 3. 逐 P0 深挖结论

### A-F01（P0，成立，设计缺口）
`sources.base_url UNIQUE`（canonical.sql:59）与"一 Node 多 Endpoint"直接互斥。`store.AddSource` 用 `INSERT OR IGNORE` + `RowsAffected==0 → ErrExists`，`ByURL` 按 base_url 反查；同一 Origin 的 `https://host` 与 `https://host:443` 两种字符串都能入库且约束拦不住规范化等价。方案 A 必须删该 UNIQUE 并把地址迁到子表；方案 B 必须新增 Node 父表并裁定旧 `sources.id` 归属。均触发表重建与冲突中止分支。证据：`g0/a-p0.md`（含全仓 grep 关联入口）。

### A-F02（P0，成立，设计缺口+迁移风险）
9 张 `source_id` 表带 `ON DELETE CASCADE`（canonical.sql 权威逐表列出），`sourceDeleteSQL`（store.go:1245-1253）显式删 8 张。方案 B 若删旧 Source 行保存活 Endpoint，CASCADE 立即删除策略/健康/历史；M1 退役行若复用 `status='archived'`，保留期后被 `CleanupArchivedCandidates/Tx`（store.go:990/1083）删除同样触发级联。必须逐表给出"保留/改挂 node_id/改挂 endpoint_id/双列"迁移矩阵与 SQL 顺序。证据：`g0/a-p0.md`（逐表 + 真实实测）。

### A-F03（P0，成立，设计缺口）
`Store.ChangeEndpoint`（host.go:201）把"改地址"实现为破坏性身份替换：`UPDATE base_url, probe_at=0, status` + `DELETE source_realm_policy` + `DELETE checks` + 重置 caps，事务提交后回到 `coordinateSource` 做 invalidate 与 Round guard.commit。直接包装成 3.5.27 的 `UpdateEndpoint` 会清空整个 Node 的授权与历史，与"新增 Endpoint"语义相反。证据：`g0/a-p0.md`（完整调用链 API PATCH→Engine→Store→回到 coordinateSource）。

## 4. P1/P2 结论摘要

见 `g0/VERIFY-MATRIX.md`（21 项逐项锚点、结论、分类、证据）与四份分线取证报告（`g0/a-p0.md`、`g0/a-rest.md`、`g0/b.md`、`g0/c.md`）。

- B 线：成立 6（B-02/03/04/05/06/09）、部分成立 3（B-01/07/08）；其中 B-01/02/03 已由主控重跑 overlay 探针独立验证。
- C 线：成立 3（C-F01/03/04）、部分成立 1（C-F02）；补充 7 项（S-01~S-07）中 **5 条正向核验**（S-01 三种身份分离、S-02 缓存身份隔离、S-03 跨 Endpoint 污染防护、S-04 Realm/认证/凭据隔离、S-05 DNS rebinding/TLS 边界）确认 CODE_PROVEN 无缺口；S-06（X-ML-Source 语义）部分成立属 G1 待冻结观测项；S-07（路径规范化）未展开，证据不足、非本任务 C 线范围。

## 5. 补充风险（三线未覆盖）

- A-p0：8 条关联 P0 的风险
- A-rest：12 条迁移相关风险（**R-09 已提升为高优先级迁移身份不变量**：max(id) 重建序列破坏 AUTOINCREMENT 不复用语义、trusted_mapping_audit 有 ID 重用身份混淆风险、须 G1 冻结 `seq_new>=max(seq_old,max(id)_new)` 并补回归测试；其余 R-01 foreign_keys 事务内 no-op 且无 VerifyTx、R-02 提交前校验分散、R-03 无进程级崩溃恢复证据、R-05 非独占窗口、R-06 allowedSourceExtra 对未知列静默放行等优先；R-07 经核实无缺口）
- B：6 条并发/代次/Slot/Round/健康关联风险
- C：7 条（5 条正向核验无缺口 S-01~S-05 + S-06 X-ML-Source 部分成立 + S-07 路径规范化未展开/证据不足）

## 6. 缺陷分类原则

严格区分：目标设计与现有实现的差异 → 设计缺口/待冻结，**不称为生产 Bug**；只有现行语义下可被触发的错误才属生产代码缺陷（本轮未确认新增此类）；缺少对应断言的归测试缺口。所有证据不足项保留阻塞（本轮为 0）。

## 7. G0 验收结论

**G0 取证完成。** 强制验收条件逐项核对：

| 条件 | 状态 |
| --- | --- |
| 三 SHA 远端重新核验一致 | 通过 |
| 三线 21 项无遗漏逐项核验 | 通过（21/21） |
| 每项有代码锚点+调用链+分类+结论 | 通过 |
| 相关测试真实执行（非自造） | 通过（7 包全绿 + 4 探针重跑 PASS） |
| 设计缺口与生产缺陷分别登记 | 通过（本轮均非生产缺陷） |
| 证据不足项保留阻塞 | 通过（0 项，无掩盖） |
| 全程只读、未改代码/Schema/DB、未迁移/部署 | 通过（worktree 全干净） |

**G0 PASS。** 该结论仅表示"全仓代码事实取证完成且证据完整"，为 G1 设计冻结提供输入；**不代表 G1 通过，不构成 G2 授权，不改变生产部署门禁**。

## 8. 停止边界

未进入 G1 设计冻结、未授权 G2、未修改生产代码/Schema/数据库、未执行迁移、未部署、未发布。等待下一步指令。
