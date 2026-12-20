package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/zggnh12345/mirror-lens/internal/cache"
)

// ---- hoc1* helpers (3.5.36 §11.4 named tests in this file only) ----

func hoc1RecoveryPart(g *Gateway, q recoveryQualified) string {
	return filepath.Join(g.CacheRoot(), "blob-recovery-v1", q.identity+".part")
}

func hoc1RecoveryMetaPath(g *Gateway, q recoveryQualified) string {
	return filepath.Join(g.CacheRoot(), "blob-recovery-v1", q.identity+".json")
}

func hoc1RecoveryParts(t *testing.T, g *Gateway) []string {
	t.Helper()
	dir := filepath.Join(g.CacheRoot(), "blob-recovery-v1")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			parts = append(parts, e.Name())
		}
	}
	return parts
}

func hoc1PartAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("recovery part %s should be gone, stat err=%v", filepath.Base(path), err)
	}
}

func hoc1NewCold(t *testing.T, full []byte) (*cache.Store, *cache.RecoverySession, *coldRecovery, recoveryQualified) {
	t.Helper()
	sha := sha256Hex(full)
	q := recoveryQualified{
		cacheKey: "hoc1-cache-key",
		host:     "registry.test",
		repo:     "library/alpine",
		digest:   "sha256:" + sha,
		sha:      sha,
		maxBytes: 64 << 20,
	}
	q.identity = cache.RecoveryIdentityFor(q.cacheKey, q.host, q.repo, q.digest)
	cs, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sess, err := cs.AcquireRecovery(context.Background(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Release)
	if err := sess.Begin(int64(len(full))); err != nil {
		t.Fatal(err)
	}
	rec := newColdRecovery(sess, q, int64(len(full)))
	return cs, sess, rec, q
}

// hoc1ReadOnlySessionData replaces the session's data FD with a read-only FD on
// the same part, so the next real Append fails with EBADF after n=0 bytes.
func hoc1ReadOnlySessionData(t *testing.T, sess *cache.RecoverySession, part string) {
	t.Helper()
	ro, err := os.Open(part)
	if err != nil {
		t.Fatal(err)
	}
	v := reflect.ValueOf(sess).Elem().FieldByName("data")
	if !v.IsValid() || v.Type() != reflect.TypeOf((*os.File)(nil)) {
		_ = ro.Close()
		t.Fatal("RecoverySession.data field unavailable")
	}
	old := *(**os.File)(unsafe.Pointer(v.UnsafeAddr()))
	*(**os.File)(unsafe.Pointer(v.UnsafeAddr())) = ro
	if old != nil {
		_ = old.Close()
	}
}

func hoc1LimitFileSize(t *testing.T, cur uint64) {
	t.Helper()
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	if cur > old.Max {
		t.Fatalf("requested file size limit %d exceeds hard limit %d", cur, old.Max)
	}
	lim := old
	lim.Cur = cur
	signal.Ignore(syscall.SIGXFSZ)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		signal.Reset(syscall.SIGXFSZ)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
			t.Errorf("restore RLIMIT_FSIZE: %v", err)
		}
		signal.Reset(syscall.SIGXFSZ)
	})
}

func hoc1Qualify(t *testing.T, f *hobFixture) recoveryQualified {
	t.Helper()
	q, ok := f.g.qualifyRecovery(f.req, f.plan)
	if !ok {
		t.Fatal("hob fixture is not recovery-qualified")
	}
	return q
}

