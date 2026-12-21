# 3.5.36 G2 测试矩阵

## 冻结具名测试覆盖

来源：`docs/3.5.36-unattended-delivery-R0.7.md` §11（冻结 135 项，与 R0.5/R0.6 集合相同）；逐项清单：`g2/test-manifest.tsv`。

| 章节 | 冻结数 | 实现/存在 | 缺失 | 执行证据 |
| --- | ---: | ---: | ---: | --- |
| §11.1 状态机/基础契约 | 19 | 19 | 0 | `g4/test.log` / `g4/race.log` / `g4/targeted-repeat.log` |
| §11.2 Range/Digest/身份/边界 | 20 | 20 | 0 | 同上 |
| §11.3 探测、接管、放弃与竞态 | 37 | 37 | 0 | 同上 |
| §11.4 RecoverySession/写入与结算 | 17 | 17 | 0 | 同上 |
| §11.5 Docker Blob 接入 | 8 | 8 | 0 | 同上 |
| §11.6 故障、取消与异常终止 | 13 | 13 | 0 | 同上 |
| §11.9 G0 缺陷回归 | 12 | 12 | 0 | 同上 |
| §11.10 P0 调度回归 | 9 | 9 | 0 | 同上 |
| **合计** | **135** | **135** | **0** | `g4/named-tests.log`、`g4/named-expected.txt`、`g4/test-names.txt`、`g4/named-missing.txt` |

- 存在性实跑：`g4/named-expected.txt` 135 行，`g4/test-names.txt` 2486 行，`g4/named-missing.txt` 0 行。
- 新增具名测试文件：`ho_missing_a_test.go`、`ho_missing_a2_test.go`、`ho_missing_b_test.go`、`ho_missing_c1_test.go`、`ho_missing_c2_test.go`、`ho_missing_d1_test.go`、`ho_missing_d2_test.go`；测试均为真实契约断言，无 `t.Skip`、空断言或伪测试。
- 默认开关：`g4/switch-default.log` 中非测试文件 `ZeroStallBlobHandoverEnabled...true` grep 无输出（RC=1）；默认值 `false` 并由 `TestZeroStallBlobHandoverDisabledByDefault` 断言。

## 工程门禁（最终提交 `d769020`）

| 门禁 | 结果 | 日志 |
| --- | --- | --- |
| `gofmt -l .` | RC=0，无输出 | `g4/gofmt.log` |
| `go vet ./...` | RC=0 | `g4/vet.log` |
| `go build ./...` | RC=0 | `g4/build.log` |
| `go test -count=1 ./...` | RC=0（238s） | `g4/test.log` |
| `go test -race -count=1 ./...` | RC=0（350s） | `g4/race.log` |
| `-count=20` 定向重复 | 运行中/见 `g4/targeted-repeat.log` 最终 RC | `g4/targeted-repeat.log` |
| 回滚演练 | 运行中/见 `g4/rollback.log` | `g4/rollback.log` |
| 版本/静态二进制 | `check-version` 3.5.36 RC=0；静态二进制 SHA-256 见 `g4/static-binary.log` 与 `final/candidate-manifest.txt` | `g4/check-version.log`、`g4/static-binary.log` |

## G5 / G6 状态

- G5 机制：PASS（§11.8 十项 + D-7；见 `g5/runtime-summary.md`）；实际提速：NOT_DEMONSTRATED（源池 69/54/88/638 均 NOT_VERIFIED，未访问生产源）。
- G6 总体：INCONCLUSIVE（正式 base-vs-cand 9/9 PASS、诊断预算 3/3 PASS，但 A/A cand 重跑一次仍未通过 `BenchmarkAddSourceHostG6` ns P50 5% 门槛；见 `g6/PERFORMANCE.md`、`g6/summary.json`）。
