package audit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tsienwan/hostower/internal/store"
)

// onePass 是一口气从头读到尾的校验，只在测试里用来对照：分批校验的结论必须和它一模一样。
func onePass(t *testing.T, db *sql.DB) VerifyResult {
	t.Helper()
	res := VerifyResult{OK: true, Head: Genesis}
	prev, want := Genesis, int64(1)
	if cp, ok, err := lastCheckpoint(context.Background(), db); err != nil {
		t.Fatal(err)
	} else if ok {
		prev, want, res.Archived, res.Head = cp.Hash, cp.Upto+1, cp.Upto, cp.Hash
	}
	rows, err := db.Query("SELECT seq, ts, version, prev_hash, hash, body FROM audit ORDER BY seq ASC")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r Record
		var body string
		if err := rows.Scan(&r.Seq, &r.TS, &r.Version, &r.PrevHash, &r.Hash, &body); err != nil {
			t.Fatal(err)
		}
		msg := ""
		switch {
		case r.Seq != want:
			msg = fmt.Sprintf("序号不连续：期望 %d，实际 %d（有记录被删除）", want, r.Seq)
		case r.PrevHash != prev:
			msg = "prev_hash 与上一条记录的哈希不一致"
		case chainHash(prev, r.Seq, r.TS, r.Version, []byte(body)) != r.Hash:
			msg = "记录内容与哈希不一致（内容被改动）"
		}
		if msg != "" {
			res.OK, res.BrokenAt, res.Message = false, r.Seq, msg
			return res
		}
		prev = r.Hash
		want++
		res.Count++
	}
	res.Head = prev
	return res
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatal(q, err)
	}
}

// 绕过触发器改库文件：不管动的是哪一条、怎么动的，查出来的位置和说法都和一口气读完时一样。
func TestVerifyFindsTampering(t *testing.T) {
	l := fill(t, 1203)
	ctx, db := context.Background(), l.db
	exec(t, db, "DROP TRIGGER audit_no_update")
	exec(t, db, "DROP TRIGGER audit_no_delete")
	exec(t, db, "CREATE TABLE kept AS SELECT * FROM audit")

	same := func(t *testing.T, name string, broken bool) {
		t.Helper()
		want := onePass(t, db)
		if want.OK == broken {
			t.Fatalf("%s：用例本身不对：%+v", name, want)
		}
		if got, err := Verify(ctx, db); err != nil || got != want {
			t.Fatalf("%s：\n得到 %+v（%v）\n应为 %+v", name, got, err, want)
		}
	}
	all := func(t *testing.T, first, last int) {
		same(t, "没动过", false)
		for _, seq := range []int{first, first + 1, first + 498, first + 499, first + 500, first + 501, first + 700, last - 1, last} {
			for name, q := range map[string]string{
				"改内容":     `UPDATE audit SET body = '{"type":"forged"}' WHERE seq = ?`,
				"改时间":     `UPDATE audit SET ts = '2020-01-01T00:00:00Z' WHERE seq = ?`,
				"改哈希":     `UPDATE audit SET hash = 'x' WHERE seq = ?`,
				"改上一条的哈希": `UPDATE audit SET prev_hash = 'x' WHERE seq = ?`,
				"改版本":     `UPDATE audit SET version = 9 WHERE seq = ?`,
				"删掉":      `DELETE FROM audit WHERE seq = ?`,
			} {
				exec(t, db, q, seq)
				same(t, fmt.Sprintf("%s，第 %d 条", name, seq), !(name == "删掉" && seq == last)) // 删最后一条，链本身看不出来，和以前一样
				exec(t, db, "DELETE FROM audit WHERE seq = ?", seq)
				exec(t, db, "INSERT INTO audit SELECT * FROM kept WHERE seq = ?", seq)
			}
		}
		for name, q := range map[string]string{
			"删掉中间一大段": fmt.Sprintf("DELETE FROM audit WHERE seq BETWEEN %d AND %d", first+500, first+800),
			"删掉开头一大段": "DELETE FROM audit WHERE seq <= 600",
			"最后一条挪了号": fmt.Sprintf("UPDATE audit SET seq = %d WHERE seq = %d", last+7, last),
			"最前面塞一条":  "INSERT INTO audit (seq, ts, version, prev_hash, hash, body) VALUES (-9223372036854775808, '', 1, '', '', '{}')",
			"前面塞一条":   "INSERT INTO audit (seq, ts, version, prev_hash, hash, body) VALUES (0, '', 1, '', '', '{}')",
		} {
			exec(t, db, q)
			same(t, name, true)
			exec(t, db, "DELETE FROM audit")
			exec(t, db, "INSERT INTO audit SELECT * FROM kept")
		}
	}
	t.Run("没归档过", func(t *testing.T) { all(t, 1, 1203) })

	// 归档过以后从检查点接着算，结论也一样。
	if _, err := l.Archive(ctx, t.TempDir(), 300); err != nil {
		t.Fatal(err)
	}
	exec(t, db, "DROP TABLE kept")
	exec(t, db, "CREATE TABLE kept AS SELECT * FROM audit")
	t.Run("归档过", func(t *testing.T) { all(t, 301, 1204) }) // 多出来的一条是归档自己的记录
}

