package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// generation.go — P2-B 代次化临时区：generation ID 生成/注册/有效性检查（防 ABA），
// 以及供启动孤儿回收使用的代际标记。
//
// 契约来源：任务书 §3.2/§3.4/§3.8/§3.9（冻结 R0.2）。
//  - 每代 ID 由「进程实例 nonce + 单调序号」构成：进程内序号单调绝不复用（防 ABA），
//    跨进程实例 nonce 不同，且启动时按代际标记 + 无活跃登记回收遗留目录。
//  - 代次状态 Active → Closed → Retired；valid() 只认 Active 且仍在活跃登记表。
//  - 迟到 worker 携带 retired 代次的 ID 时 valid()==false，写准入与段状态机同时拒绝。

type genState string

const (
	genActive  genState = "ACTIVE"
	genClosed  genState = "CLOSED"
	genRetired genState = "RETIRED"
)

// generation 是一次并行填充/接管的代次身份。
type generation struct {
	id     string
	inst   string
	seq    int64
	state  genState
	mgr    *generationManager
	bornAt time.Time
}

func (g *generation) ID() string       { return g.id }
func (g *generation) Instance() string { return g.inst }
func (g *generation) Seq() int64       { return g.seq }

// valid 实现 ABA 防护：只有仍登记且未关闭/退休的代次有效。
func (g *generation) valid() bool {
	if g == nil || g.mgr == nil {
		return false
	}
	return g.mgr.validID(g.id)
}

// generationManager 是进程内代次登记表。mu 是叶子锁：任何持锁路径都不等待
// worker 退出/Drain（§3.4 锁不成环）。
type generationManager struct {
	mu     sync.Mutex
	seq    int64
	inst   string
	active map[string]*generation
}

func newGenerationManager() *generationManager {
	return &generationManager{
		inst:   instanceNonce(),
		active: make(map[string]*generation),
	}
}

// instanceNonce 用 crypto/rand 生成进程唯一前缀；熵源失败时退化为
// 「时间戳 + 单调计数」，绝不返回空串以免跨进程 ABA。
func instanceNonce() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("t%x-%d", time.Now().UnixNano(), genFallback.Add(1))
}

var genFallback genFallbackCounter

type genFallbackCounter struct {
	sync.Mutex
	n int64
}

func (c *genFallbackCounter) Add(d int64) int64 {
	c.Lock()
	defer c.Unlock()
	c.n += d
	return c.n
}

// newGeneration 原子分配一个从未用过的 ID 并登记为 Active。
func (m *generationManager) newGeneration() *generation {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	g := &generation{
		id:     fmt.Sprintf("gen-%s-%d", m.inst, m.seq),
		inst:   m.inst,
		seq:    m.seq,
		state:  genActive,
		mgr:    m,
		bornAt: time.Now(),
	}
	m.active[g.id] = g
	return g
}

// validID 检查代次是否仍有效（Active 且登记在册）。
func (m *generationManager) validID(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.active[id]
	return ok && g.state == genActive
}

// closeGeneration 把代次 Active→Closed（HANDOVER_FREEZE 线性化点）。
func (m *generationManager) closeGeneration(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.active[id]
	if !ok || g.state != genActive {
		return false
	}
	g.state = genClosed
	return true
}

// retireGeneration 把代次 Closed→Retired 并从活跃表移除；此后 ID 永不复用。
func (m *generationManager) retireGeneration(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.active[id]
	if !ok {
		return false
	}
	g.state = genRetired
	delete(m.active, id)
	return true
}

// activeIDs 返回当前活跃代次快照（供启动孤儿回收排除活跃目录）。
func (m *generationManager) activeIDs() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.active))
	for id, g := range m.active {
		if g.state == genActive {
			out[id] = true
		}
	}
	return out
}

// 进程内全局代次登记表。parallel.go 在派活前从这里申请代次。
var globalGenerationManager = newGenerationManager()

// ---- 代际标记与孤儿回收 ----

const genMarkerFile = ".gen-marker"

// writeGenerationMarker 在临时区根目录写代际标记。标记存在且可解析才被视为
// 本引擎管理的目录，避免误删用户在 parallel-temp 下的其它内容。
func writeGenerationMarker(root, genID, instance string) error {
	if root == "" || genID == "" {
		return fmt.Errorf("代际标记参数为空")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf("mirror-lens-parallel-temp\n%s\n%s\n", genID, instance)
	return os.WriteFile(filepath.Join(root, genMarkerFile), []byte(body), 0o644)
}

// readGenerationMarker 读取并校验代际标记，返回 (genID, instance, ok)。
func readGenerationMarker(dir string) (genID, instance string, ok bool) {
	b, err := os.ReadFile(filepath.Join(dir, genMarkerFile))
	if err != nil {
		return "", "", false
	}
	lines := splitLines(string(b))
	if len(lines) < 3 || lines[0] != "mirror-lens-parallel-temp" || lines[1] == "" {
		return "", "", false
	}
	return lines[1], lines[2], true
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// reclaimOrphans 扫描缓存根下的 parallel-temp 目录：带合法代际标记且不在
// active 集合中的目录即孤儿，整目录回收；带活跃登记的目录保留。
// 返回被回收的 generation ID（排序保证可测）。
func reclaimOrphans(cacheRoot string, active map[string]bool) ([]string, error) {
	if cacheRoot == "" {
		return nil, fmt.Errorf("缓存根为空")
	}
	base := filepath.Join(cacheRoot, parallelTempDirName)
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var reclaimed []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		genID, _, ok := readGenerationMarker(dir)
		if !ok || genID == "" {
			continue // 非本引擎目录，不碰
		}
		if active[genID] {
			continue // 有活跃登记，不回收
		}
		if err := os.RemoveAll(dir); err != nil {
			return reclaimed, err
		}
		reclaimed = append(reclaimed, genID)
	}
	sort.Strings(reclaimed)
	return reclaimed, nil
}

// startReclaimOnce 让每个缓存根在首次进入并行引擎时做一次孤儿回收。
var startReclaim struct {
	sync.Mutex
	roots map[string]bool
}

func reclaimOnStart(cacheRoot string, mgr *generationManager) {
	if cacheRoot == "" {
		return
	}
	startReclaim.Lock()
	if startReclaim.roots == nil {
		startReclaim.roots = make(map[string]bool)
	}
	if startReclaim.roots[cacheRoot] {
		startReclaim.Unlock()
		return
	}
	startReclaim.roots[cacheRoot] = true
	startReclaim.Unlock()
	_, _ = reclaimOrphans(cacheRoot, mgr.activeIDs())
}
