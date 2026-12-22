package cache

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// blobs 是正式内容，tmp 是下载中的临时文件，partial 是续传用的半截文件。

// DiskUsage 按磁盘真实文件统计占用，不信索引里的 size：
// 文件可能被外部删掉而索引还挂着。WalkDir 不跟随符号链接。
func (s *Store) DiskUsage() (int64, error) {
	var total int64
	err := filepath.WalkDir(s.root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// ListBlobs 返回所有 blob 的 sha（文件名即哈希）。
func (s *Store) ListBlobs() ([]string, error) {
	root := filepath.Join(s.root, "blobs")
	shards, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, sh := range shards {
		if !sh.IsDir() || len(sh.Name()) != 2 {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, sh.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.Type()&os.ModeSymlink != 0 || f.IsDir() {
				continue
			}
			out = append(out, f.Name())
		}
	}
	return out, nil
}

// FSFree 返回文件系统剩余字节；这与配额允许用多少是两件事，面板分开显示。
func (s *Store) FSFree() (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.root, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

var flockWarn sync.Once

// lockFile 加排他锁，拿不到即别的进程在写。
// 文件系统不支持 flock 时返回 false 不报错：挂 NFS 不能让缓存整体失效。
func lockFile(f *os.File) (ok bool, err error) {
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, syscall.EWOULDBLOCK):
		return false, err
	case errors.Is(err, syscall.ENOTSUP), errors.Is(err, syscall.ENOLCK), errors.Is(err, syscall.EINVAL):
		flockWarn.Do(func() {
			log.Printf("缓存目录不支持文件锁（%v），跨进程保护降级为仅按时间判断", err)
		})
		return false, nil
	}
	return false, err
}

// SweepPartial 清理久未续传的半截文件。.part 与 .json 必须配对删，
// 只删一个会让下次续传拿到对不上的长度。
// 判断在用不靠 mtime（刚打开还没写的任务 mtime 也旧），而是抢文件锁：
// 抢到才算没人写，并持锁删除。
//
// 新 namespace 由 SweepRecovery 处理：两个 namespace 都在这里统一回收。
func (s *Store) SweepPartial(olderThan int64) (files int, freed int64, err error) {
	files, freed, err = s.SweepRecovery(olderThan)

	dir := s.partialDir()
	entries, err2 := os.ReadDir(dir)
	if err2 != nil {
		if os.IsNotExist(err2) {
			return files, freed, err
		}
		return files, freed, err2
	}
	// 按 base 归并：base.part + base.json
	bases := map[string]bool{}
	for _, e := range entries {
		n := e.Name()
		switch {
		case strings.HasSuffix(n, ".part"):
			bases[strings.TrimSuffix(n, ".part")] = true
		case strings.HasSuffix(n, ".json"):
			bases[strings.TrimSuffix(n, ".json")] = true
		case strings.HasSuffix(n, ".json.tmp"):
			// 写元信息时崩了留下的，直接清
			p := filepath.Join(dir, n)
			if fi, e2 := os.Stat(p); e2 == nil && fi.ModTime().Unix() < olderThan {
				if os.Remove(p) == nil {
					files++
				}
			}
		}
	}
	for base := range bases {
		part := filepath.Join(dir, base+".part")
		meta := filepath.Join(dir, base+".json")
		// 只有 .part 没有 .json：续传无从核对上游版本，永远救不回来。
		// 并行填充本来就不写 meta，客户端中断后留下的孤儿就是这种形态，
		// 等 partial_ttl 纯属白占盘，直接清（照样只删抢得到锁的）。
		if _, e := os.Stat(meta); os.IsNotExist(e) {
			if n, sz, ok := s.dropPartialLocked(part, meta); ok {
				files += n
				freed += sz
			}
			continue
		}
		if !s.stalePartial(part, meta, olderThan) {
			continue
		}
		n, sz, ok := s.dropPartialLocked(part, meta)
		if ok {
			files += n
			freed += sz
		}
	}
	return files, freed, nil
}

// stalePartial 取两个文件里较新的 mtime，都超期才算 stale。
func (s *Store) stalePartial(part, meta string, olderThan int64) bool {
	newest := int64(0)
	for _, p := range []string{part, meta} {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if fi.ModTime().Unix() > newest {
			newest = fi.ModTime().Unix()
		}
	}
	return newest > 0 && newest < olderThan
}

// dropPartialLocked 抢到锁才删；抢不到说明有进程在续传，跳过。
// 顺序固定：先文件锁（挡住已打开的写入者），再 fills 互斥锁（挡住
// 「已拿到 Lease、还没打开文件」的填充），检查与删除在同一段锁内完成。
func (s *Store) dropPartialLocked(part, meta string) (files int, freed int64, ok bool) {
	// 锁键统一用 base：和 BeginFill 登记的键保持一致。
	base := filepath.Base(part)
	f, err := os.OpenFile(part, os.O_RDWR, 0o644)
	if err != nil {
		if !os.IsNotExist(err) {
			return 0, 0, false
		}
		// 数据没了，元信息留着没用
		if fi, e := os.Stat(meta); e == nil {
			s.fillMu.Lock()
			defer s.fillMu.Unlock()
			if s.fillActiveLocked(base) {
				return 0, 0, false
			}
			if os.Remove(meta) == nil {
				return 1, fi.Size(), true
			}
		}
		return 0, 0, false
	}
	defer f.Close()

	locked, lerr := lockFile(f)
	if lerr != nil {
		return 0, 0, false // EWOULDBLOCK：有人在写
	}
	if locked {
		defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}
	// 不支持锁的文件系统退回只按时间判断

	s.fillMu.Lock()
	defer s.fillMu.Unlock()
	if s.fillActiveLocked(base) {
		return 0, 0, false
	}
	var size int64
	for _, p := range []string{part, meta} {
		if fi, e := os.Stat(p); e == nil {
			size += fi.Size()
		}
		if os.Remove(p) == nil {
			files++
		}
	}
	return files, size, true
}

// SweepRecovery 回收 blob-recovery-v1 namespace。
// 固定 .lock-<twohex> 是稳定锁文件，永不在线 unlink；只处理 <id>.part/.json(.tmp)。
// 每个 id 都 TrySession → 锁内重检 → 删；抢不到锁说明有活动会话，跳过。
// 合法 pair 用 meta 的进度时间（UpdatedUnix），孤儿退回 mtime 判断。
func (s *Store) SweepRecovery(olderThan int64) (files int, freed int64, err error) {
	dir := s.recoveryDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	bases := map[string]bool{}
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".lock-") {
			continue // 稳定锁文件永远不删
		}
		switch {
		case strings.HasSuffix(n, ".part"):
			if base := strings.TrimSuffix(n, ".part"); validRecoveryID(base) {
				bases[base] = true
			}
		case strings.HasSuffix(n, ".json"):
			if base := strings.TrimSuffix(n, ".json"); validRecoveryID(base) {
				bases[base] = true
			}
		case strings.HasSuffix(n, ".json.tmp"):
			// Checkpoint 写 meta 时崩了留下的临时文件：纳入 base 在锁内重检，
			// 避免删掉持锁正在写的 tmp（R1 §7）。
			if base := strings.TrimSuffix(n, ".json.tmp"); validRecoveryID(base) {
				bases[base] = true
			}
		}
	}
	for base := range bases {
		sess, ae := s.TryAcquireRecovery(base)
		if ae != nil {
			// busy：活动会话；unsupported/IO：fail closed，均不删。
			continue
		}
		func() {
			defer sess.Release()
			part := sess.part
			meta := sess.meta
			tmpMeta := meta + ".tmp"
			pfi, pe := os.Lstat(part)
			mfi, me := os.Lstat(meta)

			// 合法 pair：meta 严格可解析、identity 匹配、数据不短于 Have。
			// 双槽容器可能保留未 checkpoint 尾部，故 size>=Have 而非相等。
			legal := false
			var progress int64
			if pe == nil && me == nil && pfi.Mode().IsRegular() && mfi.Mode().IsRegular() {
				if m, merr := readRecoveryMetaStrict(meta, base); merr == nil && pfi.Size() >= m.Have {
					legal = true
					progress = m.UpdatedUnix
				}
			}
			stale := false
			if legal && progress > 0 {
				stale = progress < olderThan
			} else {
				// 孤儿（缺 meta / meta 损坏 / 进度时间不可用）退回 mtime。
				newest := int64(0)
				for _, fi := range []os.FileInfo{pfi, mfi} {
					if fi != nil && fi.ModTime().Unix() > newest {
						newest = fi.ModTime().Unix()
					}
				}
				stale = newest > 0 && newest < olderThan
			}
			if !stale {
				return
			}
			// 锁内重检孤儿 tmp：持锁者正在写的 tmp 其 base 也有活动会话，
			// 这里能拿到锁说明无活动 writer，再按 mtime 清。
			if tfi, te := os.Lstat(tmpMeta); te == nil && tfi.ModTime().Unix() < olderThan {
				if os.Remove(tmpMeta) == nil {
					files++
				}
			}

			var size int64
			var metaCounted, partCounted bool
			if fi, e := os.Lstat(meta); e == nil && fi.Mode().IsRegular() {
				size += fi.Size()
				metaCounted = true
			}
			if fi, e := os.Lstat(part); e == nil && fi.Mode().IsRegular() {
				size += fi.Size()
				partCounted = true
			}
			// 先撤 meta 并同步目录，失败则不碰 part（R1 §7）。
			if metaCounted || partCounted {
				if revErr := sess.revokeRecoveryMeta(); revErr != nil {
					return
				}
			}
			// revokeRecoveryMeta 已撤 meta；这里补删 part 与残留 tmp。
			if partCounted && os.Remove(part) == nil {
				files++
			}
			if metaCounted {
				files++
			} // meta 由 revokeRecoveryMeta 撤除
			freed += size
		}()
	}
	return files, freed, err
}
