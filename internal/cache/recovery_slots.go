package cache

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"syscall"
)

// The v2 container retains v1 logical metadata, but never masquerades as JSON.
// Slots occupy disjoint 64KiB regions and the inode is never truncated in place.
const recoverySlotBytes = 64 << 10
const recoveryContainerBytes = 2 * recoverySlotBytes
const recoverySlotHeader = 96

var recoverySlotMagic = [8]byte{'M', 'L', 'R', '2', 'S', 'L', 'T', 0}

type recoverySlot struct {
	index int
	seq   uint64
	epoch [16]byte
	dev   uint64
	ino   uint64
	meta  *RecoveryMeta
}

func encodeRecoverySlot(slot recoverySlot) ([]byte, error) {
	if slot.index < 0 || slot.index > 1 || slot.seq == 0 || slot.epoch == [16]byte{} {
		return nil, fmt.Errorf("%w: invalid slot identity", ErrRecoveryMeta)
	}
	payload, err := json.Marshal(slot.meta)
	if err != nil {
		return nil, err
	}
	if len(payload) > recoveryMaxMeta {
		return nil, fmt.Errorf("%w: metadata too large", ErrRecoveryMeta)
	}
	b := make([]byte, recoverySlotBytes)
	copy(b[:8], recoverySlotMagic[:])
	binary.BigEndian.PutUint32(b[8:12], 2)
	binary.BigEndian.PutUint32(b[12:16], uint32(slot.index))
	binary.BigEndian.PutUint64(b[16:24], slot.seq)
	copy(b[24:40], slot.epoch[:])
	binary.BigEndian.PutUint32(b[40:44], uint32(len(payload)))
	binary.BigEndian.PutUint64(b[48:56], slot.dev)
	binary.BigEndian.PutUint64(b[56:64], slot.ino)
	copy(b[recoverySlotHeader:], payload)
	sum := sha256.Sum256(b[:len(b)-sha256.Size])
	copy(b[len(b)-sha256.Size:], sum[:])
	return b, nil
}

func decodeRecoverySlot(b []byte, index int, id string) (*recoverySlot, error) {
	if len(b) != recoverySlotBytes {
		return nil, fmt.Errorf("%w: short slot", ErrRecoveryMeta)
	}
	sum := sha256.Sum256(b[:len(b)-sha256.Size])
	if !bytes.Equal(sum[:], b[len(b)-sha256.Size:]) {
		return nil, nil // incomplete target slot; the other confirmed slot survives
	}
	if !bytes.Equal(b[:8], recoverySlotMagic[:]) || binary.BigEndian.Uint32(b[8:12]) != 2 || int(binary.BigEndian.Uint32(b[12:16])) != index {
		return nil, fmt.Errorf("%w: unknown valid slot format", ErrRecoveryMeta)
	}
	n := int(binary.BigEndian.Uint32(b[40:44]))
	seq := binary.BigEndian.Uint64(b[16:24])
	var epoch [16]byte
	copy(epoch[:], b[24:40])
	if n < 1 || n > recoveryMaxMeta || seq == 0 || epoch == [16]byte{} {
		return nil, fmt.Errorf("%w: invalid slot bounds", ErrRecoveryMeta)
	}
	for _, region := range [][]byte{b[44:48], b[64:recoverySlotHeader], b[recoverySlotHeader+n : len(b)-sha256.Size]} {
		for _, x := range region {
			if x != 0 {
				return nil, fmt.Errorf("%w: nonzero reserved slot bytes", ErrRecoveryMeta)
			}
		}
	}
	m, err := decodeRecoveryJSON(b[recoverySlotHeader:recoverySlotHeader+n], id)
	if err != nil {
		return nil, err
	}
	return &recoverySlot{index: index, seq: seq, epoch: epoch,
		dev: binary.BigEndian.Uint64(b[48:56]), ino: binary.BigEndian.Uint64(b[56:64]), meta: m}, nil
}

func decodeRecoveryJSON(b []byte, id string) (*RecoveryMeta, error) {
	if len(b) > recoveryMaxMeta {
		return nil, fmt.Errorf("%w: metadata too large", ErrRecoveryMeta)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var m RecoveryMeta
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRecoveryMeta, err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("%w: trailing metadata", ErrRecoveryMeta)
	}
	if err := validateRecoveryMeta(&m, id); err != nil {
		return nil, err
	}
	return &m, nil
}

