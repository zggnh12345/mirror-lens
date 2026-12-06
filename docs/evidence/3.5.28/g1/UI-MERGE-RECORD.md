# 3.5.28 UI §16 正式合并记录

- 日期：2026-12-06
- 所有者选择：正式合并 R0.14 §16 修订稿，不采用书面豁免
- 正式文件：`docs/3.5.28-ui-fixes.md`
- 合并前 Blob：`5ec0224821bc52bf47310414229adf8850e813e7`
- 合并前文件 SHA-256：`6bf1ad710d50a3aa8e9c9f6fe592ee5fb0c16f02ec2781d61460d1196e1b3056`
- 合并后 Blob：`257091837625f3b87cc329ad9373056afcb3a400`
- 合并后文件 SHA-256：`ea0961905ba3aee8083752fa08b2bf4c5975d4cda93759f2f6b1f1943b9b4a77`
- 合并后字节/行数：`66274` / `970`
- 修订来源：`docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md`
- 修订来源 Blob：`e591090f2ded6bdb2c9e51752bfec74a8e1748c0`
- 修订来源文件 SHA-256：`fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878`
- `UI_SPEC_BLOB_SHA`（现行）：`257091837625f3b87cc329ad9373056afcb3a400`
- `UI_EFFECTIVE_SPEC_BLOB_SHA`（现行）：`257091837625f3b87cc329ad9373056afcb3a400`
- `UI_MERGE_OR_WAIVER_STATUS`：`MERGED`
- `UI_WAIVER_REQUIRED_LINES`：不适用（未采用书面豁免）

## 合并内容

1. 用 R0.14 §16 的身份模型替换正式文档 §16 的旧模型：Origin 变化=新 Endpoint ID + 旧 ID 退役；双地址互换=两条旧 ID 退役后新建两条新 ID；不迁移 Realm/健康/探测运行态。
2. 保留正式文档原“删除节点与合并”语义，并只保留其验收项，删除与新身份模型冲突的“单改双/双改双按 id 原地更新”“Realm 按 Endpoint ID 保留”等旧断言。
3. 删除“至少保留一个启用 Endpoint”限制，改为允许零 Endpoint/零 enabled 的不可路由状态，与 EP-009 一致。
4. 写入 EP-002/006/007/008/009/010 的已批准值：Realm 快照来源、BaseURL Realm primary/extra、非默认端口完整 Origin、allow_plain_http 批量新建 0、gen 幂等、Endpoint 级 Realm CRUD、旧 Node 级写入口拒绝。
5. 保留 R0.14 原始修订稿作为历史来源，不修改其 Blob。

## 边界

- 本次只合并规范文档，不实施 UI 页面、不修改前端代码、不运行 UI 验收。
- 正式文件 §16 已无“至少保留一个启用 Endpoint”“地址变化保留原 ID”“双地址互换保留两条旧 ID”旧条款。
- 全文清理范围：除 §16 正文外，同步清理 §17「已确认」、影响文件、验证计划与风险段中按 `id` 原地更新、两行同时改、Realm 保留等旧身份模型表述；`docs/3.5.28-ui-fixes.md` 全文件不再以旧规则作为现行口径。
- 本记录不构成 G1-UI 实施通过；UI 实施仍须 G2 授权和页面级验收。
