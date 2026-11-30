#!/usr/bin/env python3
"""3.5.27 §9.3.1 单事务迁移可行性实测脚本（只读探测，不碰任何生产库）。

用途：归档 SQLite 3.53.1 在事务边界上的真实行为，作为任务书 §9.3.1 冻结文本的技术证据。
每个用例在临时目录的独立 .db 上运行，脚本结束时临时目录由调用方清理。
"""
import sqlite3
import os
import sys
import tempfile
import shutil


def q(conn, sql, params=()):
    return conn.execute(sql, params).fetchall()


def main():
    print("=== ENV ===")
    print("python:", sys.version.split()[0])
    print("sqlite3 module sqlite_version:", sqlite3.sqlite_version)
    tmp = tempfile.mkdtemp(prefix="ml-3.5.27-migration-probe-")
    print("probe_dir:", tmp)

    try:
        print("\n=== compile_options ===")
        c0 = sqlite3.connect(os.path.join(tmp, "env.db"))
        for row in q(c0, "PRAGMA compile_options"):
            print("  ", row[0])
        c0.close()

        # 1) DDL 在事务内可回滚
        print("\n=== CASE 1: DDL 在事务内可回滚 ===")
        c = sqlite3.connect(os.path.join(tmp, "case1.db"))
        c.execute("BEGIN IMMEDIATE")
        c.execute("CREATE TABLE a(id INTEGER PRIMARY KEY, v TEXT)")
        c.execute("INSERT INTO a(v) VALUES('x')")
        c.execute("CREATE TABLE b(id INTEGER PRIMARY KEY, aid INTEGER REFERENCES a(id))")
        c.rollback()
        print("tables_after_rollback:", q(c, "SELECT name FROM sqlite_master WHERE type='table'"))
        c.close()

        # 2) PRAGMA foreign_keys 在事务内为 no-op
        print("\n=== CASE 2: PRAGMA foreign_keys 在事务内为 no-op ===")
        c = sqlite3.connect(os.path.join(tmp, "case2.db"))
        c.execute("PRAGMA foreign_keys=OFF")
        print("before_tx:", q(c, "PRAGMA foreign_keys")[0][0])
        c.execute("BEGIN IMMEDIATE")
        c.execute("PRAGMA foreign_keys=ON")
        print("inside_tx_after_set_ON:", q(c, "PRAGMA foreign_keys")[0][0])
        print("inside_tx_actual:", q(c, "PRAGMA foreign_keys")[0][0])
        c.rollback()
        c.close()

        # 3) ATTACH 可在事务内，DETACH 不可（库被事务锁定）
        print("\n=== CASE 3: ATTACH in tx / DETACH in tx ===")
        src = os.path.join(tmp, "src.db")
        s = sqlite3.connect(src)
        s.execute("CREATE TABLE z(x)")
        s.execute("INSERT INTO z VALUES(1)")
        s.commit()
        s.close()
        c = sqlite3.connect(os.path.join(tmp, "case3.db"))
        c.execute("BEGIN IMMEDIATE")
        c.execute("ATTACH DATABASE ? AS src", (src,))
        print("attach_in_tx_rows:", q(c, "SELECT count(*) FROM src.z")[0][0])
        try:
            c.execute("DETACH DATABASE src")
            print("detach_in_tx:", "OK")
        except Exception as e:
            print("detach_in_tx:", "ERROR", repr(e))
        c.rollback()
        c.close()

        # 4) journal_mode 切换不能在事务内
        print("\n=== CASE 4: journal_mode 切换不能在事务内 ===")
        c = sqlite3.connect(os.path.join(tmp, "case4.db"))
        c.execute("PRAGMA journal_mode=WAL")
        print("journal_mode_before:", q(c, "PRAGMA journal_mode")[0][0])
        c.execute("BEGIN IMMEDIATE")
        try:
            print("journal_mode_switch_in_tx:", q(c, "PRAGMA journal_mode=DELETE")[0][0])
        except Exception as e:
            print("journal_mode_switch_in_tx:", "ERROR", repr(e))
        c.rollback()
        c.close()

        # 5) foreign_key_check 可在事务内发现违规（输出具体行）
        print("\n=== CASE 5: foreign_key_check 在事务内发现违规 ===")
        c = sqlite3.connect(os.path.join(tmp, "case5.db"))
        c.execute("PRAGMA foreign_keys=OFF")
        c.execute("CREATE TABLE pa(id INTEGER PRIMARY KEY)")
        c.execute("CREATE TABLE ch(aid INTEGER REFERENCES pa(id))")
        c.commit()
        c.execute("BEGIN IMMEDIATE")
        c.execute("INSERT INTO ch VALUES(999)")
        print("foreign_key_check_rows:", q(c, "PRAGMA foreign_key_check"))
        c.rollback()
        c.close()

        # 6) ALTER TABLE RENAME 引用改写行为对照：默认 vs legacy_alter_table=ON
        print("\n=== CASE 6: ALTER TABLE RENAME 引用改写行为对照 ===")
        def rename_case(label, legacy):
            cp = os.path.join(tmp, "case6_" + label + ".db")
            cx = sqlite3.connect(cp)
            if legacy:
                cx.execute("PRAGMA legacy_alter_table=ON")
            actual = q(cx, "PRAGMA legacy_alter_table")[0][0]
            print(label + " PRAGMA legacy_alter_table actual:", actual)
            assert actual == (1 if legacy else 0), "pragma state mismatch"
            cx.execute("PRAGMA foreign_keys=OFF")
            cx.execute("CREATE TABLE parent(id INTEGER PRIMARY KEY, v TEXT)")
            cx.execute("CREATE TABLE child(id INTEGER PRIMARY KEY, pid INTEGER REFERENCES parent(id))")
            cx.execute("CREATE VIEW v1 AS SELECT p.id, c.pid FROM parent p JOIN child c ON c.pid=p.id")
            cx.execute("CREATE TABLE log(id INTEGER)")
            cx.execute("CREATE TRIGGER trg AFTER INSERT ON child BEGIN INSERT INTO log SELECT id FROM parent WHERE id = NEW.pid; END")
            cx.commit()
            print(label + " child.before:", q(cx, "SELECT sql FROM sqlite_master WHERE name='child'")[0][0])
            print(label + " view.before :", q(cx, "SELECT sql FROM sqlite_master WHERE name='v1'")[0][0])
            print(label + " trg.before  :", q(cx, "SELECT sql FROM sqlite_master WHERE name='trg'")[0][0])
            cx.execute("ALTER TABLE parent RENAME TO parent_new")
            print(label + " child.after :", q(cx, "SELECT sql FROM sqlite_master WHERE name='child'")[0][0])
            print(label + " view.after  :", q(cx, "SELECT sql FROM sqlite_master WHERE name='v1'")[0][0])
            print(label + " trg.after   :", q(cx, "SELECT sql FROM sqlite_master WHERE name='trg'")[0][0])
            cx.close()
        rename_case("default", False)
        rename_case("legacy", True)

        # 7) WAL 下 BEGIN IMMEDIATE 不排除其他读连接；排除其他写连接
        print("\n=== CASE 7: WAL 下写事务与其它连接 ===")
        p = os.path.join(tmp, "case7.db")
        w = sqlite3.connect(p)
        print("journal_mode:", q(w, "PRAGMA journal_mode=WAL")[0][0])
        w.execute("CREATE TABLE t(v INTEGER)")
        w.execute("INSERT INTO t VALUES(1)")
        w.commit()
        w.execute("BEGIN IMMEDIATE")
        w.execute("UPDATE t SET v=99")
        r = sqlite3.connect(p)
        print("writer_sees:", q(w, "SELECT v FROM t")[0][0], "reader_sees:", q(r, "SELECT v FROM t")[0][0])
        try:
            r.execute("INSERT INTO t VALUES(7)")
            print("reader_write:", "OK (unexpected)")
        except Exception as e:
            print("reader_write:", "ERROR", repr(e))
        w.rollback()
        r.close()
        w.close()

        # 8) foreign_keys 是连接级、不持久化
        print("\n=== CASE 8: foreign_keys 连接级、不持久化 ===")
        p = os.path.join(tmp, "case8.db")
        x = sqlite3.connect(p)
        print("new_conn:", q(x, "PRAGMA foreign_keys")[0][0])
        x.execute("PRAGMA foreign_keys=ON")
        print("after_ON:", q(x, "PRAGMA foreign_keys")[0][0])
        x.close()
        x = sqlite3.connect(p)
        print("reopened:", q(x, "PRAGMA foreign_keys")[0][0])
        x.close()

        # 9) integrity_check 不代替 foreign_key_check
        print("\n=== CASE 9: integrity_check 不代替 foreign_key_check ===")
        c = sqlite3.connect(os.path.join(tmp, "case9.db"))
        c.execute("CREATE TABLE pp(id INTEGER PRIMARY KEY)")
        c.execute("CREATE TABLE ch(pid INTEGER REFERENCES pp(id))")
        c.execute("INSERT INTO ch VALUES(777)")
        c.commit()
        print("integrity_check:", q(c, "PRAGMA integrity_check"))
        print("foreign_key_check:", q(c, "PRAGMA foreign_key_check"))
        c.close()

        # 10) WAL 下直接 cp 主库丢数据；VACUUM INTO 完整
        print("\n=== CASE 10: WAL 下 cp 主库 vs VACUUM INTO ===")
        p = os.path.join(tmp, "case10.db")
        b = sqlite3.connect(p)
        b.execute("PRAGMA journal_mode=WAL")
        b.execute("CREATE TABLE t(v TEXT)")
        b.execute("INSERT INTO t VALUES('important-row')")
        b.commit()
        cp = p + ".copied"
        shutil.copy(p, cp)
        c2 = sqlite3.connect(cp)
        print("cp_tables:", q(c2, "SELECT name FROM sqlite_master WHERE type='table'"))
        try:
            print("cp_rows:", q(c2, "SELECT * FROM t"))
        except Exception as e:
            print("cp_rows:", "ERROR", repr(e))
        c2.close()
        vac = p + ".vac"
        b.execute("VACUUM INTO ?", (vac,))
        c3 = sqlite3.connect(vac)
        print("vacuum_into_rows:", q(c3, "SELECT * FROM t"))
        c3.close()
        b.close()

    finally:
        shutil.rmtree(tmp, ignore_errors=True)
        print("\nprobe_dir_removed:", tmp)


if __name__ == "__main__":
    main()
