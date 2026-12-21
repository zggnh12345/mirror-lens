# G7 后续复核（2026-12-21，回应“推平未通过”）

- 隔离 staging 重建：独立目录 `g7b/`，生产 DB 只读快照 + 独立 DB/cache，监听 `127.0.0.1:18080`，`parallel.seamless_switch=true`，`sources.dynamic=false`。
- 受控真实子集：基线 `75 hub.1panel.dev`（group5，range_cap=0），候选 `69 dockerproxy.cool`（group8，range_cap=1），清空 `proxy_speed`；`switch_floor_mib_per_sec=0.1`。
- **G7-2 更新：单次真实接管已观测到**。`handover-on3.log:15` 记录 `后台交接接管 source=dockerproxy.cool offset=3563086 lead=1381320`；目标为矩阵中实测过的真实源，客户端由 staging 真实 HTTP 下载 `library/ubuntu:24.04` 层。此前受控子集 `NOT_TRIGGERED` 的记录保留为历史，不删除。
- **G7-8 仍为 NOT_DEMONSTRATED**：随后 3 组 on/off 冷缓存配对尝试中，真实源速度剧烈波动，`off` 90 秒仅取 2–4 MiB，两次 `on` 未再触发接管，且一次初始化响应超时；`speed-pairs-attempt.jsonl` 中部分记录因读取字节数不同，前缀哈希不可直接比较，不能算作有效配对。无有效 N=3 配对和一致性字节校验。
- 结论：G7-2 已有单次机制证据，但不足以支撑 G7-8 实际提速；不得宣称开关打开后的生产行为已验证。
