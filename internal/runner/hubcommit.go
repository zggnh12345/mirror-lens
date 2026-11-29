package runner

import (
	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// toHubResults 把本轮 probe.Result 转换成 Hub 核心 Store 提交入口的镜像结构。
// store 包不能反向 import probe（循环依赖），故在 Runner 层做这一转换。
// 只转换本轮实际探测到的协议；未探测的协议不进 map，computeHubStatus 会
// 用事务内的 LastCheck 历史证据判定，与基线 applyInner 一致。
func toHubResults(res map[string]probe.Result) map[string]store.HubProbeResult {
	if res == nil {
		return nil
	}
	out := make(map[string]store.HubProbeResult, len(res))
	for k, r := range res {
		out[k] = store.HubProbeResult{
			OK:         r.OK,
			Verdict:    r.Verdict,
			HTTPCode:   r.HTTPCode,
			LatencyMS:  r.LatencyMS,
			SpeedKBps:  r.SpeedKBps,
			Digest:     r.Digest,
			DigestOK:   r.DigestOK,
			Tampered:   r.Tampered,
			BlobOK:     r.BlobOK,
			TTFBMS:     r.TTFBMS,
			TLSOK:      r.TLSOK,
			CertDays:   r.CertDays,
			GhcrPrefix: r.GhcrPrefix,
			Error:      r.Error,
			Detail:     r.Detail,
		}
	}
	return out
}

// hubGensFromSource 从探测起点捕获的 Source.Hosts 生成各 Host 的 policy_gen
// 快照（C1）。返回 nil 表示没有 Host 快照——生产路径应始终传 GetSource 得到的 Hosts。
func hubGensFromSource(s store.Source) map[string]int64 {
	if len(s.Hosts) == 0 {
		return nil
	}
	gens := make(map[string]int64, len(s.Hosts))
	for _, h := range s.Hosts {
		gens[h.Host] = h.PolicyGen
	}
	return gens
}
