// Package api exposes the HTTP API and the embedded web panel.
package api

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/alert"
	"github.com/zggnh12345/mirror-lens/internal/auth"
	"github.com/zggnh12345/mirror-lens/internal/config"
	"github.com/zggnh12345/mirror-lens/internal/discover"
	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/gc"
	"github.com/zggnh12345/mirror-lens/internal/janitor"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/runner"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/secret"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/tuning"
	"github.com/zggnh12345/mirror-lens/internal/version"
)

// Version 供面板与出站 UA 使用，定义在 internal/version。
const Version = version.Version

//go:embed web
var webFS embed.FS

type Server struct {
	st     *store.Store
	eng    *runner.Engine
	gw     *gateway.Gateway
	gc     *gc.GC
	jan    *janitor.Janitor
	sch    *scheduler.Scheduler
	alerts *alert.Ring
	creds  *secret.Store

	metricsOn    bool
	metricsToken bool

	cfg   atomic.Pointer[config.Config] // 可编辑的配置副本（设置页用）；发布后只读
	cfgMu sync.Mutex                    // 串行化配置读取-修改-写盘-发布

	accessMu  sync.Mutex
	accessCfg *config.Config
	accessPol *accessPolicy

	root    http.Handler
	cfgPath string // 配置文件路径；空则改动只存内存

	pinDriftMu sync.Mutex
	pinDrift   map[int64]string // 只读巡检发现的 confirmed pin DNS 漂移（仅告警，不改 pin）
}

// Option 是 New 的可选开关，避免改所有调用点签名。
type Option func(*Server)

// WithMetrics 打开 /metrics；requireToken 时要求登录或 Access Token。
// WithAlerts 挂上日志告警环（面板铃铛的数据源）。
func WithAlerts(r *alert.Ring) Option {
	return func(s *Server) { s.alerts = r }
}

// WithCredentials 挂上凭据管理 API（3.5.15-A.3）。cs 为 nil 时接口返回 503，
// 不会假装成功。
func WithCredentials(cs *secret.Store) Option {
	return func(s *Server) { s.creds = cs }
}

func WithMetrics(enabled, requireToken bool) Option {
	return func(s *Server) {
		s.metricsOn = enabled
		s.metricsToken = requireToken
	}
}

