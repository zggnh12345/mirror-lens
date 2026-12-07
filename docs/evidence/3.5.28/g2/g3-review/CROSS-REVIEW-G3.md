# G3 三线独立复核汇总（3.5.28）

- 基线：`6e17cb41d2e882b5446978c58778a09ab19e1d16`
- 派发：`deleg_e5eb2928`，三条线独立只读，不读彼此报告。
- 结论：**三线均 CHANGES_REQUIRED，G3 未通过。**

## 计数

| 线 | verdict | P0 | P1 | P2 |
|---|---|---:|---:|---:|
| A Endpoint/Realm | CHANGES_REQUIRED | 0 | 3 | 11 |
| B Gateway/Token | CHANGES_REQUIRED | 0 | 2 | 5 |
| C 证据/台账 | CHANGES_REQUIRED | 0 | 4 | 5 |

## 主控已修

- P1-A：批量把新 Endpoint 设为 preferred 时，Realm 初始化改为从批前 preferred 快照继承，不再退回默认 Realm。
- P1-C：无 `source_host_caps` 行时批量新增返回 `realm_policy_missing` 并整笔回滚。
- R-02 具名测试补上可匹配的 Realm，使 no-reauth 短路若删除会真正多取 Token。
- 文档：R-01 不再写「空 allowlist 即全拒绝」；matrix 中未实施的 EP-P1-09 与 REALM-P1-05/06/10/11 改回 OPEN_G2；EP-P1-05 标 PARTIAL；验收补 GW-03/GW-04/GW-05/TP-03/R-05 与 REALM-GET HTTPS 端口 BLOCKED。

## 仍未修

- P1-B：GET 仍返回退役行，客户端原样 PUT 会 400；保留现状以避免破坏既有「退役行可见」测试，需单独设计 Retired 标记或过滤契约。
- P1-1 文档已修，但 R-01 运行时 allowlist 仍不存在，R-06 仍 OPEN_G2。
- P1-2 测试已加 Realm，但是否真正区分 no-reauth 需复跑复核。
- C 线其余 P1/P2：验收门禁仍停在 `c6f1fc1` 而非新 HEAD；矩阵/台账提交号与状态仍有陈旧项；GET 响应缺 retired_endpoint_ids。
- G3 后代码已变更，尚未重跑 race，也未重新三线复核。

## 边界

- 不关闭任何 finding；`CLOSED=0`。
- 不合并 main、不打 tag、不发布。
- G3 仍需新一轮独立复核；当前不得宣布 G2/G3 通过。
