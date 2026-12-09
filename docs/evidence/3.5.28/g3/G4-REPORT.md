# G4 正式门禁报告 — Mirror Lens 3.5.28 FINAL

- 执行者：独立 Reviewer（未参与实施）
- 执行时间：2026-12-09 17:23–17:43（CST）
- 绑定 HEAD：`5d20d037e77d6005c3a0c878f036f2898587c3fb`
- 绑定代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 非 docs 差异：`git diff --name-only 22c2205..HEAD -- . ':(exclude)docs' | wc -l` = **0**
- 环境：`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`、`GOTOOLCHAIN=local`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`CGO_ENABLED=0`、`TMPDIR=/tmp`；`go1.27.3 linux/amd64`
- 总体结论：**G4_FAIL**（唯一阻断为 ENV-01：关闭包同时要求 `CGO_ENABLED=0` 与 `go test -race`，后者硬依赖 cgo，形式命令 rc=2。代码门禁以 CGO=1 补跑 race 四包 rc=0，其余全部 rc=0。）

> 若主控把 §4 的 `-race` 行改为 `CGO_ENABLED=1` 后重跑，按本报告其余结果，G4 可转 PASS；本轮不把补跑结果冒充为形式命令通过。

## 1. 身份与工作树

原始输出：`docs/evidence/3.5.28/g3/logs/g4-identity.log`

```
HEAD=5d20d037e77d6005c3a0c878f036f2898587c3fb
CODE_SHA_EXPECTED=22c22050be17b6ac9b8fcdb5080cc039d7592e93
DIFF_NON_DOC_22c2205_HEAD_LINES=0
DIFF_NON_DOC_22c2205_HEAD_FILES:
TREE_CLEAN_BEFORE=0 nontracked-outside-g3 changes
```

执行前后 `git status --porcelain` 均只有 `?? docs/evidence/3.5.28/g3/logs/`（报告落盘前）；未 commit/tag/push，未修改任何被跟踪文件。

## 2. 命令、起止时间、退出码、日志

汇总原文：`docs/evidence/3.5.28/g3/logs/g4-summary.tsv`

| # | 命令（工作目录 = 仓库根） | 起 | 止 | 耗时 | 退出码 | 日志 |
|---|---|---|---|---|---|---|
| 01 | `$GOROOT/bin/gofmt -l .` | 17:23:17 | 17:23:17 | 0s | **0**（输出空） | `logs/g4-01-gofmt.log` |
| 02 | `$GOROOT/bin/go vet ./...` | 17:23:17 | 17:23:17 | 0s | **0**（输出空） | `logs/g4-02-govet.log` |
| 03 | `$GOROOT/bin/go build ./...` | 17:23:17 | 17:23:18 | 1s | **0**（输出空） | `logs/g4-03-gobuild.log` |
| 04 | `$GOROOT/bin/go test -p 1 ./internal/store ./internal/api ./internal/gateway ./internal/v2auth ./internal/probe ./internal/safehttp ./internal/redirecttrust ./internal/discover ./cmd/db-migrate -count=1 -timeout=60m` | 17:23:18 | 17:26:48 | 210s | **0**（9 包全 `ok`） | `logs/g4-04-test9pkg.log` |
| 05 | `$GOROOT/bin/go test -race -p 1 ./internal/store ./internal/api ./internal/gateway ./internal/discover -count=1 -timeout=60m`（`CGO_ENABLED=0`，关闭包原文） | 17:26:48 | 17:26:48 | 0s | **2（FAIL）** | `logs/g4-05-race-formal-cgo0.log` |
| 05b | 同上，**补跑** `CGO_ENABLED=1`（非关闭包原文，见 ENV-01） | 17:34:16 | 17:43:33 | 557s | **0**（4 包全 `ok`） | `logs/g4-05b-race-supp-cgo1.log` |
| 06 | `$GOROOT/bin/go test ./internal/store -run 'TestSN05_AddressChangePreservesSNI\|TestREALM_P1_03_HTTPRealmUsesEndpointOrigin\|TestREALM_P1_04_DeleteInvalidatesVerdicts' -count=1 -v` | 17:34:40 | 17:34:40 | 0s | **0**（3 PASS） | `logs/g4-06-named-store.log` |
| 07 | `$GOROOT/bin/go test ./internal/api -run 'TestEP_P1_07_\|TestREALM_P1_04_\|TestEP_P0_02_' -count=1 -v` | 17:34:40 | 17:34:42 | 2s | **0**（9 PASS） | `logs/g4-07-named-api.log` |
| 08 | `$GOROOT/bin/go test ./internal/gateway -run 'TestGW01_\|TestOpenUpstream' -count=1 -v` | 17:34:42 | 17:34:43 | 1s | **0**（11 PASS） | `logs/g4-08-named-gateway.log` |
| 09 | `$GOROOT/bin/go test ./cmd/db-migrate -run 'TestMigrate\|TestEP_P2_03' -count=1 -v` | 17:34:43 | 17:34:57 | 14s | **0**（15 PASS） | `logs/g4-09-named-dbmigrate.log` |

