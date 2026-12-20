# G1 任务书 R0.6 独立审核报告 · Reviewer B

- 待审文件：`docs/3.5.36-unattended-delivery-R0.6.md`
- 实测 SHA-256：`722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993`；行数 1191
- 基准文件：`docs/3.5.36-unattended-delivery-R0.5.md`，SHA-256 `08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252`
- 文档声明代码基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`；当前 repo HEAD `a4a22f63643432850bd0bb63b28b917a70e2bd9e`
- 方式：只读核验；未修改 R0.6；未读取本轮 A 报告；工作树中 R0.6 为未跟踪文件

---

## VERDICT = PASS

- **P0：0 项；P1：0 项；P2：2 项**（均为非阻断文字/口径细化，不改门槛、范围、阈值或外部授权边界）。
- 上一轮 r06-b 的 2 项 P1 与 4 项 P2 全部关闭（逐条见 §二）。
- 本轮四项新修订（§4.2:222 候选行号、§13.1 非测试文件 grep 说明、§14 机制 PASS/FAIL 与 INCONCLUSIVE 映射、§14 D-7 采样说明）均已逐项核对，未发现新矛盾；实跑结果见 §四。

---

## 一、R0.5 → R0.6 差异范围

`diff -u` 共 **13 个 hunk**（`@@` 计数实跑）：

```
@@ -1,7 +1,7 @@       标题/状态
@@ -18,16 +18,17 @@    §0.1 沿革与版本自述、PLAN-FREEZE-R0.6.txt、R0.7 指针
@@ -208,7 +209,7 @@    §4.2 代码草图 :212
@@ -218,11 +219,11 @@  §4.2 约束 :222、:226
@@ -323,7 +324,7 @@    §5.3 另起 R0.7
@@ -533,9 +534,9 @@    §10.0 表 6 行与 D-1 冻结记录名
@@ -570,8 +571,8 @@    §10.3 审核对象与冻结文件名
@@ -829,7 +830,7 @@    §11.8 第 10 项
@@ -888,8 +889,8 @@    §13.1 提取命令与开关 grep 门禁
@@ -916,9 +917,9 @@    §14 机制 PASS 谓词与 D-7 测量方法
@@ -934,7 +935,7 @@    §14 机制结果 INCONCLUSIVE→FAIL
@@ -1060,11 +1061,12 @@ §17 证据清单
@@ -1184,4 +1186,6 @@   §18 结论
```

实质修订即任务列出的四处（§11.8 第 10 项、§13.1 开关门禁、§4.2 `blobLegacySwitchForbidden`、§14 D-7），另有其必要连带（版本/清单/R0.7 指针）及 §14 机制结果映射。除这些外，未发现门槛、范围、阈值、数值或 §20 外部授权边界正文被改动。

---

## 二、上一轮 r06-b 问题逐条关闭证据（2 P1 + 4 P2）

| ID | 原问题 | 结论 | 当前证据（file:line） |
|---|---|---|---|
| P1-1 | §4.2:222 只写 `stream.go:1205`，与文档声明基线 `89b077a` 及全文其余 `1145` 自相矛盾 | **已关闭** | R0.6:222 已明确“基线 `stream.go:1145`、当前候选树 `stream.go:1205`”；:226、:212、:537 同口径。实跑：基线 `git show 89b077a:internal/gateway/stream.go` 第 913 行为 `sealed := plan.ResourceKind == adapter.ResourceBlob`，第 1145 行为 `if sealed {`；当前候选树 `internal/gateway/stream.go:1205` 为 `if blobLegacySwitchForbidden {`，行号与标注一致 |
| P1-2 | §4.2:222 新增“不得由 `blobIntegrity` … 派生”与 :212 代码草图 `blobLegacySwitchForbidden := blobIntegrity` 直接矛盾 | **已关闭** | R0.6:212 已改为 `blobLegacySwitchForbidden := sealed`，注释改为“沿用 `sealed` 的原值（`stream.go:913` 定义）”；:222 改为“沿用 `sealed` 的原值…与 `blobIntegrity` 同值，但定义上是两个独立布尔（候选树 `stream.go:916`、`:917` 分别独立赋值）”。实跑候选树 :916 为 `blobIntegrity := sealed`、:917 为 `blobLegacySwitchForbidden := sealed`，与文本和草图方向一致；不再存在“由 `blobIntegrity` 派生”的矛盾 |
| P2-1 | §0.1:22 写“只修正四处…其它条款逐字沿用 R0.5”，与实际必要连带修改不符 | **已关闭** | R0.6:22 已改为“除…四处勘误外，仅允许版本号、修订记录、文件路径、证据清单与行号（基线/候选树）标注等必要连带修改，其余条款实质内容沿用 R0.5”，不再声称“逐字沿用”；:4 同步改为“只修正四处不可机械判定或自相矛盾的文本…不改变任何门槛、范围或证据要求” |
| P2-2 | §13.1:893 grep 只扫 `internal/gateway`，理论漏报面大且人工判读 | **已关闭** | R0.6:893 命令已改为全仓 `--include='*.go' .`，并补充“全仓范围，不只 `internal/gateway`”；明确该 grep 只覆盖非测试文件（`grep -v '_test[.]go'` 整行过滤）的单行字面量 `true`，跨行赋值与别名改写由具名测试 `TestZeroStallBlobHandoverDisabledByDefault` 兜底。实跑输出为空、管道 RC=1（见 §四）；`TestZeroStallBlobHandoverDisabledByDefault` 在 R0.6:744 列出且属于 135 个具名测试集合 |
| P2-3 | §11.8 第 10 项以“声明 `Content-Length`”为前提，chunked/无 CL 时不可判定 | **已关闭** | R0.6:833 已明确“Blob 响应必须带 `Content-Length`（若该场景实际为 chunked/无 CL，本项记 `INCONCLUSIVE` 并写明原因，不得记 PASS）”；并保留“若 net/http 实际把截断响应当正常 EOF、客户端可无错误读到短正文，则本项记 FAIL，不得改判 PASS”的兜底。与 §0.2:33、§14:920、:938 口径一致 |
| P2-4 | §14:922 D-7 HWM_before 采样点未排除 harness 预分配，且未说明 goroutine/FD 与 RSS 进程关系 | **已关闭（附注 P2-2）** | R0.6:922 已改为“峰值 RSS 必须来自独立子进程：该子进程先完成全部 harness 初始化与场景缓冲预分配，再读取 `/proc/<pid>/status` 的 `VmHWM`（HWM_before），场景开始、场景新增的 185 MiB 分配计入后再读一次（HWM_after…）”，并明确“不得在同一长生命周期进程内用前后差值代替（`VmHWM` 是进程生命周期高水位）”；空载基线注明“同一 harness 空载运行（同样先完成初始化与预分配）的 `VmHWM`”。预分配点已显式定义，作为测量基准口径自洽；仅余 P2-2 的措辞细化 |

---

## 三、本轮四项新修订核验

1. **§4.2:222 候选行号**：R0.6:222 同时标出基线 `stream.go:1145` 与候选树 `stream.go:1205`，并给出候选树 `stream.go:916`、`:917` 两个独立布尔赋值点；与实跑基线/候选树行号完全对应（§四）。同节 :212 注释、:226、:537 也统一为“基线 1145 / 候选树 1205”，全文 `grep -n '1205'` 仅出现于这些已标注位置，不再混用。
2. **§13.1 非测试文件 grep 说明**：R0.6:893 已说明命令覆盖范围（全仓、非测试文件、整行过滤）、只判单行字面量 `true` 的边界，以及跨行/别名由 `TestZeroStallBlobHandoverDisabledByDefault` 兜底；判定和留痕均写入 `g4/named-tests.log`。与 §18:1116“§13.1 命令 + 具名测试 + `final/candidate-manifest.txt`”三证并列一致。
3. **§14 机制 PASS/FAIL 与 INCONCLUSIVE 映射**：R0.6:920 增加“§11.8 第 10 项为 `INCONCLUSIVE` 时不视为通过”；:938 改为“机制结果：PASS/FAIL（§11.8 第 10 项 `INCONCLUSIVE` 或 D-7 未达标时记 FAIL）”。与 §11.8:833（第 10 项可记 `INCONCLUSIVE`）、§10.1:550（D-7 三项阈值）、§0.2:33（INCONCLUSIVE 如实保留、不得重写为 PASS）一致，映射闭合，无新矛盾。
4. **§14 D-7 采样说明**：R0.6:922 将 goroutine/FD 明确为“请求进程内”采样，RSS 改为独立子进程 `/proc/<pid>/status` 的 `VmHWM` 前后差值，并说明高水位限制、预分配基准与空载基线。与 §10.1:550、§14:932 的三项阈值口径一致；未发现新矛盾（细化建议见 P2-2）。

---

## 四、实跑输出

### 4.1 文档身份

```
$ sha256sum docs/3.5.36-unattended-delivery-R0.6.md
722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993  docs/3.5.36-unattended-delivery-R0.6.md
$ wc -l docs/3.5.36-unattended-delivery-R0.6.md
1191 docs/3.5.36-unattended-delivery-R0.6.md
$ sha256sum docs/3.5.36-unattended-delivery-R0.5.md
08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252  docs/3.5.36-unattended-delivery-R0.5.md
```

### 4.2 具名测试提取（135）与 R0.5/R0.6 集合比对

```
$ grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.6.md \
  | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\1/' | sort -u | wc -l
135
$ grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.5.md \
  | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\1/' | sort -u | wc -l
135
$ comm -3 /tmp/r05.names /tmp/r06.names
（无输出，rc=0）
$ diff /tmp/r05.names /tmp/r06.names
（无输出，rc=0）
```

结论：R0.6 提取计数 **135**，R0.5 亦为 **135**；两集合 `comm -3` 为空，逐名相同。与 §0.2:31、§10.3:575、§13.1:892 的“135”口径一致。

### 4.3 开关默认值全仓 grep 门禁（按 R0.6:893 原命令）

```
$ grep -rnE 'ZeroStallBlobHandoverEnabled[[:space:]]*[:=][[:space:]]*true' \
    --include='*.go' . | grep -v '_test[.]go'
（无输出；pipeline_rc=1）
```

命中的字段/透传位置留痕（同命令）仅为生产代码声明/读取及测试文件：

```
./internal/gateway/gateway.go:236:	// ZeroStallBlobHandoverEnabled 是 3.5.36 内部测试注入开关：默认 false，
./internal/gateway/gateway.go:238:	ZeroStallBlobHandoverEnabled bool
./internal/gateway/gateway.go:360:		zeroStallHandover: o.ZeroStallBlobHandoverEnabled,
./internal/gateway/handover_test.go:13:	if o.ZeroStallBlobHandoverEnabled {
./internal/gateway/ho_missing_b_test.go:156:		ZeroStallBlobHandoverEnabled: zeroStall,
```

结论：无 `= true` / `: true` 生产赋值，管道退出码 **1**，符合“grep RC=1 即通过”。`ZeroStallBlobHandoverEnabled bool` 为字段声明，`:360` 为读取赋值，测试文件（含未跟踪 `ho_missing_b_test.go` 的复合字面量）被 `grep -v '_test[.]go'` 排除，不产生误报。具名测试 `TestZeroStallBlobHandoverDisabledByDefault` 在 `internal/gateway/handover_test.go:10-21` 断言零值 `Options{}` 字段为 false 且默认 `Gateway` 关闭 A1（源码核验；本环境 `go` 不在 PATH，未实跑）。

### 4.4 基线/候选树行号核对

```
$ git show 89b077a31f0a483de9c39e6dd25c10cf2ebc8786:internal/gateway/stream.go | sed -n '913p;1145p'
	sealed := plan.ResourceKind == adapter.ResourceBlob
		if sealed {
$ sed -n '913p;916p;917p;1205p' internal/gateway/stream.go
	sealed := plan.ResourceKind == adapter.ResourceBlob
	blobIntegrity := sealed             // Blob 完整性/异常终止
	blobLegacySwitchForbidden := sealed // 发头后禁旧 trySwitch/midFill
		if blobLegacySwitchForbidden {
```

结论：与 R0.6:212、:222、:226、:537 的行号/语义标注一致。

### 4.5 冻结指针与残留检查

```
$ grep -n '另起' docs/3.5.36-unattended-delivery-R0.6.md
25:- 冻结后本文件字节不变；任何实质变更另起 R0.7，不覆盖本文件。
30:2. 冻结后任何实质变更另起 R0.7，不得先实施、后补写契约。
327:9. ... G3/G5 若证明必须置位，按 §0.2 另起 R0.7，不覆盖本文件。
$ grep -n 'PLAN-FREEZE' docs/3.5.36-unattended-delivery-R0.6.md
31:... PLAN-FREEZE-R0.6.txt ...（R0.5 的 PLAN-FREEZE.txt 保留）
539:... 裁定理由记入 PLAN-FREEZE-R0.6.txt
575:... 写 docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.6.txt ...
1064:    PLAN-FREEZE.txt / PLAN-FREEZE-R0.6.txt
```

结论：全文无“另起 R0.6”残留，三处“另起”均为 R0.7；R0.5 冻结记录 `PLAN-FREEZE.txt` 保留，R0.6 记录名统一为 `PLAN-FREEZE-R0.6.txt`；§17:1069 已预留 `review-taskbook-r06-a.md / review-taskbook-r06-b.md`。

---

## 五、P2（不阻断，建议冻结时顺手处理）

| ID | 位置 | 问题 | 证据/建议 |
|---|---|---|---|
| P2-1 | R0.6:4、:22、:1191 | 自述“只修正四处…”，但本轮实际还修改了 §14:920/:938 的“机制 PASS/FAIL 与 INCONCLUSIVE→FAIL 映射”，且该映射不是“§14 D-7 RSS 采样”；修订范围自述遗漏一项 | 建议改为“四处勘误及其 §14 判定映射”或“五处”，避免与 `diff` 不符。属于自述完整性，不影响任何门禁/阈值 |
| P2-2 | R0.6:922 | D-7 写 goroutine/FD 在“请求进程内”、RSS 在“独立子进程”，未显式写明该子进程即请求进程；另“基线取同一 harness 空载运行…的 `VmHWM`”与“增量 = HWM_after - HWM_before”的并用关系未注明用途；“场景新增的 185 MiB 分配”可更明确为“185 MiB 测试场景新增的分配” | 建议补“请求进程即该独立子进程；空载 `VmHWM` 仅作背景校核”及“185 MiB 测试场景新增分配”。按同 harness/同场景子进程解读可自洽执行，不构成门禁矛盾 |

---

## 六、结论

- **VERDICT = PASS**；P0=0，P1=0，P2=2。
- 上一轮 2 项 P1（§4.2:222 行号、:212/:222 派生措辞矛盾）与 4 项 P2 全部关闭；本轮 §4.2 候选行号、§13.1 grep 说明、§14 机制 INCONCLUSIVE 映射、§14 D-7 采样说明均自洽，未发现新矛盾。
- 实跑：R0.6 具名测试提取 135、R0.5/R0.6 `comm -3` 为空；开关默认值全仓过滤 grep 无输出且 pipeline RC=1；基线/候选树行号与文档标注一致。
- 剩余 2 项 P2 为修订范围自述与 D-7 措辞细化，不阻断冻结；可按 §0.2 在冻结前顺手修订或记录保留。

审核人 B（只读），本报告仅写入 `docs/evidence/3.5.36/g1/review-taskbook-r06-b.md`。
