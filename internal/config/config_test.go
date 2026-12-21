package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, body string) string {
	t.Helper()
	if !strings.Contains(body, "probe:") {
		body += "\nprobe:\n  host_probe_repos: {}\n  host_probe_interval_sec: 21600\n  host_probe_scan_sec: 30\n"
	}
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaults(t *testing.T) {
	c, err := Load("", false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.Data != "/data" {
		t.Fatalf("默认地址不对: %s %s", c.Addr, c.Data)
	}
	if c.Cache.MaxFileMB != 256 || c.Cache.MaxGB != 100 {
		t.Fatalf("默认容量不对: %+v", c.Cache)
	}
	if !c.Registry.Enabled || c.Registry.Upstream != "registry-1.docker.io" {
		t.Fatalf("默认上游不对: %+v", c.Registry)
	}
	if c.Git.TTL.Duration != 30*time.Second || c.Raw.TTL.Duration != 5*time.Minute {
		t.Fatalf("默认 TTL 不对: %v %v", c.Git.TTL, c.Raw.TTL)
	}
	if got := c.CacheDir(); got != "/data/cache" {
		t.Fatalf("缓存目录: %s", got)
	}
	// 限流默认开着；默认只信任 Docker 网桥和回环，容器里的反代才能还原来源。
	if !c.Limits.Enabled || c.Limits.IPPerMinute != 300 || c.Limits.IPConcurrency != 8 {
		t.Fatalf("限流默认值不对: %+v", c.Limits)
	}
	wantTrusted := []string{"172.16.0.0/12", "fd00::/8", "127.0.0.1/32", "::1/128"}
	if len(c.Limits.TrustedProxies) != len(wantTrusted) {
		t.Fatalf("默认信任网段不对: %v", c.Limits.TrustedProxies)
	}
	for i, w := range wantTrusted {
		if c.Limits.TrustedProxies[i] != w {
			t.Fatalf("默认信任网段[%d] 应为 %s，实际 %v", i, w, c.Limits.TrustedProxies)
		}
	}
}

// 无感换源开关：默认 false；YAML 显式 true 时必须读入 Parallel.SeamlessSwitch。
func TestSeamlessSwitchConfigLoad(t *testing.T) {
	c, err := Load("", false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Parallel.SeamlessSwitch {
		t.Fatal("parallel.seamless_switch 默认必须为 false")
	}
	p := write(t, "parallel:\n  seamless_switch: true\n")
	c, err = Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Parallel.SeamlessSwitch {
		t.Fatal("parallel.seamless_switch: true 未生效")
	}
}

// 只写 limits.enabled: false 就关掉，其余字段仍可留空。
func TestLimitsPartialConfig(t *testing.T) {
	p := write(t, `
limits:
  enabled: false
  ip_per_minute: 60
  trusted_proxies: ["127.0.0.1/32"]
`)
	c, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Limits.Enabled {
		t.Fatal("enabled: false 应关掉")
	}
	if c.Limits.IPPerMinute != 60 {
		t.Fatalf("ip_per_minute: %d", c.Limits.IPPerMinute)
	}
	if c.Limits.GlobalRPS != 20 {
		t.Fatalf("没写的字段应保持默认，实际 %v", c.Limits.GlobalRPS)
	}
	if len(c.Limits.TrustedProxies) != 1 || c.Limits.TrustedProxies[0] != "127.0.0.1/32" {
		t.Fatalf("trusted_proxies: %v", c.Limits.TrustedProxies)
	}
}

// 只写几个字段，其余保持默认。
func TestPartialFileKeepsDefaults(t *testing.T) {
	p := write(t, `
addr: ":9000"
cache:
  max_gb: 20
registry:
  upstream: "ghcr.io"
`)
	c, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":9000" {
		t.Fatalf("addr: %s", c.Addr)
	}
	if c.Cache.MaxGB != 20 {
		t.Fatalf("max_gb: %d", c.Cache.MaxGB)
	}
	if c.Cache.MaxFileMB != 256 {
		t.Fatalf("没写的字段应保持默认，实际 %d", c.Cache.MaxFileMB)
	}
	if c.Registry.Upstream != "ghcr.io" {
		t.Fatalf("upstream: %s", c.Registry.Upstream)
	}
	if c.Registry.MaxFileMB != 4096 {
		t.Fatalf("registry 默认值被吃了: %d", c.Registry.MaxFileMB)
	}
}

func TestRegistryHostPolicyDefaults(t *testing.T) {
	c, err := Load("", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"gcr.io",
		"registry.k8s.io",
		"*.pkg.dev",
		"quay.io",
		"mcr.microsoft.com",
		"registry.gitlab.com",
		"public.ecr.aws",
		"cgr.dev",
		"lscr.io",
	}
	if len(c.Registry.MultiOriginHosts) != len(want) {
		t.Fatalf("默认多源范围: %v", c.Registry.MultiOriginHosts)
	}
	for i := range want {
		if c.Registry.MultiOriginHosts[i] != want[i] {
			t.Fatalf("默认多源范围[%d]=%q，期望 %q", i, c.Registry.MultiOriginHosts[i], want[i])
		}
	}
	if len(c.Registry.DisabledHosts) != 0 {
		t.Fatalf("默认禁用列表应为空: %v", c.Registry.DisabledHosts)
	}
}

func TestRegistryHostPolicyValidation(t *testing.T) {
	p := write(t, `
registry:
  disabled_hosts: ["QUAY.IO", "us-docker.pkg.dev", "QUAY.IO"]
  multi_origin_hosts: ["gcr.io", "europe-west1-docker.pkg.dev", "gcr.io"]
`)
	c, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Registry.DisabledHosts) != 2 || c.Registry.DisabledHosts[0] != "quay.io" || c.Registry.DisabledHosts[1] != "us-docker.pkg.dev" {
		t.Fatalf("disabled_hosts 未规范化/去重: %v", c.Registry.DisabledHosts)
	}
	if len(c.Registry.MultiOriginHosts) != 2 || c.Registry.MultiOriginHosts[0] != "gcr.io" || c.Registry.MultiOriginHosts[1] != "europe-west1-docker.pkg.dev" {
		t.Fatalf("multi_origin_hosts 未规范化/去重: %v", c.Registry.MultiOriginHosts)
	}

	for _, body := range []string{
		"registry:\n  disabled_hosts: [\"ghcr.io\"]\n",
		"registry:\n  disabled_hosts: [\"ghcr.io:443\"]\n",
		"registry:\n  disabled_hosts: [\"nvcr.io\"]\n",
		"registry:\n  multi_origin_hosts: [\"foo.pkg.dev\"]\n",
		"registry:\n  multi_origin_hosts: [\"nvcr.io\"]\n",
	} {
		if _, err := Load(write(t, body), true); err == nil {
			t.Fatalf("非法 Registry Host 应被拒绝: %s", body)
		}
	}
}

func TestDurationForms(t *testing.T) {
	p := write(t, `
raw:
  ttl: 300
git:
  ttl: 1m30s
`)
	c, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Raw.TTL.Duration != 300*time.Second {
		t.Fatalf("纯数字应按秒: %v", c.Raw.TTL)
	}
	if c.Git.TTL.Duration != 90*time.Second {
		t.Fatalf("1m30s: %v", c.Git.TTL)
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]string{
		"带协议的上游": "registry:\n  upstream: \"https://registry-1.docker.io\"\n",
		"带路径的上游": "registry:\n  upstream: \"registry-1.docker.io/v2\"\n",
		"负数容量":   "cache:\n  max_gb: -1\n",
		"负数 TTL": "git:\n  ttl: -5s\n",
		"空上游":    "registry:\n  enabled: true\n  upstream: \"\"\n",
		"日志级别":   "logging:\n  level: verbose\n",
		"日志格式":   "logging:\n  format: xml\n",
	}
	for name, body := range cases {
		if _, err := Load(write(t, body), true); err == nil {
			t.Fatalf("%s 应该报错", name)
		}
	}
}

// 显式路径读不到必须报错，否则打错文件名会静默用默认值。
func TestMissingExplicitFileFails(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml"), true); err == nil {
		t.Fatal("显式路径不存在应报错")
	}
}

func TestRegistryDisabledSkipsUpstreamCheck(t *testing.T) {
	p := write(t, "registry:\n  enabled: false\n  upstream: \"\"\n")
	if _, err := Load(p, true); err != nil {
		t.Fatalf("关掉 Docker 加速时不该要求上游: %v", err)
	}
}

// 磁盘底线：不配 = 0（不启用），配了要能读出来，负数直接拒。
func TestCacheMinFree(t *testing.T) {
	c, err := Load(write(t, "cache:\n  min_free_gb: 10\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Cache.MinFreeGB != 10 {
		t.Fatalf("min_free_gb 没读进来: %+v", c.Cache)
	}
	if _, err := Load(write(t, "cache:\n  min_free_gb: -1\n"), false); err == nil {
		t.Fatal("负数应报错")
	}
}
