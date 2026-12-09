package store

import "testing"

const (
	epP106OriginA = "https://a.example:443"
	epP106OriginB = "https://b.example:443"
	epP106OriginC = "https://c.example:443"
)

// epP106Source 建一个只有初始 Endpoint 的源，并确认建源后 base_url
// 已经等于该 Endpoint 的规范 origin（而不是原始输入或空值）。
func epP106Source(t *testing.T, st *Store) (nodeID, endpointID int64) {
	t.Helper()
	id, err := st.AddSource(Source{
		// 这里用规范 origin 作为输入：AddSource 的 base_url 是低层写入，
		// 本测试只验证五个 Endpoint 写入口是否重算镜像（EP-P1-06）；
		// 建源入口自身的规范化由 discover 的 canonicalSourceBaseURL 覆盖（EP-P2-01）。
		Name: "ep-p1-06", BaseURL: epP106OriginA, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatalf("AddSource: %v", err)
	}
	epP106AssertBaseURL(t, st, id, epP106OriginA)
	if err := st.db.QueryRow(`SELECT id FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0`, id).Scan(&endpointID); err != nil {
		t.Fatalf("初始 preferred Endpoint: %v", err)
	}
	return id, endpointID
}

// epP106SourceWithSecond 在初始 Endpoint 之外再加一个非 preferred Endpoint。
func epP106SourceWithSecond(t *testing.T, st *Store) (nodeID, firstID, secondID int64) {
	t.Helper()
	nodeID, firstID = epP106Source(t, st)
	secondID, err := st.AddEndpoint(nodeID, "https://b.example", "")
	if err != nil {
		t.Fatalf("AddEndpoint(second): %v", err)
	}
	epP106AssertBaseURL(t, st, nodeID, epP106OriginA)
	return nodeID, firstID, secondID
}

func epP106AssertBaseURL(t *testing.T, st *Store, nodeID int64, want string) {
	t.Helper()
	var got string
	if err := st.db.QueryRow(`SELECT base_url FROM sources WHERE id=?`, nodeID).Scan(&got); err != nil {
		t.Fatalf("读取 base_url: %v", err)
	}
	if got != want {
		t.Fatalf("base_url=%q，期望 %q", got, want)
	}
}

// EP-P1-06：五个 Endpoint 写入口都必须在同一事务内把 sources.base_url
// 重算为当前 enabled 且未退役的 preferred origin；断言具体 origin，
// 而不是仅非空，否则漏重算的缺陷会被旧值掩盖。
func TestEP_P1_06_BaseURLRecomputedOnWriteEntries(t *testing.T) {
	t.Run("AddEndpoint", func(t *testing.T) {
		st := openTest(t)
		nodeID, firstID := epP106Source(t, st)
		// 置空唯一 Endpoint（该状态可由 SetEndpointEnabled 到达），
		// 此时 base_url 按约定保留旧值；新增 Endpoint 后必须切到新 origin。
		if _, err := st.db.Exec(`UPDATE source_endpoints SET enabled=0, preferred=0 WHERE id=?`, firstID); err != nil {
			t.Fatalf("停用初始 Endpoint: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginA)
		if _, err := st.AddEndpoint(nodeID, "https://c.example", ""); err != nil {
			t.Fatalf("AddEndpoint: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginC)
	})

	t.Run("RetireEndpoint", func(t *testing.T) {
		st := openTest(t)
		nodeID, firstID, _ := epP106SourceWithSecond(t, st)
		if err := st.RetireEndpoint(firstID); err != nil {
			t.Fatalf("RetireEndpoint: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginB)
	})

	t.Run("SetEndpointPreferred", func(t *testing.T) {
		st := openTest(t)
		nodeID, _, secondID := epP106SourceWithSecond(t, st)
		if err := st.SetEndpointPreferred(secondID, true); err != nil {
			t.Fatalf("SetEndpointPreferred: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginB)
	})

	t.Run("SetEndpointEnabled", func(t *testing.T) {
		st := openTest(t)
		nodeID, firstID, _ := epP106SourceWithSecond(t, st)
		if err := st.SetEndpointEnabled(firstID, false); err != nil {
			t.Fatalf("SetEndpointEnabled: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginB)
	})

	t.Run("BatchUpdateEndpoints", func(t *testing.T) {
		st := openTest(t)
		nodeID, firstID, secondID := epP106SourceWithSecond(t, st)
		enabled, disabled := true, false
		if _, err := st.BatchUpdateEndpoints(nodeID, []EndpointUpdate{
			{ID: firstID, URL: "https://a.example", Enabled: &enabled, Preferred: &disabled},
			{ID: secondID, URL: "https://b.example", Enabled: &enabled, Preferred: &enabled},
		}, false); err != nil {
			t.Fatalf("BatchUpdateEndpoints: %v", err)
		}
		epP106AssertBaseURL(t, st, nodeID, epP106OriginB)
	})
}
