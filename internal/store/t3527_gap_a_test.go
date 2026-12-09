package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// ---- shared helpers (package store tests only; no production code touched) ----

var (
	t3527MigOnce sync.Once
	t3527MigBin  string
	t3527MigErr  error
)

// t3527RepoRoot returns the module root from the internal/store package dir.
func t3527RepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}
	return root
}

// t3527MigrationBinary builds cmd/db-migrate once per test process. The store
// package cannot import package main, so migration behavior is exercised
// through the real offline CLI, exactly as an operator would run it.
func t3527MigrationBinary(t *testing.T) string {
	t.Helper()
	t3527MigOnce.Do(func() {
		root := t3527RepoRoot(t)
		dir, err := os.MkdirTemp("", "ml-t3527-mig-")
		if err != nil {
			t3527MigErr = err
			return
		}
		bin := filepath.Join(dir, "db-migrate")
		cmd := exec.Command("go", "build", "-o", bin, "./cmd/db-migrate")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t3527MigErr = fmt.Errorf("build db-migrate: %v\n%s", err, out)
			return
		}
		t3527MigBin = bin
	})
	if t3527MigErr != nil {
		t.Fatalf("t3527MigrationBinary: %v", t3527MigErr)
	}
	return t3527MigBin
}

// t3527LegacyDB creates a frozen 3.5.26 input database from the same canonical
// 3.5.17 DDL the db-migrate test suite uses. The schema hash is checked by the
// CLI against the frozen baseline fingerprint before any write happens.
func t3527LegacyDB(t *testing.T, path string, seed func(*sql.DB)) {
	t.Helper()
	ddl, err := os.ReadFile(filepath.Join(t3527RepoRoot(t), "cmd", "db-migrate", "canonical_3.5.17.sql"))
	if err != nil {
		t.Fatalf("read legacy DDL: %v", err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		db.Close()
		t.Fatalf("legacy DDL: %v", err)
	}
	if _, err := db.Exec(`INSERT OR REPLACE INTO schema_meta
		(id,schema_version,schema_hash,baseline_version,applied_at)
		VALUES(1,'3.5.26','frozen-test-input','test-3.5.26',1700000000)`); err != nil {
		db.Close()
		t.Fatalf("legacy schema_meta: %v", err)
	}
	if seed != nil {
		seed(db)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func t3527OpenDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func t3527RunMigrate(t *testing.T, path string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(t3527MigrationBinary(t), "migrate", "--db", path, "--baseline", "3.5.26")
	stdoutBytes, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = string(ee.Stderr)
		} else {
			t.Fatalf("run db-migrate: %v", err)
		}
	}
	return string(stdoutBytes), stderr, err
}

type t3527Report struct {
	OK         bool             `json:"ok"`
	Already    bool             `json:"already"`
	From       string           `json:"from"`
	To         string           `json:"to"`
	Counts     map[string]int64 `json:"counts"`
	PolicyRows int              `json:"policy_rows"`
}

func t3527ParseReport(t *testing.T, stdout string) t3527Report {
	t.Helper()
	var rep t3527Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("parse migration report: %v; stdout=%q", err, stdout)
	}
	return rep
}

func t3527Scalar(t *testing.T, db *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return n
}

