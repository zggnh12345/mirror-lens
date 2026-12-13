# 3.5.30 发布/回滚 runbook

## 0. 前置

- 已确认候选摘要 `e67166f7…`、G6 构建摘要 `68d79b6f…`，证据包 `SHA256SUMS` 校验通过。
- 独立重算候选身份：`scripts/gen_candidate_identity.py --tree <候选树> --baseline <3.5.29 树> --out /tmp/id --tag rel`，
  两次输出 `candidate-manifest.txt` 必须逐字节一致，且与 `g4/candidate-manifest.txt` 相同（mode 编码固定为 100644/100755）。
- 干净检出归一化：`find . -type f -exec chmod 644 {} + && chmod 755 scripts/*.sh scripts/*.py`，再重算身份；临时 git 干净检出已验证复现同一 manifest/digest。
- 生产停机窗口；不得在运行中替换二进制（G8 只覆盖停机降级）。

## 1. 构建

```sh
export GOTOOLCHAIN=local GOFLAGS=-buildvcs=false CGO_ENABLED=0
go build -trimpath -o mirror-lens .
sha256sum mirror-lens
```

要求：构建产物摘要在发布单登记；`go version` 与 G4 记录一致。

## 2. 安装与启动

```sh
systemctl stop mirror-lens          # 或等价停服方式
install -m 0755 mirror-lens /path/to/mirror-lens
systemctl start mirror-lens
```

## 3. 上线后核验

```sh
# 版本
mirror-lens -version   # 期望 3.5.30

# 健康
curl -fsS http://127.0.0.1:<port>/healthz

# 命中一次缓存
curl -fsS -o /dev/null -w '%{http_code} %{size_download}\n' \
  -H "Authorization: Bearer <token>" \
  http://127.0.0.1:<port>/v2/<repo>/blobs/<digest>

# 恢复目录应无本文件的 meta/part（发布成功后清理；候选 Publish 只做一次完整 fsync，不额外 fdatasync）
ls <data>/cache/blob-recovery-v1/<identity>.* 2>/dev/null
```

## 4. 回滚（3.5.30 → 3.5.29）

```sh
systemctl stop mirror-lens
sh scripts/rollback-3.5.30.sh --config /path/config.yaml            # dry-run 核对
sh scripts/rollback-3.5.30.sh --config /path/config.yaml --apply    # 仅清 blob-recovery-v1 白名单
install -m 0755 /path/to/3.5.29/mirror-lens /path/to/mirror-lens
systemctl start mirror-lens
```

- 只清 `<cache>/blob-recovery-v1/` 下 `*.json/*.part/*.tmp`；正式 blob 与索引不动。
- 服务中途崩溃遗留分片锁时，停机后用 `--purge-locks`。
- 3.5.29 不读 v2 meta；残留文件保留也不影响服务（G8 实机验证）。

## 5. 失败判定

- 启动失败、schema 报错、健康检查不通过 → 立即回滚。
- 缓存命中出现 5xx 或校验失败 → 回滚并保留现场（不要手工删 blob）。
