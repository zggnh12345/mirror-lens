# G7-7 生产隔离证明（R0.8 §14.1 第 7 项）

日期: 2026-12-21 23:02（staging 实例运行中采样）；取证脚本 `scratch/g7c_isolation.py`；原始输出 `isolation-proof.txt`、`g7c/isolation.json`

## 采样结果

- staging 进程（pid 161108，`mirror-lens -config .../g7c/config/d7on.yaml`）：
  - `/proc/<pid>/fd` 中引用生产宿主路径 `/vol1/1000/docker/mirror-lens` 的文件数: **0**
  - `/proc/<pid>/mountinfo` 中含生产路径的挂载数: **0**
- 生产容器 `mirror-lens`：
  - 镜像 `ghcr.io/zggnh12345/mirror-lens:3.5.35`，状态 `Up 14 hours`，StartedAt `2026-12-21T01:14:11Z`（未重启）
  - 挂载: `/vol1/1000/docker/mirror-lens/config -> /config`、`/vol1/1000/docker/mirror-lens/data -> /data`（正常）
  - 宿主 `mount` 中含生产路径的挂载条数: 0（宿主侧无额外挂载）
  - 容器内 `/data` 仍正常运行（未被 staging 操作）
- 全程未对生产实例发起切换/重启/写入；staging 使用独立数据目录 `g7c/{on,off,bl,d7on}/data` 与独立缓存目录，独立监听 `127.0.0.1:18081`。

**G7-7 判定: PASS**
