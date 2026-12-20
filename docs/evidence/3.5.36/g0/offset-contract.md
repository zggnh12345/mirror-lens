# Mirror Lens 3.5.36 G0 取证 B：偏移契约、写入语义、重叠 ring 方案

- 基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，`internal/version/version.go:13` `Version = "3.5.35"`（`git rev-parse HEAD` 与 `git status --porcelain` 输出为空脏区；见 §0）。
- 取证方式：只读 `read_file` / `search_files` / `grep` / `git` 只读命令；未修改仓库任何文件，未提交。
- 证据路径均为 `/opt/data/cache/scratch/ml-3.5.36/repo/` 下相对路径。
- 说明：基线中不存在 `probeOffset`、`handoverOffset`、`targetBufferStart`、`targetBufferEnd`、`overlapRing`、`ZeroStallBlobHandover` 等符号（全仓 grep 无输出，见 §0.2）；第 5 节是 **R0.1 设计提案**，不是基线已有实现，涉及实现的结论标注 `PROPOSED`；无法在基线验证的运行时事实标注 `NOT_VERIFIED`。

---

## 0. 基线核验与范围

### 0.1 基线命令输出

```text
$ git rev-parse HEAD
89b077a31f0a483de9c39e6dd25c10cf2ebc8786
$ git status --porcelain
（空）
$ grep -n "Version" internal/version/version.go
13:const Version = "3.5.35"
$ wc -l internal/gateway/stream.go internal/gateway/watch.go internal/gateway/blob_recovery.go internal/cache/recovery.go
2017 internal/gateway/stream.go
 766 internal/gateway/watch.go
1203 internal/gateway/blob_recovery.go
1424 internal/cache/recovery.go
```

### 0.2 基线不存在 A1 偏移/ring 符号

```text
$ grep -rn "probeOffset\|handoverOffset\|ZeroStallBlobHandover\|targetBufferStart\|targetBufferEnd\|overlapRing\|ringBuffer" internal/
（无输出）
```

因此：
- `probeOffset` / `handoverOffset` / 4 MiB 旧源 ring / 4 MiB 目标 probe buffer 在基线代码中均不存在；第 5 节按任务书 §5、§6.3、§8.4 给出设计契约，实现状态为 `NOT_VERIFIED`（基线无实现）。
- 基线唯一与“偏移权威值”相关的状态是 `streamBody()` 的局部 `sent`（`internal/gateway/stream.go:992`）和 `coldRecovery.have`（`internal/gateway/blob_recovery.go:585`，只在 `coldRecovery.append()` 中累加，`:663`）。

---

## 1. `sent`、`rec.have`、reader 队列、probe buffer 时序与安全边界

### 1.1 状态定义与代码锚点

| 状态 | 定义位置 | 语义 | 证据 |
|---|---|---|---|
| `sent` | `stream.go:992` | 已完整写给客户端的累计字节（局部变量，仅主事件循环修改） | `sent := int64(0)    // 已经发给客户端的字节`（`internal/gateway/stream.go:992`） |
| `rec.have` | `blob_recovery.go:585` | `coldRecovery` 已成功 `sess.Append()` 的累计字节（权威恢复偏移） | `have int64`（`internal/gateway/blob_recovery.go:585`）；唯一更新 `r.have += int64(n)`（`:663`） |
| `rec.append` 的真实写盘计数 | `cache/recovery.go:795-831` | `RecoverySession.Append` 按真实写入 `n` 更新 `sess.hashed` 与 `have` | `sess.hashed += int64(n)`（`internal/cache/recovery.go:817`） |
| reader 通道 | `stream.go:1260` | `chan upChunk` 容量 **4**；每块来自 64 KiB 读缓冲 | `ch := make(chan upChunk, 4)`（`internal/gateway/stream.go:1260`）；`b := make([]byte, 64<<10)`（`:1267`）；`getBuf` 64 KiB（`:2004-2010`） |
| 当前在写块 | `stream.go:1312` | 主循环从通道取一块并同步调用 `writeChunk(ck.b)`，返回后才归还缓冲 | `werr := writeChunk(ck.b)`（`:1312`）；`g.putBuf(ck.b)`（`:1314`） |
| probe buffer | 基线不存在 | R0.1 设计为每请求 4 MiB 有界目标缓冲（`PROPOSED`） | 全仓 grep 无 `targetBuffer*`/probe buffer 符号（§0.2）；任务书 §8.4（`taskbook-R0.1-base.md:431-445`） |

`coldRecovery` 初始 `have=0`：`newColdRecovery()` 返回结构体未设置 `have`（零值 0），且仅在 `have == 0` 时创建恢复会话：

```go
// internal/gateway/stream.go:920
if sealed && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk() {
```

```go
// internal/gateway/blob_recovery.go:628-638
func newColdRecovery(sess *cache.RecoverySession, q recoveryQualified, total int64) *coldRecovery {
	return &coldRecovery{
		sess: sess,
		q:    q,
		meta: newRecoveryMetaFor(q, total, 0, "official", ""),

		lastCheckpoint: time.Now(),
	}
}
```

### 1.2 正常路径时序图（文本）

```text
时间 ───────────────────────────────────────────────────────────────────────────────►

[响应头提交前]
  stream.go:920  条件满足 → AcquireRecovery/Begin → rec = newColdRecovery(...)
  rec.have = 0, sent = 0
  stream.go:966  recoveryOwned := rec != nil  (true)
  stream.go:979  w.WriteHeader(200)

[主循环开始 stream.go:1301]
  reader goroutine (stream.go:1264-1289):
      Read(resp.Body, 64KiB) → copy 到 getBuf 64KiB → select ch <- upChunk{b} / <-stop
      通道容量 4（stream.go:1260）→ 最多预读 4 块（4×64KiB = 256KiB）等待主循环消费
      注：预读但未进入 writeChunk 的块不改变 sent，也不改变 rec.have

  主循环:
      ck := <-up (stream.go:1303)
      ├─ 调用 writeChunk(ck.b) (stream.go:1312)
      │
      │  ┌── writeChunk 执行窗口（stream.go:1070-1135）────────────────────────────┐
      │  │ B0 入口：sent == rec.have == X（归纳不变量；初始 X=0）                   │
      │  │                                                                        │
      │  │ W1 stream.go:1084  rec.append(b)                                       │
      │  │      └─ cache/recovery.go:795-831 Append：写盘 n 字节，                │
      │  │         deferred hasher.Write(p[:n]) + hashed += n (:814-819)          │
      │  │      └─ blob_recovery.go:663  r.have += n                              │
      │  │      ⇒ 此刻 rec.have = X + n，sent 仍为 X                              │
      │  │      ⇒ **rec.have > sent 窗口开始**（n 最大 = len(b) ≤ 64KiB）         │
      │  │                                                                        │
      │  │ W2 stream.go:1099  out.Write(b)                                        │
      │  │      └─ 阻塞期间 sent 仍为 X，rec.have 仍为 X+n                        │
      │  │      └─ 若 werr != nil：return werr（见 §3/§4 失败边界）               │
      │  │      └─ 注意：基线丢弃 n（`_, werr := out.Write(b)`），见 §2/§6       │
      │  │                                                                        │
      │  │ W3 stream.go:1116  sent += int64(len(b))                               │
      │  │      └─ 仅当 rec.append 成功且 n == len(b)，且 out.Write werr == nil   │
      │  │      ⇒ sent = X + len(b) = rec.have                                    │
      │  │                                                                        │
      │  │ W4 stream.go:1129-1133 flusher.Flush()                                 │
      │  │ W5 stream.go:1134 return nil                                           │
      │  └────────────────────────────────────────────────────────────────────────┘
      │
      │  ◄── **安全边界 B**：writeChunk 返回 nil 后，sent == rec.have（健康 rec 时）
      │
      ├─ stream.go:1314  putBuf(ck.b) 归还 64KiB 缓冲
      ├─ stream.go:1322  sw.slow(sent,total) 才可触发 onSlow（Blob 被 sealed 挡在 :1145）
      └─ 下一轮 select

[未来 A1 probe（PROPOSED，基线无实现）]
  在安全边界 B 捕获 probeOffset = rec.have（== sent）
  probe worker 后台把目标 Range 字节写入目标缓冲 [probeOffset, probeOffset+4MiB)
  主循环只在 writeChunk 返回后的边界检查 probe 就绪/切换；
  writeChunk 执行窗口 W1..W5 内不得响应探测就绪，也不得切换
```

### 1.3 失败窗口时序图（文本）

