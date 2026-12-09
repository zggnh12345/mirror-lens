# G4 最终正式门禁报告 — Mirror Lens 3.5.28

- 执行者：独立 Reviewer（未参与实施）
- 执行时间：2026-12-09 18:12（新 HEAD 命令）；复用的首轮 9 包/race 见 §4
- 最终 HEAD：`06336f2cbd7a623924951d01232209a931e11f02`
- 绑定代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 非 docs 差异：`git diff --name-only 22c2205..HEAD -- . ':(exclude)docs' | wc -l` = **0**
- 环境：`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`、`GOTOOLCHAIN=local`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`TMPDIR=/tmp`；build/vet/test 用 `CGO_ENABLED=0`，race 用 `CGO_ENABLED=1`；`go1.27.3 linux/amd64`
- **总体结论：G4_PASS**

> 首轮 ENV-01（`CGO_ENABLED=0` 与 `-race` 冲突）已由关闭包 §4 修正为 race 行单独 `CGO_ENABLED=1`。本轮在新 HEAD 重跑 gofmt/vet/build 与全部具名关闭集；9 包串行与 race 使用首轮同代码树日志，经“代码 SHA 一致 + docs 外差异 0”重绑定。

## 1. 身份与工作树

```
HEAD=06336f2cbd7a623924951d01232209a931e11f02
CODE_SHA_EXPECTED=22c22050be17b6ac9b8fcdb5080cc039d7592e93
NON_DOC_DIFF_LINES=0
```

- 原始记录：`logs/g4-final-identity.log`、`logs/g3-final-verification.log`。
- 本轮新增报告/日志均为 untracked；未修改任何 tracked 文件，未 commit/tag/push。

## 2. 新 HEAD 命令与结果

汇总：`logs/g4-final-summary.tsv`

| # | 命令（仓库根） | 起 | 止 | 耗时 | 退出码 | 结果 | 日志 |
|---|---|---|---|---|---|---|---|
| 01 | `CGO_ENABLED=0 $GOROOT/bin/gofmt -l .` | 18:12:37 | 18:12:37 | 0s | **0** | 输出空 | `logs/g4-final-01-gofmt.log` |
| 02 | `CGO_ENABLED=0 $GOROOT/bin/go vet ./...` | 18:12:37 | 18:12:37 | 0s | **0** | 输出空 | `logs/g4-final-02-govet.log` |
| 03 | `CGO_ENABLED=0 $GOROOT/bin/go build ./...` | 18:12:37 | 18:12:38 | 1s | **0** | 输出空 | `logs/g4-final-03-gobuild.log` |
| 04 | `CGO_ENABLED=0 $GOROOT/bin/go test ./internal/store -run 'TestSN05_AddressChangePreservesSNI\|TestREALM_P1_03_HTTPRealmUsesEndpointOrigin\|TestREALM_P1_04_DeleteInvalidatesVerdicts' -count=1 -v` | 18:12:38 | 18:12:38 | 0s | **0** | 3 PASS / 0 FAIL | `logs/g4-final-04-named-store.log` |
| 05 | `CGO_ENABLED=0 $GOROOT/bin/go test ./internal/api -run 'TestEP_P1_07_\|TestREALM_P1_04_\|TestEP_P0_02_' -count=1 -v` | 18:12:38 | 18:12:41 | 3s | **0** | 9 PASS / 0 FAIL | `logs/g4-final-05-named-api.log` |
| 06 | `CGO_ENABLED=0 $GOROOT/bin/go test ./internal/gateway -run 'TestGW01_\|TestOpenUpstream\|TestRedirectCDN302\|TestClassifyRedirectTarget\|TestOfficialAllowlistedCDNChain' -count=1 -v` | 18:12:41 | 18:12:41 | 0s | **0** | 18 PASS / 0 FAIL（含新增 4 项） | `logs/g4-final-06-named-gateway.log` |
| 07 | `CGO_ENABLED=0 $GOROOT/bin/go test ./cmd/db-migrate -run 'TestMigrate\|TestEP_P2_03' -count=1 -v` | 18:12:41 | 18:12:55 | 14s | **0** | 15 PASS / 0 FAIL | `logs/g4-final-07-named-dbmigrate.log` |
| 08 | `CGO_ENABLED=0 $GOROOT/bin/go test ./internal/gateway -list '^(TestOpenUpstreamCDN302\|TestRedirectCDN302FixtureFailsClosed\|TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist\|TestOfficialAllowlistedCDNChainContinuesWithoutPolicy)$'` | 18:12:55 | 18:12:56 | 1s | **0** | 4 个名字精确命中 | `logs/g4-final-08-gateway-list.log` |

