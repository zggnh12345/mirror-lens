# G0-REALM-P1-08 修复记录

## 结论

`PutEndpointRealmPolicy` 的 HTTP Realm 写入校验此前仅凭目标 Endpoint 的 scheme 为 `http` 推导明文授权，未读取该 Endpoint 持久化的 `allow_plain_http`，与 R29 §3.8.6 及运行期 `PolicySnapshot.Allows` 不一致。修复后在同一 `BEGIN IMMEDIATE` 事务内按精确 `endpoint_id` 读取授权位，并将 `allowPlain` 改为 `epOrigin.Scheme()==http && allow_plain_http==1`。

- 未改 Schema、迁移、allowlist、创建入口默认值、授权位写入、`Allows`、Node/EndPoint 归属与退役校验、代次/CAS、事务副作用。
- 不新增明文授权；未授权 HTTP Realm 继续 400 `realm_invalid`。

## 依据

- R29 §3.8.6（`3.5.28-版本总任务书-R0.29.md:894-910`）：HTTP Realm 必须同时满足目标自身 origin 为 HTTP、该 Endpoint `allow_plain_http=1`、完整 Origin 全等、URL 安全约束；禁止借 Node base_url 或同 Node 其他 Endpoint 授权。
- §26.5（`3179-3183`）：属既有 Endpoint 安全范围内、不依赖新决策的纠正性整改，可执行；不扩 Schema/allowlist/发布范围。
- 双顾问窄核（报告已归档 REALM-P108-ADVISOR-A2/B2），结论一致：缺口成立、最小修复不需新 DEC。

## 证据

- 双顾问 A2：`REALM-P108-ADVISOR-A2.md`，SHA-256 `601a5ac365ae1cdcdaba363093c34185681d857cbae184ac8402fbda2fa72703`。
- 双顾问 B2：`REALM-P108-ADVISOR-B2.md`，SHA-256 `6c9318cc44b2c19a45acb0deeb6f93f1b6307e12a0022ec08c3433ab6e8848f6`（原恢复批次任务最终报 failed，但报告落盘且已复算）。
- 独立静态审查（代码）：`REALM-P108-INDEPENDENT-REVIEW.md`，结论 `STATIC_ACCEPT_WITH_TEST_GAPS`，无阻断性代码缺陷。
- 先红日志 `REALM-P108-RED.log`：HTTP+0 的 Primary/Extra 均被旧实现接受并写入，且策略代次从 1 升到 2，测试失败退出 1。
- 绿日志 `REALM-P108-GREEN.log`：Realm 既有组修复后通过。
- 边界矩阵 `REALM-P108-MATRIX.log`：HTTP+1 精确 Origin 接受且授权位不变；HTTP+1 不同端口拒绝；HTTPS+1 仍拒绝 HTTP Realm；邻居已授权不为未授权目标借用；HTTP+0 的 primary/extra 拒绝且策略不变。
- 整包 `go test -race ./internal/store` 通过；`go test ./internal/api` 通过；`gofmt -l`/`git diff --check` 干净。

## 边界

以上为作者侧运行结果，非独立 Reviewer 执行；不接受为正式 G4。finding 是否关闭以最终代码 SHA 上的独立复核结论为准。
