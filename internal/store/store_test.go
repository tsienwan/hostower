package store

import (
	"database/sql"
	"fmt"
	"testing"
)

// v19：默认监听端口换了之后，已经在用的面板保持原来的端口；新装的和自己设过的不动。
func TestKeepOldListen(t *testing.T) {
	listen := func(db *sql.DB) string {
		var v string
		db.QueryRow(`SELECT value FROM settings WHERE key = 'panel.listen'`).Scan(&v)
		return v
	}
	// 回到 v18 再打开一次，让 v19 重新跑。
	reopen := func(dir string, db *sql.DB, prepare string) *sql.DB {
		if _, err := db.Exec(prepare); err != nil {
			t.Fatal(err)
		}
		// v20 加的列、v21 之后加的表要先去掉，不然重跑会撞上。
		if _, err := db.Exec("DROP TABLE host_aliases; DROP INDEX audit_kind; DROP TABLE chat_groups; DROP TABLE bot_tasks; ALTER TABLE speedtests DROP COLUMN client_ip; DROP TABLE cert_alerts; DROP TABLE schedules; DROP TABLE ssh_cert_hosts; DROP TABLE agent_cards; DROP TABLE agent_dispatches; ALTER TABLE mcp_tokens DROP COLUMN scope; DROP TABLE agent_models; DROP TABLE agent_chats; DROP TABLE backup_alerts; DROP TABLE schedule_runs; DROP TABLE host_billing; DROP TABLE host_expiry_alerts; DROP TABLE notify_held; DROP TABLE host_maintenance; DROP TABLE site_checks_off; DROP TABLE login_sources; DROP TABLE login_checks; DROP TABLE login_known; ALTER TABLE sessions DROP COLUMN ip; ALTER TABLE sessions DROP COLUMN ua; ALTER TABLE sessions DROP COLUMN seen_at; ALTER TABLE sessions DROP COLUMN seen_ip; " + fmt.Sprintf("PRAGMA user_version = %d", 18)); err != nil {
			t.Fatal(err)
		}
		db.Close()
		db, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	open := func() (string, *sql.DB) {
		dir := t.TempDir()
		db, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return dir, db
	}
	const user = `INSERT INTO users (id, name, role, created_at) VALUES ('u1', 'owner', 'owner', '2026-01-01T00:00:00Z')`

	dir, db := open()
	if got := listen(db); got != "" {
		t.Fatalf("新装的面板不应该被固定端口，现在是 %q", got)
	}
	db = reopen(dir, db, user)
	if got := listen(db); got != "127.0.0.1:18443" {
		t.Fatalf("已经在用的面板应该保持原来的默认端口，现在是 %q", got)
	}
	db.Close()

	dir, db = open()
	db = reopen(dir, db, user+`; INSERT INTO settings (key, value) VALUES ('panel.listen', '0.0.0.0:9000')`)
	if got := listen(db); got != "0.0.0.0:9000" {
		t.Fatalf("自己设过监听地址的不应该被改，现在是 %q", got)
	}
	db.Close()
}

// v24：应用的“修改设置”“修改统一登录”请求原来也记成 app:，迁移后各自换成 app-config: / app-sso:，安装的不动。
func TestAppSnippetKinds(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{
		"r1": `{"intent":"安装应用 Lumibox（0.1.35）","snippet":"app:lumibox@0.1.35-1"}`,
		"r2": `{"intent":"修改应用实例 lumibox 的设置","snippet":"app:lumibox@0.1.35-1"}`,
		"r3": `{"intent":"修改统一登录 authelia 的设置","snippet":"app:authelia@4.39.0-1"}`,
		"r4": `{"intent":"重启 nginx","snippet":"restart-service@1"}`,
	}
	for id, body := range rows {
		if _, err := db.Exec(`INSERT INTO requests (id, created_at, state, body) VALUES (?, '2026-01-01T00:00:00Z', 'done', ?)`, id, body); err != nil {
			t.Fatal(err)
		}
	}
	// 回到 v23 再打开一次，让 v24 重新跑（v25 只改通知渠道，这里没有渠道，重跑无妨）。
	if _, err := db.Exec("DROP TABLE host_aliases; DROP INDEX audit_kind; DROP TABLE chat_groups; DROP TABLE bot_tasks; DROP TABLE agent_cards; DROP TABLE agent_dispatches; ALTER TABLE mcp_tokens DROP COLUMN scope; DROP TABLE agent_models; DROP TABLE agent_chats; DROP TABLE backup_alerts; DROP TABLE schedule_runs; DROP TABLE host_billing; DROP TABLE host_expiry_alerts; DROP TABLE notify_held; DROP TABLE host_maintenance; DROP TABLE site_checks_off; DROP TABLE login_sources; DROP TABLE login_checks; DROP TABLE login_known; ALTER TABLE sessions DROP COLUMN ip; ALTER TABLE sessions DROP COLUMN ua; ALTER TABLE sessions DROP COLUMN seen_at; ALTER TABLE sessions DROP COLUMN seen_ip; " + fmt.Sprintf("PRAGMA user_version = %d", 23)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	want := map[string]string{"r1": "app:lumibox@0.1.35-1", "r2": "app-config:lumibox@0.1.35-1", "r3": "app-sso:authelia@4.39.0-1", "r4": "restart-service@1"}
	for id, w := range want {
		var got string
		if err := db.QueryRow(`SELECT json_extract(body, '$.snippet') FROM requests WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("%s：来源标记是 %q，应该是 %q", id, got, w)
		}
	}
}

// v32：已有的通知渠道加上“主机快到期”，原来订阅的不动。
func TestMigrateHostExpiring(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO notify_channels (id, created_at, updated_at, body) VALUES ('c1', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '{"events":["cert.expiring"]}');
		ALTER TABLE mcp_tokens DROP COLUMN scope; DROP TABLE agent_models; DROP TABLE agent_chats; DROP TABLE host_billing; DROP TABLE host_expiry_alerts; DROP TABLE backup_alerts; DROP TABLE schedule_runs; DROP TABLE host_aliases; DROP INDEX audit_kind; DROP TABLE chat_groups; DROP TABLE bot_tasks; PRAGMA user_version = 31`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var body string
	if err := db.QueryRow(`SELECT body FROM notify_channels WHERE id = 'c1'`).Scan(&body); err != nil || body != `{"events":["cert.expiring","host.expiring","backup.stale","system.backup"]}` {
		t.Fatal(body, err)
	}
}

// v35：已有请求里属于定时任务的，每个任务取最近 20 条带进执行记录；任务已经删掉的、别的请求和坏掉的内容不带。
func TestScheduleRunsBackfill(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	add := func(id, at, state, body string) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO requests (id, created_at, state, body) VALUES (?,?,?,?)", id, at, state, body); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 25; i++ {
		add(fmt.Sprintf("r%02d", i), fmt.Sprintf("2026-01-%02dT03:30:00Z", i+1), "done", `{"schedule":"sc_1"}`)
	}
	add("gone", "2026-01-01T00:00:00Z", "done", `{"schedule":"sc_deleted"}`)
	add("plain", "2026-01-01T00:00:00Z", "done", `{"intent":"x"}`)
	add("broken", "2026-01-01T00:00:00Z", "done", `{"schedule":`)
	if _, err := db.Exec(`INSERT INTO schedules (id, body) VALUES ('sc_1', '{}'); DROP TABLE schedule_runs; ALTER TABLE mcp_tokens DROP COLUMN scope; DROP TABLE agent_models; DROP TABLE agent_chats; DROP TABLE host_aliases; DROP INDEX audit_kind; DROP TABLE chat_groups; DROP TABLE bot_tasks; PRAGMA user_version = 34`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	var first, last string
	if err := db.QueryRow("SELECT COUNT(*), (SELECT request FROM schedule_runs ORDER BY id LIMIT 1), (SELECT request FROM schedule_runs ORDER BY id DESC LIMIT 1) FROM schedule_runs WHERE schedule='sc_1'").Scan(&n, &first, &last); err != nil {
		t.Fatal(err)
	}
	var all int
	db.QueryRow("SELECT COUNT(*) FROM schedule_runs").Scan(&all)
	if n != 20 || all != 20 || first != "r05" || last != "r24" {
		t.Fatalf("带过来的记录不对：%d/%d 条，%s 到 %s", n, all, first, last)
	}
}

// v40：已有的会话补上最后一句：有做成的回复就用回复的开头，没有就用发出去的那句；坏掉的不动。
func TestMigrateChatLast(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for id, body := range map[string]string{
		"a": `{"turns":[{"text":"早","replies":[{"state":"ok","text":"旧"}]},{"text":"问","replies":[{"state":"failed","text":"坏"},{"state":"ok","text":"答"}]}]}`,
		"b": `{"turns":[{"text":"只有问","replies":[{"state":"pending"}]}]}`,
		"c": `{"turns":`,
	} {
		if _, err := db.Exec(`INSERT INTO agent_chats (id, user, updated_at, brief, body) VALUES (?, 'u', 1, '{"id":"x"}', ?)`, id, body); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`DROP TABLE host_aliases; DROP INDEX audit_kind; DROP TABLE chat_groups; DROP TABLE bot_tasks; PRAGMA user_version = 39`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, want := range map[string]string{"a": `{"id":"x","last":"答"}`, "b": `{"id":"x","last":"只有问"}`, "c": `{"id":"x"}`} {
		var got string
		if db.QueryRow(`SELECT brief FROM agent_chats WHERE id = ?`, id).Scan(&got); got != want {
			t.Errorf("%s：%s，应该是 %s", id, got, want)
		}
	}
}
