# 独立审核报告：Mirror Lens 3.5.36 无人值守交付任务书 R0.6

- 审核对象：`docs/3.5.36-unattended-delivery-R0.6.md`（SHA-256 `722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993`）
- 对照对象：`docs/3.5.36-unattended-delivery-R0.5.md`（SHA-256 `08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252`）
- 候选代码基线：HEAD `a4a22f63643432850bd0bb63b28b917a70e2bd9e`（最终代码提交 `e967e1d` 之后的归档 HEAD）；代码基线 `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`
- 审核范围：R0.6 相对 R0.5 的差异、§11.8 第 10 项、§13.1 开关默认值门禁、§4.2 `blobLegacySwitchForbidden`、§14 D-7、具名测试计数及 R0.5/R0.6 遗留措辞

**VERDICT = PASS**

**P0 = 0 项；P1 = 0 项；P2 = 0 项**

## 一、7 项实跑结果

### (1) diff 仅四处勘误 + 必要连带，无门槛降低/范围扩大/自相矛盾

命令与输出：

```text
$ git diff --no-index --numstat docs/3.5.36-unattended-delivery-R0.5.md docs/3.5.36-unattended-delivery-R0.6.md
28	24	docs/{3.5.36-unattended-delivery-R0.5.md => 3.5.36-unattended-delivery-R0.6.md}

$ git diff --no-index -U0 docs/3.5.36-unattended-delivery-R0.5.md docs/3.5.36-unattended-delivery-R0.6.md | grep -c '^@@'
20

$ diff <(grep -nE '≤|≥|±|MiB|KiB|2s|8s|3s|4 并发|135' R0.5 | sed 's/^[0-9]*://') \
       <(grep -nE '≤|≥|±|MiB|KiB|2s|8s|3s|4 并发|135' R0.6 | sed 's/^[0-9]*://')
（仅显示冻结记录路径 135 计数同集合、行号引用与 §14 D-7 VmHWM 的修正；所有数值阈值与 135 计数未变）
```

核验结论：通过。实质改动仅为声明的四处勘误：

1. §11.8 第 10 项判据：`docs/3.5.36-unattended-delivery-R0.6.md:833`
2. §13.1 开关默认值门禁：`:893`（以及配套的具名测试路径更新 `:892`）
3. §4.2 `blobLegacySwitchForbidden` 措辞/行号：`:212`、`:222`、`:226`（连带 `:537`）
4. §14 D-7 RSS 采样：`:922`（连带 INCONCLUSIVE 映射 `:920`、`:938`）

其余均为版本/记录/路径/清单/行号连带修改：`:1`、`:3-4`、`:21-25`、`:30-31`、`:327`（另起 R0.6→R0.7）、`:539`、`:574-575`、`:1064`、`:1069`、`:1189-1191`。未发现门槛降低、范围扩大或自相矛盾。

### (2) §11.8 第 10 项 PASS/FAIL/INCONCLUSIVE 判据

证据：`docs/3.5.36-unattended-delivery-R0.6.md:833`

- **INCONCLUSIVE**：该场景实际为 `chunked`/无 `Content-Length` 时，本项记 `INCONCLUSIVE` 并写明原因，明确“不得记 PASS”。
- **PASS 条件**：Blob 响应带 `Content-Length`；客户端在到达声明 `Content-Length` 前观察到非正常结束（`Read` 返回 `unexpected EOF`/`connection reset` 等非 nil 错误，或实收字节数严格小于 `Content-Length` 且不得把短正文当作完整 200 接受）；同时服务端连接在 2s 内关闭、无未捕获 panic、goroutine/FD 回到 D-7 基线。
- **FAIL**：net/http 实际把截断响应当正常 EOF、客户端可无错误读到短正文时，本项记 `FAIL` 且“不得改判 PASS”。

核验结论：通过。三类结果边界清晰，且与 §14 的机制结果映射一致（见第 5 项）。

