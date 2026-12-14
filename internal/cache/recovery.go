package cache

import (
	"context"
	"crypto/sha256"
	"encoding"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// RecoveryVersion 是恢复元信息的唯一版本。新版本必须显式升级并迁移，
// 旧版本一律拒绝，绝不猜字段含义。
// v2 在 v1 基础上增加 samples（≤8 个历史进度点）；读取同时接受 v1（单点）。
const RecoveryVersion uint32 = 2

const (
	recoveryDirName = "blob-recovery-v1"
	recoveryShards  = 256
	recoveryMaxMeta = 16 * 1024
	// 没有显式 deadline 时，AcquireRecovery 最多等这么久；有 deadline 取更早者。
	defaultRecoveryWait = 10 * time.Second
	// 阻塞等待 flock 的轮询间隔。flock 本身不可取消，只能用非阻塞 + 轮询
	// 才能同时响应 ctx 取消和超时。
	recoveryFlockTick = 5 * time.Millisecond
)

var (
	// ErrRecoveryBusy 表示锁被别的会话/进程持有；与不支持、权限、IO 错误严格区分。
	ErrRecoveryBusy = errors.New("恢复会话被占用")
	// ErrRecoveryUnsupported 表示文件系统不支持 flock，恢复路径 fail closed。
	ErrRecoveryUnsupported = errors.New("文件系统不支持恢复会话文件锁")
	// ErrRecoveryInvalidID 表示 identity 不是 64 位小写 hex。
	ErrRecoveryInvalidID = errors.New("非法的恢复会话 identity")
	// ErrRecoveryMeta 表示恢复元信息不合法（版本、字段、长度、hash 不符）。
	ErrRecoveryMeta = errors.New("恢复元信息无效")
)

// RecoveryMeta 是 v1 恢复进度。字段集合被钉死：不保存 URL/query/凭据/ETag/Last-Modified。
type RecoveryMeta struct {
	Version        uint32 `json:"version"`
	IdentitySHA256 string `json:"identity_sha256"`
	CacheKey       string `json:"cache_key"`
	LogicalHost    string `json:"logical_host"`
	Repo           string `json:"repo"`
	Digest         string `json:"digest"`
	Total          int64  `json:"total"`
	Have           int64  `json:"have"`
	PrefixSHA256   string `json:"prefix_sha256"`
	UpdatedUnix    int64  `json:"updated_unix"`
	LastSourceKind string `json:"last_source_kind"` // official|candidate
	LastSourceID   int64  `json:"last_source_id"`
	LastEndpointID int64  `json:"last_endpoint_id"`
	Mixed          bool   `json:"mixed"`

	// Samples 是最近的进度点（Have + 该前缀的 SHA256），最多保留 8 条，按 Have 递增。
	// 崩溃后从新到旧找「文件实际长度覆盖得到」的点并校验，命中即可续传；
	// 任何一条都验不过就丢弃进度、整份重下。最后一条恒等于 Have/PrefixSHA256。
	Samples []RecoverySample `json:"samples,omitempty"`
}

// RecoverySample 是一个已校验的进度点。
type RecoverySample struct {
	Have         int64  `json:"have"`
	PrefixSHA256 string `json:"prefix_sha256"`
}

// recoverySampleLimit 是 meta 中保留的历史进度点数量。
const recoverySampleLimit = 8

// appendRecoverySample 追加进度点，保持 Have 严格递增且只保留最近 N 条。
func appendRecoverySample(in []RecoverySample, s RecoverySample) []RecoverySample {
	out := make([]RecoverySample, 0, len(in)+1)
	for _, x := range in {
		if x.Have < s.Have {
			out = append(out, x)
		}
	}
	out = append(out, s)
	if len(out) > recoverySampleLimit {
		out = out[len(out)-recoverySampleLimit:]
	}
	return out
}

// RecoveryIdentityFor 长度前缀编码 CacheKey/Host/Repo/Digest 后 SHA256，
// 返回 64 位小写 hex。长度用 8 字节大端，避免拼接歧义。
func RecoveryIdentityFor(cacheKey, host, repo, digest string) string {
	h := sha256.New()
	var lenBuf [8]byte
	for _, s := range []string{cacheKey, host, repo, digest} {
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(s)))
		_, _ = h.Write(lenBuf[:])
		_, _ = h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func validRecoveryID(id string) bool { return validSha(id) }

// recoveryGate 是固定的进程内 shard gate：通道里有一个令牌表示空闲。
// 取不到令牌即本进程已有同 shard 的会话；跨进程互斥交给稳定 flock。
type recoveryGate chan struct{}

func newRecoveryGate() recoveryGate {
	g := make(recoveryGate, 1)
	g <- struct{}{}
	return g
}

func (g recoveryGate) try() bool {
	select {
	case <-g:
		return true
	default:
		return false
	}
}

func (g recoveryGate) put() {
	select {
	case g <- struct{}{}:
	default:
		// 令牌只由持锁者放回，走到这里说明重复释放；忽略。
	}
}

func (g recoveryGate) acquire(ctx context.Context, timeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	deadline := time.Now().Add(timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	ticker := time.NewTicker(recoveryFlockTick)
	defer ticker.Stop()
	for {
		select {
		case <-g:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if !time.Now().Before(deadline) {
				return fmt.Errorf("等待恢复 shard gate 超时: %w", context.DeadlineExceeded)
			}
		}
	}
}

// recoveryHooks 只在包内可见，供崩溃点测试注入 IO 故障；默认全部走真实 syscall。
type recoveryHooks struct {
	flock    func(fd int, how int) error
	remove   func(path string) error
	dataSync func(*os.File) error
	metaSync func(*os.File) error
	rename   func(old, new string) error
	dirSync  func(dir string) error
	close    func(*os.File) error
	stat     func(path string) (os.FileInfo, error)
}

func (h *recoveryHooks) doFlock(fd int, how int) error {
	if h.flock != nil {
		return h.flock(fd, how)
	}
	return syscall.Flock(fd, how)
}

func (h *recoveryHooks) doRemove(path string) error {
	if h.remove != nil {
		return h.remove(path)
	}
	return os.Remove(path)
}

func (h *recoveryHooks) doDataSync(f *os.File) error {
	if h.dataSync != nil {
		return h.dataSync(f)
	}
	// 数据持久化用 fdatasync：文件长度变更仍会被刷盘（POSIX 要求），
	// 只是跳过与数据检索无关的 inode 元数据更新。data Sync → meta Sync
	// → rename → dir Sync 的顺序与 durability 语义完全不变。
	return syscall.Fdatasync(int(f.Fd()))
}

// doPublishDataSync only runs the injectable seam. Publish's following full
// fsync persists both data and chmod metadata, so a separate fdatasync there
// is redundant.
func (h *recoveryHooks) doPublishDataSync(f *os.File) error {
	if h.dataSync != nil {
		return h.dataSync(f)
	}
	return nil
}

func (h *recoveryHooks) doMetaSync(f *os.File) error {
	if h.metaSync != nil {
		return h.metaSync(f)
	}
	return f.Sync()
}

func (h *recoveryHooks) doRename(old, new string) error {
	if h.rename != nil {
		return h.rename(old, new)
	}
	return os.Rename(old, new)
}

func (h *recoveryHooks) doDirSync(dir string) error {
	if h.dirSync != nil {
		return h.dirSync(dir)
	}
	return syncDir(dir)
}

func (h *recoveryHooks) doClose(f *os.File) error {
	if h.close != nil {
		return h.close(f)
	}
	return f.Close()
}

func (h *recoveryHooks) doStat(path string) (os.FileInfo, error) {
	if h.stat != nil {
		return h.stat(path)
	}
	return os.Stat(path)
}

func recoveryFlockUnsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.ENOLCK) || errors.Is(err, syscall.EINVAL)
}

