# REVIEW-G3-A — Endpoint/Realm 批次独立复核（只读）

- 复核范围：REALM-GET、EP-TX、EP-BATCH、EP-GEN
- 代码基线：`6e17cb41d2e882b5446978c58778a09ab19e1d16`（HEAD）
- 任务书：`docs/3.5.28-gateway-fakeip-taskbook.md`，blob `ad3a97d9b51f2735044b4ff2266c7c5fbaeeca5b`，SHA-256 `f168d491eb2811c6e7f38908aeb22e55535fb19fefec4a7ef7f8674ac7adf6b8`
- Worktree：`/opt/data/cache/scratch/g3-review/line-a`，复核前后 `git status --short` 均为空
- 性质：只读复核。未修改、未提交、未推送；全部复现实验在独立副本 `../probe-a` 中完成
- 方法：逐提交读 diff + 全函数上下文；`go build ./...`、`go vet ./internal/store ./internal/api`、`go test ./internal/store ./internal/api -count=1`；针对可疑分支写临时探针测试（不入库）

## 1. 结论

| 批次 | 状态 | 说明 |
|---|---|---|
| REALM-GET | **PASS**（含 1 项 BLOCKED 残留） | 读路径归属/退役校验真实生效，错误映射与裁定一致；HTTPS Realm 端口语义按裁定保持 BLOCKED，未自行改码 |
| EP-TX | **PASS** | BEGIN IMMEDIATE 同 Conn、caps-before-realm、零 Endpoint 不写成功事件均已落地并有具名测试 |
| EP-BATCH | **CHANGES_REQUIRED** | 3 项 P1：preferred 迁移时 Realm 继承丢失；GET/PUT 契约不可往返；无 caps 时 fail-open |
| EP-GEN | **PASS** | preferred/enabled 单项 setter 幂等，真实变化才 bump 一次，测试可证 |
| **整体** | **CHANGES_REQUIRED** | 未关闭 P1 × 3，按任务书 §7.4 不得进入 G4 最终门禁 |

无 P0。FakeIP 字面量在 AddSource / AddEndpoint / BatchUpdate 三条生产写路径均 fail closed；未发现跨 Node 策略读取或 FakeIP 放行。

## 2. 逐项核对

| 要求 | 结论 | 证据 |
|---|---|---|
| REALM-GET：GET 复用归属/退役校验 | 落地 | `internal/store/endpoint_realm.go:32-34`，`realmQueryRower` 抽象 `:20-23`；`TestREALM_GET_CrossNodeRejected` |
| REALM-GET：错误映射（跨 Node 404 / 退役 409 / Node 不存在 400） | 落地 | `internal/api/endpoints.go:331-343`；`endpoint_realm.go:189-216` |
| REALM-GET：HTTPS 端口完整 Origin 语义 | **BLOCKED**（未改码，符合裁定） | `REALM-GET-RULING.md` §2 |
| EP-TX：AddSource 改 `BEGIN IMMEDIATE` 同 `*sql.Conn` | 落地 | `internal/store/store.go:540`，全文无 `tx.` 残留；`TestAddSourceUsesBeginImmediate` |
| EP-TX：初始/附加 Endpoint 走 `CheckEndpointAdmission` | 落地 | `store.go:592`、`store.go:616`；`TestAddSourceRejectsFakeIPLiteral`（含 v4-mapped） |
| EP-TX：caps-before-realm，Realm host 取自 caps 全集 | 落地 | caps 写入 `store.go:646-676` → 读取 `:675` → 播种 `:697-706`；`TestAddSourceRealmHostsFromCaps` |
| EP-TX：零 Endpoint 不写 `policy_change` 成功事件 | 落地 | `store.go:708-712`；探针实测 `endpoints=0 policies=0 policy_events=0` |
| EP-BATCH：显式 `enabled`/`preferred` boolean + 未知字段 400 | API 落地，**无 HTTP 测试** | `internal/api/endpoints.go:53-61`，`strict_fields.go:104-129` |
| EP-BATCH：preferred 必须 enabled、至多一个 preferred | 落地 | `endpoint_batch.go:180-203`；`TestEP_BATCH_ExplicitStateSinglePreferred` |
| EP-BATCH：状态/SNI 无变化不 bump，变化只 bump 一次 | 落地 | `endpoint_batch.go:208-219`；`TestEP_BATCH_StateChangeBumpsGenOnce` |
| EP-BATCH：Realm 初始化（caps 全集 / 只继承 preferred / 默认 provider / 缺策略回滚） | **部分失败** | 见 P1-A、P1-C |
| EP-BATCH：派生响应字段 | **部分失败** | 见 P1-B |
| EP-GEN：preferred 幂等 | 落地 | `endpoints.go:505-520`；`TestEP_GEN_PreferredIdempotent` |
| EP-GEN：enabled 幂等、停用清 preferred | 落地 | `endpoints.go:556-580`；`TestEP_GEN_EnabledIdempotent` |

