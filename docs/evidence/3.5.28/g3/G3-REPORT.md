# G3 独立审查报告 — Mirror Lens 3.5.28 FINAL

- 审查者：独立 Reviewer（未参与本轮任何实施）
- 审查时间：2026-12-09（CST）
- 审查对象 HEAD：`5d20d037e77d6005c3a0c878f036f2898587c3fb`
- 绑定代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 工作树：`git status --porcelain` 仅 `?? docs/evidence/3.5.28/g3/logs/`；生产代码/测试/既有 docs 0 改动（本轮报告为新增 untracked）
- 总体结论：**G3_FAIL**（证据文档存在两处指向不存在测试的引用；代码 finding 层面 6/6 P1 均可关闭，§3.9 与 R29 实质通过）

> 结论口径：本报告的 FAIL 仅指向“关闭包/裁决文档的证据真实性”，不是代码缺陷。修复 DOC-01/DOC-02 后可重发生效，无需改代码。

## 0. 身份与环境核验

```
$ git rev-parse HEAD
5d20d037e77d6005c3a0c878f036f2898587c3fb
$ git diff --name-only 22c22050be17b6ac9b8fcdb5080cc039d7592e93..HEAD -- . ':(exclude)docs' | wc -l
0
```
原始输出：`docs/evidence/3.5.28/g3/logs/g4-identity.log`

- `22c2205..HEAD` 非 docs 差异 0 行，符合 docs-only 提交。
- `22c2205..HEAD` 的 docs 变更：`test-manifest-3.5.28.txt` + 本目录 3 份裁决/关闭包。
- 环境已显式 export：`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`、`GOTOOLCHAIN=local`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`CGO_ENABLED=0`、`TMPDIR=/tmp`；`go version go1.27.3 linux/amd64`。
- 说明：主控在审查期间曾于同工作树做短窗变异（删 `DeleteRealmPolicy` 失效调用）并已还原。本报告以 17:34 之后（窗口后）的 `internal/store` 具名重跑与 `-race` 补跑为准（均 rc=0）；窗口前的 `gofmt/vet/build/九包` 也均 rc=0。formal race 的 rc=2 属 ENV-01（`CGO_ENABLED=0` 与 `-race` 冲突），与变异无关。工作树最终无 tracked 改动。

## 1. 六项 P1 逐项 verdict

| Finding | verdict | 实现路径（file:line） | 具名测试（file:line） | 本轮实跑 |
|---|---|---|---|---|
| EP-P1-07 | **PASS** | `internal/api/api.go:986-1005` PATCH 以 `ActiveEndpointOrigins(id)` 全集合判幂等；地址不在集合即 400 `endpoint_change_requires_endpoints_api` | `internal/api/r29_ep_p1_07_test.go:11`（非首选但活动地址幂等 200/false 且集合不变）；`internal/api/ep_p0_02_test.go:56`（改址 400 且集合/base_url 不变） | `g4-07-named-api` rc=0，9 PASS；`g4-04` 全包 rc=0 |
| G0-REALM-P1-03 | **PASS** | `internal/store/policy.go:385` `beginImmediate`；`:434-458` `endpointPlainOrigin` 只取唯一活跃 Endpoint 的 Origin，多活跃即拒绝 HTTP Realm；`:415` 仍失效 caps/health/recovery | `internal/store/p1_closure_test.go:46`（base_url 被改成 http、Endpoint 仍 https 时必须拒绝；Endpoint 本身 http 且 Realm 全等时放行） | `g4-06-named-store` rc=0；变异 M2 rc=1，还原 rc=0 |
| G0-REALM-P1-04 | **PASS** | `internal/store/policy.go:936-965` `DeleteRealmPolicy`：`beginImmediate` + `invalidateRealmVerdictsConn`（caps→Unknown、删 scoped health、recovery→initial）+ 事件；`:960-962` 为失效调用点 | `internal/store/p1_closure_test.go:76`（删除后 caps 必须是 Unknown/mode 空、scoped health 0、recovery 非 ready） | `g4-06-named-store` rc=0；变异 M3 rc=1，还原 rc=0 |
| SN-05 | **PASS** | `internal/store/host.go:242` 读取旧行 `tls_server_name`；`:290` INSERT 新 Endpoint 复用 `old.sni`；旧行退役保留 | `internal/store/p1_closure_test.go:10`（改址后新行 SNI 保持 `sni.sn05.example`，旧行退役 1 条） | `g4-06-named-store` rc=0；变异 M1 rc=1，还原 rc=0 |
| OB-02 | **PASS（代码/测试）；证据引用有缺陷 DOC-01** | `internal/gateway/gateway.go:719` 签名 `_ bool` 忽略 blob 预判；`:729-841` 每跳按 from/to Origin、`PolicySnapshot`、`trust` 表分类；`:704` `isBlobPlan` 仅旧夹具 | `internal/gateway/redirect_policy_test.go:258` `TestOpenUpstreamCDN302`（ledger 具名，allow 路径）；`:208` `TestRedirectCDN302FixtureFailsClosed`（IP 目标 fail-closed 的真实 http.Client 链） | `g4-08-named-gateway` rc=0，11 PASS；`g3-ob02-failclosed-tests` rc=0，3 PASS |
| G0-CANCEL-01 | **PASS** | `internal/gateway/gateway.go:938` 入口 `ctx.Err()`；`:947/964/995` 三出口先 `errors.Is(Canceled/DeadlineExceeded)` 原样返回且不计数；`:950/959/967/990/998` 两阶段前 `ctx.Err()` | `internal/gateway/r29_cancel_test.go:100-175` 五个取消用例；`internal/gateway/gw01_policy_target_test.go:82`；断言原对象相等、`AuthPolicyMissing` 增量 0、resolve/target 次数精确 | `g4-08-named-gateway` rc=0，11 PASS |

