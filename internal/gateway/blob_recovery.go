package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// 本文件是 3.5.30 跨源 blob 恢复引擎（任务 C）。
// 状态机：QUALIFY→ACQUIRE→LOAD→VALIDATE_PREFIX→SELECT_TARGET→RANGE_FETCH→
// VALIDATE_HEADERS→APPEND→VERIFY_FULL→PUBLISH→ATOMIC_INDEX→OPEN_FD→SERVE。
//
// 设计边界：
//   - 资格只能来自真实 serveRegistry→ParsePath→serveBlob 的私有 claim；
//   - 恢复验证前绝不写客户端成功头/正文；
//   - 发布走恢复专用内容发布函数，不做 cache.Commit 的 stat 存在即去重；
//   - 不新增公开错误头，失败统一 Cache-Control: no-store + 固定日志/指标。

// recoveryQualified 是一次通过资格校验的恢复请求描述。
type recoveryQualified struct {
	cacheKey string
	identity string
	host     string // ParsedPath 原始规范 Host（不是 rememberedHost）
	repo     string // 去 Host 前缀仓库名
	digest   string // 完整 "sha256:<64hex>"
	sha      string // 纯 64hex
	maxBytes int64
}

// qualifyRecovery 只从真实请求路径与 Plan 取资格：重新解析当前路径，逐项比对
// 私有 claim、导出字段与 Plan。任意不符返回 ok=false，绝不进入恢复。
// 单靠 Plan 的导出 bool/ExpectSHA 不能授予资格：claim 只能由 ParsePath 的严格
// blob digest 分支设置，外部包无法用结构体字面量伪造。
func (g *Gateway) qualifyRecovery(r *http.Request, plan *adapter.Plan) (recoveryQualified, bool) {
	var q recoveryQualified
	if g == nil || g.regAd == nil || r == nil || plan == nil {
		return q, false
	}
	if r.Method != http.MethodGet || r.Header.Get("Range") != "" {
		return q, false
	}
	if !v2auth.IsRegistryRequest(r.Context()) {
		return q, false
	}
	parsed, err := g.regAd.ParsePath(r.URL.Path)
	if err != nil || parsed.Kind != registryadapter.KindBlob {
		return q, false
	}
	claimHost, claimRepo, claimDigest, ok := parsed.BlobClaim()
	if !ok || claimHost == "" || claimRepo == "" || claimDigest == "" {
		return q, false
	}
	// 逐项比对导出字段与 claim 快照：字段被改、借用另一路径都无效。
	if parsed.Host != claimHost || parsed.Name != claimRepo || parsed.Ref != claimDigest {
		return q, false
	}
	// Plan 一致性：blob / immutable / cacheable / 非 no-store / Repo、Ref、ExpectSHA。
	if !plan.Registry || plan.ResourceKind != adapter.ResourceBlob ||
		!plan.Immutable || !plan.Cacheable || plan.NoStore {
		return q, false
	}
	if plan.Repo != claimRepo || plan.Ref != claimDigest {
		return q, false
	}
	sha := strings.TrimPrefix(claimDigest, "sha256:")
	if !validRecoverySha(sha) || !strings.EqualFold(plan.ExpectSHA, sha) {
		return q, false
	}
	maxBytes := g.limitFor(plan)
	if maxBytes <= 0 {
		return q, false
	}
	q = recoveryQualified{
		cacheKey: plan.CacheKey,
		identity: cache.RecoveryIdentityFor(plan.CacheKey, claimHost, claimRepo, claimDigest),
		host:     claimHost,
		repo:     claimRepo,
		digest:   claimDigest,
		sha:      sha,
		maxBytes: maxBytes,
	}
	return q, true
}

func validRecoverySha(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(strings.ToLower(s))
	return err == nil
}

// recoveryResponseVerdict 是一次上游响应头对当前 prefix 的裁决。
type recoveryResponseVerdict int

const (
	recoveryAccept        recoveryResponseVerdict = iota // 头合法，可以接续读取
	recoveryRestartTarget                                // 200/412/416 合法 N<=Have：本目标要求零起
	recoveryProtocolError                                // 头非法/404/401/403/429/5xx：按目标协议错误轮转
	recoveryNoStore                                      // 响应 no-store/private：不 append、不持久化，安全失败
)

// singleRecoveryHeader 取单值语义的头：重复出现（多值）时按协议错误处理，
// 避免用 hdr.Get() 静默只看第一行而让第二行改变解析结果。
func singleRecoveryHeader(hdr http.Header, name string) (string, bool) {
	vs := hdr.Values(name)
	if len(vs) > 1 {
		return "", false
	}
	if len(vs) == 0 {
		return "", true
	}
	return vs[0], true
}

// recoveryCacheControlForbidden 逐值检查 Cache-Control/Pragma：任一值含
// no-store/private 即判不可缓存。hdr.Get() 只看第一行，会漏掉第二行
// "Cache-Control: no-store"，因此必须遍历 Values。
func recoveryCacheControlForbidden(hdr http.Header) bool {
	for _, name := range []string{"Cache-Control", "Pragma"} {
		for _, v := range hdr.Values(name) {
			v = strings.ToLower(v)
			if strings.Contains(v, "no-store") || strings.Contains(v, "private") {
				return true
			}
		}
	}
	return false
}