### (3) §13.1 开关默认值 grep 机械命令与“不得 = true”结论

命令与输出：

```text
$ grep -rnE 'ZeroStallBlobHandoverEnabled[[:space:]]*[:=][[:space:]]*true' --include='*.go' . | grep -v '_test[.]go'
（无输出）
RC=1

$ grep -rn 'ZeroStallBlobHandoverEnabled' --include='*.go' .
./internal/gateway/gateway.go:236:	// ZeroStallBlobHandoverEnabled 是 3.5.36 内部测试注入开关：默认 false，
./internal/gateway/gateway.go:238:	ZeroStallBlobHandoverEnabled bool
./internal/gateway/gateway.go:360:		zeroStallHandover: o.ZeroStallBlobHandoverEnabled,
./internal/gateway/handover_test.go:13:	if o.ZeroStallBlobHandoverEnabled {
./internal/gateway/ho_missing_b_test.go:156:		ZeroStallBlobHandoverEnabled: zeroStall,
```

（注：现有测试中该开关可由测试辅助打开；`handover_test.go:11-20` 的具名测试 `TestZeroStallBlobHandoverDisabledByDefault` 断言零值 `Options`/`Gateway` 为关闭。）

```text
$ TMPDIR=/opt/data/cache/scratch go test -count=1 -run '^TestZeroStallBlobHandoverDisabledByDefault$' ./internal/gateway
ok  	github.com/zggnh12345/mirror-lens/internal/gateway	0.002s
```

核验结论：通过。候选代码中该字段为 `bool`（`gateway.go:238`），注释默认 false（`:236`），仅透传（`:360`），非测试文件不存在 `= true`/`: true` 默认开启；grep 模式对 `= true` 与 `: true` 均命中（stdin 自测命中两行，命令退出码符合“无输出 RC=1 即通过”）。

### (4) §4.2 `blobLegacySwitchForbidden` 与候选/基线源码一致

命令与输出：

```text
$ git show 89b077a:internal/gateway/stream.go | sed -n '1138p;1140p;1142p;1145p;1146p'
finished := false
var restartReader func()
onSlow := func() {
	if sealed {
		return
```

```text
$ git show HEAD:internal/gateway/stream.go | sed -n '913p;916p;917p;1205p;1206p;1207p'
	sealed := plan.ResourceKind == adapter.ResourceBlob
	blobIntegrity := sealed             // Blob 完整性/异常终止
	blobLegacySwitchForbidden := sealed // 发头后禁旧 trySwitch/midFill
		if blobLegacySwitchForbidden {
			maybeStartHO()
			return
```

核验结论：通过。R0.6 `:212` 的 `blobLegacySwitchForbidden := sealed`、`:222` 的“沿用 `sealed` 原值（`stream.go:913` 定义）…基线 `stream.go:1145`、当前候选树 `stream.go:1205`…候选树 `stream.go:916`、`:917` 分别独立赋值”与基线 `89b077a` 的 `stream.go:1138-1150`（`onSlow` 于 `:1142`、`if sealed` 于 `:1145`）及候选 HEAD 的 `:913`/`:916`/`:917`/`:1205` 逐项一致。

### (5) §14 D-7 独立子进程 VmHWM 可执行，机制结果与 INCONCLUSIVE 映射一致

证据：`docs/3.5.36-unattended-delivery-R0.6.md:920`、`:922`、`:932`、`:938`

实跑独立子进程读取 `/proc/self/status` 的 `VmHWM`（分配并触碰 185 MiB）：

```text
$ python3 - <<'PY'  # 子进程内先读 VmHWM，再分配/触碰 185 MiB 后复读
...
PY
HWM_before=12668 kB HWM_after=202240 kB delta=185 MiB
rc=0
```

核验结论：通过。`/proc/self/status` 的 `VmHWM` 在独立子进程内可读，`HWM_after - HWM_before` 可执行且得 185 MiB；测量步骤明确“先完成初始化与预分配→读 HWM_before→计入 185 MiB 分配→读 HWM_after→增量 = 差值”，并注明不得用长生命周期进程前后差值代替。阈值仍为 `≤64 MiB`（`:932`），未降低。

