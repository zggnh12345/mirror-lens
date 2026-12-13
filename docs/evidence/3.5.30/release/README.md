# 3.5.30 发布说明（候选：主流断点续传 + 恢复接力 + 发布同步精简）

- 版本：`internal/version.Version = "3.5.30"`（**未发布、未 tag、未部署**）
- 基线：3.5.29 `1ee450b69646d431ca5576302d59941d8a7ca963`
- 候选身份：§7 manifest SHA `74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`（931 文件、0 删除）
- G6 构建摘要（仅 Go/mod/sum）：`4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`
- 正式性能标准：`eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（未改动）
- 状态：**LOCAL_CANDIDATE_READY**（本地候选就绪 ≠ 已提交/已推送/已部署）

## 1. 这个版本改了什么

在 relay 候选基础上做两处实现优化，持久化语义不变：

1. `Publish` 成功路径去掉重复的 data `fdatasync`；完整 `fsync` 在 chmod 之后执行，同时覆盖数据与元数据；rename 后源/目标目录 sync 保留，并改为两个独立 goroutine 并行执行，任一失败仍如实返回。
2. 冷恢复的进度槽写入改为后台单写者（`SaveProgressAsync`）：`stateMu` 下取快照后交给单 goroutine 写 meta；`Publish`/`Drop`/`Release`/`Checkpoint` 在改状态前排空后台写入。首次恢复槽仍在 64MiB 进度点执行一次 `meta fsync + 目录 sync`；发布所需的数据/元数据/目录持久化屏障未删除，成功后清理残留 meta 不额外做目录 sync，由 Load 对缺 part fail-closed 兜底。

| 项 | 3.5.30 原候选 | 本候选 |
|---|---|---|
| 下载热路径 | 每窗口持久化屏障（fsync） | 无周期屏障（首次建槽一次例外） |
| 进度保存 | 精确 durable 窗口 32MiB | 每 ≤1s 或 ≤64MiB 尽力写；生产路径后台单写者，不阻塞正文 |
| 崩溃语义 | 保证最近 durable 窗口 | 最多丢 ~1s/64MiB 进度 |
| 恢复 meta | v1 单点 | v2（≤8 个历史进度点） |
| 成功后 | 额外整份 checkpoint + 发布 | 只走 `Publish`（chmod 后完整 fsync、rename、源/目标 dir sync），无重复 fdatasync |
| 恢复链候选源 | `ErrPolicyMissing` 直接中断整个恢复 | 候选源可切换到下一目标；官方 `sourceID=0` 仍 fail-closed |
| 完成后 | 清理 | 清理 meta/part |

跨源恢复接力仅用于既有预规划 target 列表，不新增 host/path/fallback、不跟随被拒 Location，终端错误（取消/预算/本地出口/超大）最高优先级，全文 SHA 校验保留。

## 2. 性能（正式 G6 `async-final`，两轮各 240 样本/侧，0 failures / 0 warnings）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 延迟 1.29 / 1.19 | — | — |
| 8MiB | 1.083 / 0.980 | 1.194 / 1.137 | 0.982 / 0.846 |
| 64MiB | 1.012 / 1.051 | 0.970 / 1.032 | 1.021 / 1.012 |
| 256MiB | 0.984 / 0.924 | 0.969 / 0.948 | 1.031 / 0.971 |

18 个真实吞吐格：平均 `1.0082×`、中位 `0.9978×`、最低 `0.8463×`、最高 `1.1944×`，9/18 格 ≥1.00×。正式门槛 `≥0.60×` 全部通过；256MiB/c1、c3 仍慢于 3.5.29，按 A 方案接受，不宣称逐格持平。8MiB/c8 第二轮 `0.846` 为单轮离群，第一轮 `0.982`，未挑轮次。

历史 `msv2`/`msv2c`/`msv2d` FAIL、`msv2e` PASS、`relay-final` 与 `sync1` 证据原样保留，均绑定旧身份/旧口径；当前结论只对应 `async-final`。

## 3. 兼容与降级

| 场景 | 行为 |
|---|---|
| v2 读 v1 meta | 接受，单点续传 |
| v1 读 v2 meta | 拒绝，丢弃进度，整份重下 |
| 文件比记录短 | 从新到旧找可验证点；都不行整份重下 |
| 文件比记录长 | 截断到所选点后校验前缀 SHA |
| 3.5.30 → 3.5.29 | 停机换二进制即可；缓存/残留文件不影响服务（G8 实机验证） |

## 4. 门禁状态

| 门 | 状态 |
|---|---|
| G0 基线 | PASS（重跑，RC 全 0） |
| G1 设计门 | READY（`sa-0-4721bcd5`，blockers 空）；契约旧措辞见 `../g1/contract-addendum-sync1.md`；async 实现见 `../g1/contract-addendum-async-final.md` |
| G2 实现 | 完成 |
| G3 代码复核 | READY：sync1 `deleg_6bf5fcca` + async `deleg_a4e77b49`，最终 blockers 空 |
| G4 候选门 | PASS：gofmt 空输出 + build/vet/test/race + named；final4 首轮工具链路径 RC=127（测试未启动，说明见 `../g4/g4-env-failure-note.md`），补齐后完整重跑 RC=0 |
| G5 受控验收 | CONTROLLED_PASS：`ab-bin-async-g6-final3` 真实 TCP 256MiB 续传节省 96,960,512 B / 篡改整份重下 |
| G6 正式性能 | PASS（`async-final`，两轮 0 failure/0 warning，判定器与独立复算一致，stat_delta=0） |
| G7 证据包 | 本目录 + `SHA256SUMS`（递归覆盖 g0…g8 与 release，自检通过） |
| G8 回滚 | PASS：3.5.29 同数据读回，恢复命名空间 258 项逐项一致 |

## 5. 身份复现

```sh
scripts/gen_candidate_identity.py --tree <候选树> --baseline <3.5.29 树> \
  --out /tmp/id-a --tag rel
