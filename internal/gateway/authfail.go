package gateway

import (
	"sync"
	"time"
)

// authFailCache 是 3.5.38 F02 认证失败抑制表。
//
// 语义（任务书 §3.1）：
//   - 键按授权上下文隔离：sourceID|host|realm|scope|pg<PolicyGen>|cg<CredGen>（匿名不含 cg）；
//     请求前以 scope 索引（sourceID|host|scope|pg|cg -> realm 集合）查表；
//   - 有界（cap=256）、指数退避（30s 起，至 5m）、同键 singleflight；
//   - 仅在 realm 白名单拒绝路径写入；认证成功或代次变化后清除/失效；
//   - 键与值都不含原始凭据或 Token。
//
// 热路径零分配：键使用可比较结构体而非拼接字符串；singleflight 仅在未知/刚失败 scope 上建立，
// 成功过的 scope 走 positive 标记直通（不串行化正常请求），等待者支持 ctx 取消。
type authFailScope struct {
	SourceID  int64
	Host      string
	Scope     string
	PolicyGen int64
	CredGen   int64
	Anon      bool
}

type authFailKey struct {
	Scope authFailScope
	Realm string
}

type authFailEntry struct {
	realm    string
	until    time.Time
	failures int
}

type authFailFlight struct {
	done chan struct{}
}

type authFailCache struct {
	mu        sync.Mutex
	m         map[authFailKey]authFailEntry
	idx       map[authFailScope]map[string]struct{}
	goodUntil map[authFailScope]time.Time
	inflight  map[authFailScope]*authFailFlight
	now       func() time.Time
	base      time.Duration
	limit     time.Duration
	cap       int
	goodTTL   time.Duration
}

func newAuthFailCache() *authFailCache {
	return &authFailCache{
		m:         map[authFailKey]authFailEntry{},
		idx:       map[authFailScope]map[string]struct{}{},
		goodUntil: map[authFailScope]time.Time{},
		inflight:  map[authFailScope]*authFailFlight{},
		now:       time.Now,
		base:      30 * time.Second,
		limit:     5 * time.Minute,
		cap:       256,
		goodTTL:   30 * time.Second,
	}
}

// authFailScopeKey 有凭据路径的 scope（含 CredGen）。
func authFailScopeKey(sourceID int64, host, scope string, policyGen, credGen int64) authFailScope {
	return authFailScope{SourceID: sourceID, Host: normalizeHostKey(host), Scope: scope, PolicyGen: policyGen, CredGen: credGen}
}

// authFailScopeKeyAnon 匿名路径的 scope（不含 CredGen，任务书 §3.1）。
func authFailScopeKeyAnon(sourceID int64, host, scope string, policyGen int64) authFailScope {
	return authFailScope{SourceID: sourceID, Host: normalizeHostKey(host), Scope: scope, PolicyGen: policyGen, Anon: true}
}

func authFailMainKey(sc authFailScope, realm string) authFailKey {
	return authFailKey{Scope: sc, Realm: normalizeRealmKey(realm)}
}

// dropLocked 删除单个失败条目，并同步清理 scope 索引（避免 idx 超过 cap 无界增长）。
func (c *authFailCache) dropLocked(k authFailKey) {
	delete(c.m, k)
	if realms, ok := c.idx[k.Scope]; ok {
		delete(realms, k.Realm)
		if len(realms) == 0 {
			delete(c.idx, k.Scope)
		}
	}
}

// suppressed 返回该 scope 是否处于抑制期；过期条目顺手清理。
func (c *authFailCache) suppressed(sc authFailScope) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	realms, ok := c.idx[sc]
	if !ok {
		return false
	}
	now := c.now()
	hit := false
	for r := range realms {
		k := authFailKey{Scope: sc, Realm: r}
		e, ok := c.m[k]
		if !ok {
			delete(realms, r)
			continue
		}
		if now.Before(e.until) {
			hit = true
			continue
		}
		c.dropLocked(k)
	}
	if len(realms) == 0 {
		delete(c.idx, sc)
	}
	return hit
}

// good 返回该 scope 是否处于 recent-success 直通期（不参与 singleflight）。
func (c *authFailCache) good(sc authFailScope) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.goodUntil[sc]
	if !ok {
		return false
	}
	if c.now().Before(until) {
		return true
	}
	delete(c.goodUntil, sc)
	return false
}

// fail 记录一次 realm 白名单拒绝；指数退避，容量上限 cap。
func (c *authFailCache) fail(sc authFailScope, realm string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	realm = normalizeRealmKey(realm)
	k := authFailKey{Scope: sc, Realm: realm}
	// 先读旧条目（同键连续失败才升级退避），再清理其他过期条目。
	e := c.m[k]
	for kk, ee := range c.m {
		if kk != k && !now.Before(ee.until) {
			c.dropLocked(kk)
		}
	}
	e.realm = realm
	e.failures++
	d := c.base
	for i := 1; i < e.failures; i++ {
		d *= 2
		if d >= c.limit {
			d = c.limit
			break
		}
	}
	e.until = now.Add(d)
	if _, exists := c.m[k]; !exists && len(c.m) >= c.cap {
		var oldestKey authFailKey
		var oldest time.Time
		found := false
		for kk, vv := range c.m {
			if !found || vv.until.Before(oldest) {
				oldestKey, oldest, found = kk, vv.until, true
			}
		}
		if found {
			c.dropLocked(oldestKey)
		}
	}
	c.m[k] = e
	if c.idx[sc] == nil {
		c.idx[sc] = map[string]struct{}{}
	}
	c.idx[sc][realm] = struct{}{}
	delete(c.goodUntil, sc)
}

// clear 清除某 scope 下全部 realm 的抑制条目，并标记 recent-success（认证成功终态调用）。
func (c *authFailCache) clear(sc authFailScope) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for r := range c.idx[sc] {
		delete(c.m, authFailKey{Scope: sc, Realm: r})
	}
	delete(c.idx, sc)
	if len(c.goodUntil) < 1024 {
		c.goodUntil[sc] = c.now().Add(c.goodTTL)
	}
}

// enter 同 scope singleflight：未知/刚失败的 scope 只放行一个 leader，其余返回等待通道。
// 等待者用 select 同时监听 wait 与 ctx.Done()；leader 结束（leave）关闭通道。
func (c *authFailCache) enter(sc authFailScope) (leader bool, wait <-chan struct{}) {
	if c == nil {
		return true, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f, ok := c.inflight[sc]; ok {
		return false, f.done
	}
	f := &authFailFlight{done: make(chan struct{})}
	c.inflight[sc] = f
	return true, nil
}

func (c *authFailCache) leave(sc authFailScope) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if f, ok := c.inflight[sc]; ok {
		close(f.done)
		delete(c.inflight, sc)
	}
	c.mu.Unlock()
}

// len 返回当前条目数，供观测与测试使用。
func (c *authFailCache) len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}