func t3527EndpointIDForNode(t *testing.T, db *sql.DB, nodeID int64) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM source_endpoints WHERE node_id=?`, nodeID).Scan(&id); err != nil {
		t.Fatalf("endpoint for node %d: %v", nodeID, err)
	}
	return id
}

// ---- store-level gap items ----

// T05: uniqueness is (node_id, origin), so two different Nodes may expose the
// same normalized Origin; only a duplicate inside one Node is rejected.
func TestT3527_T05_DifferentNodesSameOriginAllowed(t *testing.T) {
	s := openEndpointStore(t)
	a := seedNode(t, s, "https://node-a.example/")
	b := seedNode(t, s, "https://node-b.example/")

	idA, err := s.AddEndpoint(a, "http://shared.example.org", "")
	if err != nil {
		t.Fatalf("node A add shared origin: %v", err)
	}
	idB, err := s.AddEndpoint(b, "http://shared.example.org/", "")
	if err != nil {
		t.Fatalf("different Node with same Origin must be allowed: %v", err)
	}
	if idA == idB {
		t.Fatalf("Endpoint IDs must be independent: both %d", idA)
	}
	ea, err := s.GetEndpoint(idA)
	if err != nil {
		t.Fatal(err)
	}
	eb, err := s.GetEndpoint(idB)
	if err != nil {
		t.Fatal(err)
	}
	if ea.NodeID != a || eb.NodeID != b {
		t.Fatalf("Endpoint ownership wrong: A=%d/B=%d nodes=%d/%d", ea.NodeID, eb.NodeID, a, b)
	}
	if ea.Origin != "http://shared.example.org:80" || eb.Origin != ea.Origin {
		t.Fatalf("normalized Origin mismatch: %q / %q", ea.Origin, eb.Origin)
	}
	// A second endpoint with the same normalized Origin on ONE node is rejected.
	if _, err := s.AddEndpoint(a, "HTTP://SHARED.EXAMPLE.ORG.", ""); !errors.Is(err, ErrEndpointDuplicate) {
		t.Fatalf("same-Node duplicate must be rejected, got %v", err)
	}
}

// T09: an omitted port normalizes to 80 for http (443 for https), and an
// explicit default port collapses to the same Origin.
func TestT3527_T09_HTTPDefaultPort80Normalized(t *testing.T) {
	scheme, kind, host, port, origin, err := NormalizeEndpoint("http://Mirror.Example.ORG/")
	if err != nil {
		t.Fatal(err)
	}
	if scheme != "http" || kind != "domain" || host != "mirror.example.org" || port != 80 ||
		origin != "http://mirror.example.org:80" {
		t.Fatalf("http default port: %s/%s/%s/%d/%q", scheme, kind, host, port, origin)
	}
	_, _, _, port2, origin2, err := NormalizeEndpoint("http://mirror.example.org:80/")
	if err != nil || port2 != 80 || origin2 != origin {
		t.Fatalf("explicit :80 must collapse to same Origin: %q/%d err=%v", origin2, port2, err)
	}
	_, _, _, portHTTPS, originHTTPS, err := NormalizeEndpoint("https://mirror.example.org/")
	if err != nil || portHTTPS != 443 || originHTTPS != "https://mirror.example.org:443" {
		t.Fatalf("https default must stay 443: %q/%d err=%v", originHTTPS, portHTTPS, err)
	}
	// Persisted endpoint keeps the normalized effective_port and Origin.
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://node.example/")
	id, err := s.AddEndpoint(node, "http://mirror.example.org", "")
	if err != nil {
		t.Fatal(err)
	}
	ep, err := s.GetEndpoint(id)
	if err != nil {
		t.Fatal(err)
	}
	if ep.EffectivePort != 80 || ep.Origin != "http://mirror.example.org:80" {
		t.Fatalf("persisted endpoint not normalized: %+v", ep)
	}
}

// T13: retiring the last Endpoint keeps the Node row and its audit history,
// but leaves zero selectable endpoints (no fabricated fallback identity).
func TestT3527_T13_RetiringLastEndpointState(t *testing.T) {
	s := openEndpointStore(t)
	node, err := s.AddSource(Source{
		BaseURL: "https://only.example", Name: "only", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := s.ListEndpoints(node)
	if err != nil || len(eps) != 1 {
		t.Fatalf("initial endpoints: %d %v", len(eps), err)
	}
	last := eps[0]
	if err := s.RetireEndpoint(last.ID); err != nil {
		t.Fatal(err)
	}
	// Physical row stays (audit), but is disabled and carries a retired marker.
	all, err := s.ListEndpoints(node)
	if err != nil || len(all) != 1 {
		t.Fatalf("retired row must be retained: %d %v", len(all), err)
	}
	if all[0].Enabled || !strings.Contains(all[0].Origin, "#retired-") {
		t.Fatalf("retired endpoint state wrong: %+v", all[0])
	}
	if active, err := s.NodeEndpoints(node); err != nil || len(active) != 0 {
		t.Fatalf("no selectable endpoint expected: %d %v", len(active), err)
	}
	if _, err := s.SelectEndpoint(node); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("SelectEndpoint after last retire: %v", err)
	}
	if id, gen, err := s.EndpointIdentity(node, last.Origin); err != nil || id != 0 || gen != 0 {
		t.Fatalf("EndpointIdentity with no enabled endpoint: id=%d gen=%d err=%v", id, gen, err)
	}
	if _, err := s.GetSource(node); err != nil {
		t.Fatalf("retiring last Endpoint must not delete the Node: %v", err)
	}
	// A fresh endpoint after retirement becomes the sole preferred one.
	next, err := s.AddEndpoint(node, "https://replacement.example", "")
	if err != nil {
		t.Fatalf("add after retire: %v", err)
	}
	sel, err := s.SelectEndpoint(node)
	if err != nil || sel.ID != next {
		t.Fatalf("replacement must be selected: %+v err=%v", sel, err)
	}
	// Preferred is an explicit operator flag, not an invariant of SelectEndpoint.
}

// T14: DeleteNode (DeleteSource) cascades live endpoint/relation rows but keeps
// the append-only trusted-mapping audit history that records the old Node ID.
func TestT3527_T14_DeleteNodeCascadesEndpointsAndKeepsAudit(t *testing.T) {
	st, _ := openTestStore(t)
	node, err := st.AddSource(Source{
		BaseURL: "https://gone.example", Name: "gone", Status: "usable",
		Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	extra, err := st.AddEndpoint(node, "https://gone-extra.example", "")
	if err != nil {
		t.Fatal(err)
	}
	policyBefore := t3527Scalar(t, st.db, `SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, extra)
	if policyBefore == 0 {
		t.Fatal("expected AddEndpoint to inherit the Node's realm policies")
	}
	if err := st.AddCheck(Check{SourceID: node, Kind: "docker", OK: true, TS: 1700000001}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutTrustedMapping(TrustedMapping{
		RegistryHost: "ghcr.io", SourceID: node, Enabled: true,
	}, "admin", true); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSource(node); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if _, err := st.GetSource(node); err == nil {
		t.Fatal("Node row must be deleted")
	}
	for _, q := range []string{
		`SELECT count(*) FROM source_endpoints WHERE node_id=` + fmt.Sprint(node),
		`SELECT count(*) FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=` + fmt.Sprint(node) + `)`,
		`SELECT count(*) FROM checks WHERE source_id=` + fmt.Sprint(node),
		`SELECT count(*) FROM trusted_source_mappings WHERE source_id=` + fmt.Sprint(node),
	} {
		if n := t3527Scalar(t, st.db, q); n != 0 {
			t.Fatalf("cascade left rows: %q -> %d", q, n)
		}
	}
	audits, err := st.ListTrustedMappingAudit("ghcr.io", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(audits) == 0 {
		t.Fatal("trusted mapping audit history must survive Node deletion")
	}
	found := false
	for _, a := range audits {
		if a.SourceID == node {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit must retain original Node ID %d: %+v", node, audits)
	}
}

// T55: CleanupArchived must cascade source_endpoints (and their realm
// policies) through the same delete path as a live Node deletion.
func TestT3527_T55_CleanupArchivedCascadesSourceEndpoints(t *testing.T) {
	st := openLifecycle(t)
	gone := addLifecycleSource(t, st, "cleanup-gone", "archived", true)
	keep := addLifecycleSource(t, st, "cleanup-keep", "usable", true)

	epGone, err := st.AddEndpoint(gone, "https://cleanup-gone-ep.example", "")
	if err != nil {
		t.Fatal(err)
	}
	epKeep, err := st.AddEndpoint(keep, "https://cleanup-keep-ep.example", "")
	if err != nil {
		t.Fatal(err)
	}
	policyBefore := t3527Scalar(t, st.db, `SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, epGone)
	if policyBefore == 0 {
		t.Fatal("expected AddEndpoint to inherit the Node's realm policies")
	}
	if err := st.AddCheck(Check{SourceID: gone, Kind: "docker", OK: true, TS: 1700000001}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, gone); err != nil {
		t.Fatal(err)
	}

	n, err := st.CleanupArchived(time.Now().Add(-180 * 24 * time.Hour).Unix())
	if err != nil || n != 1 {
		t.Fatalf("CleanupArchived: n=%d err=%v", n, err)
	}
	if _, err := st.GetSource(gone); err == nil {
		t.Fatal("archived Node should be deleted")
	}
	if got := t3527Scalar(t, st.db, `SELECT count(*) FROM source_endpoints WHERE node_id=?`, gone); got != 0 {
		t.Fatalf("source_endpoints not cascaded: %d", got)
	}
	if got := t3527Scalar(t, st.db, `SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, epGone); got != 0 {
		t.Fatalf("realm policy not cascaded: %d", got)
	}
	if got := t3527Scalar(t, st.db, `SELECT count(*) FROM checks WHERE source_id=?`, gone); got != 0 {
		t.Fatalf("checks not cascaded: %d", got)
	}
	if _, err := st.GetSource(keep); err != nil {
		t.Fatalf("non-archived Node must survive: %v", err)
	}
	if got := t3527Scalar(t, st.db, `SELECT count(*) FROM source_endpoints WHERE id=?`, epKeep); got != 1 {
		t.Fatalf("other Node's endpoint must survive: %d", got)
	}
}

// ---- migration gap items (exercised through the real offline CLI) ----

// T01: the frozen model keeps sources.id as the Logical Node ID and gives the
// migrated endpoint its own independent ID, linked by node_id.
func TestT3527_T01_MigratedSourceIDBecomesNodeID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t01.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		if _, err := db.Exec(`INSERT INTO sources(id,base_url,name,enabled,status,created_at)
			VALUES(7,'https://old-node.example','old',1,'Supported',1700000007)`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO sources(id,base_url,name,enabled,status,created_at)
			VALUES(9,'https://other.example','other',1,'Supported',1700000009)`); err != nil {
			t.Fatal(err)
		}
	})
	stdout, stderr, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("migrate: %v stderr=%s", err, stderr)
	}
	rep := t3527ParseReport(t, stdout)
	if !rep.OK || rep.To != schema.Version {
		t.Fatalf("migration report: %+v", rep)
	}
	db := t3527OpenDB(t, path)
	var base string
	if err := db.QueryRow(`SELECT base_url FROM sources WHERE id=7`).Scan(&base); err != nil || base != "https://old-node.example:443" {
		t.Fatalf("old source id 7 must keep Node id and normalized base: base=%q err=%v", base, err)
	}
	var ep7, ep9 int64
	var origin7, origin9 string
	if err := db.QueryRow(`SELECT id,origin FROM source_endpoints WHERE node_id=7`).Scan(&ep7, &origin7); err != nil {
		t.Fatalf("endpoint for node 7: %v", err)
	}
	if err := db.QueryRow(`SELECT id,origin FROM source_endpoints WHERE node_id=9`).Scan(&ep9, &origin9); err != nil {
		t.Fatalf("endpoint for node 9: %v", err)
	}
	if origin7 != "https://old-node.example:443" || origin9 != "https://other.example:443" {
		t.Fatalf("origins not normalized from base_url: %q / %q", origin7, origin9)
	}
	if ep7 == ep9 || ep7 == 7 || ep9 == 9 {
		t.Fatalf("Endpoint IDs must be independent of Node IDs: ep7=%d ep9=%d", ep7, ep9)
	}
	if rep.Counts["sources"] != 2 || rep.Counts["source_endpoints"] != 2 {
		t.Fatalf("counts: %+v", rep.Counts)
	}
}

// T19: old Source IDs stay traceable through migrated history tables: every
// checks / source_health_scope row keeps source_id=<old id> and gains
// endpoint_id=<migrated endpoint of that Node>.
func TestT3527_T19_OldIDTraceableThroughMigratedHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t19.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://a.example','a',1700000000)`)
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(9,'http://b.example','b',1700000000)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok,digest,tls_ok) VALUES(1,7,'probe',1700000001,1,1,'sha256:a',1)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok,digest,tls_ok) VALUES(2,9,'probe',1700000002,1,1,'sha256:b',1)`)
		db.Exec(`INSERT INTO source_health_scope(source_id,family,scope,gen,fails,ok_at,last_at)
			VALUES(7,'ipv4','',3,2,1700000000,1700000005)`)
	})
	stdout, stderr, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("migrate: %v stderr=%s", err, stderr)
	}
	t3527ParseReport(t, stdout)
	db := t3527OpenDB(t, path)
	ep7 := t3527EndpointIDForNode(t, db, 7)
	ep9 := t3527EndpointIDForNode(t, db, 9)

	var checkEP, checkSrc int64
	if err := db.QueryRow(`SELECT source_id,endpoint_id FROM checks WHERE id=1`).Scan(&checkSrc, &checkEP); err != nil {
		t.Fatal(err)
	}
	if checkSrc != 7 || checkEP != ep7 {
		t.Fatalf("check 1 ownership: source=%d endpoint=%d want 7/%d", checkSrc, checkEP, ep7)
	}
	if err := db.QueryRow(`SELECT source_id,endpoint_id FROM checks WHERE id=2`).Scan(&checkSrc, &checkEP); err != nil {
		t.Fatal(err)
	}
	if checkSrc != 9 || checkEP != ep9 {
		t.Fatalf("check 2 ownership: source=%d endpoint=%d want 9/%d", checkSrc, checkEP, ep9)
	}
	var scopeEP int64
	if err := db.QueryRow(`SELECT endpoint_id FROM source_health_scope WHERE source_id=7`).Scan(&scopeEP); err != nil {
		t.Fatal(err)
	}
	if scopeEP != ep7 {
		t.Fatalf("health scope endpoint_id=%d want %d", scopeEP, ep7)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM checks WHERE endpoint_id=0`); n != 0 {
		t.Fatalf("unmapped checks remain: %d", n)
	}
}