// RecoverySession 持有一个 shard gate 令牌 + 一个独立 FD 上的稳定 flock。
// 数据 FD 与锁 FD 分开：Checkpoint 可以 Close/重开数据 FD 而不丢锁。
type RecoverySession struct {
	store *Store
	id    string
	gate  recoveryGate

	lockFD *os.File
	data   *os.File
	part   string
	meta   string

	// hasher/hashed 维护已写盘前缀的增量摘要，hashed 恒等于 part 当前长度。
	// 冻结契约：常规 checkpoint 不重读整个已下载文件；只在这里增量更新。
	hasher    hash.Hash
	hashed    int64
	samples   []RecoverySample // 本会话已验证的进度点（由 session 自持，不依赖调用方）
	loadStats LoadStats        // 最近一次 Load 的耗时分解，供上层观测
	published bool             // rename 成功后永久封口，哪怕目录 Sync/索引失败

	// asyncCheckpoint: 热路径上的批量 checkpoint 把 data Sync + meta 发布
	// 交给后台 FD，流式写盘不必等 fsync。所有会改变 part/meta 的入口
	// （Checkpoint/Publish/Load/Reset/Drop/Release）先等待它结束；发布
	// meta 仍在 data Sync 完成后进行，durable 顺序与同步路径一致。
	// stateMu serializes foreground FD/hash operations. Background work only
	// takes asyncMu, so foreground callers may wait while holding stateMu.
	stateMu   sync.Mutex
	asyncMu   sync.Mutex
	asyncDone chan struct{}
	asyncErr  error

	progressMu      sync.Mutex
	progressPending *RecoveryMeta
	progressDone    chan struct{}
	progressErr     error
	progressRunning bool

	releaseOnce sync.Once
	released    bool
}

func (s *Store) recoveryDir() string { return filepath.Join(s.root, recoveryDirName) }

func (s *Store) recoveryLockPath(id string) string {
	return filepath.Join(s.recoveryDir(), ".lock-"+id[:2])
}

func (s *Store) recoveryPartPath(id string) string {
	return filepath.Join(s.recoveryDir(), id+".part")
}

func (s *Store) recoveryMetaPath(id string) string {
	return filepath.Join(s.recoveryDir(), id+".json")
}

func (s *Store) recoveryGateFor(id string) recoveryGate {
	b, _ := hex.DecodeString(id[:2]) // id 已校验为 64 位 hex
	return s.recoveryGates[int(b[0])]
}

// newRecoverySession 打开稳定锁文件（永不在线 unlink），拿到独立 FD。
func (s *Store) newRecoverySession(id string, gate recoveryGate) (*RecoverySession, error) {
	if err := os.MkdirAll(s.recoveryDir(), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.recoveryLockPath(id), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	return &RecoverySession{
		store:  s,
		id:     id,
		gate:   gate,
		lockFD: f,
		part:   s.recoveryPartPath(id),
		meta:   s.recoveryMetaPath(id),
		hasher: sha256.New(),
	}, nil
}

// flockStrict 的语义与旧 lockFile 相反：不支持时 fail closed 返回错误，
// busy 单独成 ErrRecoveryBusy，其它 IO 错误原样包装。
func (s *Store) flockStrict(f *os.File, try bool, ctx context.Context) error {
	fd := int(f.Fd())
	deadline := time.Now().Add(defaultRecoveryWait)
	if ctx == nil {
		ctx = context.Background()
	}
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	ticker := time.NewTicker(recoveryFlockTick)
	defer ticker.Stop()
	for {
		err := s.recoveryHooks.doFlock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, syscall.EWOULDBLOCK):
			// busy：Try 立即返回；阻塞模式继续轮询直到 ctx/deadline。
			if try {
				return fmt.Errorf("%w: %v", ErrRecoveryBusy, err)
			}
		case recoveryFlockUnsupported(err):
			return fmt.Errorf("%w: %v", ErrRecoveryUnsupported, err)
		case errors.Is(err, syscall.EINTR):
			if try {
				return fmt.Errorf("%w: interrupted", ErrRecoveryBusy)
			}
			// 阻塞模式：重试
		default:
			return fmt.Errorf("恢复会话文件锁 IO 错误: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if !time.Now().Before(deadline) {
				return fmt.Errorf("%w: 等待恢复文件锁超时: %w", ErrRecoveryBusy, context.DeadlineExceeded)
			}
		}
	}
}