func New(st *store.Store, eng *runner.Engine, gw *gateway.Gateway, j *janitor.Janitor, sch *scheduler.Scheduler, opts ...Option) *Server {
	s := &Server{st: st, eng: eng, gw: gw, jan: j, sch: sch}
	auth.EnsureCSRFSecret(st)
	for _, o := range opts {
		o(s)
	}
	if gw != nil {
		s.gc = gw.GC()
		if err := s.syncTrusted(); err != nil {
			logging.Errorf("api: 载入信任中转白名单失败: %v", err)
		}
	}
	// 已确认 pin 的 DNS 漂移只做只读巡检并告警，不自动改 pin、不切地址。
	// 固定 24h，不引入新配置项。
	if s.cfgPath != "" {
		go func() {
			// 生产配置模式：启动后先做一次只读巡检（频繁重启也能发现漂移），之后每 24h 一次。
			// 无持久化配置的嵌入/测试 Server 不启动长期 ticker。
			s.checkConfirmedPinDriftOnce()
			t := time.NewTicker(24 * time.Hour)
			defer t.Stop()
			for range t.C {
				s.checkConfirmedPinDriftOnce()
			}
		}()
	}
	sub, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()

	// 公开：登录页、登录接口、健康检查
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if auth.Authed(r, s.st) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		// 未设置账号时直接给设置页，跳过默认密码登录。
		if s.needSetup() {
			http.ServeFileFS(w, r, sub, "setup.html")
			return
		}
		http.ServeFileFS(w, r, sub, "login.html")
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "busy": s.eng.Busy(), "ts": time.Now().Unix()})
	})
	mux.HandleFunc("/readyz", s.readyz)
	mux.HandleFunc("/api/login", s.login)
	// Prometheus 抓取口。默认公开，公网部署可开 metrics.require_token。
	if s.metricsOn {
		mux.HandleFunc("/metrics", s.metrics)
	}
	// 样式表必须公开：登录页也要用
	mux.HandleFunc("/app.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeFileFS(w, r, sub, "app.css")
	})

	// 图标公开：登录页与标签页都要用
	mux.HandleFunc("/icon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFileFS(w, r, sub, "icon.svg")
	})

	// authed 只校验登录，不管是否已设置账号（设置页、登出用）。
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !auth.Authed(r, s.st) {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSON(w, 401, map[string]string{"error": "未登录"})
					return
				}
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			h(w, r)
		}
	}

	// csrf 只加在会改状态的接口上：GET 一律不加，也不允许 GET 改状态。
	csrf := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.csrfOK(r) {
				writeJSON(w, 403, map[string]any{
					"error": "请求校验失败，请刷新页面后重试",
					"code":  "csrf",
				})
				return
			}
			h(w, r)
		}
	}

	// guard 先判 needSetup 再判登录：首次设置期间匿名也能进设置页。
	// 反过来的话匿名请求会先被挡到 /login。
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.needSetup() {
				// /api/me 例外：前端靠它判断是否还在首次设置态。
				if r.URL.Path == "/api/me" {
					h(w, r)
					return
				}
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSON(w, 403, map[string]any{
						"error": "首次使用请先设置账号和密码",
						"code":  "setup_required",
					})
					return
				}
				http.Redirect(w, r, "/setup", http.StatusFound)
				return
			}
			if !auth.Authed(r, s.st) {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSON(w, 401, map[string]string{"error": "未登录"})
					return
				}
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			h(w, r)
		}
	}

	// 首次设置页：needSetup 期间对匿名开放，设完即跳回面板。
	mux.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) {
		if !s.needSetup() {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		http.ServeFileFS(w, r, sub, "setup.html")
	})
	// 首次设置账号：needSetup 期间对匿名开放，设过返回 409。
	mux.HandleFunc("/api/setup", s.setup)

	mux.HandleFunc("/", guard(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/sources", "/race", "/cross":
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFileFS(w, r, sub, "index.html")
		default:
			http.NotFound(w, r)
		}
	}))
	mux.HandleFunc("/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, sub, "settings.html")
	}))
	mux.HandleFunc("/api/logout", authed(csrf(s.logout)))
	mux.HandleFunc("/api/me", guard(s.me))
	mux.HandleFunc("/api/health", guard(s.health))
	mux.HandleFunc("/api/alerts", guard(s.alertsList))
	mux.HandleFunc("/api/alerts/seen", guard(csrf(s.alertsSeen)))
	mux.HandleFunc("/api/alerts/clear", guard(csrf(s.alertsClear)))
	mux.HandleFunc("/api/merge/plan", guard(csrf(s.mergePlan)))
	mux.HandleFunc("/api/sources", guard(csrf(s.sources)))
	mux.HandleFunc("/api/sources/", guard(csrf(s.sourceItem)))
	// 3.5.27 §7：Node 资源面别名（/api/nodes 与 /api/sources 同语义）。
	mux.HandleFunc("/api/nodes", guard(csrf(s.nodes)))
	mux.HandleFunc("/api/nodes/", guard(csrf(s.nodesItem)))
	// 3.5.16：Host 级竞速总开关与「星标/能力/开关」三态视图。
	mux.HandleFunc("/api/star-race", guard(csrf(s.starRace)))
	mux.HandleFunc("/api/star-race/", guard(csrf(s.starRace)))
	mux.HandleFunc("/api/credentials", guard(csrf(s.credentialsList)))
	mux.HandleFunc("/api/credentials/", guard(csrf(s.credentialItem)))
	mux.HandleFunc("/api/policies", guard(csrf(s.policies)))
	mux.HandleFunc("/api/policies/", guard(csrf(s.policyItem)))
	mux.HandleFunc("/api/policy-audit", guard(s.policyAudit))
	mux.HandleFunc("/api/trusted", guard(csrf(s.trusted)))
	mux.HandleFunc("/api/trusted/", guard(csrf(s.trustedItem)))
	// 3.5.17 F08：显式可信映射（runtime 表 + 追加审计 + Generation）。
	mux.HandleFunc("/api/trusted-mappings", guard(csrf(s.trustedMappings)))
	mux.HandleFunc("/api/trusted-mapping-audit", guard(s.trustedMappingAudit))
	// 3.5.17 跨 Registry 副本映射（与 Host→Source 映射分层）。
	mux.HandleFunc("/api/registry-replicas", guard(csrf(s.registryReplicas)))
	mux.HandleFunc("/api/registry-replica-audit", guard(s.registryReplicaAudit))
	// 3.5.17 B17/B20：跨站两档模式与参选勾选（settings 载体，非新 store）。
	mux.HandleFunc("/api/cross-registry", guard(csrf(s.crossRegistry)))
	// 3.5.18 18f：跨 Registry 运行时状态（只读，内存有界环形缓冲）。
	mux.HandleFunc("/api/cross-runs", guard(s.crossRuns))
	mux.HandleFunc("/api/stale-outcomes", guard(s.staleOutcomes)) // 3.5.39 F06 只读诊断
	mux.HandleFunc("/api/groups", guard(csrf(s.groups)))
	mux.HandleFunc("/api/sched-order", guard(csrf(s.schedOrder)))
	mux.HandleFunc("/api/groups/order", guard(csrf(s.reorderGroups)))
	mux.HandleFunc("/api/group-members", guard(csrf(s.groupMembers)))
	mux.HandleFunc("/api/groups/", guard(csrf(s.groupItem)))
	mux.HandleFunc("/api/series/", guard(s.series))
	mux.HandleFunc("/api/export", guard(s.export))
	mux.HandleFunc("/api/probe", guard(csrf(s.probe)))
	mux.HandleFunc("/api/discover", guard(csrf(s.discover)))
	mux.HandleFunc("/api/settings", guard(csrf(s.settings)))
	mux.HandleFunc("/api/password", guard(csrf(s.password)))
	mux.HandleFunc("/api/account", guard(csrf(s.account)))

	// 加速器路径自带 Bearer/Basic 认证（客户端不带 cookie）
	mux.HandleFunc("/raw/", s.gw.ServeRaw)
	mux.HandleFunc("/gh/", s.gw.ServeGH)
	mux.HandleFunc("/http/", s.gw.ServeHTTPProxy)
	mux.HandleFunc("/git/", s.gw.ServeGit)
	// Registry V2 客户端只拼 /v2/...，所以挂在根路径。
	if s.gw.RegistryOn() {
		mux.HandleFunc("/v2/", s.gw.ServeRegistry)
	}
	mux.HandleFunc("/api/tokens", guard(csrf(s.tokens)))
	mux.HandleFunc("/api/tokens/", guard(csrf(s.tokenItem)))
	mux.HandleFunc("/api/accel/active", guard(s.accelActive))
	mux.HandleFunc("/api/accel/stats", guard(s.accelStats))
	mux.HandleFunc("/api/accel/purge", guard(csrf(s.accelPurge)))
	mux.HandleFunc("/api/config", guard(csrf(s.configHandler)))
	mux.HandleFunc("/api/metrics", guard(s.metricsView))
	mux.HandleFunc("/api/audit", guard(s.auditList))

	s.root = logging.Middleware(logRequests(httpProxyBypass(s.gw, noStorePanel(mux))))
	return s
}

