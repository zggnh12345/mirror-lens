# Mirror Lens 3.5.27 无人值守交付任务书

## Logical Node + Multi-Endpoint

> **项目：** `zggnh12345/mirror-lens`
> **目标版本：** 3.5.27
> **任务书版本：** R2.3（最小修订解除 sources.id A/B 预绑定；R2.3-14~16 冻结单轨单事务迁移原则与实测证据；R2.3-17 整合架构审查意见，规范分散落入所属章节）
> **当前修订版本：** R2.3-18（补齐任务书版本绑定 §21.2 与主控中断恢复 §21.6 两个编排门禁；R2.3-17、R2.3-18 修订记录见 §24.8）。项目级最小版本仍为 R2.3。
> **版本性质：** 架构扩展版本
> **基线版本：** 3.5.26
> **唯一代码基线：** `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
> **基线分支：** `main`
> **设计来源：** `docs/3.5.25-unattended-delivery.md` 附录 A
> **前序实现依据：** `docs/3.5.26-unattended-delivery.md`、`docs/3.5.26-design-freeze.md`、`docs/3.5.26-delivery-summary.md`
> **执行原则：** 单一基线、单一实施分支、分阶段授权、无人值守执行、独立复核、证据驱动验收。
> **当前授权：** R2.3 文档修订已完成（最小 R2.3 八处落点已同步并验收）；三条独立审查线未启动；G0 代码取证未启动；G1 待执行且依赖 G0 取证与交叉复核；G2 生产代码实施尚未授权。
> **生产部署：** 始终需要单独授权。
> **文档状态：** `R2.3_REVISED`（仅文档修订，不改代码、不改 Schema、不碰生产）

---

# 0. 总目标与架构边界

## 0.1 项目目标

3.5.27 的目标是让一个逻辑 Registry Source 可以关联多个网络 Endpoint。

典型场景：

一个 Registry 服务没有可供客户端使用的稳定域名，但同时提供 IPv4 和 IPv6 公网入口。用户希望把两个地址明确绑定为同一个逻辑节点：

- `https://203.0.113.10:5000`
- `https://[2001:db8::10]:5000`

系统应当把它们视为同一个 Logical Node 的两个网络入口，而不是两个独立的 Source。

以上地址仅为文档示例，不代表可访问的真实 Registry。

本版本需要实现的核心语义：

1. 一个 Logical Node 可以关联一个或多个 Endpoint。
2. Endpoint 是独立的网络访问实体。
3. 多个 Endpoint 不构成多个独立共识投票者。
4. Node 身份、Registry Identity、Endpoint 网络身份相互分离。
5. Endpoint 健康状态独立维护，Node 状态由明确的聚合规则计算。
6. Endpoint 选择、故障切换和探测不能破坏现有缓存身份、内容完整性和认证安全边界。
7. 既有 3.5.26 的并发协调、Round 生命周期和票据机制必须得到正确扩展，而不是绕过。

**3.5.27 不是简单增加 `endpoints[]` 字段，也不是在现有 Source 上增加 IPv4/IPv6 两个文本框。**

## 0.2 三层身份与 Host 维度（R1-02）

3.5.27 的数据模型不是 Node/Endpoint 两层，而是三层身份 + 一个独立状态维度：

| 层 | 定义 | 身份键（归属待 G1 裁定） | 典型内容 |
| --- | --- | --- | --- |
| Logical Node | 用户显式建立的逻辑 Registry 节点；管理与共识单位 | 现有 Source ID，归属由 A/B 决定 | 名称、分组、优先级、enabled、trusted、共识身份 |
| Registry Host | 逻辑 Registry 身份（RegistryIdentity）；Realm、能力、信任映射的作用域 | 规范化 `host` 字符串 | Realm policy、Host capabilities、Trusted mapping、Recovery/generation |
| Endpoint | 一个具体网络入口 | 新 Endpoint ID | scheme、canonical host、effective port、origin、TLS/DNS/dial IP、延迟、吞吐、熔断 |

Registry Host 既不是 Node 的子对象，也不是 Endpoint 的子对象：它与两者正交，通过 `Node × Host` 与 `Endpoint × Host` 两条关系连接。禁止把三类状态合并成一个“Host 对象”，也禁止因为它们都带 `host` 或 `source_id` 就机械迁移。

G1 必须输出四维关系矩阵（Node / Host / Endpoint / 最终归属），至少覆盖：

| 数据 | Node | Host | Endpoint | 最终归属 |
| --- | --- | --- | --- | --- |
| Registry Identity | 可绑定多个 Host（待裁定） | 自身即 Host 键 | 不应直接等同 | Host |
| Realm policy | 关联 | 主键 | 待裁定 | 待裁定 |
| Host capabilities | 关联 | 主键 | 待裁定 | 待裁定 |
| Trusted mapping | 关联 | 主键 | 不自动继承 | Node × Host |
| DNS / TLS / Dial IP | 不直接归属 | 不直接归属 | 独立 | Endpoint |
| 网络延迟 / 吞吐 | 汇总 | 不直接归属 | 独立 | Endpoint |
| 探测历史 / 健康 / 熔断 | 汇总 | 按 Host 归集 | 独立 | 待裁定 |

矩阵中每一行必须给出 `CODE_PROVEN` 的现有主键与写入路径，不能只写“关联”。RegistryIdentity 是 Host 维度的键，不是待分配归属的数据；真正待裁定的是“一个 Node 是否可绑定多个 Host”。

## 0.3 首选架构方向

优先评估以下结构：

```
Logical Node                          Registry Host（正交维度，不是 Node/Endpoint 的子对象）
  ├── 现有 Source ID（归属由 A/B 决定）  ├── Host A（RegistryIdentity）
  ├── Node-level configuration          │     ├── Realm policy
  ├── Node-level trust / scheduling     │     ├── Host capabilities
  └── Endpoint collection               │     ├── Trusted mapping
        ├── Endpoint A ────────────────┤     └── Recovery / generation
        │     ├── Endpoint ID          └── Host N
        │     ├── Origin
        │     ├── Network / TLS state
        │     ├── Probe history
        │     └── Endpoint health
        ├── Endpoint B
        │     └── ...
        └── Endpoint N

关系：Node × Host（信任/身份）、Endpoint × Host（Realm/能力/恢复证据）。
```

首选原则：

- 现有 Source ID 的归属由 G1 对 A/B 的比较结果决定；在 G1 完成前不预定义为 Node ID 或 Endpoint ID。
- 新增 Endpoint 独立身份。
- 既有 Source 的迁移映射按 G1 选定的方案执行；A/B 分别给出映射，不在本节预设。
- 既有 Source ID 的历史可追溯性与引用关系不得丢失，映射方式由 A/B 决定。
- 一个 Node 在一次共识 Round 中最多贡献一票。
- 同一 Node 的多个 Endpoint 不得增加共识权重。
- Endpoint 级网络状态不得被错误写入 Node 级身份字段。

以上是优先设计假设，必须经过 G0/G1 验证后才能冻结。

**中立性约束（R2.1-01）：** 本节只是待验证假设，不是评分默认项。G1 对方案 A/B 评分时必须使用同一组维度、同一权重，不得因为某方案“符合首选方向”而加分；如果 G0 证据支持方案 B，必须按证据改选，不得为维护本节假设而缩小取证范围。

## 0.4 明确不做的事情

本版本不应顺带实施：

- 多个逻辑 Registry 的自动合并。
- 根据相同证书、相同仓库名、相同端口自动合并 Source。
- 根据 IPv4/IPv6 地址互补自动归属。
- 自动推断 IP 对应的 Registry Identity。
- 自动迁移或扩大凭据发送权限。
- 跨 Endpoint 自动拼接下载分片。
- 跨 Endpoint 自动续传。
- 改写现有 Manifest Cache Key 规则。
- 改写 Blob Digest 规则。
- 改写 Cache Epoch。
- 重构整个 Gateway 代理协议。
- 重写现有 Source 调度算法。
- 把 Endpoint 当作独立共识来源。
- 为了实现多 Endpoint 而删除 3.5.26 的并发屏障。

- 上述内容如确有必要，必须另立设计裁定，不得由实施 Agent 自行扩大范围。

R1 额外禁止：

- 把 Registry Host 合并进 Node 或 Endpoint；
- 因同属一个 Node 就自动共享 Realm、Token、TLS 或信任映射；
- 在 G1 裁定前冻结 `base_url` 唯一约束或 `source_endpoints` 表结构；
- 用 Endpoint 数量扩大共识分母。

---

## 0.5 数据不变量（G1 专题并入）

1. 一个 Node 可以有 1..N 个 Endpoint；N 由 G1 冻结。
2. 一个 Node 在一个共识 Round 中最多一票。
3. Node 身份、RegistryIdentity、Endpoint Origin 三层分离。
4. 不因为 IP 相同、证书相同、RegistryIdentity 相同或可访问同一 Registry 就自动合并。
5. 合并不等于合并权限：Trusted Mapping、Realm、Host Capabilities 不得自动取并集。
6. 合并不等于共享凭据：凭据保持 Host 级，Node 不持有统一凭据。
7. 不自动把 HTTPS 降级为 HTTP；HTTP 必须逐 Endpoint 显式授权。
8. 历史记录保留原始身份；可查询性不得以篡改原始归属为代价。
9. 合并是显式、可审计、可回滚的管理操作，不得走普通删除路径。
10. 域名的 DNS A/AAAA 解析结果不是多个持久化 Endpoint；用户手动配置的多个 IP 才是。

**阶段与状态边界（R2.3-17，阶段约束）：** 本任务书处于设计修订阶段，尚不能据此认定 3.5.27 生产实现存在新增代码缺陷；文档设计本身仍可能存在状态模型不闭合、事务边界不完整、并发模型无法满足不变量、迁移映射不可逆、安全策略存在未定义分支等**设计缺陷**。设计缺陷不等于生产代码 bug，文档修订完成不等于设计冻结，设计冻结不等于生产实施授权。全文对每项规则标注为「现状」（冻结基线代码已证明）、「已冻结不变量」（任务书冻结项）或「G1 待冻结」（需 G0/G1 取证裁定）；不得把 G1 待冻结事项写成已验证事实。三线、G0、G1、G2 的执行状态与授权状态分别见 §22。

# 1. 版本与基线冻结

## 1.1 唯一基线

G0 第一项必须重新核实：

`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`

这是本任务书编写时从远端 `main` 读取到的 HEAD。

G0 启动时必须同时记录三个引用，不得只记录一个：

```bash
git rev-parse HEAD
git rev-parse origin/main
git ls-remote origin refs/heads/main
```

- `HEAD` 是审计 worktree 实际检出的基线；
- `origin/main` 是 fetch 后本地远端跟踪引用；
- `ls-remote` 是远端实时引用。

三者不一致时，以 `ls-remote` 为远端事实，记录差异、提交时间与影响范围；不得用 `origin/main` 代替远端实时核实。

不得使用：

- 3.5.25 的历史基线；
- 3.5.26 的早期冻结提交；
- 3.5.26 的中间实施提交；
- 本地未确认的工作树；
- 其他 Agent 的旧审查摘要。

如果 GitHub 最新 `main` 已经前进：

1. 记录新 HEAD；
2. 比较新旧提交；
3. 识别涉及 Source、Runner、Store、Gateway、Schema 的变化；
4. 重新核对本任务书所有关键代码锚点；
5. 生成新的基线确认记录；
6. 不得直接沿用旧 SHA 继续实施。

## 1.2 G0 前置门禁：干净审计 worktree（R1-01）

G0 不得在 `ml8` 或任何用户既有工作树中取证。必须从冻结 SHA 新建独立 worktree：

```bash
git fetch origin
git worktree add --detach ../mirror-lens-3.5.27-audit \
  7a3985cae60f6a3ff9374d0ddcc32224c007e88a
cd ../mirror-lens-3.5.27-audit
git status --porcelain
git rev-parse HEAD
grep -n 'const Version' internal/version/version.go
```

必须同时满足：

1. `git rev-parse HEAD` 精确等于冻结 SHA；
2. `git status --porcelain` 输出为空；
3. 版本常量为 `3.5.26`；
4. 所有审计 Agent 在该 worktree 或基于同一 SHA 的独立只读 worktree 工作；
5. 不复用 `ml8`，不清理、不覆盖、不修改用户原有工作树；
6. 取证记录写明实际 worktree 路径、HEAD、工作树状态与 Go 版本。

任一条件不满足，G0 不得开始；已开始的取证结果全部作废，必须在新 worktree 重跑。

**只读边界（R2-01）：** 审计 worktree 从创建到 G0/G1 结束不得写入任何文件，包括 `docs/evidence/3.5.27/`。`git status --porcelain` 的 clean 检查既是启动门禁，也是结束门禁；审计过程中产生的报告、日志和临时输出必须放在 worktree 之外的证据暂存目录。

## 1.3 G0 必须执行的基线命令