func TestRecoveryOwnedHandoverUsesSingleAppendWriter(t *testing.T) {
	const total = int64(8 << 20)
	run := hod2StartGatedHandover(t, total, hod2Block, 10*time.Millisecond)
	f := run.f
	q := hoc1Qualify(t, f)
	part := hoc1RecoveryPart(f.g, q)

	hobWait(t, 6*time.Second, "old source blocked before target body starts", func() bool {
		return run.body.blocked.Load() && run.w.written.Load() == hod2Block
	})
	parts := hoc1RecoveryParts(t, f.g)
	if len(parts) != 1 || parts[0] != q.identity+".part" {
		t.Fatalf("recovery parts=%v want single %s.part", parts, q.identity)
	}
	fi, err := os.Stat(part)
	if err != nil {
		t.Fatalf("stat single append part: %v", err)
	}
	if got := fi.Size(); got != run.w.written.Load() {
		t.Fatalf("single append part size=%d want client-delivered prefix %d (probe bytes must not enter RecoverySession)", got, run.w.written.Load())
	}

	if aborted := hobAwait(t, run.ch); aborted != nil {
		t.Fatalf("handover stream aborted: %v", aborted)
	}
	if got := run.w.written.Load(); got != total {
		t.Fatalf("client bytes=%d want %d", got, total)
	}
	e, err := f.st.CacheGet(f.plan.CacheKey)
	if err != nil || e == nil {
		t.Fatalf("published cache entry missing: %+v err=%v", e, err)
	}
	got, err := os.ReadFile(f.g.cache.BlobPath(e.SHA256))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, f.data) {
		t.Fatalf("published blob differs from single-append source data: len=%d want %d", len(got), len(f.data))
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatalf("recovery part survived publish: %v", err)
	}
	if _, err := os.Stat(hoc1RecoveryMetaPath(f.g, q)); !os.IsNotExist(err) {
		t.Fatalf("recovery meta survived publish: %v", err)
	}
}

func TestRecoveryOwnedHandoverUpdatesMixedSourceMetadata(t *testing.T) {
	targetHeld := make(chan struct{})
	releaseTail := make(chan struct{})
	var heldOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseTail) }) }
	t.Cleanup(release)

	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		hold := start + int64(1536<<10)
		if hold > end+1 {
			hold = end + 1
		}
		_ = hobWriteChunks(w, f.data[start:hold])
		heldOnce.Do(func() { close(targetHeld) })
		<-releaseTail
	})
	q := hoc1Qualify(t, f)
	beforeFail := hobSourceFail(f.st, f.targetID)
	r := hobReqServerCtx(f.req)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-targetHeld:
	case <-time.After(6 * time.Second):
		t.Fatal("target did not provide handover lead")
	}
	select {
	case <-old.pumpDone:
	case <-time.After(5 * time.Second):
		t.Fatal("handover did not take over old source")
	}
	time.Sleep(100 * time.Millisecond)
	release()
	if aborted := hobAwait(t, ch); aborted != http.ErrAbortHandler {
		t.Fatalf("post-handover failure abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	meta := hobOnlyRecoveryMeta(t, f.g)
	if meta.Total != int64(len(f.data)) || meta.Have != w.written.Load() {
		t.Fatalf("recovery checkpoint total=%d have=%d want total=%d have=%d", meta.Total, meta.Have, len(f.data), w.written.Load())
	}
	if meta.IdentitySHA256 != q.identity || meta.CacheKey != q.cacheKey || meta.Repo != q.repo || meta.Digest != q.digest {
		t.Fatalf("handover checkpoint lost source identity: %+v", meta)
	}
	if !meta.Mixed || meta.LastSourceKind != "candidate" || meta.LastSourceID != f.targetID || meta.LastEndpointID != f.targetID {
		t.Fatalf("handover metadata mixed=%v kind=%q id=%d endpoint=%d want mixed/candidate/%d/%d", meta.Mixed, meta.LastSourceKind, meta.LastSourceID, meta.LastEndpointID, f.targetID, f.targetID)
	}
	if want := sha256Hex(f.data[:meta.Have]); meta.PrefixSHA256 != want {
		t.Fatalf("handover checkpoint prefix sha=%s want %s", meta.PrefixSHA256, want)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("failed post-handover target published cache: %+v", e)
	}
	if after := hobSourceFail(f.st, f.targetID); after <= beforeFail {
		t.Fatalf("target failure not settled after metadata update: before=%d after=%d", beforeFail, after)
	}
}

func TestRecoveryOwnedProbeAbandonLeavesMetadataUnchanged(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	q := hoc1Qualify(t, f)
	beforeFail := hobSourceFail(f.st, f.targetID)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 6*time.Second, "abandoned target probe", func() bool {
		return f.targetHits.Load() >= 1 && hobSourceFail(f.st, f.targetID) > beforeFail
	})
	progress := w.written.Load()
	hobWait(t, 4*time.Second, "old source continues after probe abandon", func() bool {
		return w.written.Load() >= progress+(256<<10)
	})
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling after abandoned probe aborted response: %v", aborted)
	}
	meta := hobOnlyRecoveryMeta(t, f.g)
	if meta.Total != int64(len(f.data)) || meta.Have != w.written.Load() {
		t.Fatalf("probe abandon checkpoint total=%d have=%d want total=%d have=%d", meta.Total, meta.Have, len(f.data), w.written.Load())
	}
	if meta.IdentitySHA256 != q.identity || meta.CacheKey != q.cacheKey || meta.Repo != q.repo || meta.Digest != q.digest {
		t.Fatalf("probe abandon lost recovery identity: %+v", meta)
	}
	if meta.Mixed || meta.LastSourceKind != "official" || meta.LastSourceID != 0 || meta.LastEndpointID != 0 {
		t.Fatalf("abandoned probe changed metadata: mixed=%v kind=%q id=%d endpoint=%d", meta.Mixed, meta.LastSourceKind, meta.LastSourceID, meta.LastEndpointID)
	}
	if want := sha256Hex(f.data[:meta.Have]); meta.PrefixSHA256 != want {
		t.Fatalf("probe abandon prefix sha=%s want %s", meta.PrefixSHA256, want)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("abandoned probe published cache: %+v", e)
	}
}

