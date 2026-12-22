package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/store"
)

// ErrActivity 表示快照之后的库里已经有人或助手的操作记录：自动退回会让它们从现用的库里消失，要由人来决定。
var ErrActivity = errors.New("升级之后已经有操作记录，不自动换回快照")

// DBRollback 说明数据库换回了哪一份快照、换下来的库里有哪些审计记录不在现用的库里了。
type DBRollback struct {
	Snapshot string // 换上的快照
	Kept     string // 换下来的库（相对数据目录），不删
	From, To int    // 结构版本
	Dropped  int64  // 换下来的库里比快照多出的审计记录条数
	LastSeq  int64  // 其中最后一条的编号和哈希：换下来的库日后可以凭它核对
	LastHash string
}

// Detail 是写进审计的明细。
func (r DBRollback) Detail() map[string]any {
	d := map[string]any{"snapshot": r.Snapshot, "kept": r.Kept, "schemaFrom": r.From, "schemaTo": r.To, "dropped": r.Dropped}
	if r.Dropped > 0 {
		d["droppedUpto"], d["droppedHash"] = r.LastSeq, r.LastHash
	}
	return d
}

// RollbackAfterFailedUpdate 在更新切换过去却没起来时调用：新版本要是已经升级过数据库，就换回它升级之前留的快照。
// since 是开始切换的时间；这之后没有留过快照（没升级过结构）就什么也不做，返回 nil。
func RollbackAfterFailedUpdate(dataDir string, since time.Time) (*DBRollback, error) {
	snaps, err := store.Snapshots(dataDir)
	if err != nil {
		return nil, err
	}
	// 从最早的一份开始找：同一次切换里可能反复启动过几次，要回到最初的样子。
	for i := len(snaps) - 1; i >= 0; i-- {
		if !snaps[i].At.Before(since.Truncate(time.Second)) {
			return rollback(dataDir, snaps[i], false)
		}
	}
	return nil, nil
}

// RollbackTo 按人的要求把数据库换回一份快照。
func RollbackTo(dataDir string, snap store.Snapshot) (*DBRollback, error) {
	return rollback(dataDir, snap, true)
}

func rollback(dataDir string, snap store.Snapshot, byHand bool) (*DBRollback, error) {
	r := DBRollback{Snapshot: snap.File, To: snap.Schema}
	if err := r.compare(dataDir, snap, byHand); err != nil {
		return nil, err
	}
	if !byHand && r.From <= snap.Schema {
		return nil, nil // 留了快照但还没来得及升级
	}
	kept, err := store.RestoreSnapshot(dataDir, snap)
	if err != nil {
		return nil, err
	}
	r.Kept = kept
	return &r, nil
}

// compare 数出现用的库里比快照多出来的审计记录。
func (r *DBRollback) compare(dataDir string, snap store.Snapshot, byHand bool) error {
	old, err := store.OpenSnapshot(dataDir, snap)
	if err != nil {
		return err
	}
	defer old.Close()
	var upto int64
	if err := old.QueryRow("SELECT COALESCE(MAX(seq), 0) FROM audit").Scan(&upto); err != nil {
		return err
	}
	cur, err := store.OpenAsIs(dataDir)
	if err != nil {
		return err
	}
	defer cur.Close()
	if err := cur.QueryRow("PRAGMA user_version").Scan(&r.From); err != nil {
		return err
	}
	rows, err := cur.Query("SELECT seq, hash, body FROM audit WHERE seq > ? ORDER BY seq", upto)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		if err := rows.Scan(&r.LastSeq, &r.LastHash, &body); err != nil {
			return err
		}
		var e audit.Entry
		if err := json.Unmarshal([]byte(body), &e); !byHand && (err != nil || e.Entry != "system") {
			return fmt.Errorf("%w（第 %d 条 %s）", ErrActivity, r.LastSeq, e.Type)
		}
		r.Dropped++
	}
	return rows.Err()
}

// SnapshotVersion 返回留这份快照时面板的版本号；认不出来时为空。
func SnapshotVersion(dataDir string, snap store.Snapshot) string {
	db, err := store.OpenSnapshot(dataDir, snap)
	if err != nil {
		return ""
	}
	defer db.Close()
	var v sql.NullString
	db.QueryRow(`SELECT json_extract(body, '$.detail.version') FROM audit WHERE json_extract(body, '$.type') = 'system.started' ORDER BY seq DESC LIMIT 1`).Scan(&v)
	return v.String
}