// noStorePanel 给面板和接口加 no-store：响应带会话，缓存会串号。
// 代理路径不经此处，缓存语义由 gateway.cacheHeaders 决定。
func noStorePanel(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || p == "/" || p == "/login" ||
			p == "/setup" || p == "/settings" || p == "/app.css" || p == "/icon.svg" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// httpProxyBypass 在进 ServeMux 前截住 /http/：目标地址整体编码，
// 路径含 %2F，ServeMux 会 404，只能按 EscapedPath 自己解析。
func httpProxyBypass(gw *gateway.Gateway, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tgt, ok := uniformTarget(r); ok {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/http/" + tgt
			r2.URL.RawPath = ""
			r2.RequestURI = r2.URL.RequestURI()
			gw.ServeHTTPProxy(w, r2)
			return
		}
		if wantsHTTPProxy(r) {
			gw.ServeHTTPProxy(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func wantsHTTPProxy(r *http.Request) bool {
	return strings.HasPrefix(r.URL.EscapedPath(), "/http/")
}

// uniformTarget 支持「把完整地址直接拼在域名后面」的统一写法：
//
//	/https://raw.githubusercontent.com/o/r/main/f
//	/https:/raw.githubusercontent.com/o/r/main/f   ← 反代会把 // 折叠成 /
//	/https/raw.githubusercontent.com/o/r/main/f
//
// 三种都等价于 /http/https://raw.githubusercontent.com/...。用完整 URL 是
// 最常见的前缀代理用法，不必记 /raw/、/gh/ 这些分门别类的路径。
func uniformTarget(r *http.Request) (string, bool) {
	p := r.URL.EscapedPath()
	if strings.HasPrefix(p, "/http/") {
		return "", false // 老写法，交给 wantsHTTPProxy
	}
	switch {
	case strings.HasPrefix(p, "/https://"), strings.HasPrefix(p, "/http://"),
		strings.HasPrefix(p, "/https:/"), strings.HasPrefix(p, "/http:/"),
		strings.HasPrefix(p, "/https/"):
		return p[1:], true
	}
	return "", false
}

// logRequests 只记面板接口，代理路径交给网关自己的日志。
// 不给流式响应包 ResponseWriter：得转发 Flush/Hijack，不值得。
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("面板请求",
			"request_id", logging.RequestID(r.Context()),
			"method", r.Method,
			"path", auth.CleanPath(r.URL.Path),
			"status", sw.code,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ---- 登录 ----

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	if crossSite(r) {
		writeJSON(w, 403, map[string]string{"error": "请求来源不对"})
		return
	}
	if !auth.Allowed(r) {
		s.auditAs(r, "", "login", "", "触发限流", false)
		writeJSON(w, 429, map[string]string{"error": "尝试次数过多，请 5 分钟后再试"})
		return
	}
	var in struct {
		User string `json:"user"`
		Pass string `json:"pass"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if !auth.Check(s.st, in.User, in.Pass) {
		auth.Fail(r)
		s.auditAs(r, maskUser(in.User), "login", "", "用户名或密码不对", false)
		log.Printf("登录失败: %s user=%s", r.RemoteAddr, maskUser(in.User))
		writeJSON(w, 401, map[string]string{"error": "用户名或密码不对"})
		return
	}
	auth.Reset(r)
	if err := auth.Login(w, r, s.st); err != nil {
		writeJSON(w, 500, map[string]string{"error": "无法创建会话"})
		return
	}
	s.auditAs(r, maskUser(in.User), "login", "", "", true)
	writeJSON(w, 200, map[string]any{"ok": true, "must_change": s.st.GetSetting(auth.KeyMustChg, "0") == "1"})
}

// maskUser 只留首字符和长度：日志不该出现完整用户名。
func maskUser(u string) string {
	if u == "" {
		return "(空)"
	}
	r := []rune(u)
	return fmt.Sprintf("%c***(%d)", r[0], len(r))
}

// needSetup 表示还停在「默认密码」状态。
func (s *Server) needSetup() bool {
	return s.st.GetSetting(auth.KeyMustChg, "0") == "1"
}

// setup 首次设置账号：不校验旧密码，用户名和密码一次定下。
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	if crossSite(r) {
		writeJSON(w, 403, map[string]string{"error": "请求来源不对"})
		return
	}
	if !s.needSetup() {
		writeJSON(w, 409, map[string]string{"error": "账号已经设置过了"})
		return
	}
	var in struct {
		User string `json:"user"`
		Pass string `json:"pass"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	in.User = strings.TrimSpace(in.User)
	if !auth.ValidUser(in.User) {
		writeJSON(w, 400, map[string]string{"error": "用户名 3-32 位，只能用字母、数字、_ - ."})
		return
	}
	if len(in.Pass) < 8 {
		writeJSON(w, 400, map[string]string{"error": "密码至少 8 位"})
		return
	}
	if in.Pass == auth.DefaultPass {
		writeJSON(w, 400, map[string]string{"error": "别再用默认密码 admin"})
		return
	}
	// 认领 + 写账号 + 写密码同事务，并发设置只有一个成功。
	if err := auth.Setup(s.st, in.User, in.Pass); err != nil {
		if errors.Is(err, auth.ErrSetupDone) {
			writeJSON(w, 409, map[string]string{"error": "账号已经设置过了"})
			return
		}
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// Setup 已作废所有会话（含当前），给当前浏览器重发一个。
	if err := auth.Login(w, r, s.st); err != nil {
		writeJSON(w, 500, map[string]string{"error": "已保存，但会话创建失败，请重新登录"})
		return
	}
	s.auditAs(r, maskUser(in.User), "setup", "", "初始账号", true)
	log.Printf("初始账号已设置: user=%s", maskUser(in.User))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.audit(r, "logout", "", "", true)
	auth.Logout(w, r, s.st)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"user":        s.st.GetSetting(auth.KeyUser, auth.DefaultUser),
		"must_change": s.st.GetSetting(auth.KeyMustChg, "0") == "1",
		"version":     Version,
		"csrf":        auth.CSRF(s.st, sessionToken(r)),
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	n, _ := s.st.Count()
	writeJSON(w, 200, map[string]any{"ok": true, "busy": s.eng.Busy(), "ts": time.Now().Unix(), "sources": n})
}

// ---- 源 ----

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.st.ListSources()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if list == nil {
			list = []store.Source{}
		}
		// 最近 N 次探测一次批量查完，别让前端为每行再发一次 /api/series。
		// 查询失败不拖垮整个列表：状态条空着，其余照常显示。
		recentN := store.RecentN
		recent, rerr := s.st.RecentSummaries(recentN)
		if rerr != nil {
			logging.Errorf("api/sources: 读最近探测失败: %v", rerr)
			recent = nil
		}
		for i := range list {
			list[i].Recent = recent[list[i].ID]
		}
		// 评分与调度同源：直接复用 SourceCandidates 的样本和 scheduler 的公式，
		// 避免前端自己算一套、和实际排序对不上。
		scores := map[int64]float64{}
		kindScores := map[int64]map[string]float64{}
		if s.sch != nil {
			cap := s.sch.SpeedCapKBps()
			for _, kind := range []string{"docker", "ghcr", "github"} {
				sts, err := s.st.SourceCandidates(kind)
				if err != nil {
					continue
				}
				for _, st := range sts {
					if kindScores[st.ID] == nil {
						kindScores[st.ID] = map[string]float64{}
					}
					kindScores[st.ID][kind] = scheduler.ScoreOf(st, cap)
				}
			}
			// 面板分是「综合分」：按该源支持的协议取平均，不是取最高。
			// 取最高会让一台只在 Docker 上快的源顶着 90 分，却在 GitHub 排序里
			// 排在 70 分的源后面，看起来像两套数对不上。
			for id, m := range kindScores {
				if len(m) == 0 {
					continue
				}
				var sum float64
				for _, v := range m {
					sum += v
				}
				scores[id] = sum / float64(len(m))
			}
		}
		sortByScore(list, scores)
		writeJSON(w, 200, map[string]any{
			"sources": list, "busy": s.eng.Busy(),
			"recent_n": recentN, "scores": scores, "scores_kind": kindScores,
		})
	case http.MethodPost:
		s.addSource(w, r)
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

// sortByScore 定面板列表顺序：★源最前，★源之间按综合分降序，其余也按
// 综合分降序，同分按名字。死源/停用源没有分，自然沉底。
func sortByScore(list []store.Source, scores map[int64]float64) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Preferred != b.Preferred {
			return a.Preferred
		}
		sa, sb := scores[a.ID], scores[b.ID]
		if sa != sb {
			return sa > sb
		}
		return a.Name < b.Name
	})
}

func (s *Server) addSource(w http.ResponseWriter, r *http.Request) {
	type endpointIn struct {
		Scheme  string `json:"scheme"`
		Address string `json:"address"`
	}
	var in struct {
		Name      string       `json:"name"`
		Endpoint  *endpointIn  `json:"endpoint"`
		Endpoints []endpointIn `json:"endpoints"`
	}
	body := http.MaxBytesReader(w, r.Body, 8192)
	raw, err := io.ReadAll(body)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if legacy := firstLegacyField(raw, "url", "host", "scheme", "port", "repo_host", "connect_host"); legacy != "" {
		writeJSON(w, 400, map[string]string{"error": "legacy_field_not_supported", "field": legacy})
		return
	}
	if unknown := firstUnknownField(raw, []string{"name", "endpoint", "endpoints"}, nil); unknown != "" {
		writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": unknown})
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if in.Endpoint == nil && in.Endpoints == nil {
		writeJSON(w, 400, map[string]string{"error": "endpoint 或 endpoints 必填", "field": "endpoint"})
		return
	}
	if in.Endpoint != nil && in.Endpoints != nil {
		writeJSON(w, 400, map[string]string{"error": "endpoint 与 endpoints 只能二选一"})
		return
	}

	input := make([]endpointIn, 0, 2)
	if in.Endpoint != nil {
		if unknown := firstUnknownField(raw, []string{"scheme", "address"}, []string{"endpoint"}); unknown != "" {
			writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": "endpoint." + unknown})
			return
		}
		input = append(input, *in.Endpoint)
	} else {
		if len(in.Endpoints) == 0 {
			writeJSON(w, 400, map[string]string{"error": "endpoints 至少 1 个", "field": "endpoints"})
			return
		}
		if len(in.Endpoints) > 2 {
			writeJSON(w, 400, map[string]string{"error": "endpoints 最多 2 个", "field": "endpoints"})
			return
		}
		if unknown, idx := firstUnknownArrayField(raw, "endpoints", []string{"scheme", "address"}); unknown != "" {
			writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": fmt.Sprintf("endpoints[%d].%s", idx, unknown)})
			return
		}
		input = append(input, in.Endpoints...)
	}

	eps := make([]endpoint.Endpoint, 0, len(input))
	seenOrigins := make(map[string]bool, len(input))
	for i, e := range input {
		field := "endpoint"
		if in.Endpoints != nil {
			field = fmt.Sprintf("endpoints[%d]", i)
		}
		scheme := strings.ToLower(strings.TrimSpace(e.Scheme))
		if scheme != "http" && scheme != "https" {
			writeJSON(w, 400, map[string]string{"error": "scheme 只能是 http 或 https", "field": field + ".scheme"})
			return
		}
		ep, err := parseEndpointAddress(scheme, e.Address)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "地址无效：" + err.Error(), "field": field + ".address"})
			return
		}
		if seenOrigins[ep.Origin()] {
			writeJSON(w, 400, map[string]string{"error": "两个地址重复"})
			return
		}
		seenOrigins[ep.Origin()] = true
		if u, perr := url.Parse(ep.Origin()); perr == nil {
			if err := probe.CheckURL(u); err != nil {
				writeJSON(w, 400, map[string]string{"error": "这个地址探测不了：" + err.Error()})
				return
			}
		}
		eps = append(eps, ep)
	}
	base := eps[0].Origin()
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeJSON(w, 400, map[string]string{"error": "name 必填且非空", "field": "name"})
		return
	}
	// F1: 归属不再必选、不再强制推断能力；未知地址由独立 Hosts API 登记。
	dockerCap, githubCap := store.CapUnknown, store.CapUnknown
	host := ""
	src := store.Source{
		BaseURL: base, Name: name,
		SiteName: discover.ResolveSiteName("", base),
		Origin:   "manual", Enabled: true, Status: "pending",
		DockerCap: dockerCap, GithubCap: githubCap,
		RepoHost: host,
		// T77：面板建 Node 时同事务创建初始 Endpoint（origin=base 原字节）。
		CreateInitialEndpoint: true,
	}
	if len(eps) > 1 {
		src.AdditionalEndpoints = []string{eps[1].Origin()}
	}
	id, err := s.st.AddSource(src)
	if errors.Is(err, store.ErrExists) {
		writeJSON(w, 409, map[string]string{"error": "这个地址已经在列表里了"})
		return
	}
	if errors.Is(err, store.ErrEndpointDuplicate) {
		writeJSON(w, 409, map[string]string{"error": "两个地址重复"})
		return
	}
	if errors.Is(err, store.ErrEndpointQuota) {
		writeJSON(w, 400, map[string]string{"error": "单个节点最多 16 个 Endpoint"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// 撤销墓碑：id 一旦被复用而墓碑还在，新源的报告会被当成已删除丢弃。
	if s.sch != nil {
		s.sch.Revive(id)
	}
	// 立刻登记一次待重跑（两种类型都试），由统一调度器派发；前端轮询状态。
	s.eng.Wake(id, 2)
	s.audit(r, "source_add", strconv.FormatInt(id, 10), "", true)
	writeJSON(w, 200, map[string]any{"ok": true, "id": id})
}

func normalizeURL(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("地址不能为空")
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	v = strings.TrimRight(v, "/")
	if strings.ContainsAny(v, " ?#") {
		return "", fmt.Errorf("地址不能包含空格、问号或井号")
	}
	low := strings.ToLower(v)
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") {
		return "", fmt.Errorf("只支持 http/https 地址")
	}
	if len(v) > 300 {
		return "", fmt.Errorf("地址太长")
	}
	// 3.5.24：用统一地址模型解析，支持 IPv6 方括号、非默认端口；
	// 这里不套用 registry 的纯域名 Normalize 规则，保留 sources.base_url 既有能力。
	ep, err := endpoint.Parse(v)
	if err != nil {
		return "", fmt.Errorf("地址无效：%w", err)
	}
	// 既有产品约束：域名至少包含一个点；IPv4/IPv6 字面量放行。
	if _, ierr := netip.ParseAddr(ep.Host()); ierr != nil && !strings.Contains(ep.Host(), ".") {
		return "", fmt.Errorf("看起来不是一个域名：%s", raw)
	}
	return v, nil
}

// groups 是分组列表与新建。分组只影响调度顺序，不参与探测。
func (s *Server) groups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		gs, err := s.st.ListGroups()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"groups": gs})
	case http.MethodPost:
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		name := strings.TrimSpace(in.Name)
		if name == "" || len([]rune(name)) > 24 {
			writeJSON(w, 400, map[string]string{"error": "分组名 1-24 个字"})
			return
		}
		id, err := s.st.CreateGroup(name)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		s.eng.ConfigChanged()
		s.audit(r, "group_create", strconv.FormatInt(id, 10), name, true)
		writeJSON(w, 200, map[string]any{"ok": true, "id": id})
	default:
		writeJSON(w, 405, map[string]string{"error": "只支持 GET/POST"})
	}
}