**六项 P1 结论：6/6 可升级为 CLOSED。** 其中 OB-02 的 finding 本身有代码 + 可复现测试支撑，但关闭包多引了一个不存在的测试名（见 DOC-01），属证据记录缺陷，不改变 finding 判定。

## 2. §3.9 迁移镜像不变式

| 检查点 | 结论 | 证据 |
|---|---|---|
| 同一事务内规范化 `sources.base_url` | PASS | `cmd/db-migrate/migrate_inplace.go:823` 在 `backfillEndpointsTx` 生成 Endpoint 后执行 `UPDATE sources SET base_url=?`；失败即整事务回滚 |
| 用重算内容 hash 而非标 `Mutated` | PASS | `migrate_inplace.go:339` 在回填后调用 `refreshTableContentHashTx`；`:1227-1242` 用 `EquivCols` 重算并写回 `ContentHash`；`verifyDataTx`（`:1242-1260`）仍校验行数/内容 hash 漂移 |
| 迁移后逐行镜像 | PASS | `cmd/db-migrate/main_3526_test.go:79` `TestMigrate3526To3527EndToEnd`，`:123-131` 断言 `base_url=...:443` 且 `sources.base_url<>source_endpoints.origin` 计数 0；`cmd/db-migrate/ep_p2_03_test.go:53-120` 断言拒绝用例不改写、合法用例 `base_url==origin` |
| 实跑 | rc=0 | `g4-09-named-dbmigrate` rc=0，15 PASS（含 `TestMigrate3526To3527EndToEnd`、`TestMigrate355Fidelity`、2 条 `TestEP_P2_03_*`）；日志 `logs/g4-09-named-dbmigrate.log` |

**§3.9 实质结论：PASS。** 但裁决书 `OWNER-ADJUDICATION-3.9.md:28` 引用的 `TestMigrate3526PreservesEndpointIdentity` 在最终 SHA 不存在，实际测试名为 `TestMigrate3526To3527EndToEnd`（见 DOC-02）。

## 3. R29 双链裁决复核

| 检查点 | 结论 | 证据 |
|---|---|---|
| A 链唯一发布规范、B 链历史草案的事实基础 | PASS | `git show -s`：A=`926f190a...`（2026-12-08 13:08:57 +0800，`OWNER_SPEC_FROZEN` 系提交）、B=`a8bd64a4...`（2026-12-08 08:15:57 +0000）；`git merge-base --is-ancestor` 双向 rc=1；blob `1272ab8e...`/`1110feef...` 均存在（`git cat-file -e` rc=0） |
| 无 `v2auth→gateway` 反向依赖 | PASS | `grep -rn 'internal/gateway' internal/v2auth/` → NONE；`internal/gateway` 单向 import `internal/v2auth` |
| 未采纳 B 的 C1→C2 包迁移 | PASS（差异已登记） | 载体仍在 `internal/v2auth/redirect_state.go:30/92/107`；`internal/gateway/redirectstate.go` 不存在 |
| 不存在仅因 B 链放宽的安全分支 | PASS（静态核对） | 重定向决策只依赖 `PolicySnapshot`、`RedirectTargetClass`、`redirecttrust.Table`（`gateway.go:719-841`）；未发现链选择开关或 “B 链” 条件分支；候选源跨 Origin 仍拒绝（`gateway.go:831-841`），官方跨 Origin 仍需 trust allowlist |

**R29 结论：PASS。** 未发现因 B 链存在的隐藏放宽；B 独有的包位置迁移确实未采纳，与本候选实际布局一致。

