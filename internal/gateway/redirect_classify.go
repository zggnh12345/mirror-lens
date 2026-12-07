package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/redirecttrust"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// RedirectTarget 是一次重定向跳的权威分类结果。
// HasSnapshot 为 true 时 Snapshot 是该跳唯一可用的认证策略。
type RedirectTarget struct {
	Class       v2auth.RedirectTargetClass
	EndpointID  int64
	Snapshot    v2auth.PolicySnapshot
	HasSnapshot bool
	Basis       v2auth.RedirectTargetBasis
	// TrustPattern 是命中的 allowlist 条目，只用于审计日志；不得当作身份。
	TrustPattern string
}

var (
	ErrRedirectTargetDisabled  = errors.New("redirect_target_disabled")
	ErrRedirectTargetRetired   = errors.New("redirect_target_retired")
	ErrRedirectTargetUntrusted = errors.New("redirect_target_untrusted")
)

type endpointOriginClassifier interface {
	ClassifyEndpointOrigin(context.Context, int64, string) (store.EndpointOriginMatch, error)
}

func redirectTargetError(marker error, origin string) error {
	return fmt.Errorf("%w: %w: %s", v2auth.ErrPolicyMissing, marker, origin)
}

// classifyOfficialRedirect 只按不可变官方身份与完整 Origin 判定 O。
// 非 O 的官方目标必须命中同一 Registry 逻辑 Host 的 CDN allowlist（C3）；
// 空表、未命中、非法目标一律失败关闭，不再有 legacy CDN 兜底。
func classifyOfficialRedirect(ctx context.Context, rid v2auth.RegistryRequestIdentity, to endpoint.Endpoint, trust *redirecttrust.Table) (RedirectTarget, error) {
	if !rid.Valid() || rid.SourceID() != 0 {
		return RedirectTarget{}, fmt.Errorf("%w: 官方重定向缺少权威身份", v2auth.ErrPolicyMissing)
	}
	if to.Origin() != rid.OfficialOrigin() {
		m, terr := trust.MatchOfficialCDN(rid.LogicalHost(), to)
		if terr != nil {
			return RedirectTarget{}, fmt.Errorf("%w: %w: %w", v2auth.ErrPolicyMissing, ErrRedirectTargetUntrusted, terr)
		}
		return RedirectTarget{
			Class:        v2auth.RedirectTargetCDN,
			Basis:        v2auth.RedirectBasisCDNAllowlist,
			TrustPattern: m.Pattern,
		}, nil
	}
	initial, ok := v2auth.InitialOfficialSnapshot(ctx)
	if !ok || !initial.Official || initial.SourceID != 0 {
		return RedirectTarget{}, fmt.Errorf("%w: 官方起点快照缺失或非法", v2auth.ErrPolicyMissing)
	}
	return RedirectTarget{
		Class:       v2auth.RedirectTargetOfficial,
		Snapshot:    initial,
		HasSnapshot: true,
	}, nil
}