// validateRecoveryResponse 对一次上游响应做严格头校验（R07/R09/R10/R11）。
// have=0 只接受严格完整 200（CL 必须等于 total）或严格完整 206
// （start=0/end=total-1/total 固定/CL=total/identity）；200 忽略 Range 只用于
// have>0 的 restart-required，不用于 have=0 合法完整响应。
// have>0 只接受严格 206（start=have/end=total-1/total 固定/CL=total-have/identity）。
// 416 只在严格 `bytes */N` 且 N<=Have 时 restart-required。
// Cache-Control/Pragma 逐值检查（多值任一段含 no-store/private 即拒）；
// Content-Encoding/Type/Range/Length 重复出现视为协议错误。
func validateRecoveryResponse(status int, hdr http.Header, have, total int64) recoveryResponseVerdict {
	if recoveryCacheControlForbidden(hdr) {
		return recoveryNoStore
	}
	enc, ok := singleRecoveryHeader(hdr, "Content-Encoding")
	if !ok {
		return recoveryProtocolError
	}
	enc = strings.ToLower(strings.TrimSpace(enc))
	if enc != "" && enc != "identity" {
		return recoveryProtocolError
	}
	ct, ok := singleRecoveryHeader(hdr, "Content-Type")
	if !ok {
		return recoveryProtocolError
	}
	if strings.HasPrefix(strings.ToLower(ct), "multipart/") {
		return recoveryProtocolError
	}

	if have == 0 {
		switch status {
		case http.StatusOK:
			cl, ok := singleRecoveryHeader(hdr, "Content-Length")
			if !ok {
				return recoveryProtocolError
			}
			if cl != "" {
				n, err := strconv.ParseInt(cl, 10, 64)
				if err != nil || n != total {
					return recoveryProtocolError
				}
			}
			return recoveryAccept
		case http.StatusPartialContent:
			cr, ok := singleRecoveryHeader(hdr, "Content-Range")
			if !ok {
				return recoveryProtocolError
			}
			start, end, t, err := parseContentRange(cr)
			if err != nil || start != 0 || end != total-1 || t != total {
				return recoveryProtocolError
			}
			cl, ok := singleRecoveryHeader(hdr, "Content-Length")
			if !ok {
				return recoveryProtocolError
			}
			if cl != "" {
				n, err := strconv.ParseInt(cl, 10, 64)
				if err != nil || n != total {
					return recoveryProtocolError
				}
			}
			return recoveryAccept
		default:
			return recoveryProtocolError
		}
	}

	switch status {
	case http.StatusPartialContent:
		cr, ok := singleRecoveryHeader(hdr, "Content-Range")
		if !ok {
			return recoveryProtocolError
		}
		start, end, t, err := parseContentRange(cr)
		if err != nil || start != have || end != total-1 || t != total {
			return recoveryProtocolError
		}
		cl, ok := singleRecoveryHeader(hdr, "Content-Length")
		if !ok {
			return recoveryProtocolError
		}
		if cl != "" {
			n, err := strconv.ParseInt(cl, 10, 64)
			if err != nil || n != total-have {
				return recoveryProtocolError
			}
		}
		return recoveryAccept
	case http.StatusOK, http.StatusPreconditionFailed:
		// 忽略 Range 的全量响应或 412：零追加，要求零起一次。
		return recoveryRestartTarget
	case http.StatusRequestedRangeNotSatisfiable:
		cr, ok := singleRecoveryHeader(hdr, "Content-Range")
		if !ok {
			return recoveryProtocolError
		}
		v := strings.TrimSpace(cr)
		if !strings.HasPrefix(v, "bytes */") {
			return recoveryProtocolError
		}
		n, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(v, "bytes */")), 10, 64)
		if err != nil || n < 0 || n > have {
			return recoveryProtocolError
		}
		return recoveryRestartTarget
	default:
		return recoveryProtocolError
	}
}

// recoveryMetaMatches 校验磁盘 meta 的字段与本次资格一致；任一项不符即丢弃。
func recoveryMetaMatches(m *cache.RecoveryMeta, q recoveryQualified) bool {
	if m == nil {
		return false
	}
	if m.CacheKey != q.cacheKey || m.LogicalHost != q.host ||
		m.Repo != q.repo || m.Digest != q.digest {
		return false
	}
	return m.Total > 0 && m.Have >= 0 && m.Have <= m.Total && m.Total <= q.maxBytes
}

// isTerminalTargetError 判定「最高优先级终止」错误：父取消/scope 耗尽/budget/
// 本地出站错误/超大响应。它们必须先于 generalPolicy 命中，立即终止且零后继。
// 与 generalPolicy 正交：即使错误链里同时含 ErrPolicyMissing，也不得继续拨号。
func isTerminalTargetError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	if sc := unified.FromContext(ctx); sc != nil && (sc.Exhausted() || sc.Err() != nil) {
		return true
	}
	if unified.IsBudgetExhausted(err) {
		return true
	}
	if IsLocalEgressError(err) {
		return true
	}
	var tl *tooLargeError
	return errors.As(err, &tl)
}

// isRelayableTargetError 判定错误是否属于 P1 顺序链可接力的局部错误集合。
// 优先级：父取消/预算/本地出站/超大最高（isTerminalTargetError）；接着
// redirect 三个 sentinel；再判一般 policy missing；最后才是 isSourceFault
// 剔除 localError/tooLarge/父ctx/budget 后的网络错误。
func isRelayableTargetError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	// 本地出站错误（含 LocalEgressError 与 Unwrap 链）不是源故障，绝不接力。
	// gateway.go settleTarget 早退覆盖非流式路径，这里覆盖流式路径。
	if isTerminalTargetError(ctx, err) {
		return false
	}
	var le *localError
	if errors.As(err, &le) {
		return false
	}
	// redirect sentinel 先于一般 policy missing 判定。
	if errors.Is(err, ErrRedirectTargetUntrusted) ||
		errors.Is(err, ErrRedirectTargetDisabled) ||
		errors.Is(err, ErrRedirectTargetRetired) {
		return true
	}
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		return false
	}
	return isSourceFault(err)
}