// TryAcquireRecovery 非阻塞获取会话；锁被占返回 ErrRecoveryBusy。
func (s *Store) TryAcquireRecovery(id string) (*RecoverySession, error) {
	if !validRecoveryID(id) {
		return nil, fmt.Errorf("%w: %q", ErrRecoveryInvalidID, id)
	}
	gate := s.recoveryGateFor(id)
	if !gate.try() {
		return nil, fmt.Errorf("%w: 本地 shard gate", ErrRecoveryBusy)
	}
	sess, err := s.newRecoverySession(id, gate)
	if err != nil {
		gate.put()
		return nil, err
	}
	if err := s.flockStrict(sess.lockFD, true, context.Background()); err != nil {
		_ = sess.lockFD.Close()
		gate.put()
		return nil, err
	}
	return sess, nil
}

// AcquireRecovery 可取消、有界等待；ctx 有 deadline 时以更早者为准。
func (s *Store) AcquireRecovery(ctx context.Context, id string) (*RecoverySession, error) {
	if !validRecoveryID(id) {
		return nil, fmt.Errorf("%w: %q", ErrRecoveryInvalidID, id)
	}
	gate := s.recoveryGateFor(id)
	if err := gate.acquire(ctx, defaultRecoveryWait); err != nil {
		return nil, err
	}
	sess, err := s.newRecoverySession(id, gate)
	if err != nil {
		gate.put()
		return nil, err
	}
	if err := s.flockStrict(sess.lockFD, false, ctx); err != nil {
		_ = sess.lockFD.Close()
		gate.put()
		return nil, err
	}
	return sess, nil
}

func (sess *RecoverySession) ID() string { return sess.id }

func (sess *RecoverySession) ensureActive() error {
	if sess == nil {
		return errors.New("恢复会话已释放")
	}
	sess.asyncMu.Lock()
	defer sess.asyncMu.Unlock()
	if sess.released {
		return errors.New("恢复会话已释放")
	}
	return nil
}

func (sess *RecoverySession) closeData() error {
	if sess.data == nil {
		return nil
	}
	f := sess.data
	sess.data = nil
	return sess.store.recoveryHooks.doClose(f)
}

func (sess *RecoverySession) ensureData() (*os.File, error) {
	if sess.published {
		return nil, errors.New("恢复数据已发布")
	}
	if sess.data != nil {
		return sess.data, nil
	}
	f, err := os.OpenFile(sess.part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		_ = f.Close()
		return nil, err
	}
	sess.data = f
	return f, nil
}

