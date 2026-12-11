G5 E3 — real-host curl against FakeIP-resolved upstreams.
Log: curl.log (3 rounds per family). Result: IPv4 remote 198.18.0.133 and
IPv6 remote fc00::8b, HTTP 200 on every round.
PRODUCT.txt records the product-level smoke (off/on instances, /healthz and
/v2/ 200; unauthenticated manifest path 403 from the default admin gate).