## 3. P1（必须在 G4 前关闭）

### P1-A｜批量把新 Endpoint 提为 preferred 时，Realm 策略继承丢失并被静默重置为库默认

- 位置：`internal/store/endpoint_batch.go:338-352`（在退役/插入之后才解析 preferred）、`:358-383`（继承分支）、`:249`（调用点）
- 生产调用链：`PUT /api/sources/{id}/endpoints` → `api.sourceEndpoints`（`internal/api/endpoints.go:62-80`）→ `store.BatchUpdateEndpoints` → `initializeEndpointRealms`
- 根因：`preferredID` 在“退役旧行 + 插入新行”之后查询。新 preferred 刚插入、尚无 `source_realm_policy` 行，`SELECT ... WHERE endpoint_id=? AND host=?` 返回 `ErrNoRows`，于是走 `defaultRealmSeed` 而不是从“批次前的 preferred”继承。裁定 EP-BATCH §3 要求“继承只取当前 preferred Endpoint 的同 Host 策略”，实现把“当前”理解成了批次后的 preferred。
- 复现（副本 `probe-a`，`TestProbe_BatchSwapPreferredLosesPolicy`）：
  1. `AddSource(BaseURL=https://mirror.custom.example, RepoHost=quay.io, DockerCap=1, GhcrCap=1)`
  2. 把首选 Endpoint 的 `docker.io` 策略改为 `primary=https://auth.custom.example`、`extra=[https://extra.custom.example]`
  3. 一次批量：退役旧行、插入 `https://swap2.custom.example` 且 `preferred=true`
  4. 读取新 Endpoint 的 `docker.io` 策略
- 实测输出：
  ```
  swap: before primary=https://auth.custom.example extra=[https://extra.custom.example]
  swap: after  primary="https://mirror.custom.example" extra=[https://auth.docker.io]
  ```
  保留旧行、仅切换 preferred 的变体同样复现（`TestProbe_BatchNewPreferredLosesCustomPolicy`）。
- 影响：运维手工配置的 Realm（自定义 auth 主机、额外 Realm 白名单）在一次普通的“换首选地址”操作后被静默覆盖。轻则镜像 401 循环、拉取全挂；重则凭据被发往与运维预期不同的 Realm 主机。无任何错误或审计提示。
- 修复要求：在事务开始时（任何退役/插入之前）快照 `preferredID` 与其全部 `(host, primary, extra, policy_gen)`；`initializeEndpointRealms` 以该快照为继承源，仅当批次前不存在 preferred 时才走默认 provider。禁止用“批次后 preferred”作为继承源。
- 回归测试：新增 `TestEP_BATCH_NewPreferredInheritsPolicy`，断言批次后新 preferred 的每个 host 策略 `primary/extra/policy_gen` 与批次前 preferred 完全一致；再加一个“退役旧 preferred + 插入新 preferred”的 swap 变体。

### P1-B｜GET 返回墓碑行、PUT 拒绝同一载荷：批量契约不可往返

- 位置：`internal/store/endpoint_batch.go:284-301`（`EndpointBatchState`）、`:296`（`RetiredEndpointIDs` 恒为空）、`internal/store/endpoints.go:115-145`（`ListEndpoints` 无退役过滤）、`internal/api/endpoints.go:35-40`（GET 响应形状）、`internal/store/endpoints.go:70`（fragment 拒绝）
- 生产调用链：`GET /api/sources/{id}/endpoints` → `api.sourceEndpoints` → `store.EndpointBatchState` → `ListEndpoints`；客户端把该 `endpoints` 原样 `PUT` 回来 → `NormalizeEndpoint` 在 `#retired-N` 上返回 `不允许 query/fragment`
- 复现（`TestProbe_GetStateRoundTrip`）：退役全部并新建一个 Endpoint 后 GET，再把返回集合按 `{id,url,enabled,preferred}` 提交 PUT。
- 实测输出：
  ```
  GET endpoint id=1 origin="https://rt.example:443#retired-1" enabled=false
  GET endpoint id=2 origin="https://rt2.example:443" enabled=true
  PUT round-trip err=invalid endpoint: 不允许 query/fragment
  ```