```
git fetch --all --tags --prune

git status --short --branch
git branch --show-current
git rev-parse HEAD
git rev-parse origin/main
git ls-remote origin refs/heads/main
git show -s --format=fuller HEAD
git log --oneline --decorate -40
git show-ref --tags
git diff --check

go version
go env GOMOD
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

所有命令保存：

- 原始输出；
- 退出码；
- 执行时间；
- 实际 HEAD；
- Go 版本；
- 必要的环境信息。

历史失败必须标记为 `BASELINE_FAILURE`，不得归因于本版本，也不得为了获得全绿而修改基线代码或降低断言。

## 1.4 版本要求

目标版本：

```
const Version = "3.5.27"
```

版本门禁必须继续使用三段版本格式。

不得：

- 引入四段版本号；
- 修改 `scripts/check-version.sh` 放宽规则；
- 用修改版本校验的方式绕过发布要求。

G1 只冻结目标版本，不得提前修改版本常量。

## 1.5 工作区与分支

G0 阶段：

- 不修改 `main`；
- 不创建实施分支；
- 不清理用户已有 worktree；
- 不重置来源不明的工作区；
- 不执行生产数据操作。

G1 通过、G2 获得明确授权后：

- 从冻结的 `FREEZE_SHA` 创建唯一实施分支 `feat/3.5.27-multi-endpoint`；
- 所有实施 Agent 使用同一基线；
- 共享文件必须有文件所有权矩阵；
- 禁止多个 Agent 同时改写同一生产文件；
- 禁止通过强制覆盖解决并发编辑冲突。

审计 worktree 在 G0/G1 期间严格只读：不写入证据、不修改代码、不生成报告。所有审计报告、原始日志、命令输出写入独立的证据暂存目录（例如 `/opt/data/cache/scratch/3.5.27-evidence/`），该目录不属于任何 git worktree。

本任务书所有 `docs/evidence/3.5.27/...` 路径均指**最终交付路径**：G0/G1 期间先写入证据暂存目录，G0 汇总完成后通过单独的文档交付步骤提交到 docs 分支；提交动作在另一个文档 worktree 完成，不得回写审计 worktree。G2 授权后从 `FREEZE_SHA` 另建实施 worktree，不得复用审计 worktree 写代码。G0 结束后审计 worktree 保留到 G3 复核完成，作为只读证据锚点。

---

# 2. G0：全仓代码取证

**G0 的目标不是提出一个看起来合理的表结构，而是证明现有 Source 身份究竟承担了什么业务语义。**

本阶段只读，不修改生产代码和 Schema。

本节所有 `docs/evidence/3.5.27/...` 均为**最终交付路径**；G0 期间先写入 §1.5 的证据暂存目录，汇总后再提交。

## 2.1 Source 身份全仓审计

必须穷尽所有 `source_id`、Source ID、Source 对象和 Source 级状态引用。

检查范围至少包括：

- `internal/store`
- `internal/runner`
- `internal/gateway`
- `internal/probe`
- `internal/api`
- `internal/discover`
- `internal/registryhost`
- Web 前端
- 配置结构
- 测试与测试辅助代码
- SQL 查询与事务
- JSON 请求/响应
- 缓存和内存索引
- 日志与 Metrics
- 管理任务
- 清理与归档流程

R2 必须显式列入以下包，不得依赖 Agent 自行发现：

| 路径 | 审计原因 |
| --- | --- |
| `internal/endpoint` | 现有地址身份与规范化实现（Scheme / CanonicalHost / EffectivePort / Authority / Origin） |
| `internal/v2auth` | Realm、Token、认证目标与身份校验 |
| `internal/safehttp` | DNS、拨号 IP、Redirect 与网络安全边界 |
| `internal/secret` | 凭据存储、关联与加密边界 |
| `internal/cache` | 缓存身份、内容缓存与下载状态 |
| `internal/scheduler` | Source 候选、优先级与调度关系 |
| `cmd/db-migrate` | 离线数据库迁移与升级流程 |

必须区分两个 Endpoint 概念：

- `internal/endpoint.Endpoint`：**地址身份值对象**，无持久化 ID、无生命周期；
- 3.5.27 的 Endpoint：**持久化实体**，有 ID、generation、健康状态和生命周期。

G1 必须给出两者的关系与命名，禁止把值对象直接当成数据库实体。

不能只使用 grep 结果作为最终结论。每个命中必须沿调用关系确认其真实语义。

必须生成：

`docs/evidence/3.5.27/source-id-usage-inventory.md`

每一项至少包含：

| 字段    | 要求                      |
| ----- | ----------------------- |
| 引用位置  | 文件、符号、行号                |
| 生产/测试 | 区分生产代码和测试代码             |
| 数据来源  | Source ID 从何处取得         |
| 语义    | 身份、网络入口、状态、历史、审计等       |
| 写入路径  | 哪些函数会改变它                |
| 读取路径  | 哪些函数依赖它                 |
| 事务    | 是否参与事务及提交边界             |
| 生命周期  | 删除、归档、禁用、恢复行为           |
| 未来归属  | Node、Endpoint、双层或待裁定    |
| 迁移要求  | 是否需要映射或回填               |
| 证据状态  | CODE_PROVEN / TO_VERIFY |

## 2.2 Source ID 的重点业务语义

必须重点验证以下事项，不能预先假定归属。

### A. 共识与候选身份

核实：

- `Run` 如何形成候选集合；
- 共识分母如何计算；
- 一个 Source 是否对应一个独立投票者；
- `consensus` 如何处理失效 Source；
- 多协议探测是否分别计票；
- 同一个 Source 是否可能在不同阶段重复贡献结果。

未来必须保证：

**一个 Logical Node 最多贡献一票。**

现状证据：`consensus` 的分母是传入 `items` 的长度（`internal/runner/runner.go:610-634`），`roundBegin` 的 `candidates` 也按 `store.Source` 逐个取 ID（`internal/runner/round_lifecycle.go:18-30`）。因此 G0 必须定位 `items` 的唯一构造点，并在 G1 冻结“按 Node ID 去重后再调用 consensus”；任何把 Endpoint 结果直接 append 进 items 的实现都会自动改变分母。

同一 Node 的 IPv4、IPv6 和域名 Endpoint 不得被当作多个独立 Source。

### B. Runner 运行槽位

必须检查 3.5.26 当前实现：

- `sourceSlot`
- `sourceSlots`
- `gen`
- `attempt`
- `inflight`
- `rerun`
- `cancel`
- `tryStartTicket`
- `setCancelWithTicket`
- `finishWithTicket`
- `commitIfValid`
- `commitIfRoundValid`

重点判断：

当前一个 `sourceSlot` 同时承担哪些职责：

1. Source/逻辑节点生命周期协调；
2. 网络探测任务所有权；
3. 运行代次失效；
4. 实际写入准入；
5. 探测任务去重；
6. 重跑请求合并。

必须形成 Node 与 Endpoint 之间的职责拆分方案。

**R1-04 现状约束（已核实）：** `sourceSlot.tryStartTicket` 在 `inflight` 时不会并行启动新任务，只合并一个 rerun 并返回 `started=false`（`internal/runner/coord.go:67-80`）。也就是说，现有 slot 是 **Node 级单飞**，同一个 Node 的多个 Endpoint 无法通过现有 slot 并发探测。G1 不得假设“多个 Endpoint 同时探测”可以直接实现。

G1 必须比较以下三种模型，并给出证据化取舍：

| 模型 | 描述 | 最大并发 | 主要风险 |
| --- | --- | --- | --- |
| M1 | Node 级单飞 + Endpoint 顺序探测 | 每 Node 1 | 故障切换慢；无法利用双栈并行 |
| M2 | Node 级协调 + Endpoint 级独立槽位 | 每 Endpoint 1 | slot 数量与生命周期膨胀；Round 注册需去重 |
| M3 | Node 级协调 + 有限并发 Endpoint 竞争 | 每 Node 上限 K（候选 2） | 需要新的提交权原语与票据维度 |

每种模型都必须逐项分析：最大并发、取消行为、Node/Endpoint generation、attempt、Round ticket、旧结果拒绝提交、锁序、Node 单票保证。不得只写“采用 M3”而不证明它不破坏 3.5.26 的 Round 协调。

**M1 定位澄清（R2.3-17，候选约束）：** M1（Node 级单飞 + Endpoint 顺序探测）是**改动面较小的候选倾向**，不是"最安全方案"的既定结论；它仍需解决失败分类、Endpoint 切换、旧迟到响应覆盖、全失败提交、Round 超时与切换超时协调等问题。M1/M2/M3 的比较不得只比并发数与响应速度，必须同时证明：Round 每 Node 一名成员、票据可识别具体 Endpoint 任务、提交权阻止旧任务覆盖新结果、删除/禁用/改址后的失效、slot/goroutine/取消/超时回收、失败分类与切换顺序、Node 与 Endpoint 结果可区分。在这些证据出来前，M1 与 M3 均不得被冻结。注意 §4.5 D1 中"M1 优先研究"指合并策略的退役行方案，与此处并发模型 M1 是不同维度，不得混为一谈。

不得简单把一个 Source 的 slot 复制成多个 Endpoint slot，然后让所有 Endpoint 各自完整运行原来的 Source 调度流程。

### C. Round 生命周期

必须审计：

- `roundBegin`
- `roundRegister`
- `roundSeal`
- `roundEnd`
- `roundGuard`
- `roundMember`
- `roundTicket`
- `commitIfRoundValid`
- `activeRound`
- `roundGate`
- `barrier`

当前 Round 成员模型包含：

```
type roundMember struct {
    baseURL string
    gen     uint64
}
```

当前票据绑定 Source ID、Round ID、BaseURL 和代次。

必须回答：

1. Node 是否仍然是 Round 的成员身份？
2. Endpoint 是否只作为该 Node 的执行入口？
3. 一个 Node 的多个 Endpoint 同时探测时，如何避免重复注册成员？
4. Endpoint 切换是否需要使整轮失效？
5. 只修改一个 Endpoint 是否必须使整个 Node 失效？
6. Node 级配置变更如何使所有 Endpoint 的旧任务失效？
7. Endpoint 删除时如何阻止旧票据提交？
8. Round 固定分母是否继续以 Node ID 为单位？
9. `roundMember` 是否需要冻结 Endpoint 选择信息？
10. 一个 Node 的 Endpoint 选择失败是否影响其他 Node 的 Round 成员资格？

**R1-05 现状约束（已核实）：** `roundRegister` 以 `sourceID` 为 key 写入 `rd.members[id] = roundMember{baseURL, gen}`（`internal/runner/round_lifecycle.go:45-66`（写入在 :59））。同一个 Node 的两个 Endpoint 若分别注册，后注册会覆盖先注册的 `baseURL/gen`，而票据校验包含 `baseURL mismatch`，先注册的任务会被误杀。

因此必须冻结：**Round 成员始终是 Node，每 Node 每轮最多注册一次；Endpoint 选择信息属于该 Node 的探测任务票据，不扩大 Round 成员数量。** 若采用 M2/M3，必须证明第二个 Endpoint 的注册被明确拒绝或合并，而不是覆盖。

必须产出：

`docs/evidence/3.5.27/round-coordination-audit.md`

**不得在 G0 阶段直接修改 `coord.go`。**

### D. 可信映射

审计：

- `trusted_source_mappings`
- `trusted_mapping_generation`
- `trusted_mapping_audit`
- `trusted_registry_replicas`
- `trusted_replica_generation`
- `trusted_replica_audit`

必须明确：

- Host → Node 的信任映射是否保留；
- 一个 Node 有多个 Endpoint 时是否仍然只是一条可信 Source；
- 可信映射变更是否需要影响 Endpoint 代次；
- 删除 Endpoint 是否影响 Node 的可信映射；
- 删除 Node 是否仍按既有语义清理映射；
- 审计历史是否保留 Node ID；
- Endpoint 不能因为隶属可信 Node 就自动获得额外认证权限。

**R1-02 信任语义：** `trusted_source_mappings(registry_host, source_id)` 是 **Node × Host** 的信任关系，不是 Endpoint 级信任。Endpoint 不得因为同 Node 就自动继承信任；但一个 Endpoint 可以服务某个 Host 的前提是：Node 对该 Host 可信，且该 Endpoint 自身通过 Origin/TLS/Realm 校验。G1 必须把“信任授权”和“网络可达”拆成两个独立判定，不能合并成一个 `trusted` 布尔。

## 2.3 Schema 全量盘点

读取：

`internal/store/schema/canonical.sql`

同时审计 Schema 初始化、迁移和所有实际 SQL 读写路径。

当前已知存在的表包括但不限于：

- `sources`
- `source_realm_policy`
- `source_host_caps`
- `trusted_source_mappings`
- `trusted_mapping_generation`
- `trusted_mapping_audit`
- `trusted_registry_replicas`
- `trusted_replica_generation`
- `trusted_replica_audit`
- `checks`
- `proxy_speed`
- `live_speed`
- `source_events`
- `source_health`
- `source_health_archive`
- `source_health_scope`
- `registry_host_recovery`
- `breaker_state`
- `blob_integrity_failures`

必须重新核对实际 Schema。**`internal/store/schema/canonical.sql` 是表清单的唯一权威来源**，本任务书正文中的表名列表只是索引，不得作为完整性依据。

G0 必须同时覆盖两类表：

1. 含 `source_id` 的表；
2. 不含 `source_id`、但通过 `host`、`registry_host`、`origin` 或缓存键间接依赖 Source 关系的表（如 `registry_host_gen`、`cache_entries`、`blobs`、`tokens`、`trusted_relays`、`settings`、`audit`）。

必须显式判定以下 Host 维度表：

- `source_realm_policy(source_id, host)`
- `source_host_caps(source_id, host)`
- `trusted_source_mappings(registry_host, source_id)`
- `trusted_mapping_generation` / `trusted_mapping_audit`
- `registry_host_recovery` / `registry_host_gen`
- `trusted_registry_replicas` / `trusted_replica_generation` / `trusted_replica_audit`

全篇统一使用以下归属分类，不得另立简化分类：

- Node；
- Host；
- Endpoint；
- Node×Host；
- Endpoint×Host；
- 历史；
- 审计；
- 无关。

“审计”是数据性质标签，不是与实体归属互斥的类别。例如 `trusted_mapping_audit` 的实体归属是 Node×Host，数据性质是审计历史。不得只按列名判断。

`checks` 表必须扩展 Endpoint 维度（R2-06）：新增 `endpoint_id` 是硬性要求；是否同时保留 `source_id`、旧行归属、Node 级聚合与查询 API 由 G1 裁定。旧历史只映射到迁移时对应的初始 Endpoint，不得复制到后续新增 Endpoint。

产出：

`docs/evidence/3.5.27/schema-source-relation-inventory.md`

每张表必须按上文的统一分类判定归属；不得使用“Node 级 / Endpoint 级 / 双层”这套简化分类，因为它丢失 Host 维度。

必须说明每个字段的业务语义，而不是只根据列名判断。

特别注意：

`source_events`、`source_health_archive`、`trusted_mapping_audit` 等表不能仅凭有 `source_id` 就机械迁移。

## 2.4 Store 与事务边界

审计：

- Source 新增；
- Source 编辑；
- BaseURL 修改；
- Source 删除；
- Source 归档；
- Host 能力新增；
- Host 能力删除；
- Realm policy 写入；
- Probe 结果提交；
- Breaker 状态写入；
- 历史数据清理。

必须确认：

1. 当前有哪些 BEGIN IMMEDIATE 事务；
2. 哪些操作在事务外读取 Source 状态；
3. 哪些状态变更需要与代次失效同步；
4. 哪些写入依赖 Source 存在；
5. 是否存在事务提交后再执行第二次状态写入；
6. 是否存在旧 Endpoint 结果覆盖新 Endpoint 状态的竞态；
7. 是否存在删除 Endpoint 后迟到的探测结果重新写入历史或健康状态；
8. `sources.base_url` 的 `UNIQUE` 约束如何迁移：SQLite 删除唯一约束需要重建表，重建期间 `id` 如何保持、索引如何重建、失败如何回滚；
9. `sources` 上 `pin_*`、`status*`、`probe_at`、`range_*` 等字段的写入函数与事务上下文；
10. `cmd/db-migrate` 的离线迁移执行路径：Schema 生成、旧库入口、`schema_meta` 版本/hash 更新、事务、备份与回滚；运行时 `store.Open` 明确不迁移、不补列、不回填，非空库必须由离线工具升级。

产出：

`docs/evidence/3.5.27/transaction-boundary-audit.md`

## 2.5 Gateway 实际回源路径

必须追踪完整请求路径：

```
客户端请求
  → Gateway 路由
  → Registry Identity 解析
  → Node 候选选择
  → Node 对应 Endpoint 选择
  → 认证 / Realm
  → 网络连接
  → 上游响应
  → Cache / Manifest / Blob 处理
  → 响应客户端
```

必须检查：

- Endpoint 从哪里取得；
- 是否有多个可能的回源入口；
- 连接失败后是否允许尝试另一个 Endpoint；
- 认证 Token 是否绑定特定 Host/Realm；
- Redirect 是否会跨 Origin；
- DNS rebinding 和拨号 IP 校验是否保留；
- TLS SNI 和证书验证使用什么身份；
- 缓存条目是否记录实际 Endpoint；
- `X-ML-Source` 的语义是否需要区分 Node 与 Endpoint；
  - **现有语义（R2.3-17，现状）：** 冻结基线中 `X-ML-Source` 在镜像回源时写镜像源名（`internal/gateway/gateway.go:423`、`registry.go:498`），回官方源时为空（`registry_head_test.go` 相关用例）；当前不含 Endpoint 维度。
  - **G1 待冻结（R2.3-17）：** 是否新增 Node ID / Endpoint ID 语义属**观测性设计项**，由 G1 冻结字段名、取值语义与兼容性，不得在设计阶段直接要求修改既有响应头。必须先确认：新字段是否破坏既有客户端/监控依赖；Endpoint ID 是否允许对外暴露；响应头表示最初选中的 Endpoint 还是最终成功响应的 Endpoint；Gateway 重试后是否准确反映最终来源。未冻结前不得擅自变更既有 `X-ML-Source` 行为。
- 下载中途发生切换时如何处理；
- Blob 与 Manifest 是否可能被不同 Endpoint 的响应污染。

产出：

`docs/evidence/3.5.27/gateway-endpoint-flow.md`

---

## 2.6 sources 字段逐字段审计（R1-03）

必须对 `sources` 的**每一个字段**给出裁定，不得只审 `base_url`。至少覆盖：

`id`、`base_url`、`name`、`site_name`、`origin`、`enabled`、`status`、`note`、`github_cap`、`git_cap`、`status_at`、`status_reason`、`probe_at`、`created_at`、`group_id`、`preferred`、`trusted`、`range_at`、`range_cap`、`pin_state`、`pin_ipv4`、`pin_host`、`pin_confirmed_at`、`pin_grace_until`、`pin_ipv6`、`pin_at`。

每个字段必须记录：

| 项 | 要求 |
| --- | --- |
| 当前语义 | 业务含义，不只看列名 |
| 写入函数 | `file.go:line` |
| 读取函数 | `file.go:line` |
| 是否 Endpoint 专属 | 是/否/待裁定 |
| 是否需要 Node 级汇总 | 是/否/待裁定 |
| 迁移映射 | 保留在 Node / 迁到 Endpoint / 双层 / 删除 |
| 是否保留旧字段 | 不保留兼容期；若保留旧字段须在同一迁移事务内删除 |
| API/UI 影响 | 字段、排序、筛选、导出 |

`base_url` 必须单独给出：UNIQUE 约束的迁移方案、重复 Origin 的业务规则、不同 Node 是否允许共享同一 Origin、SQLite 表重建步骤、重建后的 `id` 与 `AUTOINCREMENT` 校验、回滚方案。在该规则冻结前，不得实现最终唯一约束。

**术语区分（R2-03）：** `sources.origin` 是 **Source Provenance**，取值 `seed | discovered | manual`，描述这条 Source 记录从哪里来；它与 Endpoint 的 `origin`（Scheme + CanonicalHost + EffectivePort）不是同一概念。迁移时禁止把 `sources.origin` 写入或映射到 Endpoint 的 origin 字段。

产出：`docs/evidence/3.5.27/sources-field-inventory.md`。

# 3. G0：安全与协议边界审计

## 3.1 三种身份必须分离

必须继续严格区分：

| 概念               | 语义                                     |
| ---------------- | -------------------------------------- |
| Logical Node ID  | 系统内部逻辑节点身份                             |
| RegistryIdentity | Registry 逻辑 Host 身份                    |
| Endpoint Origin  | Scheme + CanonicalHost + EffectivePort |
| `sources.origin` | Source Provenance：seed / discovered / manual |

`sources.origin` 与 Endpoint Origin 只是同名，语义无关；任何迁移映射都必须显式区分。

不得混淆：

- Node ID 不是 Registry Host；
- Registry Host 不是 Endpoint 地址；
- Endpoint 地址不是缓存身份；
- 证书 SAN 不能自动决定 Node 归属；
- 相同 IP 不代表相同 Registry；
- 相同 Realm 不代表相同 Endpoint；
- 相同 Node 不代表所有 Endpoint 共享相同认证权限。

## 3.2 Registry Identity

继续遵循 3.5.24 已有原则：

- RegistryIdentity 是独立的逻辑 Host；
- 不从 Endpoint IP 自动推断；
- 不通过 DNS 后缀猜测；
- 不因端口相同而合并；
- 不因证书相似而合并；
- 不因仓库名称相同而合并。

没有可靠 RegistryIdentity 的自定义节点必须显式提供身份配置，或者按冻结的规则保持不可用。

G1 必须确定一个 Node 允许绑定几个 Registry Host（0/1/N）、绑定变更的代次语义，以及同一 Host 是否可被多个 Node 引用。不得由实施阶段临时决定。

## 3.3 Realm 与认证安全

必须逐项审计：

- `source_realm_policy`
- `source_host_caps`
- `registry_host_recovery`
- `registry_host_gen`
- `Resolve`
- Realm challenge 解析；
- Token realm 校验；
- Bearer Token 获取；
- Token 缓存；
- Redirect 校验。

核心要求：

**同属一个 Node 不代表 Endpoint A 的 Realm、Token、认证挑战和证书身份可以直接用于 Endpoint B。**

必须区分：

- Node 级可信配置；
- Endpoint 级真实认证挑战；
- Registry Host 级 Realm policy；
- 实际 Token 的目标 Realm；
- Endpoint 当前是否被允许使用对应凭据。

任何凭据跨 Endpoint 复用，都必须有明确、可审计的授权条件。

不得因为多个 Endpoint 绑定在同一个 Node 下，就放宽 `Authorization`、Token 或 Realm 的发送范围。

**四项独立判定（R2.3-17，安全约束 / G1 待冻结细化）：** 信任与认证边界必须拆成四个独立判定，不得相互推导：

| 判定 | 作用范围 | 不能推导出的结论 |
| --- | --- | --- |
| 信任授权 | Node × Host（`trusted_source_mappings`） | 不能推出 Endpoint 网络可达 |
| 网络可达 | Endpoint × 网络目标 | 不能推出目标 Host 可信 |
| Realm / 认证域映射 | 逻辑 Host 与认证域 | 不能推出 Token 可跨 Endpoint 复用 |
| 凭据（Authorization）发送策略 | 具体请求目标 | 不能因同属 Node 而扩大发送范围 |

同一 Node 下两个 Endpoint 可能具有不同 TLS 身份、Host、Realm 与认证要求；Node 身份不是跨 Endpoint 复用认证状态的充分条件。四判定的具体规则由 G1 冻结。

## 3.4 TLS 与网络拨号

每个 Endpoint 必须独立验证：

- Scheme；
- CanonicalHost；
- EffectivePort；
- DNS 解析结果；
- IPv4/IPv6 地址；
- 实际拨号 IP；
- SNI；
- 证书链；
- SAN 匹配；
- TLS 版本；
- Redirect 后的 Origin；
- 私网地址策略；
- DNS rebinding 防护。

不能用 Node 的 TLS 成功状态覆盖某个 Endpoint 的 TLS 失败。

不能因为 Endpoint 是 IP literal 就关闭证书验证。

不能把 URL Authority 直接当作 TLS ServerName。

HTTP 必须保持显式授权，不得因同 Node 的 HTTPS Endpoint 可用就推断另一个 HTTP Endpoint 安全。

## 3.5 跨 Endpoint 数据完整性

默认规则：

- 不允许跨 Endpoint 拼接 `.part` 文件；
- 不允许默认跨 Endpoint 续传 Range；
- 不允许将 Endpoint A 的 ETag 当作 Endpoint B 的实体验证依据；
- 不允许将 Endpoint A 的响应头直接用于 Endpoint B 的响应；
- 不允许仅凭 Node ID 相同认定两个响应体相同。

Endpoint 切换后，必须重新验证完整响应，或者从头下载。

如果未来确实需要跨 Endpoint 续传，必须独立证明：

1. 内容身份一致；
2. 强验证器一致；
3. Range 语义一致；
4. 已下载区间与新响应区间严格匹配；
5. 最终 Digest 校验通过；
6. 失败时不会污染已有缓存。

此能力不属于本任务默认授权范围。

---

# 4. G1：架构方案比较与冻结

G1 必须比较至少两种方案，不得直接宣布首选方案成立。

## 4.1 方案 A：保留 sources 为 Node，新增 Endpoint 子表

结构：

```
sources
  └── source_endpoints
```

特点：

- `sources.id` 保留；
- 新增 Endpoint ID；
- 一个 Source 对应一个或多个 Endpoint；
- 既有 Source 自动迁移为一个 Node + 一个 Endpoint；
- Node 身份与 Endpoint 网络状态分开。

优点：

- 保留既有 Source ID；
- 既有可信映射、审计和 API 身份较容易保持；
- 不需要把现有所有 Source 关系重新解释为 Endpoint；
- 更容易保持共识投票单位稳定。

风险：

- 现有大量 `source_id` 字段需要逐项判断归属；
- 原先 Source 级状态可能需要拆分；
- Store、Runner、Gateway 的调用链需要扩展；
- Node 与 Endpoint 之间的事务和并发边界更复杂。

## 4.2 方案 B：将 sources 转为 Endpoint，新增 Logical Node 父表

结构：

```
logical_nodes
  └── sources（Endpoint）
