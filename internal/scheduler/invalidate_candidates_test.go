package scheduler

import (
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 运行期缓存失效（探测/统计写回）只清候选缓存，不得推进配置代次，
// 否则在途请求的候选链会被判过期并在重选里反复重建。
func TestProbeCacheInvalidateKeepsConfigEpochValid(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	s := New(st, Config{Enabled: true, ListTTL: 60e9})
	if got := s.Candidates("docker"); len(got) != 0 {
		t.Fatalf("空库不该有候选，得到 %+v", got)
	}
	epoch := s.Epoch()

	if _, err := st.AddSource(store.Source{
		Name: "new", BaseURL: "https://new.example", Status: "usable",
		Enabled: true, DockerCap: store.CapYes,
	}); err != nil {
		t.Fatal(err)
	}
	s.InvalidateCandidates()
	if got := s.Candidates("docker"); len(got) != 1 {
		t.Fatalf("清缓存后应立即看到新源，得到 %+v", got)
	}
	if got := s.Epoch(); got != epoch {
		t.Fatalf("运行期缓存失效不得推进配置代次: before=%d after=%d", epoch, got)
	}
	if !s.EpochValid(epoch) {
		t.Fatal("运行期缓存失效后在途请求的代次仍应有效")
	}
}

// 配置写口必须推进代次，在途请求随后可感知并重选。
func TestConfigWriteBumpsEpochAndInvalidatesInflight(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	s := New(st, Config{Enabled: true, ListTTL: 60e9})
	epoch := s.Epoch()
	s.Invalidate()
	if got := s.Epoch(); got <= epoch {
		t.Fatalf("配置写口应推进代次: before=%d after=%d", epoch, got)
	}
	if s.EpochValid(epoch) {
		t.Fatal("配置写口后旧代次必须失效")
	}
}

// 候选全空时仍返回空集，不凭空伪造候选；缓存失效不改变代次有效性。
func TestEmptySchedulerCandidatesDoNotFabricate(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, Config{Enabled: true})
	if got := s.Candidates("docker"); len(got) != 0 {
		t.Fatalf("空库不得产出候选: %+v", got)
	}
	epoch := s.Epoch()
	s.InvalidateCandidates()
	if !s.EpochValid(epoch) {
		t.Fatal("缓存失效后在途代次仍应有效")
	}
	if got := s.CandidatesN("docker", 5); len(got) != 0 {
		t.Fatalf("空库 CandidatesN 不得产出候选: %+v", got)
	}
}