// Release 重复调用安全：先关数据 FD，再解锁/关锁 FD，最后放 gate。
func (sess *RecoverySession) Release() {
	if sess == nil {
		return
	}
	sess.releaseOnce.Do(func() {
		// 先在 asyncMu 下宣告释放，让并发 CheckpointAsync 的注册前复核
		// 看到 released；再等待已注册的后台 checkpoint，保证 meta 发布
		// 发生在锁 FD/gate 拆除之前。
		sess.asyncMu.Lock()
		sess.released = true
		sess.asyncMu.Unlock()
		sess.stateMu.Lock()
		defer sess.stateMu.Unlock()
		_ = sess.waitProgress()
		_ = sess.waitAsyncCheckpoint()
		_ = sess.closeData()
		if sess.lockFD != nil {
			_ = sess.store.recoveryHooks.doFlock(int(sess.lockFD.Fd()), syscall.LOCK_UN)
			_ = sess.lockFD.Close()
			sess.lockFD = nil
		}
		sess.gate.put()
	})
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hashFilePrefixInto 把文件前 n 字节写入 h；n 超出文件长度报错。
// 用于 Load/ImportLegacy 从实际文件重建增量摘要。
func hashFilePrefixInto(path string, n int64, h io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.CopyN(h, f, n)
	return err
}

func validateRecoveryMeta(m *RecoveryMeta, id string) error {
	if m.Version != 1 && m.Version != RecoveryVersion {
		return fmt.Errorf("%w: 版本 %d", ErrRecoveryMeta, m.Version)
	}
	if !validSha(m.IdentitySHA256) || m.IdentitySHA256 != id {
		return fmt.Errorf("%w: identity 不符", ErrRecoveryMeta)
	}
	if !validSha(m.PrefixSHA256) {
		return fmt.Errorf("%w: prefix hash 非法", ErrRecoveryMeta)
	}
	if m.Total < 0 || m.Have < 0 || m.Have > m.Total {
		return fmt.Errorf("%w: 长度越界 total=%d have=%d", ErrRecoveryMeta, m.Total, m.Have)
	}
	switch m.LastSourceKind {
	case "", "official", "candidate":
	default:
		return fmt.Errorf("%w: 来源类型 %q", ErrRecoveryMeta, m.LastSourceKind)
	}
	if len(m.Samples) > recoverySampleLimit {
		return fmt.Errorf("%w: 进度点过多 %d", ErrRecoveryMeta, len(m.Samples))
	}
	prev := int64(-1)
	for _, sm := range m.Samples {
		if sm.Have <= prev || sm.Have <= 0 || sm.Have > m.Total || !validSha(sm.PrefixSHA256) {
			return fmt.Errorf("%w: 进度点非法 have=%d", ErrRecoveryMeta, sm.Have)
		}
		prev = sm.Have
	}
	if n := len(m.Samples); n > 0 {
		last := m.Samples[n-1]
		if last.Have != m.Have || last.PrefixSHA256 != m.PrefixSHA256 {
			return fmt.Errorf("%w: 末条进度点与 Have 不一致", ErrRecoveryMeta)
		}
	}
	return nil
}

// readRecoveryMetaStrict 严格解码 v1：拒绝未知字段、未知版本、超长、
// 非普通文件、尾部垃圾。不读取（更不解释）任何 URL/凭据字段。
func readRecoveryMetaStrict(path, id string) (*RecoveryMeta, error) {
	m, _, err := readRecoveryContainer(path, id)
	return m, err
}

// writeMetaJSON is the v1 encoder retained for explicit offline downgrade.
func (sess *RecoverySession) writeMetaJSON(m *RecoveryMeta) error {
	if err := validateRecoveryMeta(m, sess.id); err != nil {
		return err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(b) > recoveryMaxMeta {
		return fmt.Errorf("%w: 序列化后超过 %d 字节", ErrRecoveryMeta, recoveryMaxMeta)
	}
	tmp := sess.meta + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := sess.store.recoveryHooks.doMetaSync(f); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := sess.store.recoveryHooks.doRename(tmp, sess.meta); err != nil {
		return err
	}
	return sess.store.recoveryHooks.doDirSync(sess.store.recoveryDir())
}

// LoadStats 是一次 Load 的耗时分解。上层用它区分「慢在读盘重算前缀
// 哈希」「慢在 fsync」「慢在别的步骤」，避免把三种成本混成一个数。
type LoadStats struct {
	Total       time.Duration // Load 全程
	Hash        time.Duration // 重算已下载前缀 SHA256
	Sync        time.Duration // data/meta/目录 fsync 合计
	PrefixBytes int64         // 本次重算哈希读取的字节数
}

// LastLoadStats 返回本会话最近一次 Load 的耗时分解（Load 持 stateMu 写入）。
func (sess *RecoverySession) LastLoadStats() LoadStats {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	return sess.loadStats
}

// PeekMeta 只校验 meta 文件本身（版本、身份、字段区间、样本单调），
// 不重算前缀哈希、不截断 part、不做任何持久化。
//
// 用途：调用方在准备 resetPart 之前，先判断「是否已有别的请求 checkpoint
// 的有效进度」，避免把别人已下载的字节静默清零。它不提供可读数据句柄，
// 真正续传仍必须走 Load（含前缀 SHA256 校验）。
func (sess *RecoverySession) PeekMeta() (*RecoveryMeta, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(sess.meta); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return readRecoveryMetaStrict(sess.meta, sess.id)
}

// Load 校验 meta 并重算前缀 hash；无 meta 返回 (nil,nil,nil)。
// 返回的 ReadCloser 是独立 FD，由调用方关闭。
func (sess *RecoverySession) Load(expectedID string) (*RecoveryMeta, io.ReadCloser, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	loadStart := time.Now()
	var hashDur, syncDur time.Duration
	var prefixBytes int64
	defer func() {
		sess.loadStats = LoadStats{Total: time.Since(loadStart), Hash: hashDur, Sync: syncDur, PrefixBytes: prefixBytes}
	}()
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return nil, nil, err
	}
	if err := sess.waitProgress(); err != nil {
		return nil, nil, err
	}
	if err := sess.ensureActive(); err != nil {
		return nil, nil, err
	}
	if !validRecoveryID(expectedID) || expectedID != sess.id {
		return nil, nil, fmt.Errorf("%w: expectedID 与会话不符", ErrRecoveryInvalidID)
	}
	if _, err := os.Lstat(sess.meta); err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	m, err := readRecoveryMetaStrict(sess.meta, sess.id)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(sess.part, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	success := false
	defer func() {
		if !success {
			f.Close()
		}
	}()
	pfi, err := f.Stat()
	pathInfo, pathErr := os.Lstat(sess.part)
	if err != nil || pathErr != nil || !pfi.Mode().IsRegular() || !os.SameFile(pfi, pathInfo) {
		return nil, nil, fmt.Errorf("%w: data inode mismatch", ErrRecoveryMeta)
	}
	// 核验优先：从新到旧挑第一个「文件实际长度覆盖得到」的进度点，验证其前缀哈希。
	//   - 命中即从该点续传，并把多出来的尾巴截断；
	//   - 任何点都验不过、或文件比最早的记录还短 → 丢弃进度、整份重下（不报错）。
	// 旧版 meta 没有 Samples，退化用 Have/PrefixSHA256 一个点。
	size := pfi.Size()
	cand := RecoverySample{Have: -1}
	if len(m.Samples) == 0 {
		if size >= m.Have {
			cand = RecoverySample{Have: m.Have, PrefixSHA256: m.PrefixSHA256}
		}
	} else {
		for i := len(m.Samples) - 1; i >= 0; i-- {
			if m.Samples[i].Have <= size {
				cand = m.Samples[i]
				break
			}
		}
	}
	if cand.Have <= 0 {
		return nil, nil, nil
	}
	have := cand.Have
	hashStart := time.Now()
	h := sha256.New()
	if _, err := io.CopyN(h, f, have); err != nil {
		return nil, nil, err
	}
	hashDur, prefixBytes = time.Since(hashStart), have
	sum := hex.EncodeToString(h.Sum(nil))
	if sum != cand.PrefixSHA256 {
		return nil, nil, nil
	}
	if have != m.Have {
		// 回退到较早的进度点：重写 meta，并丢掉超出该点的历史记录。
		m.Have = have
		m.PrefixSHA256 = sum
		m.UpdatedUnix = time.Now().Unix()
		kept := m.Samples[:0]
		for _, sm := range m.Samples {
			if sm.Have <= have {
				kept = append(kept, sm)
			}
		}
		m.Samples = kept
		if err := sess.writeMetaAfterClamp(m); err != nil {
			return nil, nil, err
		}
	}
	sess.samples = append([]RecoverySample(nil), m.Samples...)
	if pfi.Size() > have {
		if err := sess.closeData(); err != nil {
			return nil, nil, err
		}
		if err := f.Truncate(have); err != nil {
			return nil, nil, err
		}
	}
	syncStart := time.Now()
	if err := sess.store.recoveryHooks.doDataSync(f); err != nil {
		syncDur = time.Since(syncStart)
		return nil, nil, err
	}
	mf, err := os.OpenFile(sess.meta, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	if err := sess.store.recoveryHooks.doMetaSync(mf); err != nil {
		mf.Close()
		return nil, nil, err
	}
	if err := mf.Close(); err != nil {
		return nil, nil, err
	}
	if err := sess.store.recoveryHooks.doDirSync(sess.store.recoveryDir()); err != nil {
		syncDur = time.Since(syncStart)
		return nil, nil, err
	}
	syncDur = time.Since(syncStart)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	sess.hasher, sess.hashed = h, m.Have
	success = true
	return m, f, nil
}

// resetPart 固定顺序：先撤 meta，再截断 part。两个动作都在锁内完成。
func (sess *RecoverySession) resetPart() error {
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	if sess.published {
		return errors.New("恢复数据已发布")
	}
	if err := sess.closeData(); err != nil {
		return err
	}
	if err := sess.revokeRecoveryMeta(); err != nil {
		return err
	}
	if err := os.MkdirAll(sess.store.recoveryDir(), 0o755); err != nil {
		return err
	}
	// 先撤掉旧名字、再独占创建新 inode；即使旧名字因崩溃残留并指向已发布
	// inode，也不能 O_TRUNC 它。撤 meta 失败时仍在上面原子中止。
	if err := sess.store.recoveryHooks.doRemove(sess.part); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(sess.part, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	sess.data = f
	sess.hasher = sha256.New()
	sess.hashed = 0
	return nil
}

// Begin 只建立/重置 part，不发布 Have=0 的空 meta。首次真实进度 checkpoint
// 才发布可恢复记录；掉电前未 checkpoint 的 part 是可清理孤儿。
func (sess *RecoverySession) Begin(total int64) error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return err
	}
	if total < 0 {
		return fmt.Errorf("%w: total 为负", ErrRecoveryMeta)
	}
	return sess.resetPart()
}

// Append 先写盘，返回真实写入字节数；短写如实报告。
func (sess *RecoverySession) Append(p []byte) (int, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return 0, err
	}
	// Observe completed failures without waiting for healthy background IO.
	sess.asyncMu.Lock()
	sticky := sess.asyncErr
	sess.asyncMu.Unlock()
	if sticky != nil {
		return 0, sticky
	}
	f, err := sess.ensureData()
	if err != nil {
		return 0, err
	}
	n := 0
	// 按真实成功写入的字节增量更新摘要，短写/出错也如实记录已落盘前缀。
	defer func() {
		if n > 0 {
			_, _ = sess.hasher.Write(p[:n])
			sess.hashed += int64(n)
		}
	}()
	for n < len(p) {
		w, err := f.Write(p[n:])
		n += w
		if err != nil {
			return n, err
		}
		if w == 0 {
			return n, io.ErrShortWrite
		}
	}
	return n, nil
}

// waitAsyncCheckpoint 等待最近一次后台 checkpoint 完成。done 只作完成
// 广播：后台先在 asyncMu 下把结果写入 asyncErr 再 close(done)，等待者
// 醒来后一律从 asyncMu 下读取持久化结果——禁止从通道收错误值，否则
// 第二个等待者会从已关闭通道收到零值 nil，把失败误当成功继续 Publish。
// 只在持有 asyncMu 之外的调用方使用。
func (sess *RecoverySession) waitAsyncCheckpoint() error {
	sess.asyncMu.Lock()
	done := sess.asyncDone
	sess.asyncMu.Unlock()
	if done != nil {
		<-done
	}
	sess.asyncMu.Lock()
	if sess.asyncDone == done {
		sess.asyncDone = nil
	}
	sticky := sess.asyncErr
	sess.asyncMu.Unlock()
	return sticky
}

// WaitAsyncCheckpoint 等待后台 checkpoint 落盘完成。调用方在发布/校验
// 之前调用；失败使会话永久不可用，不能把未持久化进度当成功。
func (sess *RecoverySession) WaitAsyncCheckpoint() error {
	if err := sess.ensureActive(); err != nil {
		return err
	}
	return sess.waitAsyncCheckpoint()
}

// CheckpointAsync 与 Checkpoint 做同样的同步前置校验，但把 data Sync →
// Close/stat → meta Sync → rename → dir Sync 移到独立 FD 的后台 goroutine。
// 流式写盘无需等 fsync；meta 仍在 data Sync 完成之后才发布，顺序不降级。
// 并发的下一个 checkpoint/Publish/Load/Reset/Drop/Release 会先等待它。
func (sess *RecoverySession) CheckpointAsync(m *RecoveryMeta) error {
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	if err := sess.ensureActive(); err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("%w: nil meta", ErrRecoveryMeta)
	}
	h := &sess.store.recoveryHooks
	fi, err := h.doStat(sess.part)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: part 非普通文件", ErrRecoveryMeta)
	}
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return err
	}
	// Another caller may have registered since the first wait. Serialize
	// validation and registration, but never block Append on background IO.
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	fi, err = h.doStat(sess.part)
	if err != nil {
		return err
	}
	have := sess.hashed
	if have != fi.Size() || m.Have != have {
		return fmt.Errorf("%w: meta have=%d/hashed=%d 与数据长度 %d 不符", ErrRecoveryMeta, m.Have, have, fi.Size())
	}
	cm := *m
	cm.Version = RecoveryVersion
	cm.IdentitySHA256 = sess.id
	cm.Have = have
	if cm.UpdatedUnix <= 0 {
		cm.UpdatedUnix = time.Now().Unix()
	}
	sum := hex.EncodeToString(sess.hasher.Sum(nil))
	if cm.PrefixSHA256 != "" && cm.PrefixSHA256 != sum {
		return fmt.Errorf("%w: 传入的 prefix hash 与数据不符", ErrRecoveryMeta)
	}
	cm.PrefixSHA256 = sum

	done := make(chan struct{})
	sess.asyncMu.Lock()
	// 注册前复核：并发 Release 可能在上面的校验期间完成；同时拒绝覆盖
	// 已在进行的后台 checkpoint（单写者下不应出现，出现即 fail closed）。
	if sess.released {
		sess.asyncMu.Unlock()
		return errors.New("恢复会话已释放")
	}
	if sess.asyncDone != nil {
		sess.asyncMu.Unlock()
		return fmt.Errorf("%w: 已有后台 checkpoint 在进行", ErrRecoveryMeta)
	}
	sess.asyncDone = done
	go func() {
		var err error
		defer func() {
			// 先把结果写入 sticky，再 close 广播；等待者只读 asyncErr，
			// 不从通道收值，避免第二个等待者拿到关闭后的零值 nil。
			sess.asyncMu.Lock()
			if err != nil && sess.asyncErr == nil {
				sess.asyncErr = err
			}
			sess.asyncMu.Unlock()
			close(done)
		}()
		// 用独立 FD 同步/关闭，绝不碰流式写盘持有的 sess.data。
		af, oerr := os.OpenFile(sess.part, os.O_RDWR|syscall.O_NOFOLLOW, 0o644)
		if oerr != nil {
			err = oerr
			return
		}
		if serr := h.doDataSync(af); serr != nil {
			_ = af.Close()
			err = serr
			return
		}
		if serr := h.doClose(af); serr != nil {
			err = serr
			return
		}
		after, serr := h.doStat(sess.part)
		if serr != nil {
			err = serr
			return
		}
		// part 允许长于 Have（后续流式字节继续追加）；不允许变短。
		if !after.Mode().IsRegular() || after.Size() < have {
			err = fmt.Errorf("%w: 后台 Sync 后数据长度 %d < have %d", ErrRecoveryMeta, after.Size(), have)
			return
		}
		err = sess.writeMeta(&cm)
	}()
	sess.asyncMu.Unlock()
	return nil
}

