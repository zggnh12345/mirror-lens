# G5 runtime-summary (HEAD c9d6e43 runs; see g5-summary OPEN for HEAD drift)

- 120MiB-real-tcp: goroutine 6->9 FD 12->14 HWMdeltaKiB=14172 (before=145228 after=159400) clientBytes=125829120 panics=None
- 185MiB-four-concurrent-real-tcp: goroutine 6->6 FD 12->12 HWMdeltaKiB=56 (before=352496 after=352552) clientBytes=0 panics=None
- post-handover-abort-real-tcp: goroutine 6->6 FD 12->12 HWMdeltaKiB=0 (before=0 after=0) clientBytes=4849664 panics=None
- client-cancel-real-tcp: goroutine 6->6 FD 12->12 HWMdeltaKiB=0 (before=0 after=0) clientBytes=0 panics=None
- truncated-content-length-real-tcp: goroutine 6->6 FD 12->12 HWMdeltaKiB=8 (before=583768 after=583776) clientBytes=1048576 panics=None

Thresholds §7.3: goroutine 2s ±4, FD ±2, RSS peak VmHWM delta ≤64MiB=65536KiB. In-process G5Runtime HWM is /proc/self/status before/after (not independent subprocess fresh-instance) — see OPEN gap.
Note: two cases HWM=0/0 (PostHandoverAbort, ClientCancel do not set HWM fields) => NOT_VERIFIED for RSS there, PASS only goroutine/FD asserted in-code.
