package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/cron"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/panelbackup"
)

// 面板自动备份自己：每天一次，写到数据目录的 panel-backups/，和命令行 hostower backup 是同一种文件。
//
//   - 只有所有者能看和改；改之前要当场验证身份，每次改动、每次备份都先写审计，写不进去就不做。
//   - 口令存在凭据库里，只写不读：没有接口能把它读出来。关掉自动备份时一起删掉。
//   - 备份里有主密钥，所以没有下载备份的接口：文件要到服务器上拿。恢复也只能用命令行。
//   - 失败时通知（system.backup）。

const (
	panelBackupKey    = "panel_backup" // 设置：没有这一行就是没打开
	panelBackupSecret = "panelbackup/passphrase"
	// 页面上设的口令要求比命令行长一些：它要一直用下去，不会每次再输。
	panelBackupMinPass = 12
	panelBackupMaxKeep = 60
	// 备份过程中数据库快照和备份文件要同时放得下，另外给面板留的余地。
	panelBackupMargin = 200 << 20
)

var (
	panelBackupFirst = 3 * time.Minute
	panelBackupEvery = time.Minute
)

type panelBackupConfig struct {
	V     int       `json:"v"`
	At    string    `json:"at"` // HH:MM
	TZ    string    `json:"tz"`
	Keep  int       `json:"keep"`
	SetBy string    `json:"setBy"`
	SetAt time.Time `json:"setAt"`
}

// panelBackupLast 是上一次备份的结果。开始时就先记下来，中途面板停掉也看得出没做完。
type panelBackupLast struct {
	V     int       `json:"v"`
	At    time.Time `json:"at"`
	Name  string    `json:"name,omitempty"`
	Error string    `json:"error,omitempty"`
}

type panelBackup struct {
	mu      sync.Mutex
	cfg     *panelBackupConfig // nil 表示没打开
	last    *panelBackupLast
	running bool
}

// next 是 after 之后第一次该备份的时间。
func (c *panelBackupConfig) next(after time.Time) (time.Time, error) {
	at, err := time.Parse("15:04", c.At)
	if err != nil {
		return time.Time{}, errors.New("时间要写成 HH:MM")
	}
	loc, err := time.LoadLocation(c.TZ)
	if err != nil {
		return time.Time{}, errors.New("不认识这个时区")
	}
	spec, err := cron.Parse(fmt.Sprintf("%d %d * * *", at.Minute(), at.Hour()))
	if err != nil {
		return time.Time{}, err
	}
	return spec.Next(after.In(loc)), nil
}

func (s *Server) loadPanelBackup() {
	s.panelBackup = &panelBackup{}
	if s.DB == nil {
		return
	}
	var v string
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", panelBackupKey).Scan(&v) == nil {
		c := &panelBackupConfig{}
		if json.Unmarshal([]byte(v), c) == nil && c.V == 1 {
			s.panelBackup.cfg = c
		}
	}
	if s.DB.QueryRow("SELECT value FROM settings WHERE key = ?", panelbackup.LastKey).Scan(&v) == nil {
		l := &panelBackupLast{}
		if json.Unmarshal([]byte(v), l) == nil && l.V == 1 {
			s.panelBackup.last = l
		}
	}
}

// RunPanelBackup 是自动备份的后台循环：到点做一次；面板停着时错过的，启动后补做一次。没打开时什么也不做。
func (s *Server) RunPanelBackup(ctx context.Context) {
	t := time.NewTimer(panelBackupFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.panelBackupDue(time.Now()) {
			if keep, ok := s.panelBackupBegin(); ok {
				s.panelBackupRun(ctx, keep, "", true)
			}
		}
		t.Reset(panelBackupEvery)
	}
}

func (s *Server) panelBackupDue(now time.Time) bool {
	p := s.panelBackup
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cfg == nil || p.running {
		return false
	}
	from := p.cfg.SetAt
	if p.last != nil && p.last.At.After(from) {
		from = p.last.At
	}
	next, err := p.cfg.next(from)
	return err == nil && !next.IsZero() && !next.After(now)
}

