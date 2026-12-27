// Package audit 是只追加的审计日志。每条记录包含上一条的哈希，
// 篡改或删除任何一条都会让后面的链断开。这里不提供修改接口；
// 唯一的删除路径是归档（archive.go）：先写带摘要的归档文件和检查点，再删检查点之前的记录。
package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FormatVersion 是审计记录的格式版本。历史记录不改写，只在读取时转换。
const FormatVersion = 1

// Genesis 是第一条记录的 prev_hash。
const Genesis = "0000000000000000000000000000000000000000000000000000000000000000"

// Entry 是一条审计记录的内容。
type Entry struct {
	Type      string         `json:"type"`
	Actor     string         `json:"actor,omitempty"`
	ActorKind string         `json:"actorKind,omitempty"`
	Entry     string         `json:"entry,omitempty"`
	RequestID string         `json:"requestId,omitempty"`
	Parent    int64          `json:"parent,omitempty"`
	Host      string         `json:"host,omitempty"`
	Intent    string         `json:"intent,omitempty"`
	Command   string         `json:"command,omitempty"`
	Level     string         `json:"level,omitempty"`
	Reasons   []string       `json:"reasons,omitempty"`
	Approver  string         `json:"approver,omitempty"`
	ExitCode  *int           `json:"exitCode,omitempty"`
	Output    string         `json:"output,omitempty"`
	Backup    string         `json:"backup,omitempty"`
	Snippet   string         `json:"snippet,omitempty"`
	Message   string         `json:"message,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
}

// Record 是落盘后的一条记录。
type Record struct {
	Seq      int64           `json:"seq"`
	TS       string          `json:"ts"`
	Version  int             `json:"version"`
	PrevHash string          `json:"prevHash"`
	Hash     string          `json:"hash"`
	Body     json.RawMessage `json:"body"`
}

// Sink 是审计的外部副本接收端。
type Sink interface {
	Write(Record) error
}

// Log 是审计日志。
type Log struct {
	db        *sql.DB
	mu        sync.Mutex
	archiveMu sync.Mutex // 同一时间只做一次归档
	sinks     []Sink
	onErr     func(error)
}

// Open 打开审计日志。
func Open(db *sql.DB, onSinkError func(error), sinks ...Sink) *Log {
	if onSinkError == nil {
		onSinkError = func(error) {}
	}
	return &Log{db: db, sinks: sinks, onErr: onSinkError}
}

func chainHash(prev string, seq int64, ts string, version int, body []byte) string {
	h := sha256.New()
	io.WriteString(h, prev)
	io.WriteString(h, "\n"+strconv.FormatInt(seq, 10)+"\n"+ts+"\n"+strconv.Itoa(version)+"\n")
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// Append 追加一条记录并返回它的序号。写审计失败时调用方必须中止操作。
func (l *Log) Append(ctx context.Context, e Entry) (int64, error) {
	return l.appendRecord(ctx, e, nil)
}

// AppAutoL2Key 只用于保存各实例的应用自动更新权限。
const AppAutoL2Key = "apps.auto.l2"

// AppendAppAutoL2 将权限变更与审计放在同一事务里。失败时两者都不生效，外发仍在提交后。
func (l *Log) AppendAppAutoL2(ctx context.Context, e Entry, grants []byte) error {
	if e.Type != "system.app_auto_l2" || !json.Valid(grants) {
		return errors.New("无效的应用自动更新授权记录")
	}
	_, err := l.appendRecord(ctx, e, grants)
	return err
}

func (l *Log) appendRecord(ctx context.Context, e Entry, appL2 []byte) (int64, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return 0, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var seq int64
	prev := Genesis
	err = tx.QueryRow("SELECT seq, hash FROM audit ORDER BY seq DESC LIMIT 1").Scan(&seq, &prev)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	rec := Record{
		Seq:      seq + 1,
		TS:       time.Now().UTC().Format(time.RFC3339Nano),
		Version:  FormatVersion,
		PrevHash: prev,
		Body:     body,
	}
	rec.Hash = chainHash(prev, rec.Seq, rec.TS, rec.Version, body)
	if _, err := tx.Exec("INSERT INTO audit (seq, ts, version, prev_hash, hash, body) VALUES (?,?,?,?,?,?)",
		rec.Seq, rec.TS, rec.Version, rec.PrevHash, rec.Hash, string(body)); err != nil {
		return 0, err
	}
	if appL2 != nil {
		if _, err := tx.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", AppAutoL2Key, string(appL2)); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, s := range l.sinks {
		if err := s.Write(rec); err != nil {
			l.onErr(err)
		}
	}
	return rec.Seq, nil
}

// After 按序号正序返回 after 之后的记录：给外发副本的一方按顺序补发用。只读。
func (l *Log) After(ctx context.Context, after int64, limit int) ([]Record, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	return readAfter(ctx, l.db, after, limit)
}

func readAfter(ctx context.Context, db *sql.DB, after int64, limit int) ([]Record, error) {
	rows, err := db.QueryContext(ctx, "SELECT seq, ts, version, prev_hash, hash, body FROM audit WHERE seq > ? ORDER BY seq LIMIT ?", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		var body string
		if err := rows.Scan(&r.Seq, &r.TS, &r.Version, &r.PrevHash, &r.Hash, &body); err != nil {
			return nil, err
		}
		r.Body = []byte(body)
		out = append(out, r)
	}
	return out, rows.Err()
}

// List 按序号倒序返回记录。before <= 0 表示从最新开始。
func (l *Log) List(ctx context.Context, before int64, limit int) ([]Record, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := "SELECT seq, ts, version, prev_hash, hash, body FROM audit"
	var args []any
	if before > 0 {
		q += " WHERE seq < ?"
		args = append(args, before)
	}
	q += " ORDER BY seq DESC LIMIT ?"
	args = append(args, limit)
	rows, err := l.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		var body string
		if err := rows.Scan(&r.Seq, &r.TS, &r.Version, &r.PrevHash, &r.Hash, &body); err != nil {
			return nil, err
		}
		r.Body = json.RawMessage(body)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Routine 是“日常查看”类的记录：翻目录、页面上的只读查询（列容器、看日志、看容器配置、搜文件）、MCP 助手的只读查询（列主机、看指标、查请求状态）。
// 它们要不要写进审计由所有者的一个设置决定，默认不写；写了的话，页面也默认不显示，免得把关键操作淹没。
var Routine = []string{"file.list", "query", "mcp.query"}

// Filter 是页面查询审计的条件。
type Filter struct {
	// Text 在记录内容里搜索（类型、人、主机、命令、说明都在里面）。
	Text string
	// Types 是和搜索词对得上的事件类型：记录的类型在里面也算匹配。只在 Text 不为空时有意义。
	Types []string
	// All 为 false 时不返回日常查看类的记录，也不返回 QuietTools 里那些 MCP 工具的调用（越权被拒的除外）。
	All bool
	// QuietTools 是只读的 MCP 工具。审计记录不能改写，链里有些只读查询记成了 mcp.call，靠工具名认出来。
	QuietTools []string
	Limit      int
	Offset     int
}

// 取类型、是否被拒、工具名。内容不是合法 JSON 的（只可能是库被外面改过）类型当成空的，照样列出来、数进总数。
const (
	kindOf   = "CASE WHEN json_valid(body) THEN json_extract(body, '$.type') ELSE '' END"
	deniedOf = "CASE WHEN json_valid(body) THEN json_extract(body, '$.detail.denied') END"
	toolOf   = "CASE WHEN json_valid(body) THEN json_extract(body, '$.detail.tool') END"
)

// where 把条件写成 SQL。取类型、是否被拒、工具名的三个表达式和 audit_kind 索引（store 的迁移）里的写法一字不差，改一处要两处一起改，否则索引用不上。
func (f Filter) where() (string, []any) {
	where, args := "1=1", []any{}
	if !f.All {
		marks := strings.TrimSuffix(strings.Repeat("?,", len(Routine)), ",")
		where += " AND " + kindOf + " NOT IN (" + marks + ")"
		for _, t := range Routine {
			args = append(args, t)
		}
		if len(f.QuietTools) > 0 {
			where += " AND NOT (" + kindOf + " = 'mcp.call' AND " + deniedOf + " IS NULL AND COALESCE(" + toolOf + ", '') IN (" + strings.TrimSuffix(strings.Repeat("?,", len(f.QuietTools)), ",") + "))"
			for _, t := range f.QuietTools {
				args = append(args, t)
			}
		}
	}
	if text := strings.TrimSpace(f.Text); text != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
		cond := "body LIKE ? ESCAPE '\\'"
		args = append(args, "%"+esc+"%")
		if len(f.Types) > 0 {
			cond += " OR " + kindOf + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(f.Types)), ",") + ")"
			for _, t := range f.Types {
				args = append(args, t)
			}
		}
		where += " AND (" + cond + ")"
	}
	return where, args
}

// Page 按条件查询一页，最新的在前；同时返回符合条件的总数。
func (l *Log) Page(ctx context.Context, f Filter) ([]Record, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 20
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	where, args := f.where()
	var total int
	if err := l.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := l.db.QueryContext(ctx, "SELECT seq, ts, version, prev_hash, hash, body FROM audit WHERE "+where+" ORDER BY seq DESC LIMIT ? OFFSET ?",
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		var body string
		if err := rows.Scan(&r.Seq, &r.TS, &r.Version, &r.PrevHash, &r.Hash, &body); err != nil {
			return nil, 0, err
		}
		r.Body = json.RawMessage(body)
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// VerifyResult 是哈希链校验结果。
type VerifyResult struct {
	OK    bool  `json:"ok"`
	Count int64 `json:"count"`
	// Archived 是已经归档、不在数据库里的记录到哪一条为止（0 表示没有归档过）。校验从它后面接着算。
	Archived int64  `json:"archived,omitempty"`
	Head     string `json:"head"`
	BrokenAt int64  `json:"brokenAt,omitempty"`
	Message  string `json:"message,omitempty"`
}

// verifyBatch 是校验时一次读多少条。数据库只有一个连接，一口气读完几万条的话，这期间别的接口都要等着；分批读，每批之间让出来。
const verifyBatch = 500

// Verify 校验数据库里的哈希链：没有归档过就从第一条开始，归档过就从最新的检查点接着算。
// 可以离线对着数据库文件跑；归档文件用 VerifyArchives 校验。
func Verify(ctx context.Context, db *sql.DB) (VerifyResult, error) {
	for {
		cp, _, err := lastCheckpoint(ctx, db)
		if err != nil {
			return VerifyResult{}, err
		}
		res, err := verifyFrom(ctx, db, cp)
		if err != nil || res.OK {
			return res, err
		}
		// 对不上也可能是读到一半时刚好归档，后面的一段已经从库里删掉了：检查点往后挪了就从新的检查点重新算，没挪才是真的断了。
		if now, _, err := lastCheckpoint(ctx, db); err != nil || now.Upto == cp.Upto {
			return res, err
		}
	}
}

func gap(want, got int64) string {
	return fmt.Sprintf("序号不连续：期望 %d，实际 %d（有记录被删除）", want, got)
}

// verifyFrom 从检查点 cp 后面开始算到最后一条；没有归档过时 cp 是空的，从第一条开始。
func verifyFrom(ctx context.Context, db *sql.DB, cp Checkpoint) (VerifyResult, error) {
	res := VerifyResult{OK: true, Head: Genesis, Archived: cp.Upto}
	if cp.Upto > 0 {
		res.Head = cp.Hash
	}
	prev, want := res.Head, cp.Upto+1
	// 检查点之前不该还有记录，有就是被动过。
	var first sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT MIN(seq) FROM audit").Scan(&first); err != nil {
		return res, err
	}
	if first.Valid && first.Int64 < want {
		res.OK, res.BrokenAt, res.Message = false, first.Int64, gap(want, first.Int64)
		return res, nil
	}
	for at := cp.Upto; ; {
		list, err := readAfter(ctx, db, at, verifyBatch)
		if err != nil {
			return res, err
		}
		for _, r := range list {
			switch {
			case r.Seq != want:
				res.Message = gap(want, r.Seq)
			case r.PrevHash != prev:
				res.Message = "prev_hash 与上一条记录的哈希不一致"
			case chainHash(prev, r.Seq, r.TS, r.Version, r.Body) != r.Hash:
				res.Message = "记录内容与哈希不一致（内容被改动）"
			}
			if res.Message != "" {
				res.OK, res.BrokenAt = false, r.Seq
				return res, nil
			}
			prev, at = r.Hash, r.Seq
			want++
			res.Count++
		}
		if len(list) < verifyBatch {
			res.Head = prev
			return res, nil
		}
	}
}

// bytesReader 让 gzip 从内存里的字节读。
func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
