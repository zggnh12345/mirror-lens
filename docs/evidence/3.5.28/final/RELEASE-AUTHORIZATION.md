# Mirror Lens 3.5.28 发布授权申请（Release Authorization Request）

状态：`RECOMMEND_RELEASE_AUTHORIZATION`
代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`（独立 Reviewer 复核的代码基线）
最终 HEAD：`50abec76a896101895bace8118f5a875146ce579`（其后全部为 docs/证据；`git diff 22c2205..HEAD -- . ':(exclude)docs'` 实测 0 行，工作树干净）
版本读回：`mirror-lens 3.5.28 commit=unknown built=unknown`
二进制 SHA-256：`06d6b198aec135766d4ef93fbe7af1c92f21a1293205349e1a9dfaae1b86bcef`（同代码 SHA 构建）

> ⚠ 以上第 4–7 行是 2026-12-09 早前时点的绑定，已被 **§8 最终候选重绑** 覆盖；
> 当前有效绑定见 §8（代码 `c4955334…`、文档 HEAD `de0b2aad…`、发布二进制 `14894910…`）。

## 1. 申请事项

请求所有者批准将上述 SHA 作为 3.5.28 发布候选，进入推送/tag/发布流程。
本文件**不执行**任何 push、tag、release、deploy 或生产变更；按边界，这些动作仍需所有者
对发布资源单独授权。

## 2. 本轮关闭内容

| 项 | 裁决 | 证据 |
|---|---|---|
| §3.9 迁移镜像不变式 | 采纳并落地：同事务回写 `sources.base_url=origin`，重算内容 hash 不标 Mutated | `g3/OWNER-ADJUDICATION-3.9.md`（G3 复核 PASS） |
| R29 双链 | A 链为唯一发布规范；B 为历史草案；不采纳 B 独有 C1→C2 包迁移 | `g3/OWNER-ADJUDICATION-R29.md`（G3 复核 PASS，无 v2auth→gateway 反向依赖） |
| 6 项 P1 | EP-P1-07、G0-REALM-P1-03/04、SN-05、OB-02、G0-CANCEL-01 全部 CLOSED（含反向变异判别力） | `g3/G3-REPORT-FINAL.md` |
| 3 项延期（终态，非 CLOSED） | P2-4、P2-6（A 链排除 FakeIP 生产实现）、R-10（TOKEN-GEN-RULING A2/§5.9 排除项），均 P2 | `g3/G3-CLOSURE-PACKET.md` §3、`g3/81-FINAL-LEDGER.csv` |
| 81 项台账终态 | **78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE = 81**（7 P0/49 P1/25 P2），计数经独立 Reviewer 核对无不符 | `g3/81-FINAL-LEDGER.csv` |

## 3. G4 门禁（独立 Reviewer 实跑，`G4_PASS`）

- 新 HEAD 上：`gofmt -l .` rc=0、`go vet ./...` rc=0、`go build ./...` rc=0、具名关闭集 45 PASS/0 FAIL。
- 九包串行 `-count=1` rc=0（210s）；`-race -p 1` 四包 rc=0（557s，`CGO_ENABLED=1`）；
  绑定依据为代码 SHA 一致 + 非 docs 差异 0。
- 原始日志：`g3/logs/g4-final-01..10-*`、`g4-final-summary.tsv`。

## 4. G3 全量独立审查（`G3_PASS`）

- 六项 P1 逐项 PASS；§3.9、R29 裁决复核 PASS；81 台账核对无计数不符；
  首轮发现的 DOC-01~05/ENV-01 已修复并二次核验；R-01~R-03 非阻断残留已由主控修复（docs-only）。
- 报告：`g3/G3-REPORT-FINAL.md`、`g3/G4-REPORT-FINAL.md`。

## 5. 运行时冒烟（本机，非真机）

- 启动：`mirror-lens 3.5.28`，`127.0.0.1:18739`
- `/healthz` → 200；面板 `/` → 302 登录；`/api/setup/status` → 403（默认 admin 未改密时的预期拒绝）
- 日志确认版本、默认密码门禁、凭据对账、Registry epoch 切换、限流启动；无 panic。
- 未接触真实 Registry、真实上游或生产数据。

## 6. 已知残余与不覆盖范围（必须随发布说明披露）

1. P2-4 Gateway FakeIP 配置键、P2-6 §5.9 配置/代际切换、R-10 Token cache key 代际：
   范围外延期，未实现，不得表述为已修复或 CLOSED（3 项，均 P2）。
2. HTTP/2 最终发送门（`h2gate`）未接入生产：无 `Bind` 调用点，未绑定路径 fail-closed；
   本轮不含 H2 SendGate 产品化。
3. §3.9 迁移会把旧库 `base_url` 字节改写为规范 Origin；有意的不变式变更，非静默漂移。
4. 未做真机/真实 Registry 验收；未做 3.5.27→3.5.28 生产库副本演练。
5. `commit=unknown built=unknown`：构建未注入 VCS 元数据，发布流水线需注入并复核。

## 7. 结论

`RECOMMEND_RELEASE_AUTHORIZATION` —— 技术验收（G3+G4）已由未参与实施的独立 Reviewer 对最终
SHA 绑定通过；发布执行（push/tag/release/deploy、生产资源）仍需所有者按边界另行授权。

---

## 8. 最终候选重绑（2026-12-09 终审后追加，覆盖第 1 节绑定的旧 SHA）

- 最终代码 SHA：`c4955334cac0bfce49cd7df3326007815028a7d1`（其上全部为 docs/证据；非 docs 差异 0，工作树干净）
- 文档 HEAD：`de0b2aad98ce8bd243c627503500fdc55c93dd82`（其后仅 docs/证据提交）
- 发布二进制：`/opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens-3.5.28-final`
  SHA-256 `14894910805e76661108496a65f0eb338806715df1c280006a2a88f5eadafac7`
  —— 由 FINAL_CODE_SHA 干净树 `CGO_ENABLED=0 go build -trimpath` 生成，
  `go version -m` 实测 `vcs.revision=c4955334…`、`vcs.modified=false`，同源两次构建逐字节一致
  （复现日志 `final/release-binary-reproducibility.log`）；
  no-op/换址冒烟 22/22 PASS（`final/release-binary-smoke.log`，实施者运行，非独立验收）
- 取证构建（独立 Reviewer 当场实测，历史记录不改写）：`f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc`；
  冻结构建 `318309157df951aa9c989db3dc99c5b8b2364972537215afa3281df49887b0a3`。
  三者 `.text` 段 SHA-256 同为 `27fd07d9872d6e8908d860284f681b8b7802c2413ec2920ab4f03a1ebc1a4411`，
  机器码完全一致，字节差仅在构建 ID / VCS 元数据段。
- 任务书：`TASKBOOK_FILE_SHA256=e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f`，
  `ACTIVE_TASKBOOK_BLOB_SHA=1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a`
- 独立终审（UI 增量 + 全范围 G3 + G0 对照正式 G4）：**ACCEPTED / G4_PASS**，
  报告 `docs/evidence/3.5.28/independent-reviews/FINAL-G3G4-REVIEW.md`
- `G1_POSTREVIEW=ACCEPTED`；81 项终态 **78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE**；
  G5 C 类真实 Registry 仍为 `BLOCKED_BY_ENVIRONMENT`，未冒充 PASS
- 重绑登记：`docs/evidence/3.5.28/final/RELEASE-REBIND.md`

状态维持 `RECOMMEND_RELEASE_AUTHORIZATION`；`RELEASE_READY=true`（技术门禁已独立验收）。
本文件不执行 push/tag/release/deploy，也不授权生产资源操作。