// groupItem 改名、调优先级、删组。
// reorderGroups 一次提交完整顺序：面板上下移/拖拽都只发这一条，
// 不用两两交换 rank，连点也不会撞出重复档位。
// groupMembers 整组覆盖成员：面板里勾选/全选后一次提交，
// 没勾的（原本在本组的）退回未分组。
func (s *Server) groupMembers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		GroupID int64   `json:"group_id"`
		IDs     []int64 `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || in.GroupID <= 0 {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	moved, err := s.st.SetGroupMembers(in.GroupID, in.IDs)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	s.eng.ConfigChanged()
	s.audit(r, "group_members", strconv.FormatInt(in.GroupID, 10), "", true)
	writeJSON(w, 200, map[string]any{"ok": true, "n": moved, "skipped": len(in.IDs) - moved})
}

func (s *Server) reorderGroups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil || len(in.IDs) == 0 {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if err := s.st.ReorderGroups(in.IDs); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	s.eng.ConfigChanged()
	s.audit(r, "group_reorder", "", "", true)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) groupItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/groups/"), 10, 64)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "id 不对"})
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var in struct {
			Name *string `json:"name"`
			Rank *int    `json:"rank"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		if in.Name != nil {
			v := strings.TrimSpace(*in.Name)
			if v == "" || len([]rune(v)) > 24 {
				writeJSON(w, 400, map[string]string{"error": "分组名 1-24 个字"})
				return
			}
			in.Name = &v
		}
		if err := s.st.UpdateGroup(id, in.Name, in.Rank); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		s.eng.ConfigChanged()
		s.audit(r, "group_update", strconv.FormatInt(id, 10), "", true)
		writeJSON(w, 200, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.st.DeleteGroup(id); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		s.eng.ConfigChanged()
		s.audit(r, "group_delete", strconv.FormatInt(id, 10), "", true)
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "只支持 PATCH/DELETE"})
	}
}