```

必须说明：

- 旧 Source ID 如何保留；
- 哪些表必须改为 Node ID；
- 哪些表仍然使用 Endpoint ID；
- 可信映射如何迁移；
- 共识投票身份如何迁移；
- API 中旧 Source ID 如何处理；
- 历史事件如何归属；
- 外部客户端如何升级。

该方案不能因为“表结构更直观”就自动优先。

如果方案 B 会导致一个逻辑节点被拆成多个独立投票者，必须给出明确的修正设计和测试证明。

**R2-02 中立性要求：** A/B 比较不得以 §9.1 的任何映射图示为前提。两种方案都必须说明旧 Source ID 的去向、旧外键/审计/统计的映射，以及共识投票身份如何保持；G1 只能依据 API 兼容性、历史关系、迁移风险和并发复杂度裁定。

## 4.3 方案 C：其他方案

允许 Agent 提出第三种方案，但必须：

- 说明数据模型；
- 说明身份稳定性；
- 说明迁移成本；
- 说明并发模型；
- 说明 API 契约；
- 说明回滚方案；
- 与 A、B 逐项比较。

不得仅以“实现更简单”作为采纳理由。

## 4.4 G1 必须形成明确裁定

必须形成：

`docs/3.5.27-design-freeze.md`

至少冻结：

1. Node 身份模型；
2. Endpoint 身份模型；
3. Node 与 Registry Host 的绑定关系（一个 Node 允许绑定 0/1/N 个 Host）；
4. Node/Endpoint 状态归属；
5. 数据库 Schema；
6. 数据迁移；
7. API 资源关系；
8. Web UI 管理流程；
9. Endpoint 选择策略；
10. Endpoint 故障切换策略；
11. Node 共识投票语义；
12. Node/Endpoint 代次；
13. Runner slot；
14. Round ticket；
15. 锁序；
16. 事务边界；
17. 认证与 Realm；
18. TLS 与网络拨号；
19. Cache 与下载完整性；
20. 观测指标；
21. 测试矩阵；
22. 回滚方案；
23. Registry Host 维度归属（Node / Host / Endpoint 四维矩阵）；
24. 并发模型选择（M1/M2/M3）及其对 3.5.26 Round 协调的证明；
25. `sources` 字段迁移裁定表；
26. Endpoint 数量上限与配额；
27. A/B 评分维度与权重的对称性（首选方向不得作为加分项）；
28. Endpoint 选择、Round 注册与网络探测的先后时序（同时满足单次注册与故障切换）；
29. 各探测类型的校验对象、校验深度与提交时点。

任何一项没有充分证据，必须标记 `TO_VERIFY` 或 `BLOCKED`，不能用 PASS 掩盖。

G1 专题内容已并入 §0.5、§4.5、§5.2.1、§5.6、§6.8、§8.5、§9.7；不再维护独立专题文件。

---

## 4.5 G1 根决策（D1–D3）

以下三项未冻结前，G1 不得通过，G2 不得启动。

### D1：合并采用“保留退役行”还是“迁移后删除”

| 维度 | M1 保留退役行 | M2 迁移后删除 |
| --- | --- | --- |
| 旧 Source ID | 原行保留，标记 `retired/merged_into` | ID 消失，需独立别名表 |
| 外键/级联 | 不触发删除级联 | 必须先迁移全部 14 张关联表 |
| 历史归属 | 原 `source_id` 天然保留 | 需逐表回填/改挂，易破坏原始身份 |
| 调度查询 | 必须过滤退役行 | 无退役行，但迁移期复杂 |
| 唯一约束 | 退役行的 `base_url` 需与 Node 模型兼容 | 删除后无冲突 |
| API 兼容 | 旧 ID 可直接解析或重定向 | 必须 alias/tombstone |
| 回滚 | 取消退役标记即可 | 依赖备份与反向迁移 |
| 主要风险 | 退役行泄漏进候选/统计 | 级联删除历史、孤儿记录 |

**候选倾向：** M1 优先研究，理由是避免旧 ID 立即失效、减少一次性搬迁历史；但必须用真实代码验证它对 `sources.base_url UNIQUE`、候选查询、调度和统计的影响。**未验证前不得选定。**

**硬性禁止：** 合并操作不得调用现有 `DeleteSource`。现有实现会显式删除 `checks`、`source_events`、`source_realm_policy`、`breaker_state`、`source_health`、`source_health_archive`、`blob_integrity_failures`，并 `DELETE FROM sources`（`internal/store/store.go:1240-1253`）。

**D1 必须回答：**

1. 退役行是否仍参与 `ListSources`、候选池、调度、统计、导出？
2. 退役行的 `base_url` 是否保留？若保留，如何与 Node 多 Endpoint 共存？
3. 旧 ID 的 API/书签返回 301 还是 410？别名表的主键与生命周期？
4. 退役行能否被“反合并”？反合并的边界是什么？
5. M1/M2 对 14 张关联表分别需要哪些迁移步骤？

上表是合并策略（M1/M2）维度。还必须补入架构（A/B）维度，形成 A/B × M1/M2 四象限：

| 架构方案 | 合并策略 | 必须回答（候选映射，非既定答案） |
| --- | --- | --- |
| A | M1 | Node 保留哪个旧 ID？其他旧 ID 如何退役？ |
| A | M2 | Node ID 如何确定？旧 ID 如何映射？ |
| B | M1 | 两个旧 ID 是否分别成为 Endpoint ID？Node ID 从何而来？ |
| B | M2 | 两个旧 ID 如何迁移为 Endpoint？Node ID 与别名如何建立？ |

B 下「两个旧 ID 分别成为 Endpoint ID」只是待比较的候选映射，不得提前写成既定答案；仍须审查外部 ID 依赖、历史关系和表结构可行性。现有 `sources.id` 是当前数据模型的 Source ID，其目标归属由 G1 比较 A/B 后裁定。

### D2：Endpoint 独立健康、熔断与历史涉及哪些表

仅给 `checks` 增加 `endpoint_id` 不足以支撑“Endpoint 独立健康/熔断”。G1 必须逐表选择：增加 `endpoint_id`、拆成 Endpoint 明细 + Node 汇总、保留 Node 级、或仅作历史归档。

| 表 | 当前主键 | 现状 |
| --- | --- | --- |
| `checks` | `id`（`source_id` FK CASCADE） | 探测历史，已冻结需 `endpoint_id` |
| `source_health` | `(source_id, family)` | 连续失败/成功状态 |
| `source_health_scope` | `(source_id, family, scope, gen)` | 分 scope 健康 |
| `source_health_archive` | `(source_id, family, batch)` | 健康归档 |
| `breaker_state` | `(source_id, kind)` | 熔断状态 |
| `source_events` | `id`（无 FK） | 事件流 |
| `registry_host_recovery` | `(source_id, family, scope)` | Host 恢复状态 |
| `proxy_speed` | `id`（FK CASCADE） | 代理速度样本 |
| `live_speed` | `id`（FK CASCADE） | 实时速度样本 |
| `blob_integrity_failures` | `id`（无 FK） | 完整性失败记录 |

**D2 必须回答：**

1. Endpoint 健康的最小状态集是什么（连续失败、最近成功、熔断、TLS、DNS）？
2. Node 聚合状态是实时计算还是持久化？
3. 哪些表需要 `endpoint_id`，哪些保持 Node 级？
4. 旧数据如何归属到初始 Endpoint？
5. 删除 Endpoint 后，其健康/熔断历史保留多久、如何查询？

**双层健康状态机（R2.3-17，G1 必答）：** G1 必须冻结 Endpoint 健康与 Node 聚合健康的分层语义，禁止把多 Endpoint 健康压成无明确语义的混合状态机。至少冻结：

1. Endpoint 健康状态的独立判定（网络探测健康、协议可用性、连续成功/失败、熔断、TLS、DNS）；
2. Node 聚合健康的计算规则（哪些 Endpoint 结果影响 Node、Node 是否有独立连续成功/失败门槛、实时计算还是持久化）；
3. Endpoint 成功/失败对 Node 状态的影响（A 失败 B 成功不得简单判 Node 失败；B 成功不意味着 A 自动恢复）；
4. 新增、删除、禁用 Endpoint 时的聚合行为，以及 Endpoint 状态未知或部分不可用时 Node 的调度资格；
5. 禁止把 Node 聚合健康**反向写回** Endpoint 健康状态，造成状态污染。

上述为 G1 待冻结事项，不是已实现事实；与 §11 的观测指标口径必须一致。

### D3：合并期间的授权关系与运行中 Round

**授权关系：**

- `trusted_source_mappings(registry_host, source_id)` 是 Node×Host 信任；
- `source_realm_policy(source_id, host)` 与 `source_host_caps(source_id, host)` 是 Node×Host 能力/策略；
- `sources.trusted` 是单个布尔，无法表达“对 Host A 可信、对 Host B 不可信”。

规则：

1. 合并不得对上述关系取并集；
2. 每个 Host 的信任/Realm/能力必须独立确认；
3. 冲突未解决时拒绝合并，而不是默认放行；
4. 合并后的 Node 若继承某 Host 信任，必须写入审计，记录确认人、时间、原 Source。

**运行中 Round 与探测：**

1. 任一参与 Source 处于 active Round 时，合并被拒绝，或先显式结束/失效该 Round；
2. 合并前获取相关 Source 的 slot，取消 in-flight 探测；
3. bump Node/Endpoint generation 与 attempt；
4. 合并提交后，旧 generation 的迟到结果不得写入；
5. 合并事务提交前不得启动新探测，避免不可回滚的外部副作用；
6. 合并后第一轮探测必须使用新 Endpoint 身份，不得复用旧票据。

### 4.5.1 G1 专题交付物

| 编号 | 交付物 | 落点 |
| --- | --- | --- |
| G1-N1 | Source 关联表迁移矩阵 | §9.7 |
| G1-N2 | Node 字段冲突矩阵 | §5.6 |
| G1-N3 | Endpoint 输入与身份矩阵 | §5.2.1 |
| G1-N4 | 合并事务与并发规范 | §6.8 |
| G1-N5 | 健康与熔断归属矩阵 | §4.5 D2、§9.4 |
| G1-N6 | Web/API 交互与兼容规范 | §8.5 |

# 5. G1：数据模型设计要求

以下为目标设计约束，不代表 G1 前已经确定最终表名和字段。

## 5.1 Logical Node

Node 至少需要表达：

- 稳定 ID；
- 名称；
- 逻辑身份；
- 是否启用；
- 优先级；
- 分组；
- 是否可信；
- Node 级管理状态；
- 创建时间；
- 更新时间。

必须判断哪些字段可以直接沿用 `sources`，哪些字段需要调整。

Node 不应保存某一个 Endpoint 专属的 TLS、DNS、拨号 IP 和网络健康状态。

## 5.2 Endpoint

Endpoint 至少需要独立身份：

- Endpoint ID；
- Node ID；
- Scheme；
- CanonicalHost；
- EffectivePort；
- Origin；
- 是否启用；
- 是否为首选入口；
- 创建时间；
- 更新时间；
- Endpoint 级代次或等效失效标识。

必须明确唯一性约束：

- 同一个 Node 内重复 Endpoint 如何判定；
- 不同 Node 是否允许使用同一个 Origin；
- HTTP 与 HTTPS 是否视为不同 Endpoint；
- 默认端口与显式默认端口是否规范化为同一个 Endpoint；
- IPv6 压缩形式是否统一；
- 域名大小写和尾点是否统一。

不能用字符串拼接代替规范化身份比较。

### 5.2.1 输入类型与持久化 Endpoint

| 输入类型 | 持久化 Endpoint | DNS | 备注 |
| --- | --- | --- | --- |
| HTTPS 域名 | 1 个域名 Endpoint | 自动 A/AAAA | 不显示双 IP 输入 |
| HTTP 域名 | 1 个域名 Endpoint | 自动 A/AAAA | 需 HTTP 显式授权 |
| HTTPS 单 IP | 1 个 IP Endpoint | 不需要 | IP SAN；可选 `tls_server_name` |
| HTTPS 双 IP | 2 个 IP Endpoint | 不需要 | 各自 TLS 身份 |
| HTTP 单 IP | 1 个 IP Endpoint | 不需要 | 需 HTTP 授权 |
| HTTP 双 IP | 2 个 IP Endpoint | 不需要 | 各自端口可不同 |

身份规则：

1. Endpoint 至少包含 `address_kind`（domain/ipv4/ipv6）、Scheme、CanonicalHost、EffectivePort、Origin。
2. `tls_server_name` 是传输安全配置，不是 Origin；是否进入缓存键必须单独论证。
3. HTTPS IP 默认按 IP SAN 验证证书；设置 SNI 不得放宽证书验证。
4. 双 IP 不假设同端口；Web 可提供同端口快捷填写，但必须允许逐 Endpoint 修改。
5. 域名 Endpoint 只持久化一个对象；A/AAAA 解析与连接诊断作为明细保留，不创建持久化 Endpoint。
6. 重复检测以规范化 Origin 为准；原始 `base_url` 字符串唯一不等于规范化 Origin 唯一。
7. 跨 Node 是否允许相同 Origin，仍由 G1 裁定；未裁定前不得实现最终唯一约束。
8. 地址修改的身份规则：候选为“新建 Endpoint + 退役旧 Endpoint”，或“同 Endpoint bump generation + 地址历史”；G1 必须二选一。
9. 不允许 HTTPS→HTTP 自动降级；HTTP 授权必须逐 Endpoint 保存。
10. 不允许把 IPv4-mapped IPv6 等等价形式创建成两个不同 Endpoint。

## 5.3 Registry Host 维度（R1-02）

必须把 Registry Host 作为独立维度设计，至少回答：

1. 一个 Node 是否允许绑定多个 Registry Host？如果允许，上限与唯一性规则是什么？
2. 一个 Registry Host 是否允许被多个 Node 引用？
3. `source_realm_policy` 的主键是 `(node_id, host)` 还是 `(endpoint_id, host)`？
4. `source_host_caps` 的主键是 `(node_id, host)` 还是 `(endpoint_id, host)`？
5. `trusted_source_mappings` 是否继续保持 `(registry_host, source_id)`（迁移后 `source_id` 的归属由 A/B 决定），Endpoint 是否需要独立信任行？
6. `registry_host_recovery` / `registry_host_gen` 的失效边界是 Host 级、Node×Host 级还是 Endpoint×Host 级？

判定原则：

- Host capabilities 描述“这个逻辑 Registry 支持什么协议”，优先 Host 级；若同一 Node 的两个 Endpoint 实际指向不同软件版本，才允许 Endpoint×Host。
- Realm policy 描述“向哪个 Realm 申请 Token”，必须与实际认证挑战一致；不能因为同 Node 就复用。
- Trusted mapping 描述“这个 Host 信任哪些 Node”，保持 Node×Host；Endpoint 不自动继承。
- Recovery/generation 必须与它保护的证据表同粒度，不能一张 Host 级代次保护 Endpoint 级证据。

任何一项无法用现有代码证据裁定，必须标记 `TO_VERIFY`，不得默认合并。

## 5.4 Node 与 Endpoint 状态分层

必须建立状态归属表。

建议至少区分：

**Node 级：**

- enabled；
- preferred；
- trust；
- group；
- 管理状态；
- 共识身份；
- Node generation。

**Endpoint 级：**

- DNS 结果；
- 实际拨号 IP；
- TLS 验证；
- HTTP 连通性；
- Registry challenge；
- Endpoint 能力；
- 延迟；
- 吞吐；
- 最近探测时间；
- 熔断状态；
- Retry-After；
- Endpoint generation。

Node 的可用性必须由明确规则汇总，不得直接把某一个 Endpoint 的 `Supported` 写成 Node 的永久状态。

## 5.5 状态汇总

G1 必须设计明确的 Node 状态聚合函数。

至少覆盖：

| Endpoint 情况       | Node 聚合行为            |
| ----------------- | -------------------- |
| 全部禁用              | 不可调度                 |
| 全部失败              | 不可用                  |
| 一个可用、其余失败         | 可用，但保留 Endpoint 失败详情 |
| 多个可用              | 可用，允许按策略选择           |
| 部分 Unknown        | 不得伪造为全部 Supported    |
| 一个 TLS 安全失败       | 该 Endpoint 禁止使用      |
| 一个 Endpoint 被人工禁用 | 不得自动恢复               |
| Node 被禁用          | 所有 Endpoint 不得参与调度   |

必须说明 `Unknown`、`Unsupported`、`Mismatch`、`Inconclusive` 的优先级和聚合规则。

禁止把“至少一个 Endpoint 可用”推导成“所有 Endpoint 都可用”。

---

## 5.6 sources 字段迁移裁定表（R1-03）

G1 必须逐字段裁定，不得只审 `base_url`。完整字段与候选规则：

| 字段 | 层候选 | 合并规则候选 | 安全/兼容影响 |
| --- | --- | --- | --- |
| `id` | 当前身份与目标身份尚未绑定（由 A/B 决定） | A 下 Node 保留哪个 ID、B 下旧 ID 作为 Endpoint 还是新建 Node ID，均未裁定 | API/外键 |
| `base_url` | Node→Endpoint | 迁到初始 Endpoint；Node 不再唯一持有 | 高，代码引用多 |
| `name` | Node | 用户选择或输入新名 | 低 |
| `site_name` | Node | 用户选择 | 低 |
| `origin` | Node | 保留保留方的 Source Provenance；不得映射到 Endpoint Origin | 中 |
| `enabled` | Node + Endpoint | Node 由用户确认；Endpoint 保留各自状态 | 中 |
| `status` | Node 聚合 | 重新计算，不复制 | 中 |
| `note` | Node | 合并或用户输入 | 低 |
| `github_cap` | Node 或 Host | 冲突时逐 Host/Endpoint 确认 | 中 |
| `git_cap` | Node 或 Host | 同上 | 中 |
| `status_at` | Node 聚合 | 重新计算 | 低 |
| `status_reason` | Node 聚合 | 重新计算 | 低 |
| `probe_at` | Node 聚合 | 重新计算 | 低 |
| `created_at` | Node | 取最早 | 低 |
| `group_id` | Node | 冲突时用户选择 | 中 |
| `preferred` | Node | 冲突时用户选择，不得双首选 | 调度 |
| `trusted` | Node×Host | 禁止并集；逐 Host 确认 | 高 |
| `range_at` | Node 或 Endpoint | 待裁定 | 中 |
| `range_cap` | Node 或 Endpoint | 冲突时逐 Endpoint 确认 | 中 |
| `pin_state` | Endpoint | 迁到对应 Endpoint | 中 |
| `pin_ipv4` | Endpoint | 迁到对应 Endpoint | 中 |
| `pin_host` | Endpoint | 迁到对应 Endpoint | 中 |
| `pin_confirmed_at` | Endpoint | 迁到对应 Endpoint | 低 |
| `pin_grace_until` | Endpoint | 迁到对应 Endpoint | 低 |
| `pin_ipv6` | Endpoint | 迁到对应 Endpoint | 中 |
| `pin_at` | Endpoint | 迁到对应 Endpoint | 低 |

规则：

- 不允许“保留 A 的全部字段，B 只贡献地址”；每个冲突字段必须有明确规则。
- `trusted` 不得简单取 OR；必须逐 Host 确认。
- `preferred` 不得出现两个首选；合并后只能一个。
- `origin` 是 Source Provenance，不是 Endpoint Origin。
- 该表未冻结前，不得创建 `source_endpoints` 最终 Schema。

# 6. G1：Runner 与并发模型

这是本版本最重要的设计难点之一。

3.5.26 已经实现 per-Source slot、代次、attempt、Round ticket、Round 生命周期和 Engine 协调。3.5.27 必须在此基础上扩展。

## 6.1 现状：SourceSlot 是 Node 级单飞（R1-04）

已核实：`sourceSlot` 持有 `mu/gen/attempt/inflight/rerun/rerunTier/cancel`；`tryStartTicket` 在 `inflight=true` 时不启动第二个任务，只合并 rerun 并返回 `started=false`（`internal/runner/coord.go:67-80`）。因此：

- 同一 Source（未来 Node）在同一时刻只有一个探测任务；
- “多个 Endpoint 同时探测、首个有效结果胜出”不能直接沿用现有 slot；
- 任何并发模型都必须先说明它把 `inflight` 放在 Node 还是 Endpoint，以及 `attempt` 的归属。

## 6.2 三种候选并发模型（R1-04）

| 模型 | 结构 | 最大并发 | 必须证明 |
| --- | --- | --- | --- |
| M1 | Node 级单飞 + Endpoint 顺序探测 | 每 Node 1 | 故障切换时延可接受；不破坏 Round 注册 |
| M2 | Node 级协调 + Endpoint 级独立 slot | 每 Endpoint 1 | slot 生命周期、删除回收、Round 去重 |
| M3 | Node 级协调 + 有限并发竞争（候选 K=2） | 每 Node K | 提交权原语、票据维度、锁序、单票 |

G1 必须对每种模型给出：最大并发、取消行为、Node/Endpoint generation、attempt、Round ticket、旧结果拒绝提交、锁序、Node 单票保证。M3 是候选偏好，不是默认结论；未证明前不得采用。

并发配额必须分三层定义（R2-11）：

| 层级 | 上限 | 获取 | 释放 | 失效/取消 |
| --- | --- | --- | --- | --- |
| 全局探测任务 | `N_global` | 任务启动前 | goroutine 实际退出后 | 取消不等于释放 |
| 单 Node Endpoint 并发 | `K_node`（候选 2） | 进入竞争前 | 任务结束 | 旧 generation 不得占新配额 |
| 单 Endpoint 同时任务 | 1 | 单飞 | 任务结束 | attempt 递增后旧结果拒绝提交 |

必须证明：一个 Node 的多个 Endpoint 不挤占其他 Node 的调度公平性；旧任务失效但 goroutine 未退出时仍计入配额；Endpoint 删除后槽位在请求结束后释放；多 Node 同时故障切换有全局 fanout 限制。

## 6.3 目标身份分层

G1 必须比较并裁定以下候选结构：

```
NodeSlot
  ├── Node generation
  ├── Node management lifecycle
  ├── Node-level in-flight ownership
  └── EndpointSlots
        ├── Endpoint A generation
        ├── Endpoint A in-flight task
        ├── Endpoint B generation
        └── Endpoint B in-flight task