```text
情形 A：rec.append 成功，out.Write 失败（客户端断开/写错误）
  B0: sent=X, rec.have=X
  W1: rec.append(b) → rec.have=X+len(b)
  W2: out.Write(b) → (n>0 或 0, werr!=nil)
      stream.go:1101-1103 savePartial(); return werr
      ⇒ sent 仍为 X；rec.have = X+len(b) > sent
  stream.go:1317-1319 werr != nil && !errOverrun → return（退出 streamBody）
  defer stream.go:974 waitReaderDone(currentReaderDone, 2s)（返回值被忽略）
  defer stream.go:975 finalRec.release()
      blob_recovery.go:714-717 !failed && have>0 → checkpoint(rec.have) → Release
  ⇒ 退出时 rec.have = X+len(b) > sent = X（最多差 1 块 ≤64KiB；若 out.Write 返回 n>0，
    客户端实际收到 X+n，但 sent 完全未累加）

情形 B：rec.append 部分成功（n < len(b)）或写盘错误，随后 out.Write 成功
  B0: sent=X, rec.have=X
  W1: sess.Append 返回 (n, err) 或 (n<len, nil)→coldRecovery.append 返回 ErrShortWrite
      rec.have=X+n；writeChunk:1085-1096 SnapshotDigestState → hasher 补齐 b[n:] →
      failAndDrop() → rec=nil
  W2: out.Write(b) 成功（b 为完整块）
  W3: sent = X+len(b)
  ⇒ rec.have(旧对象)=X+n < sent=X+len(b)；但 rec 已置 nil、会话已 Drop；
     baseline recoveryOwned 仍是 true（stream.go:966 的快照布尔），见 §6

情形 C：rec.append 成功，但 SnapshotDigestState 失败（故障移交失败）
  W1: rec.append → rec.have=X+n
  stream.go:1089-1092 rec.failAndDrop(); abortBlobResponse(w,r); return serr
  ⇒ sent=X；rec.have=X+n > sent；响应异常终止；defer release 因 failed 跳过 checkpoint
```

### 1.4 安全边界证明：完整成功返回后 `rec.have == sent`

**命题（基线代码可证明）**：当 `recoveryOwned == true`、`rec != nil` 且 `rec` 健康（`!rec.failed && !rec.completed`）时，若 `writeChunk(b)` 返回 `nil`，则返回后 `rec.have == sent`。

证明（逐步引用）：

1. 归纳不变量：进入 `writeChunk` 前 `sent == rec.have`。
   - 初始：`rec` 仅在 `have == 0` 时创建（`stream.go:920`），`newColdRecovery` 的 `have` 零值为 0（`blob_recovery.go:628-638`），`sent := int64(0)`（`stream.go:992`）；前缀补发仅在 `have > 0` 时执行（`stream.go:1026-1038`），该路径不会创建 `rec`（`stream.go:920` 要求 `have == 0`）。
   - 保持：`sent` 只在两处赋值：前缀补发 `sent = n`（`stream.go:1033`，该路径 `rec == nil`）和 `writeChunk` 内 `sent += int64(len(b))`（`stream.go:1116`）。`rec.have` 只在 `coldRecovery.append()` 的 `r.have += int64(n)` 更新（`blob_recovery.go:663`），且 `rec.append` 在生产代码中只在 `writeChunk` 内被调用（`stream.go:1084`；`grep -rn "rec\.append" internal/` 生产代码仅此一处，其余均为 `blob_recovery_*_test.go` 测试调用）。
2. 成功返回 `nil` 的必要条件：
   - 超长预检通过（`stream.go:1071-1074` 未返回 `errOverrun`）。
   - 若 `rec != nil`：`rec.append(b)` 必须返回 `nil`（否则进入 `stream.go:1084-1097` 失败分支，或 `rec` 被置 `nil`）。`coldRecovery.append` 返回 `nil` 要求：`sess.Append(b)` 返回 `n == len(b), err == nil`（`blob_recovery.go:660-671`；`cache/recovery.go:820-830` 循环写满或返回错误；`n != len(b)` 返回 `io.ErrShortWrite`），并且进度保存无错误（`blob_recovery.go:674-676`）。因此 `rec.have` 增加 `len(b)`。
   - `out.Write(b)` 返回 `werr == nil`（`stream.go:1099-1104`）。
   - 当 `recoveryOwned == true` 时 `part` 必为 `nil`：`part` 只在 `cacheable && !recoveryOwned` 时创建（`stream.go:1040-1057`），所以 `stream.go:1105-1115` 的 `part.Write`/`written` 分支不会执行。
   - `sent += int64(len(b))`（`stream.go:1116`）；`total` 预检保证 `sent <= total`（`stream.go:1071`），`errOverrun` 不会在 `:1117-1120` 触发。
   - `flusher.Flush()` 无错误返回（`stream.go:1129-1133`），最终 `return nil`（`:1134`）。
3. 合并：入口 `rec.have = sent = X`；`rec.append` 成功后 `rec.have = X + len(b)`；`out.Write` 成功且 `sent += len(b)` 后 `sent = X + len(b)`。因此返回 `nil` 后 `rec.have == sent`。∎

**边界限定（必须写入 A1 实现契约）**：
- 该等式只对“健康 `rec` 且 `writeChunk` 返回 `nil`”成立；`rec.append` 失败后 `rec` 被置 `nil`（`stream.go:1096`），旧对象 `have` 可能小于或等于 `sent`，且会话已 `Drop`；`out.Write` 失败时 `rec.have > sent`（§3、§4）。
- 基线 `writeChunk` **不检查** `out.Write` 的 `n`（`stream.go:1099` `_, werr := out.Write(b)`）：若底层 Writer 返回 `n < len(b)` 且 `err == nil`，`werr` 为 nil，`sent` 仍加 `len(b)`，会出现“`rec.have == sent` 但客户端实际少收字节”的伪安全边界。任务书 §6.3 要求 `out.Write()` 必须检查 `n == len(b)`、短写按失败处理（`taskbook-R0.1-base.md:330`）；基线尚未满足，P1/P2 必须补齐。`taskWriter.Write` 只是透传 `n, err`（`internal/gateway/tasks.go:357-363`），不会把短写改成错误；生产中间件 Writer 是否可能短写且返回 nil 为 `NOT_VERIFIED`（未在只读环境复现所有 wrapper）。

### 1.5 `writeChunk` 执行中 `rec.have > sent` 的窗口

- 窗口起点：`rec.append(b)` 返回后（`stream.go:1084`，`rec.have` 已在 `blob_recovery.go:663` 增加）到 `sent += int64(len(b))`（`stream.go:1116`）之间。
- 窗口覆盖 `out.Write(b)` 的整个阻塞时间（`stream.go:1099`）与 `flusher.Flush()`（`stream.go:1131`）；若 `out.Write` 阻塞于慢客户端，`rec.have > sent` 可持续任意长。
- 窗口内差值：健康路径下 `rec.have - sent = len(b) ≤ 64 KiB`（reader 缓冲 `64<<10`，`stream.go:1267`；`getBuf` 同尺寸，`:2004-2010`）。
- 窗口内主事件循环正在同步执行 `writeChunk`，无法同时处理通道事件或切换；因此只要 A1 只在 `writeChunk` 返回后的事件循环边界读取探测就绪并裁决，就不会在 `rec.have > sent` 窗口内切换。基线 `onSlow()` 的调用点也只在 `writeChunk` 返回后（`stream.go:1322`）或 ticker 分支（`:1369`），且 Blob 在 `onSlow` 入口被 `sealed` 直接挡回（`:1145-1147`）。
- reader 队列中的 4 块（最多 256 KiB）是已从旧源 `Read` 但尚未 `writeChunk` 的字节：它们既不在 `sent` 也不在 `rec.have`；若 A1 切换，必须丢弃这些未提交块，并由目标 Range（从 `probeOffset` 开始）覆盖这些偏移（任务书 §5.5、§8.3；基线 `restartReader` 用 `stop` 停止旧 reader，`stream.go:1253-1296`）。

---

## 2. `writeChunk` 的精确代码顺序（file:line + 摘录）

### 2.1 完整代码摘录（`internal/gateway/stream.go:1070-1135`）

```go
1070	writeChunk := func(b []byte) error {
1071		if total >= 0 && sent+int64(len(b)) > total {
1072			// 先判超长再写：超出的字节绝不能进入客户端或 .part。
1073			return errOverrun
1074		}
1075		tw := time.Now()
1076		// 3.5.30：写盘先于客户端写；按真实写入 n 计 Have。
1077		// 写盘失败只废弃本次恢复记录，原单源流式继续（不再承诺 P3）。
1078		// 健康 session 是唯一 SHA owner。故障后才 handoff 到普通流 hasher。
1079		if recoveryOwned && rec == nil {
1080			_, _ = hasher.Write(b)
1081		}
1082		if rec != nil {
1083			before := rec.have
1084			if aerr := rec.append(b); aerr != nil {
1085				state, serr := rec.sess.SnapshotDigestState()
1086				if serr == nil {
1087					serr = hasher.(encoding.BinaryUnmarshaler).UnmarshalBinary(state)
1088				}
1089				if serr != nil {
1090					rec.failAndDrop()
1091					abortBlobResponse(w, r)
1092					return serr // 无法接管摘要时 fail closed，不透传伪成功
1093				}
1094				_, _ = hasher.Write(b[rec.have-before:])
1095				rec.failAndDrop()
1096				rec = nil
1097			}
1098		}
1099		_, werr := out.Write(b)
1100		win.blocked += time.Since(tw)
1101		if werr != nil {
1102			savePartial()
1103			return werr
1104		}
1105		if part != nil {
1106			tp := time.Now()
1107			_, werr := part.Write(b)
1108			win.blocked += time.Since(tp)
1109			if werr != nil {
1110				savePartial()
1111				return werr
1112			}
1113			hasher.Write(b)
1114			written += int64(len(b))
1115		}
1116		sent += int64(len(b))
1117		if total >= 0 && sent > total {
1118			// 上游多给了字节：这份内容已经不可信，停在这里，交给收尾判失败。
1119			return errOverrun
1120		}
1121		if part != nil && sent > limit {
1122			// 超过单文件缓存上限：转透传，不再落盘。
1123			part.Close()
1124			part = nil
1125			hasher = sha256.New()
1126			written = 0
1127			log.Printf("超过单文件上限，转透传: %s", safeUpstream(plan.Upstream))
1128		}
1129		if flusher != nil {
1130			tf := time.Now()
1131			flusher.Flush()
1132			win.blocked += time.Since(tf)
1133		}
1134		return nil
1135	}
```