func readRecoveryContainer(path, id string) (*RecoveryMeta, *recoverySlot, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() || (fi.Size() > recoveryMaxMeta && fi.Size() != recoveryContainerBytes) {
		return nil, nil, fmt.Errorf("%w: invalid metadata file", ErrRecoveryMeta)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(fi, actual) {
		return nil, nil, fmt.Errorf("%w: metadata inode changed", ErrRecoveryMeta)
	}
	b, err := io.ReadAll(io.LimitReader(f, recoveryContainerBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(b) != recoveryContainerBytes {
		m, err := decodeRecoveryJSON(b, id)
		return m, nil, err
	}
	var selected *recoverySlot
	for i := 0; i < 2; i++ {
		slot, err := decodeRecoverySlot(b[i*recoverySlotBytes:(i+1)*recoverySlotBytes], i, id)
		if err != nil {
			return nil, nil, err
		}
		if slot == nil {
			continue
		}
		if selected != nil {
			// seq 是唯一代际凭证：同一个 container 内两个自校验槽只要 epoch/dev/ino
			// 相同且 seq 不同，就一定是同一会话的先后两次写入，后者生效。
			// 不能再用 Have 单调性判冲突——丢尾崩溃后 Load 合法回退到较早进度点，
			// 会写入「seq 更大、Have 更小」的槽（见 writeMetaAfterClamp）。
			if slot.epoch != selected.epoch || slot.dev != selected.dev || slot.ino != selected.ino || slot.seq == selected.seq {
				return nil, nil, fmt.Errorf("%w: conflicting slots", ErrRecoveryMeta)
			}
		}
		if selected == nil || slot.seq > selected.seq {
			selected = slot
		}
	}
	if selected == nil {
		return nil, nil, fmt.Errorf("%w: no complete slot", ErrRecoveryMeta)
	}
	return selected.meta, selected, nil
}

func dataInode(fi os.FileInfo) (uint64, uint64, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("%w: no inode identity", ErrRecoveryMeta)
	}
	return uint64(st.Dev), st.Ino, nil
}

// writeMeta runs after the corresponding data barrier. asyncDone serializes all
// uses, and release/reset/load drain the worker before changing either pathname.
func (sess *RecoverySession) writeMeta(m *RecoveryMeta) error {
	return sess.writeMetaInternal(m, true, false)
}

// writeMetaWith 写槽；doSync=false 表示只写页缓存，不等落盘（主流进度语义）。
func (sess *RecoverySession) writeMetaWith(m *RecoveryMeta, doSync bool) error {
	return sess.writeMetaInternal(m, doSync, false)
}

// writeMetaAfterClamp 允许 Have 回退到较早的进度点：崩溃后按已验证的
// 旧记录点续传，属于合法回退，不是代际倒退。
func (sess *RecoverySession) writeMetaAfterClamp(m *RecoveryMeta) error {
	return sess.writeMetaInternal(m, true, true)
}

func (sess *RecoverySession) writeMetaInternal(m *RecoveryMeta, doSync, allowRewind bool) error {
	if err := validateRecoveryMeta(m, sess.id); err != nil {
		return err
	}
	partInfo, err := os.Lstat(sess.part)
	if err != nil || !partInfo.Mode().IsRegular() {
		return fmt.Errorf("%w: data stat: %v", ErrRecoveryMeta, err)
	}
	dev, ino, err := dataInode(partInfo)
	if err != nil {
		return err
	}
	_, previous, err := readRecoveryContainer(sess.meta, sess.id)
	fresh := os.IsNotExist(err)
	if err != nil && !fresh {
		return err
	}
	if previous == nil || previous.dev != dev || previous.ino != ino {
		return sess.initializeRecoverySlots(m, dev, ino)
	}
	if previous.seq == math.MaxUint64 || (!allowRewind && m.Have < previous.meta.Have) {
		return fmt.Errorf("%w: invalid checkpoint generation", ErrRecoveryMeta)
	}
	slot := recoverySlot{index: 1 - previous.index, seq: previous.seq + 1, epoch: previous.epoch, dev: dev, ino: ino, meta: m}
	b, err := encodeRecoverySlot(slot)
	if err != nil {
		return err
	}
	before, err := os.Lstat(sess.meta)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(sess.meta, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || opened.Size() != recoveryContainerBytes || !os.SameFile(before, opened) {
		return fmt.Errorf("%w: metadata inode changed", ErrRecoveryMeta)
	}
	if n, err := f.WriteAt(b, int64(slot.index*recoverySlotBytes)); err != nil {
		return err
	} else if n != len(b) {
		return io.ErrShortWrite
	}
	if doSync {
		if err := sess.store.recoveryHooks.doMetaSync(f); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	after, err := os.Lstat(sess.meta)
	if err != nil || !os.SameFile(before, after) || after.Size() != recoveryContainerBytes {
		return fmt.Errorf("%w: metadata changed after Sync", ErrRecoveryMeta)
	}
	return nil
}

func (sess *RecoverySession) initializeRecoverySlots(m *RecoveryMeta, dev, ino uint64) error {
	var epoch [16]byte
	if _, err := rand.Read(epoch[:]); err != nil {
		return err
	}
	b, err := encodeRecoverySlot(recoverySlot{index: 0, seq: 1, epoch: epoch, dev: dev, ino: ino, meta: m})
	if err != nil {
		return err
	}
	container := make([]byte, recoveryContainerBytes)
	copy(container, b)
	tmp := sess.meta + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0644)
	if err != nil {
		return err
	}
	if n, err := f.Write(container); err != nil {
		f.Close()
		return err
	} else if n != len(container) {
		f.Close()
		return io.ErrShortWrite
	}
	if err := sess.store.recoveryHooks.doMetaSync(f); err != nil {
		f.Close()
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

// revokeRecoveryMeta persists removal before any data inode can be replaced.
// An existing part requires the barrier even if an earlier unlink made meta
// ENOENT; a new session must not bypass an interrupted revocation.
func (sess *RecoverySession) revokeRecoveryMeta() error {
	_, metaErr := os.Lstat(sess.meta)
	if metaErr != nil && !os.IsNotExist(metaErr) {
		return metaErr
	}
	_, partErr := os.Lstat(sess.part)
	if partErr != nil && !os.IsNotExist(partErr) {
		return partErr
	}
	if err := sess.store.recoveryHooks.doRemove(sess.meta); err != nil && !os.IsNotExist(err) {
		return err
	}
	if metaErr == nil || partErr == nil {
		return sess.store.recoveryHooks.doDirSync(sess.store.recoveryDir())
	}
	return nil
}

// ReadRecoveryMetaSnapshot strictly decodes a frozen metadata snapshot without
// acquiring a live session or draining a worker. It never validates data bytes.
func ReadRecoveryMetaSnapshot(path, id string) (*RecoveryMeta, error) {
	m, _, err := readRecoveryContainer(path, id)
	return m, err
}
