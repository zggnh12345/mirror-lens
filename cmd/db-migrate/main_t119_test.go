package main

import (
	"bufio"
	"database/sql"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// TestT119_InPlaceProcessKill kills the real db-migrate process after the
// single in-place transaction has begun and the copy is in flight, then
// verifies the source database is still a valid 3.5.26 database, the VACUUM
// INTO backup exists, and a subsequent migration completes.
func TestT119_InPlaceProcessKill(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns and kills the real migration binary")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src-3.5.26.db")
	build3526Fixture(t, src)

	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO checks(source_id,kind,ts,tier,ok,latency_ms,digest,tls_ok,cert_days,http_code)
		VALUES(?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100000; i++ {
		if _, err := stmt.Exec(1+(i%4), "probe", 1700100000+i, 1, 1, 42, "sha256:bulk", 1, 90, 200); err != nil {
			t.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "db-migrate")
	build := exec.Command("go", "build", "-o", bin, "./cmd/db-migrate")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	cmd := exec.Command(bin, "migrate", "--db", src, "--baseline", "3.5.26")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(stderr)
	started := false
	var log strings.Builder
	for sc.Scan() {
		line := sc.Text()
		log.WriteString(line + "\n")
		if strings.Contains(line, "step: begin immediate") {
			started = true
			break
		}
	}
	if !started {
		cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("migration never reached BEGIN IMMEDIATE; stderr:\n%s", log.String())
	}
	time.Sleep(50 * time.Millisecond)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	check, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	check.SetMaxOpenConns(1)
	var integrity string
	if err := check.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("kill 后 integrity_check=%q err=%v", integrity, err)
	}
	h, err := schema.Hash(check)
	if err != nil {
		t.Fatalf("kill 后无法读取结构: %v", err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("kill 后源库结构不是 3.5.26: %s", h)
	}
	var version string
	if err := check.QueryRow(`SELECT schema_version FROM schema_meta WHERE id=1`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "3.5.26" {
		t.Fatalf("kill 后应仍是 3.5.26，实际 %s", version)
	}
	var n int
	if err := check.QueryRow(`SELECT count(*) FROM checks`).Scan(&n); err != nil || n < 100000 {
		t.Fatalf("kill 后行数异常 n=%d err=%v", n, err)
	}
	backups, _ := filepath.Glob(src + ".backup-*")
	if len(backups) == 0 {
		t.Fatal("未生成 VACUUM INTO 备份")
	}
	check.Close()

	again := exec.Command(bin, "migrate", "--db", src, "--baseline", "3.5.26")
	if out, err := again.CombinedOutput(); err != nil {
		t.Fatalf("重启迁移失败: %v\n%s", err, out)
	}
	final, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	defer final.Close()
	final.SetMaxOpenConns(1)
	meta, err := schema.Verify(final)
	if err != nil {
		t.Fatal(err)
	}
	if meta.SchemaVersion != "3.5.27" || meta.BaselineVersion != "3.5.26" {
		t.Fatalf("重启后版本错误: %+v", meta)
	}
}
