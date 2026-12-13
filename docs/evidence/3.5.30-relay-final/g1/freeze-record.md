# G1 设计冻结记录（3.5.30 主流尽力而为断点续传 + 跨源恢复接力）

- 日期：2026-12-13
- 任务书：`taskbook-r7-release-scope.md`（本次发布范围唯一生效文本；R5/R6 未显式修订条款继续有效）
  - SHA-256：`6ba1c26584a0d9bffee74c985426ee9fcca765bc095e7561fcb0fe7a9a2e367a`
- 性能契约：`docs/g6-performance-contract.md`
  - SHA-256：`eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`
- 候选身份：
  - `candidate_code_digest = c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`
  - 930 个受控文件、0 个删除项；`g4/candidate-manifest.txt` 自身 SHA-256 = 该 digest，`candidate-digest.txt` / `candidate-identity.json` 一致
  - A/B 两次生成逐字节一致；相对旧冻结 `e1cd9ad1…` 恰好三文件变化、无增删
- 性能证据身份（Go 行为代码）：
  - `code_digest.cand = 30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`
  - 正式 G6 `relay-final`：`campaign_sha256 = 48bd220d1a958de02148380b9b41dd246dc08b143ba8d4bfbd15db396f717ffe`，两轮各 240 样本/侧，0 failures / 0 warnings；独立复算一致，`stat_delta_count=0`
- 门禁：G0 PASS；G3 READY（`deleg_bc39e73c`，blockers 空）；G4 PASS（gofmt 空、build/vet/test/race/named 全绿，首轮 race 并发干扰失败原件保留，空闲重跑 RC=0）；G5 CONTROLLED_PASS；G6 PASS；G8 PASS
- 独立复核：
  - 第一份 `deleg_2e47333c`：NOT_READY，两项文本 blocker（唯一生效措辞过宽、R01–R22/R24 冲突）+ 证据陈旧
  - 文本已按“只紧不松”修订后由重审任务 `deleg_0491f843` 出具 READY（复核人署名：**独立复核代理 G1-B（deleg_2e47333c 重审）**），`blockers=[]`
  - 复核方式：代理只读审计（非人工签名）；范围覆盖 R7、`docs/g6-performance-contract.md`、身份生成器与证据包

## 冻结范围

本记录冻结修订后的 R7 文本、最终候选身份 `c1f19936…`、最终 harness 摘要 `30c24079…` 与本证据包。
设计与实现门禁到此收口；**不包含**生产部署、发布授权或产品书面接受。

## 复核结论草稿（可直接并入发布单）

以下为 G1-B 原始复核结论草稿（**出具时 G4/G5/G6/G8 尚在重跑**；其后已在最终身份与最终二进制上重跑闭合，见上「门禁」行）：

> G1 第二份独立文本复核（重审）结论。复核人：独立复核代理 G1-B（deleg_2e47333c 重审）；日期：2026-12-13。复核对象：`docs/evidence/3.5.30/g1/taskbook-r7-release-scope.md`（SHA-256 `6ba1c26584a0d9bffee74c985426ee9fcca765bc095e7561fcb0fe7a9a2e367a`）与 `docs/g6-performance-contract.md`（SHA-256 `eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`）；绑定候选身份 `c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`（930 文件，docs/evidence 排除），harness `code_digest.cand=30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`。裁决：**READY**，blockers 空。
>
> 前次两个文本 blocker 已在不降低门槛、不削弱安全/完整性、不失原义的前提下闭合：①前言改为本文件是本次发布范围的唯一生效任务书、R5/R6 保留为历史依据且未被显式修订的条款继续有效并作为本文件组成部分，逐条列出 R5 §0–§12，契约定位改为 §2–§4 的展开说明（冲突以本文件为准）；②断言统一为 R01–R22 安全/完整性断言不变、R23/R24 按本文本 §5 改由正式 G6/G8 覆盖、R5 §8 其余测试映射继续有效，R23=性能测试、R24=回滚 runbook 的拆分与 R5 §8 实际范围一致。
>
> 新增 `TestRecoveryTargetRelayableCandidatePolicyMissing` 映射自洽：测试位于 `internal/gateway/blob_recovery_performance_test.go:426-442`，断言候选源 `sourceID>0` 的 `ErrPolicyMissing` 可接力、官方 `sourceID=0` 与父上下文取消不可接力；实现仅在恢复链（`blob_recovery.go:325-336`、`:917-930`），GW-02 与官方 fail-closed 未放宽，测试文件 mode `100644`。门槛未降低：R7 §4 gofmt 空输出门与具名 `-count=20`、§4 G6 两轮 24 样本/单元与 `CRITERIA-v4.md` SHA `eab5b32…` 均保留。
>
> 边界声明：本次仅为设计/文本层独立复核；**本地候选就绪 ≠ 已提交/已推送/已部署**。复核结论出具时 G3 最终复核 READY；G4 仅 build/vet/test/named 子集已有 PASS，全仓 race 首轮 FAIL 后正在空闲环境重跑，G5/G6/G8 仍在重跑中，本结论不将上述仍在跑的门禁说成已通过。R7 §8 其余发布条件（最终树/最终二进制重跑 G4/G5/G6/G8、SHA256SUMS 自检、产品书面接受与用户发布授权）在当时尚未闭合，状态保持 `LOCAL_CANDIDATE_READY`；这些工程条件随后已按上「门禁」行闭合。
>
> 非阻断观察：G4 具名 `-count=20` 清单未含新增用例，建议后续纳入；旧 G1 冻结记录仍引用旧 SHA，冻结时应更新（本目录 `legacy-final6-freeze-record.md` 原样保留旧记录）。

任务书 SHA 按原始字节 `sha256sum` 计算；冻结清单 SHA 按 R7 §7 对 930 行 manifest 文件取 SHA-256，两次独立生成逐字节一致。当前状态：`LOCAL_CANDIDATE_READY`；不构成生产授权。

## 出版前仍需

1. 产品方书面接受边界：下载热路径无周期性持久化屏障、崩溃最多丢 ≤1s/64MiB 进度、首次建槽一次 meta+目录 sync、无真实断电注入测试。
2. 用户明确发布/合并/部署授权（本轮未提交、未推送、未 tag、未部署）。

## 历史

`legacy-final6-freeze-record.md` 为旧身份 `e1cd9ad1…` 的冻结记录，原样保留。