// T17: re-running migration against an already migrated 3.5.27 DB is a no-op
// (Already=true) and must not duplicate any endpoint or history row.
func TestT3527_T17_RepeatedMigrationIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t17.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://a.example','a',1700000000)`)
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(9,'https://b.example','b',1700000000)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok) VALUES(1,7,'probe',1700000001,1,1)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok) VALUES(2,9,'probe',1700000002,1,1)`)
	})
	stdout, stderr, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("first migrate: %v stderr=%s", err, stderr)
	}
	first := t3527ParseReport(t, stdout)
	if !first.OK || first.Already || first.Counts["source_endpoints"] != 2 {
		t.Fatalf("first migration: %+v", first)
	}
	stdout2, stderr2, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("second migrate: %v stderr=%s", err, stderr2)
	}
	second := t3527ParseReport(t, stdout2)
	if !second.OK || !second.Already {
		t.Fatalf("second migration must be a no-op Already: %+v", second)
	}
	db := t3527OpenDB(t, path)
	if n := t3527Scalar(t, db, `SELECT count(*) FROM source_endpoints`); n != 2 {
		t.Fatalf("repeated migration duplicated endpoints: %d", n)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM checks`); n != 2 {
		t.Fatalf("repeated migration changed checks: %d", n)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sources`); n != 2 {
		t.Fatalf("repeated migration changed sources: %d", n)
	}
	if t3527EndpointIDForNode(t, db, 7) == 0 || t3527EndpointIDForNode(t, db, 9) == 0 {
		t.Fatal("endpoint mapping lost after repeated migration")
	}
}

// T20: every legacy (source_id, host) realm-policy row must move to the
// migrated Endpoint of that Node with all payload columns byte-for-byte equal.
func TestT3527_T20_RealmPolicyMigrationRowCompare(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t20.db")
	const (
		host    = "registry-1.docker.io"
		primary = "https://auth.docker.io/token"
		extra   = `["https://registry-1.docker.io"]`
	)
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://a.example','a',1700000000)`)
		db.Exec(`INSERT INTO source_realm_policy
			(source_id,host,primary_realm,extra_realms,policy_gen,updated_at)
			VALUES(7,?,?,?,5,1700000123)`, host, primary, extra)
	})
	stdout, stderr, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("migrate: %v stderr=%s", err, stderr)
	}
	rep := t3527ParseReport(t, stdout)
	if rep.PolicyRows != 1 {
		t.Fatalf("policy_rows=%d want 1", rep.PolicyRows)
	}
	db := t3527OpenDB(t, path)
	epID := t3527EndpointIDForNode(t, db, 7)
	if n := t3527Scalar(t, db, `SELECT count(*) FROM source_realm_policy`); n != 1 {
		t.Fatalf("policy row count changed: %d", n)
	}
	var gotEP, gotGen, gotUpdated int64
	var gotHost, gotPrimary, gotExtra string
	if err := db.QueryRow(`SELECT endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at
		FROM source_realm_policy`).Scan(&gotEP, &gotHost, &gotPrimary, &gotExtra, &gotGen, &gotUpdated); err != nil {
		t.Fatal(err)
	}
	if gotEP != epID || gotHost != host || gotPrimary != primary || gotExtra != extra ||
		gotGen != 5 || gotUpdated != 1700000123 {
		t.Fatalf("policy row mismatch: ep=%d host=%q primary=%q extra=%q gen=%d at=%d (want ep=%d)",
			gotEP, gotHost, gotPrimary, gotExtra, gotGen, gotUpdated, epID)
	}
	// Canonical policy is keyed by endpoint_id; no stale source_id column/row.
	if n := t3527Scalar(t, db, `SELECT count(*) FROM pragma_table_info('source_realm_policy') WHERE name='source_id'`); n != 0 {
		t.Fatal("source_realm_policy still has a source_id column")
	}
}