// recoveryTargetRelayable 是恢复链的接力判定。候选源因跨 Origin 重定向被
// GW-02 拒绝时返回 ErrPolicyMissing，这是该源不可用，不是官方策略缺失；
// 恢复链必须继续尝试下一个目标，否则一个候选源的拒绝会让整个恢复 502。
func recoveryTargetRelayable(ctx context.Context, sourceID int64, err error) bool {
	if isTerminalTargetError(ctx, err) {
		return false
	}
	if isRelayableTargetError(ctx, err) {
		return true
	}
	return sourceID > 0 && errors.Is(err, v2auth.ErrPolicyMissing)
}

// authCancelArbitration 在认证出口按冻结优先级裁决应返回的错误。
// 返回 nil 表示这是真实认证错误，调用方保持旧行为。
//
//	① budget/scope exhausted → budget 错误
//	② 原始父请求取消/截止 → 父 context 的原因（用 context.Cause，不猜 DeadlineExceeded）
//	③ attempt 已结束 → 保留 attempt 取消/timeout 错误链交上层分类
//	④ 其余 → nil
func authCancelArbitration(attemptCtx context.Context, authErr error) error {
	if unified.IsBudgetExhausted(authErr) {
		return authErr
	}
	if sc := unified.FromContext(attemptCtx); sc != nil {
		if sc.Exhausted() {
			return &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
		}
		if sc.Err() != nil {
			if cause := context.Cause(sc.Context()); cause != nil {
				return cause
			}
			return sc.Err()
		}
	}
	if attemptCtx != nil && attemptCtx.Err() != nil {
		if cause := context.Cause(attemptCtx); cause != nil && cause != attemptCtx.Err() {
			return cause
		}
		return attemptCtx.Err()
	}
	return nil
}

// -- 恢复请求响应头辅助 --

// clearRecoverySuccessHeaders 清掉任何可能残留的成功头，确保失败响应不会
// 被边缘当成部分成功。错误码只写日志/指标，不新增公开 X-ML-Error。
func clearRecoverySuccessHeaders(h http.Header) {
	for _, k := range []string{
		"Content-Length", "ETag", "Last-Modified", "Content-Range",
		"Docker-Content-Digest", "Accept-Ranges", "X-ML-Cache", "X-ML-Source",
	} {
		h.Del(k)
	}
	noStore(h)
}

// writeRecoveryOKHeaders 写恢复成功的响应头。commit（写头）只应在
// recoveryAccept（no-store/协议/长度判定全部通过）之后调用一次。
func (g *Gateway) writeRecoveryOKHeaders(w http.ResponseWriter, plan *adapter.Plan, q recoveryQualified, total int64) {
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(total, 10))
	h.Set("Docker-Content-Digest", q.digest)
	h.Set("Accept-Ranges", "bytes")
	h.Set("X-ML-Cache", "RECOVER")
	g.cacheHeadersPlan(h, plan)
	w.WriteHeader(http.StatusOK)
}

// writeRecoveryError 在成功头之前统一写失败：no-store + 指定状态。
func writeRecoveryError(w http.ResponseWriter, code int, msg string) {
	if w == nil {
		return
	}
	h := w.Header()
	clearRecoverySuccessHeaders(h)
	h.Set("Content-Type", "text/plain; charset=utf-8")
	http.Error(w, msg, code)
}

// recoveryFailure 让 fetchLoop 把 HTTP 错误状态带回主入口统一写出，
// 避免重复写状态或需要额外的公开头哨兵。
type recoveryFailure struct {
	code  int
	msg   string
	cause error
}

func (e *recoveryFailure) Error() string {
	if e.msg != "" {
		return e.msg
	}
	if e.cause != nil {
		return e.cause.Error()
	}
	return "恢复失败"
}

func (e *recoveryFailure) Unwrap() error { return e.cause }

// recoveryPendingFailure 的前缀已经同步 checkpoint；错误响应不交付字节，
// 但断流/取消后保留这份可在下次按可信摘要重新验证的进度。
type recoveryPendingFailure struct{ error }

// -- 恢复专用内容发布 --

// publishRecoveryBlob 把已经全文校验通过的 part 发布到 blob 路径并建索引。
// 与 cache.Commit 的关键差异：同 blob 锁内，若目标 sha 文件已存在，必须打开
// 实际文件核长度=total 且完整重算 SHA256=digest；匹配才允许去重并在同一事务
// 建索引，不匹配 fail closed（保留已验证 part、不建索引、不覆盖共享 blob）。
func (g *Gateway) publishRecoveryBlob(w http.ResponseWriter, plan *adapter.Plan, q recoveryQualified, partPath string, total int64) (*os.File, bool) {
	f, err := g.publishRecoveryBlobResult(plan, q, partPath, total, nil, nil)
	if err != nil {
		var rf *recoveryFailure
		if errors.As(err, &rf) {
			writeRecoveryError(w, rf.code, rf.msg)
		} else {
			writeRecoveryError(w, http.StatusInternalServerError, "500 恢复发布失败")
		}
		return nil, false
	}
	return f, true
}