scripts/gen_candidate_identity.py --tree <候选树> --baseline <3.5.29 树> \
  --out /tmp/id-b --tag rel
diff /tmp/id-a/candidate-manifest.txt /tmp/id-b/candidate-manifest.txt   # 必须无差异
diff /tmp/id-a/candidate-manifest.txt ../g4/candidate-manifest.txt        # 必须无差异
```

manifest 行格式 `<relpath> <mode> <sha256>`，`<mode>` 固定 `100644`/`100755`，与 umask/检出权限无关；摘要为逐行 manifest 的 SHA-256。`docs/evidence/**` 不入摘要。

## 6. 已知缺口

1. 产品书面接受：用户于 2026-12-13 授权接受第 1、2 项，§7 边界已落成书面记录 `release/product-acceptance.md`；第 4 项（发布/合并/推送/切生产）仍需独立授权。
2. 256MiB/c1、c3 仍低于 3.5.29；A 方案已接受该离散，平均 1.0082× 不等于全档持平。
3. 6 个旧 durable-window 契约测试被删改，属 R7 §5 明示的测试口径变更。
4. G8 运行中连接与多源/凭据差异迁移：原停机降级 G8 未覆盖，已用独立增强测试补齐并通过
   （`g8/inflight-cred-evidence.md`、`g8/inflight-cred-result.json`）：慢速 GET 中途 kill 候选模拟活跃连接被版本切换打断，
   降级后 3.5.29 正确服务且旧 `.part` 不污染；候选写入的多 source/token 行在降级后保留且明文 token 被 3.5.29 认证通过。
   代码层亦证伪迁移面（schema/sources/credwrite/store 与 3.5.29 逐字节一致，无新表/新列）。边界：不等于真实滚动更新/长连接保活，非掉电注入。
5. 测试收尾（可执行部分已完成）：staging 进程 SIGKILL + 重启恢复已验证，见 `release/hardkill-staging-evidence.md`；真实断电/内核崩溃注入本环境不可执行，作为边界保留，页缓存语义不构成掉电保证。
6. `Publish` rename 前失败会丢弃完整 part（下次整份重下）；`saveProgress` 失败会以 507
   中止当前恢复请求。两者不影响内容正确性，属已记录的可用性边界。
7. G3 观察：`metaSync` 故障注入缺独立用例；现有 `data-sync` 用例仍验证 seam 失败能在 rename 前中止。

## 7. 产品需书面接受

用户于 2026-12-13 授权接受以下边界（第 1 项），书面记录见 `release/product-acceptance.md`；第 2 项生产数据隔离验证见 `prod-verify/README.md`。发布前需产品明确接受以下边界：

- 下载正文热路径不做周期持久化屏障；崩溃最多丢最近 ≤1s 或 ≤64MiB 进度。
- 首次建立进度槽会发生一次 meta `fsync` + rename + 目录 `dirsync`（每对象一次）。
- 3.5.29 读 3.5.30 残留进度会整份重下（安全降级），不会读到错误内容。
- 测试收尾：已完成 staging 进程 SIGKILL + 重启恢复验证（`release/hardkill-staging-evidence.md`）；真实断电/内核崩溃未覆盖，页缓存语义不构成掉电保证。
- 成功发布只做一次完整 `fsync`（数据+元数据），不额外执行独立 `fdatasync`。