func TestRecoveryOwnedHandoverCheckpointPreservesSourceIdentity(t *testing.T) {
	const total = int64(24 << 20)
	run := hod2StartGatedHandover(t, total, hod2Block, 80*time.Millisecond)
	f := run.f
	q := hoc1Qualify(t, f)
	metaPath := hoc1RecoveryMetaPath(f.g, q)

	var snap *cache.RecoveryMeta
	hobWait(t, 12*time.Second, "mixed recovery progress meta after handover", func() bool {
		m, err := cache.ReadRecoveryMetaSnapshot(metaPath, q.identity)
		if err != nil || m == nil || !m.Mixed || m.Have <= hod2Block {
			return false
		}
		snap = m
		return true
	})
	if snap.Total != total || snap.Have <= hod2Block || snap.Have >= total {
		t.Fatalf("in-flight recovery checkpoint total=%d have=%d want total=%d block=%d<hv<total", snap.Total, snap.Have, total, hod2Block)
	}
	if snap.IdentitySHA256 != q.identity || snap.CacheKey != q.cacheKey || snap.LogicalHost != q.host || snap.Repo != q.repo || snap.Digest != q.digest {
		t.Fatalf("handover progress checkpoint lost source identity: %+v", snap)
	}
	if snap.LastSourceKind != "candidate" || snap.LastSourceID != f.targetID || snap.LastEndpointID != f.targetID {
		t.Fatalf("handover progress checkpoint source kind=%q id=%d endpoint=%d want candidate/%d/%d", snap.LastSourceKind, snap.LastSourceID, snap.LastEndpointID, f.targetID, f.targetID)
	}
	if want := sha256Hex(f.data[:snap.Have]); snap.PrefixSHA256 != want {
		t.Fatalf("handover progress checkpoint prefix sha=%s want %s", snap.PrefixSHA256, want)
	}
	if aborted := hobAwait(t, run.ch); aborted != nil {
		t.Fatalf("handover stream aborted: %v", aborted)
	}
	if got := run.w.written.Load(); got != total {
		t.Fatalf("client bytes=%d want %d", got, total)
	}
	e, err := f.st.CacheGet(f.plan.CacheKey)
	if err != nil || e == nil || e.SHA256 != f.sha || e.Size != total {
		t.Fatalf("cache after checkpoint handover entry=%+v err=%v", e, err)
	}
}

