# G4 r04 静态门汇总（HEAD fc06e21a045e7d58bf92a2735640a84237226ce3）

- Repo: `/opt/data/cache/scratch/ml-3.5.36/repo`，branch `feat/3.5.37-parallel-handover`
- GO: `/opt/data/cache/scratch/toolchain/go/bin/go`（go1.27.3 linux/amd64）
- Env: `GOPATH=/opt/data/cache/scratch/g0-gopath GOCACHE=/opt/data/cache/scratch/g0-gocache GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`
- 范围：仅静态门（prod-zero-diff / gofmt / vet / build / version / static-binary）。未跑全量 test / race / count20（主控后续分派）。未改任何仓库源码，未 commit（新日志均为 untracked）。

| # | 项 | 结果 | RC | 日志 (repo 内) | 日志 SHA256 |
|---|---|---|---|---|---|
| 1 | prod-zero-diff vs 6c5a497（排除 docs/evidence） | PASS | 0 | `docs/evidence/3.5.37/g4/prod-zero-diff-r04.log` | `48fcc681fe69e2ebe893bf2af65ebe150230d10fd6715b3e755f718ec28af4b3` |
| 2 | `gofmt -l .` 全仓 | **FAIL**（RC=0 但 stdout 非空，按“stdout/stderr 均空才 PASS”判 FAIL） | 0 | `docs/evidence/3.5.37/g4/gofmt-r04.log` | `dc1899e59baed835304b43349537bb1d5f744eda16e1e201d050555726163d27` |
| 3 | `go vet ./...` | PASS | 0 | `docs/evidence/3.5.37/g4/vet-r04.log` | `d092170a8594d3aa813c2811d9049174db890d67129576c8fa2efb12afef9622` |
| 4 | `go build ./...` | PASS | 0 | `docs/evidence/3.5.37/g4/build-r04.log` | `89020bf0232b771e5faa096eeb0bda7b7d4df20ebd03f1b367d4bc41cc03afda` |
| 5 | version 常量 + check-version.sh | PASS | 0 | `docs/evidence/3.5.37/g4/version-r04.log` | `952a595adef03de153080cee8863abe1e65c0cb33601143346169f1a00ebc33f` |
| 6 | static binary (CGO=0, readelf 无 dynamic, --version 回读) | PASS | 0 | `docs/evidence/3.5.37/g4/static-binary-r04.log` | `308748cca431481575f99bfd354856d12f1fb4a0094532ea372e004615ba764d` |

每日志首行 `HEAD=fc06e21a045e7d58bf92a2735640a84237226ce3` + 完整 ARGV，末行 `RC=`（已回读核验）。

## 逐项要点

1. **prod-zero-diff PASS**：`git diff 6c5a497..HEAD` 共 23 文件、2660 insertions，全部位于 `docs/`（2 个 taskbook）+ `docs/evidence/3.5.37/g1|g6/`；排除 `docs/` 后生产域 diff 字节数 = 0，name-only 为空。生产代码与 6c5a497 逐字节一致得到实证。
2. **gofmt FAIL（须主控裁决）**：`gofmt -l .`（RC=0）stdout 唯一一行：`docs/evidence/3.5.37/g6/amplified-confirm/ttfb-harness-main.go`（struct tag 对齐空格，`gofmt -d` 已确认）。该文件是已提交的 G6 evidence harness，非生产代码；生产域 gofmt（`git ls-files '*.go'` 排除 `docs/evidence/`）干净无输出。按任务字面定义（全仓 stdout/stderr 均空才 PASS）此项判 FAIL——修复方式是主控决定：(a) gofmt 该 evidence 文件后补提，或 (b) 正式豁免 docs/evidence 后重跑。本任务禁改源码，未擅自修复。
3. **vet PASS**：`go vet ./...` 无输出，RC=0。
4. **build PASS**：`go build ./...` 无输出，RC=0。
5. **version PASS**：`internal/version/version.go:13 const Version = "3.5.37"`；`scripts/check-version.sh --ref-type branch --tag main` 输出 `3.5.37`，RC=0。
6. **static-binary PASS**：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/ml-r04 .` RC=0；`readelf -d` → `There is no dynamic section in this file.`，`readelf -h` Type=EXEC；`/tmp/ml-r04 --version` → `mirror-lens 3.5.37 commit=unknown built=unknown`（-buildvcs=false，故 commit=unknown，符合预期）。二进制 SHA256=`126910dba736d024489a73609a7d16cdc6edff9285c8e1fdf606ac964b05ef08`，大小 24306123 字节。注：主机无 `file` 命令，日志中以 readelf -h 替代并已注明。

## 结论

- 6 项中 5 PASS、1 FAIL（gofmt）。唯一 FAIL 位于 `docs/evidence/` 内已提交的 G6 harness，非生产代码；生产域 gofmt/vet/build/version/static 全部干净。
- 工作树回读：`git status --porcelain -- docs/evidence/3.5.37/g4/` 仅新增 untracked 日志；`git diff --stat` 为空——源码零改动、未 commit。