// publishRecoveryBlobResult 不接触 ResponseWriter，已发头冷流可安全调用。
// owned!=nil 时移交 session inode；兼容手造 part 的调用仍走独立临时文件 copy。
func (g *Gateway) publishRecoveryBlobResult(plan *adapter.Plan, q recoveryQualified, partPath string, total int64, owned *cache.RecoverySession, entry *store.CacheEntry) (*os.File, error) {
	fail := func(code int, msg string, err error) (*os.File, error) {
		return nil, &recoveryFailure{code: code, msg: msg, cause: err}
	}
	unlock := g.cache.LockBlob(q.sha)
	defer unlock()
	dst := g.cache.BlobPath(q.sha)
	if dst == "" {
		return fail(http.StatusInternalServerError, "500 恢复发布失败", nil)
	}
	var ready *os.File
	if _, err := os.Lstat(dst); err == nil {
		// 长度与摘要都读取同一个真实 FD，不使用路径 stat 结果作为信任依据。
		f, err := os.OpenFile(dst, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return fail(http.StatusBadGateway, "502 恢复目标校验失败", err)
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Size() != total {
			f.Close()
			return fail(http.StatusBadGateway, "502 恢复目标校验失败", err)
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		if err != nil || n != total || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), q.sha) {
			f.Close()
			return fail(http.StatusBadGateway, "502 恢复目标校验失败", err)
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			f.Close()
			return fail(http.StatusInternalServerError, "500 恢复文件打开失败", err)
		}
		// 也覆盖上一请求 rename 后目录 Sync 失败留下的无索引孤儿。
		if err := recoverySyncDir(filepath.Dir(dst)); err != nil {
			f.Close()
			return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
		}
		ready = f
	} else if !os.IsNotExist(err) {
		return fail(http.StatusInternalServerError, "500 恢复目标读取失败", err)
	} else {
		if owned != nil {
			if err := owned.Publish(dst, total); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
		} else {
			tmp, err := g.cache.CreateTemp()
			if err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			tmpName := tmp.Name()
			defer func() { _ = tmp.Close(); _ = os.Remove(tmpName); g.cache.ForgetTemp(tmpName) }()
			src, err := os.Open(partPath)
			if err != nil {
				return fail(http.StatusInternalServerError, "500 恢复源丢失", err)
			}
			n, err := io.Copy(tmp, src)
			_ = src.Close()
			if err != nil || n != total {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := tmp.Chmod(0o444); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := tmp.Sync(); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := tmp.Close(); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := os.Rename(tmpName, dst); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
			if err := recoverySyncDir(filepath.Dir(dst)); err != nil {
				return fail(http.StatusInsufficientStorage, "507 恢复落盘失败", err)
			}
		}
		f, err := g.cache.Open(q.sha)
		if err != nil {
			return fail(http.StatusInternalServerError, "500 恢复文件打开失败", err)
		}
		ready = f
	}
	if entry == nil {
		entry = &store.CacheEntry{Key: plan.CacheKey, SHA256: q.sha, Size: total, ContentType: "application/octet-stream", Upstream: plan.Upstream.String(), CreatedAt: g.now().Unix(), TTL: int64(entryTTL(plan)), Verify: store.VerifyVerified}
	}
	if err := g.st.CachePutRecoveryAtomic(*entry); err != nil {
		ready.Close()
		return fail(http.StatusInternalServerError, "500 恢复索引失败", err)
	}
	return ready, nil
}

// recoverySyncDir 刷目录项；不支持时降级（与 cache.syncDir 语义一致）。
var recoveryDirSyncWarn sync.Once

var recoverySyncDir = func(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		if strings.Contains(err.Error(), "invalid argument") || strings.Contains(err.Error(), "not supported") {
			recoveryDirSyncWarn.Do(func() {
				fmt.Fprintf(os.Stderr, "警告: 恢复发布目录 fsync 不支持，缺少目录项持久性保证: %v\n", err)
			})
			return nil
		}
		return err
	}
	return nil
}

// recoveryPartPathFromRoot 由 CacheRoot 推导新 namespace 的 part 路径。
func (g *Gateway) recoveryPartPath(identity string) string {
	return filepath.Join(g.CacheRoot(), "blob-recovery-v1", identity+".part")
}

// coldRecovery 是冷单源 blob 在写响应头前建立的恢复点。
// 数据先写 session（真实 n 计 Have），再写客户端；退出前最后 checkpoint。
type coldRecovery struct {
	sess *cache.RecoverySession
	q    recoveryQualified
	meta *cache.RecoveryMeta

	have           int64
	since          int64
	asyncProgress  bool
	lastCheckpoint time.Time
	failed         bool
	completed      bool
}

// 主流断点续传语义：进度只做「尽力而为」，热路径不做任何持久化屏障。
// meta 定期写一次（不 fsync），崩溃后进度最多退回到上次保存点；
// 内容正确性由 prefixSHA 与完成时的整份 digest 兜底，不靠 durable 前缀。
// 这两个常量只决定「多久写一次进度」，不再是持久化窗口。
const (
	recoveryProgressInterval = time.Second
	recoveryProgressBytes    = 64 << 20
)

// saveProgress 只把当前进度写进 meta 槽（不 fsync、不等待落盘），
// 因此不会在正文热路径上引入磁盘屏障。
func (r *coldRecovery) saveProgress() error {
	if r == nil || r.failed || r.completed || r.have <= 0 || r.since == 0 {
		return nil
	}
	m := newRecoveryMetaFor(r.q, r.meta.Total, r.have, r.meta.LastSourceKind, "")
	m.Mixed = r.meta.Mixed
	m.LastSourceID = r.meta.LastSourceID
	m.LastEndpointID = r.meta.LastEndpointID
	m.Samples = r.meta.Samples
	var err error
	if r.asyncProgress {
		err = r.sess.SaveProgressAsync(m)
	} else {
		err = r.sess.SaveProgress(m)
	}
	if err != nil {
		return err
	}
	r.meta = m
	r.lastCheckpoint = time.Now()
	r.since = 0
	return nil
}

