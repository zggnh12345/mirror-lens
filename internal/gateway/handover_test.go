package gateway

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestZeroStallBlobHandoverDisabledByDefault(t *testing.T) {
	var o Options
	if o.ZeroStallBlobHandoverEnabled {
		t.Fatal("Options 零值必须关闭 A1")
	}
	g := New(nil, o)
	if g.zeroStallHandover {
		t.Fatal("Gateway 默认零值必须关闭 A1")
	}
}

func TestHandoverRingRequiresContiguousChunks(t *testing.T) {
	r := newOverlapRing(100)
	if err := r.append(100, []byte("abcd")); err != nil {
		t.Fatal(err)
	}
	if err := r.append(200, []byte("ef")); err != errRingDiscontinuity {
		t.Fatalf("不连续追加必须失败: %v", err)
	}
	if err := r.append(104, []byte("ef")); err != nil {
		t.Fatal(err)
	}
	got, ok := r.bytesAt(100, 6)
	if !ok || string(got) != "abcdef" {
		t.Fatalf("ring 内容错: %q ok=%v", got, ok)
	}
}

func TestHandoverRejectsOverlapRingOverflow(t *testing.T) {
	r := newOverlapRing(0)
	big := make([]byte, hoRingBytes+1)
	if err := r.append(0, big); err != errRingOverflow {
		t.Fatalf("超限必须 fail closed: %v", err)
	}
}

func TestHandoverRejectsOverlapMismatch(t *testing.T) {
	h := &handoverProbe{probeOffset: 100, ring: newOverlapRing(100), buffer: newProbeBuffer(100)}
	_ = h.ring.append(100, []byte("abcdef"))
	_ = h.buffer.append(100, []byte("abcde"))
	_ = h.buffer.append(105, []byte("g"))
	if h.verifyOverlap(h.ring, 106) {
		t.Fatal("重叠字节不一致必须拒绝接管")
	}
	ok := &handoverProbe{probeOffset: 100, ring: newOverlapRing(100), buffer: newProbeBuffer(100)}
	_ = ok.ring.append(100, []byte("abcdef"))
	_ = ok.buffer.append(100, []byte("abcdef"))
	if !ok.verifyOverlap(ok.ring, 106) {
		t.Fatal("重叠字节一致时应可接管")
	}
}

func TestHandoverLeadMustCoverCurrentOffset(t *testing.T) {
	h := &handoverProbe{probeOffset: 100, ring: newOverlapRing(100), buffer: newProbeBuffer(100)}
	_ = h.ring.append(100, []byte("abcd"))
	_ = h.buffer.append(100, []byte("abcd"))
	h.ready.Store(true)
	h.speedBps.Store(hoFloorBps * 2)
	h.bytes.Store(hoMinSpeedSample)
	h.baseBps = hoFloorBps
	if h.readyFor(h.ring, 104, hoFloorBps) {
		t.Fatal("lead 不足时不得就绪")
	}
	_ = h.ring.append(104, make([]byte, hoLeadBytes))
	_ = h.buffer.append(104, make([]byte, hoLeadBytes))
	if !h.readyFor(h.ring, 104, hoFloorBps) {
		t.Fatal("lead 足够后应就绪")
	}
}

func TestHandoverTargetBufferFullBackpressuresWithoutBlockingOldSource(t *testing.T) {
	b := newProbeBuffer(0)
	for i := 0; i < hoProbeBufferBytes/hoChunk; i++ {
		if err := b.append(int64(i*hoChunk), make([]byte, hoChunk)); err != nil {
			t.Fatal(err)
		}
	}
	blocked := make(chan struct{})
	go func() {
		_ = b.append(hoProbeBufferBytes, []byte("x"))
		close(blocked)
	}()
	select {
	case <-blocked:
		t.Fatal("缓冲满时应背压停读，不得直接返回")
	case <-time.After(30 * time.Millisecond):
	}
	b.close()
	select {
	case <-blocked:
	case <-time.After(time.Second):
		t.Fatal("关闭后 worker 应退出")
	}
}

func TestHandoverProbeGlobalBudgetFullDoesNotWait(t *testing.T) {
	globalHandoverBudget.mu.Lock()
	oldSlots, oldBytes := globalHandoverBudget.slots, globalHandoverBudget.bytes
	globalHandoverBudget.slots = hoMaxProbes
	globalHandoverBudget.mu.Unlock()
	t.Cleanup(func() {
		globalHandoverBudget.mu.Lock()
		globalHandoverBudget.slots, globalHandoverBudget.bytes = oldSlots, oldBytes
		globalHandoverBudget.mu.Unlock()
	})
	if globalHandoverBudget.tryAcquire() {
		t.Fatal("并发槽满时必须立即拒绝，不排队")
	}
}

