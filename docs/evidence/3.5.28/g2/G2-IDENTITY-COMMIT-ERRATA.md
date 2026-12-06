# R0.28 身份清单提交说明补记（不改写历史）

独立复核线 B 发现：阶段二提交 `7c13c3e158cac0760db201b5e26fff63a2a46482` 的提交说明只有主题 `docs(3.5.28): add R0.28 identity manifest`，未写入任务书 §1.2:251 要求的清单自身最终 SHA-256。

- 清单文件：`docs/drafts/3.5.28-r28/3.5.28-R0.28-身份清单.txt`
- 最终 SHA-256：`49afaa278eaaa9f88c30939748853dcb1429c44438b5fd97740e732d038aa4d1`
- Git blob：`8ec4c537a83c8e2590ebe73b5cf8780d2b39ce1e`
- 阶段二提交：`7c13c3e158cac0760db201b5e26fff63a2a46482`
- 任务书提交：`4e4441ae975ab2d0efd7a96a6c757664f64d31c9`

处置：不重写、不 amend、不 cherry-pick 替换历史提交；以本文件补记该 SHA-256，并把原缺陷保留在 `REVIEW-G1-B.md` 中。该补记不等于把历史提交改成合规，也不关闭任何 finding。
