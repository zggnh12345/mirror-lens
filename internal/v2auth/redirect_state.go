package v2auth

import (
	"context"
	"errors"
	"fmt"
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

// RedirectHopState 是一次请求内逐跳安全状态的不可变载体。
// C1 只建立类型与传递路径，不改变任何既有裁决；分类和写回在 C2 启用。
type RedirectHopState struct {
	stage    RedirectStage
	hop      int
	class    RedirectTargetClass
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

func (s RedirectHopState) Stage() RedirectStage       { return s.stage }
func (s RedirectHopState) Hop() int                   { return s.hop }
func (s RedirectHopState) Class() RedirectTargetClass { return s.class }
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
	case RedirectStageRedirect:
		if s.hop < 1 {
			return errors.New("后续跳必须带正整数跳数")
		}
		if s.class == RedirectTargetUnknown {
			return errors.New("后续跳目标分类未知")
		}
	default:
		return errors.New("未知重定向阶段")
	}
	if s.hasSnapshot && s.class == RedirectTargetUnknown {
		return errors.New("目标快照缺少目标分类")
	}
	return nil
}

type redirectHopStateKey struct{}

// WithRedirectHopState 把逐跳状态写入 context；非法状态直接 panic 不写。
func WithRedirectHopState(ctx context.Context, s RedirectHopState) context.Context {
	if err := s.Validate(); err != nil {
		panic(fmt.Sprintf("非法 RedirectHopState: %v", err))
	}
	return context.WithValue(ctx, redirectHopStateKey{}, s)
}

// RedirectHopStateFromContext 读取逐跳状态；缺失时返回 false。
func RedirectHopStateFromContext(ctx context.Context) (RedirectHopState, bool) {
	s, ok := ctx.Value(redirectHopStateKey{}).(RedirectHopState)
	return s, ok
}

func clonePolicySnapshot(p PolicySnapshot) PolicySnapshot {
	p.Realms = append([]string(nil), p.Realms...)
	return p
}