// Checkpoint 的持久化顺序：data Sync → Close/重开 stat 一致 → meta 临时文件
// → Sync → rename → 目录 Sync。任一步真错误都返回，未完成发布。
func (sess *RecoverySession) Checkpoint(m *RecoveryMeta) error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	return sess.checkpoint(m)
}

// SaveProgressAsync 把进度槽写入移到后台单写者：调用方在 stateMu 下
// 快照当前前缀，后台按顺序写最新槽；Append 不再等 meta 写入。发布/丢弃/
// 检查点会先排空它，失败 sticky 化，不能把未持久化进度当成功。
func (sess *RecoverySession) SaveProgressAsync(m *RecoveryMeta) error {
	sess.stateMu.Lock()
	if err := sess.ensureActive(); err != nil {
		sess.stateMu.Unlock()
		return err
	}
	if m == nil {
		sess.stateMu.Unlock()
		return fmt.Errorf("%w: nil meta", ErrRecoveryMeta)
	}
	if m.Have < 0 || m.Have != sess.hashed || m.Have > m.Total {
		sess.stateMu.Unlock()
		return fmt.Errorf("%w: meta have=%d hashed=%d total=%d", ErrRecoveryMeta, m.Have, sess.hashed, m.Total)
	}
	cm := *m
	cm.Version = RecoveryVersion
	cm.IdentitySHA256 = sess.id
	if cm.UpdatedUnix <= 0 {
		cm.UpdatedUnix = time.Now().Unix()
	}
	sum := hex.EncodeToString(sess.hasher.Sum(nil))
	if cm.PrefixSHA256 != "" && cm.PrefixSHA256 != sum {
		sess.stateMu.Unlock()
		return fmt.Errorf("%w: 传入的 prefix hash 与数据不符", ErrRecoveryMeta)
	}
	cm.PrefixSHA256 = sum
	sess.samples = appendRecoverySample(sess.samples, RecoverySample{Have: cm.Have, PrefixSHA256: sum})
	cm.Samples = sess.samples
	// 快照与入队必须在同一个 stateMu 临界区内完成：否则 Release 可在
	// 两者之间排空并关闭锁 FD/gate，随后入队的后台写会脱离 flock 写 meta。
	sess.progressMu.Lock()
	if sess.progressErr != nil {
		err := sess.progressErr
		sess.progressMu.Unlock()
		sess.stateMu.Unlock()
		return err
	}
	sess.progressPending = &cm
	start := false
	var done chan struct{}
	if !sess.progressRunning {
		sess.progressRunning = true
		done = make(chan struct{})
		sess.progressDone = done
		start = true
	}
	sess.progressMu.Unlock()
	sess.stateMu.Unlock()
	if start {
		go sess.progressLoop(done)
	}
	return nil
}

