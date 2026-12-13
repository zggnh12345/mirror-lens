# 任务书 R6 增补：恢复 meta v2（历史文档；内容已并入 R7 §3）

状态：**历史实现描述（2026-12-12）**。meta v2 的字段与读口径已并入
`taskbook-r7-release-scope.md` §3；本文仅作沿革记录。与 R7 冲突时以 R7 为准：
§4.4「完成/发布路径仍执行最终 Checkpoint」已被 R7 §2 废止（成功路径不 checkpoint）。

## 1. 变更摘要

R5 §2 只定义 v1 单点 meta。候选实现需要「文件比最新记录短时退到较旧可验证点续传」，
单点不足，故升级为 v2。v2 仍然是**进度记录格式**升级，不是回到精确 durable checkpoint。

| 项 | v1（R5 §2） | v2（本增补） |
|---|---|---|
| `version` | 1 | 2 |
| 进度点 | 顶层 `have` / `prefix_sha256` 单点 | `samples` 数组，0–8 条；顶层字段保留且恒等于末条 |
| 体积上限 | 16384 B | 16384 B（不变） |
| 落盘容器 | 旧实现单 JSON | 2×64KiB 槽容器（128KiB），见 §2.2 |
| 旧端读新 | — | 拒绝 → 丢弃进度 → 整份重下 |
| 新端读旧 | — | 接受 → 退化为单点 |

## 2. 磁盘格式

### 2.1 逻辑字段（`cache.RecoveryMeta`）

| JSON 字段 | 类型 | 说明 |
|---|---|---|
| `version` | uint32 | 只接受 1 或 2；0/缺失/未知 → 拒读 |
| `identity_sha256` | string(64hex) | 必须等于会话 identity（强校验） |
| `cache_key` | string | 缓存键，不参与 validate 校验，只随 meta 保存 |
| `logical_host` | string | 逻辑源主机（不是 URL，不含凭据） |
| `repo` | string | 仓库名 |
| `digest` | string | `sha256:<64hex>` |
| `total` | int64 | blob 总长 |
| `have` | int64 | 已确认写入前缀长度，`0 ≤ have ≤ total` |
| `prefix_sha256` | string(64hex) | 前 `have` 字节的 SHA-256 |
| `updated_unix` | int64 | 更新时间（秒） |
| `last_source_kind` | string | `""` / `official` / `candidate` |
| `last_source_id` | int64 | 最近来源 id |
| `last_endpoint_id` | int64 | 最近端点 id |
| `mixed` | bool | 是否混合过来源 |
| `samples` | array | 0–8 条 `{have, prefix_sha256}`，`have` 严格递增 |

**不保存** URL、query、凭据、token、ETag、Last-Modified。v2 没有 `auth` 字段。

### 2.2 容器布局

文件固定 128 KiB，两个 64 KiB 槽交替写；任一槽自校验（尾部 SHA-256），坏槽被跳过，另一槽存活。

| 偏移 | 长度 | 内容 |
|---|---|---|
| 0 | 8 | magic `MLR2SLT\0` |
| 8 | 4 | 格式版本（2） |
| 12 | 4 | 槽索引（0/1） |
| 16 | 8 | `seq`（uint64，同一容器内唯一且递增） |
| 24 | 16 | `epoch`（随机 128bit，初始化时生成） |
| 40 | 4 | JSON 长度 `n` |
| 44 | 4 | 保留（必须 0） |
| 48 | 8 | 数据文件 `dev` |
| 56 | 8 | 数据文件 `ino` |
| 64 | 32 | 保留（必须 0） |
| 96 | n | 紧凑 JSON（≤16384） |
| 96+n | 至 65504 | 保留（必须 0） |
| 65504 | 32 | 槽 SHA-256（覆盖前 65504 字节） |

读容器：

1. 两槽都通过校验且 `epoch/dev/ino` 相同、`seq` 不同 → 取 `seq` 大者。
2. `seq` 相同（无论内容是否相同）、`epoch/dev/ino` 不一致 → `conflicting slots`，fail-closed。
3. 一槽坏（校验失败/EOVERFLOW）→ 用另一槽；两槽都坏 → 无恢复点。
4. **不按 `have` 单调性判冲突**：丢尾崩溃后 `Load` 会合法写入
   「`seq` 更大、`have` 更小」的回退槽（`writeMetaAfterClamp`）。

## 3. 读路径（恢复）

1. 读 meta 失败、JSON 坏、`version` 不支持、字段非法 → 无恢复点，整份重下；不报错、不硬续。
2. 从 `samples` 末条向前找：取 `.part` 实际长度 `L`。
   - `L ≥ have`：截断到 `have`（若更长），校验前缀 SHA-256；通过则从该点续传。
   - `L < have`：该点不可用，试更旧一条。
3. 全部不可用 → 丢弃 `.part` 与 meta，整份重下。
4. 校验失败不得回退到「跳过校验继续写」。
5. 命中较旧点时，重写 meta（`seq+1`、`have` 回退），并丢弃超出该点的 `samples`。

## 4. 写路径（进度）

1. 热路径不插入任何持久化屏障；每累计 1s 或 64MiB 尽力写一次进度（`writeMetaWith(..., doSync=false)`）。
2. 写进度失败只记录，不影响下载；下一个窗口重试。
3. 进度点由已确认写入的前缀计算，不得包含未落盘数据；v2 不承诺崩溃后保留最近 1s/64MiB，只承诺「最多丢这么多」。
4. ~~完成/发布路径仍执行最终 `Checkpoint`（data sync + meta sync）与目录同步~~ **已被 R7 §2 废止**：成功完成不额外 checkpoint，调用方校验全文 SHA 后由 `Publish` 在 chmod 后执行一次完整 `fsync`（同时覆盖数据与元数据）、rename 与源/目标目录 sync；仅失败/短 EOF 才 checkpoint。本句为 R6 历史对照，现行文本以 R7 为准。

## 5. 生命周期

| 事件 | meta/.part |
|---|---|
| 下载中 | 按 1s/64MiB 窗口尽力更新 |
| 核验失败（长度/哈希/身份） | 丢弃进度，整份重下 |
| 发布成功 | `Drop()` 清理 meta/.part/.tmp |
| 进程崩溃 | 保留，等待下次恢复校验 |

## 6. 体积实测

`TestRecoveryMetaSizeBoundV2`（2048B cache_key + 253B host + 255B repo + 8 条进度）：

```
最坏现实输入 meta 大小 = 3897 字节（上限 16384，余量 12487）
```

## 7. 与 R5 的关系

- 替代 R5 §2 的 meta 字段表；§2 其余要求（原子写、目录同步、命名空间）继续有效。
- `cache_key` / `logical_host` / `repo` 的长度上限是对调用方的输入约定，`validateRecoveryMeta`
  不单独校验它们；内容安全由 `identity_sha256` 与 prefix 哈希保证。
- R01–R24、G0–G8 门槛不变；v2 不构成性能或安全门槛的放宽。
- 语义变更（1s/64MiB 尽力而为、去掉正文持久化屏障）单独见 `taskbook-r7-release-scope.md`。
- 测试口径变更：6 个旧 durable-window 契约测试被删改，逐项清单见 R7 §5。
