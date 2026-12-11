package metrics

import (
	"fmt"
	"strings"
	"testing"
)

func TestTokenCacheMetrics(t *testing.T) {
	setup(t)
	// Auth counters are process-wide and intentionally survive Enable/Disable.
	// Assert this invocation's exact increments, including under go test -count=N.
	hitsBefore := tokenCacheHits.Load()
	missesBefore := tokenCacheMisses.Load()
	evictedBefore := tokenCacheEvicted.Load()
	TokenCacheCapacity(1024)
	TokenCacheEntries(3)
	TokenCacheHit()
	TokenCacheHit()
	TokenCacheMiss()
	TokenCacheEvicted(2)

	out := string(Get().render())
	for _, want := range []string{
		fmt.Sprintf("mirrorlens_auth_cache_hits_total %d\n", hitsBefore+2),
		fmt.Sprintf("mirrorlens_auth_cache_misses_total %d\n", missesBefore+1),
		fmt.Sprintf("mirrorlens_auth_cache_evictions_total %d\n", evictedBefore+2),
		"mirrorlens_auth_cache_entries 3\n",
		"mirrorlens_auth_cache_capacity 1024\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少 %q:\n%s", want, out)
		}
	}
}
