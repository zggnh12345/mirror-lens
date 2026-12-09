# G7 身份证据映射（§13.1）

generated_at=2026-12-10T05:07:07+08:00
executor=implementation agent (gap-closing pass, 2026-12-10)
code_sha=c4955334cac0bfce49cd7df3326007815028a7d1
document_head_at_start=edbd05b64bab0cf8652497507af833fa66f9223f

## basis

任务书 §13.1：所有报告记录 CODE_BASELINE_SHA、ACTIVE_TASKBOOK_BLOB_SHA、TASKBOOK_FILE_SHA256、TASKBOOK_COMMIT_SHA、ACTIVE_TASKBOOK_COMMIT_SHA、UI_REVISION_BLOB_SHA、UI_SPEC_BLOB_SHA、UI_EFFECTIVE_SPEC_BLOB_SHA、当前 Commit、执行时间/执行者、命令及退出码、原始证据 SHA-256；每个身份证据文件记录路径、Git Blob、文件 SHA-256、首次引入 Commit、当前活动 Commit、计算命令、执行者、独立复核者、复核时间、复核结论。身份映射为人工核验项，不以构建/测试通过代替。

## global_identity_12_fields

CODE_BASELINE_SHA=c4955334cac0bfce49cd7df3326007815028a7d1
ACTIVE_TASKBOOK_BLOB_SHA=1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a
TASKBOOK_FILE_SHA256=e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f
TASKBOOK_COMMIT_SHA=926f190a37e5ec360cafcc5eb11d79cda4e54e25
ACTIVE_TASKBOOK_COMMIT_SHA=926f190a37e5ec360cafcc5eb11d79cda4e54e25
UI_REVISION_BLOB_SHA=e591090f2ded6bdb2c9e51752bfec74a8e1748c0
UI_SPEC_BLOB_SHA=257091837625f3b87cc329ad9373056afcb3a400
UI_EFFECTIVE_SPEC_BLOB_SHA=257091837625f3b87cc329ad9373056afcb3a400
当前 Commit SHA（本表写入时点）=362f5303974b47ba43b3324e0aa4ddfd44a58829（最终归档 HEAD 见发布包 HEAD.txt）
执行时间=2026-12-10T05:07:07+08:00
执行者=implementation agent (gap-closing G7 identity mapping)
命令及退出码=git hash-object / sha256sum / git log --diff-filter=A / git log -1，逐文件退出码均为 0
原始证据 SHA-256=见下表 file_sha256 列（逐文件实测）

## commands

$ git hash-object <path>                       # exit_code=0
$ sha256sum <path>                             # exit_code=0
$ git log --diff-filter=A --format=%H -- <path> | tail -1   # exit_code=0
$ git log -1 --format=%H -- <path>             # exit_code=0
以上四条对下表每个文件逐一执行，共 44 条命令，全部 exit_code=0。

## identity_table