映射一致性：`:920` 明确 §11.8 第 10 项为 `INCONCLUSIVE` 时“不视为通过”；`:938` 明确“机制结果：PASS/FAIL（§11.8 第 10 项 INCONCLUSIVE 或 D-7 未达标时记 FAIL）”，与 `:833` 的“记 INCONCLUSIVE，不得记 PASS”一致，无自相矛盾。

### (6) 具名测试数 = 135 且 R0.5/R0.6 `comm -3` 为空

命令与输出：

```text
$ grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.6.md \
  | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\1/' | sort -u > named-expected-r06.txt
$ wc -l named-expected-r06.txt
135 named-expected-r06.txt

$ grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.5.md \
  | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\1/' | sort -u > named-expected-r05.txt
$ wc -l named-expected-r05.txt
135 named-expected-r05.txt

$ comm -3 named-expected-r05.txt named-expected-r06.txt
（无输出）
comm_RC=0
```

核验结论：通过。去重后 R0.5 与 R0.6 均为 135 个具名测试，集合完全相同（`comm -3` 为空），`TestZeroStallBlobHandoverDisabledByDefault` 在其中（排序列表第 135 行；文档 `:744`）。

### (7) grep 无遗留指向 R0.5 为当前契约或“另起 R0.6”

命令与输出：

```text
$ grep -nE '另起[[:space:]]*R0\.6|当前[[:space:]]*R0\.5|以[[:space:]]*R0\.5[[:space:]]*为准|本任务书[[:space:]]*R0\.5|G1 冻结以[[:space:]]*R0\.5' docs/3.5.36-unattended-delivery-R0.6.md
（无输出）
rc=1

$ grep -n 'R0\.5' docs/3.5.36-unattended-delivery-R0.6.md | cut -d: -f1
4
21
22
31
574
1189
1191
```

核验结论：通过。全部 `R0.5` 提及均为历史/沿革/保留记录（`:4` 历史形成说明、`:21` 历史保留、`:22` R0.6 取代 R0.5、`:31` 保留旧 `PLAN-FREEZE.txt`、`:574` 前身、`:1189` 历史结论、`:1191` 沿用说明）；无“另起 R0.6”，当前延续版本已统一为 R0.7（`:25`、`:30`、`:327`）。

## 二、逐条发现

- **P0（0）**：无。
- **P1（0）**：无。
- **P2（0）**：无。
- 四项勘误均准确闭合：`:833`（第 10 项判据）、`:893`（开关默认值机械门禁）、`:212/:222/:226`（`blobLegacySwitchForbidden` 语义与行号）、`:922`（D-7 独立子进程 VmHWM）；连带更新处（版本、冻结记录路径、证据清单、具名测试路径、候选树行号、§14 INCONCLUSIVE 映射）一致且不改变门槛/范围。
- §4.2 与源码对照精确：基线 `89b077a` `stream.go:1138-1150`（`if sealed` 在 `:1145`）；候选 HEAD `stream.go:913` `sealed` 定义、`:916` `blobIntegrity := sealed`、`:917` `blobLegacySwitchForbidden := sealed`、`:1205` `if blobLegacySwitchForbidden {`。
- §14 D-7 独立子进程 `VmHWM` 方法可执行（实测 185 MiB 增量 = 185 MiB），INCONCLUSIVE → 不通过 → 机制 FAIL 的映射与 §11.8 第 10 项一致。

## 三、审核环境注记

审核时仓库工作树存在未提交的 `internal/gateway/stream.go` 改动（相对 HEAD `a4a22f6` +5 行，使该早退语句在工作树中临时位于 `:1210`）；R0.6 所标候选行号在已提交候选 HEAD 上精确命中 `:1205`，该未提交改动不属于 R0.6 文档审核范围。