### 2.2 顺序与错误处理要点

| 顺序 | 操作 | 行号 | 语义/备注 |
|---:|---|---|---|
| 1 | 超长预检 | `stream.go:1071-1074` | `total >= 0 && sent+len(b) > total` → 返回 `errOverrun`；不写盘、不写客户端、不改 `sent`/`rec.have` |
| 2 | 故障移交后的 hasher 补写 | `stream.go:1079-1081` | 仅 `recoveryOwned && rec == nil`（即此前 `rec.append` 失败、已切到普通流 hasher）时执行 `hasher.Write(b)` |
| 3 | `rec.append(b)`（写盘先于客户端） | `stream.go:1082-1098`；实现 `blob_recovery.go:660-678` → `cache/recovery.go:795-831` | 成功则 `rec.have += len(b)`；失败走故障移交分支 |
| 3a | 失败时快照 SHA 状态 | `stream.go:1085-1088`；`cache/recovery.go:1231-1238` | `SnapshotDigestState()` 返回 `hasher.MarshalBinary()`；`UnmarshalBinary` 到普通 `hasher` |
| 3b | 快照/反序列化失败 → fail closed | `stream.go:1089-1093` | `rec.failAndDrop()`（`blob_recovery.go:701-707`：`failed=true` + `sess.Drop()`）+ `abortBlobResponse`（`abortconn.go:53-62`）+ 返回错误；不写客户端 |
| 3c | 快照成功 → 补算本块未写盘部分 | `stream.go:1094` | `hasher.Write(b[rec.have-before:])`，`rec.have-before` 为 `sess.Append` 实际写入字节数 `n`（`cache/recovery.go:814-819`） |
| 3d | 废弃恢复记录并转普通流 | `stream.go:1095-1096` | `rec.failAndDrop()` + `rec = nil`；后续块由 `:1079-1081` 写 hasher |
| 4 | `out.Write(b)` | `stream.go:1099-1104` | **忽略返回的 `n`**（`_, werr := out.Write(b)`）；`werr != nil` → `savePartial()`（`recoveryOwned` 时为空操作，见 `stream.go:1008-1013`）→ 返回 `werr` |
| 5 | `part.Write(b)`（仅非 recoveryOwned） | `stream.go:1105-1115` | `part != nil` 与 `rec != nil` 互斥（`stream.go:1040` 仅 `!recoveryOwned` 才开 part）；同样忽略 `part.Write` 的 `n`（`:1107`），`werr != nil` → `savePartial()` → 返回 |
| 6 | `sent += len(b)` | `stream.go:1116` | 仅在 `out.Write` 成功（且 part 写成功）后累加；未按 `out.Write` 实际返回 `n` 累加 |
| 7 | 写后超长检查 | `stream.go:1117-1120` | 因步骤 1 已保证 `sent+len <= total`，该分支正常不可达；若触发返回 `errOverrun`（此时 `sent`/`rec.have` 已同步增加） |
| 8 | 超缓存上限转透传 | `stream.go:1121-1128` | 仅 `part != nil`（非 recoveryOwned）路径；关闭 part、重建 hasher |
| 9 | `Flush` | `stream.go:1129-1133` | 计入 `win.blocked`；无错误返回值 |
| 10 | 成功返回 | `stream.go:1134` | 返回 `nil`；此时健康 rec 满足 `rec.have == sent`（§1.4） |

补充：
- 调用方主循环：`stream.go:1312-1327`。`werr != nil && !errors.Is(werr, errOverrun)` 直接 `return`（`:1317-1319`）；`errOverrun` 则 `keep=false`、`finished=true`、`break`（`:1320`、`:1335-1338`），进入收尾长度校验与 Blob abort（`:1404-1416`）。
- `savePartial()` 在 `recoveryOwned` 时直接返回（`stream.go:1008-1013`），因此 recovery 路径的 `out.Write` 失败不会走 legacy partial 保存。
- `writeChunk` 的 `out` 可能是 `taskWriter`（`stream.go:985-988`）；`taskWriter.Write` 仅计数并透传 `n, err`（`tasks.go:357-363`）。

---

## 3. `rec.append` 部分写入语义与客户端写失败后的偏移/abort

### 3.1 `coldRecovery.append()` 语义（`internal/gateway/blob_recovery.go:659-678`）

```go
659	// append 只写盘；进度按时间/字节间隔保存，且不等待落盘。
660	func (r *coldRecovery) append(b []byte) error {
661		n, err := r.sess.Append(b)
662		if n > 0 {
663			r.have += int64(n)
664			r.since += int64(n)
665		}
666		if err != nil {
667			return err
668		}
669		if n != len(b) {
670			return io.ErrShortWrite
671		}
672		// 主流语义：不做持久化屏障，也不为未确认进度背压；只是定期把进度
673		// 写进 meta 槽（页缓存），崩溃后最多退回到上一次保存点。
674		if r.have < r.meta.Total && (time.Since(r.lastCheckpoint) >= recoveryProgressInterval || r.since >= recoveryProgressBytes) {
675			return r.saveProgress()
676		}
677		return nil
678	}
```

### 3.2 `RecoverySession.Append()` 的真实写入与短写（`internal/cache/recovery.go:794-831`）

```go
794	// Append 先写盘，返回真实写入字节数；短写如实报告。
795	func (sess *RecoverySession) Append(p []byte) (int, error) {
...
801		// Observe completed failures without waiting for healthy background IO.
802		sess.asyncMu.Lock()
803		sticky := sess.asyncErr
804		sess.asyncMu.Unlock()
805		if sticky != nil {
806			return 0, sticky
807		}
808		f, err := sess.ensureData()
...
812		n := 0
813		// 按真实成功写入的字节增量更新摘要，短写/出错也如实记录已落盘前缀。
814		defer func() {
815			if n > 0 {
816				_, _ = sess.hasher.Write(p[:n])
817				sess.hashed += int64(n)
818			}
819		}()
820		for n < len(p) {
821			w, err := f.Write(p[n:])
822			n += w
823			if err != nil {
824				return n, err
825			}
826			if w == 0 {
827				return n, io.ErrShortWrite
828			}
829		}
830		return n, nil
831	}
```

语义分解：

1. **正常全量写**：循环直到 `n == len(p)`，返回 `(len(p), nil)`；deferred 更新 `hasher` 与 `hashed += len(p)`（`:814-819`）。`coldRecovery.append` 随后 `r.have += len(p)`（`blob_recovery.go:663`），再按间隔尝试 `saveProgress()`（`:674-675`）。
2. **部分写 + 错误**（`f.Write` 返回 `w>0, err!=nil`，`:821-824`）：返回 `(n, err)`；deferred 已把 `p[:n]` 写入 hasher、`hashed += n`（`:814-819`）；`coldRecovery.append` 先 `r.have += n`（`:662-665`），再因 `err != nil` 返回该错误（`:666-668`）。**`rec.have` 与 `sess.hashed` 都只推进真实写入的 `n` 字节**，不是 `len(b)`。
3. **零写 + 无错误**（`w == 0`，`:826-828`）：返回 `(n, io.ErrShortWrite)`；同上，只推进已写 `n`。
4. **`n < len(b)` 但 `sess.Append` 返回 `err == nil`**：`coldRecovery.append` 在 `:669-671` 返回 `io.ErrShortWrite`；`rec.have` 已推进 `n`（`:663`）。
5. **数据已全量写盘，但 `saveProgress()` 返回错误**（`:674-675`）：`rec.have` 已是完整 `old + len(b)`，`r.since` 也已累加；返回 `saveProgress` 错误。`saveProgress`（`:604-626`）会调用 `sess.SaveProgressAsync` 或 `sess.SaveProgress`（`:614-618`），后者可能因 `waitProgress/waitAsyncCheckpoint` 的 sticky 错误返回失败（`cache/recovery.go:1088-1105`、`:838-852`）。此时 `rec.append` 失败，但偏移已推进。
6. **`ensureActive`/`ensureData` 失败**（`cache/recovery.go:798-811`）：返回 `(0, err)`；`rec.have` 不变。

### 3.3 `writeChunk` 对 `rec.append` 失败的处置

- `rec.append` 返回任何非 nil 错误（数据写错误、短写、`saveProgress` 失败）都进入 `stream.go:1084-1097`：
  - `SnapshotDigestState()`（`:1085`；`cache/recovery.go:1231-1238` 锁 `stateMu`，检查 `ensureActive`，`MarshalBinary`）；
  - 反序列化到普通流 `hasher`（`:1087`）；
  - 失败 → `failAndDrop()` + `abortBlobResponse()` + 返回错误（`:1089-1092`）；
  - 成功 → `hasher.Write(b[rec.have-before:])` 补齐本块剩余字节（`:1094`），`failAndDrop()`（`:1095`），`rec = nil`（`:1096`）；
  - 然后继续 `out.Write(b)`（`:1099`），**完整写客户端**，`sent += len(b)`（`:1116`）。
