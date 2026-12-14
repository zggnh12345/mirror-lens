# 3.5.31 证据包

被测提交：见 `gates/head.txt`（`GATE_HEAD=`）。代码基线 `3.5.30` = `efeee6b`。

**归属键 = 代码摘要**（`CODE_DIGEST`）。可复现的精确规则：

1. `git ls-files` 取全部 tracked 文件，去掉以 `docs/` 开头的；
2. 按路径字节序排序（`sort`）；
3. 每行 `"<sha256>  <path>"`（两个空格），行间用单个 `
` 连接，**末尾不加换行**；
4. 对整个字符串再取 sha256。

排除 `docs/` 是为了让「补文档/补证据」不改变代码归属键；证据包由后续 docs
提交更新，`CODE_DIGEST` 不变（`head.txt` 的 `NOTE` 字段写明）。

门禁日志 `test/race/count20/build/vet/gofmt` 全部绑定 `GATE_HEAD=CODE_HEAD`。

## 目录

| 路径 | 内容 |
| --- | --- |
| `gates/head.txt` | `CODE_HEAD` / `GATE_HEAD` / `CODE_DIGEST` / `CODE_FILES` / Go 与内核版本 |
| `gates/gofmt.txt` | `gofmt -l .` 输出（必须为空） |
| `gates/build.txt` / `gates/vet.txt` | `go build ./...` / `go vet ./...` 退出码 |
| `gates/test.log` | `go test ./... -p 1 -count=1` 全量（包级串行；墙钟 244s ≥ 各包 ok 之和 237.687s） |
| `gates/race.log` | `go test -race ./internal/gateway ./internal/cache ./internal/metrics` |
| `gates/count20.log` | 新增具名测试 `-count=20` |
| `acceptance/accept-v31-final.json` | 3.5.31 真机：冷拉/断流/续传/命中 + 指标 |
| `acceptance/accept-v30.json` | 3.5.30 同场景对照（原镜像） |
| `acceptance/range-at-diff.txt` | 同一份库快照，`range_cap=0` 源的 `range_at` 对比（本轮 2 台 vs 0 台） |
| `acceptance/snapshot-proof.txt` | 两个实例**复制时刻**的 DB 副本 sha256 / integrity_check / 源数（跑完后副本必然分叉，不能按事后文件重算） |
| `acceptance/repeat-resume.txt` | 每实例 3 轮的续传耗时重复测量（用于排除回归） |
| `acceptance/accept_blob.py.txt` | 产生上述 JSON 的验收脚本原文（含断流点、`REPO` 参数与指标存在性列表） |
| `acceptance/gen_block.py.txt` | 由两份 JSON + 实例 DB 生成文档验收表的脚本原文 |
| `bin-identity.txt` | 验收二进制 SHA-256 与 `-version` 回读（二进制本身不入库） |

## 真机验收环境

- 宿主：NAS，内核 6.18；两个实例各自挂载**同一份生产库快照**（`docker cp` 导出后
  `PRAGMA integrity_check` = ok），cache 目录独立为空。
- 3.5.31：原 `3.5.30` 镜像 + 本版静态二进制覆盖挂载 `/usr/local/bin/mirror-lens`
  （`CGO_ENABLED=0`，`readelf` 无 interpreter），端口 18080。
- 3.5.30：原镜像原二进制，端口 18081。
- 上游：真实公网镜像源（库内现有源表），未使用任何 mock。
- 断流方式：读到 `min(1MiB, 层大小/3)` 后关闭连接（模拟客户端中断），不是 `--max-time`
  撞运气；本次两个实例都停在 716,257B（= 2,148,771/3）。
- 同一对象比较：两边都拉 `library/busybox`，冷拉 `1.36`、续传 `1.35`，同一库快照。
  复现命令（脚本原文见 `acceptance/accept_blob.py.txt`）：
  `python3 accept_blob.py http://<实例>:8080 1.36 1.35 8 library/busybox`

## 结论边界

- 冷拉/续传耗时单次样本波动很大（同一对象冷拉 1.8s–29.9s、续传 6.1s–40.9s），因此另附
  `repeat-resume.txt`：每实例 3 轮、两版区间重叠，单次 85.7s 不是可复现的回归。
  **本包仍不据此下吞吐结论**，只用它证明功能与指标。
- `recovery_state_preserved_total` 在真机为 0：该分支要求「tryRecovery 检查之后、
  streamBody 取锁之前」有人 checkpoint 出有效进度，属窄窗口竞态，由具名单测
  `TestColdStreamPreservesExistingRecoveryState` 覆盖，真机只证明没有误触发。
- `auth_policy_missing_reason_total` 在验收窗口无样本：窗口内没有策略缺失事件。
  各调用点由 `TestWithRegistryPolicyRecordsReason` 与 metrics 包单测覆盖。
- CDN allowlist 增补已并入本版本，见 `allowlist/`（两条精确 Host；未列 Host 仍 fail closed）。
