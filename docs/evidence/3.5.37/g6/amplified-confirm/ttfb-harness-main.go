package main

// G6 §8.3 TTFB three-metric harness. Compiled identically against baseline
// and candidate trees (only the go.mod replace target differs).
// (1) handler-to-Flush-return latency (attribution only)
// (2) real client TTFB: request start -> first byte received (primary verdict)
// (3) existing ttfb histogram param (upstreamRequestFrom, listed separately)
// Also records first-segment streaming timeline (T18 no full-buffer regression).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

type flushTracker struct {
	http.ResponseWriter
	onFlush func()
}

func (f *flushTracker) Flush() {
	if fl, ok := f.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	} else {
		_ = http.NewResponseController(f.ResponseWriter).Flush()
	}
	if f.onFlush != nil {
		f.onFlush()
	}
}

func (f *flushTracker) Unwrap() http.ResponseWriter { return f.ResponseWriter }

type record struct {
	Variant       string  `json:"variant"`
	Run           int     `json:"run"`
	HandlerFlushMS float64 `json:"handler_flush_ms"`
	ClientTTFBMS  float64 `json:"client_ttfb_ms"`
	TtfbParamMS   float64 `json:"ttfb_param_ms"`
	TtfbParamN    float64 `json:"ttfb_param_count"`
	TotalMS       float64 `json:"total_ms"`
	FirstChunkB   int     `json:"first_chunk_bytes"`
	BodyBytes     int     `json:"body_bytes"`
	Sha256        string  `json:"sha256"`
	StatusCode    int     `json:"status_code"`
	CacheHeader   string  `json:"cache_header"`
	ParallelHdr   string  `json:"parallel_header"`
	CacheHit      float64 `json:"cache_hit"`
	CacheMiss     float64 `json:"cache_miss"`
	ChunkFirstMS  float64 `json:"first_chunk_client_ms"`
	ChunkLastMS   float64 `json:"last_chunk_client_ms"`
}