- 因此：
  - 部分写入 `n < len(b)` 时，`rec.have` 停在 `old+n`，`sent` 在 `out.Write` 成功后到 `old+len(b)`；两者不相等（`rec.have < sent`），但 `rec` 已被置 `nil` 且会话已 `Drop()`（`blob_recovery.go:705-706`）。
  - `saveProgress` 失败但数据全量写入时，`rec.have == sent == old+len(b)`，但 `rec` 已 `nil`、会话已 `Drop`；不是健康恢复会话。
  - 之后所有块走 `stream.go:1079-1081` 的 `hasher.Write(b)`，收尾用普通流摘要（`:1431-1453`）；若摘要匹配，`recoveryOwned && rec == nil` 分支以透传方式 `outcomeOK, committed=true` 结束（`:1486-1492`），不落缓存。
  - 任务书要求 A1 排除 Append/Checkpoint 失败请求（`taskbook-R0.1-base.md:222`、`:331`、`:342`）；基线 `recoveryOwned` 是创建时的快照布尔（`stream.go:966`），不会因 `rec.failed`/`rec=nil` 变 false，A1 实现必须改用运行态健康判断（见 §6.4）。

### 3.4 客户端写失败后的偏移与最终 abort 行为

以 `rec.append` 成功、`out.Write(b)` 返回错误为例：

1. `writeChunk`：`rec.have = old + len(b)`；`sent` 仍为 `old`；`out.Write` 返回 `werr != nil`；`savePartial()` 在 recoveryOwned 下为空操作（`stream.go:1008-1013`）；`return werr`（`stream.go:1101-1103`）。
2. 主循环：`werr != nil && !errors.Is(werr, errOverrun)` → `return`（`stream.go:1317-1319`），**不调用 `abortBlobResponse`**，不设置 `outcomeFail`（`outcome` 保持初始 `outcomeNeutral`，`stream.go:813`）。
3. defer 清理顺序（LIFO，注册于 `stream.go:804-805, 814, 972-976, 984, 1003, 1014, 1292, 1299`）：
   - `tick.Stop`（`:1299`）、关闭 reader `stop`（`:1292-1296`）；
   - `crossSource && !committed` 清理（`:1014-1022`，Blob 不换源，`crossSource=false`）；
   - `task.finish(false)`（`:984`）；
   - `finalRec.release()`（`:975`）：`release()` 在 `!failed && have > 0` 时调用 `checkpoint()`（`blob_recovery.go:710-718`），随后 `sess.Release()`（`cache/recovery.go:457-480`）。**因此会把包含未送达客户端的 `rec.have` 写入恢复 meta**（若 `Checkpoint` 成功），然后释放会话；`release()` 忽略 checkpoint 错误（`blob_recovery.go:715` `_ = r.checkpoint()`）。
   - `waitReaderDone(currentReaderDone, 2*time.Second)` 在 `release()` **之前**执行（`stream.go:974-975`），但返回值被忽略；超时后仍继续 `finalRec.release()`。若 reader 仍阻塞在 `resp.Body.Read`（`stream.go:1269`），`Release` 可能在仍有访问者时发生；`resp.Body.Close()` defer 在 `:805`，注册早于 `:972`，LIFO 下在 `release()` **之后**才执行。这是基线现状（任务书 §8.3 第 6 条要求超时不得作为释放许可；见 `taskbook-R0.1-base.md:427`）。
4. 若 `out.Write` 返回 `(n>0, err!=nil)`：客户端已收到 `n` 字节，但 `sent` 完全未增加（`stream.go:1116` 未执行）；`rec.have = old + len(b)`。也就是说 `sent` 不是“客户端实际收到字节数”的精确值，仅在 `out.Write` 完整成功时等于 `rec.have`；客户端写失败后请求终止，偏移以 `rec.have` 持久化（可能比客户端收到的多）。
5. 若失败发生在 `rec.append` 已失败、`rec=nil` 之后：`finalRec.failed == true`，`release()` 跳过 checkpoint（`blob_recovery.go:714`），仅 `Release()`；会话已由 `failAndDrop` Drop。
6. 若 `SnapshotDigestState` 失败路径（`stream.go:1089-1092`）：在 `writeChunk` 内部已经调用 `abortBlobResponse`（HTTP/1 RST 或 H2 `panic(http.ErrAbortHandler)`，`abortconn.go:53-62`），然后返回错误；主循环再次 `return`；`rec.failed=true`，`release` 跳过 checkpoint；`sent` 停在 `old`，`rec.have=old+n`。

**结论（基线）**：客户端写失败不会进入任何换源/接管路径（直接 `return`）；响应以 handler 返回结束，**不调用 `abortBlobResponse`**；恢复会话在退出 defer 中按 `rec.have` 做最后一次 checkpoint 后 `Release`（除非已 failed/Drop）；`rec.have` 可能大于 `sent`（最多一块），`waitReaderDone` 的 2 秒超时不阻止 `Release`。

---

## 4. 客户端断开/取消时的准确偏移与最终 abort 行为

### 4.1 路径矩阵

| 触发 | 代码位置 | `sent` / `rec.have` 退出状态 | outcome | `abortBlobResponse` | checkpoint/Release |
|---|---|---|---|---|---|
| 客户端取消被 `select` 捕获 | `stream.go:1372-1378` | 上一条完整成功 `writeChunk` 边界：`sent == rec.have`（除非之前 `rec.append` 已失败/`rec=nil`）；`savePartial()` 在 recoveryOwned 下为空操作（`:1008-1013`） | 保持 `outcomeNeutral`（`:813`） | **否**（客户端已走） | defer `waitReaderDone(2s)` 忽略结果 → `finalRec.release()`：`!failed && have>0` 时 `checkpoint()`（可能写 meta），再 `Release()`（`blob_recovery.go:710-718`） |
| 客户端断开导致 `out.Write` 返回错误 | `stream.go:1099-1104` → `:1317-1319` | `sent` 未加本块；`rec.have` 已加本块（`rec.append` 成功）→ `rec.have > sent`；若 `out.Write` 返回 `n>0`，`sent` 仍未反映这 `n` 字节 | `outcomeNeutral` | **否** | 同上：defer `release()` 按 `rec.have` checkpoint（除非 failed），再 `Release()` |
| 客户端取消导致 `resp.Body.Read` 报错（非 EOF） | `stream.go:1340-1366` | 进入前位于完整 `writeChunk` 边界：`sent == rec.have`（或 `rec=nil` 故障移交后） | `r.Context().Err() != nil` → 不置 `outcomeFail`（`:1352-1354`），保持 neutral | **否**：`sealed && r.Context().Err() == nil` 为 false（`:1356`） | `savePartial()` 空操作；`return`；defer `release()` checkpoint+Release |
| 上游断流（ctx 未取消） | `stream.go:1340-1366` | 完整 `writeChunk` 边界：`sent == rec.have` | `outcomeFail`（`:1352-1354`） | **是**（`sealed` 且 ctx 未取消，`:1356-1364`）；若 `rec != nil` 先 `_ = rec.checkpoint()`（`:1360-1362`）再 abort | defer `release()` 再次 checkpoint（若 !failed && have>0）并 `Release()` |
| 长度不符（`sent != total`） | `stream.go:1404-1416` | 循环结束边界：`sent == rec.have`（健康 rec）；若 `rec=nil` 故障移交则 `rec.have` 旧对象不可用 | `outcomeFail`（ctx 未取消时） | **是**（`sealed`，`:1413-1415`）；先 `_ = rec.checkpoint()`（`:1410-1412`） | defer `release()` checkpoint+Release |
| `WaitAsyncCheckpoint` 失败（收尾） | `stream.go:1432-1440` | 已完整读完：`sent == total == rec.have` | `outcomeFail` | **是**（`:1438`） | `rec.failAndDrop()`（Drop，failed=true）；defer `release()` 跳过 checkpoint，`Release()` |
| `Digest()` 失败 | `stream.go:1442-1450` | `sent == total == rec.have` | `outcomeFail` | **是**（`:1448`） | `failAndDrop` + `Release` |
| `ExpectSHA` / 上游摘要不符 | `stream.go:1454-1485` | `sent == total == rec.have` | `outcomeFail` | **是**（`:1468`、`:1482`） | `failAndDrop`（部分分支 `rec=nil`）+ `Release` |
| 恢复专用 `q.sha` 不符 | `stream.go:1493-1498` | `sent == total == rec.have` | `outcomeFail` | **是**（`:1496`） | `failAndDrop` + `Release` |
| 恢复缓存发布失败 | `stream.go:1503-1508` | `sent == total == rec.have` | 保持 `outcomeNeutral`（未设置） | **否**（注释：已发头，绝不第二响应，`:1507`） | `failAndDrop`（Drop）+ defer `Release()`；不提交缓存 |
| 预算耗尽（`exhausted()`）中途 | `stream.go:1328-1334` | 完整 `writeChunk` 边界：`sent == rec.have` | 显式 `outcomeNeutral`（`:1332`） | **否** | `DropPartial`（legacy）；**未** `rec.failAndDrop`；defer `release()` 会 checkpoint `rec.have` 并 `Release()`（恢复状态保留） |
| 预算耗尽（读错误分支） | `stream.go:1345-1350` | 完整 `writeChunk` 边界：`sent == rec.have` | `outcomeNeutral`（`:1348`） | **否** | 同上：`DropPartial` + defer checkpoint/Release |
| 预算耗尽（收尾，完整读完） | `stream.go:1419-1430` | `sent == total == rec.have` | `outcomeNeutral`（`:1428`） | **否** | `rec.failAndDrop()`（Drop）+ `DropPartial` + `Release` |