func newColdRecovery(sess *cache.RecoverySession, q recoveryQualified, total int64) *coldRecovery {
	// 冷建恢复点必须一开始就带完整身份字段：下次请求 recoveryMetaMatches
	// 逐项硬比较 CacheKey/LogicalHost/Repo/Digest，缺任一项都会必然 false
	// 而被 Drop，导致 P2/P3 跨请求恢复主链路失效。
	return &coldRecovery{
		sess: sess,
		q:    q,
		meta: newRecoveryMetaFor(q, total, 0, "official", ""),

		lastCheckpoint: time.Now(),
	}
}

// newRecoveryMetaFor 生成带完整身份字段的新 namespace meta；冷建与
// checkpoint/recoveryFetchLoop 共用，保证身份字段不被覆盖丢失。
func newRecoveryMetaFor(q recoveryQualified, total, have int64, sourceKind, prefixSHA string) *cache.RecoveryMeta {
	return &cache.RecoveryMeta{
		Version:        cache.RecoveryVersion,
		IdentitySHA256: q.identity,
		CacheKey:       q.cacheKey,
		LogicalHost:    q.host,
		Repo:           q.repo,
		Digest:         q.digest,
		Total:          total,
		Have:           have,
		PrefixSHA256:   prefixSHA,
		UpdatedUnix:    time.Now().Unix(),
		LastSourceKind: sourceKind,
	}
}

