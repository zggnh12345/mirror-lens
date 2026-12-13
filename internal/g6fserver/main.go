package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

type ready struct {
	Addr      string `json:"addr"`
	PID       int    `json:"pid"`
	Token     string `json:"token"`
	Label     string `json:"label"`
	CacheRoot string `json:"cache_root"`
	DataDir   string `json:"data_dir"`
	Upstream  string `json:"upstream"`
}

type hrec struct {
	Path string `json:"path"`
	US   int64  `json:"us"`
}

var (
	active  atomic.Int64
	hmu     sync.Mutex
	hrecs   []hrec
	cacheSt *cache.Store
	storeSt *store.Store
	rootDir string
)

func procStatus() (rssKB, hwmKB int64) {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "VmRSS:":
			v, _ := strconv.ParseInt(f[1], 10, 64)
			rssKB = v
		case "VmHWM:":
			v, _ := strconv.ParseInt(f[1], 10, 64)
			hwmKB = v
		}
	}
	return
}

func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func recoveryDir() string { return filepath.Join(rootDir, "blob-recovery-v1") }

func countLockFDs() int {
	prefix := filepath.Join(recoveryDir(), ".lock-")
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	n := 0
	for _, e := range ents {
		target, err := os.Readlink(filepath.Join("/proc/self/fd", e.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, prefix) {
			n++
		}
	}
	return n
}

func recoveryInventory() ([]json.RawMessage, []string, []string) {
	ents, err := os.ReadDir(recoveryDir())
	if err != nil {
		return nil, nil, []string{err.Error()}
	}
	metas := make([]json.RawMessage, 0)
	files := make([]string, 0)
	errors := make([]string, 0)
	for _, entry := range ents {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		files = append(files, entry.Name())
		b, err := os.ReadFile(filepath.Join(recoveryDir(), entry.Name()))
		if err != nil || !json.Valid(b) {
			errors = append(errors, fmt.Sprintf("%s: read=%v validJSON=%v", entry.Name(), err, json.Valid(b)))
			continue
		}
		metas = append(metas, json.RawMessage(b))
	}
	return metas, files, errors
}

func state() map[string]any {
	_, metaFiles, metaErrors := recoveryInventory()
	entries, _ := storeSt.CacheList(1000000)
	rss, hwm := procStatus()
	hmu.Lock()
	hc := len(hrecs)
	hmu.Unlock()
	return map[string]any{
		"pid":             os.Getpid(),
		"active":          active.Load(),
		"cache_entries":   len(entries),
		"blobs":           countFiles(filepath.Join(rootDir, "blobs")),
		"partials":        countFiles(filepath.Join(rootDir, "partial")),
		"recovery_metas":  len(metaFiles),
		"recovery_errors": metaErrors,
		"lock_fds":        countLockFDs(),
		"handler_count":   hc,
		"vmrss_kb":        rss,
		"vmhwm_kb":        hwm,
	}
}

func clearAll() map[string]any {
	deadline := time.Now().Add(5 * time.Second)
	for active.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	entries, _ := storeSt.CacheList(1000000)
	keys := make([]string, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, e.Key)
	}
	_, _ = storeSt.CacheDeleteMany(keys)
	for _, sub := range []string{"blobs", "partial", "tmp"} {
		p := filepath.Join(rootDir, sub)
		_ = os.RemoveAll(p)
		_ = os.MkdirAll(p, 0o755)
	}
	rd := recoveryDir()
	_ = os.MkdirAll(rd, 0o755)
	if ents, err := os.ReadDir(rd); err == nil {
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), ".lock-") {
				continue
			}
			_ = os.RemoveAll(filepath.Join(rd, e.Name()))
		}
	}
	return state()
}

