# R29 Realm P1-08 / EP-P1-07 独立最终窄范围关账复核

## 裁定与边界

**NARROW_SCOPE_ACCEPT：两项本次提交对应的窄范围整改可逐项 CLOSED，无阻断发现。**

- Realm P1-08：CLOSED，限定为本批补洞——Endpoint Realm 写入必须服从目标自身持久化 HTTP 授权，以及主/附加 Realm 共用的完整 Origin 限制。
- EP-P1-07：CLOSED，旧 PATCH 对完整未退役 Origin 集合做规范身份幂等判断，而非只比较 base_url/preferred。
- 本复核者未参与实施；独立读取提交 diff、规范、测试体、原红绿/矩阵和提交后原日志，并实际串行执行两个指定具名组。
- **PRE_GATE_DIAGNOSTIC / NOT_G4_ACCEPTANCE；非正式全范围 G3/G4 PASS，不能推出 RELEASE_READY。** 未重跑 store 整包 race 或 API 整包，不冒称那些历史作者日志为本轮独立执行。
- 原始 `realm-crud-audit.md:299-305` 的 G0-REALM-P1-08 是更宽的 Endpoint CRUD/旧接口/错误码复合发现。上述 CLOSED 仅回答本次委派的 HTTP 补洞，不单凭该补洞或这两个测试组把原复合发现全部子义务升级为 CLOSED；原范围仍须在全量关账映射中逐一核验。本报告不修改任何仓库账本状态。