// 校验几万条要好一会儿，数据库又只有一个连接：两批之间要让别的查询进来，不能从头占到尾。
func TestVerifyLetsOthersIn(t *testing.T) {
	l := fill(t, 3000)
	var served atomic.Int64
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			var n int
			if l.db.QueryRow("SELECT 1").Scan(&n) == nil {
				served.Add(1)
			}
		}
	}()
	for served.Load() == 0 { // 等它开始排队
	}
	before := served.Load()
	res, err := Verify(context.Background(), l.db)
	during := served.Load() - before
	close(stop)
	<-done
	if err != nil || !res.OK || res.Count != 3000 {
		t.Fatalf("链应该完整：%+v %v", res, err)
	}
	if during < 5 { // 3000 条分 6 批以上；一口气读完时这里最多两三次
		t.Fatalf("校验期间别的查询只轮到 %d 次", during)
	}
}

// between 是测试用的数据库连接：读审计记录的查询每次发出去之前先调一次 before，用来在两批之间插进别的操作。
type between struct {
	inner  driver.Driver
	dsn    string
	before func()
}

func (b *between) Connect(context.Context) (driver.Conn, error) {
	c, err := b.inner.Open(b.dsn)
	return betweenConn{c, b}, err
}
func (b *between) Driver() driver.Driver { return b.inner }

type betweenConn struct {
	driver.Conn
	b *between
}

func (c betweenConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(q, "FROM audit ") {
		c.b.before()
	}
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}

// verifyWhile 校验 l 的库，读第 n 批之前先运行 step(n)。
func verifyWhile(t *testing.T, l *Log, step func(n int)) (VerifyResult, int) {
	t.Helper()
	var seq int
	var name, file string
	if err := l.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		t.Fatal(err)
	}
	n := 0
	b := &between{inner: l.db.Driver(), dsn: "file:" + filepath.ToSlash(file) + "?_pragma=busy_timeout(5000)"}
	b.before = func() { n++; step(n) }
	db := sql.OpenDB(b)
	defer db.Close()
	res, err := Verify(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return res, n
}