- 影响：裁定 EP-BATCH §4 明确“API PUT/GET 返回派生字段，不再由前端推导”，即客户端应把服务端返回的 `endpoints` 当作权威状态。当前 GET 把退役墓碑混进 `endpoints`，且 GET 响应不含 `retired_endpoint_ids`（Store 侧 `:296` 恒为 `[]`），任何“读-改-写”客户端在发生过一次退役后就永久 400。数据形状是既有问题，但本批把它升级成了对外契约，故计入本批。
- 修复要求：`EndpointBatchState` 只返回 `instr(origin,'#retired-')=0` 的行，并填充 `retired_endpoint_ids`；或新增 `Retired bool` 字段并在 PUT 侧显式忽略退役行。二者择一，但 GET 与 PUT 的集合语义必须一致。
- 回归测试：`TestEP_BATCH_GetStateRoundTrips`（GET→PUT 幂等成功）；`TestEP_BATCH_GetStateExcludesRetired`。

### P1-C｜节点无 `source_host_caps` 行时，批量新增 Endpoint 成功但零策略（fail-open）

- 位置：`internal/store/endpoint_batch.go:330-333`（`skipped_no_host_caps` 直接返回 nil error）、`:306-311`
- 生产调用链：`PUT /api/sources/{id}/endpoints` → `BatchUpdateEndpoints` → `initializeEndpointRealms`
- 复现（`TestProbe_BatchNoCapsNewEndpointHasNoPolicy`）：`AddSource` 后 `DELETE FROM source_host_caps WHERE source_id=?`，再批量插入一个新 Endpoint。
- 实测输出：
  ```
  status="skipped_no_host_caps"
  endpoint 1 origin=https://nocaps.example:443#retired-1 policies=2
  endpoint 2 origin=https://nocaps2.example:443 policies=0
  ```
- 影响：裁定 EP-BATCH §3 要求“仍无策略则 `realm_policy_missing` 整笔回滚”。实际是无 caps 行时静默成功，留下一个永远 `ErrPolicyMissing` 的不可调度 Endpoint，只能靠前端读取 `policy_initialization.status` 才发现。触发前提是节点缺 caps 行（当前 `AddSource` 与 `db-migrate` 都会建 caps 行，故主要来自历史库/手工修复），但这是明确的 fail-open 偏离，且与 `defaultRealmSeed` 缺策略即报错的路径不一致。
- 修复要求：`len(hosts)==0` 时返回 `fmt.Errorf("%w: no host caps", ErrRealmPolicyMissing)`，让整笔回滚；或在 `BatchUpdateEndpoints` 入口先校验 caps 非空。
- 回归测试：`TestEP_BATCH_NoCapsRollsBack`，断言返回 `ErrRealmPolicyMissing` 且新 Endpoint 未落库。

## 4. P2

