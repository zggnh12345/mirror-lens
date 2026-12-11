G3 — independent reviews of the 3.5.29 FakeIP work.

Design level (frozen before implementation):
- g1/TASKBOOK-R3.md, TASKBOOK-R4.md, REVIEW-R4-A.md, REVIEW-R4-B.md
  Both reviewers returned PASS on the R4 contract (design only, not release).

Implementation level (this candidate, code digest
1654fc48fad14d528715f06fb22eacfd417869d9f2282cf92d76f58973e40482):
- review-final-a/REVIEW-FINAL-A.md — egress/SSRF audit: VERDICT=PASS,
  RELEASE_READY=true, 5/5 historical findings closed (production seams,
  ghapi guard/allowlist/token scope, FakeIP precision, SNI isolation,
  escape-hatch accessors), plus 2 low-severity notes (F-06 loopback
  admission is test-only and blocked by the Guard dial layer in production;
  F-07 v2auth nil-client fallback is unreachable from production call sites).
- review-final-b/REVIEW.md — config/API/UI/evidence audit: findings P-01..P-09
  (evidence attribution and manifest formatting) closed in this tree; see
  g4/README.txt, g2/test-manifest.tsv, g5-controlled/, g6/ and SHA256SUMS.

Earlier candidates: fc95ceff (CHANGES_REQUIRED: ghapi guard, privClient,
PTransport fallback, missing test-manifest) and 3a83f00c/a9aae269 (evidence
attribution gaps) were superseded by this tree; their findings are the ones
closed above.
