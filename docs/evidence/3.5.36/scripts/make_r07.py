#!/usr/bin/env python3
import io, os, sys

REPO = "/opt/data/cache/scratch/ml-3.5.36/repo"
src = os.path.join(REPO, "docs/3.5.36-unattended-delivery-R0.6.md")
dst = os.path.join(REPO, "docs/3.5.36-unattended-delivery-R0.7.md")
t = io.open(src, encoding="utf-8").read()

def rep(old, new, count=1):
    global t
    n = t.count(old)
    if n != count:
        raise SystemExit("pattern count %d != %d for %r" % (n, count, old[:60]))
    t = t.replace(old, new)

rep("# Mirror Lens 3.5.36 无人值守交付任务书（R0.6 冻结稿）",
    "# Mirror Lens 3.5.36 无人值守交付任务书（R0.7 冻结稿）")

rep("> **状态：FROZEN（R0.6）/ 收口实施中**  ",
    "> **状态：FROZEN（R0.7）/ 收口实施中**  ")

rep("不改变任何门槛、范围或证据要求；R0.1–R0.5 原文件与各轮审核报告均保留不覆盖。  ",
    "不改变任何门槛、范围或证据要求；R0.1–R0.5 原文件与各轮审核报告均保留不覆盖。R0.7 在 R0.6 基础上只修订 §15.3.1 的 G6 采样环境（G6 采样进程统一 `TMPDIR=/dev/shm`，消除宿主 overlay 文件系统写回抖动；R0.6 的 G6 原始样本与 `INCONCLUSIVE` 结论原样保留，R0.7 重新冻结并全新采样），并同步冻结记录、复核报告与证据路径引用；门槛、benchmark 列表、统计方法、具名测试 135 项集合与其余条款不变。  ")

rep("- R0.6：本文件（R0.5 的判据/措辞勘误稿），取代 R0.5；除 §11.8 第 10 项、§13.1、§4.2、§14 D-7 四处勘误外，仅允许版本号、修订记录、文件路径、证据清单与行号（基线/候选树）标注等必要连带修改，其余条款实质内容沿用 R0.5；原文件与各轮审核报告保留不覆盖。\n- G0 已完成（取证文件见 §17 与 `docs/evidence/3.5.36/g0/`）；G1 冻结以本 R0.6 为准。",
    "- R0.6：R0.5 的判据/措辞勘误稿（历史保留），取代 R0.5；除 §11.8 第 10 项、§13.1、§4.2、§14 D-7 四处勘误外，仅允许版本号、修订记录、文件路径、证据清单与行号（基线/候选树）标注等必要连带修改，其余条款实质内容沿用 R0.5；原文件与各轮审核报告保留不覆盖。\n- R0.7：本文件（R0.6 的 G6 采样环境修订稿），取代 R0.6；仅修订 §15.3.1 环境（G6 采样进程 `TMPDIR=/dev/shm`）并同步冻结记录、审核报告与证据路径引用；原文件与各轮审核报告保留不覆盖。\n- G0 已完成（取证文件见 §17 与 `docs/evidence/3.5.36/g0/`）；G1 冻结以本 R0.7 为准。")

rep("- 冻结后本文件字节不变；任何实质变更另起 R0.7，不覆盖本文件。",
    "- 冻结后本文件字节不变；任何实质变更另起 R0.8，不覆盖本文件。")

rep("2. 冻结后任何实质变更另起 R0.7，不得先实施、后补写契约。",
    "2. 冻结后任何实质变更另起 R0.8，不得先实施、后补写契约。")

rep("3. 冻结记录（R0.6 写 `docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.6.txt`；R0.5 的 `PLAN-FREEZE.txt` 保留）必须写入：",
    "3. 冻结记录（R0.7 写 `docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.7.txt`；R0.6 的 `PLAN-FREEZE-R0.6.txt` 与 R0.5 的 `PLAN-FREEZE.txt` 保留）必须写入：")

rep("G3/G5 若证明必须置位，按 §0.2 另起 R0.7，不覆盖本文件。",
    "G3/G5 若证明必须置位，按 §0.2 另起 R0.8，不覆盖本文件。")

rep("- 本任务书 R0.6（前身 R0.5，R0.2–R0.4 已经三轮独立审核）由两名未参与起草的独立 Reviewer 审核（PASS / CHANGES_REQUIRED），主控逐条裁定后冻结。\n- 冻结任务书 SHA-256；写 `docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.6.txt`（任务书 SHA、冻结时间、基线 commit、版本常量、Go 工具链、关键文件 blob SHA、外部边界、D-1 裁定与理由、§11 具名测试冻结计数 135）。",
    "- 本任务书 R0.7（前身 R0.6/R0.5，R0.2–R0.4 已经三轮独立审核）由两名未参与起草的独立 Reviewer 审核（PASS / CHANGES_REQUIRED），主控逐条裁定后冻结。\n- 冻结任务书 SHA-256；写 `docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.7.txt`（任务书 SHA、冻结时间、基线 commit、版本常量、Go 工具链、关键文件 blob SHA、外部边界、D-1 裁定与理由、§11 具名测试冻结计数 135、G6 环境 `TMPDIR=/dev/shm`）。")

