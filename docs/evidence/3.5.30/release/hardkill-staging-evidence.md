# 测试收尾：进程硬杀 + 重启恢复（staging）

- 时间：2026-12-13 14:36:40 +08:00
- 对象：`mirror-lens-staging`（镜像 `mirror-lens:3.5.30-staging6`，宿主端口 18081）
- 授权：用户以口令授权容器 `kill -s KILL` / `start`；口令经 SHA-256 校验通过，不记录明文与哈希。

## 执行与结果

| 步骤 | 结果 |
|---|---|
| 硬杀前 | `Status=running`，`Up 8 hours`；生产 `mirror-lens`/`ml-fakeip` 仍为 3.5.29 |
| `docker kill -s KILL mirror-lens-staging` | 退出码 `137`，`OOM=false`，`Status=exited` |
| `docker start mirror-lens-staging` | `Status=running`，`RestartCount=0` |
| 重启后健康检查 | `192.0.2.1:18081/healthz -> 200`、`/readyz -> 200`；`192.0.2.10:18081` 同结果 |
| 生产影响 | 无；`mirror-lens`、`ml-fakeip` 状态和镜像未变 |

## 边界说明

- 本次是**进程级 SIGKILL + 容器重启恢复**，验证服务可从硬杀中恢复并重新就绪。
- 它**不等同真实掉电 / 内核崩溃**：页缓存、磁盘写回与文件系统 journal 的真实掉电语义未覆盖。
- 中途下载续传语义另由 G5 受控验收覆盖：客户端中断后续传节省 96,960,512 B，篡改进度整份重下。
- 因此本记录闭合的是“可执行范围内的收尾测试”，真实 power-loss injection 仍作为不可在本环境执行的边界保留。