### 4.2 关键结论

1. **客户端取消/断开不记源失败**：`stream.go:1352-1354` 仅在 `r.Context().Err() == nil` 时置 `outcomeFail`；`outcomeNeutral` 出口归还探测资格（`:818-824`）。`out.Write` 错误路径在 `:1317-1319` 直接 return，`outcome` 保持 `outcomeNeutral`。
2. **取消时的准确偏移**：若取消在两次 `writeChunk` 之间被 `select` 捕获，则 `sent == rec.have`（健康 rec）；若取消发生在 `out.Write` 阻塞期间，`out.Write` 返回错误，`rec.have` 已包含当前块、`sent` 不包含，二者相差当前块（≤64 KiB）；若 `out.Write` 返回部分 `n` 且错误，客户端实际收到的 `sent+n` 与 `sent`/`rec.have` 均不完全一致（基线忽略 `n`）。
3. **最终 checkpoint**：退出 defer 的 `finalRec.release()` 在 `!failed && have > 0` 时调用 `checkpoint()`（`blob_recovery.go:714-716`），使用 `rec.have` 构造 meta（`:685-690`），因此客户端断开后持久化的恢复进度可能包含客户端未收到的当前块；下次 `Load` 会校验前缀哈希并据此续传（`cache/recovery.go:616-746`）。若 `checkpoint()` 失败，`release()` 忽略错误（`blob_recovery.go:715`），仍 `Release()`。
4. **`abortBlobResponse` 触发条件**：仅在 `sealed` 且 ctx 未取消的“已发头后异常”路径调用（`:1356-1364`、`:1413-1415`、`:1438`、`:1448`、`:1468`、`:1482`、`:1496`），以及 `SnapshotDigestState` 失败（`:1091`）；客户端取消/断开和 `out.Write` 失败路径**不调用**。`abortBlobResponse` 实现：可 hijack 时 `SetLinger(0)` + `Close`（RST），否则真实 Server 请求下 `panic(http.ErrAbortHandler)`（`internal/gateway/abortconn.go:53-62`、`:21-41`）。
5. **释放屏障**：`waitReaderDone` 只做有界等待并返回 bool（`blob_recovery.go:721-731`），调用处丢弃返回值（`stream.go:974`）；`resp.Body.Close()` defer（`stream.go:805`）在 `finalRec.release()`（`:975`）之后执行。因此基线不能证明“所有 reader 已退出后才 Release RecoverySession”（任务书 §8.3、G0 硬门禁要求；`taskbook-R0.1-base.md:427-428`、`:503`）。这是 G0 必须记录的风险，A1 实施前需修复。

---

## 5. 旧源重叠 ring buffer 方案（R0.1 设计；基线未实现）

> 基线中不存在 ring buffer / `probeOffset` / `handoverOffset`（§0.2）。以下为基于基线偏移语义的设计契约，标注 `PROPOSED`；基线可验证的约束均给出 file:line。

### 5.1 记录区间与记录点

- **区间**：`[probeOffset, handoverOffset)`，其中：
  - `probeOffset`：在主事件循环、某次 `writeChunk()` 完整成功返回后的安全边界捕获的 `rec.have`（此时 `rec.have == sent`，§1.4）。`PROPOSED`；基线安全边界锚点 `stream.go:1312-1316`（`writeChunk` 返回后、归还缓冲前）。
  - `handoverOffset`：切换裁决时在同一安全边界捕获的 `rec.have`（`PROPOSED`）。
- **记录内容**：旧源在该探测启动后**已经完整成功写入客户端且已 `rec.append` 提交**的字节。对应基线主循环每次 `writeChunk(ck.b)` 返回 `nil` 后（`stream.go:1312-1320`），把本块 `ck.b` 复制进 ring，并推进 `ringEnd += len(ck.b)`；块的偏移区间为 `[sent_before, sent_before+len(ck.b))`。必须**在 `putBuf(ck.b)`（`stream.go:1314`）之前复制**，因为 `ck.b` 随后归还 `sync.Pool`（`getBuf/putBuf`：`stream.go:2004-2017`）。
- **不记录的内容**：
  - reader 通道中预读但尚未进入 `writeChunk` 的块（通道容量 4，`stream.go:1260`；它们不改变 `sent`/`rec.have`）。这些字节位于 `handoverOffset` 之后（或未提交前缀），由目标从 `probeOffset` 起的 Range 缓冲覆盖；切换时丢弃旧 reader 未提交队列块（任务书 §8.3 第 3 条；基线 reader 停止机制 `stop` 通道 `stream.go:1253-1296`）。
  - `writeChunk` 返回错误的块（`stream.go:1101-1104`、`:1109-1112`）：这些块未完成客户端写，不进入 ring；请求随即终止，不切换。
  - `rec.append` 失败后 `rec=nil` 的块：A1 必须已放弃探测（§6），不记录。
- **只记录旧源**：探测开始后主循环仍由旧源供数；切换前目标 worker 只写目标缓冲，不接触 `sent`/`rec.have`/ring（任务书 §5.1 不变量 1；`taskbook-R0.1-base.md:242`）。切换后停止记录并释放 ring。

### 5.2 数据结构与追加伪代码（PROPOSED）

```text
type overlapRing struct {
    start    int64  // = probeOffset（固定）
    end      int64  // 下一待记录偏移（半开）
    capacity int64  // 4 MiB = 4<<20（R0.1 初值；G1 冻结）
    buf      []byte // 预分配/按预算 try-acquire 的 4 MiB 容量
}
// 主事件循环，writeChunk 返回 nil 之后、putBuf 之前：
func (r *overlapRing) appendChunk(sentBefore int64, b []byte) error {
    if sentBefore != r.end { return errRingDiscontinuity } // fail closed
    if int64(len(b)) > r.capacity-(r.end-r.start) {
        return errRingOverflow // 不覆盖、不截断，放弃探测
    }
    copy(r.buf[r.end-r.start:], b)
    r.end += int64(len(b))
    return nil
}
// 重叠校验（切换裁决时，主事件循环内）：
// require ring.start == probeOffset && handoverOffset >= probeOffset
// require handoverOffset <= ring.end   // ring 必须覆盖到切换点
// require handoverOffset - probeOffset <= capacity
// compare ring.buf[off-probeOffset] 与 targetBuf[off-probeOffset] 逐字节
```

- `probeOffset`/`handoverOffset` 均为 `rec.have`（`PROPOSED`；基线权威值来源 `blob_recovery.go:585`、`:663`）。
- 记录追加必须与 `writeChunk` 在同一主事件循环串行执行；`writeChunk` 执行窗口（`stream.go:1084-1116`）内不追加、不裁决。

### 5.3 4 MiB 容量溢出的 fail-closed 行为

- **容量**：R0.1 初值 4 MiB（`4<<20`），与目标缓冲 4 MiB 独立计费；单请求探测内存 8 MiB（任务书 §8.4，`taskbook-R0.1-base.md:431-445`）。`PROPOSED`；基线无此分配。
- **溢出条件**：`(rec.have - probeOffset) + len(nextChunk) > 4 MiB`（等价 `ring.end - ring.start + len(b) > 4 MiB`）。由于旧源在探测期间持续供数，一旦已提交字节推进超过 `probeOffset + 4 MiB`，尚未验证的旧字节将无法全部保留。
- **fail-closed 动作（不得覆盖旧字节后继续切换）**：
  1. 立即标记本次探测为“主动放弃（旧源推进超过 ring 容量）”，**不覆盖** ring 中已有未验证字节，不重置 `probeOffset`，不把切换点前移；
  2. 按任务书 §8.1 主动放弃顺序：`cancel(targetCtx)` → `Close(targetBody)` → 等待目标 worker 退出 → `ReleaseProbe` 中性释放（不记目标源失败）；
  3. 旧源继续供数，主循环不阻塞、不改变 `sent`/`rec.have`/SHA；
  4. 本次探测之后不再尝试同一目标的接管（不得“丢掉未验证前缀重新从新 `probeOffset` 开始”来绕过容量上限，除非作为全新的探测轮次并重新做全部校验；R0.1 默认放弃）。
