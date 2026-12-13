# G8 增强：运行中连接 + 多源/凭据跨版本可读

补 `release/README.md` 原缺口 4 与审核报告原缺口 5（G8 仅覆盖停机降级，不覆盖运行中连接、多源/凭据迁移）。

- 脚本：`scripts/g8_inflight_cred_e2e.py`（位于 scratch 根 `scripts/`，不进候选树身份）
- 运行：`BINDIR=ab-bin-async-g6-final3 python scripts/g8_inflight_cred_e2e.py`
- 结果：`g8-inflight-cred-result.json`；日志：`g8-inflight-cred.log`
- 二进制与 G6/G5/G8 一致（`ab-bin-async-g6-final3`），cand/base SHA 见 `../binary-identity.txt` 对应目录清单。

## 场景与结果（RUN_RC=0，ok=true）

候选 3.5.30（cand）：
- `cand_full_ok=true`：完整发布 blob a，200 / 268435456 B / sha 一致。
- 慢速 GET blob b，读到 51,961,900 B 时 `kill` 候选 server（模拟活跃连接被版本切换打断）；
  候选退出后 `cache/blob-recovery-v1` 留下 `…549.part`，`cand_stopped=true`。
- 向候选 DB 插入 2 个额外 source（`g6f-extra-a/b`，archived 不参与调度）和 1 个已知明文的新 token，
  用于验证「候选写入的多源/凭据行在降级后可读」。

降级 3.5.29（base）：
- `base_started=true`；仅删 base 会自行重 seed 的 `g6f-cand` source 行，extra source/token 保留。
- `extra_token_works_on_base=true`：候选写入的明文 token 被 3.5.29 按 SHA-256 认证通过（200 / 268435456 B）。
- `base_a_sha_ok=true`、`base_b_sha_ok=true`：blob a/b 均 200 / 268435456 B / sha 一致，
  中断残留 `.part` 不影响已发布 blob 与整份重下。
- `extra_sources_retained=true`；`sources_after_base=3`、`tokens_after_base=3`。

## 覆盖边界（如实标注）
- 「运行中连接」以慢速 GET 中途 kill 候选模拟，验证的是「活跃连接被版本切换打断后，3.5.29 接管能正确服务且旧残留不污染」；
  不等同于真实滚动更新/长连接保活，也不是掉电注入。
- 「多源/凭据」验证的是候选写入的 source/token 行与 SHA-256 认证在降级后可读可用；
  代码层已证伪迁移面（`schema.go`/`sources.go`/`credwrite.go`/`store.go` 与 3.5.29 逐字节一致，无新表/新列）。
- 本测试不碰生产、不改候选源码，独立 scratch 目录运行。