## 4. 81 项台账核对

- 分母基准 `G2-FINDINGS-MATRIX.md`：按 `## P0（7）/## P1（49）/## P2（25）` 分段解析 = **7/49/25 = 81**，ID 唯一 81。
- 拟议台账 `81-FINAL-LEDGER-PROPOSED.csv`：81 行，ID 集合与 matrix **完全一致**（missing=[]，extra=[]）。
- 字面 disposition：`ACCEPTED=64 / CLOSED=9 / CLOSED_PENDING_G3=6 / DEFERRED_BY_OWNER_SCOPE=2`，合计 81。
- 6 项 `CLOSED_PENDING_G3`：`EP-P1-07`、`G0-REALM-P1-03`、`G0-REALM-P1-04`、`SN-05`、`OB-02`、`G0-CANCEL-01` —— 本轮逐项读代码 + 读断言 + 实跑，**均可升级为 CLOSED**。
- 2 项 `DEFERRED_BY_OWNER_SCOPE`：`P2-4`、`P2-6`。与代码/裁决一致：`internal/config` 无 FakeIP 配置键（`grep -rni 'fakeip' internal/config` 空）；Endpoint 写入口仍拒绝 FakeIP 字面量（`internal/store/endpoints.go:179-192`、`internal/store/host.go:211`）；G2 matrix `:101/:103` 标注所有者范围外、不得转 CLOSED。
- **计数异常/语义缺口：R-10**。台账 `:75` 为 `ACCEPTED` 但 note=`PARTIAL_PENDING_REVIEW`；关闭包 `:34` 写“随 P2-6 一并延期”；G2 matrix `:96` 仍为 `PARTIAL_PENDING_REVIEW`。三处状态口径不一致（DOC-03）。

### 最终分布（两种口径必须由主控择一登记）

| 口径 | CLOSED | PARTIAL | DEFERRED | 合计 |
|---|---:|---:|---:|---:|
| 台账字面（ACCEPTED 当作“已接受”，note 才是真实状态） | 63+9=72（尚未计 6 项 pending） | 1（R-10） | 2 | 81（含 6 pending 未升级） |
| 本轮复核后（6 项 pending 升级，R-10 维持 PARTIAL） | **78** | **1** | **2** | **81** |
| 若按关闭包 §3 把 R-10 并入延期 | **78** | 0 | **3**（P2-4/P2-6/R-10） | **81** |

严重度分布保持 **7 P0 / 49 P1 / 25 P2 = 81**，未因本轮复核改变。

## 5. Overclaim / 证据完整性检查

| ID | 严重度 | 事实 | 证据 |
|---|---|---|---|
| DOC-01 | **阻断（文档）** | 关闭包声称存在 `TestOpenUpstreamRejectsNonAllowlistedRedirectTarget`，但全仓库无此测试函数；该字符串只出现在关闭包提交 `5d20d03` 中。真实的 fail-closed 用例是 `TestRedirectCDN302FixtureFailsClosed`（`internal/gateway/redirect_policy_test.go:208`），已由本轮实跑通过。 | `G3-CLOSURE-PACKET.md:26`；`grep -rn 'TestOpenUpstreamRejectsNonAllowlistedRedirectTarget' --include='*.go' .` 无结果；`git log --all -S ...` 仅 `5d20d03`；`logs/g3-ob02-failclosed-tests.log` rc=0 |
| DOC-02 | **阻断（文档）** | §3.9 裁决引用 `TestMigrate3526PreservesEndpointIdentity`，最终 SHA 无此函数；实际为 `TestMigrate3526To3527EndToEnd`（`cmd/db-migrate/main_3526_test.go:79`，镜像断言在 `:123-131`）。 | `OWNER-ADJUDICATION-3.9.md:28`；`grep -rn 'TestMigrate3526PreservesEndpointIdentity' --include='*.go' .` → NOT_FOUND；`logs/g4-09-named-dbmigrate.log` 中该真实测试 PASS |
| DOC-03 | 非阻断（P2 口径） | R-10 状态三处不一致（见上）。若把 `ACCEPTED` 读成 CLOSED，则会把一个 `PARTIAL_PENDING_REVIEW` 项写成关闭，属状态 overclaim 风险。 | `81-FINAL-LEDGER-PROPOSED.csv:75`；`G3-CLOSURE-PACKET.md:34`；`G2-FINDINGS-MATRIX.md:96` |
| DOC-04 | 非阻断（清单完整性） | 199 条具名清单未包含 OB-02 的两条 gateway 测试（`TestOpenUpstreamCDN302`、`TestRedirectCDN302FixtureFailsClosed`）；HEAD 仅向清单追加了 3 条 store 测试。 | `awk -F'\t'` 数据行=199；`grep -c TestOpenUpstreamCDN302 test-manifest-3.5.28.txt` = 0；`grep -c TestRedirectCDN302FixtureFailsClosed` = 0 |
| DOC-05 | 观察（非阻断） | `endpointPlainOrigin` 只统计 `enabled=1` 的活跃 Endpoint，因此“多 Endpoint 一律拒绝 HTTP Realm”的措辞在“一启用 + 一停用”时不精确；停用 Endpoint 不参与回源，未发现安全放宽，但建议收紧表述或补一条多启用 Endpoint 的具名测试。 | `internal/store/policy.go:434-458` |

