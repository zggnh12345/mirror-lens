package v2auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
)

// RegistryRequestIdentity 是首次进入 Registry 数据面时建立的不可变权威身份。
// 它只服务 allowlist、审计与资源归属；逐跳认证/凭据 Host 仍由
// PolicySnapshot.LogicalHost / CredentialTargetHost 保存，两者不得互相覆盖。
type RegistryRequestIdentity struct {
	sourceID          int64
	logicalHost       string
	officialOrigin    endpoint.Endpoint
	officialOriginSet bool
}

// NewRegistryRequestIdentity 只能由 Registry 入口调用。sourceID=0 为官方直连，
// 必须带 officialOrigin；sourceID>0 为候选源，不得携带 officialOrigin。
func NewRegistryRequestIdentity(sourceID int64, logicalHost, officialOrigin string) (RegistryRequestIdentity, error) {
	if sourceID < 0 {
		return RegistryRequestIdentity{}, fmt.Errorf("Registry 身份 source_id 非法: %d", sourceID)
	}
	h, herr := normalizeOfficialHost(logicalHost)
	if herr != nil || h == "" {
		return RegistryRequestIdentity{}, fmt.Errorf("Registry 权威身份 Host 非法或为空: %q: %v", logicalHost, herr)
	}
	if sourceID == 0 {
		origin, err := endpoint.ParseOrigin(officialOrigin)
		if err != nil {
			return RegistryRequestIdentity{}, fmt.Errorf("Registry 权威身份 Origin 非法: %w", err)
		}
		if origin.IsZero() {
			return RegistryRequestIdentity{}, errors.New("Registry 权威身份缺少 Origin")
		}
		originRaw := officialOriginHost(origin)
		originHost, oerr := normalizeOfficialHost(originRaw)
		if oerr != nil || originHost == "" || originHost != h {
			return RegistryRequestIdentity{}, fmt.Errorf("Registry 权威身份 Host %q 与 Origin Host %q 不一致", h, originRaw)
		}
		return RegistryRequestIdentity{
			logicalHost:       h,
			officialOrigin:    origin,
			officialOriginSet: true,
		}, nil
	}
	if officialOrigin != "" {
		return RegistryRequestIdentity{}, errors.New("候选 Registry 身份不得携带官方 Origin")
	}
	return RegistryRequestIdentity{sourceID: sourceID, logicalHost: h}, nil
}

func (i RegistryRequestIdentity) SourceID() int64     { return i.sourceID }
func (i RegistryRequestIdentity) LogicalHost() string { return i.logicalHost }
func (i RegistryRequestIdentity) OfficialOrigin() string {
	if !i.officialOriginSet || i.officialOrigin.IsZero() {
		return ""
	}
	return i.officialOrigin.Origin()
}

// Valid 校验身份不变量；读取方进入分类器前必须再次校验。
func (i RegistryRequestIdentity) Valid() bool {
	if i.sourceID < 0 || i.logicalHost == "" || !validIdentityHost(i.logicalHost) {
		return false
	}
	h, err := normalizeOfficialHost(i.logicalHost)
	if err != nil || h != i.logicalHost {
		return false
	}
	if i.sourceID == 0 {
		if !i.officialOriginSet || i.officialOrigin.IsZero() {
			return false
		}
		originHost, err := normalizeOfficialHost(officialOriginHost(i.officialOrigin))
		return err == nil && originHost != "" && originHost == i.logicalHost
	}
	return !i.officialOriginSet && i.officialOrigin.IsZero()
}

type registryRequestIdentityKey struct{}

func WithRegistryRequestIdentity(ctx context.Context, id RegistryRequestIdentity) context.Context {
	return context.WithValue(ctx, registryRequestIdentityKey{}, id)
}

func RegistryRequestIdentityFromContext(ctx context.Context) RegistryRequestIdentity {
	id, _ := ctx.Value(registryRequestIdentityKey{}).(RegistryRequestIdentity)
	return id
}
