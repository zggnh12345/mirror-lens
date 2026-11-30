# G1 术语表（G1-0 产出，只定义术语，不裁定 OPEN 决策）

- 性质：冻结 G1 讨论中术语的**边界**；术语所指的目标模型细节若属 OPEN 决策，仅标注对应 DEC，不给出选定方案。
- 依据：术语边界取自冻结任务书 R2.3-18 与 G0 已核实的现状事实；不得在本表内裁定 A/B 模型、`sources.id` 归属等未决事项。

## 1. Logical Node（逻辑节点）

目标模型中的逻辑身份与共识身份单位。"逻辑身份/共识身份"这一语义为 G1 讨论的共用边界；Node 的唯一身份键、与 `sources.id` 的映射关系属 OPEN（DEC-001/DEC-002），本表不冻结。

## 2. Endpoint（端点）

目标模型中承载网络地址（如 IPv4/IPv6）的单位。健康状态是否作为 Endpoint 的独立属性、如何存储以及与 Node 聚合状态的关系均属 OPEN（DEC-010），本表不预设。G0 现状事实：`internal/endpoint.Endpoint` 为值对象、无 DB ID（A-F08）；多 Endpoint 的持久化建模属 OPEN（DEC-001/DEC-007），本表不冻结。

## 3. Registry Identity（Registry 身份）

镜像 Registry 对外呈现的可解析身份（host/digest 等语义）。G0 现状：registry 相关身份由 `source_host_caps`、trusted mappings 等逐 Host 数据承载；三线与主控采用同一基础模型时的独立性限制见任务书 §24.6.6。Registry Identity 与 Node/Endpoint 的最终归属关系属 OPEN（DEC-001/DEC-003），本表不冻结。

## 4. Origin（来源）

当前代码中 `Source.Origin string`，取值域注释为 `seed | discovered | manual`（`internal/store/store.go:34`）。G0 现状：无枚举校验（C-F01，`store.go:458-461/523`，`canonical.sql:37` 无 CHECK）。是否增加枚举约束、取值集合如何定义属 OPEN（DEC-006），本表只记录现状取值域，不冻结新规则。

## 5. Generation（代次）

用于判定任务/状态是否过期的单调递增标识。G0 现状为单层 source generation + policy generation（B-04，`internal/runner/coord.go:289-293 epochSnapshot`）。Node generation 与 Endpoint generation 是否分离、各自语义属 OPEN（DEC-004），本表不冻结。

## 6. Round（轮次）

一次探测/共识过程中冻结参与集合与投票的单位。G0 现状：`roundBegin` 构造 `candidates`（`internal/runner/round_lifecycle.go:18-38`），`roundRegister` 以 sourceID 为 key 写入 `members`（同文件 :45-66，覆盖写 B-02）。Round 的最终参与集合冻结规则属 OPEN（DEC-005），本表不冻结。

## 7. Vote（票）

Round 中每个参与单位给出的结果值。G0 现状：`consensus` 以 `len(items)` 为分母，空票只 `continue` 不缩小分母（`internal/runner/runner.go:610-634`，B-01）；"一 Node 一票"及分子/分母同集合规则属 OPEN（DEC-005），本表不冻结。

## 8. Node 健康状态

目标模型中与单个 Logical Node 关联的健康状态概念。本表不预设其是否由 Endpoint 状态聚合得出、是否独立持久化、具体聚合规则及与 Endpoint 状态之间的写回关系；上述事项均属 OPEN（DEC-010），由该决策裁定。G0 现状：现有健康数据为 `source_health` / `source_health_scope` / `source_health_archive` 及 `breaker_state`（B-05），不区分 Node/Endpoint 双层。本表不冻结。

## 9. Endpoint 健康状态

目标模型中与单个 Endpoint 关联的健康状态概念。本表不预设健康状态是否独立持久化、存储方式或其与 Node 聚合状态的关系——状态归属、存储方式和聚合关系均属 OPEN（DEC-010），由该决策裁定。G0 现状：健康状态挂在 source 维度，无独立 Endpoint 层（B-05）。本表不冻结。

## 边界声明

本表未裁定任何 OPEN 决策。所有"属 OPEN（DEC-xxx）"条目须在 G1-2/G1-3 经方案比较、证据核对与联合评审后，由项目所有者明确批准方可冻结；本表不含任何选定方案。