// panelBackupBegin 占住“正在备份”（同一时间只有一个），返回要留几份。
func (s *Server) panelBackupBegin() (keep int, ok bool) {
	s.panelBackup.mu.Lock()
	defer s.panelBackup.mu.Unlock()
	if s.panelBackup.cfg == nil || s.panelBackup.running {
		return 0, false
	}
	s.panelBackup.running = true
	return s.panelBackup.cfg.Keep, true
}

func (s *Server) panelBackupSaveLast(l panelBackupLast) {
	l.V = 1
	s.panelBackup.mu.Lock()
	s.panelBackup.last = &l
	s.panelBackup.mu.Unlock()
	b, _ := json.Marshal(l)
	if err := s.saveSetting(panelbackup.LastKey, string(b)); err != nil {
		s.Log.Warn("保存面板备份的结果失败", "err", err)
	}
}

// panelBackupRun 做一次备份。调用前要先 panelBackupBegin。actor 为空表示到点自动做的；这时失败才发通知。
func (s *Server) panelBackupRun(ctx context.Context, keep int, actor string, scheduled bool) {
	p := s.panelBackup
	defer func() {
		p.mu.Lock()
		p.running = false
		p.mu.Unlock()
	}()
	start := time.Now()
	last := panelBackupLast{At: start, Name: panelbackup.FileName(start, true)}
	interrupted := last
	interrupted.Error = "面板在备份途中停掉了，没有做完"
	s.panelBackupSaveLast(interrupted)
	entry := "web"
	if scheduled {
		entry = "schedule"
	}
	res, err := s.panelBackupWrite(ctx, last.Name, actor, entry)
	if ctx.Err() != nil && err != nil {
		return // 面板正在停：保留“没有做完”
	}
	if err == nil {
		_, err = panelbackup.Prune(s.DataDir, keep)
		if err != nil {
			err = fmt.Errorf("备份做好了，但删除多出来的旧备份失败：%w", err)
		}
	}
	if err != nil {
		last.Error = err.Error()
		s.Log.Error("面板自动备份失败", "err", err)
		s.Kernel.Audit().Append(ctx, audit.Entry{Type: "backup.failed", Actor: actor, Entry: entry, Message: "面板备份失败：" + err.Error(), Detail: map[string]any{"file": last.Name}})
		if scheduled && s.Notify != nil {
			s.Notify.PanelBackupFailed(err.Error())
		}
	} else {
		s.Log.Info("已备份面板的数据", "file", last.Name, "bytes", res.Size, "took", time.Since(start).Round(time.Millisecond))
	}
	s.panelBackupSaveLast(last)
}

func (s *Server) panelBackupWrite(ctx context.Context, name, actor, entry string) (panelbackup.Result, error) {
	pass, err := s.Secrets.Get(panelBackupSecret)
	if err != nil {
		return panelbackup.Result{}, fmt.Errorf("读不到备份的口令：%w", err)
	}
	defer clear(pass)
	if s.Self != nil {
		if st := s.Self(); st.DiskTotal > 0 {
			free, need := int64(st.DiskTotal-st.DiskUsed), 2*panelbackup.Estimate(s.DataDir)+panelBackupMargin
			if free < need {
				return panelbackup.Result{}, fmt.Errorf("磁盘空间不够：备份要留出 %d MB，只剩 %d MB", need>>20, free>>20)
			}
		}
	}
	// 先写审计再动手，和命令行一样：备份里有主密钥，什么时候做过备份要留痕。
	if _, err := s.Kernel.Audit().Append(ctx, audit.Entry{Type: "backup.created", Actor: actor, Entry: entry, Message: "备份面板的数据",
		Detail: map[string]any{"file": name, "recordings": true}}); err != nil {
		return panelbackup.Result{}, fmt.Errorf("写审计失败，没有备份：%w", err)
	}
	return panelbackup.Write(ctx, panelbackup.Options{DataDir: s.DataDir, Target: filepath.Join(s.DataDir, panelbackup.DirName, name), Passphrase: pass, Version: s.Version, Recordings: true})
}