// T23: checks history must be owned by the initial Endpoint of its Node after
// migration; rows must not be copied to other Nodes' endpoints.
func TestT3527_T23_ChecksHistoryEndpointIDOwnership(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t23.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://a.example','a',1700000000)`)
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(9,'https://b.example','b',1700000000)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok,digest,tls_ok,http_code)
			VALUES(1,7,'probe',1700000001,1,1,'sha256:a',1,200)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok,digest,tls_ok,http_code)
			VALUES(2,9,'probe',1700000002,1,0,'',1,500)`)
	})
	stdout, stderr, err := t3527RunMigrate(t, path)
	if err != nil {
		t.Fatalf("migrate: %v stderr=%s", err, stderr)
	}
	t3527ParseReport(t, stdout)
	db := t3527OpenDB(t, path)
	ep7 := t3527EndpointIDForNode(t, db, 7)
	ep9 := t3527EndpointIDForNode(t, db, 9)
	if ep7 == ep9 {
		t.Fatal("two Nodes must not share an Endpoint")
	}
	rows, err := db.Query(`SELECT source_id,endpoint_id,digest,http_code FROM checks ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type checkRow struct {
		src, ep, code int64
		digest        string
	}
	var got []checkRow
	for rows.Next() {
		var r checkRow
		if err := rows.Scan(&r.src, &r.ep, &r.digest, &r.code); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("checks row count: %d", len(got))
	}
	if got[0].src != 7 || got[0].ep != ep7 || got[0].digest != "sha256:a" || got[0].code != 200 {
		t.Fatalf("check 1 ownership/payload: %+v want src=7 ep=%d", got[0], ep7)
	}
	if got[1].src != 9 || got[1].ep != ep9 || got[1].code != 500 {
		t.Fatalf("check 2 ownership/payload: %+v want src=9 ep=%d", got[1], ep9)
	}
}

