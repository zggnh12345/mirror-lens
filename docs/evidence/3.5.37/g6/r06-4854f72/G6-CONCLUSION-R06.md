# G6 性能对照结论（R0.6 / 候选 4854f72）
- 任务书：R0.6 SHA-256 `5ae2e17b8685fe4285119e403f991bc8df5631e8a2bdf22e2d22f13d1da336ca`
- 代码候选：`4854f7206296442d83fed44a5f743ae5ea31b006`；基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 预采样冻结：`PLAN-G6-FREEZE-R06.txt`（采样前写入）；runner 与原始样本在本目录，二进制不在仓（哈希见 summary 与 bin 台账）。
## 三子门（summary.json 原值）
| 子门 | 判定 | 要点 |
| --- | --- | --- |
| ① A/A 噪声门 | PASS | 9/9 项过（max abs ns P50 rel 见 summary.json） |
| ② 正式对照 9 项 | PASS | ns P50 / B/op / allocs 数值门槛与单侧 MW+Holm 均过（summary.json formal.pass） |
| ③ 诊断 + TTFB + 等价性 | PASS | 诊断 3/3 预算内；TTFB 客户端主判定 +2.648% PASS（带 5%）、T18 STREAMING=OK；等价性 8/8 PASS |
| **G6 总判定** | **PASS** | 三子门合取 |