func TestRecoveryOwnedHandoverFinalDigestAndPublish(t *testing.T) {
	const total = int64(8 << 20)
	run := hod2StartGatedHandover(t, total, hod2Block, 10*time.Millisecond)
	f := run.f
	q := hoc1Qualify(t, f)
	if aborted := hobAwait(t, run.ch); aborted != nil {
		t.Fatalf("handover stream aborted: %v", aborted)
	}
	if got := run.w.written.Load(); got != total {
		t.Fatalf("client bytes=%d want %d", got, total)
	}
	if !bytesEqualDigest(f.data, f.sha) {
		t.Fatal("fixture data does not match expected digest")
	}
	e, err := f.st.CacheGet(f.plan.CacheKey)
	if err != nil || e == nil {
		t.Fatalf("final digest/publish cache entry=%+v err=%v", e, err)
	}
	if e.SHA256 != f.sha || e.Size != total || e.Verify != "verified" {
		t.Fatalf("published entry sha=%s size=%d verify=%q want %s/%d/verified", e.SHA256, e.Size, e.Verify, f.sha, total)
	}
	got, err := os.ReadFile(f.g.cache.BlobPath(e.SHA256))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(f.data) || !bytesEqualDigest(got, e.SHA256) || !bytes.Equal(got, f.data) {
		t.Fatalf("published blob len=%d digest=%s want len=%d digest=%s", len(got), sha256Hex(got), len(f.data), f.sha)
	}
	if _, err := os.Stat(hoc1RecoveryPart(f.g, q)); !os.IsNotExist(err) {
		t.Fatalf("recovery part survived final publish: %v", err)
	}
	if _, err := os.Stat(hoc1RecoveryMetaPath(f.g, q)); !os.IsNotExist(err) {
		t.Fatalf("recovery meta survived final publish: %v", err)
	}
}

func TestRecoveryOwnedAppendFailureDisablesHandover(t *testing.T) {
	f := hobNewFixture(t, true, 2<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	q := hoc1Qualify(t, f)
	part := hoc1RecoveryPart(f.g, q)
	hoc1LimitFileSize(t, 384<<10)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 6*time.Second, "recovery append failure to disable handover", func() bool {
		if w.written.Load() < 1<<20 {
			return false
		}
		_, err := os.Stat(part)
		return os.IsNotExist(err)
	})
	if hits := f.targetHits.Load(); hits != 0 {
		t.Fatalf("handover probe started after append failure: hits=%d", hits)
	}
	if _, err := os.Stat(hoc1RecoveryMetaPath(f.g, q)); !os.IsNotExist(err) {
		t.Fatalf("append failure left recovery meta: %v", err)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling after append failure aborted response: %v", aborted)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("append failure published cache: %+v", e)
	}
}

func TestRecoveryOwnedSnapshotPreservedAfterAppendFailure(t *testing.T) {
	full := make([]byte, 1<<20)
	for i := range full {
		full[i] = byte((i*17 + 29) % 253)
	}
	const prefixLen = 350 << 10
	cs, sess, rec, q := hoc1NewCold(t, full)
	if err := rec.append(full[:prefixLen]); err != nil {
		t.Fatalf("prefix append: %v", err)
	}
	if rec.have != prefixLen {
		t.Fatalf("prefix have=%d want %d", rec.have, prefixLen)
	}
	part := filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part")
	hoc1ReadOnlySessionData(t, sess, part)
	before := rec.have
	if err := rec.append(full[prefixLen:]); err == nil {
		t.Fatal("append after data FD became unwritable must fail")
	}
	if rec.have != before {
		t.Fatalf("failed append advanced have to %d want %d", rec.have, before)
	}
	state, err := sess.SnapshotDigestState()
	if err != nil {
		t.Fatalf("SnapshotDigestState after append failure: %v", err)
	}
	h := sha256.New()
	if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		t.Fatalf("unmarshal snapshot state: %v", err)
	}
	sum := sha256.Sum256(full[:prefixLen])
	if !bytes.Equal(h.Sum(nil), sum[:]) {
		t.Fatalf("snapshot digest=%x want preserved prefix digest=%x", h.Sum(nil), sum)
	}
	rec.failAndDrop()
	hoc1PartAbsent(t, part)
	if _, err := os.Stat(filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".json")); !os.IsNotExist(err) {
		t.Fatalf("failed append left recovery meta: %v", err)
	}
}

