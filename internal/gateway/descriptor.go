// Package gateway 的 D-1 描述符内存索引。
//
// 口径（G1 data.md D-1，冻结）：只接受「已校验、与 Registry Host / 仓库 /
// 层摘要逐项匹配的 image manifest 响应」里的 layers[].size，单位字节。
// 索引是受控内存 LRU：TTL 15min、上限 4096、不落盘、不改 Schema、
// 不新增配置、不新增上游请求。解析失败 / 媒体类型不符 / 摘要不匹配 /
// 同键冲突 / 超上限一律记「层长未知」。
package gateway

import (
	"container/list"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
)

const (
	descriptorTTL      = 15 * time.Minute
	descriptorMaxItems = 4096
	//  descriptorManifestMaxBytes 只限制单次解析开销；超过即视为无法校验。
	descriptorManifestMaxBytes = 8 << 20
)

// imageManifestMediaTypes 是允许递归读取 layers[].size 的媒体类型。
// manifest list / index 不在其列，不递归抓子清单。
var imageManifestMediaTypes = map[string]bool{
	"application/vnd.docker.distribution.manifest.v2+json": true,
	"application/vnd.oci.image.manifest.v1+json":           true,
}

type descriptorKey struct {
	Host   string
	Repo   string
	Digest string
}

type descriptorValue struct {
	key  descriptorKey
	size int64
	at   time.Time
}

// descriptorIndex 是带 LRU 的有界内存索引。单锁保护，绝不在锁内做 I/O。
type descriptorIndex struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[descriptorKey]*list.Element
	lru     *list.List // Front 最近使用，Back 最少使用
}

func newDescriptorIndex(now func() time.Time) *descriptorIndex {
	if now == nil {
		now = time.Now
	}
	return &descriptorIndex{
		now:     now,
		entries: make(map[descriptorKey]*list.Element, 64),
		lru:     list.New(),
	}
}

// 进程内唯一索引。由 saveBody 在 manifest 完整校验后写入；
// blob 首派前查它得到 LayerBytes。不落盘、不序列化。
var registryDescriptors = newDescriptorIndex(time.Now)

// validLayerDigest 判断是否为 sha256:64hex（小写十六进制）。
func validLayerDigest(d string) bool {
	if !strings.HasPrefix(d, "sha256:") {
		return false
	}
	h := d[len("sha256:"):]
	if len(h) != 64 {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

type manifestJSON struct {
	MediaType string `json:"mediaType"`
	Layers    []struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int64  `json:"size"`
	} `json:"layers"`
}

// observeManifest 只在调用方已确认「成功、完整、可校验的 image manifest」
// 之后调用。mediaType 来自响应头/清单自身，必须是 image manifest 类型。
// 任何异常都静默失败：层长保持未知，不影响派发。
func (d *descriptorIndex) observeManifest(host, repo, mediaType string, body []byte) {
	if d == nil || host == "" || repo == "" || len(body) == 0 || len(body) > descriptorManifestMaxBytes {
		return
	}
	if !imageManifestMediaTypes[strings.TrimSpace(strings.ToLower(mediaType))] {
		return
	}
	var m manifestJSON
	if err := json.Unmarshal(body, &m); err != nil {
		return
	}
	// 清单自身声明媒体类型时以它为准；不一致视为不可信。
	if mt := strings.TrimSpace(strings.ToLower(m.MediaType)); mt != "" && !imageManifestMediaTypes[mt] {
		return
	}
	if len(m.Layers) == 0 || len(m.Layers) > descriptorMaxItems {
		return
	}
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, l := range m.Layers {
		if !validLayerDigest(l.Digest) || l.Size <= 0 {
			continue
		}
		k := descriptorKey{Host: host, Repo: repo, Digest: l.Digest}
		if e, ok := d.entries[k]; ok {
			v := e.Value.(*descriptorValue)
			if now.Sub(v.at) > descriptorTTL || v.size != l.Size {
				// 过期或同键冲突：一律记未知，删除旧值且不写入新值。
				d.removeElement(e)
				continue
			}
			// 命中刷新 LRU 与时间戳。
			v.at = now
			d.lru.MoveToFront(e)
			continue
		}
		d.insertLocked(k, l.Size, now)
	}
}

func (d *descriptorIndex) insertLocked(k descriptorKey, size int64, now time.Time) {
	for d.lru.Len() >= descriptorMaxItems {
		old := d.lru.Back()
		if old == nil {
			break
		}
		d.removeElement(old)
	}
	e := d.lru.PushFront(&descriptorValue{key: k, size: size, at: now})
	d.entries[k] = e
}

func (d *descriptorIndex) removeElement(e *list.Element) {
	v := e.Value.(*descriptorValue)
	delete(d.entries, v.key)
	d.lru.Remove(e)
}

// layerBytes 取已校验层长。digest 必须 sha256:64hex 且与 blob 请求一致。
// 未命中 / 过期 / 格式不符返回 ok=false（层长未知）。
func (d *descriptorIndex) layerBytes(host, repo, digest string) (int64, bool) {
	if d == nil || host == "" || repo == "" || !validLayerDigest(digest) {
		return 0, false
	}
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.entries[descriptorKey{Host: host, Repo: repo, Digest: digest}]
	if !ok {
		return 0, false
	}
	v := e.Value.(*descriptorValue)
	if now.Sub(v.at) > descriptorTTL {
		d.removeElement(e)
		return 0, false
	}
	d.lru.MoveToFront(e)
	return v.size, true
}

// observeDescriptorFromTemp 由 saveBody 在 manifest 完整落盘且摘要校验通过后调用。
// 只从本地临时文件读取（不新增上游请求），解析失败一律保持层长未知。
func observeDescriptorFromTemp(plan *adapter.Plan, resp *http.Response, tmpName string) {
	if plan == nil || resp == nil || tmpName == "" {
		return
	}
	host := plan.LogicalHost
	if host == "" && plan.Upstream != nil {
		host = plan.Upstream.Hostname()
	}
	if host == "" || plan.Repo == "" {
		return
	}
	mt := resp.Header.Get("Content-Type")
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = mt[:i]
	}
	f, err := os.Open(tmpName)
	if err != nil {
		return
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, descriptorManifestMaxBytes+1))
	if err != nil || len(body) > descriptorManifestMaxBytes {
		return
	}
	registryDescriptors.observeManifest(host, plan.Repo, mt, body)
}

// resetForTest 仅供具名测试使用，避免测试间互相污染；不参与产品逻辑。
func (d *descriptorIndex) resetForTest() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entries = make(map[descriptorKey]*list.Element, 64)
	d.lru.Init()
}