func (sess *RecoverySession) progressLoop(done chan struct{}) {
	for {
		sess.progressMu.Lock()
		job := sess.progressPending
		sess.progressPending = nil
		if job == nil {
			sess.progressRunning = false
			sess.progressDone = nil
			close(done)
			sess.progressMu.Unlock()
			return
		}
		sess.progressMu.Unlock()
		if err := sess.writeMetaWith(job, false); err != nil {
			sess.progressMu.Lock()
			if sess.progressErr == nil {
				sess.progressErr = err
			}
			sess.progressPending = nil
			sess.progressRunning = false
			sess.progressDone = nil
			close(done)
			sess.progressMu.Unlock()
			return
		}
	}
}

// waitProgress 排空后台进度写入；调用方持 stateMu 时使用。
func (sess *RecoverySession) waitProgress() error {
	sess.progressMu.Lock()
	done := sess.progressDone
	sess.progressMu.Unlock()
	if done != nil {
		<-done
	}
	sess.progressMu.Lock()
	err := sess.progressErr
	sess.progressMu.Unlock()
	return err
}

// SaveProgress 只写进度槽：不做 fdatasync/fsync，也不等待任何落盘。
// 崩溃后该进度可能丢失或回退，调用方必须按「尽力而为」语义使用；
// 内容正确性由 prefixSHA 与完成时的整份 digest 兜底。
func (sess *RecoverySession) SaveProgress(m *RecoveryMeta) error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	if err := sess.ensureActive(); err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("%w: nil meta", ErrRecoveryMeta)
	}
	if m.Have < 0 || m.Have != sess.hashed || m.Have > m.Total {
		return fmt.Errorf("%w: meta have=%d hashed=%d total=%d", ErrRecoveryMeta, m.Have, sess.hashed, m.Total)
	}
	cm := *m
	cm.Version = RecoveryVersion
	cm.IdentitySHA256 = sess.id
	if cm.UpdatedUnix <= 0 {
		cm.UpdatedUnix = time.Now().Unix()
	}
	sum := hex.EncodeToString(sess.hasher.Sum(nil))
	if cm.PrefixSHA256 != "" && cm.PrefixSHA256 != sum {
		return fmt.Errorf("%w: 传入的 prefix hash 与数据不符", ErrRecoveryMeta)
	}
	cm.PrefixSHA256 = sum
	sess.samples = appendRecoverySample(sess.samples, RecoverySample{Have: cm.Have, PrefixSHA256: sum})
	cm.Samples = sess.samples
	return sess.writeMetaWith(&cm, false)
}

