package gateway

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// countOpenFDTo 统计本进程打开、且 readlink 恰好指向 target 的 FD 数。
// 只匹配恢复锁文件路径，HTTP 连接池常驻 socket 等无关 FD 不计入，
// 避免用整个进程 FD 总数做误判。
func countOpenFDTo(t *testing.T, target string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("无 /proc/self/fd，跳过 FD 检查: %v", err)
	}
	n := 0
	for _, e := range entries {
		p, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if err != nil {
			continue
		}
		if p == target {
			n++
		}
	}
	return n
}

func sameShardOtherIdentity(id string) string {
	alt := id[:63] + "0"
	if alt == id {
		alt = id[:63] + "1"
	}
	return alt
}

// 摘要不符触发 failAndDrop 后，退出清理仍必须释放 shard gate + 锁 FD：
//  1. 同 identity 能立即重新获取（不得被泄漏的会话占用）；
//  2. 同 shard、不同 identity 不被连带阻塞；
//  3. 该 shard 的锁 FD 回稳为 0（排除 HTTP 连接池正常常驻连接）。
//
// 旧实现里 failAndDrop 后 rec=nil，退出 defer 的 rec.release() 落到 nil，
// 不 Release session，上述三条都会失败。
func TestRecoveryLeakAfterDigestMismatch(t *testing.T) {
	g, up, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/" + up.blobDigest()

	wrong := bytes.Repeat([]byte("Z"), len(blobBytes))
	g.cli.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Header:        http.Header{"Content-Length": []string{strconv.Itoa(len(wrong))}},
			Body:          io.NopCloser(bytes.NewReader(wrong)),
			ContentLength: int64(len(wrong)),
			Request:       req,
		}, nil
	})

	// 冷流：total=len(wrong)=len(blobBytes)，sent==total 但内容摘要不符，
	// 走 failAndDrop + rec=nil 分支。
	blobGet(g, tok, path)

	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatalf("同一 blob 应仍有恢复资格")
	}
	id := q.identity
	lockPath := filepath.Join(g.CacheRoot(), "blob-recovery-v1", ".lock-"+id[:2])

	if n := countOpenFDTo(t, lockPath); n != 0 {
		t.Fatalf("摘要不符后本 shard 锁 FD 泄漏：仍打开 %d 个 %s", n, lockPath)
	}

	sess, err := g.cache.TryAcquireRecovery(id)
	if err != nil {
		t.Fatalf("同 identity 重新获取失败（释放泄漏）: %v", err)
	}
	sess.Release()

	altSess, err := g.cache.TryAcquireRecovery(sameShardOtherIdentity(id))
	if err != nil {
		t.Fatalf("同 shard、不同 identity 被连带阻塞: %v", err)
	}
	altSess.Release()

	if n := countOpenFDTo(t, lockPath); n != 0 {
		t.Fatalf("释放后本 shard 锁 FD 未回稳：仍打开 %d 个", n)
	}
}
