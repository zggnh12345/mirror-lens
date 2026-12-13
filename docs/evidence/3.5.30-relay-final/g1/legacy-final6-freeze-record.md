# G1 设计冻结记录（3.5.30 主流尽力而为断点续传）

- 日期：2026-12-12
- 任务书：`taskbook-r7-release-scope.md`（唯一生效文本）
  - SHA-256：`2b3e8ce66753166317116a8501a098bac3ccd30494487b428e7e1890c856f73c`
- 候选身份：
  - `candidate_code_digest = e1cd9ad12b98681cc115a7dab929077e8198331e79bba2eca8ac5519b7ebb20c`
  - 930 个受控文件、0 个删除项；`g4/candidate-manifest.txt` / `candidate-digest.txt` / `candidate-identity.json`
  - 同一树两次重放逐字节一致；临时 git 干净检出 + 权限归一化后复现同一 manifest/digest
- 性能证据身份（Go 行为代码，最终 G6 通过版本）：
  - `code_digest.cand = 8a1fa5412aa3d7a95b944dab365b65daeba2523e44370ec4b5de733cd988a9ae`
  - 正式 G6 `msv2e`：两轮 240 样本/侧，0 failures / 0 warnings，独立复算一致
- 门禁：G0 PASS、G3 PASS（blockers 空）、G4 final5 PASS（gateway 1020 / cache 420 / delta 100，`NAMED_COUNT20_PASS`）、G5 PASS、G6 PASS、G8 PASS
- 独立复核：
  - 最终只读确认 `deleg_919e2a66`：`READY_TO_FREEZE`，blockers 空
  - 独立重算 digest、干净检出复现、`sha256sum -c` 78 项全通过
  - 复核方式：代理只读审计（非人工签名）；复核范围覆盖 R7、`docs/g6-performance-contract.md`、身份生成器与证据包

## 冻结范围

本记录冻结上述 R7 文本、候选身份与证据包。设计与实现门禁到此收口；**不包含**生产部署、发布授权或产品书面接受。

## 出版前仍需

1. 产品方书面接受边界：下载热路径无周期性持久化屏障、崩溃最多丢 ≤1s/64MiB 进度、无真实断电注入测试、首次建槽一次 meta+目录 sync。
2. 用户明确发布/合并/部署授权（本轮未提交、未推送、未 tag、未部署）。