func hoResponse(status int, cr string, cl int64, digest string) *http.Response {
	h := make(http.Header)
	if cr != "" {
		h.Set("Content-Range", cr)
	}
	if cl >= 0 {
		h.Set("Content-Length", strconv.FormatInt(cl, 10))
	}
	if digest != "" {
		h.Set("Docker-Content-Digest", digest)
	}
	return &http.Response{StatusCode: status, Header: h, ContentLength: cl, Body: http.NoBody}
}

const hoDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestHandoverRequiresHTTP206(t *testing.T) {
	if validateHandoverResponse(hoResponse(200, "", 4, hoDigest), 0, 4, hoDigest) {
		t.Fatal("200 必须拒绝")
	}
}

func TestHandoverRejectsWrongContentRangeStart(t *testing.T) {
	if validateHandoverResponse(hoResponse(206, "bytes 1-3/4", 3, hoDigest), 0, 4, hoDigest) {
		t.Fatal("Range 起点错必须拒绝")
	}
}

func TestHandoverRejectsWrongContentRangeEndOrTotal(t *testing.T) {
	if validateHandoverResponse(hoResponse(206, "bytes 0-2/4", 3, hoDigest), 0, 4, hoDigest) {
		t.Fatal("Range 终点错必须拒绝")
	}
	if validateHandoverResponse(hoResponse(206, "bytes 0-3/5", 4, hoDigest), 0, 4, hoDigest) {
		t.Fatal("Range 总长错必须拒绝")
	}
}

func TestHandoverRejectsWrongContentLength(t *testing.T) {
	if validateHandoverResponse(hoResponse(206, "bytes 0-3/4", 3, hoDigest), 0, 4, hoDigest) {
		t.Fatal("Content-Length 不符必须拒绝")
	}
}

func TestHandoverRejectsMissingContentLength(t *testing.T) {
	if validateHandoverResponse(hoResponse(206, "bytes 0-3/4", -1, hoDigest), 0, 4, hoDigest) {
		t.Fatal("Content-Length 缺失必须拒绝")
	}
}

func TestHandoverRejectsDuplicateRangeHeaders(t *testing.T) {
	r := hoResponse(206, "bytes 0-3/4", 4, hoDigest)
	r.Header.Add("Content-Range", "bytes 0-3/4")
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("重复 Range 头必须拒绝")
	}
}

func TestHandoverRejectsDuplicateContentLength(t *testing.T) {
	r := hoResponse(206, "bytes 0-3/4", 4, hoDigest)
	r.Header.Add("Content-Length", "4")
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("重复 Content-Length 必须拒绝")
	}
}

func TestHandoverRejectsNonIdentityEncoding(t *testing.T) {
	r := hoResponse(206, "bytes 0-3/4", 4, hoDigest)
	r.Header.Set("Content-Encoding", "gzip")
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("非 identity 编码必须拒绝")
	}
}

func TestHandoverRejectsMultipartContentType(t *testing.T) {
	r := hoResponse(206, "bytes 0-3/4", 4, hoDigest)
	r.Header.Set("Content-Type", "multipart/byteranges; boundary=x")
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("multipart 必须拒绝")
	}
}

func TestHandoverRejectsNoStoreTarget(t *testing.T) {
	r := hoResponse(206, "bytes 0-3/4", 4, hoDigest)
	r.Header.Set("Cache-Control", "private, no-store")
	if validateHandoverResponse(r, 0, 4, hoDigest) {
		t.Fatal("private/no-store 目标必须拒绝")
	}
}

func TestBlobHandoverRequiresSingleDockerContentDigest(t *testing.T) {
	if !validateBlobDigest([]string{hoDigest}, hoDigest) {
		t.Fatal("规范单一 digest 应通过")
	}
}

func TestBlobHandoverRejectsMissingDockerContentDigest(t *testing.T) {
	if validateBlobDigest(nil, hoDigest) {
		t.Fatal("缺失 digest 必须拒绝")
	}
}

func TestBlobHandoverRejectsDuplicateDockerContentDigest(t *testing.T) {
	if validateBlobDigest([]string{hoDigest, hoDigest}, hoDigest) {
		t.Fatal("重复 digest 必须拒绝")
	}
}

func TestBlobHandoverRejectsWrongAlgorithmOrMalformedDigest(t *testing.T) {
	if validateBlobDigest([]string{"md5:" + strings.Repeat("a", 32)}, hoDigest) {
		t.Fatal("非 sha256 算法必须拒绝")
	}
	if validateBlobDigest([]string{"sha256:abc"}, hoDigest) {
		t.Fatal("非法格式必须拒绝")
	}
}

func TestBlobHandoverRejectsDigestMismatch(t *testing.T) {
	other := "sha256:" + strings.Repeat("b", 64)
	if validateBlobDigest([]string{other}, hoDigest) {
		t.Fatal("digest 不匹配必须拒绝")
	}
}
