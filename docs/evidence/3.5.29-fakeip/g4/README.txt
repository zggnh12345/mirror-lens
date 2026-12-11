G4 — gate results for this release.

Code digest (all files except docs/evidence):
1654fc48fad14d528715f06fb22eacfd417869d9f2282cf92d76f58973e40482
Sealed tree the gates executed in:
51b5c300ce8c5e47566dd46782d2da96214bffebf0d71b0752ae048e8225dfdb (1932 entries)
Toolchain: go1.27.3 linux/amd64, GOTOOLCHAIN=local.

PASS (all exit_code 0, each JSON records argv/cwd/tree/start/end/sha256 of logs):
- gofmt.json        gofmt -l . → empty output
- build.json        go build ./...
- vet.json          go vet ./...
- versioncheck.json scripts/check-version.sh --ref-type tag --tag v3.5.29
- build-bin.json    -trimpath build with version ldflags
                    binary sha256 181823f6dd28037876c0191a533983322cf3224a8382570cd354bc5fe681a5c5
                    --version → mirror-lens 3.5.29 commit=51b5c300… built=2026-12-11T08:35:00+08:00
- docker-build.json image mirror-lens:resume5-51b5c300
                    id sha256:55430903de063ad504b12c211849d0e184e1710b66a5b862b55bba3d21f8d514
                    labels version=3.5.29 revision=51b5c300…
                    container /healthz → {"busy":true,"ok":true,...}; --version inside image matches
- test1.json        go test ./... -count=1 -timeout=40m        08:26:39 → 08:28:42
- race1.json        go test -race ./... -count=1 -timeout=60m
- count20.json      go test ./... -count=20 -timeout=120m      (20 iterations, ~40 min)

Flake history (kept for transparency, not a product defect): on an earlier tree
one -count=1 run failed only TestReplicaRaceSlowCandidatesStillConfirm
(replica_test.go:343, tail latency 1.032s vs a >1s assertion) while the box was
saturated by a parallel -count=20 run. Re-verified without contention: single
test 5/5, whole gateway package, then test1/race1/count20 on that tree. No
assertion or production code was changed. See test1-flake.json / flake-stdout.log
(the log referenced the earlier tree a9aae269 and is kept as history).

The gates ran in sealed tree 51b5c300…; the published tree differs from it only
under docs/evidence (this directory plus refreshed SHA256SUMS). The code digest
above is identical in both, which is the attribution key for these results.
