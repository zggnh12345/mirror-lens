# Mirror Lens 3.5.30 R5 独立终审（窄范围）

**VERDICT: PASS（设计门）** — R4 唯一阻断 ST-04 已按 R4 最小修法 (a) 真实关闭且可重放；两条非阻断建议（Commit 命名、build/vet 空日志台账）均已落实；R4 已 PASS 的安全条款 §1／§4 未被本次改动破坏。本结论仅为 G1 双独立复核之一的设计输入：**不冻结 SHA、不授权 G2、不等于实现或运行期通过**；R01–R24 与 G0–G8 仍全部 TO_VERIFY。

## 1. 身份、范围与证据等级

- 审查对象：`/opt/data/cache/scratch/ml3530-planning/taskbook-r5.md`，实测 SHA-256 `c1c300f38e133c1ac1575f0058425eb3005d97a1aefc692eda6058c4a2102261`，与派发值一致；本文所有 `taskbook-r5.md:Lxx`／`R5:Lxx` 指该字节版本。
- 对照（只读）：`taskbook-r4.md`（SHA `c40a58ca7bda582b20adf764f08b644884f914ef80aa9eabdab6032426a738b7`）、`review-r4-security.md`、`review-r4-storage.md`。
- 只读源码：`/opt/data/cache/scratch/ml3529`，实测 HEAD `1ee450b69646d431ca5576302d59941d8a7ca963`（与派发值一致），核验起始 `git status --short` 空输出。
- 另只读核验 `/opt/data/cache/scratch/ml3530-g0/COMMANDS.md` 及目录内五份日志、源码 `internal/cache/cache.go:149–172`、`Dockerfile:8/19/24/28`。
- R4→R5 全文 `diff -u` 已逐行比对：仅 5 处变化（状态头、§0 L16、§4 L45、§7 L61、§12 标题+映射表），其余字节相同。
- 本轮未运行测试／探针／构建／服务；未改源码、任务书或其他任何文件；未 commit／push。唯一新增产物为本报告。

## 2. ST-04（R4 唯一阻断）— 关闭

**R4 阻断（review-r4-storage.md:74–85）**：R4 §7 L61 要求 manifest「包含…删除项」，但聚合式只有 `<relpath> <mode> <file_sha256>` 三元组，删除文件无字节、无 `file_sha256`，故含删除项的候选无法重放——不同实现者会得到「删除项不进摘要」与「删除项进摘要但哈希为空/自造」两种 `candidate_code_digest`；且「排除…构建产物」是类别而非显式清单。R4 给出二选一最小修法：(a) 删除项不进摘要、只入 dirty 清单；(b) 删除项进摘要并定义 `<relpath> D -` 行编码。

**R5 处置（R5:L61）**：明确选 (a) 并写死，逐条对齐最小修法：

| R4 最小修法 (a) | R5:L61 落点 | 判定 |
|---|---|---|
| 删除项不进 `candidate_code_digest` | 「删除项不进内容摘要，只在 dirty 清单单列」「删除项没有内容哈希，不参与文件字节聚合」「删除项只用 dirty 清单表达即可满足可重放性，无需为其编造哈希」 | 落实（三处重申） |
| 聚合仅覆盖现存文件 | 「manifest…只枚举白名单内本版生产源码/测试/构建输入中实际存在的文件（含未跟踪的新增文件）」；`candidate_code_digest = SHA256(逐行以 "\n" 结尾的顺序拼接)` | 落实 |
| 「包含删除项」改为「dirty 清单含删除项」 | 身份列「dirty 清单（含删除项）」；manifest 不再声称「包含删除项」 | 落实 |
| 显式排除清单 | 「明确排除集合固定为 `docs/evidence/**`、`.git/**`、构建产物（二进制/缓存/镜像 tar），这些既不入 manifest 也不影响聚合」 | 落实（两条显式 glob；构建产物仍带类别括注，见必验项） |

**可重放性判定**：按 R5，任意实现者对同一候选树只需：①取白名单内实际存在的受控文件（含未跟踪新增）；②按 `<relpath>` 字节序排序；③逐行生成 `<relpath> <mode> <file_sha256>\n`；④顺序拼接后 SHA256。删除项不进入该 SHA256 输入，只在 dirty 清单以 `<relpath> D -` 表示（`-` 为字面占位、明文「不参与文件字节聚合」），因此不产生「编造哈希」的分歧。两名实现者得到同一 `candidate_code_digest`，聚合编码无歧义 → **R4-ST-04 关闭，R3-ST-04 亦闭合**。

**未回退项保留**：不要求 commit；`Docker COMMIT` 传 `candidate-sha256:<digest>` 并从 OCI revision 原样读回；禁止 64 位摘要冒充 40 位 commit、禁止基线 SHA 冒充候选；构建件 SHA/参数/候选摘要树外存放以避免自引用。源码侧 `Dockerfile:8/19/24/28` 确认 `ARG COMMIT` 同时经 `-ldflags -X ...version.Commit` 写入二进制并原样写入 `org.opencontainers.image.revision`，R5 身份映射仍然成立。

**残留（非设计阻断，转实现期必验）**：
1. `<relpath> D -` 行编码在 R5 中被保留为「删除项表示格式」，但明文排除于字节聚合之外——该格式仅用于 dirty 清单表达，不参与摘要；冻结工具须在代码中确认删除行不进入 SHA256 输入，避免实现者把它拼进 `逐行` 拼接。
2. `<mode>` 的字符串表示（如 100644/100755/120000）仍未在正文写死；与 R4 安全终审 §二.5 一致，属实现期固定项。
3. 构建产物排除仍含类别括注「（二进制/缓存/镜像 tar）」，非纯 glob 列表；但 manifest 集合已由白名单 + 「实际存在的受控输入文件」限定，产物结构上不入集合，冻结工具宜补一组显式 glob 以完全对齐 R4「显式排除清单」措辞。