func main() {
	variant := flag.String("variant", "cand", "base|cand")
	run := flag.Int("run", 1, "pair index")
	bodyMB := flag.Int("mb", 8, "body size in MiB")
	flag.Parse()

	metrics.Enable()
	body := bytes.Repeat([]byte("G6-TTFB-0123456789abcdef"), (*bodyMB<<20)/24+1)[: *bodyMB<<20]
	bodySHA := sha256.Sum256(body)
	wantSHA := hex.EncodeToString(bodySHA[:])

	const chunk = 64 << 10
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusOK)
		for off := 0; off < len(body); off += chunk {
			end := off + chunk
			if end > len(body) {
				end = len(body)
			}
			_, _ = w.Write(body[off:end])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(30 * time.Millisecond)
		}
	}))
	defer up.Close()

	dir, err := os.MkdirTemp("/tmp", "g6-ttfb-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		panic(err)
	}
	defer st.Close()
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		panic(err)
	}
	// addSchedSource equivalent (scheduler_integration_test.go:34)
	id, err := st.AddSource(store.Source{Name: "mirror", BaseURL: up.URL, Status: "usable", Enabled: true, GithubCap: 1, DockerCap: 1})
	if err != nil {
		panic(err)
	}
	for i := 0; i < 3; i++ {
		if err := st.AddCheck(store.Check{SourceID: id, Kind: "github", Tier: 3, OK: true, LatencyMS: 50, SpeedKBps: 5000}); err != nil {
			panic(err)
		}
	}
	g := gateway.New(st, gateway.Options{
		Policies: v2authtest.New(nil, true),
		Cache:    cs,
		RawBase:  "https://raw.githubusercontent.com",
		MaxBytes: 1 << 20, // force streaming (< 8 MiB body)
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	g.SetScheduler(scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3}))

	var mu sync.Mutex
	var handlerFlush time.Time
		gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			entry := time.Now()
			ft := &flushTracker{ResponseWriter: w, onFlush: func() {
				mu.Lock()
				if handlerFlush.IsZero() {
					handlerFlush = time.Now()
				}
				mu.Unlock()
			}}
			ghReq := r.Clone(r.Context())
			u, _ := url.Parse("http://gw/gh/o/r/releases/download/v1/slow.bin")
			ghReq.URL = u
			ghReq.Host = "gw"
			g.ServeGH(ft, ghReq)
			_ = entry
		}))
	defer gw.Close()

	cli := &http.Client{Timeout: 60 * time.Second}
	target := gw.URL + "/gh/o/r/releases/download/v1/slow.bin"
	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		panic(err)
	}
	req.Host = "gw"
	resp, err := cli.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	var got bytes.Buffer
	firstChunk := 0
	firstChunkMS := 0.0
	lastChunkMS := 0.0
	buf := make([]byte, chunk)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			now := time.Since(start).Seconds() * 1000
			if firstChunk == 0 {
				firstChunk = n
				firstChunkMS = now
			}
			lastChunkMS = now
			got.Write(buf[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			panic(rerr)
		}
	}
	total := time.Since(start).Seconds() * 1000
	mu.Lock()
	hf := handlerFlush.Sub(start).Seconds() * 1000
	mu.Unlock()

	// scrape existing ttfb histogram (upstreamRequestFrom)
	rec := httptest.NewRecorder()
	metrics.Get().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	ttfbSum, ttfbCount := 0.0, 0.0
	cacheHit, cacheMiss := 0.0, 0.0
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if strings.HasPrefix(line, `mirrorlens_cache_requests_total{scene="github",result="hit"} `) {
			cacheHit, _ = strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, `mirrorlens_cache_requests_total{scene="github",result="hit"} `)), 64)
		}
		if strings.HasPrefix(line, `mirrorlens_cache_requests_total{scene="github",result="miss"} `) {
			cacheMiss, _ = strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, `mirrorlens_cache_requests_total{scene="github",result="miss"} `)), 64)
		}
		if strings.HasPrefix(line, `mirrorlens_source_ttfb_seconds_sum{kind="release",mode="stream"} `) {
			ttfbSum, _ = strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, `mirrorlens_source_ttfb_seconds_sum{kind="release",mode="stream"} `)), 64)
		}
		if strings.HasPrefix(line, `mirrorlens_source_ttfb_seconds_count{kind="release",mode="stream"} `) {
			ttfbCount, _ = strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, `mirrorlens_source_ttfb_seconds_count{kind="release",mode="stream"} `)), 64)
		}
	}
	paramMS := 0.0
	if ttfbCount > 0 {
		paramMS = ttfbSum / ttfbCount * 1000
	}
	gotSHA := sha256.Sum256(got.Bytes())
	r := record{
		Variant: *variant, Run: *run,
		HandlerFlushMS: hf,
		ClientTTFBMS:   firstChunkMS,
		TtfbParamMS:    paramMS,
		TtfbParamN:     ttfbCount,
		TotalMS:        total,
		FirstChunkB:    firstChunk,
		BodyBytes:      got.Len(),
		Sha256:         hex.EncodeToString(gotSHA[:]),
		StatusCode:     resp.StatusCode,
		CacheHeader:    resp.Header.Get("X-ML-Cache"),
		ParallelHdr:    resp.Header.Get("X-ML-Parallel"),
		CacheHit:       cacheHit,
		CacheMiss:      cacheMiss,
		ChunkFirstMS:   firstChunkMS,
		ChunkLastMS:    lastChunkMS,
	}
	if r.Sha256 != wantSHA || r.BodyBytes != len(body) || r.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "BODY MISMATCH status=%d got=%d want=%d sha=%s want=%s body=%q\n", r.StatusCode, r.BodyBytes, len(body), r.Sha256, wantSHA, got.String())
		os.Exit(2)
	}
	b, _ := json.Marshal(r)
	fmt.Println(string(b))
}
