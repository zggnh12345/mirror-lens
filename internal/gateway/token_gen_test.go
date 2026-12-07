package gateway

import (
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func TestTOKEN_GEN_KeyIncludesGuardTransportGen(t *testing.T) {
	p := v2auth.PolicySnapshot{SourceID: 1, EndpointID: 2, EndpointGen: 3, LogicalHost: "quay.io", CredGen: 4, PolicyGen: 5}
	a := tokenCacheKeyWithGen(p, "https://quay.io", "quay.io", "repo:library/x:pull", 1, 1)
	b := tokenCacheKeyWithGen(p, "https://quay.io", "quay.io", "repo:library/x:pull", 1, 2)
	c := tokenCacheKeyWithGen(p, "https://quay.io", "quay.io", "repo:library/x:pull", 2, 1)
	if a == b {
		t.Fatal("transport gen 变化必须产生不同 token key")
	}
	if a == c {
		t.Fatal("guard gen 变化必须产生不同 token key")
	}
	if a != tokenCacheKeyWithGen(p, "https://quay.io", "quay.io", "repo:library/x:pull", 1, 1) {
		t.Fatal("同代 key 必须相等")
	}
}
