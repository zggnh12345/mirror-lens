package v2auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// initialOfficialSnapshotKey 保存请求起点解析出的官方策略快照。
// 它只由 withRegistryPolicy 写入；B/C→O 恢复时只能读回这份快照，
// 不允许用当前跳 Host 重新解析出的策略覆盖。
type initialOfficialSnapshotKey struct{}

// WithInitialOfficialSnapshot 保存不可变的官方起点快照。
func WithInitialOfficialSnapshot(ctx context.Context, p PolicySnapshot) context.Context {
	return context.WithValue(ctx, initialOfficialSnapshotKey{}, clonePolicySnapshot(p))
}

// InitialOfficialSnapshot 读取官方起点快照；缺失时返回 false。
func InitialOfficialSnapshot(ctx context.Context) (PolicySnapshot, bool) {
	p, ok := ctx.Value(initialOfficialSnapshotKey{}).(PolicySnapshot)
	if !ok {
		return PolicySnapshot{}, false
	}
	return clonePolicySnapshot(p), true
}

// RedirectStage 区分请求起点与后续重定向跳。
type RedirectStage uint8

const (
	RedirectStageInitial RedirectStage = iota
	RedirectStageRedirect
)

func (s RedirectStage) String() string {
	switch s {
	case RedirectStageInitial:
		return "initial"
	case RedirectStageRedirect:
		return "redirect"
	default:
		return "unknown"
	}
}

// RedirectTargetClass 是下一跳目标的唯一分类；零值 Unknown 必须拒绝。
type RedirectTargetClass uint8

const (
	RedirectTargetUnknown RedirectTargetClass = iota
	RedirectTargetOfficial
	RedirectTargetCandidate
	RedirectTargetDisabled
	RedirectTargetRetired
	RedirectTargetCDN
	RedirectTargetExternal
)

func (c RedirectTargetClass) String() string {
	switch c {
	case RedirectTargetOfficial:
		return "official"
	case RedirectTargetCandidate:
		return "candidate"
	case RedirectTargetDisabled:
		return "disabled"
	case RedirectTargetRetired:
		return "retired"
	case RedirectTargetCDN:
		return "cdn"
	case RedirectTargetExternal:
		return "external"
	default:
		return "unknown"
	}
}

// RedirectTargetBasis 记录 CDN/External 目标的授权依据。
// C2 产生 legacy_cdn；C3 起生产只产生 cdn_allowlist。
type RedirectTargetBasis string

const (
	RedirectBasisNone         RedirectTargetBasis = ""
	RedirectBasisLegacyCDN    RedirectTargetBasis = "legacy_cdn"
	RedirectBasisCDNAllowlist RedirectTargetBasis = "cdn_allowlist"
)

// RedirectHopState 是一次请求内逐跳安全状态的不可变载体。
// C1 建立类型与传递路径；C2 启用分类、snapshot 写回与无认证状态。
type RedirectHopState struct {
	stage    RedirectStage
	hop      int
	class    RedirectTargetClass
	basis    RedirectTargetBasis
	noReauth bool
	cleared  bool

	policy      PolicySnapshot
	hasPolicy   bool
	snapshot    PolicySnapshot
	hasSnapshot bool
}

// NewRedirectHopState 构造起点或后续跳状态。
func NewRedirectHopState(stage RedirectStage, hop int, class RedirectTargetClass) RedirectHopState {
	return RedirectHopState{stage: stage, hop: hop, class: class}
}

// WithPolicy 返回挂载了本跳策略的新状态。
func (s RedirectHopState) WithPolicy(p PolicySnapshot) RedirectHopState {
	s.policy = clonePolicySnapshot(p)
	s.hasPolicy = true
	return s
}

// WithSnapshot 返回挂载了目标解析快照的新状态。
func (s RedirectHopState) WithSnapshot(p PolicySnapshot) RedirectHopState {
	s.snapshot = clonePolicySnapshot(p)
	s.hasSnapshot = true
	return s
}

// WithNoReauth 标记本跳禁止重新获取或回放源 Realm 凭据。
func (s RedirectHopState) WithNoReauth() RedirectHopState {
	s.noReauth = true
	return s
}

// WithCleared 标记本跳没有可继承的认证策略（B/C）。
func (s RedirectHopState) WithCleared() RedirectHopState {
	s.cleared = true
	return s
}

// WithBasis 记录 CDN/External 授权依据，用于区分 legacy 与 allowlist。
func (s RedirectHopState) WithBasis(b RedirectTargetBasis) RedirectHopState {
	s.basis = b
	return s
}