// ---------- 接口 ----------

type panelBackupView struct {
	Enabled bool               `json:"enabled"`
	At      string             `json:"at,omitempty"`
	TZ      string             `json:"tz,omitempty"`
	Keep    int                `json:"keep,omitempty"`
	Next    string             `json:"next,omitempty"`
	Running bool               `json:"running"`
	Last    *panelBackupLast   `json:"last,omitempty"`
	Dir     string             `json:"dir"`
	NoKey   bool               `json:"noKey"` // 主密钥是用环境变量直接给的，备份里没有
	Usable  bool               `json:"usable"`
	Files   []panelbackup.Item `json:"files"`
}

func (s *Server) panelBackupStatus(w http.ResponseWriter) {
	files, err := panelbackup.List(s.DataDir)
	if err != nil {
		writeErr(w, 500, "读不出已有的备份")
		return
	}
	dir, err := filepath.Abs(filepath.Join(s.DataDir, panelbackup.DirName))
	if err != nil {
		dir = filepath.Join(s.DataDir, panelbackup.DirName)
	}
	p := s.panelBackup
	p.mu.Lock()
	defer p.mu.Unlock()
	v := panelBackupView{Running: p.running, Last: p.last, Dir: dir, NoKey: !panelbackup.HasMasterKey(s.DataDir), Usable: s.Secrets.Available(), Files: files}
	if p.running {
		v.Last = nil
	}
	if c := p.cfg; c != nil {
		v.Enabled, v.At, v.TZ, v.Keep = true, c.At, c.TZ, c.Keep
		if n, err := c.next(time.Now()); err == nil && !n.IsZero() {
			v.Next = n.UTC().Format(time.RFC3339)
		}
	}
	writeJSON(w, 200, v)
}

func (s *Server) panelBackupGet(w http.ResponseWriter, r *http.Request) {
	if ownerOnly(w, r) {
		s.panelBackupStatus(w)
	}
}

type panelBackupBody struct {
	Enabled    bool   `json:"enabled"`
	At         string `json:"at"`
	TZ         string `json:"tz"`
	Keep       int    `json:"keep"`
	Passphrase string `json:"passphrase"` // 空表示不改
}