```

不得未经论证就把 NodeSlot 与 EndpointSlot 合并。

## 6.4 代次要求

必须区分：

- Node generation；
- Endpoint generation；
- task attempt；
- Round ID；
- Endpoint selection identity。

至少需要回答：

1. 修改 Node 名称是否使 Endpoint 探测失效？
2. 修改 Node 绑定的 Registry Host（或 Host 集合）是否使全部 Endpoint 失效？
3. 修改单个 Endpoint Origin 是否只使该 Endpoint 失效？
4. 删除 Endpoint 是否取消该 Endpoint 的网络探测？
5. 禁用 Node 是否使所有 Endpoint 的旧结果拒绝提交？
6. 删除 Node 是否使所有 Endpoint 的旧票据拒绝提交？
7. 新增 Endpoint 是否改变既有 Endpoint 的代次？
8. 同一个 Endpoint 被快速编辑两次，如何防止旧任务覆盖新配置？
9. Endpoint 被删除后重新添加相同 Origin，是否使用新的 Endpoint ID 或 generation？

不得只依赖 `context.CancelFunc` 作为写入准入机制。

**双层代次不可互替与提交守卫（R2.3-17，G1 必答）：** Node generation 与 Endpoint generation 是两层独立身份，不能互相替代——只检查 Node gen 可能放行被删除/改址 Endpoint 的迟到结果；只检查 Endpoint gen 可能放行 Node 整体状态变化后的旧结果。G1 必须冻结提交守卫：

1. Node 级状态变化（改名、改 Host 集合、禁用、删除）如何使旧 Node 任务整体失效；
2. Endpoint 修改 Origin、删除、禁用如何使该 Endpoint 旧任务失效；
3. Endpoint 任务结果提交时如何**同时**验证 Node 身份+Node gen 与 Endpoint 身份+Endpoint gen（约束点落在 `commitIfRoundValid` 的线性化校验，见 §6.6 与 §6.5 票据字段）；
4. 同一 Endpoint 的新旧任务竞争时谁拥有提交权（结合 attempt 判定）。

本条为 G1 待冻结的设计不变量，不是 3.5.26 既有实现事实（现状仅见 `sourceSlot` 的 Node 级 gen/attempt）。

## 6.5 票据模型

现有 `roundTicket` 必须重新评估。

候选票据字段：

```
RoundID
NodeID
NodeGeneration
EndpointID
EndpointGeneration
EndpointOrigin
TaskAttempt
Bound
```

这只是字段候选，不得在 G0 阶段直接实现。

必须证明：

- 票据不可被旧 Endpoint 任务复用；
- 票据不能跨 Node；
- Endpoint 变更可以精确拒绝旧任务；
- Node 变更可以拒绝所有旧 Endpoint 任务；
- 旧任务 finish 不会清除新任务的 inflight；
- Endpoint 删除后不会出现迟到写入；
- Round 失效后不会出现迟到提交；
- 同 Node 多 Endpoint 不会重复贡献共识结果。

**R1-05 冻结：** Round 成员以 Node 为唯一键，每 Node 每轮最多一次；Endpoint 选择信息属于任务票据，不扩大成员数量。

**R2-10 失败语义：** 第二个 Endpoint 的注册必须返回 `false`，并明确：

| 场景 | 必须行为 |
| --- | --- |
| 第二次注册失败 | 该 Endpoint 任务立即取消，不得继续探测或提交 |
| 同 Node 任务内更换 Endpoint | 允许在 Node 级注册成功后更换，但不得再次调用 `roundRegister`；只更新任务票据的 endpoint 维度 |
| 更换后票据 | 若允许更换，必须重新绑定 `endpointID/endpointGen/origin`，旧票据作废 |
| 首个 Endpoint 注册后被删除 | 不得再次调用 `roundRegister`；允许在同一 Node 成员下切换票据到其他 Endpoint，或标记本轮失败等待下一轮 |
| 本轮已 seal | 任何注册返回 `false`，不得改写 members |

以上规则必须在 G1 冻结；未冻结前不得实现 M2/M3。

**R2.1-02 注册与故障切换的时序证明：** “每 Node 每 Round 只注册一次”约束的是 **Node 级共识成员**，不是“首个 Endpoint 一经选中就不可更换”。G1 必须明确并证明：

1. Endpoint 选择/探测发生在 Node 级注册之前，还是注册之后；
2. 若先注册后探测：首个 Endpoint 失败后，必须允许在同一 Round 内改用第二个 Endpoint（否则违反 §7.3 的故障切换要求）；Node 成员不变，只更新任务票据的 `endpointID/endpointGen/origin`，不得产生第二次 `roundRegister`；
3. 若先探测后注册：注册时如何保证只注册一次，失败重试不会重复注册；
4. Node 级提交权属于 Node，Endpoint 只是执行载体；Endpoint 切换不得改变 Node 成员身份或增加票数。

必须给出一个具体时序（状态机或伪代码），同时满足：每 Node 每 Round 最多一次 `roundRegister`；首个 Endpoint 网络失败后同一 Round 内可尝试其他 Endpoint；旧 Endpoint 的迟到结果不能提交；Node 单票不变。不得只写“允许故障切换”而不说明注册与探测的先后顺序。

## 6.6 Round 投票规则

冻结要求：

**Round 的候选成员仍以 Logical Node 为单位。**

一个 Node：

- 每轮最多一个共识成员；
- 多个 Endpoint 不增加分母；
- 多个 Endpoint 的探测结果不得分别作为多个独立 Source 票；
- Endpoint 选择失败不能制造额外成员；
- Endpoint 之间的重试不得重复计票。

G1 必须设计：

- 单 Endpoint 顺序探测；
- 多 Endpoint 竞争探测；
- 首个有效结果胜出；
- 一个 Endpoint 失败后切换另一个 Endpoint；
- 多个 Endpoint 同时成功时如何选取唯一结果；
- 结果提交与 Round seal 的排序；
- Endpoint 任务取消与 Node 任务收尾。

不得在没有证明的情况下采用“所有 Endpoint 同时探测，所有成功结果都参与 consensus”。

**共识口径冻结清单（R2.3-17，G1 必答）：** 现状 `consensus` 的分母为 `len(items)`，且规则为"空票（digest 为空）不参与计数也不缩小分母"（`internal/runner/runner.go:610-634`，已冻结现状）。不得把这一空票规则直接推广成所有失败/缺席情形的通用口径。G1 必须逐项冻结：

1. 一 Node 一票：同一 Node 的多个 Endpoint 结果不增加投票权重，不因去重之外的 append 放大分母；
2. Node 参与集合如何产生（由谁、在何时、按什么快照确定）；
3. 缺席、超时、失败、无效票分别如何处理，是否计入分母——各类结果语义须先确定，再定分母口径；
4. 分母如何计算；
5. 分子与分母必须基于**同一份冻结参与集合**，不得分别动态计算；
6. Round 开始后参与集合是否允许变化；若允许，变化如何反映到已进行的共识。

去重只解决重复投票，不自动解决缺席票与分母口径问题。

**R1-08 / R2-09 提交语义拆分：** 必须区分两条路径，不得用同一个“完整校验”定义同时约束：

| 路径 | Node 级提交条件 | Endpoint 级记录 |
| --- | --- | --- |
| Runner Round 探测 | 通过该探测任务规定的协议、认证和内容验证，并取得 Node 级提交权 | 允许记录各 Endpoint 独立探测结果，受 endpointGen/attempt/生命周期守卫 |
| Gateway 实际请求 | 当前请求的响应身份、协议和内容完整性验证通过 | 记录实际使用的 Endpoint 与请求结果，不参与 Round 计票 |

两个提交入口：

1. **Node 级结果提交**：每 Round 只能成功一次；线性化点为 `commitIfRoundValid` 内的 `(roundID, nodeID, nodeGen, endpointID, endpointGen, attempt)` 校验；
2. **Endpoint 诊断提交**：允许多个 Endpoint 独立写入，但必须单独定义守卫，禁止迟到结果覆盖已提交的 Node 结果，或把失败 Endpoint 写成健康。

必须证明：Endpoint A 取得 Node 级提交权后，Endpoint B 的迟到结果不能重复投票，也不能覆盖 Endpoint 健康/诊断记录，除非通过独立的 Endpoint 诊断守卫。

**R2.1-03 探测类型与校验深度：** 上表的“内容验证”必须按探测类型逐类定义，不得默认所有探测都执行 Blob 全量 Digest。至少区分：manifest/tag 解析探测、认证/Realm 探测、Blob 样本探测、Gateway 实际请求。G1 必须为每一类给出校验对象、校验深度、提交时点和失败分类；T99 只适用于执行 Digest 校验的那一类 Runner 探测任务。

## 6.7 锁序与死锁审计

必须形成完整锁序图。

至少覆盖：

- NodeSlot；
- EndpointSlot；
- `roundGate`；
- `round.barrier`；
- `Engine.mu`；
- Store 事务锁；
- 管理入口；
- 探测入口；
- Round begin/register/seal/end；
- Endpoint 删除；
- Node 删除；
- ArchiveStale；
- CleanupArchived。

必须证明：

1. 不存在反向锁序；
2. 不会在持有数据库事务时等待网络；
3. 不会在网络阶段持有 Node/Endpoint 锁；
4. 不会在写准入回调中重入同一 slot；
5. Round 管理不会死锁等待 Endpoint 任务；
6. 锁超时不会产生部分内存副作用；
7. 失效方和提交方存在明确的线性化顺序。

任何锁序无法证明，必须停止 G1。

---

## 6.8 合并期间的并发与事务约束

合并是管理操作，但会改变 Node/Endpoint 身份、候选池和关联数据，必须与 Runner 协调。

状态机（候选）：

```
preflight
  → 校验参与 ID、权限、active Round、in-flight 探测
  → 获取相关 slot / 管理锁
  → 生成冲突计划与用户确认项
  → 备份数据库（或等效快照）
  → BEGIN IMMEDIATE
      创建/绑定 Endpoint
      迁移或改挂 14 张关联表
      处理 Node 字段冲突
      写入合并审计
      标记退役（M1）或删除（M2）
  → COMMIT
  → 提交后：bump generation、启动新探测、刷新缓存、发布事件
```

不变量：

1. 不调用 `DeleteSource`。
2. 不修改凭据文件；凭据保持 Host 级。
3. 不对 Trusted/Realm/Caps 取并集。
4. 不在 active Round 中静默改变成员。
5. 旧 generation/attempt 的迟到结果不得写入。
6. 合并事务提交前不启动新探测。
7. 审计记录与业务变更同事务提交。
8. 失败时整体回滚，不留下半合并状态。

| 失败 | 行为 |
| --- | --- |
| 冲突未确认 | 拒绝合并，不写任何行 |
| 备份失败 | 拒绝合并 |
| 迁移中途失败 | 事务回滚；旧 Source 与历史保持原样 |
| 审计写入失败 | 事务回滚 |
| 提交后探测失败 | Node/Endpoint 标记未知或异常，不回滚合并 |
| 并发合并同一 Source | 第二个请求返回冲突，不等待 |
| active Round | 拒绝合并或先失效 Round，二者择一冻结 |

# 7. G1：Endpoint 选择与故障切换

## 7.1 基本策略

Endpoint 选择必须独立于 Node 共识选择。

顺序应当是：

```
选择 Logical Node
  → 获取该 Node 的有效 Endpoint 集合
  → 按 Endpoint 选择策略选择入口
  → 执行网络访问
  → 失败时按规则尝试其他 Endpoint
  → 得到唯一 Node 级结果
```

不能把每个 Endpoint 先展开成一个 Source，再交给旧 Source 调度器。

## 7.2 选择策略

G1 至少比较：

- 用户指定首选 Endpoint；
- Endpoint 健康度优先；
- 延迟优先；
- 实际吞吐优先；
- 最近成功时间；
- 失败熔断状态；
- DNS/TLS 安全状态；
- 人工禁用状态。

必须保留人工配置优先级。

自动评分不能覆盖：

- 人工禁用；
- TLS 验证失败；
- 安全策略拒绝；
- 明确的 Mismatch；
- 尚未完成验证的 Endpoint。

不能只因为一个 Endpoint 延迟更低，就绕过 TLS 或认证安全检查。

## 7.3 故障切换

必须明确可切换与不可切换条件。

可考虑的切换条件：

- DNS 解析失败；
- TCP 连接失败；
- 连接超时；
- TLS 握手失败；
- Endpoint 熔断；
- 明确的临时 5xx；
- 429 与 Retry-After 冷却结束后的重试。

不可直接切换或必须重新认证的情况：

- 401/403；
- Realm policy 缺失；
- 认证目标不匹配；
- Registry Identity 不匹配；
- Redirect 安全校验失败；
- Manifest 内容身份不匹配；
- Digest 校验失败；
- Endpoint 被人工禁用；
- 安全策略明确拒绝。

G1 必须根据现有协议代码确定准确分类，不能机械照搬上述示例。

Node 级共识探测的故障切换必须遵守 §6.5 的注册/票据时序：切换只更新任务票据的 Endpoint 维度，不得产生第二次 `roundRegister`，也不得改变 Node 成员身份。

## 7.4 请求级切换与探测级切换分离

必须区分：

- 后台 Endpoint 健康探测；
- Gateway 请求级 Endpoint 选择；
- 单次请求的故障切换；
- Node 级共识探测。

四者不能共享一个模糊的“切换成功”状态。

其中 Node 级共识探测的 Endpoint 切换必须遵守 §6.5 的时序约束；请求级切换与探测级切换的判定结果不得互相替代。

请求级切换成功不能直接证明 Endpoint 长期健康。

后台探测成功不能保证某个特定仓库、特定认证 Realm 一定可用。

---

# 8. G1：Store、API 与 Web UI

## 8.1 Store

必须形成明确的 Store API 草案。

至少覆盖：

- CreateNode；
- UpdateNode；
- DeleteNode；
- ListNodes；
- GetNode；
- AddEndpoint；
- UpdateEndpoint；
- DisableEndpoint；
- EnableEndpoint；
- DeleteEndpoint；
- ListEndpoints；
- GetEndpoint；
- SelectEndpoint；
- CommitEndpointProbe；
- AggregateNodeStatus。

以上为能力清单，不要求照抄函数名。

Endpoint 数量上限（R1-07 / R2-07）：Store 必须在创建/导入时强制上限，超限返回明确错误，不得静默截断。G1 评估默认上限 8 个 Endpoint/Node；该值是候选，不是冻结常量。必须同时定义：单 Node 并发探测上限、全局 Endpoint 任务上限、禁用 Endpoint 是否占用配额、配置调整的授权入口。

测试与文档统一把 G1 冻结值记作 `N`，不得在测试中硬编码 8；8 只是评估起点。T97、T102、T103 必须引用同一个 `N`。

所有管理操作必须明确：

- 事务边界；
- Node generation；
- Endpoint generation；
- 任务取消；
- 旧结果拒绝提交；
- 审计事件；
- 失败回滚。

不能通过 API 层分别调用多个 Store 方法，形成不可原子回滚的复合操作。

## 8.2 API 资源关系

必须设计：

```
Logical Node
  └── Endpoints