// T100: legacy sources.base_url UNIQUE moves to the frozen model
// (idx_sources_base_url_active + source_endpoints UNIQUE(node_id, origin));
// a failed migration rolls back and leaves the old UNIQUE intact.
func TestT3527_T100_UniquenessModelMigrationAndRollback(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "t100-old.db")
	t3527LegacyDB(t, oldPath, nil)
	oldDB := t3527OpenDB(t, oldPath)
	if _, err := oldDB.Exec(`INSERT INTO sources(base_url,name,created_at) VALUES('https://dup.example','a',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := oldDB.Exec(`INSERT INTO sources(base_url,name,created_at) VALUES('https://dup.example','b',1)`); err == nil {
		t.Fatal("legacy sources.base_url must be UNIQUE")
	}

	stdout, stderr, err := t3527RunMigrate(t, oldPath)
	if err != nil {
		t.Fatalf("migrate: %v stderr=%s", err, stderr)
	}
	t3527ParseReport(t, stdout)
	db := t3527OpenDB(t, oldPath)
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sqlite_master
		WHERE type='index' AND name='idx_sources_base_url_active'`); n != 1 {
		t.Fatal("missing partial unique index idx_sources_base_url_active")
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM pragma_index_list('source_endpoints')`); n == 0 {
		t.Fatal("source_endpoints has no unique index")
	}
	var hasUnique int
	rows, err := db.Query(`SELECT "unique" FROM pragma_index_list('source_endpoints')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var u int
		if err := rows.Scan(&u); err != nil {
			t.Fatal(err)
		}
		if u != 0 {
			hasUnique = 1
		}
	}
	rows.Close()
	if hasUnique == 0 {
		t.Fatal("source_endpoints must enforce a UNIQUE constraint")
	}
	// Same Node duplicate Origin is rejected after migration.
	var nodeID int64
	if err := db.QueryRow(`SELECT id FROM sources LIMIT 1`).Scan(&nodeID); err != nil {
		t.Fatal(err)
	}
	origin := t3527ScalarString(t, db, `SELECT origin FROM source_endpoints WHERE node_id=?`, nodeID)
	if _, err := db.Exec(`INSERT INTO source_endpoints
		(node_id,scheme,address_kind,canonical_host,effective_port,origin,gen,created_at,updated_at)
		VALUES(?, 'https','domain','dup.example',443,?,1,1,1)`, nodeID, origin); err == nil {
		t.Fatal("same-Node duplicate endpoint origin must be rejected")
	}

	// Failed migration must roll back to an old DB whose UNIQUE still works.
	badPath := filepath.Join(dir, "t100-bad.db")
	t3527LegacyDB(t, badPath, func(ldb *sql.DB) {
		ldb.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'not-a-url','bad',1)`)
	})
	_, stderrBad, err := t3527RunMigrate(t, badPath)
	if err == nil {
		t.Fatal("invalid base_url must abort migration")
	}
	if !strings.Contains(stderrBad, "base_url") {
		t.Fatalf("unexpected failure reason: %s", stderrBad)
	}
	badDB := t3527OpenDB(t, badPath)
	if _, err := badDB.Exec(`INSERT INTO sources(base_url,name,created_at) VALUES('https://dup.example','a',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := badDB.Exec(`INSERT INTO sources(base_url,name,created_at) VALUES('https://dup.example','b',1)`); err == nil {
		t.Fatal("rollback must restore legacy UNIQUE(base_url)")
	}
}

func t3527ScalarString(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	var s string
	if err := db.QueryRow(query, args...).Scan(&s); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return s
}

// T101: a failure anywhere after table rebuild must roll back the whole
// transaction, leaving every rebuilt old table and its rows available.
func TestT3527_T101_MigrationFailureRollbackKeepsOldTables(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t101.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://good.example','good',1700000000)`)
		db.Exec(`INSERT INTO checks(id,source_id,kind,ts,tier,ok,digest) VALUES(1,7,'probe',1700000001,1,1,'sha256:keep')`)
		db.Exec(`INSERT INTO source_health_scope(source_id,family,scope,gen,fails) VALUES(7,'ipv4','',3,2)`)
		db.Exec(`INSERT INTO source_realm_policy(source_id,host,primary_realm,extra_realms,policy_gen,updated_at)
			VALUES(7,'ghcr.io','https://ghcr.io/token','[]',1,1700000000)`)
		// Invalid base_url aborts the endpoints backfill inside the transaction.
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(9,'not-a-url','bad',1700000009)`)
	})
	_, stderr, err := t3527RunMigrate(t, path)
	if err == nil {
		t.Fatal("migration with invalid input must fail")
	}
	if !strings.Contains(stderr, "无法解析") && !strings.Contains(stderr, "base_url") {
		t.Fatalf("unexpected failure: %s", stderr)
	}
	db := t3527OpenDB(t, path)
	var version string
	if err := db.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&version); err != nil || version != "3.5.26" {
		t.Fatalf("rolled-back schema_version=%q err=%v", version, err)
	}
	// No half-migrated artifacts remain visible.
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name LIKE 'mlold_%'`); n != 0 {
		t.Fatalf("mlold tables left visible: %d", n)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='source_endpoints'`); n != 0 {
		t.Fatal("source_endpoints must not exist after rollback")
	}
	// Every rebuilt old table is still open and queryable with original rows.
	for _, table := range []string{
		"sources", "checks", "source_health_scope", "source_realm_policy",
		"source_host_caps", "source_health", "source_events", "breaker_state",
		"trusted_source_mappings", "trusted_mapping_audit", "source_health_archive",
		"blob_integrity_failures", "proxy_speed", "live_speed", "registry_host_recovery",
	} {
		if n := t3527Scalar(t, db, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='`+table+`'`); n != 1 {
			t.Fatalf("old table %s missing after rollback", table)
		}
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sources`); n != 2 {
		t.Fatalf("old sources rows lost: %d", n)
	}
	var kept string
	if err := db.QueryRow(`SELECT digest FROM checks WHERE id=1`).Scan(&kept); err != nil || kept != "sha256:keep" {
		t.Fatalf("old checks payload lost: %q err=%v", kept, err)
	}
}

// T116: the pre-commit foreign_key_check must abort a migration whose copied
// rows contain an orphan, and roll back cleanly.
//
// TO_VERIFY (T116 remaining sub-checks): integrity_check failure injection,
// per-table row-count/ID-mapping hash drift, unique-index violation and target
// schema-hash comparison live in package main's migrateInTx/verifyDataTx
// hooks. They are not reachable from internal/store tests without production
// changes or a new test hook, so only the observable foreign_key_check branch
// is directly asserted here.
func TestT3527_T116_ForeignKeyCheckAbortsMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t116-orphan.db")
	t3527LegacyDB(t, path, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://good.example','good',1700000000)`)
		db.Exec(`INSERT INTO source_host_caps
			(source_id,host,last_verdict,effective_status,registry_path_mode)
			VALUES(999,'registry-1.docker.io','Supported','Supported','native')`)
	})
	_, stderr, err := t3527RunMigrate(t, path)
	if err == nil {
		t.Fatal("orphan foreign key must abort migration")
	}
	if !strings.Contains(stderr, "foreign_key_check") {
		t.Fatalf("failure must come from foreign_key_check: %s", stderr)
	}
	db := t3527OpenDB(t, path)
	var version string
	if err := db.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&version); err != nil || version != "3.5.26" {
		t.Fatalf("orphan rollback left version=%q err=%v", version, err)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM source_host_caps WHERE source_id=999`); n != 1 {
		t.Fatalf("old orphan row must remain untouched for operator repair: %d", n)
	}
	if n := t3527Scalar(t, db, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name='source_endpoints'`); n != 0 {
		t.Fatal("no endpoint table may exist on the rolled-back DB")
	}
	// Control: a clean legacy DB migrates successfully, proving the check is
	// not a blanket rejection.
	okPath := filepath.Join(dir, "t116-ok.db")
	t3527LegacyDB(t, okPath, func(db *sql.DB) {
		db.Exec(`INSERT INTO sources(id,base_url,name,created_at) VALUES(7,'https://good.example','good',1700000000)`)
	})
	stdout, stderrOK, err := t3527RunMigrate(t, okPath)
	if err != nil {
		t.Fatalf("clean migrate: %v stderr=%s", err, stderrOK)
	}
	rep := t3527ParseReport(t, stdout)
	if !rep.OK || rep.To != schema.Version {
		t.Fatalf("clean migration report: %+v", rep)
	}
}
