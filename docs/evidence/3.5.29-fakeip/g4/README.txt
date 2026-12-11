G4 gate results for candidate tree a9aae269e8568337613c04e0571b21cfee05f384c1957ae078ffe8c38dd61963
(Go 1.27.3, GOTOOLCHAIN=local, GOPATH/GOCACHE under scratch).

PASS:
- gofmt2.json     gofmt -l . → empty, exit 0
- build.json      go build ./... exit 0
- vet.json        go vet ./... exit 0
- versioncheck    scripts/check-version.sh --ref-type tag --tag v3.5.29 exit 0
- build-bin.json  reproducible binary built with -trimpath and version ldflags
- docker-build    image mirror-lens:resume3-a9aae269 built from this tree, exit 0
- test1-retry     go test ./... -count=1 -timeout=40m exit 0
- race1           go test -race ./... -count=1 -timeout=60m exit 0
- count20         go test ./... -count=20 -timeout=120m exit 0 (07:30:21→08:10:22)

FLAKE (not a product defect, evidence kept for transparency):
- test1-flake.json / flake-stdout.log — the first -count=1 run failed only on
  TestReplicaRaceSlowCandidatesStillConfirm with replica_test.go:343
  "竞速尾延迟过高: 1.032320444s" (assertion is >1s). That run overlapped the
  previous candidate's -count=20 suite, i.e. the box was CPU-saturated.
  Re-verified without contention: the single test passed 5/5 consecutive runs,
  the whole internal/gateway package passed (141s), then test1-retry, race1 and
  count20 all passed on this exact tree. No assertion or production code changed.
