# G4 全量门禁重跑（R0.6 / 候选 4854f72）
- 候选 HEAD：`4854f7206296442d83fed44a5f743ae5ea31b006`
- 任务书：R0.6 `docs/3.5.37-unattended-delivery-taskbook-R0.6.md` SHA-256 `5ae2e17b8685fe4285119e403f991bc8df5631e8a2bdf22e2d22f13d1da336ca`
- 环境：go1.27.3、GOPATH/GOCACHE/GOMODCACHE=g0-*（pkg/mod）、`TMPDIR=/tmp`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`；串行执行。
- 结果：G4-01 gofmt RC=0；G4-02 vet RC=0；G4-03 build RC=0；G4-04 test ./... RC=0；G4-05 race ./... RC=0；G4-06 单轮 258s → 20×258+600=5760≤7200，六包 ×20 RC=0；G4-07 named-count=24、COUNT_OK、DIFF_EMPTY=OK；G4-08 grep 无输出、TestSeamlessSwitchConfigLoad PASS、TestMainWiresSeamlessSwitch PASS（g4-08b-mainwiring.log）；G4-09 版本门 RC=0（3.5.37 唯一）；G4-10 静态二进制 BUILD_RC=0、无 INTERP/DYNAMIC（readelf 核）、`--version` = `mirror-lens 3.5.37 commit=4854f72…`、sha256 `7e33dbed3b44269e75092db8f5d899dbb2e3f1bbcf5e3f95999e0c297ff5dc40`；G4-11 schema/依赖/配置 diff 空。
- 日志均以 `HEAD=4854f72…` 开头，原样保存于本目录。