func (s *Server) panelBackupPut(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	var in panelBackupBody
	if !readJSON(w, r, &in) {
		return
	}
	p := s.panelBackup
	p.mu.Lock()
	old := p.cfg
	p.mu.Unlock()
	if !in.Enabled {
		if old != nil {
			if err := s.auditErr(r, audit.Entry{Type: "backup.panel.set", Message: "关闭面板自动备份，删除存着的口令"}); err != nil {
				writeErr(w, 500, "写审计失败，没有修改")
				return
			}
			// 先关再删口令：删口令失败时最多是多留了一份没人用的口令，下次打开会被盖掉。
			if _, err := s.DB.Exec("DELETE FROM settings WHERE key = ?", panelBackupKey); err != nil {
				writeErr(w, 500, "保存失败")
				return
			}
			p.mu.Lock()
			p.cfg = nil
			p.mu.Unlock()
			if err := s.Secrets.Delete(panelBackupSecret); err != nil {
				s.Log.Error("删除面板备份的口令失败", "err", err)
				writeErr(w, 500, "已经关闭，但存着的口令没有删掉")
				return
			}
		}
		s.panelBackupStatus(w)
		return
	}
	sess := sessionOf(r)
	next := panelBackupConfig{V: 1, At: in.At, TZ: in.TZ, Keep: in.Keep, SetBy: sess.User.Name, SetAt: time.Now().UTC()}
	if _, err := next.next(time.Now()); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Keep < 1 || in.Keep > panelBackupMaxKeep {
		writeErr(w, 400, "保留的份数要在 1 到 60 之间")
		return
	}
	switch {
	case !s.Secrets.Available():
		writeErr(w, 400, "没有配置主密钥，存不了口令")
		return
	case in.Passphrase == "" && old == nil:
		writeErr(w, 400, "要先设一个口令")
		return
	case in.Passphrase != "" && utf8.RuneCountInString(in.Passphrase) < panelBackupMinPass:
		writeErr(w, 400, "口令至少要 12 个字符")
		return
	case len(in.Passphrase) > 1024:
		writeErr(w, 400, "口令太长")
		return
	}
	msg := fmt.Sprintf("面板自动备份：每天 %s（%s），留 %d 份", next.At, next.TZ, next.Keep)
	if err := s.auditErr(r, audit.Entry{Type: "backup.panel.set", Message: msg, Detail: map[string]any{"at": next.At, "tz": next.TZ, "keep": next.Keep, "passphrase": in.Passphrase != ""}}); err != nil {
		writeErr(w, 500, "写审计失败，没有修改")
		return
	}
	if in.Passphrase != "" {
		if err := s.Secrets.Put(panelBackupSecret, []byte(in.Passphrase)); err != nil {
			writeErr(w, 500, "口令没有保存成功")
			return
		}
	}
	b, _ := json.Marshal(next)
	if err := s.saveSetting(panelBackupKey, string(b)); err != nil {
		writeErr(w, 500, "保存失败")
		return
	}
	p.mu.Lock()
	p.cfg = &next
	p.mu.Unlock()
	// 份数改小了：多出来的现在就删，不等下一次备份。页面上保存之前已经写明要删几份。
	extra, err := panelbackup.Extra(s.DataDir, next.Keep)
	if err != nil {
		writeErr(w, 500, "设置已保存，但读不出已有的备份")
		return
	}
	if len(extra) > 0 {
		names := make([]string, len(extra))
		for i, it := range extra {
			names[i] = it.Name
		}
		if err := s.auditErr(r, audit.Entry{Type: "backup.panel.deleted", Message: fmt.Sprintf("删除面板更早的 %d 份自动备份，只留最近 %d 份", len(extra), next.Keep),
			Detail: map[string]any{"files": names}}); err != nil {
			writeErr(w, 500, "设置已保存，但写审计失败，旧备份没有删")
			return
		}
		if _, err := panelbackup.Prune(s.DataDir, next.Keep); err != nil {
			s.Log.Error("删除面板的旧备份失败", "err", err)
			writeErr(w, 500, "设置已保存，但旧备份没有删掉：面板写不了备份目录")
			return
		}
	}
	s.panelBackupStatus(w)
}

// panelBackupDelete 删掉一份面板的备份，命令行做的也能删。删了就少一条退路，所以和改设置一样要当场验证身份、先写审计。
func (s *Server) panelBackupDelete(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) || !s.requireVerified(w, r) {
		return
	}
	it, ok, err := panelbackup.Find(s.DataDir, r.PathValue("name"))
	if err != nil {
		writeErr(w, 500, "读不出已有的备份")
		return
	}
	if !ok {
		writeErr(w, 404, "没有这份备份，可能已经删掉了")
		return
	}
	if !s.mustAudit(w, r, "backup.panel.deleted", "删除面板的备份："+it.Name, map[string]any{"file": it.Name, "bytes": it.Bytes}) {
		return
	}
	if err := panelbackup.Remove(s.DataDir, it); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.Log.Error("删除面板的备份失败", "file", it.Name, "err", err)
		writeErr(w, 500, "没有删掉：面板写不了备份目录")
		return
	}
	s.panelBackupStatus(w)
}

// panelBackupNow 马上备份一次。备份可能要几分钟，所以在后台做，页面轮询状态。
func (s *Server) panelBackupNow(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	keep, ok := s.panelBackupBegin()
	if !ok {
		writeErr(w, 409, "没有打开自动备份，或者正在备份")
		return
	}
	go s.panelBackupRun(context.WithoutCancel(r.Context()), keep, sessionOf(r).User.Name, false)
	s.panelBackupStatus(w)
}