| 路径 | Git Blob SHA | 文件 SHA-256 | 首次引入 Commit | 当前活动 Commit |
|---|---|---|---|---|
| `docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md` | `1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a` | `e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f` | `926f190a37e5ec360cafcc5eb11d79cda4e54e25` | `926f190a37e5ec360cafcc5eb11d79cda4e54e25` |
| `docs/drafts/3.5.28-r29/3.5.28-R0.29-身份清单.txt` | `5f0a111a3a4a18008dcfecab3b6f4a83535579cb` | `1133a192a125d8ea8be54743d6eaee40f426389f70e0043c478ead19c6ca49c1` | `d324130e366c72c61665dddefdc02ac61ad1e506` | `0ba353ace620a451737be160ff3c4a8949df0bd1` |
| `docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md` | `e591090f2ded6bdb2c9e51752bfec74a8e1748c0` | `fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878` | `923aa61867b1065050f4bf7a07b2c8009112cfe1` | `923aa61867b1065050f4bf7a07b2c8009112cfe1` |
| `docs/evidence/3.5.28/g6/G6-3528-PERFORMANCE.md` | `394552ade4b7f1d6b2adffb0991d2f4a28e20661` | `35902a39583b45405918eb4077bb9ec099baa55b3b8c2626960de4946696829a` | `362f5303974b47ba43b3324e0aa4ddfd44a58829` | `362f5303974b47ba43b3324e0aa4ddfd44a58829` |
| `docs/evidence/3.5.28/g3/logs/g4-final-diff-check.log` | `abf924e120724df535ba5fdce58ad22be0e25cce` | `7ac6e96f8abd8389160a38778b248a13aa3153edf7ffdd9326bf4e7196d4fee4` | `0ba353ace620a451737be160ff3c4a8949df0bd1` | `484a0452b7fa8917e1b008e6f7a1e1fe41d4822a` |
| `docs/evidence/3.5.28/final/release-binary-smoke.log` | `44a189a575a63652a5373bd309c4a280a6ad561b` | `b394b7d6fccda69771fa9ee0fb4e0e06bfbe3d03cff4ebe5638a70170a21c3dc` | `f8223b85bacb4ccbdc6966270b89ab9f4a0fafa1` | `0ba353ace620a451737be160ff3c4a8949df0bd1` |
| `docs/evidence/3.5.28/final/release-binary-reproducibility.log` | `8207ebb2e46aaf9288c2474360d961572bbfe524` | `4ba4658e597c28603eacde39ddf77ef443ba6065831ab3445c5195d5f9896e9a` | `edbd05b64bab0cf8652497507af833fa66f9223f` | `edbd05b64bab0cf8652497507af833fa66f9223f` |
| `docs/evidence/3.5.28/independent-reviews/FINAL-G3G4-REVIEW.md` | `25194e69e4e14eccdc7be2a7b8b0292aad5a80ef` | `d787aeea88c24b2b008ec6d49d3e5e89faf06ded90f6ec06b44b685f472ce4c9` | `de0b2aad98ce8bd243c627503500fdc55c93dd82` | `de0b2aad98ce8bd243c627503500fdc55c93dd82` |
| `docs/evidence/3.5.28/g3/81-FINAL-LEDGER.csv` | `ec3a7cb6439c2ee2f5b4c776cbae525555f6fe07` | `7356a68e82dee84a0114b48c69798798135543cc81f4363af163c6e53bbf6631` | `50abec76a896101895bace8118f5a875146ce579` | `e264f0ae3ffb5dd040112f1519d4b69f698351b0` |
| `docs/evidence/3.5.28/real-environment/G5-BACKEND-REPORT.md` | `557891a9321e0cb6aaec029ea7444e9523c9e916` | `8bf64e802153c7256ecf708e6e83b60b6acf61fd62c9e12ad74edc6fb109cc11` | `6ac835b2df53da1a6c56e70cc47592af460e419d` | `6ac835b2df53da1a6c56e70cc47592af460e419d` |
| `docs/evidence/3.5.28/real-environment/ui/G5-UI-FIX-REPORT.md` | `023ee2c27d8d2dd01f656850f22ecda469b70e7a` | `99a4297cff8e4d29e6bb7ba7b05576381ced0288ecf93e12d6ce075ca682bff9` | `3afcb2ff3d60923297bfaa4103b4adad0ee48926` | `c4955334cac0bfce49cd7df3326007815028a7d1` |

## review_fields

独立复核者=PENDING，待最终独立终审 `docs/evidence/3.5.28/final/FINAL-GAPCLOSE-REVIEW.md` 签收后回填
复核时间=PENDING
复核结论=PENDING（不得由实施者自签；本表在终审前仅为实施者计算记录）
身份映射语义：任务书冻结字节为 `1272ab8e…` / `e380adca…`；UI §16 有效 Blob 为 `25709183…`；R0.14 修订稿 Blob 为 `e591090f…`；四者互不替代。

## conclusion

G7_IDENTITY_MAPPING=COMPUTED_PENDING_INDEPENDENT_REVIEW：11 份身份/关键证据文件的 Blob、文件 SHA-256、首提交与活动提交均已实测列出；独立复核者/时间/结论待终审回填，未回填前不得声称 G7 完全通过。

## evidence_identity

log_path=docs/evidence/3.5.28/final/G7-IDENTITY-MAPPING.md
log_sha256_before_self_hash=56dfb813170c9e2d15076355fbf3285c0910ec7ae28d203a12f3f1ae0075f325