未发现关闭包把“测试通过”写成“finding 关闭”以外的实质伪造；六项 P1 的代码与测试均可复现。未发现把 P2 延期写成 CLOSED（P2-4/P2-6 仍为 DEFERRED）；但 R-10 的口径需修正。未发现把窄范围复核写成全量 PASS 的表述。

## 6. 阻断项与未验证项

**阻断项（仅证据文档，均可通过改文档消除）：**
1. **DOC-01**：`G3-CLOSURE-PACKET.md:26` 引用不存在测试。应改为 `TestOpenUpstreamCDN302` + `TestRedirectCDN302FixtureFailsClosed`。
2. **DOC-02**：`OWNER-ADJUDICATION-3.9.md:28` 引用不存在测试。应改为 `TestMigrate3526To3527EndToEnd`。

**未验证/不再扩大范围：**
- 未对 P2-4/P2-6 实现功能（所有者范围裁决），仅核对“无生产 FakeIP 配置键 + 写入口仍有守卫”。
- 未对 B 链文档逐字做全量 diff；仅核验其权威判定所依赖的 commit/blob/祖先关系，以及当前代码无 B 专属放宽。
- 未对 `internal/gateway` 全量并发路径做形式化证明；以 `-race` 四包补跑（CGO=1）通过作为并发证据。

## 7. 反向变异实验（工作树已还原）

| 变异 | 改动 | 变异后测试 | 还原后 | 日志 |
|---|---|---|---|---|
| M1 SN-05 | `internal/store/host.go:290` `old.sni` → `""` | `TestSN05_AddressChangePreservesSNI` **FAIL rc=1** | **PASS rc=0** | `logs/mutation-SN05-mutated.log` / `-restored.log` / `.diff` |
| M2 REALM-P1-03 | `internal/store/policy.go:434-437` 改为从 `sources.base_url` 取 Origin | `TestREALM_P1_03_HTTPRealmUsesEndpointOrigin` **FAIL rc=1** | **PASS rc=0** | `logs/mutation-REALM-P1-03-*` |
| M3 REALM-P1-04 (helper) | `internal/store/policy.go:460` `invalidateRealmVerdictsConn` 首行 `return nil`（同时命中 Set/Delete 共用路径，Delete 调用点 `:960`） | `TestREALM_P1_04_DeleteInvalidatesVerdicts` **FAIL rc=1**（caps 仍 Supported） | **PASS rc=0** | `logs/mutation-REALM-P1-04-*` |
| M3b REALM-P1-04 (Delete call，主控 redo 等价) | `sed -i '960,962d' internal/store/policy.go`，diff 精确删除 `DeleteRealmPolicy` 内 `invalidateRealmVerdictsConn` 三行 | `TestREALM_P1_04_DeleteInvalidatesVerdicts` **FAIL rc=1**；`p1_closure_test.go:113: 删除后 caps 未失效: status="Supported" mode="native"` | **PASS rc=0** | `logs/mutation-REALM-P1-04-delete-call-redo.log` |

- 每次变异后均以 `git diff --name-only -- <file>` 确认还原为空；最终 `git status` 仅本目录 logs 为 untracked。
- 主控另有 `M3-MUTATION-REDO.md`；本轮已亲自复跑其等价命令（M3b），diff 确认精确删除 `policy.go:960-962` 的 Delete 失效调用，且测试从 FAIL 转 PASS，证明变异真正命中 `DeleteRealmPolicy` 而非仅 `SetRealmPolicy`。

## 8. 总结

- 代码 finding：**六项 P1 全部可关闭**；§3.9、R29 实质通过；81 项分母/ID/严重度一致。
- 证据文档：**2 处阻断性错引 + 1 处 R-10 状态口径不一致 + 1 处清单遗漏**。
- 总体：**G3_FAIL**（仅证据文档）。修正 DOC-01/DOC-02、登记 R-10 口径后，可重发 G3_PASS，无需改代码。
