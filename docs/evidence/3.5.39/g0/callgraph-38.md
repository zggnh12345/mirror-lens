# G0 调用链取证（3.5.38 F02/F03 在 42fc904 现状）

- 代码基线 commit：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`（v3.5.38 代码候选；55aa964 为祖先，见 code-baseline-notes.txt）
- 目的：确认 F02/F03 已在基线内落地、3.5.39 不得重做/回退；F04-F07 见 callgraph-39.md
- 只读取证，未运行 go test，未访问生产

## F02 认证失败抑制（47e48f7 落地现状）

### 调用链（预检入口 -> transport -> challenge/token/凭据 -> 响应）
- 预检：`internal/gateway/parallel.go:1331` probeTarget；`preflightStatusIsSourceFailure`=:1124-1139（408/429 及 500/502/503/504/507 为源故障；501/505/506/508/510/511、401/403/404/410、425 不计源故障）
- Transport：`internal/gateway/registryprivate.go:369` RoundTrip；F02 检查点 :406-435 在请求前；无策略快照走 auth_policy_missing
- 匿名路：`authFailScopeKeyAnon` registryprivate.go:409（authfail.go:76-77，Anon、无 CredGen）
- 有凭据路：`hasCredFor` :356-366 选键（:410-411 authFailScopeKey 含 CredGen，authfail.go:71-72）；authSnapshot :476/:653 实测 hasCred 后校正真实键并复查 suppressed（:485-496）
- Realm 拒绝：`policy.Allows(ru)` :466-470 -> `af.fail(scopeKey,ch.Realm)` + `metrics.AuthRealmDenied()` + `auth_realm_denied`；位于 negCache(:537) 之前、authFail 检查之后，重复拒绝上层以 401 auth_backoff 短路（不放行）；测试 TestAuthFailRealmDeniedSuppressNoBypass auth_suppression_test.go:546、InvalidatedOnPolicyGen :616
- 抑制结构：authfail.go 共246行；scope struct :19-26（SourceID/Host/Scope/PolicyGen/CredGen/Anon）、key :28-31（Scope+Realm）、cache :43-54（m/idx/goodUntil/inflight，cap=256, base 30s, limit 5m, goodTTL 30s，new :56-68）；suppressed :96、good :128、fail :146、clear :195、enter/leave singleflight :212/:226；键值不含凭据/Token
- Token：`tokenKey` registryauth.go:30-42（SourceID/EndpointID/Gen/Host/Realm/Service/Scope/CredGen/PolicyGen/GuardGen/TransportGen）；`tokenCache.get` :124 singleflight、TTL=exp、默认 max 1024（:67-74）、pruneLocked :81；401 invalidate :183 重取一次
- negCache 收窄：`negKeyCached` registryprivate.go:290-310，键 host|mode|realm|scope|pg%d|cg%d（:299），取代旧 host|mode|CredGen；主路径 :537、directBasic :974（mode=basic）；negCache :71-88（base30s/limit5m/cap256），blocked :91/fail :107/clear :146/clearHost :156；成功清 neg+af（:565/:632/:998）
- 代次：PolicyGen/CredGen 入 scope/tokenKey/negKey，策略或凭据变更换键自然失效，另有 clear 路径
- 401/403：transport 403 无 Challenge 直接返回（RoundTrip 内）；401 刷新失败 neg.fail+AuthFailed；调度层 OutcomeAuth 中性（scheduler.go 枚举 :1379-1390，OutcomeAuth 定义见 :1384 附近），不进429分母（metrics.go:366-368）

| 路径 | 抑制键 | negCache | realm拒绝处理 |
|---|---|---|---|
| 匿名 Bearer | Anon scope无cg (:409) | token后 negKey全维度 (:537) | af.fail+拒绝 (:466) |
| 有凭据 Bearer | scope含cg (:411) | 同上 | 同上 |
| directBasic | scope(:998 clear) | basic全维度 (:974) | 无realm路，走neg |

## F03 Source Events 清理（e7838b2 落地现状）
- 函数：`internal/store/sources.go:1179` PruneSourceEvents() error，7天保留（cut=now.AddDate(0,0,-7)，:1180-1183 返回 err，注释:1177-1178 F03 不再吞错）
- 生产调用者仅一处：`internal/runner/runner.go:771`（pruneDaily 内）；grep 全仓 PruneSourceEvents 生产命中仅此 + 定义，余为测试
- 每日维护：循环 :752-757（lastMaint>=1h maintain、lastPrune>24h pruneDaily）；pruneDaily :766-774 依次 Prune(-30d)/PruneSessions/PruneBlobFailures(-180d)/PruneSourceEvents（失败 logging.Errorf :771-773）；maintain :778-795 归档清理独立路径
- 测试：source_events_prune_test.go:37/54/69/78/108（5个）、prune_source_events_test.go:24/38（2个）

## NOT_VERIFIED
- 线上实际 realm URL/allowlist 匹配规则、无生产读数：NOT_VERIFIED（Allows 在 v2auth 包，取证到 registryprivate.go:466 调用点）
- 抑制命中率/误杀运行态：NOT_VERIFIED
- 未运行测试，均为静态事实