- **切换裁决时二次检查**：即使记录阶段未溢出，裁决点仍必须检查 `handoverOffset - probeOffset <= 4 MiB` 且 `ring.end >= handoverOffset`；任一不满足即放弃，不切换（任务书 §5.4，`taskbook-R0.1-base.md:279`）。
- **目标缓冲容量**：目标缓冲达到 4 MiB 上限时同样应停止/放弃，不得无界增长或阻塞旧源（任务书 §8.4、§11.5 `TestTargetBufferLimitAbandonsWithoutBlockingOldSource`，`taskbook-R0.1-base.md:435-445`、`:664`）。`PROPOSED`。
- **重叠不一致**：目标缓冲 `[probeOffset, handoverOffset)` 与 ring 逐字节比较，任一字节不一致 → 目标按真实内容不一致失败结算并拒绝接管；不得把目标字节写入 `RecoverySession` 或客户端（任务书 §5.4，`taskbook-R0.1-base.md:280`）。`PROPOSED`；基线无比较实现。

### 5.4 切换裁决点必须验证的偏移/缓冲条件（PROPOSED）

在主事件循环、完整 `writeChunk()` 返回后（`stream.go:1312-1316` 之后）：

1. `recoveryOwned` 运行态健康：`rec != nil && !rec.failed && !rec.completed`（基线字段 `blob_recovery.go:589-590`；注意基线 `recoveryOwned` 快照 `stream.go:966` 不够，见 §6.4）；
2. `rec.have == sent`（§1.4 安全边界）；不相等立即放弃本次探测，不补猜、不调整偏移（任务书 §5.1 第 4 条）；
3. `handoverOffset := rec.have`（不以探测启动时的旧 `sent` 为切换点）；
4. `targetBufferStart == probeOffset`、`targetBufferEnd >= handoverOffset + leadBytes`（lead 初值 512 KiB，`taskbook-R0.1-base.md:269`）；缓冲不覆盖不切换；
5. `handoverOffset - probeOffset <= 4 MiB` 且 ring 覆盖 `[probeOffset, handoverOffset)`；
6. 目标速度/身份/Range 校验通过（任务书 §5.3、§7；不在本任务 B 展开）；
7. 重叠字节逐字节一致；
8. 通过后：丢弃目标缓冲 `[probeOffset, handoverOffset)`，从 `handoverOffset` 起的目标字节交回原 `writeChunk()`（`stream.go:1070-1135`），由唯一主事件循环继续更新 `rec.have`/`sent`/SHA（任务书 §5.5、§6.1）。

### 5.5 为何不读 `.part` 文件

基线代码事实：

1. **没有可安全并发读取的公开 API**：`RecoverySession` 的数据 FD `data *os.File` 与路径均为非导出字段（`cache/recovery.go:248-256`），part 路径由内部 `recoveryPartPath` 生成（`cache/recovery.go:293-295`；gateway 侧 `blob_recovery.go:574-576`）。`Load()` 返回的独立 FD 不能用于热路径：它持 `stateMu` 锁（`cache/recovery.go:617-618`）、等待后台 checkpoint/progress（`:625-630`）、重算整个前缀 SHA（`:685-690`）、把 part 截断到进度点（`:711-717`）、做 data/meta/dir fsync（`:720-735`），并重置 `sess.hasher/hashed`（`:743`）。在流式 Append 期间调用会阻塞 `Append` 的 `stateMu`（`:796-797`）并改变会话状态，违反单 writer/单 SHA owner 契约（任务书 §6.1、§6.4；`taskbook-R0.1-base.md:302-315`、`:337-339`）。
2. **FD 生命周期与 part 路径会被后台/发布操作改变**：
   - `checkpoint()` 会 `doClose(sess.data)`（`cache/recovery.go:1169-1173`）并重新 `os.OpenFile` + `Seek(0, io.SeekEnd)`（`:1176-1183`）；读路径若缓存 FD 会读到已关闭/旧偏移 FD。
   - `CheckpointAsync` 用独立 FD 做 `dataSync`/`stat`（`:947-971`），并写 meta；与读取并发需要额外协调。
   - `Publish()` 会 `closeData()` 并把 part `rename` 到最终 blob 路径（`:1281-1296`），随后 `Drop()` 可能删除 part/meta（`:1339-1353`）；`Reset()`/`Load()` 会截断 part（`:711-717`、`resetPart` `:749-777`）。并发读路径可能在 rename/unlink/truncate 竞态下读取错误 inode 或长度。
   - `stateMu` 串行化所有前台 FD/hash 操作（`:272`、`:796`、`:981`）；新增 `ReadAt` API 要么持 `stateMu` 阻塞 Append 热路径，要么引入第二个 FD/锁并处理上述生命周期，风险与复杂度高。
3. **性能与任务书约束**：ring 直接复制刚在内存中的 `ck.b`（`stream.go:1312-1314`，64 KiB/块），避免热路径同步大块磁盘读和 fsync/锁竞争；任务书 §5.4 明确第一版优先有界旧源 ring，不新增 RecoverySession 读文件 API，不在流式热路径同步大块读取 part（`taskbook-R0.1-base.md:277-278`）。因此 R0.1 不读 `.part`。

---

## 6. 是否存在 `rec.have != sent` 的其他路径

> 以下覆盖基线 `streamBody` 的 `coldRecovery` 路径，以及独立恢复链 `recoveryFetchLoop`（A1 第一版排除，任务书 §4.3）。

### 6.1 基线 `streamBody` 内全部 `rec.have` / `sent` 变更点

- `sent` 赋值：`stream.go:992`（初始化 0）、`:1033`（前缀补发 `sent = n`，仅 `have > 0`，该路径 `rec == nil`）、`:1116`（`writeChunk` 成功写客户端后 `sent += len(b)`）。
- `rec.have` 赋值：`blob_recovery.go:663`（`coldRecovery.append` 中 `r.have += n`）；`coldRecovery` 其他位置只读（`:605`、`:608`、`:674`、`:681`、`:685`、`:714`）。
- `rec.append` 调用点：生产代码仅 `stream.go:1084`（`grep -rn "rec\.append" internal/` 其余匹配为 `blob_recovery_*_test.go` 测试）。
- `rec` 置 `nil`：`stream.go:1096`（append 失败转 hasher）、`:1460`（ExpectSHA 不符）、`:1476`（上游摘要不符）；其他 `failAndDrop` 分支保持 `rec != nil` 但 `rec.failed=true`（`:1090`、`:1425`、`:1436`、`:1446`、`:1494`、`:1505`）。
- 并发：reader goroutine（`stream.go:1264-1289`）只读 `resp.Body`、复制到 64 KiB 缓冲并发送 `upChunk`，不触碰 `sent`/`rec.have`/hasher/RecoverySession；主事件循环是唯一 writer。基线无 probe worker（§0.2）。

### 6.2 路径清单

