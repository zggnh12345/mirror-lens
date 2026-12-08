// merge.go — 3.5.27 设计冻结 §31：Node 合并的 Store 层最小闭环。
//
// 冻结约束（逐字来自 §31 / 任务书 §20）：
//   - 合并是独立管理操作，禁止借 DeleteSource/新增实现合并；不物理删源、不删历史。
//   - Trust / Realm / Caps 冲突未确认时合并必须被拒绝，绝不取并集、不自动改写。
//   - 历史表（checks / source_events / trusted_mapping_audit）保留原始 source_id，不被全局改写。
//   - 合并不修改凭据文件：本实现只碰 sources / source_endpoints / source_events，不触碰
//     任何凭据表或 registry_host_gen / registry_host_recovery 的凭据摘要字段。
//   - active Round 时合并被拒绝或 Round 先失效；迟到写入由 generation/attempt 拒绝
//     （本实现通过双 Node generation+1 使在途票据失效；Round 表不在此 schema，见 open_items）。
//   - 被合并 Node 保留行：retired=1、merged_into=保留方ID、generation+1。
//   - 旧 ID 兼容由 API 层处理，本文件不做。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// 合并相关错误。调用方（API 层）可据此区分「确定性冲突」与「系统/参数错误」。
var (
	// ErrMergeConflict：Trust / Realm / Caps 配置逐 Host 不一致导致合并被拒绝。
	// 冻结约束：冲突未确认时绝不取并集、绝不自动改写；调用方必须人工对齐后再合并。
	ErrMergeConflict = errors.New("merge conflict: host-scoped Trust/Realm/Caps 判定不一致，需逐 Host 确认")
	// ErrMergeInvalidTarget：参数校验失败（自合并 / 不存在 / 已退役 / merged_into 链冲突）。
	ErrMergeInvalidTarget = errors.New("merge invalid: keep/merge 必须是两个不同的有效 Node")
	// ErrMergeAlreadyBusy：同一被合并 Node 的并发第二次合并立即返回确定性冲突，不排队等锁。
	ErrMergeAlreadyBusy = errors.New("merge busy: 该 Node 正在被另一个合并操作占用")
)

// SourceEventNodeMerge 是 Node 合并动作的 source_events.kind。
// 事件挂在「被合并 Node」的原始 source_id 上；不改写任何已有历史行。
const SourceEventNodeMerge = "node_merge"

// mergeBusy 是进程内「独立管理占用判定」：同一被合并 Node 的并发第二次合并
// 立即返回确定性冲突（§31 / AD-09 P3），不排队等锁。
var mergeBusy = struct {
	mu   sync.Mutex
	seen map[int64]bool
}{seen: map[int64]bool{}}

// mergeCopyHook 仅供测试注入故障（模拟 Endpoint 复制中途失败）以证明整笔回滚。
// 生产恒为 nil；参数是「本事务内已成功新建到保留 Node 的 Endpoint 数」。
// 放在包级而非注入到 Store，是因为 Store 构造点遍布全仓库且本任务禁止改现有文件。
var mergeCopyHook func(copied int) error

// hostVerdict 是某个 Node 对某个逻辑 Registry Host 的安全判定快照（去掉 source_id）。
// 合并不得把两个 Node 的判定取并集：只有逐 Host 完全一致才允许合并。
// 只纳入配置权威字段；last_verdict / diagnostics 是探测证据，刻意不纳入，
// 否则任何一次探测差异都会误判成「未确认冲突」。
type hostVerdict struct {
	realms        map[string]bool
	capEnabled    int
	capStatus     string
	capPathMode   string
	capPrefix     int
	trustEnabled  int
	trustPriority int
	trustFrom     int64
	trustUntil    int64
	trustPresent  bool
}