// 校验到一半刚好归档了一段：已经归档、从库里删掉的不能当成“有记录被删除”。
func TestVerifyDuringArchive(t *testing.T) {
	l, dir := fill(t, 2600), t.TempDir()
	archive := func(upto int64) {
		if cp, err := l.Archive(context.Background(), dir, upto); err != nil || cp == nil {
			t.Fatal("归档没做成", cp, err)
		}
	}
	// 归档的是已经校验过的那一段：接着往下算就行。
	res, _ := verifyWhile(t, l, func(n int) {
		if n == 3 {
			archive(700)
		}
	})
	if !res.OK || res.Head != onePass(t, l.db).Head {
		t.Fatalf("归档了校验过的一段，不该报断链：%+v", res)
	}
	// 归档的比校验到的还多，而且连着两次：从新的检查点重新算。
	res, _ = verifyWhile(t, l, func(n int) {
		switch n {
		case 2:
			archive(1500)
		case 4:
			archive(2300)
		}
	})
	if want := onePass(t, l.db); res != want || !res.OK || res.Archived != 2300 {
		t.Fatalf("归档了还没校验到的一段，不该报断链：\n得到 %+v\n应为 %+v", res, want)
	}
	// 归档的同时后面真有一条被改了：照样要查出来。
	exec(t, l.db, "DROP TRIGGER audit_no_update")
	exec(t, l.db, `UPDATE audit SET body = '{"type":"forged"}' WHERE seq = 2601`)
	res, _ = verifyWhile(t, l, func(n int) {
		if n == 1 {
			archive(2400)
		}
	})
	if res.OK || res.BrokenAt != 2601 {
		t.Fatalf("归档不能盖住真的篡改：%+v", res)
	}
}

// 校验期间照样有新记录写进来：结论不受影响。
func TestVerifyDuringAppend(t *testing.T) {
	l := fill(t, 1300)
	res, n := verifyWhile(t, l, func(int) {
		if _, err := l.Append(context.Background(), Entry{Type: "test"}); err != nil {
			t.Fatal(err)
		}
	})
	if n < 2 {
		t.Fatal("应该是分批读的，实际读了", n, "次")
	}
	if !res.OK || res.Count < 1300 || res.Count > int64(1300+n) {
		t.Fatalf("有新记录写进来不该影响校验：%+v", res)
	}
}

// 审计页默认的条件（不看日常查看）要用上索引：记录多了以后，数一遍总数不能把每条的内容都读出来解析。
func TestPageUsesIndex(t *testing.T) {
	l := fill(t, 3)
	where, args := Filter{QuietTools: []string{"list_requests", "list_hosts"}}.where()
	rows, err := l.db.Query("EXPLAIN QUERY PLAN SELECT COUNT(*) FROM audit WHERE "+where, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	plan := ""
	for rows.Next() {
		var id, parent, x int
		var d string
		if err := rows.Scan(&id, &parent, &x, &d); err != nil {
			t.Fatal(err)
		}
		plan += d + "\n"
	}
	if !strings.Contains(plan, "USING COVERING INDEX audit_kind") && !strings.Contains(plan, "USING INDEX audit_kind") {
		t.Fatal("没有用上索引：", plan)
	}
}

// 从没有这个索引的版本升级上来：记录一条不动，链照样完整，照样改不了。
func TestIndexOnUpgrade(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l := Open(db, nil)
	for range 5 {
		if _, err := l.Append(context.Background(), Entry{Type: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	// 库被外面塞进一条坏的也要能升级：这时更需要打开面板、更需要能校验。
	exec(t, db, "INSERT INTO audit (seq, ts, version, prev_hash, hash, body) VALUES (6, '', 1, '', '', 'not json')")
	before := onePass(t, db)
	exec(t, db, "DROP INDEX audit_kind")
	exec(t, db, "DROP TABLE host_aliases") // 这个索引之后才加的表
	exec(t, db, "PRAGMA user_version = 42")
	db.Close()
	if db, err = store.Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if after, err := Verify(context.Background(), db); err != nil || after != before || after.Count != 5 || after.BrokenAt != 6 {
		t.Fatalf("升级前后应该一样：%+v %+v %v", before, after, err)
	}
	if recs, total, err := Open(db, nil).Page(context.Background(), Filter{QuietTools: []string{"list_hosts"}, Limit: 10}); err != nil || total != 6 || len(recs) != 6 {
		t.Fatalf("坏的一条也要列出来、数进去：%d 条，共 %d，%v", len(recs), total, err)
	}
	if _, err := db.Exec("UPDATE audit SET body = '{}' WHERE seq = 3"); err == nil {
		t.Fatal("UPDATE 应被触发器拒绝")
	}
	var n int
	if db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'audit_kind'").Scan(&n); n != 1 {
		t.Fatal("升级后应该有索引")
	}
}
