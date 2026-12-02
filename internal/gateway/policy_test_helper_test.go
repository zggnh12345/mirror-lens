package gateway

import (
	"net/url"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

// grantTestTarget 模拟测试上游 Endpoint 已持久化 HTTP 授权。
func grantTestTarget(snap v2auth.PolicySnapshot, target *url.URL) (v2auth.PolicySnapshot, error) {
	if target == nil {
		return snap, nil
	}
	ep, err := endpoint.FromURL(target)
	if err != nil {
		return v2auth.PolicySnapshot{}, err
	}
	snap.SourceOrigin = ep
	snap.AllowPlainHTTP = ep.Scheme() == endpoint.HTTP
	return snap, nil
}

// testGatewayPolicy 只给单元测试使用，复刻 11a 的按 Host 查表行为。
// 生产路径必须显式注入 store.NewStorePolicy；Gateway 默认只允许官方直连。
var testGatewayPolicy = v2authtest.New(nil, true)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "gateway.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
