# 3.5.30 发布说明（候选：主流断点续传 + 恢复接力）

- 版本：`internal/version.Version = "3.5.30"`（**未发布、未 tag、未部署**）
- 基线：3.5.29 `1ee450b69646d431ca5576302d59941d8a7ca963`
- 候选身份：§7 manifest SHA `c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`（930 文件、0 删除）
- G6 构建摘要（仅 Go/mod/sum）：`30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`
- 正式性能标准：`eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（未改动）
- 状态：**LOCAL_CANDIDATE_READY**（本地候选就绪 ≠ 已提交/已推送/已部署）

## 1. 这个版本改了什么

把 3.5.30 原候选的「周期性 checkpoint + data/meta/dir fsync」换成主流工具的
「尽力而为进度保存」，并在恢复链修复候选源跨 Origin 被拒导致的 502：

| 项 | 3.5.30 原候选 | 本候选 |
|---|---|---|
| 下载热路径 | 每窗口持久化屏障（fsync） | 无周期屏障（首次建槽一次例外） |
| 进度保存 | 精确 durable 窗口 32MiB | 每 ≤1s 或 ≤64MiB 尽力写 |
| 崩溃语义 | 保证最近 durable 窗口 | 最多丢 ~1s/64MiB 进度 |
| 恢复 meta | v1 单点 | v2（≤8 个历史进度点） |
| 核验失败 | 报错/保留 | 丢弃进度，整份重下 |
| 成功后 | 额外整份 checkpoint + 发布 | 只走 `Publish`（data sync/完整 fsync/rename/dir sync），无重复 fdatasync |
| 恢复链候选源 | `ErrPolicyMissing` 直接中断整个恢复 | 候选源可切换到下一目标；官方 `sourceID=0` 仍 fail-closed |
| 完成后 | 清理 | 清理 meta/part |

跨源恢复接力仅用于既有预规划 target 列表，不新增 host/path/fallback、不跟随被拒 Location，
终端错误（取消/预算/本地出口/超大）最高优先级，全文 SHA 校验保留。

## 2. 性能（正式 G6 `relay-final`，两轮各 240 样本/侧，0 failures）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 0.997 / 0.871 | — | — |
| 8MiB | 1.024 / 0.923 | 0.986 / 1.067 | 0.891 / 0.856 |
| 64MiB | 0.967 / 0.995 | 0.976 / 0.966 | 0.995 / 0.930 |
| 256MiB | 0.945 / 0.901 | 1.029 / 0.853 | 0.970 / 0.867 |

最薄门禁为第二轮 256MiB/c3 读放大（门槛 = 1.279×实测），无单元过线；
旧 `msv2`/`msv2c`/`msv2d` FAIL 与 `msv2e` PASS 原样保留，均为旧身份/旧口径。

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
| G1 设计门 | **READY**：任务书修订后重审 `deleg_0491f843` blockers 空，冻结记录见 `../g1/freeze-record.md` |
| G2 实现 | 完成 |
| G3 代码复核 | **READY**：`deleg_bc39e73c` blockers 空；非阻断项记录在 `../g3/` |
| G4 候选门 | PASS：gofmt 空输出 + build/vet/test/race + named；首轮 race 并发干扰失败原件保留，空闲重跑 RC=0 |
| G5 受控验收 | CONTROLLED_PASS：`ab-bin-relay-final` 真实 TCP 256MiB 续传节省 96,927,744 B / 篡改整份重下 |
| G6 正式性能 | PASS（`relay-final`，判定器与独立复算一致，stat_delta=0） |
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

manifest 行格式 `<relpath> <mode> <sha256>`，`<mode>` 固定 `100644`/`100755`，与 umask/检出权限无关；
摘要为逐行 manifest 的 SHA-256。`docs/evidence/**` 不入摘要，因此任务书/证据文档修订不改变候选身份。

## 6. 已知缺口

1. G1 已 READY，冻结记录见 `../g1/freeze-record.md`；对外发布仍需产品书面接受与用户授权。
2. 6 个旧 durable-window 契约测试被删改，属 R7 §5 明示的测试口径变更。
3. G8 未覆盖运行中连接与多源/凭据差异迁移。
4. 未做真实断电/内核崩溃注入；崩溃语义靠故障注入测试与设计论证。
5. `Publish` rename 前失败会丢弃完整 part（下次整份重下）；`saveProgress` 失败会以 507
   中止当前恢复请求。两者不影响内容正确性，属已记录的可用性边界。
6. G4 首轮 race 在并发构建负载下 `TestDockerCandidateLatency` P99 315ms > 250ms，
   空闲重跑通过；失败原件与重跑日志都在 `../g4/`，未移动门槛。

## 7. 产品需书面接受

发布前需产品明确接受以下边界（本候选不自行宣称已接受）：

- 下载正文热路径不做周期持久化屏障；崩溃最多丢最近 ≤1s 或 ≤64MiB 进度。
- 首次建立进度槽会发生一次 meta `fsync` + rename + 目录 `dirsync`（每对象一次）。
- 3.5.29 读 3.5.30 残留进度会整份重下（安全降级），不会读到错误内容。
- 未做真实断电注入；页缓存语义不构成掉电保证。
