# 3.5.30 发布说明（候选：主流断点续传）

- 版本：`internal/version.Version = "3.5.30"`（未发布、未 tag、未部署）
- 基线：3.5.29 `1ee450b69646d431ca5576302d59941d8a7ca963`
- 候选身份：§7 全文件摘要 `e1cd9ad12b98681cc115a7dab929077e8198331e79bba2eca8ac5519b7ebb20c`（930 文件、0 删除）
- G6 构建摘要（仅 Go/mod/sum）：`8a1fa5412aa3d7a95b944dab365b65daeba2523e44370ec4b5de733cd988a9ae`
- 正式性能标准：`eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（未改动）

## 1. 这个版本改了什么

把 3.5.30 原候选的「周期性 checkpoint + data/meta/dir fsync」换成主流工具的
「尽力而为进度保存」：

| 项 | 3.5.30 原候选 | 本候选 |
|---|---|---|
| 下载热路径 | 每窗口持久化屏障（fsync） | 无周期屏障（首次建槽一次例外） |
| 进度保存 | 精确 durable 窗口 32MiB | 每 ≤1s 或 ≤64MiB 尽力写 |
| 崩溃语义 | 保证最近 durable 窗口 | 最多丢 ~1s/64MiB 进度 |
| 恢复 meta | v1 单点 | v2（≤8 个历史进度点） |
| 核验失败 | 报错/保留 | 丢弃进度，整份重下 |
| 成功后 | 额外整份 checkpoint + 发布 | 只走 `Publish`（chmod 后完整 fsync、rename、源/目标 dir sync），无重复 fdatasync |
| 完成后 | 清理 | 清理 meta/part |

## 2. 性能（正式 G6 `msv2e`，两轮各 240 样本/侧，0 failures）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 1.025 / 0.977 | — | — |
| 8MiB | 1.072 / 1.047 | 0.965 / 0.862 | 0.952 / 0.767 |
| 64MiB | 1.014 / 1.010 | 1.039 / 1.021 | 0.966 / 1.018 |
| 256MiB | 0.936 / 0.968 | 0.998 / 0.917 | 0.990 / 0.934 |

最薄单元 8MiB/c8 第二轮 0.767（门槛 0.60）。对照 3.5.30 原候选 256MiB/c3
为 0.466（FAIL）。`msv2`/`msv2c`/`msv2d` 的 FAIL 与修复过程均保留在 `../g6/`。

## 3. 兼容与降级

| 场景 | 行为 |
|---|---|
| v2 读 v1 meta | 接受，单点续传 |
| v1 读 v2 meta | 拒绝，丢弃进度，整份重下 |
| 文件比记录短 | 从新到旧找可验证点；都不行整份重下 |
| 文件比记录长 | 截断到记录长度后校验 |
| 3.5.30 → 3.5.29 | 停机换二进制即可；缓存/残留文件不影响服务（G8 实机验证） |

## 4. 门禁状态

| 门 | 状态 |
|---|---|
| G0 基线 | PASS（重跑，RC 全 0） |
| G1 设计门 | **READY_TO_FREEZE**：材料已按复核意见收口，冻结记录见 `g1/freeze-record.md` |
| G2 实现 | 完成 |
| G3 代码复核 | **PASS**（最终树，`deleg_c500fbb2` task-0，blockers 空；非阻断项记录在 `../g3/`） |
| G4 候选门 | PASS：build/vet/gofmt/test/race；count20 gateway 1020 / cache 420；delta 100 RUN |
| G5 受控验收 | PASS：`ab-bin-final3` 真实 TCP 续传/篡改重下 |
| G6 正式性能 | PASS（`msv2e`，独立复算一致） |
| G7 证据包 | 本目录 + `SHA256SUMS`（递归覆盖 g0…g8 与 release，自检通过） |
| G8 回滚 | PASS：脚本离线测试 + 3.5.29 实机读回 |

## 5. 身份复现

```sh
scripts/gen_candidate_identity.py --tree <候选树> --baseline <3.5.29 树> \
  --out /tmp/id-a --tag rel
scripts/gen_candidate_identity.py --tree <候选树> --baseline <3.5.29 树> \
  --out /tmp/id-b --tag rel
diff /tmp/id-a/candidate-manifest.txt /tmp/id-b/candidate-manifest.txt   # 必须无差异
diff /tmp/id-a/candidate-manifest.txt ../g4/candidate-manifest.txt        # 必须无差异
```

manifest 行格式 `<relpath> <mode> <sha256>`，`<mode>` 固定为 `100644` 或 `100755`；交付树统一 `chmod 644` 普通文件、`chmod 755` `scripts/*.sh|*.py`，干净检出后须先做同一规范化。已在临时 git 干净检出上复现同一 manifest 与摘要。
（仅看可执行位），与 umask/检出权限无关；摘要为逐行 manifest 的 SHA-256。

## 6. 已知缺口

1. G1 已 `READY_TO_FREEZE`，冻结记录见 `g1/freeze-record.md`；对外发布仍需产品书面接受与用户授权。
2. 6 个旧 durable-window 契约测试被删改，属 R7 §5 明示的测试口径变更。
3. G8 未覆盖运行中连接与多源/凭据差异迁移。
4. 未做真实断电/内核崩溃注入；崩溃语义靠故障注入测试与设计论证。
5. `Publish` rename 前失败会丢弃完整 part（下次整份重下）；`saveProgress` 失败会以 507
   中止当前恢复请求。两者不影响内容正确性，属已记录的可用性边界。

## 7. 产品需书面接受

发布前需产品明确接受以下边界（本候选不自行宣称已接受）：

- 下载正文热路径不做周期持久化屏障；崩溃最多丢最近 ≤1s 或 ≤64MiB 进度。
- 首次建立进度槽会发生一次 meta `fsync` + rename + 目录 `dirsync`（每对象一次）。
- 3.5.29 读 3.5.30 残留进度会整份重下（安全降级），不会读到错误内容。
- 未做真实断电注入；页缓存语义不构成掉电保证。