// classifyCandidateRedirect 只允许同 Node 的 Active Endpoint 作为 A。
// disabled/retired/unknown 必须失败关闭，且不得回退 Node 级 Resolve。
func classifyCandidateRedirect(ctx context.Context, rid v2auth.RegistryRequestIdentity, p v2auth.PolicySnapshot, to *url.URL, resolver v2auth.PolicyResolver) (RedirectTarget, error) {
	if !rid.Valid() || rid.SourceID() <= 0 || p.SourceID != rid.SourceID() {
		return RedirectTarget{}, fmt.Errorf("%w: 候选重定向缺少一致的权威身份", v2auth.ErrPolicyMissing)
	}
	toEP, err := endpoint.FromURL(to)
	if err != nil {
		return RedirectTarget{}, fmt.Errorf("%w: 重定向目标无效: %v", v2auth.ErrPolicyMissing, err)
	}
	classifier, ok := resolver.(endpointOriginClassifier)
	if !ok {
		return RedirectTarget{}, fmt.Errorf("%w: 解析器不支持 Endpoint 生命周期分类", v2auth.ErrPolicyMissing)
	}
	m, err := classifier.ClassifyEndpointOrigin(ctx, rid.SourceID(), toEP.Origin())
	if err != nil {
		return RedirectTarget{}, err
	}
	switch m.State {
	case store.EndpointOriginDisabled:
		return RedirectTarget{}, redirectTargetError(ErrRedirectTargetDisabled, toEP.Origin())
	case store.EndpointOriginRetired:
		return RedirectTarget{}, redirectTargetError(ErrRedirectTargetRetired, toEP.Origin())
	case store.EndpointOriginUnknown:
		return RedirectTarget{}, redirectTargetError(ErrRedirectTargetUntrusted, toEP.Origin())
	case store.EndpointOriginActive:
	default:
		return RedirectTarget{}, redirectTargetError(ErrRedirectTargetUntrusted, toEP.Origin())
	}
	if p.LogicalHost == "" {
		return RedirectTarget{}, fmt.Errorf("%w: 候选逐跳策略缺少 LogicalHost", v2auth.ErrPolicyMissing)
	}
	tr, ok := resolver.(v2auth.TargetPolicyResolver)
	if !ok {
		return RedirectTarget{}, fmt.Errorf("%w: 解析器不支持 Endpoint 授权", v2auth.ErrPolicyMissing)
	}
	np, err := tr.ResolveTarget(ctx, rid.SourceID(), p.LogicalHost, to)
	if err != nil {
		return RedirectTarget{}, err
	}
	if np.EndpointID != m.EndpointID || np.EndpointGen != m.EndpointGen {
		return RedirectTarget{}, fmt.Errorf("%w: 目标 Endpoint 生命周期在分类与解析之间变化", v2auth.ErrPolicyMissing)
	}
	return RedirectTarget{
		Class:       v2auth.RedirectTargetCandidate,
		EndpointID:  np.EndpointID,
		Snapshot:    np,
		HasSnapshot: true,
	}, nil
}

// bindRedirectTarget 把目标快照或 B/C 无认证状态写入当前请求与整条重定向链。
func bindRedirectTarget(r *http.Request, hop int, target RedirectTarget) error {
	if r == nil {
		return fmt.Errorf("%w: 重定向请求为空", v2auth.ErrPolicyMissing)
	}
	st := v2auth.NewRedirectHopState(v2auth.RedirectStageRedirect, hop, target.Class)
	switch target.Class {
	case v2auth.RedirectTargetOfficial, v2auth.RedirectTargetCandidate:
		if !target.HasSnapshot {
			return fmt.Errorf("%w: %s 跳缺少目标快照", v2auth.ErrPolicyMissing, target.Class)
		}
		st = st.WithPolicy(target.Snapshot).WithSnapshot(target.Snapshot)
	case v2auth.RedirectTargetCDN, v2auth.RedirectTargetExternal:
		if target.HasSnapshot {
			return fmt.Errorf("%w: %s 跳不得携带认证快照", v2auth.ErrPolicyMissing, target.Class)
		}
		if target.Basis == v2auth.RedirectBasisNone {
			return fmt.Errorf("%w: %s 跳缺少授权依据", v2auth.ErrPolicyMissing, target.Class)
		}
		st = st.WithNoReauth().WithCleared().WithBasis(target.Basis)
	default:
		return fmt.Errorf("%w: 不可写入的跳转分类 %s", v2auth.ErrPolicyMissing, target.Class)
	}
	if err := st.Validate(); err != nil {
		return fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	ctx := v2auth.WithRedirectHopState(r.Context(), st)
	*r = *r.WithContext(ctx)
	return nil
}

// sameEndpointPolicy 保留 C1/C2 的 Endpoint 代次与凭据代次一致性要求。
func sameEndpointPolicy(p, np v2auth.PolicySnapshot) error {
	if np.EndpointID != p.EndpointID || np.EndpointGen != p.EndpointGen ||
		np.CredGen != p.CredGen || np.CredGenKnown != p.CredGenKnown ||
		np.PolicyGen != p.PolicyGen || np.AllowPlainHTTP != p.AllowPlainHTTP ||
		np.SourceOrigin.Origin() != p.SourceOrigin.Origin() {
		return fmt.Errorf("%w: 重定向目标 Endpoint 快照发生变化", v2auth.ErrPolicyMissing)
	}
	return nil
}
