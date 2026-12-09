# 3.5.28 全仓 G4 报告（任务书 §10.4 口径）

## 1. 身份绑定

| 字段 | 值 |
|---|---|
| `FINAL_CODE_SHA` | `22c22050be17b6ac9b8fcdb5080cc039d7592e93` |
| `DOCUMENT_HEAD_SHA`（本报告提交前 HEAD） | `50abec76a896101895bace8118f5a875146ce579` |
| `CODE_BASELINE_SHA`（G0 历史基线） | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| `ACTIVE_TASKBOOK_BLOB_SHA` | `1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a` |
| `TASKBOOK_FILE_SHA256` | `e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f` |
| `TASKBOOK_COMMIT_SHA` = `ACTIVE_TASKBOOK_COMMIT_SHA` | `926f190a37e5ec360cafcc5eb11d79cda4e54e25` |
| `UI_REVISION_BLOB_SHA` | `e591090f2ded6bdb2c9e51752bfec74a8e1748c0` |
| `UI_EFFECTIVE_SPEC_BLOB_SHA` | `257091837625f3b87cc329ad9373056afcb3a400` |
| `UI_SPEC_BLOB_SHA`（§13.1 必填；UI 走正式合并路径） | `257091837625f3b87cc329ad9373056afcb3a400`（与 `UI_EFFECTIVE_SPEC_BLOB_SHA` 同值；另见 `../g1/UI-MERGE-RECORD.md:14-16`） |
| 工具链 | `go1.27.3 linux/amd64`，`GOTOOLCHAIN=local`，`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go` |
| 环境 | `GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`TMPDIR=/tmp`；test 用 `CGO_ENABLED=0`，race 用 `CGO_ENABLED=1` |
| 执行者 | Hermes 主控（实施者）；独立 Reviewer 判定见 `../g3/G3-REPORT-FINAL.md`、`../g3/G4-REPORT-FINAL.md` |
| 工作树 | `git status --short` 为空（本报告提交前）；`git diff --name-only 22c2205..HEAD -- . ':(exclude)docs'` 为 0 行 |

上述任务书身份字段均与 `docs/drafts/3.5.28-r29/3.5.28-R0.29-身份清单.txt` 逐字核对一致（`TASKBOOK_FILE_SHA256` 由 `sha256sum` 实测复算）。

**文档 HEAD 前移登记（§26.6）**：`DOCUMENT_HEAD_SHA` 为出具本报告时的 HEAD（`50abec7`）。此后又有 2 个仅 docs 的提交：`ecae22c`（本报告归档）、`6ac835b`（G5 真实环境证据归档）。截至 `6ac835b`，`git diff --name-only 22c22050be17b6ac9b8fcdb5080cc039d7592e93..6ac835b -- . ':(exclude)docs'` 为 **0 行**，代码树等价；当前实际 HEAD 可由 `git rev-parse HEAD` 复核，任何后续提交若同样仅动 `docs/`，即维持等价，若动了非 docs 文件则本报告失效需重出。

## 2. 最终代码 SHA 全仓命令与结果

执行目录：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`，时间 2026-12-09（CST）。

| # | 命令 | 退出码 | 时间 | 原始日志（SHA-256） |
|---|---|---|---|---|
| 1 | `gofmt -l .` | 0 | 2026-12-09 18:47 | `g4-full-test-tail.log` 内 `GOFMT_RC=0`（`881c69523b6016a8ecef3376346ceecbb3c21870e68bd8e630ba70942ffb8961`） |
| 2 | `git diff --check` | 0 | 同上 | 同上 `DIFFCHECK_RC=0` |
| 3 | `go build ./...` | 0 | 同上 | 同上 `BUILD_RC=0` |
| 4 | `go vet ./...` | 0 | 同上 | 同上 `VET_RC=0` |
| 5 | `CGO_ENABLED=0 go test ./... -count=1 -timeout=90m` | **0** | 18:48:49 → 18:50:48（119s） | `g4-full-complete.log`（`09cd4f8ba0a8ad8dc088f733d03e3ce8d0d08d7ee8fcb949226c426307b227bc`） |
| 6 | `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` | **0** | 18:50:48 → 18:55:22（274s） | 同上 `g4-full-complete.log` |

`g4-full-complete.log` 内容：`TEST_RC=0`、`RACE_RC=0`，`ok` 行 72 条、`FAIL` 行 0 条。首次跑的截尾副本一并归档：`g4-full-test-tail.log`、`g4-full-race-tail.log`（SHA-256 见上表与目录内 `sha256sum`）。

## 3. G0 基线对照（§10.4 要求）

基线 worktree：`/opt/data/cache/scratch/ml3528-g0-baseline`，`HEAD=a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`（`CODE_BASELINE_SHA`，detached）。

| 命令 | 退出码 | 结果 |
|---|---|---|
| `gofmt -l .` | 0 | 无输出 |
| `go build ./...` | 0 | 通过 |
| `go vet ./...` | 0 | 通过 |
| `CGO_ENABLED=0 go test ./... -count=1 -timeout=90m` | **0** | `FAIL` 0 条 |
| `CGO_ENABLED=1 go test -race ./internal/store ./internal/api ./internal/gateway ./internal/discover -count=1` | **0** | 四包全 ok |

原始日志：`g0-baseline-test.log`（`2701cc3ea918777d3ce097ffe08c4eba78f4aef6a9ba00be157b242ad0fb1cc9`）。

**对照结论**：G0 基线既有失败 0 条，最终 SHA 既有/新增失败 0 条——无新增失败，无被掩盖的既有失败。基线 race 仅覆盖四包（基线轮次口径），最终 SHA 的 race 为全仓 `./...`，范围更大。

## 4. 与首轮九包 G4 的关系

`../g3/G4-REPORT-FINAL.md` 的九包+四包 race 是首轮独立 Reviewer 实测；本报告按 §10.4 把口径补齐全仓 `./...` 与全仓 `-race`，两者结论一致（均 0 失败）。具名关闭集 45/45 见 `../g3/logs/g4-final-summary.tsv`。

## 5. 边界

本报告只覆盖本地可执行门禁与 G0 对照；§10.5 G5 真实环境（浏览器、真实 Registry、真实 SQLite 并发生命周期）另见 `../real-environment/`。未执行 push/tag/release/deploy，未接触生产凭据与生产数据。
