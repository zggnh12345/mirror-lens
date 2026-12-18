# 观测与日报独立优化计划（不绑定版本）

> 状态：独立专项，不占用发布版本号，不进入 3.5.34/3.5.35 等版本计划。
> 对象：两个 cron 任务及其脚本——
> - `mirror-lens 指标采集`（job `7ca10b9f4477`，脚本 `/opt/data/scripts/ml_snapshot.sh`，每 10 分钟）；
> - `mirror-lens 每日性能报告`（job `8fd6027484d6`，prompt，每天 05:00）。
> 原则：只改观测/报告口径和脚本，不改网关运行逻辑；按既有约定，cron 脚本/提示词变更须新建版本任务并暂停旧版，不原地替换。

## 一、日报提示词口径修正

### 现象

- 线上「每日性能报告」提示词仍写「没有 `preflight_attempts_total` 时不要算百分比」，但该指标不存在。12-17、12-18 报告已列出 `targets 328/305`，仍写「无分母，不折算比例」。
- 提示词仍写 `lease_wait_timeout_total`，当前 `/metrics` 中也没有；替代口径是 `lease_cap_hit_total{source_id}` 与 `par_fill_lease_timeout_total`。
- 提示词未引用已存在的指标：`preflight_targets_total`、`preflight_skipped_total{reason}`、`preflight_probe_total{result}`、`auth_policy_missing_reason_total{reason}`、`relay_fallback_total{reason}`、`blob_recovery_*`、`cross_run_total{mode,outcome,vote}`、`attempts_started/finished_total`。

### 优化方向

- 替换过时指标名：
  - 预检改为 `preflight_targets_total = skipped(known_off|cancelled) + capped + probe(range_ok|no_range|bad_range|http_fail|transport_fail|cancelled)`；
  - 租约改为 `lease_cap_hit_total{source_id}` 与 `par_fill_lease_timeout_total`，并注明 `attempts_*` 只统计绑定 Lease 的 chunk Attempt。
- 新增口径：认证按 `auth_policy_missing_reason_total{reason}` 分项；私有下载退回看 `relay_fallback_total{reason}`；断点恢复看 `blob_recovery_*`；跨站调度看 `cross_run_total{mode,outcome,vote}` 且须写样本数。
- 建议栏按「立即运维动作 / 配置阈值 / 代码改进」分类；对已确认修复的旧问题不再重复建议。
- 保留原有硬约束：控制面与数据面分开、取消不算源故障、跨重启分段、样本不足不下结论、不输出凭据。

## 二、采集端观测缺口（代码层，不在版本内排期）

- `source_candidate_count` 无 `kind/mode` 标签：`internal/metrics/metrics.go:1284-1296` 只有 `le`，`SourceCandidates(n)`（`:700`）不区分普通候选与分片候选。方向：拆为封闭低基数标签或分两个直方图。
- `identity_invalid` 只有计数无明细日志：`internal/gateway/gateway.go:1063/1068` 只记 reason 后返回错误。方向：补 `source_id/host/err` 结构化日志（脱敏）。
- 最终 `回源失败` 日志缺 request_id/source/error_code：`internal/gateway/stream.go:1815/1822` 用 `log.Printf`。方向：改用 `loggw` 或补结构化字段，与 WARN「源连不上，换下一个」的 request_id 对齐。
- `attempts_started_total/finished_total` 当前仍为 0，而 `lease_released_total` 已有值；`internal/gateway/lease.go:160/215` 只在 `chunkLease.bindAttempt` 路径计数。方向：确认是否属预期；若属预期在 HELP/日报口径注明，若漏计则补齐调用点并加不变量测试。

## 三、建议新增指标（代码层，独立排期）

- `source_header_timeout_total{source_id}`：统计上游响应头超时，量化春川/凤凰城 HTTP/2 20s 卡顿，并用于验证关闭 HTTP/2 的 A/B 效果。
- `relay_fallback_total{reason="unpinned"}`：信任中转因 pin 不可用被跳过时明确计数，避免私有下载退回官方只能靠日志发现。

## 四、采集脚本 `ml_snapshot.sh` 优化

- 删除已废弃 CSV 列 `gate_wait_count`、`inflight_avg_sum`、`inflight_avg_max`（3.5.15 起恒写 0），只保留有值或明确标注的列。
- 给 `curl` 增加有限重试（`--retry 2 --retry-delay 2`），避免单次网络抖动造成 10 分钟快照缺口；仍保持静默与失败退出码 0 的约定。
- CSV 增加少量高信号累计列（从同一次快照取，不额外请求）：`preflight_targets_total`、`preflight_probe_total{result="transport_fail"}`、`auth_policy_missing_reason_total{reason="identity_invalid"}`、`relay_fallback_total`、`blob_recovery_stream_truncated_total`、`cross_run_total{mode="race",outcome="fail"}`。CSV 仍是累计值，日报差分以 `.txt.gz` 全文为准。
- 保持 `/metrics` 原始全文压缩存档与 30 天清理不变。

## 五、不在本专项范围

- 网关运行逻辑（换源、epoch、pin、HTTP/2 开关）属于版本计划，不在本专项处理。
- 缓存命中率低、对冲样本不足不列为缺陷；清缓存避开拉取高峰属运维约定。
- 源侧健康（如 `AUTH_TOKEN_INVALID`、IPv6 超时、429）按面板状态处理，不混入脚本优化。
