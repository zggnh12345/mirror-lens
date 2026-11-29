# G4 全量门禁原始记录（3.5.26 实施中）

- 分支：`feat/3.5.26-maintenance-fix`
- 代码来源：`/work`（golang:1.27.3 容器，源码由宿主工作树 docker cp 同步）
- 树一致性：交付工作树 19 个改动/新增 `.go` 文件与 `/work` 逐一 `sha256sum` 比对，`TREE_MATCH_MISMATCH=0`；`gofmt -l internal/` 为空。
- 说明：本目录保存全量门禁的**原始输出**。gofmt/build/vet 无输出即为空文件；
  test/race 的每个 `ok` 行见对应日志。退出码在下方 commands.txt 记录。
- 最终 HEAD 门禁须在交付提交前重跑；本记录锚定的是生成它那一刻的树。

## commands.txt

```
gofmt -w internal/                      ; GOFMT_RC=0
go build ./...                          ; BUILD_RC=0
go test ./... -count=1                  ; TEST_RC=0   (35 个包 ok，无 FAIL/panic)
go vet ./...                            ; VET_RC=0
CGO_ENABLED=1 go test -race ./... -count=1 ; RACE_RC=0   (35 个包 ok，无 DATA RACE)
bash scripts/check-version.sh --ref-type branch --tag feat/3.5.26-maintenance-fix  -> 3.5.26
bash scripts/check-version.sh --ref-type tag --tag v3.5.26                          -> 3.5.26
bash scripts/check-version.sh --ref-type tag --tag v3.5.26.1                        -> 拒绝（四段 tag）
grep -rn 'TouchProbe0' --include='*.go' .                                            -> NONE
git status --porcelain | grep -i schema                                              -> SCHEMA_UNCHANGED
```

## 版本门禁原始输出

```
=== branch mode ===
3.5.26
=== tag mode v3.5.26 ===
3.5.26
=== reject 4-segment ===
发布 tag 不是合法格式（需要 vX.Y.Z）: v3.5.26.1
REJECTED_OK
```
