package store

import (
	"errors"
	"testing"
)

// 第二个 Endpoint 失败时，整笔 AddSource 必须回滚，不能留下半建 Node。
func TestAddSourceAdditionalEndpointRollback(t *testing.T) {
	st, _ := newTestStore(t)
	before, err := st.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	base := "http://93.184.216.34:8080"
	_, err = st.AddSource(Source{
		Name: "dual-rollback", BaseURL: base, Status: "pending", Enabled: true,
		CreateInitialEndpoint: true,
		AdditionalEndpoints:   []string{base},
	})
	if !errors.Is(err, ErrEndpointDuplicate) {
		t.Fatalf("重复附加 Endpoint 应返回 ErrEndpointDuplicate，得到 %v", err)
	}
	after, err := st.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("失败后不应留下 Node：before=%d after=%d", len(before), len(after))
	}
}
