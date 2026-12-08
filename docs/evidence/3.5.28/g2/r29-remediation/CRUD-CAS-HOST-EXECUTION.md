# R29 Realm DELETE CAS 与 Host 校验整改记录

PRE_GATE_DIAGNOSTIC / NOT_G4_ACCEPTANCE；RELEASE_READY=false。

## 已完成的证据

- 上批独立关账复核报告与原始日志按原字节归档为 r29-p108-final-review*；EP-P1-07 可关闭，HTTP授权补洞通过但不得关闭原始复合 G0-REALM-P1-08。
- 本批在 HEAD 7d2a95e 的未提交工作树先红后绿：过期 expected_policy_gen 的 DELETE 原返回200并删除策略；修复后返回409且策略不变，匹配代次正常删除。
- Host caps 缺失：原 GET/DELETE 返回200，修复后 Store返回 ErrHostCapsNotFound，API返回400且不删策略。
- Get 使用只读事务保证归属/caps/策略读取同一快照；写入口仍 BEGIN IMMEDIATE，同一连接完成校验与副作用。
- 非法/空/负/溢出/重复 DELETE 代次返回400，六表快照不变。
- 在 source_events 插入处触发真实 SQLite ABORT，证明目标策略、非默认 caps、已播种 health_scope 与 recovery、副作用事件整笔回滚；移除触发器后 disabled caps 允许删除且不复活。
- v1 matrix 因测试夹具使用不合法枚举失败，非产品红测；保留原日志，修夹具后v2通过，再播种health/recovery增强后v3通过。
- store整包race、api整包串行运行均退出0；这些是提交前诊断，绑定未提交工作树，不能冒充最终HEAD或正式G4。
- 未改Schema、配置、生产数据、allowlist；未推送、部署。原始P1-03/P1-04/P1-08的全量关闭仍需独立审查及完整遗留映射，不由本批自行关闭。

## 文件哈希

- `r29-p108-final-review.md` SHA-256 `fa632cd3ad988732ad209245d8bebd17208598fe61cc134c588e2fd2f81a7e1d`；顶层PASS=0。
- `r29-p108-final-review-realm.log` SHA-256 `600f7f51f1b2cc11053e0684f41eb7583e582e302bf0b64f793fe0fbac6d0771`；顶层PASS=5。
- `r29-p108-final-review-ep.log` SHA-256 `1ffa3f46113770e8933015b4423333d9350dcc648c90ab76fcb20a50ea54a981`；顶层PASS=5。
- `r29-delete-cas-red.log` SHA-256 `3134961f10161dd3a113630c695c9786eccb78a2fff92d83dd81065cc13f2571`；顶层PASS=0。
- `r29-delete-cas-green.log` SHA-256 `6acd2057b45cb26f6c99e3c97b732c06056a388d51b87597ae37a83bd82d44e4`；顶层PASS=1。
- `r29-host-caps-red.log` SHA-256 `016726a6dd44c28b05a3ef5da3b009178007fc6fa069331f66ab1de9ff92d878`；顶层PASS=0。
- `r29-crud-green.log` SHA-256 `def088e296fc698b44b75d22ac0806812642f818201fb9a372706bd433573c37`；顶层PASS=4。
- `r29-crud-matrix.log` SHA-256 `aa7c3e88b8c1bdca24ed907828af6d694abd81dbf49095b34aeda02426ed3419`；顶层PASS=5。
- `r29-crud-matrix-v2.log` SHA-256 `9854170bea4e5d3dcf67d12b976298ca4cc92d6721178f5c33bc8d6130b6e2bd`；顶层PASS=6。
- `r29-crud-matrix-v3.log` SHA-256 `d4c9340436406a23ec2bc20925a0a8706f19fe3b5b8dd554fc4695183ea3a7c5`；顶层PASS=6。
- `r29-crud-store-race.log` SHA-256 `a8cbc65cd70a63fffaff43d0da058754e6213487eaf3556ce9ea657e247e07f3`；顶层PASS=0。
- `r29-crud-api.log` SHA-256 `159a53cbf7df84d05c3e8bb3126394a7b7a8f7f6ddc56cb4ca6c10fe5a3a2861`；顶层PASS=0。