```

API 至少应能表达：

- 创建 Node；
- 编辑 Node；
- 查询 Node；
- 查询 Node 的 Endpoint；
- 给已有 Node 添加 Endpoint；
- 编辑单个 Endpoint；
- 禁用/启用 Endpoint；
- 删除单个 Endpoint；
- 查看 Node 汇总状态；
- 查看 Endpoint 独立状态。

G1 必须裁定：

- Node 与 Endpoint 是否使用独立 REST 资源；
- Endpoint ID 是否稳定暴露给客户端；
- Node 创建时是否必须同时创建一个 Endpoint；
- Node 是否允许暂时没有 Endpoint；
- 删除最后一个 Endpoint 时 Node 如何处理；
- 是否允许一个 Endpoint 被多个 Node 引用；
- API 错误码和并发冲突语义；
- 是否采用新的请求/响应契约。

不得保留没有明确用途的旧字段 alias 或双轨接口。

API 必须显式返回 Endpoint 上限错误（例如 `endpoint_limit_exceeded`）、重复 Origin 冲突，以及“不同 Node 共享同一 Origin”的裁定结果；不得只在前端做限制。

是否不兼容旧 API 必须在 G1 明确裁定，并说明升级影响；不能默认兼容，也不能为了省事直接删除用户仍在使用的契约。

## 8.3 Web UI

目标交互：

Node 列表中，一个逻辑节点只显示一条记录。

Node 详情中显示 Endpoint 列表：

| Endpoint   | 类型   | TLS  | 网络状态 | 健康状态 |
| ---------- | ---- | ---- | ---- | ---- |
| Endpoint A | IPv4 | 独立状态 | 独立状态 | 独立状态 |
| Endpoint B | IPv6 | 独立状态 | 独立状态 | 独立状态 |

必须支持：

- 创建 Node；
- 添加 Endpoint；
- 将新 Endpoint 显式绑定到已有 Node；
- 编辑 Endpoint；
- 禁用 Endpoint；
- 启用 Endpoint；
- 删除 Endpoint；
- 查看 Endpoint 诊断；
- 查看 Node 汇总状态；
- 设置首选 Endpoint；
- 展示失败原因。

UI 不得：

- 自动把两个 IP 合并；
- 把两个 Endpoint 显示为两个逻辑节点；
- 只展示 Node 汇总状态而隐藏 Endpoint 故障；
- 把 Endpoint TLS 失败显示成 Node 整体 TLS 失败；
- 在删除 Endpoint 时误删 Node；
- 在添加 Endpoint 时隐式创建重复 Node。

## 8.4 API 与 UI 状态一致性

必须定义明确的状态来源：

- Node 配置由 Node Store 提供；
- Endpoint 配置由 Endpoint Store 提供；
- Endpoint 健康状态由 Endpoint 级持久化数据提供；
- Node 聚合状态由明确的聚合规则提供。

不能让前端自行根据多个字段推断 Node 状态。

不能同时让 API、Runner 和前端维护三套不同的 Endpoint 可用性算法。

---

## 8.5 Web/API 交互与兼容（G1-N6）

### 8.5.1 Node 列表

列：Node 名称、Endpoint 数量、聚合状态、启用/禁用、最近探测、RegistryIdentity、分组。

### 8.5.2 Node 详情

每个 Endpoint 展示：地址类型（域名/IPv4/IPv6）、Scheme、Host、Port、TLS/SNI、HTTP 授权、健康、熔断、最近探测、延迟、认证状态。

操作：启用/停用、修改地址、删除、独立探测、查看历史、查看 TLS/认证。

### 8.5.3 新增

- 新增 Node：Node 与 Endpoint 集合在一个事务中创建；语法校验失败整体回滚；健康探测异步。
- 给现有 Node 添加 Endpoint：只新增 Endpoint，不新建 Node。
- 双 IP：两个 Endpoint，允许逐 Endpoint 端口。

### 8.5.4 合并向导

1. 选择旧 Source；
2. 展示身份、地址、历史条数、关联关系；
3. 选择保留的 Node 身份；
4. 逐项展示冲突（Node 字段、Host、Realm、Trusted、凭据、历史）；
5. 要求用户逐项确认；未确认项阻止提交；
6. 明确提示旧 ID 退役方式与不可逆性；
7. 执行并展示结果与审计记录。

不得把合并功能藏在普通编辑页，也不得让用户通过删除再添加实现合并。

### 8.5.5 旧 ID 与旧 API

- 候选：`source_id_aliases(old_id, new_node_id, new_endpoint_id, created_at, reason)`；
- API 行为二选一：301 重定向到新 Node，或 410 返回别名信息；
- Web 旧链接必须可解析；
- 未迁移的旧 Source 在 legacy 模式中保持可用；
- legacy 模式的生命周期必须冻结（只读、隐藏、删除的条件）。

### 8.5.6 合并审计记录

至少包含：操作人、时间、请求 ID；参与合并的旧 Node/Source ID；保留的 Node ID；新建/迁移的 Endpoint ID；迁移的关联表与行数；人工确认的冲突项与选择；旧 ID 的别名/退役方式；是否可撤销与撤销入口；失败原因（若失败）。

# 9. 数据迁移与兼容

这是本版本的高风险工作，必须单独审计。

## 9.1 迁移目标

迁移目标不预设 Node/Endpoint 的具体映射形式。方案 A 与方案 B 都必须满足：

1. 既有 Source ID 的历史可追溯性不得丢失；
2. 既有外键、审计、统计、日志和历史引用不得失去语义；
3. 如果旧 Source ID 不再作为 Node ID，必须提供稳定、可查询、可验证的映射（旧 ID ↔ 新 Node ID / Endpoint ID）；
4. 迁移必须保持以下业务数据：Source 名称、分组、优先级、trusted 状态、凭据关联、RegistryIdentity、Realm policy、Host capability、探测历史、健康状态、熔断状态、审计关系、可信映射、业务统计。

不能只证明 `sources` 主表数据没有丢失。

方案 A 与方案 B 必须分别给出旧 ID 映射表；G1 根据外部 API 兼容性、历史关系、迁移风险和并发复杂度裁定，不得以本节任何图示预选方案。现有 `sources.id` 是当前数据模型的 Source ID；它在目标模型中是 Node ID 还是 Endpoint ID，由 G1 比较 A/B 后裁定，本节不预设。

## 9.2 迁移前清点

必须提供迁移前数据清单：

- Source 总数；
- 启用/禁用数量；
- 每个 Source 的 BaseURL；
- 重复 Origin 情况；
- 规范化后冲突情况；
- Realm policy 数量；
- Host caps 数量；
- checks 数量；
- source_events 数量；
- health/recovery 数量；
- breaker 状态数量；
- trusted mappings 数量；
- 可能存在孤儿记录的表。

不得把测试数据库的统计当成生产数据统计。

真实生产数据只读检查必须单独授权。

## 9.3 迁移约束

默认采用可审计、可重复验证的迁移策略。

必须保证：

1. 旧 Source ID 的历史可追溯性不变；若旧 ID 不再作为 Node ID，必须提供稳定映射；
2. 每个旧 Source 至少产生一个可访问的初始 Endpoint；不得因迁移产生额外投票者；
3. 迁移重复执行不会创建重复 Endpoint；
4. Endpoint Origin 规范化不改变实际访问目标；
5. 迁移失败时能够回滚；
6. 迁移前后行数和关键字段可以核对；
7. 外键关系正确；
8. 迁移不会重置用户禁用状态；
9. 不会自动扩大可信映射；
10. 不会改变凭据加密和 AAD；
11. 不会改变 Cache Epoch；
12. 不会改变 Manifest/Blob 身份规则；
13. 如果 G1 冻结的唯一性模型需要对 `sources` 做表重建，必须给出 SQLite 重建步骤：在同一 SQLite 事务内完成旧表删除、新表改名及相关索引/触发器/视图恢复，事务提交前完成行数/ID/唯一性/外键/目标 Schema 全部校验，失败时整体事务回滚到迁移前完整旧表；此处是数据库内部事务级表替换，不是 §9.3.1 禁止的文件系统原子发布；若唯一约束迁移到新表，则按同一标准给出新表的迁移与回滚；
14. 表重建期间不得对外提供写服务；迁移脚本必须可重复执行且幂等；
15. 离线迁移工具 `cmd/db-migrate` 必须覆盖：Schema 生成、旧库入口、`schema_meta` 版本/hash 更新、事务、备份与回滚；迁移失败后旧版本二进制必须仍能启动。

## 9.3.1 数据库迁移冻结文本（G1 冻结项）

以下为 G1 必须冻结的迁移约束。**目标模型冻结为：单轨、单数据库、单事务、原地重建的一次性迁移。** 若 G0 证明目标模型不改变 Canonical Schema、无需迁移，则本节整体不适用；但不得因此把"不需要迁移"解释为运行时兼容绕过 schema 变更。冻结基线 `7a3985ca` 的行号仅作对照锚点，不作为任务书规范内容；SQLite 引擎能力边界以 `docs/evidence/3.5.27/migration-transaction-boundary-evidence.md` 归档的原始实测为准。

### 冻结的迁移执行模型（唯一）

3.5.27 采用单数据库文件原地重建，唯一执行顺序冻结如下：

1. 停止 Mirror Lens 服务，确认无其它进程持有该数据库的读写连接；确认迁移窗口独占。
2. 迁移前完成可验证的一致性备份（见"WAL、备份与提交持久性"）。
3. 以**可写**方式打开原数据库；事务外设置 `PRAGMA foreign_keys=OFF`，保持原有 `journal_mode` 不变（除非 G0 证明必须改变）。
4. 执行唯一的 `BEGIN IMMEDIATE`。
5. 在同一事务内完成全部 DDL、存量数据转换、索引与约束重建、关系重建、`schema_meta` 版本与元数据更新。
6. 事务内完成提交前校验（见"提交前完整性验证"）。
7. 全部通过则 `COMMIT`；任意步骤失败则 `ROLLBACK`，原库保持迁移前完整旧版本。
8. 事务外重新启用 `PRAGMA foreign_keys=ON` 并确认实际返回值为 `1`；重新打开数据库做最终验证；只有最终目标版本完整通过验证，才允许启动目标版本服务。

禁止项（不得由实施 Agent 自行选择替代方案）：禁止 staging 数据库作为迁移执行模型；禁止跨库 `ATTACH` 复制与多数据库联合迁移；禁止分阶段 Schema 发布；禁止多事务回填；禁止以文件系统原子发布（`publishNoClobber`）替代数据库事务。备份仅作恢复保障，不是第二条迁移轨道，也不能代替事务回滚。

### 安全属性变化：放弃迁移期间旧库只读保护

现有 staging 模式的旧库全程以 `mode=ro&query_only(1)` 打开、不被写入（`cmd/db-migrate/main.go:187,197`），失败即丢弃临时库。改为原地单事务重建后，目标库必须以可写方式打开，**放弃迁移期间旧库只读保护**，这是采用单事务必须接受的安全属性变化，须显式记录于 G1 冻结结论。两种保障分工冻结为：事务回滚是迁移失败时的首要恢复机制；备份恢复是提交后故障或外部损坏时的灾难恢复机制，不得把备份恢复写成迁移失败时的常规回滚路径。

### 事务边界：外键关闭与提交前验证

`PRAGMA foreign_keys` 为连接级设置且在事务内为 no-op（`main.go:243`、`main.go:299` 按规则置于事务外），实测事务内设为 ON 后实际仍为 0（`migration-transaction-boundary-evidence.md` CASE 2）。因此冻结：事务外设 `foreign_keys=OFF` → 全程表重建期间外键保持关闭 → 提交前校验 → `COMMIT` → 事务外重新启用并验证。不得假设事务内还能开启外键运行 `RENAME`。

提交前必须在同一事务内完成以下校验，**逐项检查返回集、非空即中止**，不得只判断 SQL 是否执行成功：

1. `PRAGMA foreign_key_check`：外键关系完整性（CASE 5 证明可发现违规行）；
2. `PRAGMA integrity_check`：数据库结构与页面完整性（不代替 `foreign_key_check`，CASE 9 证明两者不可互替）；
3. 关键表行数与旧 ID → 新 ID 映射校验；
4. 唯一索引冲突检查；
5. 必要的 CHECK 约束与 NOT NULL 约束验证；
6. 目标 Schema 结构与预期目标版本比对（锚定 `schema_meta` 版本常量，当前 `internal/store/schema/schema.go:19` 为 `3.5.17`，以 G1 取证时实际值为准，不是应用版本号 `internal/version/version.go:13` 的 `3.5.26`）。

提交后必须确认 `foreign_keys` 实际为 `1`，并确保后续应用连接同样启用外键；不得出现迁移连接关闭外键后被连接池复用、导致应用连接继续在外键关闭状态运行（CASE 8 证明该 pragma 不持久化）。

### "无中间态"的三层定义

1. 事务内部未提交的物理页、WAL 内容与临时表结构：**允许**（事务正常机制）。
2. 对外可见的半迁移 Schema 或部分迁移数据：**禁止**。
3. 可部署、可启动的中间版本或双轨兼容版本：**禁止**。

最终要求：数据库对外只有两个可观察状态——迁移前完整旧版本、事务提交后完整目标版本；不存在可启动、可发布的中间 Schema 版本。由于 WAL 模式下 `BEGIN IMMEDIATE` 不排除其它读连接、只阻塞其它写连接（CASE 7：writer=99 时 reader 仍读到 1），仅靠数据库事务不足以保证系统层面无外部可观察旧状态；因此"停服务 + 独占迁移窗口 + 最终验证后才解除维护状态"是冻结的必要条件，不是可选建议。

### 表重建算法（G0/G1 必须冻结，不得留给实施期临时决定）

SQLite 的 `ALTER TABLE RENAME` 即使在 `foreign_keys=OFF` 下也会改写其它 Schema 对象（子表外键、视图、触发器）中的表引用（CASE 6 实测：子表 `REFERENCES parent(id)` 被改写为 `REFERENCES "parent_new"(id)`，视图同步被改写）。因此 G0/G1 必须对所有涉及的父子表组合验证并冻结最终算法，至少覆盖：创建新表 → 从旧表复制数据 → 删除旧表 → 将新表改名为目标表名 → 恢复索引/触发器/视图 → 检查所有外键引用仍指向最终表 → 执行 `foreign_key_check` 与 `integrity_check`。引用保留策略须二选一并冻结：或在事务外设置 `PRAGMA legacy_alter_table=ON` 固定引用语义（CASE 6 对照实测：读回实际值 1，开启后子表 FK、视图、触发器引用均保持 `parent` 不变），或在事务内显式枚举并恢复全部索引/触发器/视图定义（CASE 6 对照实测：默认读回 0，RENAME 会把引用改写为 `"parent_new"`，故须显式恢复）。两条路径均已实测有效，G0/G1 须据真实父子表组合二选一冻结。不得笼统写"关闭外键即可"。

### 故障注入与进程级恢复验证

故障注入不得只覆盖普通 SQL 错误，须覆盖：`第一次 DDL 后`、`数据复制中途`、`主键映射校验失败`、`索引创建失败`、`外键检查发现违规`、`元数据更新后且提交前`——以上全部预期事务整体回滚。另须覆盖两个进程级场景：（a）事务进行中强制终止迁移进程，重启后数据库恢复到完整旧版本；（b）提交已成功但事务外"重新启用外键 + 最终验证"尚未完成时崩溃，重启须以数据库内 `schema_meta` 版本为准识别已完整迁移的目标版本，不重复执行迁移、不误判为迁移失败。进程终止测试必须真实杀进程后重开数据库检查，不得仅用代码主动调用 `ROLLBACK` 模拟。

### WAL、备份与提交持久性

不在迁移事务内切换 `journal_mode`；保留原有 journal mode，除非 G0 证明必须改变。迁移前完成可验证的一致性备份：禁止直接复制主库 `.db` 文件（CASE 10 实测 WAL 下 cp 主库导致 `no such table`）；允许 `VACUUM INTO`（CASE 10 证明输出完整）或 SQLite backup API；备份后必须实际打开并查询验证可用。事务提交后验证最终 Schema、版本号与关键数据，全部通过后才解除服务维护状态。`synchronous` 要求由 G0 结合原库配置取证后冻结。

### 迁移边界与 A/B 中立

迁移边界（哪些表、索引、外键、KV、缓存记录、运行状态需转换，哪些保持不变）、旧 Source 到 Logical Node / Endpoint 的具体映射、14 张 `source_id` 关联表的逐表处理，仍由 G0/G1 按 A/B 中立原则取证决定，不得因冻结了执行原则就提前定案。任意数据冲突、无效地址、无法映射记录、唯一性冲突一律中止事务，不得静默合并或丢弃。

### 双轨三定义

"不允许双轨并存"冻结为三条可验收约束：

1. **迁移入口唯一且离线**：`cmd/db-migrate` 是唯一合法迁移路径，且为离线工具；运行时 `store.Open` 承担零迁移语义——不迁移、不补列、不回填（`internal/store/store.go:204`）。
2. **目标版本唯一且锚定 schema_meta 常量**：一次发布只有一个 `schema_meta` 目标版本（当前 `schema.go:19` 为 `3.5.17`，以 G1 取证时实际常量值为准），不是应用版本号；应用版本升级不自动触发 schema 版本变更；不允许新旧版本同时可写。
3. **回退单向且整体回退**：回退是代码 + 数据库副本 + 密钥的整体恢复（`store.go:206-207`），不允许旧 schema 与新 schema 同时对外服务，不存在"代码回退但数据保持"的路径。

### G0 独立命题：是否需要数据库迁移

列为 G0 必须查明事项。在严格守卫下"旧 schema 新代码可读"不存在，因此"不需要迁移"只剩一种可能——**必须证明目标模型不改 Canonical Schema**。Logical Node + 多 Endpoint 若涉及新表、`endpoint_id`、唯一约束变更，即为 schema 变更，须走本节冻结的单事务迁移。是否真的需要迁移、具体表结构、14 张关联表处理、A/B 映射仍由 G0/G1 取证，不因本节冻结而提前认定完成。

### 阶段化实施约束与既有事实

G2 每阶段合入 `main` 后，`main` 必须保持可构建、可对空库启动、可测试；不对现存旧库部署是严格守卫（`schema.go:109-128` 版本 + 结构 hash + 元数据声明 hash 三重校验）的预期行为，不是阶段缺陷；守卫优先于"每阶段可部署"。

既有事实（G1 只确认阶段化不破坏守卫）：schema 三重校验与启动即 `Verify`（`store.go:216`）、运行时零迁移语义（`store.go:204-207`）、现有 staging + `publishNoClobber` 原子发布（`main.go:187,197,231-241,331`）及其失败只删 tmp——后者是**当前基线的事实**，不是 3.5.27 采用的迁移模型。

## 9.4 历史数据归属

不得把所有历史数据简单复制到每一个 Endpoint。

必须逐表裁定：

- 旧 Source 历史是否归属于 Node；
- 是否能够合理归属于初始 Endpoint；
- 哪些历史只保留原 Source ID；
- 哪些统计需要标记为迁移前数据；
- 哪些历史不应复制；
- 哪些表需要新增 Endpoint ID；
- 哪些表需要同时保存 Node ID 与 Endpoint ID。

尤其禁止把旧 Source 的成功样本复制到新建的所有 Endpoint，使新 Endpoint 在没有真实探测前就显示健康。

**R1-06 / R2-06 冻结要求：** `checks` 必须具备 Endpoint 维度（`endpoint_id`）；是否保留 `source_id`、旧行归属、Node 级聚合与历史查询 API 由 G1 裁定。旧行只映射到迁移时对应的初始 Endpoint，不得复制到后续新增 Endpoint。未加 Endpoint 维度时，Endpoint 独立探测后的历史无法追踪实际入口，T41/T47 无法验证。

---

## 9.5 sources 字段迁移映射（R1-03）

以 §5.6 的裁定表为准，逐字段给出旧值 → 新位置的映射、默认值、空值语义；迁移一次到位，不设兼容期读写规则。`base_url` 必须映射到初始 Endpoint 的 `origin`，同时保留 Node 的展示名称；不得把 `base_url` 直接当作 Node 身份。

## 9.6 表重建与回滚

对 `sources` 的唯一约束、`checks` 的 Endpoint 维度、Endpoint 新表，必须分别给出：

1. 迁移前一致性备份与校验和；
2. 表重建的精确 SQL、DROP/RENAME 顺序与索引/触发器/视图恢复算法（见 §9.3.1）；
3. 行数、ID、唯一性、外键的迁移前后对照；
4. 失败注入与进程级恢复演练（见 §9.3.1）；
5. 事务整体回滚后目标版本不启动、旧版本完整可用。

表重建、数据回填、索引与外键调整、`schema_meta` 元数据更新**全部属于同一事务**，不得拆成多个事务或多个发布阶段。未完成回滚与故障注入演练，不得进入 G2。

## 9.7 14 张 source_id 关联表迁移矩阵（G1-N1）

已核实：14 张表引用 `source_id`；9 张为 `ON DELETE CASCADE`，5 张无外键。

| 表 | 主键 | FK/CASCADE | 业务层候选 | 合并动作候选 | 需 `endpoint_id` | 历史语义 |
| --- | --- | --- | --- | --- | --- | --- |
| `source_realm_policy` | `(source_id, host)` | CASCADE | Node×Host | 逐 Host 确认，禁止并集 | 待裁定 | 保留原授权主体 |
| `source_host_caps` | `(source_id, host)` | CASCADE | Node×Host | 逐 Host 确认 | 待裁定 | 保留原判定 |
| `trusted_source_mappings` | `(registry_host, source_id)` | CASCADE | Node×Host | 逐 Host 确认，禁止并集 | 否 | 保留原信任关系 |
| `trusted_mapping_audit` | `id` | 无 | 历史/审计 | 保留原 `source_id` | 可选 | 不改变原始主体 |
| `checks` | `id` | CASCADE | Endpoint 历史 | 回填 `endpoint_id`；`source_id` 改挂或改 FK | 是 | 保留原 Endpoint 归属 |
| `proxy_speed` | `id` | CASCADE | Endpoint 指标 | 迁移或归档 | 待裁定 | 保留原归属 |
| `live_speed` | `id` | CASCADE | Endpoint 指标 | 迁移或归档 | 待裁定 | 保留原归属 |
| `source_events` | `id` | 无 | 历史/事件 | 保留原 `source_id`，补映射 | 可选 | 保留事件发生时身份 |
| `source_health` | `(source_id, family)` | CASCADE | Endpoint 状态 | 加 `endpoint_id` 或拆表 | 是（候选） | 保留原 Endpoint 状态 |
| `source_health_archive` | `(source_id, family, batch)` | 无 | 历史归档 | 加 `endpoint_id`，只增不改 | 是（候选） | 不改变原始归属 |
| `source_health_scope` | `(source_id, family, scope, gen)` | CASCADE | Endpoint 状态 | 加 `endpoint_id` 或拆表 | 是（候选） | 保留 scope 语义 |
| `registry_host_recovery` | `(source_id, family, scope)` | CASCADE | Host×Endpoint | 逐 Host/Endpoint 迁移 | 待裁定 | 保留恢复代次 |
| `blob_integrity_failures` | `id` | 无 | 历史/诊断 | 保留原 `source_id`，补 `endpoint_id` | 可选 | 保留故障时归属 |
| `breaker_state` | `(source_id, kind)` | 无 | Endpoint 状态 | 加 `endpoint_id` 或重建 | 是（候选） | 保留原熔断状态 |

规则：

1. 不得把所有旧 `source_id` 改成保留 Node ID；这会破坏审计语义。
2. 历史可查询性与历史原始身份分开；查询层可聚合，存储层不得改写原始主体。
3. CASCADE 表必须先迁移再删除；无 FK 表必须显式处理，不得依赖级联。
4. `checks` 仅加 `endpoint_id` 不够；若删除旧 Source，`source_id` 的 CASCADE 仍会删行，必须先改挂 `source_id` 或调整 FK。
5. `source_health_archive`、`source_events`、`trusted_mapping_audit`、`blob_integrity_failures` 只增不改。
6. 每张表必须有迁移前后行数、主键、外键、唯一性对照。

# 10. 缓存与下载完整性

本版本必须保持现有缓存身份与内容完整性原则。

## 10.1 缓存身份

Node ID 和 Endpoint ID 不得直接取代：

- RegistryIdentity；
- Manifest Cache Key；
- Blob Digest；
- 内容校验身份。

缓存键必须继续由当前协议和资源身份规则决定。

Endpoint 选择变化不能导致相同内容被错误视为不同 Manifest，也不能导致不同内容因同属 Node 而被视为相同内容。

**缓存身份与 Endpoint 身份隔离（R2.3-17，G1 必答）：** 必须分别冻结 Blob 内容身份、Manifest 逻辑身份、Endpoint 网络身份、Source/Node 逻辑身份，以及缓存验证器（ETag、Last-Modified 等）的适用范围。禁止把 Endpoint URL、Node ID 或 Endpoint ID 混入不应包含它们的缓存键；禁止把不同来源的验证器错误复用。验证器适用范围必须与 §2.5 Gateway 回源路径、§3.3 认证边界一致。此条与既有"Node/Endpoint ID 不得取代 RegistryIdentity/Manifest Cache Key/Blob Digest"口径一致，不削弱既有缓存规则。

## 10.2 Endpoint 切换

Endpoint 切换必须记录实际回源入口，但不能改变内容身份。

必须验证：

- Manifest digest；
- Blob digest；
- Content-Length；
- ETag；
- Last-Modified；
- Range；
- 206；
- 416；
- 完整响应；
- 中断响应；
- 重试响应。

## 10.3 失败关闭

以下情况不得将不完整或未经验证的数据写入正式缓存：

- Endpoint 切换后内容不一致；
- Digest 不一致；
- Range 区间不匹配；
- 响应体中途失败；
- 认证目标错误；
- Manifest 身份不匹配；
- 旧 Endpoint 结果迟到；
- Endpoint 代次已失效。

必须证明失败时 `.part`、Blob 和 Cache Entry 的状态不会被污染。

---

# 11. 观测、日志与指标

3.5.27 必须让运维人员区分 Node 故障与 Endpoint 故障。

至少考虑以下指标：

### Node 级

- Node 总数；
- 启用 Node 数；
- 可调度 Node 数；
- Node 聚合健康状态；
- Node 级探测结果；
- Node 级候选选择结果；
- Node 级共识结果。

### Endpoint 级

- Endpoint 总数；
- 启用 Endpoint 数；
- DNS 成功率；
- TCP 连接成功率；
- TLS 成功率；
- Endpoint TTFB；
- Endpoint 延迟；
- Endpoint 吞吐；
- Endpoint 熔断数量；
- Endpoint 切换次数；
- Endpoint 探测耗时；
- Endpoint 最后成功时间；
- Endpoint 最后失败原因。

日志必须同时能关联：

- Node ID；
- Endpoint ID；
- Round ID（适用时）；
- task attempt；
- Node generation；
- Endpoint generation；
- Origin；
- 实际拨号 IP。

不得在日志和 Metrics 中泄漏 Token、Authorization、凭据密文或其他敏感数据。

**观测语义对齐（R2.3-17，G1 待冻结）：** Node 聚合健康与 Endpoint 健康的指标口径必须与 §4.5 D2 的双层状态机一致，不得把 Node 聚合状态反向写回 Endpoint 指标。日志/Metrics 中 Node ID 与 Endpoint ID 必须可区分；实际回源 Endpoint 的记录应反映最终完成响应的 Endpoint（与 §2.5 `X-ML-Source` 的 G1 待冻结语义一致），Gateway 重试后不得仍记录最初选中的 Endpoint。`X-ML-Source` 是否扩展 Node/Endpoint 维度属观测性设计项，由 G1 冻结字段名、语义与兼容性，未冻结前不改既有响应头。

高基数标签必须谨慎处理，不能直接把完整 URL、IP 和动态错误字符串全部作为 Prometheus label。

---

# 12. G2：实施阶段

G2 只有在 G1 设计冻结通过且获得明确实施授权后才能开始。

## 12.1 实施前置条件

必须全部满足：

- G0 PASS；
- G1 PASS；
- `docs/3.5.27-design-freeze.md` 已存在；
- 所有 P0/P1 设计问题已关闭；
- Schema 迁移方案已审定；
- Node/Endpoint 并发模型已冻结；
- Round 投票模型已冻结；
- 认证和 Realm 安全边界已冻结；
- API/UI 契约已冻结；
- 测试矩阵已冻结；
- 回滚方案已冻结；
- 文件所有权矩阵已冻结；
- `FREEZE_SHA` 已记录；
- 明确的 G2 授权已取得。

## 12.2 推荐实施顺序

不得多 Agent 同时修改同一核心文件。

建议按以下顺序：

**阶段 A：数据模型与迁移**

- Host 维度归属与 `sources` 字段归类；
- 新增 Endpoint 数据模型；
- 新增 Store CRUD；
- 新增 Schema；
- 实现迁移；
- 实现迁移验证。

阶段 A 允许修改 Schema、Store 和离线迁移工具；迁移后既有单 Endpoint 场景的 Gateway 请求行为、Runner 调度行为、共识结果、认证边界和缓存语义必须保持等价。不得在阶段 A 提前接入多 Endpoint 选择、并发探测或故障切换。

**阶段 B：Node/Endpoint Store 边界**

- Node 级读写；
- Endpoint 级读写；
- Endpoint generation；
- Node generation；
- 事务一致性；
- 删除与归档；
- 旧结果写入守卫。

**阶段 C：Endpoint 探测**

- Endpoint 独立探测；
- Endpoint TLS 状态；
- DNS 与拨号 IP；
- Endpoint 健康状态；
- Endpoint 熔断；
- 结果持久化；
- 失效票据拒绝写入。

**阶段 D：Runner 协调**

- NodeSlot/EndpointSlot；
- 任务票据；
- generation；
- attempt；
- Round 成员绑定；
- Round 失效；
- Endpoint 切换；
- Node 单票约束；
- Archive/Cleanup 协调。

**阶段 E：Gateway**

- Node 候选选择；
- Endpoint 选择；
- Endpoint 故障切换；
- 认证；
- Realm；
- TLS；
- Redirect；
- 内容完整性；
- 缓存写入。

**阶段 F：API 与 Web UI**

- Node API；
- Endpoint API；
- Node 列表；
- Node 详情；
- Endpoint 管理；
- 状态展示；
- 错误提示；
- 删除确认。

**阶段 G：集成与性能**

- 并发测试；
- 故障注入；
- Race；
- 性能基准；
- 迁移测试；
- 真实环境验收。

## 12.3 实施禁止事项

- 不得直接修改 `main`；
- 不得绕过冻结设计；
- 不得删减测试来适配实现；
- 不得把 `NOT_RUN` 标成 PASS；
- 不得用模拟结果替代真实环境验收；
- 不得把 Endpoint 失败吞成 Node 成功；
- 不得把 Node 多 Endpoint 当作多个共识来源；
- 不得在网络请求期间持有数据库事务；
- 不得使用取消 context 代替写入代次校验；
- 不得为降低复杂度删除 Round 屏障；
- 不得修改凭据格式和 AEAD AAD；
- 不得改变缓存身份与 Digest 语义；
- 不得未经授权修改生产配置或生产数据库。

---

# 13. 测试矩阵

所有测试必须有独立测试名称、明确断言和可复现结果。

## 13.1 Node/Endpoint 数据模型

- T01：旧 Source 按 G1 选定方案迁移，身份映射可验证；
- T02：按 G1 选定方案的 ID 映射稳定可验证；
- T03：Endpoint ID 独立；
- T04：同 Node 重复 Endpoint 被正确处理；
- T05：不同 Node 相同 Origin 的规则正确；
- T06：IPv4 规范化；
- T07：IPv6 规范化；
- T08：域名大小写和尾点规范化；
- T09：默认端口规范化；
- T10：HTTP/HTTPS 被正确区分；
- T11：非法 Endpoint 拒绝；
- T12：删除 Endpoint 不删除 Node；
- T13：删除最后一个 Endpoint 的状态正确；
- T14：删除 Node 的级联关系正确。

## 13.2 迁移

- T15：空数据库迁移；
- T16：既有数据库迁移；
- T17：重复迁移；
- T18：迁移中途失败回滚；
- T19：迁移前后旧 ID 映射可追溯（方案相关）；
- T20：Realm policy 迁移；
- T21：Host caps 迁移；
- T22：trusted mappings 迁移；
- T23：checks 历史迁移；
- T24：source_events 历史归属；
- T25：breaker 状态迁移；
- T26：凭据与 AAD 不变；
- T27：迁移不复制健康状态到新 Endpoint；
- T28：迁移不重置人工禁用状态；
- T115：单事务覆盖验证——DDL、数据转换、索引/约束重建、`schema_meta` 更新全部在同一事务内，提交前外部只见旧版本；
- T116：提交前完整性验证——`foreign_key_check` 返回集非空即中止、`integrity_check`、行数/ID 映射、唯一性、目标 Schema 比对逐项生效；
- T117：表重建引用恢复——父表重建后子表/视图/触发器引用指向最终表；
- T118：故障注入矩阵——DDL 后/复制中途/映射校验失败/索引失败/外键违规/元数据后提交前，全部整体回滚；另须覆盖 `COMMIT` 本身返回错误：`COMMIT` 报错不得报告迁移成功；事务仍活动则必须回滚；连接或进程状态不确定则关闭连接、重开数据库，以 `schema_meta`、目标 Schema 和完整性检查确认实际状态，只有确认目标版本完整提交才报告成功，状态不确定时不得直接重跑迁移；
- T119：进程级恢复——事务中强制终止进程后重开得到完整旧版本；提交后收尾前崩溃重开识别目标版本、不重复迁移；
- T120：WAL 一致性备份——`VACUUM INTO`/backup API 备份可打开查询，直接 cp 主库被拒绝。

## 13.3 Node 与 Endpoint 状态

- T29：Node 禁用后所有 Endpoint 不可调度；
- T30：单个 Endpoint 禁用不影响其他 Endpoint；
- T31：Endpoint TLS 失败只影响该 Endpoint；
- T32：Endpoint DNS 失败只影响该 Endpoint；
- T33：一个 Endpoint 可用时 Node 聚合规则正确；
- T34：全部 Endpoint 失败时 Node 状态正确；
- T35：Unknown 不被伪造成 Supported；
- T36：Mismatch 不被自动恢复；
- T37：人工禁用不会被自动探测覆盖；
- T38：Node 状态聚合可重复计算且结果一致。

## 13.4 Runner 与并发

- T39：同 Node 同 Endpoint 不产生重复任务；
- T40：同 Node 多 Endpoint 不重复贡献共识票；
- T41：Endpoint 任务票据绑定正确；
- T42：Node generation 失效拒绝旧任务；
- T43：Endpoint generation 失效拒绝旧任务；
- T44：旧任务 finish 不清除新任务 inflight；
- T45：Endpoint 删除后迟到结果拒绝写入；
- T46：Node 删除后迟到结果拒绝写入；
- T47：Endpoint 修改后旧 Origin 结果拒绝写入；
- T48：Round 成员仍以 Node 为单位；
- T49：Round 分母不因 Endpoint 数量增加；
- T50：Round seal 后拒绝迟到提交；
- T51：Round invalidate 后拒绝迟到提交；
- T52：Node 管理操作与 Round 正确排序；
- T53：Endpoint 管理操作与 Round 正确排序；
- T54：ArchiveStale 逐 Node 协调；
- T55：CleanupArchived 逐 Node 协调；
- T56：锁竞争超时无内存副作用；
- T57：并发编辑不存在旧结果覆盖新配置；
- T58：完整并发矩阵通过 race。

## 13.5 Gateway 与认证

- T59：Node 候选选择正确；
- T60：Endpoint 选择只发生在 Node 内；
- T61：Endpoint 失败切换正确；
- T62：人工首选 Endpoint 生效；
- T63：人工禁用 Endpoint 不会被选中；
- T64：TLS 验证失败 Endpoint 不会被使用；
- T65：不同 Endpoint 的 Realm 不被错误共享；
- T66：Token 不会发送到未经授权的 Endpoint；
- T67：Redirect 跨 Origin 校验正确；
- T68：DNS rebinding 防护保留；
- T69：实际拨号 IP 与安全校验一致；
- T70：Endpoint 切换不污染缓存；
- T71：Manifest 身份正确；
- T72：Blob Digest 正确；
- T73：Endpoint 切换不错误续传；
- T74：部分响应失败不写入完整缓存；
- T75：旧 Endpoint 响应不能覆盖新请求状态。

## 13.6 API 与 Web UI

- T76：创建 Node；
- T77：创建 Node 时创建初始 Endpoint；
- T78：给已有 Node 添加 Endpoint；
- T79：编辑 Endpoint；
- T80：禁用 Endpoint；
- T81：启用 Endpoint；
- T82：删除 Endpoint；
- T83：删除 Node；
- T84：Node 列表不重复展示 Endpoint；
- T85：Node 详情显示全部 Endpoint；
- T86：Endpoint 独立诊断正确；
- T87：Node 聚合状态正确；
- T88：并发编辑冲突有明确错误；
- T89：前端不自动合并 Node；
- T90：API 和 UI 状态一致。

## 13.7 反向注入

必须证明关键测试不是空壳。

至少进行：

- 移除 Node generation 校验，相关测试必须失败；
- 移除 Endpoint generation 校验，相关测试必须失败；
- 移除 Round Node 唯一性约束，相关测试必须失败；
- 移除 Endpoint 删除后的旧任务拒绝，相关测试必须失败；
- 移除 Realm Endpoint 约束，相关安全测试必须失败；
- 移除跨 Endpoint 内容完整性校验，相关测试必须失败；
- 移除人工禁用守卫，相关测试必须失败。

反向注入必须记录：

- 注入位置；
- 注入内容；
- 预期失败；
- 实际失败；
- 测试恢复；
- 文件校验和。

不得为了制造测试失败而破坏无关路径。

---

## 13.8 R1/R2 专项测试（R1-01…R1-08、R2-01…R2-15）

- T91：审计 worktree 门禁（人工验收）——按 §1.2 命令执行并记录输出；HEAD 不等于冻结 SHA、工作树非空、版本常量不是 3.5.26 时，G0 不得开始；不要求新增启动脚本；
- T92：Host 维度归属矩阵完整性——每张 Host 相关表都有归属结论，缺一列即失败；
- T93：`sources` 字段清单完整性——§2.6 列出的字段全部有裁定，缺一即失败；
- T94：并发模型证明——M1/M2/M3 各自的最大并发、取消、generation、attempt 断言；
- T95：每 Node 每 Round 唯一注册——第二个 Endpoint 注册被拒绝且不覆盖 `baseURL/gen`；
- T96：`checks.endpoint_id` 归属——两个 Endpoint 的探测历史可区分，旧行归属初始 Endpoint，`source_id` 保留策略符合 G1 裁定；
- T97：Endpoint 上限——设 G1 冻结上限为 `N`：第 `N` 个创建成功，第 `N+1` 个被拒绝，错误码明确，无部分写入，并发创建不能突破上限；
- T98：Node 单票——同 Node 两个 Endpoint 同轮成功，consensus 分母不增加、只计一票；
- T99：提交权语义——针对执行 Digest 校验的 Runner 探测任务（任务类型、校验对象、提交时点由 G1 冻结），较早返回但未通过该任务规定的 Digest/协议/认证校验的 Endpoint 不得抢先占位；不要求所有探测类型执行 Blob 全量 Digest；
- T100：唯一性模型——按 G1 冻结的模型，验证旧 `sources.base_url` 约束与新 Endpoint 唯一性约束的迁移、原始字符串重复与规范化 Origin 重复、ID 保持和回滚；
- T101：迁移失败回滚——覆盖实际发生重建的所有表，失败后旧表可用、无半迁移状态；
- T102：API 上限错误与重复 Origin 冲突的契约测试，上限使用同一个 `N`；
- T103：UI 显示 Endpoint 上限（`N`）与逐 Endpoint 状态，不合并、不隐藏故障；
- T104：反向注入——移除 Node 级提交权校验后，T98/T99 必须失败。

## 13.9 合并与多地址专项测试（G1-N1…N6）

- T105：14 张关联表迁移矩阵完整性——每张表有 FK、动作、历史归属与回滚结论；
- T106：合并原子性——中途失败后旧 Source、Endpoint、历史、审计均无半迁移状态；
- T107：历史原始归属——`checks`/`source_events`/`trusted_mapping_audit` 保留原始身份，不被全局改写；
- T108：权限不扩大——Trust/Realm/Caps 冲突未确认时合并被拒绝，不取并集；
- T109：凭据边界——合并不修改凭据文件，Node 不持有统一凭据；
- T110：并发——active Round 时合并被拒绝或 Round 先失效；迟到写入被 generation/attempt 拒绝；
- T111：旧 ID 兼容——别名/tombstone 可解析，旧 API 返回 301 或 410；
- T112：Node 聚合状态真值表——可用/部分可用/异常/未知/禁用，禁用不计失败分母；
- T113：地址修改身份——新建 Endpoint 或同 ID bump generation 的规则可验证；
- T114：HTTPS 双 IP/SNI/逐 Endpoint 端口——证书按 IP SAN 验证，SNI 不放宽校验。

# 14. G3：独立复核

Reviewer 必须未参与相关生产代码实施。

必须独立检查：

1. G0 的 Source ID 取证是否完整；
2. Schema 归属是否有真实代码证据；
3. Node 与 Endpoint 身份是否分离；
4. Node 共识是否仍然单票；
5. Endpoint 是否错误增加候选权重；
6. Round ticket 是否完整；
7. Node/Endpoint generation 是否存在绕过路径；
8. 锁序是否正确；
9. Store 事务边界是否正确；
10. 迁移是否保留既有数据；
11. Realm 和凭据安全边界是否扩大；
12. TLS 与 DNS 防护是否保留；
13. Gateway 是否存在跨 Endpoint 数据污染；
14. Cache Key 与 Digest 是否保持原语义；
15. API/UI 是否存在双轨契约；
16. 测试是否覆盖关键反例；
17. 反向注入是否有效；
18. 是否存在未经授权的功能扩展；
19. G0 是否在干净审计 worktree 中完成，HEAD 与工作树状态是否可复现；
20. Registry Host 维度是否被正确建模，是否存在把 Host 状态塞进 Node 或 Endpoint 的路径；
21. `sources` 字段迁移裁定是否逐字段完整；
22. 并发模型是否证明未破坏 3.5.26 的 Round 协调与 Node 单票；
23. 审计 worktree 是否保持只读，证据是否在独立暂存目录；
24. 方案 A/B 比较是否被 §9.1 的映射形式预选；
25. `sources.origin` 与 Endpoint Origin 是否被明确区分；
26. `internal/endpoint`、`cmd/db-migrate` 等现有包是否纳入审计范围。

复核状态：

- `PASS`
- `PASS_WITH_NON_BLOCKING`
- `FAIL`
- `BLOCKED`

任何未解决 P0/P1 必须阻止后续验收。

`PASS_WITH_NON_BLOCKING` 必须列出剩余问题、影响和不阻塞理由，不能直接等同于完全 PASS。

---

# 15. G4：全量门禁

至少执行：

```
gofmt -w <仅限本任务修改的Go文件>