func (s RedirectHopState) Stage() RedirectStage       { return s.stage }
func (s RedirectHopState) Hop() int                   { return s.hop }
func (s RedirectHopState) Class() RedirectTargetClass { return s.class }
func (s RedirectHopState) Basis() RedirectTargetBasis { return s.basis }
func (s RedirectHopState) NoReauth() bool             { return s.noReauth }
func (s RedirectHopState) Cleared() bool              { return s.cleared }
func (s RedirectHopState) Policy() (PolicySnapshot, bool) {
	return clonePolicySnapshot(s.policy), s.hasPolicy
}
func (s RedirectHopState) Snapshot() (PolicySnapshot, bool) {
	return clonePolicySnapshot(s.snapshot), s.hasSnapshot
}

// Validate 检查状态自身不变量；调用方在写 context 或发请求前必须校验。
func (s RedirectHopState) Validate() error {
	switch s.stage {
	case RedirectStageInitial:
		if s.hop != 0 || s.class != RedirectTargetUnknown {
			return errors.New("起点状态不能带跳数或目标分类")
		}
		if s.noReauth || s.cleared {
			return errors.New("起点状态不能带 no-reauth/cleared")
		}
		if s.basis != RedirectBasisNone {
			return errors.New("起点状态不能带目标授权依据")
		}
		if s.hasPolicy != s.hasSnapshot {
			return errors.New("起点状态策略与快照必须同时存在或同时为空")
		}
	case RedirectStageRedirect:
		if s.hop < 1 {
			return errors.New("后续跳必须带正整数跳数")
		}
		switch s.class {
		case RedirectTargetUnknown:
			return errors.New("后续跳目标分类未知")
		case RedirectTargetDisabled, RedirectTargetRetired:
			return errors.New("disabled/retired 不得写入逐跳状态")
		case RedirectTargetOfficial, RedirectTargetCandidate:
			if !s.hasPolicy || !s.hasSnapshot {
				return errors.New("官方/候选跳必须同时带策略与目标快照")
			}
			if s.noReauth || s.cleared {
				return errors.New("官方/候选跳不得携带 no-reauth/cleared")
			}
			if s.basis != RedirectBasisNone {
				return errors.New("官方/候选跳不得携带目标授权依据")
			}
		case RedirectTargetCDN, RedirectTargetExternal:
			if s.hasPolicy || s.hasSnapshot {
				return errors.New("CDN/外部跳不得携带认证策略或快照")
			}
			if !s.noReauth || !s.cleared {
				return errors.New("CDN/外部跳必须是 no-reauth 且策略已清除")
			}
			if s.basis == RedirectBasisNone {
				return errors.New("CDN/外部跳必须带授权依据")
			}
		default:
			return errors.New("未知重定向目标分类")
		}
	default:
		return errors.New("未知重定向阶段")
	}
	return nil
}

type redirectHopStateKey struct{}

// redirectChain 在一整条 HTTP 重定向链上共享最新逐跳状态。
// Go 标准库构造下一跳请求时使用初始请求的 context，而不是 CheckRedirect
// 修改后的请求 context；没有这条链，写回只对当前跳有效。
type redirectChain struct {
	mu    sync.RWMutex
	state RedirectHopState
	set   bool
}

func (c *redirectChain) setState(s RedirectHopState) {
	c.mu.Lock()
	c.state = s
	c.set = true
	c.mu.Unlock()
}

func (c *redirectChain) getState() (RedirectHopState, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state, c.set
}

type redirectChainKey struct{}

// WithRedirectHopState 把逐跳状态写入 context；非法状态直接 panic 不写。
// 若 context 已带同一条重定向链，则同步更新链上的最新状态。
func WithRedirectHopState(ctx context.Context, s RedirectHopState) context.Context {
	if err := s.Validate(); err != nil {
		panic(fmt.Sprintf("非法 RedirectHopState: %v", err))
	}
	ctx = context.WithValue(ctx, redirectHopStateKey{}, s)
	if ch, ok := ctx.Value(redirectChainKey{}).(*redirectChain); ok {
		ch.setState(s)
		return ctx
	}
	ch := &redirectChain{}
	ch.setState(s)
	return context.WithValue(ctx, redirectChainKey{}, ch)
}

// RedirectHopStateFromContext 读取逐跳状态；缺失时返回 false。
func RedirectHopStateFromContext(ctx context.Context) (RedirectHopState, bool) {
	s, ok := ctx.Value(redirectHopStateKey{}).(RedirectHopState)
	return s, ok
}

// RedirectChainStateFromContext 读取整条重定向链上的最新状态。
// 仅用于重定向读取方；请求本地状态仍以 RedirectHopStateFromContext 为准。
func RedirectChainStateFromContext(ctx context.Context) (RedirectHopState, bool) {
	if ch, ok := ctx.Value(redirectChainKey{}).(*redirectChain); ok {
		return ch.getState()
	}
	return RedirectHopState{}, false
}

func clonePolicySnapshot(p PolicySnapshot) PolicySnapshot {
	p.Realms = append([]string(nil), p.Realms...)
	return p
}