// append 只写盘；进度按时间/字节间隔保存，且不等待落盘。
func (r *coldRecovery) append(b []byte) error {
	n, err := r.sess.Append(b)
	if n > 0 {
		r.have += int64(n)
		r.since += int64(n)
	}
	if err != nil {
		return err
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	// 主流语义：不做持久化屏障，也不为未确认进度背压；只是定期把进度
	// 写进 meta 槽（页缓存），崩溃后最多退回到上一次保存点。
	if r.have < r.meta.Total && (time.Since(r.lastCheckpoint) >= recoveryProgressInterval || r.since >= recoveryProgressBytes) {
		return r.saveProgress()
	}
	return nil
}

func (r *coldRecovery) checkpoint() error {
	if r == nil || r.failed || r.completed || r.have <= 0 || r.since == 0 {
		return nil
	}
	// checkpoint 从 r.q 同步完整身份字段，禁止落盘丢身份的 meta。
	m := newRecoveryMetaFor(r.q, r.meta.Total, r.have, r.meta.LastSourceKind, "")

	m.Mixed = r.meta.Mixed
	m.LastSourceID = r.meta.LastSourceID
	m.LastEndpointID = r.meta.LastEndpointID
	m.Samples = r.meta.Samples
	if err := r.sess.Checkpoint(m); err != nil {
		return err
	}
	r.meta = m
	r.lastCheckpoint = time.Now()
	r.since = 0
	return nil
}

// failAndDrop 废弃本次恢复记录：写盘短写/错误后不再承诺 P3。
func (r *coldRecovery) failAndDrop() {
	if r == nil || r.failed {
		return
	}
	r.failed = true
	_ = r.sess.Drop()
}

// release 退出前最后 checkpoint（若符合条件）并释放会话。
func (r *coldRecovery) release() {
	if r == nil {
		return
	}
	if !r.failed && r.have > 0 {
		_ = r.checkpoint()
	}
	r.sess.Release()
}

// waitReaderDone 在 reader done 屏障处有界等待读取 goroutine 退出。
func waitReaderDone(done <-chan struct{}, timeout time.Duration) bool {
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// -- 恢复引擎主入口 --

// importLegacyRecovery 在恢复引擎 LOAD 阶段把旧 3.5.29 partial 当作不可信
// provisional 字节导入当前身份的 session（R06）。total 只取旧 partial 的
// 本地 meta.Size；绝不解析或拨号旧 metadata URL。导入成功后再按新身份补齐
// 身份字段并重载校验，交由恢复链补足剩余字节、全文可信 SHA 才交付。
// 任一失败按原语义回退普通冷流。
func (g *Gateway) importLegacyRecovery(plan *adapter.Plan, q recoveryQualified, sess *cache.RecoverySession) bool {
	if plan == nil || sess == nil || g.cache == nil {
		return false
	}
	pm, ok := g.cache.ReadPartial(plan.CacheKey)
	if !ok || pm == nil || pm.Size <= 0 || pm.Size > q.maxBytes || pm.Have <= 0 || pm.Have > pm.Size {
		return false
	}
	imported, err := sess.ImportLegacy(plan.CacheKey, pm.Size)
	if err != nil || imported == nil || imported.Have <= 0 || imported.Have > imported.Total {
		return false
	}
	// ImportLegacy 只写入 CacheKey/Total/Have/Prefix；按新身份补齐身份字段，
	// 前缀 hash 与 Have 已由 cache 原语在锁内计算，这里原样保留。
	// LastSourceKind 只能取 official/candidate（validateRecoveryMeta 约束）。
	full := newRecoveryMetaFor(q, imported.Total, imported.Have, "candidate", imported.PrefixSHA256)
	full.Mixed = true
	return sess.Checkpoint(full) == nil
}

// tryRecovery 在 serveBlob 的冷路径（GET、无客户端 Range、缓存未命中）调用。
// 返回 handled=true 表示已完整处理并写好响应，调用方必须立即返回。
func (g *Gateway) tryRecovery(w http.ResponseWriter, r *http.Request, plan *adapter.Plan) bool {
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		return false
	}
	if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
		writeRecoveryError(w, http.StatusServiceUnavailable, "503 预算耗尽")
		return true
	}

	lockStart := time.Now()
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		if r.Context().Err() != nil {
			writeRecoveryError(w, http.StatusRequestTimeout, "408 请求取消")
			return true
		}
		return false
	}
	metrics.RecoveryLockWait(time.Since(lockStart))
	defer sess.Release()

	meta, reader, err := sess.Load(q.identity)
	if err == nil {
		// Load 自己记账：总耗时、前缀重算字节数与哈希耗时、fsync 合计。
		// 记「真的干了活」的 Load：载入了状态（meta!=nil），或读到并重算了
		// 前缀却发现哈希不符（meta==nil 但 prefix>0，这是最需要诊断的一类）。
		// 没有 meta 的空 Load 只需几微秒，记进来只会稀释 p50。
		if st := sess.LastLoadStats(); meta != nil || st.PrefixBytes > 0 {
			metrics.RecoveryLoad(st.Total, st.PrefixBytes, st.Hash, st.Sync)
		}
	}
	if err != nil {
		// 只有「确认不可用」才 Drop：meta 结构非法、身份不符、inode 不匹配。
		// 瞬时 IO（EACCES/EIO）与真损坏都无法从错误里区分，删掉可能正是别人
		// 有效的进度，所以 fail closed 保留，等下一次 Load 再判。
		if errors.Is(err, cache.ErrRecoveryMeta) {
			_ = sess.Drop()
		} else {
			metrics.RecoveryStateKeptOnError()
			log.Printf("恢复 Load 读失败，保留状态: %v (%s)", logging.SafeErr(err), logging.SanitizeKey(plan.CacheKey))
		}
		return false
	}
	// LOAD 阶段：新 namespace 无 meta 但旧 partial 存在且请求符合 blob 恢复
	// 资格时，把旧 provisional 字节导入当前身份 session；不解析旧 URL。
	if meta == nil && reader == nil && g.importLegacyRecovery(plan, q, sess) {
		meta, reader, err = sess.Load(q.identity)
		if err == nil {
			// legacy 导入后这次 Load 会重算导入前缀的哈希，同样是续传延迟，
			// 必须单独记账，否则导入型续传在指标里是空白。
			if st := sess.LastLoadStats(); meta != nil || st.PrefixBytes > 0 {
				metrics.RecoveryLoad(st.Total, st.PrefixBytes, st.Hash, st.Sync)
			}
		}
		if err != nil {
			if errors.Is(err, cache.ErrRecoveryMeta) {
				_ = sess.Drop()
			} else {
				metrics.RecoveryStateKeptOnError()
				log.Printf("恢复 Load 读失败，保留状态: %v (%s)", logging.SafeErr(err), logging.SanitizeKey(plan.CacheKey))
			}
			return false
		}
	}
	if !recoveryMetaMatches(meta, q) || reader == nil {
		_ = sess.Drop()
		return false
	}
	defer reader.Close()

	total, have := meta.Total, meta.Have
	if g.lowDisk() {
		_ = sess.Drop()
		writeRecoveryError(w, http.StatusInsufficientStorage, "507 磁盘空间不足")
		return true
	}

	// 方案 B：GET 请求在第一个 accept（no-store 判定已过）后就把已校验前缀
	// 流式发给客户端，尾部边补边发。HEAD 或非流式调用不创建 stream。
	var stream *recoveryStream
	if r.Method == http.MethodGet && have < total {
		stream = &recoveryStream{w: w, plan: plan, q: q, total: total, prefix: reader, have: have}
	}

	if have < total {
		have, err = g.recoveryFetchLoop(w, r, plan, q, sess, have, total, meta, stream)
		if err != nil {
			// 已经写了 200 并发出部分正文：无法再改 HTTP 状态，只能截断连接，
			// 客户端按 SHA/长度校验失败后重试（由恢复状态兜底）。
			if stream != nil && stream.committed {
				metrics.BlobRecoveryStreamTruncated()
			}
			var pending *recoveryPendingFailure
			if !errors.As(err, &pending) {
				_ = sess.Drop()
			}
			var rf *recoveryFailure
			if errors.As(err, &rf) {
				if stream == nil || !stream.committed {
					writeRecoveryError(w, rf.code, rf.msg)
				}
			} else if stream == nil || !stream.committed {
				writeRecoveryError(w, http.StatusBadGateway, "502 恢复失败")
			}
			return true
		}
	}

	sha, digestErr := sess.Digest()
	if digestErr != nil || sha != q.sha {
		metrics.BlobRecoveryDigestMismatch()
		_ = sess.Drop()
		if stream != nil && stream.committed {
			// 正文已发出，无法撤回；截断由客户端摘要校验兜底。
			metrics.BlobRecoveryStreamTruncated()
		} else {
			writeRecoveryError(w, http.StatusBadGateway, "502 恢复内容摘要不符")
		}
		return true
	}

	pubStart := time.Now()
	f, pubErr := g.publishRecoveryBlobResult(plan, q, g.recoveryPartPath(q.identity), total, sess, nil)
	metrics.RecoveryPublish(time.Since(pubStart))
	if pubErr != nil {
		_ = sess.Drop()
		if stream != nil && stream.committed {
			// 正文已发且摘要已核对通过，发布失败只影响缓存落盘，不影响本次响应。
			metrics.BlobRecoveryStreamTruncated()
			return true
		}
		var rf *recoveryFailure
		if errors.As(pubErr, &rf) {
			writeRecoveryError(w, rf.code, rf.msg)
		} else {
			writeRecoveryError(w, http.StatusInternalServerError, "500 恢复发布失败")
		}
		return true
	}
	defer f.Close()
	_ = sess.Drop()

	metrics.BlobRecoveryServe()
	metrics.BlobRecoveryBytes(have)

	// 流式路径已在 accept 后写过 200 与全文；非流式路径在此一次性写头。
	if stream == nil || !stream.committed {
		g.writeRecoveryOKHeaders(w, plan, q, total)
		if r.Method == http.MethodGet {
			_, _ = io.Copy(w, io.NewSectionReader(f, 0, total))
		}
	}
	return true
}

