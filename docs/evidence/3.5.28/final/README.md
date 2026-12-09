# 3.5.28 final / —— 发布件与证据登记

`RELEASE_READY=true`（技术门禁已由未参与实施的独立 Reviewer 对最终代码 SHA 绑定通过）。

本目录**不放任何明文凭据**；push/tag/release/deploy 与生产资源操作不因本目录内容而获得授权。

## 当前有效绑定

| 项 | 值 |
|---|---|
| `FINAL_CODE_SHA` | `c4955334cac0bfce49cd7df3326007815028a7d1` |
| 文档 HEAD（登记时点） | `de0b2aad98ce8bd243c627503500fdc55c93dd82`（其后仅 docs/证据提交，非 docs 差异 0；打包时的最终 HEAD 见包内 `HEAD.txt`） |
| 发布二进制 | `/opt/data/cache/scratch/ml3528-g3-delivery-20261209/bin/mirror-lens-3.5.28-final` → SHA-256 `14894910805e76661108496a65f0eb338806715df1c280006a2a88f5eadafac7` |
| 独立终审 | `ACCEPTED` / `G4_PASS`（`independent-reviews/FINAL-G3G4-REVIEW.md`） |
| `G1_POSTREVIEW` | `ACCEPTED` |
| 81 项终态 | `78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE`（R-10、P2-4、P2-6，均 P2） |
| G5 C 类真实 Registry | `BLOCKED_BY_ENVIRONMENT`（**非** PASS） |

## 关键文件

- `RELEASE-AUTHORIZATION.md` —— 发布授权申请；**§8 为当前有效绑定**，第 1 节为被覆盖的旧时点记录。
- `RELEASE-REBIND.md` —— §26.7 最终 SHA 重绑登记。
- `release-binary-smoke.log` —— 发布二进制 no-op/换址冒烟 22/22 PASS（实施者运行的发布件自检，**不替代**独立 Reviewer 验收）。
- `release-binary-reproducibility.log` —— 从 `FINAL_CODE_SHA` 干净树两次新构建，均与注册二进制 `cmp` 相同。

## 历史状态说明

本目录早前版本曾写 `RELEASE_READY=false`，那是 G1 事后补证独立终审**通过之前**的时点状态。
终审判定 `G1_POSTREVIEW=ACCEPTED` 后已改为 `true`；如需追溯，见
`independent-reviews/REVIEW-G1-POSTREVIEW-FINAL.md` 与 `FINAL-G3G4-REVIEW.md`。

> 注：独立 Reviewer 在终审报告中当场实测的取证构建为 `f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc`，
> 该历史记录不改写。发布二进制 `14894910…` 与之 `.text` 段 SHA-256 完全一致（`27fd07d9…`），
> 差异仅在构建 ID / VCS 元数据段；详见 `RELEASE-REBIND.md`。