func TestRecoveryOwnedSnapshotPreservedAtPartNilTail(t *testing.T) {
	const total = int64(2 << 20)
	f := hobNewFixture(t, true, int(total), func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	q := hoc1Qualify(t, f)
	part := hoc1RecoveryPart(f.g, q)
	hoc1LimitFileSize(t, 384<<10)
	r := hobReqServerCtx(f.req)
	old := f.hobNewSlowPipe(64<<10, 80*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 6*time.Second, "append failure drops recovery part before tail", func() bool {
		if w.written.Load() < 1<<20 {
			return false
		}
		_, err := os.Stat(part)
		return os.IsNotExist(err)
	})
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("recovery-owned tail after part=nil aborted: %v", aborted)
	}
	if got := w.written.Load(); got != total {
		t.Fatalf("client bytes=%d want %d", got, total)
	}
	if hits := f.targetHits.Load(); hits != 0 {
		t.Fatalf("handover probe started after recovery session dropped: hits=%d", hits)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("recovery-owned bypass after append failure published cache: %+v", e)
	}
	hoc1PartAbsent(t, part)
	if _, err := os.Stat(hoc1RecoveryMetaPath(f.g, q)); !os.IsNotExist(err) {
		t.Fatalf("recovery-owned bypass left recovery meta: %v", err)
	}
}

func TestRecoveryOwnedSnapshotDigestHandoffUnchanged(t *testing.T) {
	full := make([]byte, 1<<20)
	for i := range full {
		full[i] = byte((i*43 + 11) % 249)
	}
	const prefixLen = 640 << 10
	cs, sess, rec, q := hoc1NewCold(t, full)
	if err := rec.append(full[:prefixLen]); err != nil {
		t.Fatalf("prefix append: %v", err)
	}
	ref := sha256.New()
	_, _ = ref.Write(full[:prefixLen])
	wantState, err := ref.(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		t.Fatalf("marshal reference sha state: %v", err)
	}
	part := filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part")
	hoc1ReadOnlySessionData(t, sess, part)
	if err := rec.append(full[prefixLen:]); err == nil {
		t.Fatal("append after data FD became unwritable must fail")
	}
	state, err := sess.SnapshotDigestState()
	if err != nil {
		t.Fatalf("SnapshotDigestState after append failure: %v", err)
	}
	if !bytes.Equal(state, wantState) {
		t.Fatalf("SnapshotDigestState changed handoff bytes: got=%x want=%x", state, wantState)
	}
	handoff := sha256.New()
	if err := handoff.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		t.Fatalf("unmarshal handoff state: %v", err)
	}
	_, _ = handoff.Write(full[prefixLen:])
	fullSum := sha256.Sum256(full)
	if !bytes.Equal(handoff.Sum(nil), fullSum[:]) || sha256Hex(full) != q.sha {
		t.Fatalf("handoff digest=%x want full digest=%x", handoff.Sum(nil), fullSum)
	}
	gotDigest, err := sess.Digest()
	if err != nil {
		t.Fatalf("Digest after append failure: %v", err)
	}
	if gotDigest != sha256Hex(full[:prefixLen]) {
		t.Fatalf("session Digest=%s want prefix digest=%s", gotDigest, sha256Hex(full[:prefixLen]))
	}
	rec.failAndDrop()
	hoc1PartAbsent(t, part)
}