// recoveryStream 承载方案 B 的流式输出状态。tryRecovery 在 GET 时创建并
// 传给 recoveryFetchLoop；nil 表示不流式（HEAD 或不关心首字节的调用）。
// committed 在第一个 recoveryAccept（no-store/协议/长度判定全过）后置位，
// 此后不可再回退写错误状态，只能截断让客户端重试。
type recoveryStream struct {
	w         http.ResponseWriter
	plan      *adapter.Plan
	q         recoveryQualified
	total     int64
	prefix    io.Reader // Load 返回的 part 句柄，已 Seek(0)，前 have 字节已校验
	have      int64
	committed bool
	flushed   bool
}

// flush 强制把已写的头/正文冲刷到客户端。net/http 对写缓冲区（约 4KB）
// 内的小响应会延迟到 handler 返回才发送；小前缀场景必须显式 Flush，
// 否则方案 B 的首字节收益会被缓冲吃掉。
func (s *recoveryStream) flush() {
	if s == nil || s.flushed {
		return
	}
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
		s.flushed = true
	}
}

// commit 写 200 成功头并把已校验前缀发给客户端。只能在 accept 后调用一次。
func (s *recoveryStream) commit(g *Gateway) error {
	if s == nil || s.committed {
		return nil
	}
	g.writeRecoveryOKHeaders(s.w, s.plan, s.q, s.total)
	s.committed = true
	if s.prefix != nil && s.have > 0 {
		if _, err := io.CopyN(s.w, s.prefix, s.have); err != nil {
			return err
		}
	}
	s.flush() // 让首字节立即到达客户端，不受 4KB 缓冲延迟
	return nil
}

// send 在 commit 之后把补到的尾部块同步发给客户端。
func (s *recoveryStream) send(p []byte) error {
	if s == nil || !s.committed || len(p) == 0 {
		return nil
	}
	if _, err := s.w.Write(p); err != nil {
		return err
	}
	return nil
}

