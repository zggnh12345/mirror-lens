package api

import (
	"errors"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// G0-REALM-P1-08：任务书 §3.8.8 的 8 个稳定错误码必须可从 handler 返回，
// 客户端不得依赖人类可读文本分支。
func TestG0_REALM_P1_08_StableRealmErrorCodes(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		code   string
		status int
	}{
		{"endpoint missing", store.ErrEndpointNotFound, "realm_endpoint_not_found", 404},
		{"source missing", store.ErrSourceNotFound, "realm_endpoint_not_found", 404},
		{"endpoint retired", store.ErrRealmEndpointRetired, "realm_endpoint_retired", 409},
		{"host not in caps", store.ErrHostCapsNotFound, "realm_host_not_in_caps", 400},
		{"policy row missing", v2auth.ErrPolicyMissing, "realm_policy_not_found", 404},
		{"policy missing sentinel", store.ErrRealmPolicyMissing, "realm_policy_not_found", 404},
		{"gen conflict", store.ErrRealmPolicyGenConflict, "realm_policy_gen_conflict", 409},
		{"put create conflict", store.ErrRealmPolicyExists, "realm_policy_gen_conflict", 409},
		{"preferred conflict", store.ErrRealmPreferredConflict, "realm_preferred_conflict", 500},
		{"invalid realm", store.ErrEndpointInvalid, "realm_invalid", 400},
		{"unknown", errors.New("boom"), "realm_invalid", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := realmPolicyErrCode(tc.err); got != tc.code {
				t.Fatalf("code: got %q want %q", got, tc.code)
			}
			if got := realmPolicyErrStatus(tc.err); got != tc.status {
				t.Fatalf("status: got %d want %d", got, tc.status)
			}
		})
	}
}