git diff --check

go build ./...
go vet ./...
go test ./...
go test -race ./...

go test -count=20 ./internal/runner
go test -count=20 ./internal/store
go test -count=20 ./internal/gateway
```

另外执行：

- 全量 Schema 测试；
- 迁移重复执行测试；
- 并发故障注入；
- Endpoint 选择测试；
- 认证安全测试；
- Race 测试；
- 容器构建；
- 版本门禁。

所有结果必须保存原始日志与退出码。

测试必须区分：

- TESTS_PASS；
- IMPLEMENTED；
- ACCEPTED。

测试通过不能证明功能已经实现；功能实现不能证明真实环境验收已经通过。

---

# 16. G5：真实环境验收

G5 分为隔离环境和真实 Registry 环境。

## 16.1 隔离环境

必须建立可控的 Registry 测试环境，至少模拟：

- 一个 Node；
- 两个 Endpoint；
- 一个 IPv4 入口；
- 一个 IPv6 入口；
- 一个 Endpoint 正常；
- 一个 Endpoint 故障；
- 两个 Endpoint 同时正常；
- Endpoint 认证 Realm 不同；
- Endpoint TLS 证书不同；
- Endpoint 内容不一致；
- Endpoint 中途失效。

验证：

- Node 只显示一条；
- Endpoint 状态独立；
- 故障切换正确；
- 不增加共识投票数；
- 不产生缓存污染；
- 不发生错误续传；
- 旧票据不能写入。

## 16.2 真实环境

必须使用明确授权的测试 Registry。

真实验收不能只用 mock、fake transport 或本地 HTTP 服务代替。

至少记录：

- Node 配置；
- Endpoint 配置；
- DNS 结果；
- 实际拨号 IP；
- TLS 证书信息；
- Registry challenge；
- Manifest 请求结果；
- Blob 请求结果；
- Digest 验证；
- Endpoint 故障切换；
- 缓存命中与未命中；
- 失败场景；
- 恢复场景。

缺少真实环境、外部 Registry 或网络权限时，标记 `BLOCKED` 或 `SIMULATED_PASS`，不得伪装为真实验收 PASS。

不得擅自操作生产 NAS、生产配置或生产数据。

---

# 17. G6：性能对照

基线使用 3.5.26。

必须比较：

1. 单 Node 单 Endpoint；
2. 单 Node 双 Endpoint；
3. 多 Node 单 Endpoint；
4. 多 Node 多 Endpoint；
5. Endpoint 正常；
6. Endpoint 故障切换；
7. 多 Endpoint 并发探测；
8. 多 Node Round；
9. 大量 Endpoint 管理操作；
10. Gateway 实际回源。

指标至少包括：

- 吞吐；
- TTFB；
- 请求延迟；
- Endpoint 选择耗时；
- Node 选择耗时；
- 探测耗时；
- 锁等待；
- Round 完成时间；
- 数据库事务耗时；
- 内存占用；
- goroutine 数；
- 缓存命中率；
- Endpoint 切换开销。

性能报告必须区分：

- 新增 Endpoint 管理开销；
- 正常请求路径开销；
- 故障切换开销；
- 并发探测开销。

不能只给一个总耗时。

单 Endpoint 用户的正常路径不应因为新增多 Endpoint 而出现明显、无理由的性能退化。

若性能下降，必须定位到具体调用路径，不得仅以“功能增加所以变慢”解释。

---

# 18. G7：文档与证据归档

必须交付：

```
docs/
  3.5.27-unattended-delivery.md
  3.5.27-design-freeze.md
  3.5.27-independent-review.md
  3.5.27-acceptance.md
  3.5.27-performance-report.md
  release-notes-3.5.27.md

docs/evidence/3.5.27/
  baseline.md
  source-id-usage-inventory.md
  schema-source-relation-inventory.md
  round-coordination-audit.md
  transaction-boundary-audit.md
  gateway-endpoint-flow.md
  design-decisions.md
  migration-inventory.md
  file-ownership-matrix.md
  execution-state.md
  test-matrix.md
  reverse-injection.md
  g4/
  g5/
  g6/
