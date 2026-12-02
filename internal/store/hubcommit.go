// Package store persists sources, probes, settings and sessions.
package store

// hubcommit.go — 3.5.26 F9 Hub 路径核心 Store 提交事务。
//
// 冻结口径（docs/3.5.26-unattended-delivery.md C7-2 / C7-3 / C7-4）：
//   - Hub 探测结果的唯一 Store 提交入口。applyInner 只把本轮结果交给本方法，
//     不得再分别调用 SetCapsLive/NoteProbe/SetStatusLive 提交业务效果。
//   - 一个 BEGIN IMMEDIATE 事务内完成：BaseURL 快照守卫 → 重新读取 Source 与
//     Host 权威状态 → policy/Mismatch/hard-excluded 守卫 → guarded caps UPDATE
//     取得 per-host 处置 → F9 内存归一化 → health 写入 → 事务内读历史证据 →
//     计算最终 status → 更新 sources.status。任一步失败整笔回滚，COMMIT 前
//     不发布最终状态。
//   - BaseURL 快照不匹配整笔拒绝，不写 caps/health/status。

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Hub 路径 verdict 线上的字符串值，与 probe.Verdict* 对齐（不在本包 import probe）。
const (
	hubVerdictYes = "yes"
	hubVerdictNo  = "no"
)

// HubProbeResult 是 probe.Result 在本包内的镜像，避免 store 反向 import probe
// 造成循环依赖。Runner 层负责把 probe.Result 转成该结构。
type HubProbeResult struct {
	OK         bool
	Verdict    string // "" / "yes" / "no"，与 probe.Verdict* 对齐
	HTTPCode   int
	LatencyMS  int64
	SpeedKBps  int64
	Digest     string
	DigestOK   int
	Tampered   bool
	BlobOK     int
	TTFBMS     int64
	TLSOK      bool
	CertDays   int
	GhcrPrefix bool
	Error      string
	Detail     string
}

// HubCommitOutcome 描述一次 Hub 核心提交的处置，供 Runner 层记录/日志。
type HubCommitOutcome struct {
	Committed bool   // 是否真正 COMMIT（false 表示被守卫拒绝或回滚）
	Reason    string // skipped/archived/base_url_changed/error 等
	Status    string // 提交后的最终 status（仅 Committed 时有效）
}

// HubCommit 是一次 Hub 路径核心提交的输入。
//
// BaseURLSnapshot 必须来自探测任务启动时捕获的 base_url（C1），不得在写入时
// 现读当前值。Gens 是探测起点各 Host 的 policy_gen 快照；nil 表示跳过
// policy_gen 守卫（兼容旧调用），但生产路径应始终提供。
type HubCommit struct {
	SourceID        int64
	BaseURLSnapshot string
	Results         map[string]HubProbeResult // key: docker/ghcr/github（普通已持久化结果）
	// TamperedKinds 是 P0-3 的独立安全信号通道：AddCheck 失败但 Tampered=true
	// 的协议族。它只用于本事务的封禁判定，绝不进入 health 写入循环、能力
	// 写回或 checks 历史证据，避免污染普通结果路径。仅允许 docker/ghcr/github。
	TamperedKinds []string
	Tier          int
	Gens          map[string]int64 // host -> policy_gen 快照
	Now           int64            // 本轮时间戳；<=0 时取 time.Now()
}

// allowedTamperedKind 是 TamperedKinds 的入口白名单：只有三种已知协议族的
// 安全信号可被接受，未知 kind 直接忽略（fail-closed，不据此封禁）。
func allowedTamperedKind(k string) bool {
	return k == "docker" || k == "ghcr" || k == "github"
}