## 身份、规范、工作树

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`。
- DOCUMENT_HEAD_SHA / 实际运行 HEAD：`7d2a95efa47512f86fdbfe57ff447d1936588ffb`。
- FINAL_CODE_SHA：`a23f28e76e0aaf9207fdc70e877df7d7866b4ca1`。
- Realm 修复：`b517c916d5f117691df9a5857d284627eac9b87c`；父基线 `90fb51d0c7dae6bbf65ccf3849857a340f35ec41`。
- 已读 `git diff 90fb51d a23f28e` 的三个变更文件；a23f28e→文档 HEAD 仅新增 14 个归档文档/日志。另执行 `git diff --exit-code a23f28e HEAD -- internal go.mod go.sum` 成功，无差异。
- 规范：`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md` §3.8.6、§26.5–26.7。Blob `1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a`；文件 SHA-256 `e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f`。
- 执行前后 `git status --porcelain` 均空，`git diff --check` 干净；未改仓库、未提交、未推送、未读取凭据。

## 逐项依据

### Realm P1-08

`internal/store/endpoint_realm.go:62-99`：BEGIN IMMEDIATE 后，同一 *sql.Conn 先校验 Node/Endpoint 归属和未退役，再按目标 endpoint_id 读取 allow_plain_http。仅 `epOrigin.Scheme() == endpoint.HTTP && allowPlain == 1` 才启用 HTTP 例外，不用 base_url，不借邻居，不写授权位。失败返回发生在策略和副作用写入前，defer 回滚。

`internal/store/policy.go:641-662,713-750`：primary 和每个 extra 都调用同一个 normalizeRealm；HTTP 分支同时要求授权和完整 Origin Equal，端口不同不能借权；拒绝 userinfo、非空 query/fragment 和非根路径。这里的危险 URL 结论是代码阅读，不是本轮新增矩阵运行覆盖。

`internal/store/r29_realm_http_test.go:11-171`：HTTP+0 的 primary/extra 均要求拒绝、策略整体不变及授权位保持 0；HTTP+1 精确 Origin 接受且授权位保持 1；异端口、HTTPS 目标和邻居授权三场景均拒绝并保持策略不变。拒绝断言不是仅凭日志字符串推定。

回源调用链：`internal/api/endpoints.go:236-354` PUT/PATCH 调用该 writer，DELETE 调用目标行删除；`internal/api/policy.go:58-66` 旧 Node 写请求拒绝；`internal/api/policy_test.go:31-109` 有 Endpoint 读写删测试体。这里只确认上下文路径，不宣称本次指定组运行了全部 CRUD/错误码测试。

历史 `REALM-P108-RED.log` 的 primary/extra 明确显示旧实现误接受且 policy_gen 1→2；原始日志有 FAIL，无内嵌 shell 退出码，退出 1 来自原修复记录，不能冒称本复核独立重放旧版得到的退出码。GREEN 和 MATRIX 均显示通过，早期原件保留、不冒充提交后或本轮独立证据。

### EP-P1-07

`internal/api/api.go:971-1008` 解析请求为规范 Endpoint，以 `ep.Origin()` 遍历 `ActiveEndpointOrigins`；无匹配返回 400 `endpoint_change_requires_endpoints_api`，有匹配不执行改址。`internal/store/endpoints.go:349-367` 明确取全部未退役 origin（含 disabled）；`internal/api/strict_fields.go:89-100` 使用 ParseOrigin。

`internal/api/r29_ep_p1_07_test.go:11-45` 用非 base_url 的 enabled 次要地址，要求 200/endpoint_changed=false，逐项比较 origin→enabled 集合并确认 base_url 不变。结合 `ep_p0_02_test.go` 的新地址拒绝、disabled 幂等不复活、退役不可复活、元数据及 nodes 别名四项测试，本轮五项均真实运行通过。该提交是回归测试补证，不虚称本提交新增了生产修复，也没有 EP 原始 RED 日志可声称已读取。

## 本轮独立执行（先 Realm 后 EP，严格串行）

工具链：`go version go1.27.3 linux/amd64`。
环境：PATH 前缀 `/opt/data/cache/tools/go/bin`；GOPATH=`/opt/data/cache/scratch/g0-gopath`；GOCACHE=`/opt/data/cache/scratch/g0-gocache`；GOTOOLCHAIN=local；GOFLAGS=-buildvcs=false；TMPDIR=/tmp（按委派指定）。

| 命令 | 起止（UTC+08:00） | 真实退出码 | 原始日志 | 结果 |
|---|---|---|---|---|
| `go test ./internal/store -run '^TestREALM_P1_08_' -count=1 -v` | 2026-12-08 14:42:35–14:42:36 | 0 | `/opt/data/cache/scratch/r29-p108-final-review-realm.log` | 5 顶层 PASS、2 子测试 PASS、0 FAIL，包耗时 0.237s |
| `go test ./internal/api -run '^TestEP_P1_07_|^TestEP_P0_02_' -count=1 -v` | 2026-12-08 14:42:36–14:42:37 | 0 | `/opt/data/cache/scratch/r29-p108-final-review-ep.log` | 5 顶层 PASS、0 FAIL，包耗时 1.000s |

原始输出仅写上述仓库外具名日志，含实际 HEAD、命令、起止及 EXIT；计数由程序解析日志确认。

本轮日志 SHA-256：
- realm：`600f7f51f1b2cc11053e0684f41eb7583e582e302bf0b64f793fe0fbac6d0771`
- ep：`1ffa3f46113770e8933015b4423333d9350dcc648c90ab76fcb20a50ea54a981`

## 历史/提交后证据复用登记

以下文件均来自文档 HEAD 下 `docs/evidence/3.5.28/g2/r29-remediation/`，归档树 `4922c83d3d185d8d5f7e2a602877d153a8110152`（提交 7d2a95e）。已实际读取内容并复算文件 SHA-256。原报告原判保持不变：作者运行/静态复审、非正式 G4；新接受依据是上文当前代码回源与本轮独立具名执行，不继承旧 PASS。

| 文件 | SHA-256 |
|---|---|
| REALM-P108-RED.log | db935caee34e7b61a27e08c379646ab3343b422622be8fe9198ba24b84186ff2 |
| REALM-P108-GREEN.log | 434f9b01ef398a46c14f91acea3e38d485f8bc4249b18c5c4935f8ed96389725 |
| REALM-P108-MATRIX.log | c832ab6afd3a6028624cc480eb892f1eb6dcec87696bc86296f5a95aec25c3f1 |
| REALM-P108-STORE-RACE.log | 4681f5ba54e8a10f56ca0d7acf981218a147e2e282320048100fe9cd419965e4 |
| P108-POSTCOMMIT-api.log | 810aabbd5b23d773b8a49de5b7de6b83bec65cf960f72e9ee1aa317406521539 |
| P108-POSTCOMMIT-ep-named.log | 3a09084f79ae4ffbb96cfdd1067637b0aa3c49699332f2ce11bd1194f649820e |
| P108-POSTCOMMIT-realm-named.log | 62f3ca74b52939f402eb4b4aca923a9cccad757d6c1c1fed754b4ec4e7c8273b |
| P108-POSTCOMMIT-store-race.log | c12736e6a6a2b6f5f1776c517e6910b3b82f6e33c9303847fa77d25b22deaac6 |

提交后四日志均明确绑定 a23f28e、记录 EXIT=0，其 SHA-256 与 P108-POSTCOMMIT-EVIDENCE.md 登记相同。本轮未重新执行其整包项目。也读取 REALM-P108-REPAIR.md、P108-REREVIEW-RECORD.md，以区分原判与新增独立判断。

## 非阻断增强与证据限制

1. HTTPS 用例的目标为 HTTPS，输入 HTTP 且 Host 亦不同。完整 Origin 比较本身即可拒绝；**只证明整体拒绝及策略不变，不单独证明 scheme 守卫**。不能以本用例声称守卫删除变异已被杀死。
2. HTTP+1 接受、异端口、HTTPS 与邻居场景目前仅覆盖 primary；对应 extra 分支尚未在本次矩阵运行。建议后续参数化扩展，不能写成已覆盖。当前两者共用 normalizeRealm，且 HTTP+0 已有 primary/extra 判别，所以不阻断本次持久化授权补洞关闭。
3. userinfo、路径穿越、额外 query 等可加强 Endpoint writer 级矩阵；本轮未新增/独立运行此矩阵。危险 URL 的静态约束不冒充运行覆盖。
4. EP 测试当前验证 Origin/Enabled 集合和 base_url，而非所有 ID/gen/Realm/事件字段的逐列快照。更完整的零副作用快照、大小写/显式默认端口的 PATCH 参数化用例是增强建议；本轮无此覆盖声明。

未遇到执行阻塞。交付仅仓库外本报告和两个原始测试日志；仓库保持干净。后续若代码或测试发生变化，应重验受影响项；正式全范围 G3/G4 仍须满足 §26.6 全部前置。