// checkpoint requires stateMu; ImportLegacy already owns it.
func (sess *RecoverySession) checkpoint(m *RecoveryMeta) (err error) {
	beganPersist := false
	defer func() {
		// Only real IO/persistence failures poison the session; argument
		// validation rejected before any barrier stays correctable (R1 §19).
		if err != nil && beganPersist {
			sess.asyncMu.Lock()
			if sess.asyncErr == nil {
				sess.asyncErr = err
			}
			sess.asyncMu.Unlock()
		}
	}()
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	if err := sess.ensureActive(); err != nil {
		return err
	}
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("%w: nil meta", ErrRecoveryMeta)
	}
	// Pre-validate Have against the in-memory written prefix before any barrier,
	// so a pure argument mismatch stays correctable (R1 §19).
	if m.Have < 0 || m.Have != sess.hashed || m.Have > m.Total {
		return fmt.Errorf("%w: meta have=%d hashed=%d total=%d", ErrRecoveryMeta, m.Have, sess.hashed, m.Total)
	}
	h := &sess.store.recoveryHooks
	f, err := sess.ensureData()
	if err != nil {
		return err
	}
	fi, err := h.doStat(sess.part)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: part 非普通文件", ErrRecoveryMeta)
	}
	beganPersist = true
	if err := h.doDataSync(f); err != nil {
		return err
	}
	if err := h.doClose(f); err != nil {
		sess.data = nil
		return err
	}
	sess.data = nil
	after, statErr := h.doStat(sess.part)
	// 无论 stat 是否一致，都尽量重开数据 FD，让会话在失败后仍可用。
	reopened, reopenErr := os.OpenFile(sess.part, os.O_RDWR, 0o644)
	if reopenErr == nil {
		if _, e := reopened.Seek(0, io.SeekEnd); e != nil {
			_ = reopened.Close()
			reopenErr = e
		} else {
			sess.data = reopened
		}
	}
	if statErr != nil {
		return statErr
	}
	if reopenErr != nil {
		return reopenErr
	}
	if !after.Mode().IsRegular() || after.Size() != fi.Size() {
		return fmt.Errorf("恢复数据 Close/重开后 stat 不一致: %d -> %d", fi.Size(), after.Size())
	}

	cm := *m
	cm.Version = RecoveryVersion
	cm.IdentitySHA256 = sess.id
	if cm.UpdatedUnix <= 0 {
		cm.UpdatedUnix = time.Now().Unix()
	}
	if cm.Have != after.Size() {
		return fmt.Errorf("%w: meta have=%d 与数据长度 %d 不符", ErrRecoveryMeta, cm.Have, after.Size())
	}
	// 增量摘要必须覆盖 Have 字节，且前面已核 Have 等于实际文件长度；
	// 不再从文件头重读整个已下载前缀（冻结契约）。
	if sess.hashed != cm.Have {
		return fmt.Errorf("%w: 增量摘要覆盖 %d 与 Have %d 不符", ErrRecoveryMeta, sess.hashed, cm.Have)
	}
	sum := hex.EncodeToString(sess.hasher.Sum(nil))
	if cm.PrefixSHA256 != "" && cm.PrefixSHA256 != sum {
		return fmt.Errorf("%w: 传入的 prefix hash 与数据不符", ErrRecoveryMeta)
	}
	cm.PrefixSHA256 = sum
	sess.samples = appendRecoverySample(sess.samples, RecoverySample{Have: cm.Have, PrefixSHA256: sum})
	cm.Samples = sess.samples
	return sess.writeMeta(&cm)
}

// Digest 只在周期/EOF 由调用方读取；不每块分配摘要。Append/Load 是唯一摘要 owner。
func (sess *RecoverySession) Digest() (string, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return "", err
	}
	return hex.EncodeToString(sess.hasher.Sum(nil)), nil
}

// SnapshotDigestState 仅在 Append/checkpoint 故障、Drop 前移交 SHA 状态。
// 不落盘、不跨进程，不在热循环 clone；覆盖真实写入 n，调用方补算本块 [n:]。
func (sess *RecoverySession) SnapshotDigestState() ([]byte, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return nil, err
	}
	return sess.hasher.(encoding.BinaryMarshaler).MarshalBinary()
}