| # | 路径 | 触发/代码位置 | `rec.have` vs `sent` 结果 | 会话/请求最终行为 | A1 含义 |
|---:|---|---|---|---|---|
| 1 | `writeChunk` 执行窗口 | `stream.go:1084`（append 返回）到 `:1116`（`sent +=`） | `rec.have > sent`（差值 ≤ 当前块 `len(b)` ≤64 KiB），`out.Write` 阻塞期间持续存在 | 窗口内主循环同步阻塞，不处理切换；返回 `nil` 后恢复相等（健康 rec） | 禁止在 `writeChunk` 内/窗口内裁决切换；仅在返回后边界检查 `rec.have == sent`（任务书 §5.1 第 3-4 条） |
| 2 | `rec.append` 数据部分写/写错误 | `cache/recovery.go:820-828` 返回 `(n, err)`；`blob_recovery.go:662-668` 推进 `have += n` 并返回 err；`stream.go:1084-1097` | 旧 `rec.have = old+n`；`sent` 随后在 `out.Write` 成功后到 `old+len(b)` → `rec.have < sent`（`n < len(b)`）；`rec` 被置 `nil`、会话已 `Drop`（`blob_recovery.go:705-706`） | `SnapshotDigestState` 成功则 hasher 补 `b[n:]`，后续块 `stream.go:1079-1081` 走 hasher；最终 `rec==nil`，`recoveryOwned` 仍 true，`stream.go:1486-1492` 以透传 `outcomeOK` 结束、不落缓存 | 必须视为恢复已失败：A1 不得接管；不能只看基线 `recoveryOwned`（§6.4） |
| 3 | `rec.append` 数据短写（`n<len` 且 `err==nil`） | `blob_recovery.go:669-671` 返回 `io.ErrShortWrite`；`stream.go:1084-1097` | 同 #2：`rec.have = old+n < sent = old+len(b)`；`rec=nil`、已 Drop | 同 #2 | 同 #2 |
| 4 | `rec.append` 中 `saveProgress()`/checkpoint 失败（数据已全量写入） | `blob_recovery.go:674-675` → `saveProgress` `:604-626` → `sess.SaveProgress(Async)`（`cache/recovery.go:989-1041`、`:1088-1120`）返回错误（可能来自 `waitProgress/waitAsyncCheckpoint` sticky 错误 `:838-852`、`:1072-1083`） | `rec.have = old+len(b)`；若 `out.Write` 成功则 `sent = old+len(b)` → 数值相等，但 `rec` 被 `failAndDrop` 置 failed、`rec=nil`、已 Drop；若随后 `out.Write` 失败则 `rec.have > sent` | 进入 hasher 故障移交；后续同 #2；恢复记录被删除 | 必须视为恢复/检查点故障：A1 排除（任务书 §4.3、§6.4）；不得因数值相等而接管 |
| 5 | `SnapshotDigestState` 失败（故障移交失败） | `stream.go:1085-1092`：`failAndDrop()` + `abortBlobResponse` + `return serr` | `rec.have = old+n`（`n` 可为部分或完整），`sent` 未推进 → `rec.have > sent` | `rec.failed=true`、会话已 Drop；`abortBlobResponse` 异常终止响应（`abortconn.go:53-62`）；主循环 `:1317-1319` return；defer `release` 跳过 checkpoint 仅 `Release`（`blob_recovery.go:714`） | 请求终止，不得接管 |
| 6 | `out.Write` 返回错误（客户端断开/写失败） | `stream.go:1099-1104` → 主循环 `:1317-1319` return | `rec.have = old+len(b)`（若 append 成功），`sent = old` → `rec.have > sent`；若 `out.Write` 返回 `n>0`，客户端实际收到 `old+n`，但 `sent` 未加 | `outcomeNeutral`；不调用 `abortBlobResponse`；defer `waitReaderDone(2s)`（忽略）→ `finalRec.release()`：`!failed && have>0` 时 `checkpoint()` 按 `rec.have` 落 meta，再 `Release()`（`blob_recovery.go:710-718`） | 请求终止；A1 不得在写失败后继续/接管；`rec.have > sent` 退出态必须被识别 |
| 7 | `out.Write` 返回 `n < len(b)` 且 `err == nil`（短写未报错） | `stream.go:1099` 丢弃 `n`（`_, werr := out.Write(b)`）；`werr==nil` → `:1116` `sent += len(b)` | 表面 `rec.have == sent`，但客户端实际少收 `len(b)-n` 字节；基线无法检测 | 继续流式/可能完成；若最终长度按 `sent` 判定可能误以为完整 | **G0 发现**：任务书 §6.3 要求 `out.Write()` 必须检查 `n == len(b)`，短写按失败处理（`taskbook-R0.1-base.md:330`）；基线未实现，P1/P2 必须补齐。生产 ResponseWriter 是否会短写且 nil 为 `NOT_VERIFIED`；`taskWriter` 仅透传（`tasks.go:357-363`） |
| 8 | `part.Write` 短写/失败（仅 `!recoveryOwned`，`rec == nil`） | `stream.go:1105-1115` | 无 `rec.have`；`sent` 在失败时未推进，成功时加 `len(b)`（同样忽略 `part.Write` 的 `n`） | `werr != nil` → `savePartial()` → return；主循环 return | 非 recovery 路径；A1 不涉及 |
| 9 | 超长预检 `errOverrun` | `stream.go:1071-1074` | 返回前 `rec.have == sent`（不变） | 主循环 `keep=false`、`finished=true`、break（`:1317-1320`、`:1335-1338`）；收尾 `sent != total` → `DropPartial` + `rec.checkpoint()` + `sealed` abort（`:1404-1416`） | 不切换；按 Blob 异常终止 |
| 10 | 写后 `errOverrun` | `stream.go:1117-1120` | 预检保证正常不可达；若触发，`rec.have` 与 `sent` 均加 `len(b)`（相等），但 `sent > total` | 同 #9 收尾失败/abort | 不切换 |
| 11 | 预算耗尽（`exhausted()`）中途 | `stream.go:1328-1334`（写后）、`:1345-1350`（读错误） | 完整 `writeChunk` 边界：健康 rec 时 `rec.have == sent` | 显式 `outcomeNeutral`；`DropPartial`（legacy）；**未** `rec.failAndDrop`；defer `release()` 会 checkpoint `rec.have` 并 `Release()`（恢复状态保留） | 请求终止；A1 不得接管；需按任务书区分预算耗尽为中性 |
| 12 | 预算耗尽（收尾，完整读完） | `stream.go:1419-1430` | `sent == total == rec.have`（完整流） | `outcomeNeutral`；`rec.failAndDrop()`（Drop）+ `DropPartial`；defer `Release` | 不发布缓存 |
| 13 | `WaitAsyncCheckpoint` 失败 | `stream.go:1435-1440` | 已读完：`sent == total == rec.have` | `rec.failAndDrop()`；`outcomeFail`；`abortBlobResponse`；defer `Release`（跳过 checkpoint） | 恢复检查点故障：A1 排除/终止 |
| 14 | `Digest()` 失败 | `stream.go:1442-1450` | `sent == total == rec.have` | `failAndDrop` + `abortBlobResponse` + `Release` | 终止，不发布 |
| 15 | `ExpectSHA` 不符 / 上游摘要不符 / `q.sha` 不符 | `stream.go:1454-1471`、`:1472-1485`、`:1493-1498` | `sent == total == rec.have` | `DropPartial`、`failAndDrop`（部分置 `rec=nil`）、`abortBlobResponse`（`sealed`/recovery 路径）、`outcomeFail`；defer `Release` | 终止，不提交错误缓存；已发客户端字节不可撤回（任务书 §7.2） |
| 16 | 恢复缓存发布失败 | `stream.go:1503-1508` | `sent == total == rec.have` | `rec.failAndDrop()`；直接 return，不 `abortBlobResponse`（注释：已发头，绝不第二响应 `:1507`）；`outcome` 保持 neutral；defer `Release` | 不发布缓存；响应长度已完整发送 |
| 17 | `rec.release()` 最后 checkpoint 失败 | `blob_recovery.go:710-718`（`_ = r.checkpoint()` `:715`） | 内存 `rec.have` 不变；持久化 meta 可能停留在较旧进度 | `sess.Release()` 仍执行；下次 `Load` 以 meta 进度点校验/截断 part（`cache/recovery.go:662-718`） | 持久化偏移可能回退；不影响内存安全边界，但 A1 不得把 checkpoint 失败当健康 |
| 18 | 前缀补发路径 `have > 0` | `stream.go:1026-1038`（`sent = n` `:1033`） | 该路径 `rec == nil`（`rec` 仅 `have == 0` 创建，`stream.go:920`）；无 `rec.have` | `io.Copy(io.MultiWriter(out, hasher), prefix)`；失败 `keepPartial` 返回（`:1028-1031`） | A1 第一版排除 `have > 0`（任务书 §4.3，`:220`） |
| 19 | 非 Blob 换源路径 `writeChunk(first)` | `stream.go:1216`、`:1223`（`onSlow` 内） | `sealed == false` 才可达（`onSlow` 入口 `:1145-1147`）；`rec == nil`（`rec` 仅在 `sealed` 下创建 `:920`） | 非 Blob 原有换源语义，本版不改 | A1 仅 Blob，不涉及 |
| 20 | `recoveryFetchLoop`（跨请求恢复链，独立于 `coldRecovery` 热路径） | `blob_recovery.go:1005-1016` `appendChecked` 先 `progress.append` 再 `:1034` `stream.send`；`send` 忽略 `n`（`:963-971`）；`progress.have` 在 `:1011` 同步 `have`；错误 defer `:998-1002` 尝试 `progress.checkpoint()` | `progress.have` 可大于客户端已收字节：若 `stream.send` 写失败/短写（`send` 忽略 `n`）或 `appendChecked` 成功后发送失败，`progress.have > stream` 已交付；`send` 失败返回错误后 defer checkpoint 可能把 `progress.have` 落 meta（若 checkpoint 成功，包装 `recoveryPendingFailure` `:1000-1002`） | `tryRecovery` 错误路径 `:849-867`：非 pending → `sess.Drop()`；`stream.committed` 则截断连接；pending 保留进度供下次 Load 校验 | A1 第一版明确排除 `tryRecovery()` 路径（任务书 §4.3、§6.5）；但说明同类 `have > client-sent` 语义在基线存在 |

### 6.3 故障移交（hasher handoff）的偏移结论

- `rec.append` 失败后的故障移交（`stream.go:1084-1097`）把本块剩余 `b[rec.have-before:]` 写入普通流 `hasher`（`:1094`），并把 `rec` 置 `nil`；后续块在 `writeChunk` 入口由 `recoveryOwned && rec == nil` 分支写入 `hasher`（`:1079-1081`）。`sess.hasher` 在 `Append` deferred 中已覆盖真实写入的 `p[:n]`（`cache/recovery.go:814-819`），`SnapshotDigestState`/`UnmarshalBinary` 把该状态移交普通 `hasher`（`cache/recovery.go:1231-1238`、`stream.go:1085-1088`）。因此**故障移交后普通流 hasher 覆盖的是实际写盘前缀 + 剩余字节 = 完整客户端字节流**；最终摘要（`stream.go:1431-1453`）仍可验证完整内容，但 RecoverySession 已 `Drop`，不会发布恢复缓存（`stream.go:1486-1492` 仅记 bypass 流量并 `outcomeOK`）。
- 若移交失败（`SnapshotDigestState` 或 `UnmarshalBinary` 出错）：`failAndDrop()` + `abortBlobResponse()` + 返回错误（`stream.go:1089-1092`），`sent` 不推进、`rec.have` 已推进 `n`；响应异常终止，绝不透传伪成功（注释 `:1092`）。

### 6.4 基线 `recoveryOwned` 与任务书运行态定义差异（G0 发现）

