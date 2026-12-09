package discover

import (
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// EP-P2-01：升级后 base_url 写规范 origin，旧库里未写端口的历史行必须仍被认作
// 同一个源；否则每次启动 Seed 都会重复插入同一 Host。
func TestEP_P2_01_SeedIdempotentAcrossLegacyBaseURL(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	host := dockerSeeds[0].host
	canonical := canonicalSourceBaseURL(host)
	if _, err := st.AddSource(store.Source{
		BaseURL: "https://" + host, Name: host, Status: "pending", Enabled: true,
	}); err != nil {
		t.Fatalf("历史行: %v", err)
	}
	countCanonical := func() int {
		srcs, err := st.ListSources()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, s := range srcs {
			if _, _, _, _, o, e := store.NormalizeEndpoint(s.BaseURL); e == nil && o == canonical {
				n++
			}
		}
		return n
	}
	if got := countCanonical(); got != 1 {
		t.Fatalf("fixture: got %d rows want 1", got)
	}
	for i := 0; i < 2; i++ {
		if _, err := Seed(st); err != nil {
			t.Fatalf("Seed #%d: %v", i+1, err)
		}
		if got := countCanonical(); got != 1 {
			t.Fatalf("Seed #%d 重复插入同一 Host: %d 行", i+1, got)
		}
	}
}
