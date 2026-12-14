package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// 预检（1 字节 Range 探测）的完整分母。
//
// 3.5.30 之前只有 preflight_capped_total：它只有分子没有分母，既算不出
// 「选源未预检比例」，也分不清「容量不足」「请求已取消」「已知不支持
// Range」。三个原因会得出完全不同的处置，混在一个数里无法支撑任何决策。
//
// 这里按「每个进入预检的目标恰好落进一个桶」补齐：
//
//	targets = skipped(known_off | cancelled) + capped + probe(range_ok |
//	          no_range | bad_range | http_fail | transport_fail | cancelled)
//
// 标签值是封闭集合（见下面两张表），新增取值必须同时改表，避免高基数。
var (
	pfMu      sync.Mutex
	pfTargets uint64
	pfSkipped = map[string]uint64{}
	pfProbe   = map[string]uint64{}
)

var pfSkipReasons = map[string]bool{
	"known_off": true, // 负缓存命中，不发请求
	"cancelled": true, // 请求已取消，不发请求
	"other":     true,
}

var pfProbeResults = map[string]bool{
	"range_ok":       true, // 206 + 合法 Content-Range
	"no_range":       true, // 200 且无 Content-Range：明确不认 Range
	"bad_range":      true, // 206 但 Content-Range 非法
	"http_fail":      true, // 其它非 206 状态
	"transport_fail": true, // 连不上/超时
	"cancelled":      true, // 本次任务取消导致的中止
	"other":          true,
}

// PreflightTargets 记一轮预检选中的目标数（分母）。
func PreflightTargets(n int) {
	if n <= 0 {
		return
	}
	pfMu.Lock()
	pfTargets += uint64(n)
	pfMu.Unlock()
}

// PreflightSkippedReason 记一个没有发出请求的目标及其原因。
func PreflightSkippedReason(reason string) {
	if !pfSkipReasons[reason] {
		reason = "other"
	}
	pfMu.Lock()
	pfSkipped[reason]++
	pfMu.Unlock()
}

// PreflightProbe 记一次真正发出的探测及其结果。
func PreflightProbe(result string) {
	if !pfProbeResults[result] {
		result = "other"
	}
	pfMu.Lock()
	pfProbe[result]++
	pfMu.Unlock()
}

// PreflightSnapshot 是一次读取的预检计数快照，供具名单测做增量断言。
type PreflightSnapshot struct {
	Targets uint64
	Skipped map[string]uint64
	Probe   map[string]uint64
}

// PreflightCounters 读取累计值；导出文本与快照同源。
func PreflightCounters() PreflightSnapshot {
	pfMu.Lock()
	defer pfMu.Unlock()
	s := PreflightSnapshot{
		Targets: pfTargets,
		Skipped: make(map[string]uint64, len(pfSkipped)),
		Probe:   make(map[string]uint64, len(pfProbe)),
	}
	for k, v := range pfSkipped {
		s.Skipped[k] = v
	}
	for k, v := range pfProbe {
		s.Probe[k] = v
	}
	return s
}

func (r *Registry) writePreflight(b *strings.Builder) {
	pfMu.Lock()
	targets := pfTargets
	skipped := make(map[string]uint64, len(pfSkipped))
	for k, v := range pfSkipped {
		skipped[k] = v
	}
	probe := make(map[string]uint64, len(pfProbe))
	for k, v := range pfProbe {
		probe[k] = v
	}
	pfMu.Unlock()
	if targets == 0 && len(skipped) == 0 && len(probe) == 0 {
		return
	}
	b.WriteString("# HELP " + prefix + "preflight_targets_total 进入 Range 预检的目标数（分母）\n")
	b.WriteString("# TYPE " + prefix + "preflight_targets_total counter\n")
	fmt.Fprintf(b, "%spreflight_targets_total %d\n", prefix, targets)
	if len(skipped) > 0 {
		b.WriteString("# HELP " + prefix + "preflight_skipped_total 未发出探测即跳过的目标数（按原因）\n")
		b.WriteString("# TYPE " + prefix + "preflight_skipped_total counter\n")
		for _, k := range sortedStrKeys(skipped) {
			fmt.Fprintf(b, "%spreflight_skipped_total{reason=%q} %d\n", prefix, k, skipped[k])
		}
	}
	if len(probe) > 0 {
		b.WriteString("# HELP " + prefix + "preflight_probe_total 实际发出的 Range 探测次数（按结果）\n")
		b.WriteString("# TYPE " + prefix + "preflight_probe_total counter\n")
		for _, k := range sortedStrKeys(probe) {
			fmt.Fprintf(b, "%spreflight_probe_total{result=%q} %d\n", prefix, k, probe[k])
		}
	}
}

func sortedStrKeys(m map[string]uint64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