- 基线：`recoveryOwned := rec != nil`（`stream.go:966`），是进入流式前的**快照布尔**；此后 `rec.failAndDrop()`（置 `rec.failed=true`，`blob_recovery.go:705`）或 `rec=nil`（`stream.go:1096`、`:1460`、`:1476`）都不会把它改为 false。
- 任务书 §4.2 要求运行态：`recoveryOwned := rec != nil && !rec.failed && !rec.completed`（`taskbook-R0.1-base.md:192`），并在 §6.4 要求 Append/Checkpoint 故障后 `recoveryOwned` 立即失效（`:342`）。
- 因此 A1 实现不得直接复用基线 `recoveryOwned` 布尔判断接管资格；必须使用 `rec != nil && !rec.failed && !rec.completed`（并结合 `rec.have == sent` 安全边界）实时判断。否则会在 `rec.append` 失败、`rec=nil` 后仍认为 `recoveryOwned == true`（此时 `stream.go:1486-1492` 走 bypass 完成路径），错误地允许 A1 逻辑。

---

## 7. G0 门禁相关结论与未验证项

### 7.1 可验证结论（PASS/事实）

1. **`writeChunk` 完整成功返回后 `rec.have == sent`（健康 rec）**：可由基线代码归纳证明（§1.4；`stream.go:920`、`:966`、`:992`、`:1033`、`:1070-1135`；`blob_recovery.go:628-638`、`:660-678`；`cache/recovery.go:795-831`）。**限定**：仅 `rec != nil && !rec.failed && !rec.completed` 且 `out.Write` 完整成功；基线未检查 `out.Write` 返回的 `n`（§2.2、§6.2 #7）。
2. **`writeChunk` 执行中 `rec.have > sent` 窗口存在**：`stream.go:1084` 至 `:1116`，差值 ≤ 64 KiB（§1.5）。
3. **`rec.append` 部分写入语义**：`sess.Append` 返回真实写入 `n` 并同步更新 `hashed += n`（`cache/recovery.go:814-819`、`:820-830`）；`coldRecovery.append` 按 `n` 推进 `have`（`blob_recovery.go:662-665`），`n<len` 返回 `io.ErrShortWrite`（`:669-671`），`saveProgress` 失败可发生在全量写入后（`:674-675`）。`writeChunk` 失败后快照 SHA、补写剩余、`failAndDrop`、`rec=nil`（`stream.go:1084-1097`）。
4. **客户端断开/取消行为**：`out.Write` 错误路径不调用 `abortBlobResponse`、`sent` 不推进、`rec.have` 已推进、defer `release()` 按 `rec.have` checkpoint 后 `Release`（§3.4、§4.1；`stream.go:1099-1104`、`:1317-1319`、`:972-976`；`blob_recovery.go:710-718`）；`ctx.Done` select 路径 `savePartial` 空操作后 return（`stream.go:1372-1378`）。`waitReaderDone` 2 秒超时结果被忽略（`stream.go:974`；`blob_recovery.go:721-731`），不能作为 Release 硬门禁（任务书 G0 硬门禁，`taskbook-R0.1-base.md:427-428`、`:503`）。
5. **`abortBlobResponse` 仅在已发头且真实异常路径调用**：清单见 §4.2 第 4 条；实现 `abortconn.go:53-62`。
6. **ring 方案基线不存在**：全仓 grep 无 `probeOffset`/`handoverOffset`/ring 符号（§0.2）；设计按任务书 §5.4/§8.4 给出（§5，`PROPOSED`）。

### 7.2 NOT_VERIFIED / 需 G0 后续确认

- `NOT_VERIFIED`：生产链路中 `http.ResponseWriter` 及其所有中间件包装是否可能在 `Write` 返回 `n < len(p), err == nil`。基线 `writeChunk` 忽略 `n`（`stream.go:1099`），`taskWriter` 仅透传（`tasks.go:357-363`）；是否可达需在 G5 真实 socket/包装链验证，或 P1 直接改为强制检查 `n == len(b)`（任务书 §6.3 已要求）。
- `NOT_VERIFIED`：基线无 ring buffer / probe buffer 实现，其容量、分配计费、溢出行为、逐字节比较均无运行时代码可测；本文件 §5 为设计契约，待 G1 冻结常量与 P1 实现。
- `NOT_VERIFIED`：`out.Write` 返回错误时底层连接是否必然已断开（handler 正常 return 是否可能让 net/http 把截断响应当正常 EOF 发出）；基线在该路径不调用 `abortBlobResponse`（`stream.go:1317-1319`），需在 G5 用真实 TCP socket 验证；本文件只记录基线代码事实。
- `NOT_VERIFIED`：`waitReaderDone` 超时后 reader 仍阻塞/存活时 `sess.Release()` 的竞态后果（`stream.go:974-975`、`blob_recovery.go:721-731`、`cache/recovery.go:457-480`）；基线代码事实明确超时结果被忽略，实际数据竞态后果需 race/故障注入验证（属任务 A 生命周期范围）。
- `NOT_VERIFIED`：`recoveryFetchLoop` 流式 `stream.send` 短写/失败后 `progress.have > client-sent` 在真实 HTTP 客户端下的精确表现（`blob_recovery.go:963-971`、`:1031-1036`、`:998-1002`）；该路径 A1 第一版排除。

---

## 8. 证据索引（关键行号速查）

| 主题 | 文件:行号 |
|---|---|
| `streamBody` 签名/入口 | `internal/gateway/stream.go:797` |
| 冷恢复创建条件（`sealed`、`have==0`、`pm==nil`、`total>0`） | `internal/gateway/stream.go:920` |
| `rec = newColdRecovery` | `internal/gateway/stream.go:956-957` |
| `recoveryOwned := rec != nil`（快照布尔） | `internal/gateway/stream.go:966` |
| 退出 defer：`waitReaderDone(...,2s)` + `finalRec.release()` | `internal/gateway/stream.go:972-976` |
| `sent := int64(0)` | `internal/gateway/stream.go:992` |
| `savePartial` 在 recoveryOwned 时空操作 | `internal/gateway/stream.go:1008-1013` |
| `part` 仅在 `!recoveryOwned` 创建 | `internal/gateway/stream.go:1040-1057` |
| `writeChunk` 全函数 | `internal/gateway/stream.go:1070-1135` |
| `rec.append` 调用 | `internal/gateway/stream.go:1084` |
| `out.Write(b)`（丢弃 `n`） | `internal/gateway/stream.go:1099` |
| `sent += len(b)` | `internal/gateway/stream.go:1116` |
| `onSlow` Blob `sealed` 直接返回 | `internal/gateway/stream.go:1142-1147` |
| reader 通道容量 4 / 64KiB 缓冲 | `internal/gateway/stream.go:1260`、`:1267` |
| reader goroutine 只读 Body | `internal/gateway/stream.go:1264-1289` |
| 主循环 `writeChunk` + `putBuf` + 判慢 | `internal/gateway/stream.go:1301-1338` |
| 上游断流/客户端取消/`ctx.Done` | `internal/gateway/stream.go:1340-1378` |
| 收尾：WaitAsyncCheckpoint/Digest/ExpectSHA/发布 | `internal/gateway/stream.go:1432-1516` |
| `getBuf`/`putBuf` 64KiB 池 | `internal/gateway/stream.go:2004-2017` |
| `streamWatch.slow` 判慢条件 | `internal/gateway/watch.go:133-160` |
| `coldRecovery` 结构与 `have/failed/completed` | `internal/gateway/blob_recovery.go:580-591` |
| `coldRecovery.append` | `internal/gateway/blob_recovery.go:659-678` |
| `coldRecovery.checkpoint` | `internal/gateway/blob_recovery.go:680-698` |
| `failAndDrop` | `internal/gateway/blob_recovery.go:701-707` |
| `release` | `internal/gateway/blob_recovery.go:710-718` |
| `waitReaderDone` | `internal/gateway/blob_recovery.go:721-731` |
| `recoveryFetchLoop` `appendChecked`/`readBody` | `internal/gateway/blob_recovery.go:1005-1050` |
| `recoveryStream.send`（忽略 `n`） | `internal/gateway/blob_recovery.go:963-971` |
| `RecoverySession.data` / `hasher/hashed` / `stateMu` | `internal/cache/recovery.go:248-285` |
| `Release` | `internal/cache/recovery.go:456-480` |
| `Append` | `internal/cache/recovery.go:794-831` |
| `Checkpoint`/`checkpoint`（FD close/reopen、size/hash 校验） | `internal/cache/recovery.go:980-984`、`:1123-1217` |
| `CheckpointAsync`（独立 FD） | `internal/cache/recovery.go:867-976` |
| `SnapshotDigestState` | `internal/cache/recovery.go:1229-1238` |
| `Publish`（closeData + rename） | `internal/cache/recovery.go:1243-1308` |
| `Load`（锁内重算前缀、截断 part） | `internal/cache/recovery.go:616-746` |
| `Drop`/`Reset` | `internal/cache/recovery.go:1311-1355` |
| `abortBlobResponse` / `abortResponse` | `internal/gateway/abortconn.go:53-62`、`:21-41` |
| `taskWriter.Write` 透传 `n, err` | `internal/gateway/tasks.go:357-363` |