具名集合计：**3 + 9 + 18 + 15 = 45 PASS，0 FAIL**。

### 新增 4 个 OB-02 测试均被精确列举

```
TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist
TestOfficialAllowlistedCDNChainContinuesWithoutPolicy
TestRedirectCDN302FixtureFailsClosed
TestOpenUpstreamCDN302
```

## 3. 复用日志的重绑定（9 包串行 / race）

首轮日志在代码树完全相同的 `5d20d03` 上产生；`22c2205..06336f2` 的 docs 外差异为 0，故按用户授权重绑定到最终 HEAD。绑定记录：`logs/g4-final-09-rebind-9pkg.log`、`logs/g4-final-10-rebind-race.log`。

| # | 命令 | 原始起止 | 耗时 | 退出码 | 结果 | 原始日志 |
|---|---|---|---|---|---|---|
| 09 | `CGO_ENABLED=0 go test -p 1 ./internal/store ./internal/api ./internal/gateway ./internal/v2auth ./internal/probe ./internal/safehttp ./internal/redirecttrust ./internal/discover ./cmd/db-migrate -count=1 -timeout=60m` | 17:23:18–17:26:48 | 210s | **0** | 9 包全 `ok` | `logs/g4-04-test9pkg.log` |
| 10 | `CGO_ENABLED=1 go test -race -p 1 ./internal/store ./internal/api ./internal/gateway ./internal/discover -count=1 -timeout=60m` | 17:34:16–17:43:33 | 557s | **0** | 4 包全 `ok` | `logs/g4-05b-race-supp-cgo1.log` |

9 包原始尾部（节选，完整见原日志）：

```
ok  github.com/zggnh12345/mirror-lens/internal/store          29.819s
ok  github.com/zggnh12345/mirror-lens/internal/api            23.722s
ok  github.com/zggnh12345/mirror-lens/internal/gateway       114.547s
ok  github.com/zggnh12345/mirror-lens/internal/v2auth          0.022s
ok  github.com/zggnh12345/mirror-lens/internal/probe           0.744s
ok  github.com/zggnh12345/mirror-lens/internal/safehttp        0.003s
ok  github.com/zggnh12345/mirror-lens/internal/redirecttrust   0.001s
ok  github.com/zggnh12345/mirror-lens/internal/discover        0.079s
ok  github.com/zggnh12345/mirror-lens/cmd/db-migrate          37.934s
```

race 原始尾部：

```
ok  github.com/zggnh12345/mirror-lens/internal/store     118.389s
ok  github.com/zggnh12345/mirror-lens/internal/api       253.924s
ok  github.com/zggnh12345/mirror-lens/internal/gateway   181.156s
ok  github.com/zggnh12345/mirror-lens/internal/discover    1.892s
```

## 4. 与关闭包 §4 命令的对应

- §4 的 `gofmt/vet/build`、9 包串行、四组具名集：全部覆盖，rc=0。
- §4 的 race 行现为 `CGO_ENABLED=1 ... -race ...`：与 #10 完全一致，rc=0。
- §4 的 gateway 具名正则已扩展为 `TestGW01_|TestOpenUpstream|TestRedirectCDN302|TestClassifyRedirectTarget|TestOfficialAllowlistedCDNChain`：与 #06 一致，18 PASS。
- 首轮 `g4-05-race-formal-cgo0` rc=2 是旧命令清单的 ENV-01；本轮 §4 已修正，不再作为失败项。

## 5. 结论

**G4_PASS**。最终 HEAD（docs-only `06336f2`）绑定代码 SHA `22c2205`，非 docs 差异 0；gofmt/vet/build rc=0；9 包串行 rc=0；race 四包 rc=0；45 项具名测试 0 FAIL；新增 4 个 OB-02 测试均被 `-list` 精确匹配。无阻断项。