// normalizeTamperedKinds 过滤白名单并去重，保持调用方给定的顺序。
// 返回的 slice 只含 docker/ghcr/github，供事务内安全判定使用。
func normalizeTamperedKinds(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, k := range in {
		if allowedTamperedKind(k) && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CommitHubProbe 是 Hub 探测结果写回的唯一 Store 提交入口（C7-2）。
//
// 所有校验、能力写回、health 写入、历史证据读取与最终状态计算在单一
// BEGIN IMMEDIATE 事务内完成；任一环节失败整笔 ROLLBACK。
func (s *Store) CommitHubProbe(in HubCommit) (HubCommitOutcome, error) {
	out := HubCommitOutcome{}
	ctx := context.Background()

	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		out.Reason = "begin_error"
		return out, err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()

	now := in.Now
	if now <= 0 {
		now = time.Now().Unix()
	}

	// 1. 事务内重新读取 Source 权威状态（不复用探测起点快照的 status/caps）。
	cur, err := scanSource(conn.QueryRowContext(ctx,
		`SELECT `+srcCols+` FROM sources WHERE id=?`, in.SourceID))
	if errors.Is(err, sql.ErrNoRows) {
		out.Reason = "source_unavailable"
		return out, nil
	}
	if err != nil {
		out.Reason = "read_source_error"
		return out, err
	}
	if cur.Status == "archived" {
		out.Reason = "archived"
		return out, nil
	}
	// R17-11/C7 / T37+T40：管理员硬禁用（enabled=0）后，在途旧任务的探测
	// 结果必须在核心事务内整笔拒绝——caps/health/status/历史证据一律不写。
	// enabled 是持久化权威状态，禁用事务一旦提交，后续探测结果不得覆盖。
	if !cur.Enabled {
		out.Reason = "source_disabled"
		return out, nil
	}

	// 2. BaseURL 快照守卫（C7-1 / P0-1）：探测期间 Endpoint 变更则整笔拒绝。
	//    旧 Endpoint 的 Tampered 信号（含独立安全信号）必须随本守卫一起被
	//    拒绝，不能覆盖新配置——P3-06。此守卫在 Tampered 判定之前。
	if in.BaseURLSnapshot != "" && cur.BaseURL != in.BaseURLSnapshot {
		out.Reason = "base_url_changed"
		return out, nil
	}

	// 2.5 P0-3：归一化独立 Tampered 信号。必须位于 Source 存在性、archived、
	// enabled、BaseURLSnapshot 守卫之后；这里只过滤白名单，不写任何状态。
	// 它只作为当前事务的封禁依据，不进入下面的 health 写入循环或能力写回。
	tamperedKinds := normalizeTamperedKinds(in.TamperedKinds)

	// 3. 事务内读取 Host 权威状态（enabled/effective_status/policy_gen/recovery）。
	hosts, err := readHostsConn(ctx, conn, in.SourceID)
	if err != nil {
		out.Reason = "read_hosts_error"
		return out, err
	}
	hostBy := map[string]SourceHost{}
	for _, h := range hosts {
		hostBy[h.Host] = h
	}

	// 4. 方案 A（冻结）：先按探测结果做 guarded UPDATE，用每 Host 的实际写入
	//    处置（RowsAffected）作为归一化依据，不预读权威状态推断。
	//    起始能力必须从事务内权威 caps 行派生（与 attachSourceCaps/derivedCap 一致），
	//    不能用 scanSource 的 cur.DockerCap/cur.GhcrCap——那两列已不再持久化，
	//    scanSource 恒为零值（CapNo），会把「Verdict 为空=本轮未定论」误判成 CapNo。
	curDocker := derivedCap(hostBy["docker.io"])
	curGhcr := derivedCap(hostBy["ghcr.io"])
	curGithub := cur.GithubCap // github_cap 仍在 sources 表持久化
	dockerProbe := capOfResult(curDocker, in.Results["docker"], in.Tier, "docker")
	ghcrProbe := capOfResult(curGhcr, in.Results["ghcr"], in.Tier, "ghcr")
	github := capOfResult(curGithub, in.Results["github"], in.Tier, "github")
	ghcrPrefix := hostBy["ghcr.io"].RegistryPrefix
	if r, ok := in.Results["ghcr"]; ok && r.Verdict == hubVerdictYes && in.Tier >= 2 {
		ghcrPrefix = r.GhcrPrefix
	}

	// 5. 能力写回（docker/ghcr）：guarded UPDATE，取得 per-host 实际处置。
	//    只有 UNCONDITIONAL 走 SQL 全守卫；wrote==false 的归一化见 normalizeCap。
	updated := map[string]bool{}
	for _, x := range []struct {
		host   string
		cap    int
		prefix int
	}{
		{"docker.io", dockerProbe, 0},
		{"ghcr.io", ghcrProbe, boolToInt(ghcrPrefix)},
	} {
		last, effective := verdictForCap(x.cap)
		pathMode := ""
		if effective == HostStatusSupported {
			pathMode = PathNative
		}
		n, err := upsertHostCapsGuardedConn(ctx, conn, in.SourceID, x.host,
			last, effective, pathMode, int64(x.prefix), in.Gens)
		if err != nil {
			out.Reason = "caps_write_error"
			return out, err
		}
		updated[x.host] = n > 0
	}
	// github_cap 是 sources 表的直接列，沿用原语义（F9 不改 GitHub 判定）。
	if _, err := conn.ExecContext(ctx, `UPDATE sources SET github_cap=? WHERE id=? AND status<>'archived'`,
		github, in.SourceID); err != nil {
		out.Reason = "github_cap_error"
		return out, err
	}

	// 方案 A 归一化：wrote=true 表示五守卫全通过（优先级 4）→ 探测结果有效；
	// wrote=false 表示某守卫 skip → 按冻结优先级表回退，绝不用探测结果。
	docker := normalizeCap(hostBy["docker.io"], dockerProbe, updated["docker.io"], in.Gens)
	ghcr := normalizeCap(hostBy["ghcr.io"], ghcrProbe, updated["ghcr.io"], in.Gens)

	// 6. health 写入（事务内，复用 NoteProbeScoped 的等价 SQL）。
	for k, r := range in.Results {
		if r.Verdict == hubVerdictNo {
			continue
		}
		if err := noteProbeConn(ctx, conn, in.SourceID, Family(k), r.OK, now); err != nil {
			out.Reason = "health_error"
			return out, err
		}
	}

	// 7. 事务内读取历史证据（checks 表），计算最终 status。
	//    观测写入（AddCheck）由 Runner 在本事务之前独立提交，这里只读。
	//    tamperedKinds 是独立安全信号（AddCheck 失败但仍有效的 Tampered），
	//    只参与最终状态判定，不写 health/能力/历史证据。
	status, reason := computeHubStatus(ctx, conn, in.SourceID, cur, docker, github, ghcr,
		in.Results, in.Tier, now, in.Gens, tamperedKinds)

	// 8. 状态写入（沿用 SetStatusLive 的 status_at/reason 语义，事务内执行）。
	if _, err := setStatusConn(ctx, conn, in.SourceID, status, reason, now); err != nil {
		out.Reason = "status_error"
		return out, err
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		out.Reason = "commit_error"
		return out, err
	}
	committed = true
	out.Committed = true
	out.Reason = "ok"
	out.Status = status
	return out, nil
}

// readHostsConn 在给定连接上读取 Source 的 Host 权威状态（含 policy_gen 与 recovery）。
func readHostsConn(ctx context.Context, conn *sql.Conn, sourceID int64) ([]SourceHost, error) {
	rows, err := conn.QueryContext(ctx,
		`SELECT c.host,c.enabled,c.last_verdict,c.effective_status,c.registry_path_mode,c.registry_prefix,
		 COALESCE((SELECT MAX(p.policy_gen) FROM source_realm_policy p
		           JOIN source_endpoints e ON e.id=p.endpoint_id
		           WHERE e.node_id=c.source_id AND p.host=c.host),0),
		 COALESCE(r.state,'')
		 FROM source_host_caps c
		 LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.family='registry' AND r.scope=c.host
		 WHERE c.source_id=?`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceHost
	for rows.Next() {
		var h SourceHost
		var enabled, prefix int
		if err := rows.Scan(&h.Host, &enabled, &h.LastVerdict, &h.EffectiveStatus,
			&h.RegistryPathMode, &prefix, &h.PolicyGen, &h.RecoveryState); err != nil {
			return nil, err
		}
		h.Enabled = enabled != 0
		h.RegistryPrefix = prefix != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

// capOfResult 复刻 applyInner 的探测判定：仅在 tier>=2 时按 Verdict 更新能力。
func capOfResult(cur int, r HubProbeResult, tier int, kind string) int {
	capv := cur
	switch {
	case r.Verdict == hubVerdictYes && tier >= 2:
		capv = CapYes
	case r.Verdict == hubVerdictNo && tier >= 2 && capv == CapUnknown:
		capv = CapNo
	}
	_ = kind
	return capv
}

// normalizeCap 是方案 A 的 F9 内存归一化（冻结于 L448-456，方案 A 见 L510/L635）。
// 参数 wrote 是 guarded UPDATE 的 RowsAffected>0：五守卫全通过才为 true。
//
// 关键：优先级表（L448-456）是权威，wrote 只补充表里没有的两个 skip（行不存在、
// 快照不匹配）。两者都必须满足才能采用探测结果——
//   - 无策略行（PolicyGen==0）时快照 0 匹配、UPDATE 实际写入（wrote=true，G0 证据），
//     但优先级 1 仍要求 CapUnknown；不能因 wrote=true 提前返回探测结果。
//   - disabled（优先级 0）同理，即使调用方传入 wrote=true 也必须 CapNo。
//
// 只有优先级 4（其余正常）且 wrote=true 才采用探测结果；wrote=false 保守 Unknown。
func normalizeCap(h SourceHost, probed int, wrote bool, gens map[string]int64) int {
	// guard1：caps 行不存在 → 不进 usable，保守 Unknown。
	if h.Host == "" {
		return CapUnknown
	}
	// 优先级 0：禁用 → CapNo。
	if !h.Enabled {
		return RegistryCapNo
	}
	// 优先级 1：无策略 → CapUnknown（即使快照匹配为 0、UPDATE 已写入）。
	if h.PolicyGen == 0 {
		return CapUnknown
	}
	// 优先级 2：有策略且 Mismatch → CapMismatch（保留硬排除）。
	if h.EffectiveStatus == HostStatusMismatch {
		return RegistryCapMismatch
	}
	// 优先级 3：hard-excluded → CapUnknown（取消过期 CapYes，不改 DB）。
	if h.RecoveryState == "hard-excluded" {
		return CapUnknown
	}
	// guard5：探测期间策略代次变化 → 探测结果不可信。
	if snapshotMismatch(h.Host, h.PolicyGen, gens) {
		return CapUnknown
	}
	// 优先级 4：其余正常，且本轮确实写入成功 → 采用探测结果；否则保守 Unknown。
	if wrote {
		return probed
	}
	return CapUnknown
}

// snapshotMismatch 报告探测起点快照与当前 policy_gen 是否不一致（gens==nil 视为无快照、不算不一致）。
func snapshotMismatch(host string, current int64, gens map[string]int64) bool {
	if gens == nil {
		return false
	}
	want, ok := gens[host]
	return !ok || want != current
}

// noteProbeConn 在给定连接上写一条协议族 health（等价于 NoteProbeScoped，
// 但不含 registry family 的拒绝——Hub 路径的 docker/ghcr/github 都是普通 family）。
func noteProbeConn(ctx context.Context, conn *sql.Conn, id int64, family string, ok bool, now int64) error {
	if ok {
		_, err := conn.ExecContext(ctx,
			`INSERT INTO source_health(source_id, family, fails, ok_at, last_at)
			 VALUES(?,?,0,?,?)
			 ON CONFLICT(source_id, endpoint_id, family) DO UPDATE SET fails=0, ok_at=excluded.ok_at, last_at=excluded.last_at`,
			id, family, now, now)
		return err
	}
	_, err := conn.ExecContext(ctx,
		`INSERT INTO source_health(source_id, family, fails, last_at)
		 VALUES(?,?,1,?)
		 ON CONFLICT(source_id, endpoint_id, family) DO UPDATE SET fails=fails+1, last_at=excluded.last_at`,
		id, family, now)
	return err
}

// setStatusConn 在给定连接上更新 Source 状态（等价于 SetStatusLive）。
func setStatusConn(ctx context.Context, conn *sql.Conn, id int64, status, reason string, now int64) (bool, error) {
	res, err := conn.ExecContext(ctx, `UPDATE sources SET
		status_at = CASE WHEN status<>? THEN ? ELSE status_at END,
		status_reason = CASE WHEN status<>? THEN ? ELSE status_reason END,
		range_at = CASE WHEN status<>? AND ?='usable' THEN 0 ELSE range_at END,
		status = ?
		WHERE id=? AND status<>'archived'`, status, now, status, reason, status, status, status, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// --- 事务内历史证据读取（ConsecutiveClean/ConsecutiveFailures/LastCheck 的连接版）---

func consecutiveCleanConn(ctx context.Context, conn *sql.Conn, sourceID int64, kind string) int {
	rows, err := conn.QueryContext(ctx,
		`SELECT ok, digest_ok FROM checks WHERE source_id=? AND kind=? AND tier>=2 ORDER BY ts DESC, id DESC LIMIT 5`, sourceID, kind)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var ok bool
		var digestOK int
		if err := rows.Scan(&ok, &digestOK); err != nil {
			return n
		}
		if ok && digestOK == 1 {
			n++
			continue
		}
		break
	}
	return n
}

func consecutiveFailuresConn(ctx context.Context, conn *sql.Conn, sourceID int64, kind string) int {
	rows, err := conn.QueryContext(ctx,
		`SELECT ok FROM checks WHERE source_id=? AND kind=? AND tier>=2 ORDER BY ts DESC, id DESC LIMIT 5`, sourceID, kind)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var ok bool
		if err := rows.Scan(&ok); err != nil {
			return n
		}
		if ok {
			break
		}
		n++
	}
	return n
}

// lastCheckOKConn 判断某类型最近一次 tier>=2 探测是否成功（LastCheck 的连接版）。
func lastCheckOKConn(ctx context.Context, conn *sql.Conn, sourceID int64, kind string) bool {
	var ok bool
	err := conn.QueryRowContext(ctx,
		`SELECT ok FROM checks WHERE source_id=? AND kind=? ORDER BY (tier>=2) DESC, ts DESC, id DESC LIMIT 1`,
		sourceID, kind).Scan(&ok)
	return err == nil && ok
}

// observeFailuresConn 返回观察池口径两种类型的连续失败较大值。
func observeFailuresConn(ctx context.Context, conn *sql.Conn, sourceID int64) int {
	fail := 0
	for _, k := range allKindsHub {
		var sinceID int64
		if err := conn.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(id),0) FROM checks WHERE source_id=? AND kind=? AND tier>=2`,
			sourceID, k).Scan(&sinceID); err != nil {
			continue
		}
		rows, err := conn.QueryContext(ctx,
			`SELECT ok FROM checks WHERE source_id=? AND kind=? AND tier=1 AND id>? ORDER BY id DESC LIMIT 8`,
			sourceID, k, sinceID)
		if err != nil {
			continue
		}
		n := 0
		for rows.Next() {
			var ok bool
			if rows.Scan(&ok) != nil {
				break
			}
			if ok {
				break
			}
			n++
		}
		rows.Close()
		if n > fail {
			fail = n
		}
	}
	return fail
}

// allKindsHub 与 runner.allKinds 对齐（本包内副本，避免 import runner）。
var allKindsHub = []string{"docker", "ghcr", "github"}

// computeHubStatus 在事务内按原 applyInner 优先级计算最终状态：
// Tampered → blocked（最高） → blocked 恢复 → usable → pending/dead/degraded。
func computeHubStatus(ctx context.Context, conn *sql.Conn, id int64, cur Source,
	docker, github, ghcr int, res map[string]HubProbeResult, tier int, now int64,
	gens map[string]int64, tamperedKinds []string) (string, string) {

	// Tampered 最高：任一协议被篡改即 blocked，不继续执行恢复分支。
	// P0-3：安全信号来自两个通道——
	//   (1) 普通 Results 中 Tampered=true（AddCheck 成功，历史样本已落库）；
	//   (2) 独立 TamperedKinds（AddCheck 失败但 Tampered=true，不落历史，
	//       仅作为当前事务的封禁依据）。两条通道都在下面的守卫之后生效。
	for _, r := range res {
		if r.Tampered {
			return "blocked", "内容与官方摘要不一致"
		}
	}
	if len(tamperedKinds) > 0 {
		return "blocked", "内容与官方摘要不一致"
	}

	supports := func(kind string) bool {
		switch kind {
		case "docker":
			return docker == CapYes
		case "ghcr":
			return ghcr == CapYes
		case "github":
			return github == CapYes
		}
		return false
	}

	// blocked 恢复：连续 2 次干净探测。
	if cur.Status == "blocked" {
		clean := 0
		for _, k := range allKindsHub {
			if !supports(k) {
				continue
			}
			if n := consecutiveCleanConn(ctx, conn, id, k); n > clean {
				clean = n
			}
		}
		if clean < 2 {
			return "blocked", "校验恢复中：需连续 2 次一致"
		}
	}

	// 任一已确认类型此刻可用 → usable。
	for _, k := range allKindsHub {
		if !supports(k) {
			continue
		}
		if r, ok := res[k]; ok {
			if r.OK {
				return "usable", ""
			}
			continue
		}
		if lastCheckOKConn(ctx, conn, id, k) {
			return "usable", ""
		}
	}

	if docker != CapYes && github != CapYes && ghcr != CapYes {
		if docker == CapUnknown || github == CapUnknown || ghcr == CapUnknown {
			if tier == 1 && cur.Status == "pending" {
				if observeFailuresConn(ctx, conn, id) >= 6 {
					return "dead", "存活探测连续失败"
				}
				return cur.Status, "" // 观察池：JIT 抖动不降频
			}
			return "pending", "探测未拿到结论，等待复测"
		}
		return "dead", "没有任何协议探测通过"
	}

	if tier < 2 {
		if cur.Status == "usable" {
			return "degraded", "存活探测失败"
		}
		return cur.Status, ""
	}

	worst := 1 << 30
	seen := false
	for _, k := range allKindsHub {
		if !supports(k) {
			continue
		}
		seen = true
		if n := consecutiveFailuresConn(ctx, conn, id, k); n < worst {
			worst = n
		}
	}
	if !seen {
		return cur.Status, ""
	}
	if worst >= 3 {
		return "dead", "连续 3 次探测失败"
	}
	return "degraded", "探测失败，未达判死阈值"
}