func handleControl(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/__g6f/resource":
		var usage syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		cpuUS := usage.Utime.Sec*1000000 + usage.Utime.Usec + usage.Stime.Sec*1000000 + usage.Stime.Usec
		_ = json.NewEncoder(w).Encode(map[string]int64{"cpu_us": cpuUS})
	case "/__g6f/ping":
		_, _ = w.Write([]byte(`{"ok":true}`))
	case "/__g6f/state":
		_ = json.NewEncoder(w).Encode(state())
	case "/__g6f/clear":
		_ = json.NewEncoder(w).Encode(clearAll())
	case "/__g6f/handler":
		hmu.Lock()
		out := make([]hrec, len(hrecs))
		copy(out, hrecs)
		hrecs = hrecs[:0]
		hmu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active":  active.Load(),
			"count":   len(out),
			"records": out,
		})
	case "/__g6f/cache":
		entries, err := storeSt.CacheList(1000000)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		files := make(map[string]int64)
		for _, entry := range entries {
			if fi, err := os.Stat(cacheSt.BlobPath(entry.SHA256)); err == nil && fi.Mode().IsRegular() {
				files[entry.SHA256] = fi.Size()
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"entries": entries, "file_sizes": files})
	case "/__g6f/recovery":
		metas, files, errors := recoveryInventory()
		_ = json.NewEncoder(w).Encode(map[string]any{"metas": metas, "files": files, "errors": errors})
	case "/__g6f/quit":
		_, _ = w.Write([]byte(`{"ok":true}`))
		go func() {
			time.Sleep(50 * time.Millisecond)
			os.Exit(0)
		}()
	default:
		http.NotFound(w, r)
	}
}

func main() {
	up := os.Getenv("G6F_UPSTREAM")
	data := os.Getenv("G6F_DATA")
	label := os.Getenv("G6F_LABEL")
	listen := os.Getenv("G6F_LISTEN")
	if up == "" || data == "" {
		log.Fatal("missing G6F_UPSTREAM/G6F_DATA")
	}
	if label == "" {
		label = "g6f"
	}
	if listen == "" {
		listen = "127.0.0.1:0"
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(data, "t.db"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	cs, err := cache.New(filepath.Join(data, "cache"))
	if err != nil {
		log.Fatalf("open cache: %v", err)
	}
	storeSt = st
	cacheSt = cs
	rootDir = cs.Root()

	ad := registryadapter.New("localhost", 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = "registry.test"

	g := gateway.New(st, gateway.Options{
		Cache:    cs,
		MaxBytes: 4 << 30,
		Registry: ad,
		Policies: v2authtest.New(nil, true),
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true, DialTimeout: 30 * time.Second}),
	})
	srcBase := "http://localhost"
	id, err := st.AddSource(store.Source{
		Name: "g6f-" + label, BaseURL: srcBase, Status: "usable", Enabled: true,
		GithubCap: 1, DockerCap: 1, Preferred: true,
	})
	if err != nil {
		log.Fatalf("add source: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := st.AddCheck(store.Check{SourceID: id, Kind: "github", Tier: 3, OK: true, LatencyMS: 1, SpeedKBps: 20000}); err != nil {
			log.Fatalf("add check: %v", err)
		}
	}
	g.SetScheduler(scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3}))

	token, _, err := st.CreateToken("g6f")
	if err != nil {
		log.Fatalf("token: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/__g6f/", handleControl)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		active.Add(1)
		t0 := time.Now()
		defer func() {
			active.Add(-1)
			d := time.Since(t0).Microseconds()
			hmu.Lock()
			hrecs = append(hrecs, hrec{Path: r.URL.Path, US: d})
			hmu.Unlock()
		}()
		g.ServeRegistry(w, r)
	})

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	rd := ready{Addr: ln.Addr().String(), PID: os.Getpid(), Token: token, Label: label, CacheRoot: rootDir, DataDir: data, Upstream: "localhost"}
	if err := json.NewEncoder(os.Stdout).Encode(rd); err != nil {
		log.Fatal(err)
	}
	os.Stdout.Sync()
	log.Printf("g6f-server label=%s addr=%s cache=%s", label, ln.Addr(), rootDir)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		_ = st.Close()
		os.Exit(0)
	}()

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 15 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