| ID | 位置 | 问题 | 建议 |
|---|---|---|---|
| P2-A | `internal/store/host.go:205-256`（插入在 `:255`） | `ReplaceEndpoint` 建 Endpoint 未调用 `CheckEndpointAdmission`，FakeIP 字面量可经此路径入库，使 `endpoints.go:166` 注释所称“统一准入”不成立。当前唯一调用方 `runner.Engine.ChangeEndpoint` 无 HTTP 入口（仅测试调用），故非现网可利用；一旦接线即升 P1 | 在 `NormalizeEndpoint` 后补 `CheckEndpointAdmission`，与其余三条路径一致 |
| P2-B | `internal/store/host.go:305-360`、`:368-370` | 遗留 `Store.ChangeEndpoint`/`SetBaseURL` 仍走“改 `sources.base_url` + 删除全部 Realm 策略”的旧模型，与 Endpoint 物理归属模型冲突；生产已改用 `ReplaceEndpoint`，但入口未删 | 标注 Deprecated 或删除；至少在函数注释登记禁止新调用 |
| P2-C | `internal/store/endpoint_realm.go:32-39` | GET 的归属校验与策略读取是两条自动提交语句，非同一快照；期间 Endpoint 被退役仍会返回其历史策略（TOCTOU）。且使用 `context.Background()`，请求取消不能中断查询 | 用只读事务/单条 JOIN 一次取回；或接受 TOCTOU 但在裁定中登记 |
| P2-D | `internal/store/endpoint_batch.go:220-230` | `retired_endpoint_ids` 由 map 迭代生成，顺序不稳定，客户端做 diff 时可能抖动 | 按 id 升序输出 |
| P2-E | `internal/store/endpoint_batch.go:452-459` | `hasActivePreferred` 为死代码，无任何调用 | 删除 |
| P2-F | `internal/store/endpoint_batch.go:114-115`、`:268` | `defer conn.ExecContext(ctx,"ROLLBACK")` 与显式 `conn.Close()` 叠加：COMMIT 后仍会对已归还连接发 ROLLBACK，错误被丢弃 | 与 `AddSource` 一致改用 `committed` 标志 + `rollbackConn` |
| P2-G | `internal/api/endpoints.go:163-171`、`:181-197` | 单项 `PUT .../enabled`、`.../preferred` 解码为裸 `bool`，缺字段即 `false`：`PUT /enabled {}` 会静默停用 Endpoint。与本批“必须显式 boolean”的批量契约不一致 | 改为 `*bool` 并拒绝 nil，或复用 `requireExplicitBooleans` 的语义 |
| P2-H | `internal/store/endpoint_batch.go:125-127` | `confirm_retire_all` 只拦“空集合”。提交一个 `enabled=false` 的集合同样能让节点零可用 Endpoint，却不需要确认 | 校验“结果集零 enabled”时也要求确认 |
| P2-I | `internal/api/endpoints.go:53-61`；`internal/store/ep_batch_contract_test.go` | API 层显式 boolean / 未知字段只有代码，无任何 HTTP 测试（EP-BATCH-RULING 已自认） | 补 `TestEP_BATCH_HTTPMissingBoolean`、`TestEP_BATCH_HTTPUnknownField` |
| P2-J | `internal/store/endpoint_batch.go:358-383` | `preferred_endpoint` 继承分支无测试覆盖（全仓仅断言 `completed`/`skipped_no_endpoint`），P1-A 因此漏网 | 与 P1-A 回归测试合并 |
| P2-K | `internal/store/endpoint_batch.go:392` | 初始化时 `allowPlain` 恒为 `false`，HTTP Endpoint 上的 HTTP Realm 会被拒（fail-closed，可接受），但与 `AddSource` 的 `policySeedForSource` 宽松播种不一致 | 统一由 `defaultRealmSeed` 承担，或在裁定中登记 |

## 5. 已验证为“真实落地”的项（非纸面）

- `go build ./...`、`go vet ./internal/store ./internal/api`：通过。
- `go test ./internal/store ./internal/api -count=1`：两包全绿（store 33.6s、api 20.5s）。
- `gofmt -l internal/store internal/api`：无输出；`git status --short`：空。
- 具名测试实跑通过：`TestREALM_GET_CrossNodeRejected`、`TestREALM_P1_02_NoFanoutToRetired`、`TestAddSourceRejectsFakeIPLiteral`、`TestAddSourceUsesBeginImmediate`、`TestAddSourceRealmHostsFromCaps`、`TestEP_BATCH_*`（3 项）、`TestEP_GEN_*`（2 项）、`TestEP_P1_08_*`（3 项）。
- 探针额外证实：零 Endpoint 兼容路径 `policy_events=0`；FakeIP 拒绝发生在事务内且 `sources` 无残留（`TestAddSourceRejectsFakeIPLiteral` 断言）。

## 6. 未验证 / NOT_RUN

- 真实 HTTP 层：显式 boolean、未知字段、GET→PUT 往返（P1-B 在 Store 层复现，未起服务）。
- 真实 DNS/TLS/Registry 环境下的 Realm 行为（属 G5）。
- `go test -race ./...`（属 G4，本复核未跑）。
- HTTPS Realm 端口语义（BLOCKED，等待所有者裁决，不计入本批缺陷）。

## 7. G4 前必须关闭

1. P1-A（Realm 继承源改为批次前 preferred）。
2. P1-B（GET 集合语义与 PUT 对齐，`retired_endpoint_ids` 填充）。
3. P1-C（无 caps 时 `ErrRealmPolicyMissing` 整笔回滚）。

P2 建议同批处理 P2-A（准入统一）与 P2-G（单项开关显式 boolean），二者与本批主题直接相关。