## 3. 两条非阻断建议 — 均已落实

1. **Commit 命名（R4 存储终审 §4 跨项观察，review-r4-storage.md:111）**：R4 §4 L45 原为「先 Commit 内容文件并持 blob 锁」，与旧 `cache.Commit` 同名易触发 `cache.go:157–159` 的 stat-存在即去重。R5:L45 改为「先用**恢复专用内容发布函数**（不得直接复用旧 `cache.Commit`，因其 stat-存在即去重的分支会服务坏文件，见上一条去重校验）」。独立回源 `internal/cache/cache.go:149–172` 确认 `:157–159` 确为 `if st, err := os.Stat(dst); err == nil && st.Mode().IsRegular() { os.Remove(tmp); return dst, nil }`——零内容校验。改名既落实建议又强化 L44 的 FD 校验禁令，**采纳**。
2. **build/vet 空日志台账（R4 存储终审 ST-03 必验第 1 条／§4 跨项观察，review-r4-storage.md:69,112）**：R5:L16 补「命令/环境/真实 RC 台账见同目录 `COMMANDS.md`（build/vet 成功时输出为空、日志 0 字节属预期，RC 以进程台账为准）」。实测 `ml3530-g0/COMMANDS.md`（1557 字节）含 G0-1..G0-5 五行，逐行给出命令、环境、stdout 日志、真实 RC（build=0、vet=0、默认 TMPDIR test=1、/tmp test=0、race=0）与进程台账 ID（`proc_176019c114fa` 等），日志 `build.log`/`vet.log` 确为 0 字节但 RC 另有台账。**采纳且磁盘实证成立**。

## 4. R4 已 PASS 安全条款回归检查 — 未破坏

`diff -u` 显示 R4→R5 中：

- **§1（R5:L20–29）整段字节相同**：SEC-R3-01 认证取消仲裁顺序（budget→父原因→attempt→旧行为）与 token flight owner（有界 owner context、不固定 WithoutCancel、follower 响应自身 ctx+done、取消路径零重试）原样保留。
- **§4 除 L45 外字节相同**：L43 状态机/Have=0 消歧、L44 去重目标实际 FD 长度+SHA 校验（R3-ST-01）、L46 no-store/错误头裁决（SEC-R3-04）、L47 H2/失败终止两类断言（SEC-R3-03，含 `panic(http.ErrAbortHandler)` 在 ServeHTTP goroutine）、L48 事件表/写盘先行均未改。
- **L45 的改动是加强而非破坏**：只把发布函数名改为恢复专用并禁止复用 `cache.Commit`；原子索引的「单 DB tx 同写 cache_entries+blob 引用、不调用绕 tx 的旧 `BlobUpsert`、tx 内同 conn、持 blob 锁、Open 已提交 FD、失败不发成功头、不复用 serveCached 二次 open」全部保留，与 R4 存储终审 §3.1 必验第 1 条一致。
- **§7 改动只涉及身份编码**，无安全语义变更；「不得把 64 位内容摘要冒充 40 位 commit／不得传基线 SHA 冒充候选」原样保留。
- **§2/§3/§5/§6/§8/§9/§10/§11 整段字节相同**：SEC-R3-02 错误分类、R3-ST-02 指标接线、R3-ST-03 G0/G4 分离、R3-ST-05 24 行映射、白名单等均未动。§12 映射表按 R5 状态更新且逐项指向正确章节，含新增「R4 存储非阻断建议」行。

结论：R4 安全终审 PASS 的全部条款与 R4 存储 4 项 PASS 的落点在 R5 均未被削弱、删除或语义改写，**无回归**。

## 5. 实现期必验项（PASS 不豁免，TO_VERIFY）

1. 冻结工具须实证：删除行 `<relpath> D -` 不进入 `candidate_code_digest` 的 SHA256 输入；两次重算逐字节同摘要；Docker `candidate-sha256:<digest>` 与 OCI revision 读回一致。
2. 固化 `<mode>` 字符串表示与相对路径规范；补显式构建产物排除 glob 列表。
3. R14/R04/R12/R19/R20/R22 等 TestName 尚未写码，保持 TO_VERIFY；实施后 `-list` + `-v RUN` 逐 ID 核实。
4. 去重发布必须打开「将被服务的同一 inode」并在同一 blob 锁内完成 验证→tx 建索引→Open FD→释放；等长损坏/长度错误/他 CacheKey 引用/GC 屏障五子场景逐一断言坏文件零进入恢复响应。
5. G0/G4 对象分离、真实 H2 reset（G5）、跨源恢复（G6）、证据归档（G7）、回滚 runbook（G8）均未实证，不得写成已通过。

## 6. 结论与零副作用声明

- 裁定：**ST-04 PASS（设计）/ 两条非阻断建议落实 / R4 安全 PASS 条款无回归 → 设计门 PASS**。
- PASS 含义：本稿可作为 G1 双独立复核之一的设计输入；经另一独立复核 PASS 后方可冻结 SHA 并进入 G2 实现。**不授权实现、提交、发布、部署**。所有 R01–R24、G0–G8 仍为 TO_VERIFY。
- 零副作用：未修改任何源码、任务书或其他文件；未新增除本报告外的文件；未运行测试／构建／服务；未 commit／push。收尾只读核验任务书 SHA256 `c1c300f38e133c1ac1575f0058425eb3005d97a1aefc692eda6058c4a2102261`、源码 HEAD `1ee450b69646d431ca5576302d59941d8a7ca963` 与开头一致；本裁定仅绑定这两个字节版本，SHA 漂移后不自动生效。
