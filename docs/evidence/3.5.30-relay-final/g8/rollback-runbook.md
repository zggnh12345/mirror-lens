# G8 回滚 runbook（3.5.30 → 3.5.29）

脚本：`scripts/rollback-3.5.30.sh`（默认 dry-run）
离线测试：`scripts/test_rollback_3_5_30.sh` → `ALL_ROLLBACK_TESTS_PASS`

## 前置

1. 停止服务（避免写者与清理并发）。
2. 确认 cache 根（`--cache-dir` 或读配置 `cache.dir`；未配置则 `<data>/cache`）。

## 步骤

```sh
# 1) 预演：只列将删文件，不做修改
sh scripts/rollback-3.5.30.sh --config /path/config.yaml

# 2) 检查输出：仅 <cache>/blob-recovery-v1/ 下的 *.json/*.part/*.tmp
#    出现其它路径 → 停止排查

# 3) 执行删除
sh scripts/rollback-3.5.30.sh --config /path/config.yaml --apply

# 4) 服务已在运行中途崩溃、遗留分片锁时（仅停机状态）
sh scripts/rollback-3.5.30.sh --config /path/config.yaml --apply --purge-locks

# 5) 安装 3.5.29 二进制并启动
```

## 安全性

- 拒绝 `/` 作为 cache 根。
- 只清 `blob-recovery-v1` 白名单后缀；正式 blob（`blobs/`）与索引不动。
- `--purge-locks` 单独开关，避免运行时误删活跃锁。
- 配置解析 `data:` / `cache.dir` 在 mawk 下已验证。

## 测试覆盖（离线合成树）

| 用例 | 结果 |
|---|---|
| dry-run 只列不删 | PASS |
| decoy 文件跳过 | PASS |
| apply 只清新 namespace 文件 | PASS |
| purge-locks 删除分片锁 | PASS |
| 拒绝 `/` | PASS |
| `cache.dir` 配置解析 | PASS |
| `data` 缺省回退 `<data>/cache` | PASS |

## 未覆盖

- 实机降级读回已完成（见 `README.md` / `g8-downgrade-result.json`）：仅覆盖单源停机场景。
- 运行中连接、多源/凭据差异迁移未覆盖；必须先停服再换二进制。
- 不建议在服务运行时使用 `--purge-locks`。
