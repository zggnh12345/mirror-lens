# G8 清理记录（§13.2）

generated_at=2026-12-10T06:05:23+08:00
executor=implementation agent (gap-closing pass, 2026-12-10)
code_sha=c4955334cac0bfce49cd7df3326007815028a7d1
document_head_at_start=edbd05b64bab0cf8652497507af833fa66f9223f

## basis

任务书 §13.2 G8 清理：清理临时 worktree、测试容器、临时 Resolver/Canary、脚本、调试文件和未使用凭据；不得删除已归档证据、最终任务书、UI 专项设计、决策登记、回归测试、最终交付报告；记录清理前后工作树、分支、容器和进程状态。

## archived_before_delete

临时 harness/脚本在删除 scratch 副本前已归档到 `docs/evidence/3.5.28/final/gapclose-scripts/`：

| 文件 | SHA-256 |
|---|---|
| `ev.py.txt` | `8d04f06b5ba545923408c3fa61c2aa3233ed41cd4f66ff71f372fc8060670b18` |
| `run_g4diff.py.txt` | `2572c2df637bd80e03be3608782e89d0089d78402cc83e86cf8356ea606e83a5` |
| `fix_ws.py.txt` | `7c6d7ce32b6869827cd61e8966b1a225b5effcf0766d1b262c801ae1e8a9e0e6` |
| `write_g6_evidence.py.txt` | `e853a86e6ac1aae483bdd1b7dccd901d2e343defc4edf543a0c7211861c5dc7b` |
| `write_g7.py.txt` | `77f6f8b602963cac6ed20232a87284b32fc1e5d9111d8d64945772dc2d4f46da` |
| `write_g5c.py.txt` | `9591efbe017696a4b2309bd3e78eb9b2d98e9b81687febe2088c8f89728d6742` |
| `g6_ui_timing.py.txt` | `b3d8a57a25d7c426a32622fe787aad01e143f4275a7ded0d46b6408ec201074d` |
| `g5c_attempt.py.txt` | `93938feb4d34b1684b4439e2866b27fbcc08b79d7211a5a1c76a183472e2c0d7` |
| `g6_3528_gapclose_test.go.txt` | `df5813c8ab75f188717df95e693207c48167eeccee7a861fd586df4a44faf743` |
| `archive_compat.py.txt` | `736c0041a7bc2d5decb2e86d9355768286148a5fea36133c94484d77ace8cf9c` |
| `g5c-attempt.txt` | `b11113c07dae1c1e3fbcd53aea30b99fddf815ae303033b3467e6de855c63e4c` |
| `g6-raw.txt` | `c68f9b052bcb08a6ab2e84c6d491197900924d448c4209ca0fa02f32fde400c7` |
| `g6-ui-raw.txt` | `bc95047a9ad9dcb02855fe89c4ab025f556cd0799125cc6b079b5bd2f52a88d4` |
| `gapclose-config.yaml.txt` | `1bf7372a87472fd3543c4443b22c03dccedd2281fd2afba9bff82a94ad4e2068` |
| `g5c-config.yaml.txt` | `fb482d768d53fa78721cad89a5b64f84c068943ca0685297167565e255da404e` |
| `run_g8.py.txt` | `feeefbcf1558e13d06ce6453d27113589e840b027cb851ad6ac88563d364d6d1` |

## removed

- git worktree：/opt/data/cache/scratch/ml3528-g6-gapclose-20261210（含 G6 临时 harness，已先归档）
- 脚本目录：/opt/data/cache/scratch/ml3528-gapclose-20261210（已先归档）
- 临时数据：/tmp/ml-g6-ui-18752、/tmp/ml-g6-browser-18754/18755/18756、g5c-data
- 过期包：mirror-lens-3.5.28-release-auth-20261209-final.tar.gz、mirror-lens-3.5.28-release-auth-20261209.tar.gz
- 旧脚本：package_release_auth.py、package_release_auth_final.py
- scratch 过期副本：ml3528-g3-delivery-20261209/RELEASE-AUTHORIZATION.md、g5c-config.yaml
- 凭据：本轮未生成/未使用任何长期凭据；setup 口令为随机一次性值，随临时数据目录删除。

## retained

保留（非临时）：docs/ 下全部已归档证据、冻结任务书、UI §16 合并规范、DECISION-REGISTER.md、回归测试、最终发布包 mirror-lens-3.5.28-release-auth-final.tar.gz、发布二进制与其包含的历史构建取证二进制。未使用 docker 容器做本轮验收，故无测试容器需清理。

## before_state

worktree=/opt/data/cache/scratch/ml8                                 7a3985c [main]
/opt/data/cache/scratch/ml3528-delivery-candidate-20261209  20eaff6 [local/3.5.28-delivery-candidate-20261209]
/opt/data/cache/scratch/ml3528-delivery-candidate-r2        8ed1440 [local/3.5.28-delivery-candidate-r2]
/opt/data/cache/scratch/ml3528-g0-baseline                  a5be2d4 (detached HEAD)
/opt/data/cache/scratch/ml3528-g6-gapclose-20261210         c495533 (detached HEAD)
/opt/data/cache/scratch/rv/g6-base                          7a3985c (detached HEAD)
/opt/data/cache/scratch/rv/mig-inplace-wt                   70ba900 [feat/3.5.27-migrate-inplace]
porcelain=M docs/3.5.28-acceptance.md
?? docs/evidence/3.5.28/final/gapclose-scripts/
branches=3.5.24-doc-review
  3.5.24-impl
  3.5.25
  3.5.25-fix
  3.5.28
  3.5.29
  3.5.7/b-layer-cleanup
  backup/3.5.17-before-p2-cleanup-60677cd
  debug/326-consensus-diag
  docs/3.5.10-source-realm-design
  docs/3.5.22-perf-acceptance
  docs/3.5.27-g1-planning
  docs/3.5.27-review-evidence
  docs/3.5.27-unattended-delivery
  docs/desensitize-all
  feat/3.0-lease
  feat/3.5.1-p1-1
  feat/3.5.11a
  feat/3.5.12
  feat/3.5.17-unified-framework
  feat/3.5.18
  feat/3.5.2-a1a2
  feat/3.5.26-maintenance-fix
  feat/3.5.27-impl