```

所有证据必须记录：

- 证据编号；
- 来源；
- 生成时间；
- 基线 SHA；
- 执行命令；
- 原始输出；
- 退出码；
- 结论；
- 复核人。

不得把摘要替代原始日志。

不得把历史任务书中早期状态文字当作当前状态。文档如需保留历史过程，必须标明后续裁定及其覆盖范围。

---

# 19. G8：最终门禁

只有以下项目全部满足，才能宣布 `RELEASE_READY=true`：

| 门禁          | 要求                                        |
| ----------- | ----------------------------------------- |
| G0          | 基线、Source ID、Schema、Runner、Gateway 全量取证通过 |
| G1          | Node/Endpoint 架构设计冻结                      |
| G2          | 实施完成且没有越界                                 |
| G3          | 独立复核 PASS                                 |
| G4          | 全量构建、测试、Race、Vet 通过                       |
| G5          | 真实环境验收通过                                  |
| G6          | 性能对照通过                                    |
| G7          | 文档与证据归档完整                                 |
| Schema      | 迁移前后数据语义一致                                |
| Identity    | Node ID 与 RegistryIdentity 边界正确           |
| Consensus   | 一个 Node 最多一票                              |
| Concurrency | Node/Endpoint/Round 票据和锁序正确               |
| Security    | TLS、Realm、Token、Redirect、拨号安全未退化          |
| Cache       | Cache Key、Digest、Manifest 身份语义未破坏         |
| Git         | 工作树干净，提交关系明确                              |

以下状态不得视为 RELEASE_READY：

- G5 只有模拟验收；
- G3 有未解决 P0/P1；
- 迁移没有真实数据验证；
- Round 票据只做了单元测试，缺少 Engine 层测试；
- Endpoint 故障切换只测试成功路径；
- 只验证 IPv4，没有 IPv6；
- 只验证两个 Endpoint 都正常，没有验证一个故障；
- 只证明 API 成功，没有验证缓存完整性；
- 只证明测试通过，没有证明迁移安全。

---

# 20. 停止条件与失败关闭

遇到以下任一情况，立即停止对应阶段：

1. 远端基线与任务书不一致且差异尚未审查；
2. `source_id` 的关键语义无法确认；
3. 发现 Source ID 被外部系统依赖且无法安全迁移；
4. Node 与 Endpoint 的状态归属无法证明；
5. 多 Endpoint 会改变现有共识分母；
6. Round 票据无法防止重复投票或迟到写入；
7. 锁序存在无法消除的死锁路径；
8. 事务边界无法保证原子性；
9. 迁移会丢失历史、凭据或可信映射；
10. Endpoint 认证策略会扩大凭据发送范围；
11. TLS、DNS rebinding 或 Redirect 安全边界被削弱；
12. 缓存身份或内容完整性无法保证；
13. 需要修改 3.5.26 明确冻结的安全语义；
14. 需要改写现有核心代理协议才能实现；
15. 发现新的 P0 安全问题；
16. 发现生产数据与预期迁移模型不一致；
17. 真实环境验收发生数据污染；
18. 独立复核发现未解决 P0/P1；
19. 实施范围必须超出 G1 冻结范围；
20. 缺少必要的用户授权。

21. G0 未使用干净审计 worktree，或 HEAD 与冻结 SHA 不一致，或工作树非空；
22. Registry Host 维度无法用代码证据裁定归属；
23. `sources` 字段无法逐项给出迁移裁定；
24. 并发模型无法证明不破坏 3.5.26 的 Round 协调；
25. 每 Node 每 Round 唯一注册无法保证；
26. `checks` 历史无法归属到 Endpoint；
27. Endpoint 数量上限、并发上限或配额规则无法确定；
28. 多 Endpoint 结果无法保证“每 Node 每 Round 只计一票”；
29. 审计 worktree 被写入证据、报告或代码；
30. 方案 A/B 比较被迁移章节的映射形式预选；
31. `sources.origin` 与 Endpoint Origin 未区分，存在错误映射风险；
32. `internal/endpoint`、`cmd/db-migrate` 未纳入 G0 审计范围；
33. 测试硬编码了尚未冻结的 Endpoint 上限 `N` 或唯一性模型。

34. D1（M1/M2）未用代码证据裁定；
35. D2（Endpoint 健康/熔断涉及表）未裁定；
36. D3（授权关系与 active Round）未裁定，或合并对 Trust/Realm/Caps 取并集；
37. 合并调用 `DeleteSource`，或删除导致历史丢失；
38. 合并期间未处理 active Round、in-flight 探测或迟到写入；
39. 零 Endpoint Node / 删除最后一个 Endpoint 的状态未定义。

停止后提交：

- 问题编号；
- 触发条件；
- 代码与数据证据；
- 影响范围；
- 是否存在数据风险；
- 最小修复方案；
- 是否需要重新设计；
- 当前工作区状态；
- 已完成与未完成项目。

不得自行改变冻结设计后继续执行。

---

# 21. 无人值守执行编排

本章是当前有效的执行规范。旧五 Agent 编排（Agent 0 主控、Agent 1 Source ID/Schema、Agent 2 Runner、Agent 3 Gateway/协议安全、Agent 4 API/Web、Agent 5 独立设计评审）已于 R2.2-07 废止，不再作为可执行方案；其审查范围只作为三线职责来源的背景说明，见 §21.5。

## 21.1 角色与职责

| 角色 | 职责 | 是否独立审查线 |
| --- | --- | --- |
| 主控 / 汇总者 | 基线门禁、任务派发、证据收集、冲突处理、阶段门禁、交叉复核 | 否 |
| Agent A | Schema 与存量迁移审计 | 是 |
| Agent B | Runner、Round 与并发安全审计 | 是 |
| Agent C | 身份、安全、API 与 Web 审计 | 是 |

主控不是第四条审查线。它负责组织和汇总，不替代三条线独立形成结论，不替 A 或 C 裁定业务语义。

## 21.2 执行前置门禁

三条线只能在以下条件全部满足后启动：

1. §24.5 的最小 R2.3 已完成八处正文落点同步，并通过全文语义验收；
2. 三个独立只读 worktree 均从冻结 SHA `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` 派生；
3. 每个 worktree 的 `git status --porcelain` 为空、HEAD 精确等于冻结 SHA、版本常量为 `3.5.26`；
4. 主控在派发前把 worktree 路径、HEAD、工作树状态、版本常量写入独立证据暂存目录，G0 汇总后提交到 `docs/evidence/3.5.27/baseline.md`。

门禁未通过时不得派发任何审查线。

**任务书版本绑定（R2.3-18-01，执行门禁）：** 三条审查线必须读取同一个任务书版本，并同时确认以下三个 SHA：

1. 任务书 commit SHA（任务书所在分支的提交哈希）；
2. 任务书 Blob SHA（`docs/3.5.27-unattended-delivery.md` 的内容哈希）；
3. 代码基线 SHA（冻结 SHA `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`，与本节门禁第 2、3 项一致）。

每条审查线的启动报告必须记录这三个 SHA，缺一即不得进入审查。任务书发生任何变化（commit SHA 或 Blob SHA 改变）时，所有未完成的审查任务必须重新确认版本：核对新 SHA、确认变更是否影响本任务，并在启动报告中更新记录；不得静默沿用旧版本继续审查。旧任务书版本下产出的报告不得自动作为新版本的验收依据；如需复用，必须在冻结的目标版本上重新核验代码锚点与结论后，显式标注复用依据。此约束与 §21.3 独立性要求并列生效。

## 21.3 独立性要求

- 三个 Agent 使用相同冻结 SHA；
- 三个独立只读 worktree；
- 三个独立执行进程、会话、终端和工具集；
- 不互读其他审查线的中间结论；
- 不修改任务书、代码、Schema 和生产数据；
- 不在审计 worktree 写证据，证据写入独立暂存目录；
- 每项结论提供代码锚点、实际调用链和反例，标记 `CODE_PROVEN` / `DOC_GAP` / `TO_VERIFY`；
- Agent B 的竞态场景与测试断言只写入报告，不创建 `_test.go`、不修改工作树；
- 三个 Agent 使用同一个基础模型：这能减少共享上下文造成的偏差，但不能宣称是不同模型的独立技术意见；
- 主控负责检查三份结论是否出现相同的模型盲区，尤其检查 A/B 结构是否被某条线提前假定。

## 21.4 冲突处理

审查线之间结论冲突时：

- 不允许主控直接挑选更容易实现的结论；
- 必须回到代码和测试证据；
- 无法解决时标记 `BLOCKED_DESIGN_CONFLICT`；
- 汇总者不得替 A 或 C 擅自裁定业务语义。

## 21.5 旧五 Agent 审查范围（背景说明，不可执行）

以下内容仅说明三线职责的来源，不构成可执行编排；不得据此创建 Agent 0–5、不得按此派发或计算 worktree 数量：

- 原 Agent 1 的 Source ID 引用与 Schema 归属 → 并入 Agent A 的物理结构审计；
- 原 Agent 2 的 sourceSlot / generation / Round ticket / 锁序 → 并入 Agent B；
- 原 Agent 3 的回源、RegistryIdentity、Realm、Token、TLS、DNS、完整性 → 并入 Agent C 的语义审计；
- 原 Agent 4 的 API / Web UI → 并入 Agent C；
- 原 Agent 5 的独立设计复核 → 由主控在三线报告提交后执行的独立复核流程承接（§24.6.6），不是把 Agent 5 的职责简单改名为主控汇总。

---

## 21.6 主控中断恢复协议（R2.3-18-02）

主控若中断或重启，恢复时按本协议执行，不得直接重派或覆盖既有任务：

1. **任务登记**：每项任务具有唯一任务 ID，并登记 Agent、worktree 路径、任务书 commit SHA、任务书 Blob SHA、代码基线 SHA。登记信息写入独立证据暂存目录，不写入审计 worktree；
2. **状态机**：任务状态至少包括 `PENDING`、`RUNNING`、`BLOCKED`、`DONE`。`BLOCKED` 仅表示状态不确定或前置未满足，不等于任务失败，不得据此直接重派；
3. **先核验再决策**：主控恢复时先核对已有报告、证据和 worktree 状态（HEAD、工作树是否干净、版本常量），再决定任务去向；不得直接重派，不得覆盖已有证据；
4. **不确定进 BLOCKED**：凡证据不完整、worktree 状态与登记不符、SHA 无法对齐、任务处于 `RUNNING` 但无完成证据等状态不确定的情况，一律置为 `BLOCKED`，并记录原因，不得猜测性继续或重跑；
5. **不重复已完成**：状态为 `DONE` 且证据完整的任务不得无理由重复执行；如需复核，须记录复核理由并保留原证据；
6. **恢复后重验**：恢复后必须重新核验任务书 commit SHA、Blob SHA、代码基线 SHA 与工作树完整性，确认与登记一致后方可继续；版本绑定按 §21.2 执行，旧版本证据不得自动适配新版本。

本协议是执行编排门禁，不改变三线、G0、G1、G2 的授权状态；恢复过程中的任何状态变更都要有可审计记录。

# 22. 当前分阶段授权声明

本任务书当前状态：

> **当前任务书修订版本：** R2.3-18（编排门禁补齐，仅文档；项目级最小版本 R2.3 保持不变，见文件头与 §24.8）。

| 阶段 | 当前状态 | 授权 |
| --- | --- | --- |
| R1 任务书修订 | DONE | 已完成（仅文档），已被 R2 取代 |
| R2 任务书修订 | DONE | 已完成（仅文档） |
| R2.1 补充修订 | DONE | 已完成（仅文档） |
| R2.2 G1 专题并入修订 | DONE | 已完成（仅文档） |
| R2.2-07 流程一致性修订 | DONE | 已完成（仅文档） |
| 最小 R2.3（八处正文落点） | DONE | 八处同步 + 全文语义验收通过，见 §24.8 |
| G0 基线确认 | NOT_STARTED | §24.5 前置已满足；本轮不启动，需按 §21.2 门禁派发 |
| G0 全仓取证 | NOT_STARTED | 前置已满足；三线启动不等于 G0 取证完成 |
| 三条独立审查线启动 | NOT_STARTED | 最小 R2.3 已通过；本轮不派发，见 §21.2 |
| G1 架构方案比较 | BLOCKED_BY_G0 | 须等 G0 取证与交叉复核完成 |
| G1 设计冻结 | BLOCKED_BY_G0 | 须等 G0 取证与交叉复核完成 |
| G1 专题 D1–D3（含现有 Source ID 归属） | TO_DECIDE | `sources.id` 目标归属由 A/B 裁定；未冻结前不得进入 G2 |
| G1 专题 N1–N6 | TO_VERIFY | 已并入任务书，待取证/裁定 |
| G2 创建实施分支 | NOT_AUTHORIZED | 不允许 |
| G2 修改生产代码 | NOT_AUTHORIZED | 不允许 |
| G2 修改 Schema | NOT_AUTHORIZED | 不允许 |
| G3 独立实施复核 | NOT_RUN | 待 G2 |
| G4 全量门禁 | NOT_RUN | 待 G2 |
| G5 真实环境验收 | NOT_RUN | 需环境与单独授权 |
| G6 性能对照 | NOT_RUN | 待 G2 |
| G7 交付归档 | NOT_RUN | 待后续阶段 |
| G8 发布就绪 | NOT_RUN | 待全部门禁 |
| 推送文档分支 | AUTHORIZED_THIS_ROUND | 仅本任务书所在 docs 分支 |
| 推送 main | NOT_AUTHORIZED | 不允许 |
| 合并 main | NOT_AUTHORIZED | 不允许 |
| Tag / Release | NOT_AUTHORIZED | 不允许 |
| 生产部署 | NOT_AUTHORIZED | 不允许 |

**G0 / 三线启动条件：** 最小 R2.3 完成八处正文落点同步并通过全文语义验收（§24.5）；在此之前 G0 与三线审查均不得启动。三线启动只是 G0 的准备与执行组织方式，不代表 G0 已经 PASS；G0 取证须产出 M-01 / M-02 / M-03 等的代码证据后方为完成。

授权状态、执行状态与前置门禁分列：授权状态表示允许与否，执行状态表示实际进展，前置门禁表示必须满足的条件。不得把“已授权”解释为“Agent 可自行判断能否启动”。

**G1 PASS 不自动授权 G2。**

**完成代码不等于完成验收。**

**完成验收不等于获得生产部署授权。**

---

# 23. 任务完成定义

本任务的第一阶段交付目标是：

1. 一份完整的 Source ID 语义清单；
2. 一份完整的 Schema 关系归属清单；
3. 一份 3.5.26 Runner 并发模型审计；
4. 一份 Gateway/Endpoint 回源与安全边界审计；
5. 至少两种架构方案的逐项比较；
6. 一份 Node/Endpoint 数据模型设计；
7. 一份 Node/Endpoint generation 与 Round ticket 设计；
8. 一份迁移方案；
9. 一份 API/Web UI 契约；
10. 一份完整测试矩阵；
11. 一份独立设计复核报告（必要交付物，定义见 §24.6.6）；
12. 一份 G1 设计冻结提案；
13. 明确列出所有未解决问题和停止项。

只有上述内容均有代码证据、审计结论和独立设计复核报告（§24.6.6），才能宣布 G1 PASS。报告缺失、复核范围不完整或关键冲突未解决时，不得宣布 G1 PASS。

如果 G0 证明首选架构不成立，应当停止并提交方案比较结果，而不是为了完成任务书而强行采用首选架构。

**最终目标不是让一个 Source 页面多显示几个 IP，而是让一个逻辑 Registry 节点拥有多个独立网络入口，同时保留系统原有的身份、共识、认证、缓存、完整性和并发语义。**

## **这份任务书最重要的设计裁定**

我刻意把三个容易被低估的问题放到了核心位置：

1\. **共识单位必须是 Node，而不是 Endpoint。** 否则一个节点配置四个地址，就可能获得四份投票权，直接改变现有多源共识的统计意义。这不是 UI 问题，而是系统正确性问题。

2\. **3.5.26 的并发模型不能原样复制到每个 Endpoint。** 现有 `sourceSlot` 是 Source 级线性化点，Round ticket 绑定 Source 成员、BaseURL 和 generation。多 Endpoint 后，Node 生命周期与 Endpoint 网络任务需要不同的失效边界；否则很容易出现旧 Endpoint 结果覆盖新状态、同 Node 重复投票、删除后迟到写入等问题。

3\. **认证和缓存不能跟着 Node 关系自动共享。** 同一 Node 下的两个地址，可能有不同证书、Realm、Token 目标和内容表现。Node 相同只证明用户显式建立了逻辑归属，不证明所有安全属性都相同。

## **任务书执行顺序**

当前有效执行顺序以 §24.7.2 为准。本章内嵌顺序与其一致，且只覆盖流程安排，不改变 §23 前述的任务完成定义与交付物清单。

1. **先完成最小 R2.3 文档修订**（前置条件）

    按 §24.5 同步八处正文落点，并通过全文语义验收。完成前不得启动三线或 G0。

2. **启动三条独立审查线**

    从冻结 SHA 派生三个独立只读 worktree，按 §21、§24.6 分工独立取证。三线启动是 G0 的准备与执行组织方式，不代表 G0 已 PASS。

3. **执行 G0 全仓取证**

    穷尽所有 `source_id` 引用、Schema、Runner、Gateway、认证和缓存关系；产出 M-01 / M-02 / M-03 等的代码证据与反例。文档修订不得当作取证完成。

4. **交叉复核**

    检查 A/B 中立性、三线分工边界、遗漏调用路径与共同模型盲区，形成冲突项。

5. **回写完整 R2.3**

    把取证结论回写任务书，形成可审计的 G1 输入；G1 只能在 G0 取证与交叉复核完成后裁定。

6. **设计冻结后单独授权 G2**

    只有这时才创建实施分支、修改 Schema 和生产代码。G2 当前未授权。

7. **独立复核与全量验收**

    特别检查 Node 单票、Round 票据、迁移完整性、Endpoint 认证边界和跨 Endpoint 内容完整性。

**当前不应直接开始写 **`source_endpoints`** 表。** 最小 R2.3 已完成，但三条独立审查线尚未启动、G0 尚未取证；否则表结构可能很快写出来，但后面才发现 `source_id` 同时承担了投票身份、任务槽位、可信映射和历史归属，返工会扩散到整个 Runner、Store 和 Gateway。

# 24. 修订记录

## 24.1 R1 修订记录

| 编号 | 修订 | 性质 | 落点 | 状态 |
| --- | --- | --- | --- | --- |
| R1-01 | G0 强制干净审计 worktree | G0 阻断项 | §1.2、§1.3、§21 Agent 0、§13.8 T91 | DONE |
| R1-02 | 引入 Registry Host 维度 | 架构阻断项 | §0.2、§0.3、§2.2 D、§2.3、§5.3、§5.4 | DONE |
| R1-03 | 补齐 sources Endpoint 字段 | 数据模型阻断项 | §2.4、§2.6、§5.6、§9.5 | DONE |
| R1-04 | 明确 SourceSlot 单飞限制 | 并发设计阻断项 | §2.2 B、§6.1、§6.2 | DONE |
| R1-05 | Round 每 Node 每轮唯一注册 | 并发设计补充 | §2.2 C、§6.5 | DONE |
| R1-06 | checks 纳入 Endpoint 历史 | 数据模型补充 | §2.3、§9.4、§13.8 T96 | DONE |
| R1-07 | Endpoint 数量上限 | 设计约束补充 | §8.1、§8.2、§13.8 T97/T102 | DONE |
| R1-08 | 同 Node 多 Endpoint 单一计票 | 共识语义补充 | §6.6、§13.8 T98/T99 | DONE |

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未推送 main；未打 tag/release；未部署。

## 24.2 R2 修订记录

| 编号 | 对应发现 | 修订 | 落点 | 状态 |
| --- | --- | --- | --- | --- |
| R2-01 | P1-01 | 审计 worktree 只读，证据改存独立暂存目录 | §1.2、§1.5、§21 | DONE |
| R2-02 | P1-02 | 迁移目标改为身份可追溯，不预设 A/B 映射 | §4、§9.1、§9.3 | DONE |
| R2-03 | P1-03 | 区分 `sources.origin` 与 Endpoint Origin | §2.6、§3.1、§5.6 | DONE |
| R2-04 | P1-04 | 补齐 `internal/endpoint` 等审计范围 | §2.1 | DONE |
| R2-05 | P1-05 | T91 改为人工门禁验收，不要求启动脚本 | §13.8 | DONE |
| R2-06 | P1-06 | 冻结 `checks.endpoint_id` 硬性要求 | §2.3、§9.4、§13.8 | DONE |
| R2-07 | P1-07 | Endpoint 上限改为参数化 `N` | §8.1、§13.8 | DONE |
| R2-08 | P1-08 | 唯一性模型不预冻结，T100/T101 改为模型驱动 | §13.8 | DONE |
| R2-09 | P1-09 | 拆分 Node 级提交与 Endpoint 诊断提交 | §6.6 | DONE |
| R2-10 | P2-01 | 补 `roundRegister` 失败语义 | §6.5 | DONE |
| R2-11 | P2-02 | 补三层并发配额语义 | §6.2、§8.1 | DONE |
| R2-12 | P2-03 | 补 `HEAD`/`origin/main`/`ls-remote` 三引用核对 | §1.1、§1.3 | DONE |
| R2-13 | P2-04 | 统一 Host 维度归属分类 | §2.3 | DONE |
| R2-14 | P2-05 | 补 `cmd/db-migrate` 与运行时禁迁移边界 | §2.1、§2.4、§9.3 | DONE |
| R2-15 | P2-06 | 阶段 A 改为可观察语义等价 | §12.2 | DONE |

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未推送 main；未打 tag/release；未部署。

## 24.3 R2.1 补充修订记录

| 编号 | 对应发现 | 修订 | 落点 | 状态 |
| --- | --- | --- | --- | --- |
| R2.1-01 | §0.3 首选方向存在隐性加分 | 明确首选方向只是假设，A/B 同权评分 | §0.3、§4.4 | DONE |
| R2.1-02 | §6.5 与 §7.3 的注册/切换时序未证明 | 要求 G1 给出具体时序，兼容单次注册与故障切换 | §6.5、§7.3、§7.4、§4.4 | DONE |
| R2.1-03 | T99 的 Digest 校验范围过宽 | 按探测类型定义校验对象、深度与提交时点 | §6.6、§13.8 T99 | DONE |

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未推送 main；未打 tag/release；未部署。

## 24.4 R2.2 修订记录

| 编号 | 修订 | 落点 | 状态 |
| --- | --- | --- | --- |
| R2.2-01 | G1 专题并入任务书，单一来源 | §0.5、§4.5、§5.2.1、§5.6、§6.8、§8.5、§9.7 | DONE |
| R2.2-02 | 14 张 source_id 关联表迁移矩阵 | §9.7 | DONE |
| R2.2-03 | Node 字段冲突矩阵补全 | §5.6 | DONE |
| R2.2-04 | 合并事务、并发与 Web/API 规范 | §6.8、§8.5 | DONE |
| R2.2-05 | 合并与多地址专项测试 T105–T114 | §13.9 | DONE |
| R2.2-06 | 并入最小 R2.3 落点、三线审查分工与首批阻断项（规范章节，非执行结论） | §24.5、§24.6、§24.7 | DONE |
| R2.2-07 | 流程一致性修订：§21 重写为三线执行规范、§22 状态与条件授权、§23 执行顺序对齐、§24.5 八落点与语义验收、§24.6 两阶段边界、§24.7 同步 | §21、§22、§23、§24.5、§24.6、§24.7 | DONE |
| R2.3-01 | 最小 R2.3：八处正文落点同步 + 全文语义验收 | §0.2、§0.3、§4.5 D1、§5.6、§9.1、§22、§23、§24.5 | DONE |
| R2.3-10 | 修正四处状态残留，冻结独立设计复核定义（流程独立） | 文件头、§21.5、§23、§24.6.6、§24.7.1 | DONE |

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未推送 main；未打 tag/release；未部署。

## 24.5 最小 R2.3：解除 A/B 预绑定（已执行）

在 G0 启动前，必须先修正 `sources.id` 的语义预绑定。此步只处理身份表述，不提前写入任何尚未取证的 Schema 结论，不修改代码、不改 Schema、不补 M-01/M-02/M-03 的技术结论。

统一措辞（全文一致使用）：

> `sources.id` 是现有数据模型中的 Source ID。它在 3.5.27 目标模型中的归属，由 G1 对方案 A/B 的比较结果决定。在 G1 完成前，不将其预定义为 Logical Node ID 或 Endpoint ID。

必须同步的八处文本落点：

| 序号 | 位置 | 修订要求 |
| --- | --- | --- |
| 1 | §0.2 表格 | 移除 `sources.id` 已属于 Node 的暗示 |
| 2 | §0.3 ASCII 图 | 不再预设旧 Source 行的 Node/Endpoint 归属 |
| 3 | §0.3 保留 ID 条款 | 改成由 A/B 决定归属 |
| 4 | §4.5 D1 | 补 A/B × M1/M2 四象限映射，见下 |
| 5 | §5.6 `id` 行 | 明确当前身份与目标身份尚未绑定 |
| 6 | §9.1 | 同步迁移与 ID 兼容语义 |
| 7 | §22 状态行 | 保留「待 G1 决策」状态 |
| 8 | §23 内嵌执行顺序第 2 步 | 移除「比较保留 `sources.id` 为 Node 与新增父表两种方案」的 A 方案预绑定 |

D1 已有的 M1/M2 维度（旧 Source ID 在 M1 下原行保留并标记退役、在 M2 下消失并需别名表）保持不变；缺的是架构维度。必须补入 A/B × M1/M2 四象限：

| 架构方案 | 合并策略 | 必须回答（候选映射，非既定答案） |
| --- | --- | --- |
| A | M1 | Node 保留哪个旧 ID？其他旧 ID 如何退役？ |
| A | M2 | Node ID 如何确定？旧 ID 如何映射？ |
| B | M1 | 两个旧 ID 是否分别成为 Endpoint ID？Node ID 从何而来？ |
| B | M2 | 两个旧 ID 如何迁移为 Endpoint？Node ID 与别名如何建立？ |

约束：B 下「两个旧 ID 分别成为 Endpoint ID」只是待比较的候选映射，不得提前写成既定答案；仍须审查外部 ID 依赖、历史关系和表结构可行性。

验收分两层：

1. **关键词检索**：全文搜索 `sources.id`、`Source ID`、`Node ID`、`Endpoint ID`、`保留 ID`；
2. **全文语义审查**：八处落点及其上下文逐段检查，确认不存在同义表达继续预设方案 A，至少包括「既有 Source 身份不变」「保留原节点 ID」「旧 Source 迁移为一个 Node」「稳定键」「旧 ID 直接作为节点身份」「不重新分配既有身份」。八处改完不等于证明没有其他预绑定，语义审查为兜底。

该步完成前，不得启动 §24.6 的三线审查——三条线各自先读任务书，若任务书仍带预绑定，会共享同一偏差。

## 24.6 三线审查：独立性与分工边界

### 24.6.1 独立性定义

每条线具备：独立执行进程、独立会话、独立终端、独立工具集，以及从冻结 SHA `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` 派生的独立只读 worktree。

必须明确：三个审查线使用同一个基础模型。这能减少共享工作上下文和执行过程造成的偏差，但不能宣称是不同模型的独立技术意见。最终汇总者必须主动检查三份结论是否出现相同的模型盲区，尤其检查 A/B 结构是否被某条线提前假定。

共同纪律：

- 各自先读取任务书，再独立审查代码，不互相读取对方的中间结论；
- 不修改代码、Schema 和任务书；
- 不在审计 worktree 写证据，证据写入独立暂存目录；
- 每项结论提供代码锚点、实际调用链和反例；
- 明确标记 `CODE_PROVEN`、`DOC_GAP`、`TO_VERIFY`，不得把推断写成事实。

### 24.6.2 Agent A：Schema 与存量迁移审计（P0 主线）

唯一任务：证明 A/B 两种架构分别如何承载现有数据。只负责物理结构——DDL、PK、FK、回填、行数、唯一约束。

审查范围：`canonical.sql` 全部 DDL 与 14 张关联表（9 张 CASCADE / 5 张无 FK）；`sources.base_url UNIQUE`；健康与熔断表主键；Node 字段冲突矩阵；M1/M2 旧 ID、历史与退役策略；SQLite 表重建、迁移回滚与离线工具。

交付：关联表迁移矩阵、A/B Schema 映射、迁移风险与阻断项；每项对应 DDL、SQL 与调用路径。

### 24.6.3 Agent B：Runner、Round 与并发安全审计（P0 主线）

唯一任务：证明多 Endpoint 不会破坏 Node 单票和 3.5.26 并发屏障。

审查范围：slot / ticket / generation；`roundRegister`、seal、end、barrier；`coordinateSource` 锁序；多 Source slot 稳定排序；一次性提交；迟到写入；Round 成员中途变化。

交付：锁序图、状态机、M1/M2/M3 并发模型比较、可复现竞态场景与测试断言。竞态场景与断言只写入报告，不创建 `_test.go`，不修改工作树。

### 24.6.4 Agent C：身份、安全、API 与 Web 审计（P0/P1 主线）

唯一任务：证明 Node、Host、Endpoint 的身份和安全边界不会被管理操作破坏。只负责语义——权限扩大、授权主体、冲突策略；不重复承担 Schema 审计。

审查范围：RegistryIdentity / Endpoint Origin / Source Provenance；Realm / Host caps / Trusted Mapping；Host 级凭据与文件/数据库一致性；HTTP 授权 / HTTPS IP / SNI / DNS；Endpoint 重复 Origin 与地址变更；API 旧 ID 兼容与退役；Node/Endpoint Web 表单与合并向导。

交付：身份关系矩阵、权限迁移矩阵、Endpoint 输入与安全矩阵、API/Web 行为与兼容性缺陷清单。

### 24.6.5 两阶段审查边界

§24.6.1 的「不互读中间结论」与 C 引用 A 的需求按阶段划分，不构成矛盾：

**第一阶段：独立审查**

- A 独立分析 DDL、主键、外键、回填和迁移，输出已验证的物理结构证据；
- C 独立读取相关 DDL 与业务代码，形成权限、授权主体和冲突语义结论；
- C 不读取 A 的中间报告，也不以 A 的结论代替自己的代码验证。

**第二阶段：交叉复核**

- A 提供已验证的物理结构证据；
- C 可以引用 A 的证据，核对语义结论是否受到物理结构约束；
- 若物理结构事实与语义判断不一致，提交冲突项，标记 `BLOCKED_DESIGN_CONFLICT`；
- 汇总者不得替 A 或 C 擅自裁定业务语义。

### 24.6.6 独立设计复核（G1 PASS 必要交付物）

保留为 §23 第 11 项交付物，是 G1 PASS 的必要条件。

**产出者：** 主控 / 汇总者。

**执行阶段：** 三条审查线报告提交后，在 §24.6 的交叉复核阶段执行。

**复核方法：** 主控回到冻结 SHA `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` 的代码、Schema、调用链和相关测试，独立核验三线报告中的关键结论；不得只根据三份报告做文字汇总。主控不能仅汇总 A/B/C 结论后就称为独立复核。

**复核范围：**

1. A/B 是否存在架构预绑定或证据不足的裁定；
2. 三线职责边界是否被突破；
3. 是否遗漏关键调用路径、数据关系和竞态场景；
4. 三份报告是否存在相互矛盾或共同模型盲区；
5. 所有冲突项是否有证据支持的处理结论，未解决项是否明确阻断 G1。

**独立性限制：** 三线与主控使用同一基础模型时，只能称为流程独立复核，不得声称模型独立、不同模型交叉验证或独立人员保证。独立性来自复核流程与三线结论形成过程相隔离，而非模型或人员差异。

**交付位置：** `docs/evidence/3.5.27/independent-design-review.md`。

**G1 门禁：** 报告缺失、复核范围不完整、关键冲突未解决，均不得宣布 G1 PASS。

## 24.7 首批阻断项与执行顺序

### 24.7.1 首批阻断项（供三线取证，非既有结论）

| 编号 | 问题 | 归属线 | 标记 |
| --- | --- | --- | --- |
| X01 | §0.2 将 `sources.id` 写成 Node 稳定键，与 A/B 中立冲突 | §24.5 最小修订 | FIXED_IN_R2.3 |
| X02 | D1 合并策略未分别映射到 A/B，可能提前偏向 A | §24.5 最小修订 | FIXED_IN_R2.3 |
| M-01 | 健康/熔断/历史表归属与主键（`source_health`、`source_health_scope`、`source_health_archive`、`breaker_state`） | Agent A | TO_VERIFY |
| M-02 | `sources.base_url UNIQUE` 与 Go 引用面，迁移/重复 Origin/查询路径 | Agent A | TO_VERIFY |
| M-03 | Realm / Host caps / Trusted Mapping 权限并集边界 | Agent C（语义）+ Agent A（结构） | TO_VERIFY |
| X03 | 历史 `source_id`、FK、`endpoint_id` 身份关系未闭合（M1/M2 分开审） | Agent A | TO_VERIFY |
| X05 | Node 级一次性提交状态缺失（同票据二次提交） | Agent B | TO_VERIFY |
| X06 | 合并锁须覆盖 COMMIT 后的 generation 失效 | Agent B | TO_VERIFY |
| X09 | 现有 `ChangeEndpoint` 删除 checks 与 Realm policy，不能复用为 `UpdateEndpoint` | Agent C | TO_VERIFY |

X01、X02 已在最小 R2.3 闭环（见 §24.8 的 R2.3-01、R2.3-04）；保留于此仅作追溯，不再是待修阻断项。其余 M/X 项仍为 `TO_VERIFY`，须经三线取证后裁定。

M1/M2 的历史身份语义必须分开审查：CASCADE 问题只对删除 Source 的 M2 直接成立；M1 保留旧 Source 行时原始 `source_id` 可继续保留，但仍需解决历史数据如何查询、如何与新 Endpoint 关联。不得笼统要求所有历史 checks 改挂到保留 Node。

M1 的退役记录必须避开归档清理语义：若复用 `status='archived'`，现有 `CleanupArchivedSourceTx` 会在保留期后删除它。必须定义独立的退役身份与清理策略，或证明现有归档清理不会触及。

后续项（数据和并发模型冻结后再处理）：X04、X07、X08、X10、X11、X12、M-04、M-05、M-06、M-07、M-08。

### 24.7.2 执行顺序（八步，不越序）

| 步骤 | 工作 | 验收门槛 | 性质 |
| --- | --- | --- | --- |
| 1 | §22、§23 流程冲突修订 | G0 不再被描述为无条件可启动 | 文档流程修订 |
| 2 | §21 重写为三线执行规范 | 旧 Agent 0–5 不再是有效执行方案 | 文档流程修订 |
| 3 | §24.6 补两阶段规则 | 独立审查与交叉复核边界明确 | 文档流程修订 |
| 4 | §24.5 扩为八处并补语义验收 | A/B 预绑定有八处落点 + 全文语义兜底 | 文档流程修订 |
| 5 | 最小 R2.3 正文修订 | 八处全部同步，全文语义验收通过 | 正文修订，非取证 |
| 6 | 启动三条独立审查线 | 三个只读 worktree 从冻结 SHA 派生，通过 §21.2 门禁 | 取证准备 |
| 7 | G0 取证 | M-01 / M-02 / M-03 等取得代码证据与反例 | 取证 |
| 8 | 交叉复核与回写 | 形成完整 R2.3，作为 G1 输入 | 复核与回写 |

必须区分：三线启动是创建隔离审计环境、读取任务书、独立开始审查，是 G0 的准备与执行组织方式，不代表 G0 已经 PASS；G0 取证是形成正式基线和代码证据、完成规定的全仓取证。

### 24.7.3 已抽查的代码锚点（远端 main）

- `internal/store/store.go:1245-1253` `sourceDeleteSQL` 删除 checks / events / Realm / breaker / health 后删 Source
- `internal/store/host.go:201-258` `ChangeEndpoint` 删 Realm policy、重置部分 Host caps、删 checks
- `internal/runner/coord.go` `tryStartTicket`：inflight 时只登记 rerun
- `internal/runner/round_lifecycle.go:45-66` `roundRegister` 以 Source ID 写成员表
- `internal/runner/manage.go:44-87` `coordinateSource` 一次只协调一个 Source slot
- `internal/secret/creds.go:66-72` 凭据文档按 Host 保存

以上为抽查事实，不代表 G0 取证完成。

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未推送 main；未打 tag/release；未部署。G2 仍未授权。


## 24.8 R2.3 最小修订记录

| 编号 | 修订 | 落点 | 状态 |
| --- | --- | --- | --- |
| R2.3-01 | §0.2 表头改为「身份键（归属待 G1 裁定）」，Logical Node 行改为「现有 Source ID，归属由 A/B 决定」 | §0.2 | DONE |
| R2.3-02 | §0.3 ASCII 图移除「稳定 Node ID」 | §0.3 | DONE |
| R2.3-03 | §0.3 三条首选原则改为 A/B 决定归属 | §0.3 | DONE |
| R2.3-04 | §4.5 D1 补 A/B × M1/M2 四象限，注明候选映射非既定答案 | §4.5 D1 | DONE |
| R2.3-05 | §5.6 `id` 行改为当前身份与目标身份尚未绑定 | §5.6 | DONE |
| R2.3-06 | §9.1 补「sources.id 目标归属由 A/B 裁定，本节不预设」 | §9.1 | DONE |
| R2.3-07 | §22 状态行改为含现有 Source ID 归属的 TO_DECIDE；最小 R2.3 标 DONE | §22 | DONE |
| R2.3-08 | §23 内嵌执行顺序第 2 步在 R2.2-07 已改为三线启动，本轮确认无 A 预绑定残留 | §23 | DONE |
| R2.3-09 | 语义兜底：清除 `source_id 即 Node ID`、T01/T02/T19 的方案 A 预绑定表述 | §5.x、§13.1、§13.2 | DONE |
| R2.3-10 | 文件头授权与状态同步为 R2.3；§23 末尾状态残留修正 | 文件头第 15/17 行、§23 末尾 | DONE |
| R2.3-11 | X01/X02 状态改为 FIXED_IN_R2.3，注明已闭环仅作追溯 | §24.7.1 | DONE |
| R2.3-12 | 冻结独立设计复核定义：主控产出、流程独立、复核范围、交付路径、G1 门禁 | §23 第 11 项、§23 G1 PASS、§21.5、§24.6.6 | DONE |
| R2.3-13 | 新增 §9.3.1 数据库迁移冻结文本：目标属性四条、双轨三定义、冲突中止措辞、G0 独立命题、阶段化约束、既有事实标注 | §9.3.1 | SUPERSEDED_BY_R2.3-14（其中"不冻结单事务""staging 半构建可接受"已被推翻） |
| R2.3-14 | §9.3.1 重写为单轨/单库/单事务/原地重建冻结文本：执行模型、放弃旧库只读、FK 关闭与提交前校验、无中间态三层定义、表重建算法、故障注入与进程级恢复、WAL 一致性备份、双轨三定义、G0 独立命题；§9.5/§5.6 删兼容期；§9.6 全部同事务；§13.2 增 T115–T120；归档 SQLite 实测证据 | §9.3.1、§9.5、§5.6、§9.6、§13.2、docs/evidence/3.5.27/ | DONE |
| R2.3-15 | 修正 CASE 6 断言（两个独立库对照，读回 `legacy_alter_table` 实际值后 RENAME，检查 FK/视图/触发器，证明 ON 保留引用）；§9.3 第 13 项消除「原子替换」歧义；T118 补 `COMMIT` 失败与事务状态不确定时的恢复规则 | docs/evidence/3.5.27/sqlite-migration-probe.py/.log、§9.3 第13项、§13.2 T118 | DONE（其中 CASE 6 触发器断言由 R2.3-16 再修正） |
| R2.3-16 | CASE 6 触发器定义改为确实引用被重命名 parent（`INSERT INTO log SELECT id FROM parent WHERE id = NEW.pid`），默认/legacy 两库对照检查 sqlite_master.sql：默认改写为 `"parent_new"`、legacy=ON 保持 `parent`；证据说明注明 CASE 6 仅测单纯 RENAME、完整重建算法仍由 G0/G1 取证 | docs/evidence/3.5.27/sqlite-migration-probe.py/.log、migration-transaction-boundary-evidence.md | DONE |
| R2.3-17 | 整合架构审查意见：规范分散落入 §0.5/§2/§2.5/§3.3/§4.5 D2/§6.4/§6.6/§10.1/§11，§24.9 统一登记闭环；补阶段边界、M1 候选定位、X-ML-Source 兼容性、四项独立判定、双层健康、双层代次提交守卫、共识口径、缓存身份隔离；同步文件头版本行 | 文件头版本行、§0.5、§2、§2.5、§3.3、§4.5 D2、§6.4、§6.6、§10.1、§11、§24.9 | DONE（各项性质见所属章节，G1 待冻结项不构成既定事实） |
| R2.3-18 | 补两个编排门禁：§21.2 任务书版本绑定（commit SHA / Blob SHA / 代码基线 SHA 三值一致并写入启动报告，版本变化须重新确认，旧版报告不自动复用）；§21.6 主控中断恢复（唯一任务 ID、PENDING/RUNNING/BLOCKED/DONE、先核验再决策、不确定进 BLOCKED、不重复已完成、恢复后重验） | §21.2、§21.6 | DONE（仅编排门禁，不启动三线、不改 G0/G1/G2 授权） |

验收：

- 关键词检索：`sources.id`、`Source ID`、`Node ID`、`Endpoint ID`、`保留 ID` —— 八处落点正文已无「sources.id = Node 稳定键」表述；
- 全文语义审查：六个同义表达（「既有 Source 身份不变」「保留原节点 ID」「旧 Source 迁移为一个 Node」「稳定键」「旧 ID 直接作为节点身份」「不重新分配既有身份」）在正文预设性表述已清除；§4.1/§4.2 方案章节内各自描述本方案的映射，属正当方案描述，不是全局预绑定；
- 八处改完不等于证明没有其他预绑定；语义审查为兜底。

## 24.9 R2.3-17 审查闭环登记

本轮整合一份架构审查意见。规范正文已分散写入所属章节，本节只登记审查闭环，不重复规范正文；各处规则的性质（现状 / 已冻结不变量 / G1 待冻结）见所属章节标注。

| 修订项 | 原审查问题 | 处理结论 | 规范落点 | 性质 / 未冻结项 |
| --- | --- | --- | --- | --- |
| 阶段边界 | "文档阶段无代码 bug"表述混淆设计缺陷与代码缺陷 | 补阶段/状态边界；设计缺陷≠生产代码 bug，修订≠冻结≠授权 | §0.5 | 阶段约束；状态见 §22 |
| M1 定位 | "M1 最安全"及倾向/冻结不分 | 明确 M1 是改动面较小的候选倾向，非既定结论；与 D1 合并策略 M1 区分；未取证不冻结 | §2（并发模型）、§4.5 D1（合并策略） | 候选约束；G1 待冻结 |
| X-ML-Source | 直接定为协议要求过强 | 记录现有语义（镜像源名、回官方为空）；扩展为观测性设计项 | §2.5、§11 | 现状 + G1 待冻结兼容性 |
| 四项独立判定 | 信任/Realm/Token/网络可达混为一谈 | 拆为信任授权、网络可达、Realm 映射、凭据发送四个独立判定 | §3.3 | 安全约束 / G1 待冻结细化 |
| 双层健康 | 健康聚合仅列为待办 | 补 Endpoint 独立健康 + Node 聚合规则 + 禁止反向写回 | §4.5 D2、§11 | G1 必答 |
| 双层代次 | 只区分字段未落到提交权 | 补不可互替 + 提交守卫四条（含 `commitIfRoundValid` 线性化点） | §6.4、§6.5、§6.6 | G1 必答 |
| 共识口径 | 去重被当作分母问题全部解决 | 补一票/参与集合/缺席票/分母/同一冻结快照/集合是否可变 | §6.6、§2 A | G1 必答 |
| 缓存身份 | 验证器适用范围未显式冻结 | 补身份隔离与验证器适用范围，与既有缓存口径一致 | §10.1、§2.5 | G1 必答 |

未冻结事项：上述标注为「G1 待冻结 / 必答」的条目均须经三线独立审查与 G0 全仓取证后，由 G1 交叉复核冻结；本轮写入任务书不构成已验证事实。不改 §9.3.1 单轨单事务迁移原则；不改变三线、G0、G1、G2 状态与授权边界。

修订性质：仅文档。未修改任何生产代码、Schema、配置或生产数据；未创建实施分支；未启动三线、未启动 G0；未冻结 G1；未授权 G2。