// recoveryFetchLoop 完成 SELECT_TARGET→RANGE_FETCH→VALIDATE_HEADERS→APPEND→checkpoint。
// 返回更新后的 have；成功时 have==total。
func (g *Gateway) recoveryFetchLoop(w http.ResponseWriter, r *http.Request, plan *adapter.Plan, q recoveryQualified, sess *cache.RecoverySession, have, total int64, meta *cache.RecoveryMeta, stream *recoveryStream) (result int64, retErr error) {
	targets := g.targets(plan, nil)
	if len(targets) == 0 {
		return have, errors.New("恢复没有可用目标")
	}
	restart := make([]fetchTarget, 0, len(targets))
	lastErr := error(nil)
	progress := newColdRecovery(sess, q, total)
	progress.asyncProgress = true
	progress.have = have
	copyMeta := *meta
	progress.meta = &copyMeta
	defer func() {
		var rf *recoveryFailure
		if errors.As(retErr, &rf) {
			return
		} // 协议/no-store/磁盘故障不保留记录
		// 完整成功时 Publish 会自己完成 data sync/rename/目录 sync；这里再 checkpoint
		// 只会把整份文件多 fdatasync 一次，并在并发完成时放大 fsync 排队。成功路径
		// 直接交给 Publish；只有中断/错误路径才保存进度以便续传。
		if retErr == nil {
			return
		}
		if err := progress.checkpoint(); err != nil {
			retErr = &recoveryFailure{code: http.StatusInsufficientStorage, msg: "507 恢复检查点失败", cause: err}
		} else if progress.have > 0 {
			retErr = &recoveryPendingFailure{retErr}
		}
	}()

	appendChecked := func(t fetchTarget, buf []byte) error {
		progress.meta.LastSourceKind = recoverySourceKind(t)
		progress.meta.LastSourceID = sourceIDFor(t)
		progress.meta.LastEndpointID = sourceIDFor(t)
		progress.meta.Mixed = true
		err := progress.append(buf)
		have = progress.have
		if err != nil {
			return &recoveryFailure{code: http.StatusInsufficientStorage, msg: "507 恢复写盘/检查点失败", cause: err}
		}
		return nil
	}

	readBody := func(t fetchTarget, resp *http.Response, remain int64) error {
		defer resp.Body.Close()
		var body io.Reader = resp.Body
		if resp.StatusCode == http.StatusPartialContent {
			body = newSwitchBody(resp.Body, remain, resp.ContentLength < 0, switchBodyEOFTimeout)
		}
		buf := make([]byte, 64<<10)
		for remain > 0 {
			n, rerr := body.Read(buf)
			if n > 0 {
				if int64(n) > remain {
					return errors.New("恢复响应超长")
				}
				if aerr := appendChecked(t, buf[:n]); aerr != nil {
					return aerr
				}
				if serr := stream.send(buf[:n]); serr != nil {
					return serr
				}
				remain -= int64(n)
			}
			if rerr != nil {
				if errors.Is(rerr, io.EOF) {
					break
				}
				return rerr
			}
		}
		if remain != 0 {
			return fmt.Errorf("恢复响应短读: remain=%d", remain)
		}
		return nil
	}

	for _, t := range targets {
		if r.Context().Err() != nil {
			return have, r.Context().Err()
		}
		if sc := unified.FromContext(r.Context()); sc != nil && sc.Exhausted() {
			return have, &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
		}
		resp, err := g.recoveryFetch(r.Context(), plan, t, have, total)
		if err != nil {
			if recoveryTargetRelayable(r.Context(), sourceIDFor(t), err) {
				lastErr = err
				continue
			}
			return have, err
		}
		verdict := validateRecoveryResponse(resp.StatusCode, resp.Header, have, total)
		switch verdict {
		case recoveryNoStore:
			resp.Body.Close()
			// 响应 no-store/private：不 append、不持久化该响应字节。
			return have, &recoveryFailure{code: http.StatusBadGateway, msg: "502 响应不可缓存，恢复中止"}
		case recoveryRestartTarget:
			resp.Body.Close()
			restart = append(restart, t)
			continue
		case recoveryProtocolError:
			resp.Body.Close()
			lastErr = &upstreamError{Code: resp.StatusCode, RetryAfter: retryAfterHeader(resp.Header)}
			continue
		}
		// 第一个 accept（no-store/协议/长度判定全过）：此刻才提交 200 与已校验前缀。
		if cerr := stream.commit(g); cerr != nil {
			resp.Body.Close()
			return have, cerr
		}
		if rerr := readBody(t, resp, total-have); rerr != nil {
			return have, rerr
		}
		if have == total {
			return have, nil
		}
	}

	// 所有续传候选都没补齐，且有 restart-required 目标：全局零起最多一次。
	if len(restart) > 0 {
		t := restart[0]
		metrics.RecoveryStateReset("restart_required")
		if err := sess.Reset(); err != nil {
			return 0, err
		}
		have = 0
		progress.have, progress.since = 0, 0
		progress.lastCheckpoint = time.Now()
		progress.meta = newRecoveryMetaFor(q, total, 0, recoverySourceKind(t), "")
		resp, err := g.recoveryFetch(r.Context(), plan, t, 0, total)
		if err != nil {
			return have, err
		}
		if verdict := validateRecoveryResponse(resp.StatusCode, resp.Header, 0, total); verdict != recoveryAccept {
			resp.Body.Close()
			return have, errors.New("零起响应头非法")
		}
		// 零起路径前缀已 Reset，stream.have 置 0：只提交 200 头，不发旧前缀。
		stream.have = 0
		if cerr := stream.commit(g); cerr != nil {
			resp.Body.Close()
			return have, cerr
		}
		if rerr := readBody(t, resp, total); rerr != nil {
			return have, rerr
		}
		return have, nil
	}
	if lastErr != nil {
		return have, lastErr
	}
	return have, errors.New("恢复未能补齐")
}

// recoveryFetch 为恢复请求构造严格的上游请求：只带 Range 与 identity，
// 绝不外发旧源 If-Range/If-None-Match/If-Modified-Since/Authorization/Cookie。
func (g *Gateway) recoveryFetch(ctx context.Context, plan *adapter.Plan, t fetchTarget, have, total int64) (*http.Response, error) {
	rctx, err := g.withRegistryPolicy(withScopeCancel(ctx), plan, sourceIDFor(t), logicalHostFor(t, plan), logicalHostFor(t, plan), t.u)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, t.u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mirror-lens/"+Version+" (+https://github.com/zggnh12345/mirror-lens)")
	req.Header.Set("Accept-Encoding", "identity")
	for k, vs := range plan.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	// L1-F1：恢复回源是真实派发，必须走同一半开探测闸门。
	var cand *scheduler.Candidate
	if id := sourceIDFor(t); id != 0 && g.sched != nil {
		cand = &scheduler.Candidate{ID: id}
		if !g.sched.ReserveProbe(rctx, plan.Sched(), cand) {
			return nil, errProbeBusy
		}
	}
	resp, err := g.cli.Do(req)
	if cand != nil {
		switch {
		case err != nil:
			g.sched.ReleaseProbe(plan.Sched(), cand)
		case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent:
			// 头成功不等于正文成功：结算延后到读完/短读/关闭。
			resp.Body = &probeSettlingBody{
				ReadCloser: resp.Body,
				sched:      g.sched,
				kind:       plan.Sched(),
				cand:       cand,
				ctx:        rctx,
				remain:     resp.ContentLength,
				known:      resp.ContentLength >= 0,
			}
		default:
			g.sched.ReleaseProbe(plan.Sched(), cand)
		}
	}
	return resp, err
}

func recoverySourceKind(t fetchTarget) string {
	if t.c != nil {
		return "candidate"
	}
	return "official"
}

func recoveryDiskFull(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, io.ErrShortWrite) ||
		strings.Contains(strings.ToLower(err.Error()), "no space left") ||
		strings.Contains(strings.ToLower(err.Error()), "disk quota")
}

// bytesEqualDigest 供具名测试复用：比较字节全文与目标 digest。
func bytesEqualDigest(data []byte, sha string) bool {
	sum := sha256.Sum256(data)
	return bytes.Equal([]byte(strings.ToLower(hex.EncodeToString(sum[:]))), []byte(strings.ToLower(sha)))
}