+ feat/3.5.27-migrate-inplace
  feat/3.5.28-g2
  feat/3.5.28-g2-local-r30
  feat/3.5.3-phase-b
  feat/3.5.4-converge
  feat/3.5.8-registry-phase1
  feat/3.5.9-registry-switches
  fix/attempt-cancel
  fix/lease-body
  fix/lease-gen
  g1-work-a
  g1-work-b
  g1-work-c
  impl-a1
  impl-a2
  impl-a3
  impl-a4
+ local/3.5.28-delivery-candidate-20261209
* local/3.5.28-delivery-candidate-r2
+ main
  p2-7-ghcr-rawpath
  r2320-doc
  release/3.5.12
  release/3.5.14
  ui-final
ports=18746:closed, 18747:closed, 18748:closed, 18752:closed, 18754:closed, 18760:closed
process=(no mirror-lens process)

## after_state

worktree=/opt/data/cache/scratch/ml8                                 7a3985c [main]
/opt/data/cache/scratch/ml3528-delivery-candidate-20261209  20eaff6 [local/3.5.28-delivery-candidate-20261209]
/opt/data/cache/scratch/ml3528-delivery-candidate-r2        8ed1440 [local/3.5.28-delivery-candidate-r2]
/opt/data/cache/scratch/ml3528-g0-baseline                  a5be2d4 (detached HEAD)
/opt/data/cache/scratch/rv/g6-base                          7a3985c (detached HEAD)
/opt/data/cache/scratch/rv/mig-inplace-wt                   70ba900 [feat/3.5.27-migrate-inplace]
porcelain=M docs/3.5.28-acceptance.md
?? docs/evidence/3.5.28/final/gapclose-scripts/
branches=3.5.24-doc-review
  3.5.24-impl
  3.5.25
  3.5.25-fix
  3.5.28
  3.5.29
  3.5.7/b-layer-cleanup
  backup/3.5.17-before-p2-cleanup-60677cd
  debug/326-consensus-diag
  docs/3.5.10-source-realm-design
  docs/3.5.22-perf-acceptance
  docs/3.5.27-g1-planning
  docs/3.5.27-review-evidence
  docs/3.5.27-unattended-delivery
  docs/desensitize-all
  feat/3.0-lease
  feat/3.5.1-p1-1
  feat/3.5.11a
  feat/3.5.12
  feat/3.5.17-unified-framework
  feat/3.5.18
  feat/3.5.2-a1a2
  feat/3.5.26-maintenance-fix
  feat/3.5.27-impl
+ feat/3.5.27-migrate-inplace
  feat/3.5.28-g2
  feat/3.5.28-g2-local-r30
  feat/3.5.3-phase-b
  feat/3.5.4-converge
  feat/3.5.8-registry-phase1
  feat/3.5.9-registry-switches
  fix/attempt-cancel
  fix/lease-body
  fix/lease-gen
  g1-work-a
  g1-work-b
  g1-work-c
  impl-a1
  impl-a2
  impl-a3
  impl-a4
+ local/3.5.28-delivery-candidate-20261209
* local/3.5.28-delivery-candidate-r2
+ main
  p2-7-ghcr-rawpath
  r2320-doc
  release/3.5.12
  release/3.5.14
  ui-final
ports=18746:closed, 18747:closed, 18748:closed, 18752:closed, 18754:closed, 18760:closed
process=(no mirror-lens process)

## conclusion

G8_CLEANUP=PASS：临时 worktree/脚本/数据/过期包均已清理；清理前后工作树、分支、端口、进程状态已记录；无镜像进程残留，无未使用凭据留存；归档证据与冻结件未被删除。

## evidence_identity

log_path=docs/evidence/3.5.28/final/G8-CLEANUP-RECORD.md
log_sha256_before_self_hash=9be15bcbe33616c07729dbf31a2ac21e586e6e5e1a07c97cf6ddc35384dd3d97

## errata_20261210

独立终审 `FINAL-GAPCLOSE-REVIEW.md` 发现 `c495533..HEAD` 的扩展范围 `git diff --check` 为 rc=2：本记录归档的 `gapclose-scripts/g5c-attempt.txt` 末尾多一空行。已删除该空行，文件 SHA-256 由上表原登记 `9b834a63c3e8a1fd21a8ae753a1753e38f736e817463947e5700df6bd9a5686d` 更正为 `b11113c07dae1c1e3fbcd53aea30b99fddf815ae303033b3467e6de855c63e4c`（上表已更新）。正文 G5-C 报告中引用的原始尝试文本保留原样，属引用快照，不作为该文件字节身份。更正后 `git diff --check c4955334cac0bfce49cd7df3326007815028a7d1..HEAD` rc=0。本更正仅删空行，不改变任何证据语义或产品代码。