rep("`grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.6.md | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\\1/' | sort -u > g4/named-expected.txt`",
    "`grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.7.md | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\\1/' | sort -u > g4/named-expected.txt`")
rep("`comm -23 g4/named-expected.txt g4/test-names.txt` 必须为空，且 `wc -l g4/named-expected.txt` 等于冻结记录数。",
    "`comm -23 g4/named-expected.txt g4/test-names.txt` 必须为空，且 `wc -l g4/named-expected.txt` 等于冻结记录数。")

rep("1. Go 工具链固定为 `go1.27.3 linux/amd64`；实际环境变化必须重新冻结，不得混跑。",
    "1. Go 工具链固定为 `go1.27.3 linux/amd64`；G6 采样进程统一使用 `TMPDIR=/dev/shm`（容器内 tmpfs，64 MiB），其余环境变量与 G4 相同（`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`）；串行执行，不与其它测试/构建并发。实际环境变化必须重新冻结，不得混跑。R0.6 的 G6 采样（`TMPDIR=/tmp`）结论为 `INCONCLUSIVE`，其原始样本与结论在 `g6/` 原路径原样保留；R0.7 以新环境重新冻结（`g6/r07/PLAN-G6-FREEZE-R0.7.txt`）并从零采样到 `g6/r07/`，不得复用 R0.6 样本。")

rep("""  g1/
    PLAN-FREEZE.txt / PLAN-FREEZE-R0.6.txt
    review-taskbook-r02-a.md / review-taskbook-r02-b.md
    review-taskbook-r03-a.md / review-taskbook-r03-b.md
    review-taskbook-r04-a.md / review-taskbook-r04-b.md
    review-taskbook-r05-a.md / review-taskbook-r05-b.md
    review-taskbook-r06-a.md / review-taskbook-r06-b.md
  g2/
    implementation-summary.md
    test-manifest.tsv
    test-matrix.md
  g3/
    review-a.md / review-b.md / review-c.md / review-closure.md""",
"""  g1/
    PLAN-FREEZE.txt / PLAN-FREEZE-R0.6.txt / PLAN-FREEZE-R0.7.txt
    review-taskbook-r02-a.md / review-taskbook-r02-b.md
    review-taskbook-r03-a.md / review-taskbook-r03-b.md
    review-taskbook-r04-a.md / review-taskbook-r04-b.md
    review-taskbook-r05-a.md / review-taskbook-r05-b.md
    review-taskbook-r06-a.md / review-taskbook-r06-b.md
    review-taskbook-r07-a.md / review-taskbook-r07-b.md
  g2/
    implementation-summary.md
    test-manifest.tsv
    test-matrix.md
  g3/
    review-a.md / review-b.md / review-c.md / review-d.md / review-e.md /
    review-final.md / review-closure.md / review-closure-r07.md""")

rep("""  g6/
    PLAN-G6-FREEZE.txt / binary-sha256.txt / fixture/ / aa/ / formal/ / analyze_g6.py / PERFORMANCE.md
  final/
    candidate-manifest.txt / final-verdict.md / cleanup.txt""",
"""  g6/
    PLAN-G6-FREEZE.txt / binary-sha256.txt / fixture/ / aa/ / aa-run1/ / aa-rerun/ / formal/ / analyze_g6.py / run_g6.py / PERFORMANCE.md
    r07/PLAN-G6-FREEZE-R0.7.txt / r07/binary-sha256.txt / r07/fixture/ / r07/aa/ / r07/formal/ /
    r07/analyze_g6.py / r07/run_g6.py / r07/summary.json / r07/PERFORMANCE.md
  final/
    candidate-manifest.txt / final-verdict.md / cleanup.txt / review-final.md""")

rep("**R0.6 结论：沿用 R0.5 的实施与门槛；仅修正 §11.8 第 10 项判据、§13.1 开关默认值门禁、§4.2 `blobLegacySwitchForbidden` 措辞与 §14 D-7 RSS 采样，不降低任何验收标准。**",
    "**R0.6 结论（历史保留）：沿用 R0.5 的实施与门槛；仅修正 §11.8 第 10 项判据、§13.1 开关默认值门禁、§4.2 `blobLegacySwitchForbidden` 措辞与 §14 D-7 RSS 采样，不降低任何验收标准。**\n\n**R0.7 结论：沿用 R0.6 的实施与门槛；仅将 G6 采样环境固定为 `TMPDIR=/dev/shm`（tmpfs）并重新冻结、全新采样，不改变任何统计口径、门槛、benchmark 列表或具名测试集合；R0.6 的 G6 INCONCLUSIVE 结论与样本原样保留。**")

io.open(dst, "w", encoding="utf-8").write(t)
print("wrote", dst, "lines", t.count("\n"))