// queryer 让 readHostVerdicts 接受 *sql.Conn（BEGIN IMMEDIATE 事务连接）。
// 只用 QueryContext：*sql.Conn 没有非 Context 的 Query 方法。
type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// readHostVerdicts 读取一个 Node 在 Trust/Realm/Caps 三张权威表上的逐 Host 判定。
// 只读取，不改写任何历史表。
func readHostVerdicts(ctx context.Context, q queryer, nodeID int64) (map[string]hostVerdict, error) {
	out := map[string]hostVerdict{}
	ensure := func(host string) hostVerdict {
		v, ok := out[host]
		if !ok {
			v = hostVerdict{}
		}
		if v.realms == nil {
			v.realms = map[string]bool{}
		}
		return v
	}
	rows, err := q.QueryContext(ctx, `SELECT p.host, p.primary_realm, p.extra_realms
		FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		WHERE e.node_id=? ORDER BY p.host, e.id`, nodeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h, p, e string
		if err := rows.Scan(&h, &p, &e); err != nil {
			rows.Close()
			return nil, err
		}
		v := ensure(h)
		v.realms[p+"\x1f"+e] = true
		out[h] = v
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = q.QueryContext(ctx, `SELECT host, enabled, effective_status, registry_path_mode, registry_prefix
		FROM source_host_caps WHERE source_id=?`, nodeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h, es, pm string
		var en, pref int
		if err := rows.Scan(&h, &en, &es, &pm, &pref); err != nil {
			rows.Close()
			return nil, err
		}
		v := ensure(h)
		v.capEnabled, v.capStatus, v.capPathMode, v.capPrefix = en, es, pm, pref
		out[h] = v
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	rows, err = q.QueryContext(ctx, `SELECT registry_host, enabled, priority, valid_from, valid_until
		FROM trusted_source_mappings WHERE source_id=?`, nodeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h string
		var en, pri int
		var vf, vu int64
		if err := rows.Scan(&h, &en, &pri, &vf, &vu); err != nil {
			rows.Close()
			return nil, err
		}
		v := ensure(h)
		v.trustEnabled, v.trustPriority, v.trustFrom, v.trustUntil, v.trustPresent = en, pri, vf, vu, true
		out[h] = v
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	return out, nil
}

// hostVerdictsConflict 逐 Host 比较：任一 Host 判定不一致（包括
// 一侧有、另一侧没有）即冲突；Realm 按 Endpoint 集合对比，不取并集，
// 单侧/双侧 Realm 多于一种同样要求逐 Host 确认或拒绝。
func hostVerdictsConflict(a, b map[string]hostVerdict) bool {
	for h, va := range a {
		vb, ok := b[h]
		if !ok || verdictConflict(va, vb) {
			return true
		}
	}
	for h := range b {
		if _, ok := a[h]; !ok {
			return true
		}
	}
	return false
}

func verdictConflict(a, b hostVerdict) bool {
	if !realmSetEqual(a.realms, b.realms) {
		return true
	}
	return a.capEnabled != b.capEnabled || a.capStatus != b.capStatus ||
		a.capPathMode != b.capPathMode || a.capPrefix != b.capPrefix ||
		a.trustEnabled != b.trustEnabled || a.trustPriority != b.trustPriority ||
		a.trustFrom != b.trustFrom || a.trustUntil != b.trustUntil || a.trustPresent != b.trustPresent
}

func realmSetEqual(a, b map[string]bool) bool {
	if len(a) != len(b) || len(a) != 1 {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	for k := range b {
		if !a[k] {
			return false
		}
	}
	return true
}

type MergeRealmValue struct {
	Primary string   `json:"primary"`
	Extra   []string `json:"extra"`
}

type MergeHostSide struct {
	Realms        []MergeRealmValue `json:"realms"`
	CapEnabled    int               `json:"cap_enabled"`
	CapStatus     string            `json:"cap_status"`
	CapPathMode   string            `json:"cap_path_mode"`
	CapPrefix     int               `json:"cap_prefix"`
	TrustEnabled  int               `json:"trust_enabled"`
	TrustPriority int               `json:"trust_priority"`
	TrustFrom     int64             `json:"trust_from"`
	TrustUntil    int64             `json:"trust_until"`
	TrustPresent  bool              `json:"trust_present"`
}

type MergeHostPlanEntry struct {
	Host     string        `json:"host"`
	Keep     MergeHostSide `json:"keep"`
	Merge    MergeHostSide `json:"merge"`
	Conflict bool          `json:"conflict"`
}

type MergeHostPlanResult struct {
	KeepID   int64                `json:"keep_id"`
	MergeID  int64                `json:"merge_id"`
	Conflict bool                 `json:"conflict"`
	Hosts    []MergeHostPlanEntry `json:"hosts"`
}

func mergeHostSide(v hostVerdict) MergeHostSide {
	realms := make([]MergeRealmValue, 0, len(v.realms))
	for k := range v.realms {
		parts := strings.SplitN(k, "\x1f", 2)
		if len(parts) != 2 {
			continue
		}
		realms = append(realms, MergeRealmValue{Primary: parts[0], Extra: mustSlice(parts[1])})
	}
	for i := 0; i < len(realms); i++ {
		for j := i + 1; j < len(realms); j++ {
			if realms[j].Primary < realms[i].Primary {
				realms[i], realms[j] = realms[j], realms[i]
			}
		}
	}
	return MergeHostSide{Realms: realms, CapEnabled: v.capEnabled, CapStatus: v.capStatus,
		CapPathMode: v.capPathMode, CapPrefix: v.capPrefix, TrustEnabled: v.trustEnabled,
		TrustPriority: v.trustPriority, TrustFrom: v.trustFrom, TrustUntil: v.trustUntil, TrustPresent: v.trustPresent}
}

func (s *Store) MergeHostPlan(keepID, mergeID int64) (MergeHostPlanResult, error) {
	result := MergeHostPlanResult{KeepID: keepID, MergeID: mergeID, Hosts: []MergeHostPlanEntry{}}
	if keepID <= 0 || mergeID <= 0 || keepID == mergeID {
		return result, fmt.Errorf("%w", ErrMergeInvalidTarget)
	}
	for _, id := range []int64{keepID, mergeID} {
		var retired int
		if err := s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, id).Scan(&retired); errors.Is(err, sql.ErrNoRows) || retired != 0 {
			return result, fmt.Errorf("%w", ErrMergeInvalidTarget)
		} else if err != nil {
			return result, err
		}
	}
	kv, err := readHostVerdicts(context.Background(), s.db, keepID)
	if err != nil {
		return result, err
	}
	mv, err := readHostVerdicts(context.Background(), s.db, mergeID)
	if err != nil {
		return result, err
	}
	seen := map[string]bool{}
	for h := range kv {
		seen[h] = true
	}
	for h := range mv {
		seen[h] = true
	}
	keys := make([]string, 0, len(seen))
	for h := range seen {
		keys = append(keys, h)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	for _, h := range keys {
		a, aok := kv[h]
		b, bok := mv[h]
		conflict := !aok || !bok
		if !conflict {
			conflict = verdictConflict(a, b)
		}
		result.Hosts = append(result.Hosts, MergeHostPlanEntry{Host: h, Keep: mergeHostSide(a), Merge: mergeHostSide(b), Conflict: conflict})
		if conflict {
			result.Conflict = true
		}
	}
	return result, nil
}

// MergeNodes 把 mergeID 合并进 keepID（keepID 保留、mergeID 退役）。
//
// 全部读、冲突检测、Endpoint 迁移、退役标记、事件写入都在同一 BEGIN IMMEDIATE
// 事务内完成；任一步返回错误即整笔 ROLLBACK，不会留下半迁移状态。
// 不物理删除任何 sources / source_endpoints / 历史行；不改凭据文件。
func (s *Store) MergeNodes(keepID, mergeID int64) error {
	if keepID <= 0 || mergeID <= 0 || keepID == mergeID {
		return fmt.Errorf("%w: keepID=%d mergeID=%d", ErrMergeInvalidTarget, keepID, mergeID)
	}

	// 独立管理占用判定：先于 DB 事务，立即给并发第二请求确定性冲突。
	mergeBusy.mu.Lock()
	if mergeBusy.seen[mergeID] {
		mergeBusy.mu.Unlock()
		return ErrMergeAlreadyBusy
	}
	mergeBusy.seen[mergeID] = true
	mergeBusy.mu.Unlock()
	defer func() {
		mergeBusy.mu.Lock()
		delete(mergeBusy.seen, mergeID)
		mergeBusy.mu.Unlock()
	}()

	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()

	// ---- 1. 参数校验（事务内读，避免与并发退役/合并竞态）----
	keep, err := mergeLoadNode(ctx, conn, keepID)
	if err != nil {
		return err
	}
	merge, err := mergeLoadNode(ctx, conn, mergeID)
	if err != nil {
		return err
	}
	if !keep.exists {
		return fmt.Errorf("%w: 保留方 node %d 不存在", ErrMergeInvalidTarget, keepID)
	}
	if !merge.exists {
		return fmt.Errorf("%w: 被合并 node %d 不存在", ErrMergeInvalidTarget, mergeID)
	}
	if keep.retired != 0 {
		return fmt.Errorf("%w: 保留方 node %d 已退役", ErrMergeInvalidTarget, keepID)
	}
	if merge.retired != 0 {
		return fmt.Errorf("%w: 被合并 node %d 已退役", ErrMergeInvalidTarget, mergeID)
	}
	if bad, err := mergeChainReaches(ctx, conn, keepID, mergeID); err != nil {
		return err
	} else if bad {
		return fmt.Errorf("%w: keepID %d 的 merged_into 链指向 mergeID %d", ErrMergeInvalidTarget, keepID, mergeID)
	}
	if bad, err := mergeChainReaches(ctx, conn, mergeID, keepID); err != nil {
		return err
	} else if bad {
		return fmt.Errorf("%w: mergeID %d 的 merged_into 链指向 keepID %d", ErrMergeInvalidTarget, mergeID, keepID)
	}

	// ---- 2. 冲突检测：Realm / Caps / Trust 逐 Host 比对；任一不一致即拒绝 ----
	kv, err := readHostVerdicts(ctx, conn, keepID)
	if err != nil {
		return fmt.Errorf("读取保留方安全判定: %w", err)
	}
	mv, err := readHostVerdicts(ctx, conn, mergeID)
	if err != nil {
		return fmt.Errorf("读取被合并方安全判定: %w", err)
	}
	if hostVerdictsConflict(kv, mv) {
		return fmt.Errorf("%w: realm/caps/trust 逐 Host 判定不一致 (keep=%d merge=%d)，拒绝合并、不取并集、不自动改写",
			ErrMergeConflict, keepID, mergeID)
	}

	// ---- 3. Endpoint 迁移：以「新建 Endpoint 到 keepID」方式复制 ----
	if err := mergeCopyEndpoints(ctx, conn, keepID, mergeID); err != nil {
		return err
	}

	// ---- 4. 退役（复用 RetireNode 语义，但落在同一事务内）----
	now := time.Now().Unix()
	res, err := conn.ExecContext(ctx,
		`UPDATE sources SET retired=1, merged_into=?, generation=generation+1 WHERE id=?`, keepID, mergeID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("退役 node %d 失败", mergeID)
	}
	// keepID 同样推进代次：让在途票据（generation/attempt）在合并后一并失效。
	if _, err := conn.ExecContext(ctx, `UPDATE sources SET generation=generation+1 WHERE id=?`, keepID); err != nil {
		return err
	}
	// 禁用被合并 Node 下全部 Endpoint（物理行保留作审计），bump gen 使端点级票据失效。
	// 与 RetireNode 完全相同的语义：gen=gen+1, enabled=0。
	if _, err := conn.ExecContext(ctx,
		`UPDATE source_endpoints SET gen=gen+1, enabled=0 WHERE node_id=?`, mergeID); err != nil {
		return err
	}

	// ---- 5. 合并事件：挂在被合并 Node 的原始 source_id 上 ----
	// 不 UPDATE 任何历史行；source_events 既有行的 source_id 原样保留。
	// code 记录合并目标 keepID，便于审计反查，不改写 source_id 语义。
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code) VALUES(?,?,?,1,1,0,?)`,
		mergeID, SourceEventNodeMerge, now, keepID); err != nil {
		return err
	}
	// EP-P1-06：合并复制 Endpoint 后在同一事务内重算 base_url 镜像。
	// 放在 mergeID 退役之后，避开 sources.base_url 的 active 唯一索引。
	if err := recomputeBaseURLConn(ctx, conn, keepID, now); err != nil {
		return err
	}

	// ---- 6. 提交 ----
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	s.invalidateMultiEndpointCache()
	return nil
}

// mergeNode 是校验所需的最小 Node 状态。
type mergeNode struct {
	exists     bool
	retired    int
	mergedInto int64
}

func mergeLoadNode(ctx context.Context, conn *sql.Conn, id int64) (mergeNode, error) {
	var n mergeNode
	err := conn.QueryRowContext(ctx, `SELECT retired, merged_into FROM sources WHERE id=?`, id).
		Scan(&n.retired, &n.mergedInto)
	if errors.Is(err, sql.ErrNoRows) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	n.exists = true
	return n, nil
}

// mergeChainReaches 沿 merged_into 指针从 from 出发，判断是否会走到 target。
// 用于拒绝「任一是对方 merged_into 链」的合并；带 seen 与深度上限防环/脏数据死循环。
func mergeChainReaches(ctx context.Context, conn *sql.Conn, from, target int64) (bool, error) {
	cur := from
	seen := map[int64]bool{}
	for i := 0; i < 64; i++ {
		if cur == target {
			return true, nil
		}
		if cur == 0 || seen[cur] {
			return false, nil
		}
		seen[cur] = true
		var next int64
		err := conn.QueryRowContext(ctx, `SELECT merged_into FROM sources WHERE id=?`, cur).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		cur = next
	}
	return false, nil
}

type mergeEpRow struct {
	id                              int64
	scheme, kind, host, origin, tls string
	port                            int
	allowPlain                      int
}

// mergeReadEndpoints 先把待迁移 Endpoint 读进内存并关闭游标：单连接下不能边开着
// rows 边在同一 conn 上做 INSERT/UPDATE。
func mergeReadEndpoints(ctx context.Context, conn *sql.Conn, nodeID int64) ([]mergeEpRow, error) {
	rows, err := conn.QueryContext(ctx,
		`SELECT id,scheme,address_kind,canonical_host,effective_port,origin,tls_server_name,allow_plain_http
		 FROM source_endpoints WHERE node_id=? AND enabled=1 ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var eps []mergeEpRow
	for rows.Next() {
		var e mergeEpRow
		if err := rows.Scan(&e.id, &e.scheme, &e.kind, &e.host, &e.port, &e.origin, &e.tls, &e.allowPlain); err != nil {
			return nil, err
		}
		eps = append(eps, e)
	}
	return eps, rows.Err()
}

// mergeCopyEndpoints 把被合并 Node 的启用 Endpoint 以「新建 Endpoint 到保留 Node」
// 方式迁移。origin 不冲突才迁；冲突则该 Endpoint 不迁、随 mergeID 整体退役，
// 物理行保留作审计（不删、不取并集、不自动改写）。
// 复制出的新 Endpoint preferred=0，保留 Node 原有首选不变，保证单一确定选择。
func mergeCopyEndpoints(ctx context.Context, conn *sql.Conn, keepID, mergeID int64) error {
	eps, err := mergeReadEndpoints(ctx, conn, mergeID)
	if err != nil {
		return err
	}
	keepCount, err := activeEndpointCountConn(ctx, conn, keepID)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	copied := 0
	for _, e := range eps {
		// EP-P1-01：Merge 是生产可达的 Endpoint 复制入口，必须与
		// AddEndpoint/ReplaceEndpoint 共用同一 FakeIP 准入；任一行非法
		// 整笔回滚，不得把 FakeIP 带进保留 Node。
		if err := CheckEndpointAdmission(e.origin); err != nil {
			return fmt.Errorf("merge: 被合并 node %d 的 Endpoint %s 未通过准入: %w", mergeID, e.origin, err)
		}
		var dup int
		if err := conn.QueryRowContext(ctx,
			`SELECT count(*) FROM source_endpoints WHERE node_id=? AND `+endpointActiveSQL+` AND origin=?`, keepID, e.origin).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			// origin 冲突：不新建重复 Endpoint；该行随后由步骤 4 批量禁用，保留作审计。
			continue
		}
		if keepCount >= MaxEndpointsPerNode {
			return fmt.Errorf("merge: 保留方 node %d 的 Endpoint 数已达上限 %d", keepID, MaxEndpointsPerNode)
		}
		res, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
			(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,allow_plain_http,gen,created_at,updated_at)
			VALUES (?,?,?,?,?,?,1,0,?,?,1,?,?)`,
			keepID, e.scheme, e.kind, e.host, e.port, e.origin, e.tls, e.allowPlain, now, now)
		if err != nil {
			return err
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO source_realm_policy
			(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
			SELECT ?,host,primary_realm,extra_realms,policy_gen,? FROM source_realm_policy WHERE endpoint_id=?`,
			newID, now, e.id); err != nil {
			return err
		}
		keepCount++
		copied++
		// 测试故障注入点：在「已新建至少 1 个 Endpoint」之后触发，用来证明整笔回滚。
		if mergeCopyHook != nil {
			if err := mergeCopyHook(copied); err != nil {
				return err
			}
		}
	}
	// EP-P1-06：Endpoint 迁移后在事务内重算 base_url 镜像。必须放在
	// mergeID 退役之后，否则 base_url 唯一索引（retired=0）会与旧源冲突。
	return nil
}

// mergeBuildSig 把逐 Host 判定映射序列化为稳定字符串，仅用于测试断言与调试。
func mergeBuildSig(v map[string]hostVerdict) string {
	keys := make([]string, 0, len(v))
	for h := range v {
		keys = append(keys, h)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	var b strings.Builder
	for _, h := range keys {
		x := v[h]
		realms := make([]string, 0, len(x.realms))
		for k := range x.realms {
			realms = append(realms, k)
		}
		for i := 0; i < len(realms); i++ {
			for j := i + 1; j < len(realms); j++ {
				if realms[j] < realms[i] {
					realms[i], realms[j] = realms[j], realms[i]
				}
			}
		}
		realmSig := strings.Join(realms, "\x1e")
		fmt.Fprintf(&b, "%s\x1f%s\x1f%d\x1f%s\x1f%s\x1f%d\x1f%d\x1f%d\x1f%d\x1f%d\x1f%t\x1e",
			h, realmSig, x.capEnabled, x.capStatus, x.capPathMode, x.capPrefix,
			x.trustEnabled, x.trustPriority, x.trustFrom, x.trustUntil, x.trustPresent)
	}
	return b.String()
}

// RetiredWithoutMerge 判断 Node 是否为“直接删除退役”（retired=1 且无 merged_into）。
// 这类旧 ID 没有可解析的合并目标，API 应返回 410 已删除，而不是合并链损坏 409。
func (s *Store) RetiredWithoutMerge(id int64) (bool, error) {
	var retired int
	var into int64
	if err := s.db.QueryRow(`SELECT retired, merged_into FROM sources WHERE id=?`, id).Scan(&retired, &into); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return retired == 1 && into <= 0, nil
}

// ErrMergeChainCycle：merged_into 链出现环（数据损坏），旧 ID 无法安全解析。
var ErrMergeChainCycle = errors.New("merge chain cycle: merged_into 链存在环，拒绝解析")

// ResolveMergedNode 解析旧 ID 到当前活跃 Node（T111 旧 ID 兼容的 Store 层基座）。
//
// 语义：
//   - id 是活跃 Node（retired=0）→ 返回 (id, false, nil)；
//   - id 是退役 Node（retired=1, merged_into=k）→ 沿链走到第一个活跃 Node，
//     返回 (activeID, true, nil)；若链上任一节点不存在 → ErrMergeInvalidTarget；
//     若链有环（步数超过表内 Node 总数）→ ErrMergeChainCycle。
//   - 不修改任何数据；只做只读解析，供 API 层决定 301/410/别名响应。
//
// 冻结设计 §25「保留方 ID、另一方 retired+merged_into」+ L49「旧 ID 兼容：
// /api/sources 保留为 Node 别名（旧 ID 直接解析；退役行返回 410/重定向到 merged_into）」。
func (s *Store) ResolveMergedNode(id int64) (activeID int64, wasRetired bool, err error) {
	if id <= 0 {
		return 0, false, ErrMergeInvalidTarget
	}
	// 防环上限：一次查询表内 Node 总数，链长不可能超过它。
	var maxSteps int
	if err := s.db.QueryRow(`SELECT count(*) FROM sources`).Scan(&maxSteps); err != nil {
		return 0, false, err
	}
	cur := id
	seen := map[int64]bool{}
	for step := 0; step <= maxSteps; step++ {
		if seen[cur] {
			return 0, wasRetired, ErrMergeChainCycle
		}
		seen[cur] = true
		var retired int
		var into int64
		e := s.db.QueryRow(`SELECT retired, merged_into FROM sources WHERE id=?`, cur).Scan(&retired, &into)
		if errors.Is(e, sql.ErrNoRows) {
			return 0, wasRetired, fmt.Errorf("%w: node %d 不存在", ErrMergeInvalidTarget, cur)
		}
		if e != nil {
			return 0, wasRetired, e
		}
		if retired == 0 {
			return cur, wasRetired, nil
		}
		wasRetired = true
		if into <= 0 || into == cur {
			return 0, true, ErrMergeChainCycle
		}
		cur = into
	}
	return 0, wasRetired, ErrMergeChainCycle
}
