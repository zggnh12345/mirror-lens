# 3.5.36 G0 只读取证 · 公共简报

- 目标版本：3.5.36（基线 3.5.35）
- 代码仓库（干净 worktree）：`/opt/data/cache/scratch/ml-3.5.36/repo`，分支 `feat/3.5.36-blob-handover`，基线 commit `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`
- 基线任务书草案（只读参考）：`/opt/data/cache/scratch/ml-3.5.36/taskbook-R0.1-base.md`
- Go 工具链：`/opt/data/cache/scratch/toolchain/go/bin/go`（go1.27.3）
- 输出目录：`/opt/data/cache/scratch/ml-3.5.36/g0/`

## 铁律

1. **只读**：不得修改 `/opt/data/cache/scratch/ml-3.5.36/repo` 里任何文件，不得 git commit/push，不得改生产配置/数据库/容器。
2. 每个结论必须给出 `文件:行号` 或命令输出；行号必须来自实际 `read_file`/`grep -n` 结果，不得凭记忆。
3. 不确定或无法验证的写 `NOT_VERIFIED` 并说明原因；不得编造。
4. 不访问生产源站/生产数据库/生产容器，不外发网络请求。
5. 输出 Markdown，结构清晰，每节标注证据来源。
6. 用 `write_file` 落盘到指定路径，最后返回简短摘要（文件路径 + 关键结论）。
