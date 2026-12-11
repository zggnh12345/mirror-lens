package discover

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// feedGuard 抓发现清单也走同一层防护：清单来自第三方仓库，重定向到内网
// 或者域名解析成内网地址时必须在拨号层被拦下，不能因为「只是抓个文本」就放行。
// Configure snapshots a Guard so concurrent readers never observe a partially
// constructed default and configured FakeIP policy is not lost.
var feedGuardMu sync.RWMutex
var feedGuard = safehttp.Default()

// Configure 原子替换抓取出口 Guard。allowFakeIP 只允许本次系统 DNS 查询得到的
// 精确候选；ipFamily 必须与回源一致，零值默认 auto。
func Configure(allowFakeIP bool, ipFamily string) {
	if ipFamily == "" {
		ipFamily = "auto"
	}
	g := safehttp.New(safehttp.Options{AllowFakeIP: allowFakeIP, IPFamily: ipFamily, MaxRedirects: 8})
	feedGuardMu.Lock()
	feedGuard = g
	feedGuardMu.Unlock()
}

func currentFeedGuard() *safehttp.Guard {
	feedGuardMu.RLock()
	defer feedGuardMu.RUnlock()
	return feedGuard
}

// canonicalSourceBaseURL 让自动发现/种子建源与初始 Endpoint 使用同一规范化身份，
// 避免 sources.base_url 与 endpoint origin 在生命周期起点分叉（EP-P2-01）。
func canonicalSourceBaseURL(host string) string {
	raw := "https://" + host
	if _, _, _, _, origin, err := store.NormalizeEndpoint(raw); err == nil {
		return origin
	}
	return raw
}

// Scan 抓取全部发现源，把库里没有的主机写进 pending 池，返回新增数量。
// 发现的只是候选：能力留空，由探测决定去留。
func Scan(ctx context.Context, st *store.Store) (int, error) {
	srcs, err := st.ListSources()
	if err != nil {
		return 0, err
	}
	known := make(map[string]bool, len(srcs))
	for _, s := range srcs {
		if h := hostOf(s.BaseURL); h != "" {
			known[h] = true
		}
	}

	// 同一域名可能同时出现在列表仓库和状态页：状态页在前，优先保留在线标记。
	var order []string
	best := map[string]candidate{}
	names := map[string]string{} // 状态页给的名字，用于给库里已有的源补名
	for _, c := range fetchAll(ctx) {
		if c.site != "" && names[c.host] == "" {
			names[c.host] = c.site
		}
		if known[c.host] {
			continue
		}
		old, ok := best[c.host]
		if !ok {
			order = append(order, c.host)
			best[c.host] = c
			continue
		}
		if !old.online && c.online {
			best[c.host] = c
		}
	}
	sort.Strings(order)

	added := 0
	for _, h := range order {
		c := best[h]
		if !publicHost(c.host) {
			log.Printf("discover: 丢弃不可信候选 %s（内网/保留地址或非法主机名）", c.host)
			continue
		}
		note := "自动发现 · " + c.origin
		if c.online {
			note += "（在线）"
		}
		_, err := st.AddSource(store.Source{
			BaseURL:   canonicalSourceBaseURL(h),
			Name:      h,
			SiteName:  ResolveSiteName(c.site, "https://"+h),
			Origin:    "discovered",
			Enabled:   true,
			Status:    "pending",
			Note:      note,
			DockerCap: store.CapUnknown,
			GithubCap: store.CapUnknown,
		})
		if err == nil {
			added++
		}
	}
	// 库里已有的源：这轮状态页给了名字就补上（「未知」也允许被顶掉，真名不许覆盖）。
	for _, s := range srcs {
		if n := names[hostOf(s.BaseURL)]; n != "" {
			if err := st.SetSiteNameIfEmpty(s.ID, n); err != nil {
				log.Printf("discover: 补站点名失败 id=%d: %v", s.ID, err)
			}
		}
	}
	if added > 0 {
		log.Printf("discover: 新增 %d 个候选源", added)
	}
	return added, nil
}

// fetchAll 并发抓取，单个源失败只影响自己。
func fetchAll(ctx context.Context) []candidate {
	client := currentFeedGuard().Client()
	perFeed := make([][]candidate, len(feeds))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, f := range feeds {
		wg.Add(1)
		go func(i int, f feed) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			body, err := fetch(ctx, client, f)
			if err != nil {
				log.Printf("discover: %s 抓取失败: %v", f.name, err)
				return
			}
			perFeed[i] = parse(f, body)
			log.Printf("discover: %s %d 条候选", f.name, len(perFeed[i]))
		}(i, f)
	}
	wg.Wait()

	var all []candidate
	for _, c := range perFeed {
		all = append(all, c...)
	}
	return all
}

func fetch(ctx context.Context, client *http.Client, f feed) ([]byte, error) {
	// Guard.Client 的整体 Timeout 是 0（大文件不能整体超时），单条清单自己兜 25s。
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mirror-lens/1.0 (+https://github.com/zggnh12345/mirror-lens)")
	for k, v := range f.header {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}