### 九包串行原始尾部（`g4-04`）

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

### 正式 race 命令失败原文（`g4-05`，rc=2）

```
go: -race requires cgo; enable cgo by setting CGO_ENABLED=1
```

### race 补跑（`g4-05b`，CGO=1，rc=0）

```
ok  github.com/zggnh12345/mirror-lens/internal/store     118.389s
ok  github.com/zggnh12345/mirror-lens/internal/api       253.924s
ok  github.com/zggnh12345/mirror-lens/internal/gateway   181.156s
ok  github.com/zggnh12345/mirror-lens/internal/discover    1.892s
```

## 3. 具名关闭集覆盖

| 集合 | 断言/用例数 | 结果 | 日志 |
|---|---:|---|---|
| store：SN05 / REALM-P1-03 / REALM-P1-04 | 3 PASS | rc=0 | `g4-06-named-store.log` |
| api：EP-P1-07 / REALM-P1-04 / EP-P0-02 | 9 PASS | rc=0 | `g4-07-named-api.log` |
| gateway：GW01 / OpenUpstream | 11 PASS | rc=0 | `g4-08-named-gateway.log` |
| db-migrate：Migrate / EP-P2-03 | 15 PASS | rc=0 | `g4-09-named-dbmigrate.log` |
| OB-02 额外 fail-closed 用例（Reviewer 补跑） | 3 PASS | rc=0 | `g3-ob02-failclosed-tests.log` |

注：`g4-08` 的 `TestOpenUpstream` 只命中 `TestOpenUpstreamCDN302`；关闭包另引的 `TestOpenUpstreamRejectsNonAllowlistedRedirectTarget` 不存在（G3 DOC-01）。真实的 fail-closed 判别由 `TestRedirectCDN302FixtureFailsClosed` 承担，已单列补跑通过。

## 4. 阻断项

**ENV-01（形式门禁阻断，非代码缺陷）**
- 关闭包 §4 同时要求 `CGO_ENABLED=0` 与 `go test -race`；Go 1.27.3 在 `CGO_ENABLED=0` 下直接拒绝：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`（rc=2，0s，未执行任何测试）。
- 以 `CGO_ENABLED=1` 对同一四包执行 race，rc=0、557s、4 包全 `ok`（`g4-05b`）。因此该阻断属环境/命令清单冲突，不是 race 失败。
- 处理建议：将 §4 的 race 行改为 `CGO_ENABLED=1 $GOROOT/bin/go test -race ...`，并在报告中保留本 ENV-01 说明后重跑；其余 8 项命令无需变更。

## 5. 说明

- 主控披露审查期间曾做短窗变异并还原。本报告 17:34 之后的 store 具名重跑与 race 补跑均在窗口后完成；`g4-04`（17:23–17:26）rc=0 亦未观察到失败。最终工作树干净。
- 本报告未使用任何历史日志冒充本轮结果；每条命令的日志均为本轮 `>` 重定向生成，时间戳见 `g4-summary.tsv`。
- 本轮没有 commit/tag/push。

## 6. 结论

**G4_FAIL（形式判定）**：9 项命令中 8 项 rc=0，`g4-05` 因 `CGO_ENABLED=0` 与 `-race` 冲突 rc=2；补跑 `CGO_ENABLED=1` 的 race 四包 rc=0。代码门禁（gofmt/vet/build/九包串行/四包 race/具名关闭集）实质全部通过；修正 ENV-01 后可判 G4_PASS。
