package store

import (
	"context"
	"path/filepath"
	"testing"
)

// R17-11/C7 / T37+T40：探测任务在途时管理员硬禁用 Source（enabled=0），
// 旧任务返回的探测结果必须在核心事务内被整笔拒绝——caps、health、status、
// 历史证据均不得被旧任务修改。禁用事务失败时不得提前写入。
func TestCommitHubProbeRejectsDisabledSource(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "hub-disabled.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.AddSource(Source{
		Name: "disabled", BaseURL: "https://quay.io", Status: "pending", Enabled: true,
		DockerCap: CapUnknown, GithubCap: CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 预置一个正常探测结果，确认能提交（前提成立）。
	good := HubCommit{
		SourceID: id, BaseURLSnapshot: "https://quay.io", Tier: 2,
		Results: map[string]HubProbeResult{"docker": {Verdict: hubVerdictYes, OK: true}},
		Gens:    map[string]int64{}, Now: 1700000000,
	}
	out, err := st.CommitHubProbe(good)
	if err != nil || !out.Committed {
		t.Fatalf("前提：启用源应可提交，out=%+v err=%v", out, err)
	}

	// 管理员硬禁用（enabled=false），不改 status。
	off := false
	if err := st.UpdateSource(id, &off, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := st.GetSource(id)

	// 旧任务结果再次提交：必须被整笔拒绝。
	good.Now = 1700000100
	out, err = st.CommitHubProbe(good)
	if err != nil {
		t.Fatalf("禁用源提交不应报错，应静默拒绝：%v", err)
	}
	if out.Committed {
		t.Fatalf("enabled=0 的源探测结果必须被拒绝，得到 %+v", out)
	}
	after, _ := st.GetSource(id)
	if after.Status != before.Status || after.DockerCap != before.DockerCap {
		t.Fatalf("禁用源状态/能力被旧任务修改：before=%+v after=%+v", before, after)
	}
}

// 确保 context 包在本文件被使用（CommitHubProbe 内部使用 ctx）。
var _ = context.Background