// Publish 将会话独占的 part 移交给正式 blob。调用方须持有 blob 锁，且已核对
// Digest 与可信 SHA、目标不存在。跨文件系统明确返回 EXDEV，不发布/不退化为硬链接。
// rename 后即封口；meta 可暂留，崩溃后 Load 因 part 缺失 fail closed。
func (sess *RecoverySession) Publish(dst string, total int64) error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if err := sess.waitAsyncCheckpoint(); err != nil {
		return err
	}
	if err := sess.ensureActive(); err != nil {
		return err
	}
	f, err := sess.ensureData()
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() != total || sess.hashed != total {
		return fmt.Errorf("%w: 发布数据长度不符", ErrRecoveryMeta)
	}
	if err := f.Chmod(0o444); err != nil {
		return err
	}
	h := &sess.store.recoveryHooks
	// The full fsync below covers both file data and the chmod metadata. Keep
	// the dataSync seam callable for fault-injection tests, but do not issue a
	// redundant fdatasync in production.
	if err := h.doPublishDataSync(f); err != nil {
		return err
	}
	// Chmod changes inode metadata: fdatasync is not sufficient here.
	// doMetaSync is the injectable full-file fsync seam, also used by JSON.
	if err := h.doMetaSync(f); err != nil {
		return err
	}
	if err := sess.closeData(); err != nil {
		return err
	}
	after, err := h.doStat(sess.part)
	if err != nil {
		return err
	}
	if !after.Mode().IsRegular() || after.Size() != total || !os.SameFile(fi, after) {
		return fmt.Errorf("%w: 发布 Close/stat 不一致", ErrRecoveryMeta)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := h.doRename(sess.part, dst); err != nil {
		return err
	}
	sess.published = true
	// 跨目录 rename 必须同时持久化源目录的移除，避免崩溃后旧 part 路径复现。
	// 两个目录互不依赖，并行 Sync 缩短发布尾延迟；任一失败都如实返回。
	errCh := make(chan error, 2)
	go func() { errCh <- h.doDirSync(sess.store.recoveryDir()) }()
	go func() { errCh <- h.doDirSync(filepath.Dir(dst)) }()
	err1, err2 := <-errCh, <-errCh
	if err1 != nil {
		return err1
	}
	return err2
}

// Reset 先撤 meta 再截断 part；截断后不留下可续传的 meta。
func (sess *RecoverySession) Reset() error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.waitProgress(); err != nil {
		return err
	}
	if err := sess.ensureActive(); err != nil {
		return err
	}
	return sess.resetPart()
}

// Drop 配对删除 part/meta（及残留 tmp）；meta 优先。
func (sess *RecoverySession) Drop() error {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	// A failed checkpoint must not preserve a previously valid recovery pair.
	// Drain the worker before cleanup, but retain its error for the caller.
	progressErr := sess.waitProgress()
	asyncErr := sess.waitAsyncCheckpoint()
	if err := sess.ensureActive(); err != nil {
		return errors.Join(progressErr, asyncErr, err)
	}
	firstErr := errors.Join(progressErr, asyncErr, sess.closeData())
	if sess.published {
		// rename 已封口且源/目标目录已 Sync；meta/part 只是可清理的旧记录。
		// 这里不额外做目录屏障：崩溃后残留 meta 会因 part 缺失被 Load
		// fail-closed 拒绝，不构成数据/发布持久化缺口。
		for _, p := range []string{sess.meta, sess.part, sess.meta + ".tmp"} {
			if err := sess.store.recoveryHooks.doRemove(p); err != nil && !os.IsNotExist(err) {
				firstErr = errors.Join(firstErr, err)
			}
		}
		return firstErr
	}
	if err := sess.revokeRecoveryMeta(); err != nil {
		return errors.Join(firstErr, err)
	}
	for _, p := range []string{sess.part, sess.meta + ".tmp"} {
		if err := sess.store.recoveryHooks.doRemove(p); err != nil && !os.IsNotExist(err) {
			firstErr = errors.Join(firstErr, err)
		}
	}
	return firstErr
}

// ImportLegacy 把旧 partial 当作不可信的临时字节导入：注册旧 BeginFill +
// 旧 part 独立严格 flock，只复制字节并按当前字节算前缀 hash，全程不解析
// 旧 metadata（尤其不读 URL），新 meta 落盘成功后才删旧配对。
func (sess *RecoverySession) ImportLegacy(cacheKey string, total int64) (*RecoveryMeta, error) {
	sess.stateMu.Lock()
	defer sess.stateMu.Unlock()
	if err := sess.ensureActive(); err != nil {
		return nil, err
	}
	if total < 0 {
		return nil, fmt.Errorf("%w: total 为负", ErrRecoveryMeta)
	}
	// BeginFill 必须在打开旧 part 之前登记。
	end := sess.store.BeginFill(cacheKey)
	defer end()
	oldPart, _ := sess.store.PartialPaths(cacheKey)
	old, err := os.OpenFile(oldPart, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	fi, err := old.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: 旧 part 非普通文件", ErrRecoveryMeta)
	}
	if fi.Size() > total {
		return nil, fmt.Errorf("%w: 旧 part %d 字节超过 total %d", ErrRecoveryMeta, fi.Size(), total)
	}
	// 独立严格 flock；不支持时 fail closed，busy 与 IO 错误区分。
	if err := sess.store.flockStrict(old, true, context.Background()); err != nil {
		return nil, err
	}
	defer func() {
		_ = sess.store.recoveryHooks.doFlock(int(old.Fd()), syscall.LOCK_UN)
	}()

	if err := sess.resetPart(); err != nil {
		return nil, err
	}
	copied, err := io.CopyN(sess.data, old, fi.Size())
	if err != nil || copied != fi.Size() {
		return nil, fmt.Errorf("复制旧 partial 失败: n=%d err=%v", copied, err)
	}
	sess.hasher = sha256.New()
	if err := hashFilePrefixInto(sess.part, copied, sess.hasher); err != nil {
		return nil, err
	}
	sess.hashed = copied
	sum := hex.EncodeToString(sess.hasher.Sum(nil))
	m := &RecoveryMeta{
		Version:        RecoveryVersion,
		IdentitySHA256: sess.id,
		CacheKey:       cacheKey,
		Total:          total,
		Have:           copied,
		PrefixSHA256:   sum,
		UpdatedUnix:    time.Now().Unix(),
	}
	if err := sess.checkpoint(m); err != nil {
		return nil, err
	}
	// 只有 data Sync/Close/stat 与新 meta 全部持久化，才删旧配对；这里不解析旧 meta 的内容。
	sess.store.DropPartial(cacheKey)
	return m, nil
}