func (s *Server) sourceItem(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/sources/")
	if i := strings.Index(rest, "/hosts"); i >= 0 {
		tail := rest[i+len("/hosts"):]
		if tail == "" || strings.HasPrefix(tail, "/") {
			s.sourceHosts(w, r, rest)
			return
		}
	}
	if i := strings.Index(rest, "/endpoints"); i >= 0 {
		tail := rest[i+len("/endpoints"):]
		if tail == "" || strings.HasPrefix(tail, "/") {
			s.sourceEndpoints(w, r, rest)
			return
		}
	}
	// T106–T111：Node 合并入口 /api/sources/{keep_id}/merge（guard+csrf 已由路由包裹）。
	if keepID, ok := mergeSubPath(rest); ok {
		s.sourceMerge(w, r, keepID)
		return
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "id 不对"})
		return
	}
	// T111 旧 ID 兼容：退役合并方不再可改/可删，返回 410 + merged_into/Location。
	// 活跃 Node 放行；不改变后续 body/字段严格校验语义。
	if _, handled := s.sourceItemRetired(w, id); handled {
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var in struct {
			Enabled   *bool   `json:"enabled"`
			Name      *string `json:"name"`
			Note      *string `json:"note"`
			Preferred *bool   `json:"preferred"`
			GroupID   *int64  `json:"group_id"`
			Status    *string `json:"status"`
			Endpoint  *struct {
				Scheme  string `json:"scheme"`
				Address string `json:"address"`
			} `json:"endpoint"`
		}
		body := http.MaxBytesReader(w, r.Body, 8192)
		raw, err := io.ReadAll(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		if legacy := firstLegacyField(raw, "base_url", "repo_host", "scheme", "port"); legacy != "" {
			writeJSON(w, 400, map[string]string{"error": "legacy_field_not_supported", "field": legacy})
			return
		}
		if unknown := firstUnknownField(raw, []string{"enabled", "name", "note", "preferred", "group_id", "status", "endpoint"}, nil); unknown != "" {
			writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": unknown})
			return
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		endpointChanged := false
		if in.Endpoint != nil {
			if unknown := firstUnknownField(raw, []string{"scheme", "address"}, []string{"endpoint"}); unknown != "" {
				writeJSON(w, 400, map[string]string{"error": "unknown_field", "field": "endpoint." + unknown})
				return
			}
			scheme := strings.ToLower(strings.TrimSpace(in.Endpoint.Scheme))
			if scheme != "http" && scheme != "https" {
				writeJSON(w, 400, map[string]string{"error": "scheme 只能是 http 或 https", "field": "endpoint.scheme"})
				return
			}
			ep, eerr := parseEndpointAddress(scheme, in.Endpoint.Address)
			if eerr != nil {
				writeJSON(w, 400, map[string]string{"error": "地址无效：" + eerr.Error(), "field": "endpoint.address"})
				return
			}
			cur, gerr := s.st.GetSource(id)
			if gerr != nil || cur == nil {
				writeJSON(w, 404, map[string]string{"error": "源不存在"})
				return
			}
			// EP-P0-02：PATCH 只允许“同一地址”幂等提交，地址集合变更必须走
			// PUT /api/sources/{id}/endpoints（BatchUpdateEndpoints），禁止用
			// sources.base_url 单值镜像覆盖多个 Endpoint。
			origins, lerr := s.st.ActiveEndpointOrigins(id)
			if lerr != nil {
				writeJSON(w, 500, map[string]string{"error": lerr.Error()})
				return
			}
			matched := false
			for _, o := range origins {
				if o == ep.Origin() {
					matched = true
					break
				}
			}
			if !matched {
				writeJSON(w, 400, map[string]string{
					"error":                "endpoint_change_requires_endpoints_api",
					"endpoint_id_required": "true",
					"message":              "地址变更必须通过 Endpoint 批量接口提交完整集合",
				})
				return
			}
		}
		// 先落状态再落开关：恢复归档源必须同请求给 pending 走 RestoreSource。
		if in.Status != nil {
			v := *in.Status
			switch v {
			case "archived":
				if err := s.eng.ArchiveSource(id, "手动归档"); err != nil {
					writeJSON(w, 500, map[string]string{"error": err.Error()})
					return
				}
			case "pending":
				// 归档源→pending 必须走 RestoreSource（含 caps/health/recovery 重建）；
				// 其余 dead/usable/pending 且启用走受控条件 UPDATE；blocked 拒绝。
				cur, _ := s.st.GetSource(id)
				if cur != nil && cur.Status == "archived" {
					if err := s.eng.RestoreSource(id, "手动恢复，等待复检"); err != nil {
						writeJSON(w, 500, map[string]string{"error": err.Error()})
						return
					}
				} else if err := s.eng.SetSourcePending(id, "手动恢复，等待复检"); err != nil {
					writeJSON(w, 400, map[string]string{"error": err.Error()})
					return
				}
			case "blocked":
				// R17-13：管理员不得手工封禁/改 blocked，blocked 只由探测信任隔离产生。
				writeJSON(w, 400, map[string]string{"error": "blocked 只能由探测判定，不能手动设置"})
				return
			default:
				writeJSON(w, 400, map[string]string{"error": "status 只能是 archived / pending"})
				return
			}
		}
		// Enabled/Name/Note/Preferred 走 Engine 统一协调入口（C10）。
		// archived→pending 恢复：必须显式给 status=pending 才允许重新启用（RestoreSource）。
		if in.Enabled != nil || in.Name != nil || in.Note != nil || in.Preferred != nil {
			cur, _ := s.st.GetSource(id)
			if cur != nil && cur.Status == "archived" {
				if !(in.Status != nil && *in.Status == "pending") {
					writeJSON(w, 400, map[string]string{"error": "归档源须显式给 status=pending 才能恢复"})
					return
				}
				// RestoreSource 已在 status 分支执行过；这里只处理启用开关。
				if err := s.eng.UpdateSource(id, in.Enabled, in.Name, in.Note, in.Preferred); err != nil {
					writeJSON(w, 500, map[string]string{"error": err.Error()})
					return
				}
			} else {
				// 星标是人工竞速资格：变更前后各取一次值，落一条管理审计（T49）。
				starBefore := false
				if in.Preferred != nil && cur != nil {
					starBefore = cur.Preferred
				}
				if err := s.eng.UpdateSource(id, in.Enabled, in.Name, in.Note, in.Preferred); err != nil {
					writeJSON(w, 500, map[string]string{"error": err.Error()})
					return
				}
				if in.Preferred != nil {
					s.starRaceAudit(r, id, starBefore, *in.Preferred)
					s.gw.InvalidateStarRace()
				}
			}
		}
		// TP-02：源启停/归档会改变可路由集合，必须刷新网关信任快照，
		// 否则旧 confirmed pin 仍可被使用。
		if in.Enabled != nil || in.Status != nil {
			if err := s.syncTrustedOrFailClosed(); err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
		}
		if in.GroupID != nil {
			if err := s.st.SetSourceGroup(id, *in.GroupID); err != nil {
				if errors.Is(err, store.ErrGroupConflict) {
					writeJSON(w, 409, map[string]string{"error": err.Error()})
					return
				}
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
		}
		// 统一调度器在 Engine 协调入口内已登记唤醒；PATCH 不再直接起探测 goroutine。
		cur, _ := s.st.GetSource(id)
		if in.Status == nil && cur != nil && cur.Status != "archived" {
			s.eng.ConfigChanged()
		}
		s.audit(r, "source_update", strconv.FormatInt(id, 10), "", true)
		writeJSON(w, 200, map[string]any{"ok": true, "endpoint_changed": endpointChanged})
	case http.MethodDelete:
		if err := s.eng.DeleteSource(id); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		// Engine.DeleteSource 3.5.27 起为退役（非物理删），内部已 Forget + Changed。
		s.audit(r, "source_retire", strconv.FormatInt(id, 10), "", true)
		writeJSON(w, 200, map[string]any{"ok": true, "retired": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

func (s *Server) series(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/series/"), 10, 64)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "id 不对"})
		return
	}
	pts, err := s.st.Series(id, 60)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if pts == nil {
		pts = []store.Check{}
	}
	writeJSON(w, 200, map[string]any{"points": pts})
}

// ---- 导出 ----

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListSources()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	limit := 6
	if n, err := strconv.Atoi(s.st.GetSetting("export_limit", "6")); err == nil && n > 0 && n <= 20 {
		limit = n
	}

	pick := func(kind string, max int) []store.Source {
		var out []store.Source
		for _, x := range list {
			if !x.Enabled || !x.Supports(kind) {
				continue
			}
			c := x.Last[kind]
			if c == nil || !c.OK || c.DigestOK == 0 {
				continue
			}
			// 测过速但慢到没实用价值的不推荐
			if c.SpeedKBps > 0 && c.SpeedKBps < 100 {
				continue
			}
			out = append(out, x)
		}
		sort.SliceStable(out, func(i, j int) bool { return speedOf(out[i], kind) > speedOf(out[j], kind) })
		if len(out) > max {
			out = out[:max]
		}
		return out
	}

	docker := pick("docker", limit)
	github := pick("github", 3)

	var dLines []string
	for _, x := range docker {
		dLines = append(dLines, "    "+strconv.Quote(x.BaseURL))
	}
	dSnippet := "（暂无可用源）"
	if len(dLines) > 0 {
		dSnippet = "{\n  \"registry-mirrors\": [\n" + strings.Join(dLines, ",\n") + "\n  ]\n}"
	}

	var gLines []string
	for _, x := range github {
		gLines = append(gLines, "git config --global url.\""+x.BaseURL+"/https://github.com/\".insteadOf \"https://github.com/\"")
	}
	gSnippet := strings.Join(gLines, "\n")
	if gSnippet == "" {
		gSnippet = "（暂无可用源）"
	}

	// containerd hosts.toml（docker.io 加速）：certs.d/<host>
	var cLines []string
	cLines = append(cLines, "server = \"https://registry-1.docker.io\"")
	for _, x := range docker {
		cLines = append(cLines, "")
		cLines = append(cLines, "[host."+strconv.Quote(x.BaseURL)+"]")
		cLines = append(cLines, "  capabilities = [\"pull\"]")
	}
	cSnippet := strings.Join(cLines, "\n")
	if len(docker) == 0 {
		cSnippet = "（暂无可用源）"
	}

	// K3s registries.yaml（docker.io 加速）
	var kLines []string
	kLines = append(kLines, "mirrors:")
	kLines = append(kLines, "  docker.io:")
	kLines = append(kLines, "    endpoint:")
	for _, x := range docker {
		kLines = append(kLines, "      - "+strconv.Quote(x.BaseURL))
	}
	kSnippet := strings.Join(kLines, "\n")
	if len(docker) == 0 {
		kSnippet = "（暂无可用源）"
	}

	writeJSON(w, 200, map[string]any{
		"docker":     map[string]any{"count": len(docker), "snippet": dSnippet},
		"github":     map[string]any{"count": len(github), "snippet": gSnippet},
		"containerd": map[string]any{"count": len(docker), "snippet": cSnippet},
		"k3s":        map[string]any{"count": len(docker), "snippet": kSnippet},
	})
}

func speedOf(x store.Source, kind string) int64 {
	if c := x.Last[kind]; c != nil {
		return c.SpeedKBps
	}
	return 0
}

// ---- 动作 ----

func (s *Server) probe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, 405, map[string]string{"error": "方法不对"})
		return
	}
	var in struct {
		Tier int `json:"tier"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in)
	if in.Tier < 1 || in.Tier > 3 {
		in.Tier = 2
	}
	go s.eng.Run(in.Tier)
	s.audit(r, "probe", "", fmt.Sprintf("tier=%d", in.Tier), true)
	writeJSON(w, 202, map[string]any{"ok": true, "tier": in.Tier})
}

func (s *Server) discover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, 405, map[string]string{"error": "方法不对"})
		return
	}
	s.audit(r, "discover", "", "", true)
	go func() {
		// 不能用 r.Context()：handler 返回即取消，抓取会全失败。
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		n, err := discover.Scan(ctx, s.st)
		if err != nil {
			log.Printf("discover: %v", err)
			return
		}
		log.Printf("discover: %d new candidates", n)
		if n > 0 {
			s.eng.Run(2)
		}
	}()
	writeJSON(w, 202, map[string]string{"status": "started"})
}

// ---- 设置 ----

var settingKeys = map[string]struct {
	def, min, max int
}{
	"l1_minutes":        {tuning.L1Minutes, 1, 1440},
	"l2_minutes":        {tuning.L2Minutes, 2, 1440},
	"l3_minutes":        {tuning.L3Minutes, 10, 10080},
	"session_ttl_hours": {168, 1, 8760},
	"export_limit":      {6, 1, 20},
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		out := map[string]any{}
		for k, v := range settingKeys {
			n, _ := strconv.Atoi(s.st.GetSetting(k, strconv.Itoa(v.def)))
			if n < v.min || n > v.max {
				n = v.def
			}
			out[k] = n
		}
		out["user"] = s.st.GetSetting(auth.KeyUser, auth.DefaultUser)
		out["must_change"] = s.st.GetSetting(auth.KeyMustChg, "0") == "1"
		writeJSON(w, 200, out)
	case http.MethodPut:
		var in map[string]int
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
			return
		}
		for k, n := range in {
			v, ok := settingKeys[k]
			if !ok {
				continue
			}
			if n < v.min || n > v.max {
				writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("%s 需要在 %d-%d 之间", k, v.min, v.max)})
				return
			}
		}
		var parts []string
		for k, n := range in {
			if _, ok := settingKeys[k]; !ok {
				continue
			}
			if err := s.st.SetSetting(k, strconv.Itoa(n)); err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			parts = append(parts, fmt.Sprintf("%s=%d", k, n))
		}
		sort.Strings(parts)
		s.audit(r, "settings", "", strings.Join(parts, " "), true)
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

// account 同时改用户名和密码，两个都可选，但必须带当前密码。
func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		Old  string `json:"old"`
		User string `json:"user"`
		New  string `json:"new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	cur := s.st.GetSetting(auth.KeyUser, auth.DefaultUser)
	if !auth.Check(s.st, cur, in.Old) {
		writeJSON(w, 403, map[string]string{"error": "当前密码不对"})
		return
	}
	in.User = strings.TrimSpace(in.User)
	if in.User == "" {
		in.User = cur
	}
	if !auth.ValidUser(in.User) {
		writeJSON(w, 400, map[string]string{"error": "用户名 3-32 位，只能用字母、数字、_ - ."})
		return
	}
	if in.New != "" && len(in.New) < 8 {
		writeJSON(w, 400, map[string]string{"error": "新密码至少 8 位"})
		return
	}
	if in.User == cur && in.New == "" {
		writeJSON(w, 400, map[string]string{"error": "用户名和密码都没改"})
		return
	}

	passChanged := in.New != ""
	if passChanged {
		if err := auth.SetPassword(s.st, in.New); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
	}
	if in.User != cur {
		if err := auth.SetUser(s.st, in.User); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
	}

	if passChanged {
		// 密码变了就作废其他会话，当前浏览器换新令牌
		s.st.DeleteAllSessions()
		if err := auth.Login(w, r, s.st); err != nil {
			writeJSON(w, 500, map[string]string{"error": "已保存，但会话创建失败，请重新登录"})
			return
		}
	}
	s.audit(r, "account", "", fmt.Sprintf("用户名改为 %s，密码 %s", in.User, map[bool]string{true: "已改", false: "未改"}[passChanged]), true)
	writeJSON(w, 200, map[string]any{"ok": true, "user": in.User, "password_changed": passChanged})
}

func (s *Server) password(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var in struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请求格式不对"})
		return
	}
	if len(in.New) < 8 {
		writeJSON(w, 400, map[string]string{"error": "新密码至少 8 位"})
		return
	}
	if !auth.Check(s.st, s.st.GetSetting(auth.KeyUser, auth.DefaultUser), in.Old) {
		writeJSON(w, 403, map[string]string{"error": "原密码不对"})
		return
	}
	if err := auth.SetPassword(s.st, in.New); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// 作废旧会话，给当前浏览器发一个新令牌
	s.st.DeleteAllSessions()
	if err := auth.Login(w, r, s.st); err != nil {
		writeJSON(w, 500, map[string]string{"error": "密码已改，但会话创建失败，请重新登录"})
		return
	}
	s.audit(r, "password", "", "", true)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// metrics 输出 Prometheus 文本。require_token 时接受 Bearer 或登录会话。
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if s.metricsToken && !(auth.Authed(r, s.st) && !auth.MustChange(s.st)) {
		tok := scrapeToken(r)
		if tok == "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="Mirror Lens"`)
			writeJSON(w, 401, map[string]string{"error": "需要 Access Token"})
			return
		}
		if _, ok := s.st.VerifyToken(tok); !ok {
			writeJSON(w, 401, map[string]string{"error": "Token 无效"})
			return
		}
	}
	reg := metrics.Get()
	if reg == nil {
		writeJSON(w, 503, map[string]string{"error": "指标未启用"})
		return
	}
	reg.Handler().ServeHTTP(w, r)
}

// scrapeToken 取 Bearer 或 Basic 密码位上的凭据。
func scrapeToken(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
		return strings.TrimSpace(a[7:])
	}
	if _, p, ok := r.BasicAuth(); ok {
		return p
	}
	return ""
}
