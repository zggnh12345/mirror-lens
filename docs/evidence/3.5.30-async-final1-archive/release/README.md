# 3.5.30 发布说明（候选：主流断点续传 + 恢复接力 + 发布同步精简）

- 版本：`internal/version.Version = "3.5.30"`（**未发布、未 tag、未部署**）
- 基线：3.5.29 `1ee450b69646d431ca5576302d59941d8a7ca963`
- 候选身份：§7 manifest SHA `df4715500c320d9cc27f4eb297fb91bad922699f46d59add8298a9c5ebc296f7`（930 文件、0 删除）
- G6 构建摘要（仅 Go/mod/sum）：`c8cebc6830cf512d5a115a6f7845fd80f060e51fcff47968fe6ede2655201fcf`
- 正式性能标准：`eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（未改动）
- 状态：**LOCAL_CANDIDATE_READY**（本地候选就绪 ≠ 已提交/已推送/已部署）

## 1. 这个版本改了什么

在 relay 候选基础上做两处实现优化，持久化语义不变：

1. `Publish` 成功路径去掉重复的 data `fdatasync`；完整 `fsync` 在 chmod 之后执行，同时覆盖数据与元数据；rename 后源/目标目录 sync 保留，并改为两个独立 goroutine 并行执行，任一失败仍如实返回。
2. 冷恢复的进度槽写入改为后台单写者（`SaveProgressAsync`）：`stateMu` 下取快照后交给单 goroutine 写 meta；`Publish`/`Drop`/`Release`/`Checkpoint` 在改状态前排空后台写入。首次恢复槽仍在 64MiB 进度点执行一次 `meta fsync + 目录 sync`，未删除任何持久化屏障。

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
| 31B | 延迟 1.13 / 1.17 | — | — |
| 8MiB | 1.076 / 0.997 | 1.041 / 0.952 | 1.650 / 0.998 |
| 64MiB | 1.006 / 0.990 | 0.961 / 1.074 | 0.938 / 0.992 |
| 256MiB | 0.948 / 0.970 | 0.988 / 0.953 | 1.012 / 0.933 |

18 个真实吞吐格：平均 `1.0265×`、中位 `0.9908×`、最低 `0.9325×`、最高 `1.6499×`，6/18 格 ≥1.00×。正式门槛 `≥0.60×` 全部通过；256MiB/c1、c3 与 64MiB/c8 仍慢于 3.5.29，按 A 方案接受，不宣称逐格持平。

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
| G3 代码复核 | READY：`deleg_6bf5fcca` task-0，blockers 空；Publish 同步改动通过只读复核 |
| G4 候选门 | PASS：gofmt 空输出 + build/vet/test/race + named；首轮即 RC=0 |
| G5 受控验收 | CONTROLLED_PASS：`ab-bin-async-final` 真实 TCP 256MiB 续传节省 96,468,992 B / 篡改整份重下 |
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

1. G1 最终只读复核 READY，但对外发布仍需产品书面接受与用户授权。
2. 256MiB/c1、c3 与 64MiB/c8 仍低于 3.5.29；A 方案已接受该离散，平均 1.0265× 不等于全档持平。
3. 6 个旧 durable-window 契约测试被删改，属 R7 §5 明示的测试口径变更。
4. G8 未覆盖运行中连接与多源/凭据差异迁移。
5. 未做真实断电/内核崩溃注入；崩溃语义靠故障注入测试与设计论证。
6. `Publish` rename 前失败会丢弃完整 part（下次整份重下）；`saveProgress` 失败会以 507
   中止当前恢复请求。两者不影响内容正确性，属已记录的可用性边界。
7. G3 观察：`metaSync` 故障注入缺独立用例；现有 `data-sync` 用例仍验证 seam 失败能在 rename 前中止。

## 7. 产品需书面接受

发布前需产品明确接受以下边界（本候选不自行宣称已接受）：

- 下载正文热路径不做周期持久化屏障；崩溃最多丢最近 ≤1s 或 ≤64MiB 进度。
- 首次建立进度槽会发生一次 meta `fsync` + rename + 目录 `dirsync`（每对象一次）。
- 3.5.29 读 3.5.30 残留进度会整份重下（安全降级），不会读到错误内容。
- 未做真实断电注入；页缓存语义不构成掉电保证。
- 成功发布只做一次完整 `fsync`（数据+元数据），不额外执行独立 `fdatasync`。
