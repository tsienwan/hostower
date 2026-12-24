package gateway

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 智能体的定时工作：到了时间让它做一件定好的事，结果像它发来的消息一样放进和它的会话里。
//
// 底下就是一个普通的定时任务（schedules.go、kernel/schedule.go）：时间和要它做的事在保存时定死，
// 只有所有者能在网页上当场验证后保存，保存就是预先批准；到点由调度循环提交，照常判级、留痕，内容变了批准就作废。
// 这里多记的只有：是哪个智能体的、让它做什么、结果放进哪个会话。

const maxBotTasks = 20 // 一个智能体最多几件定时工作

// botTaskNote 放在要做的事前面：到点运行时没有人在旁边，要它一次做完。
const botTaskNote = "这是我事先定好、到时间自动开始的工作，我现在不在旁边：不要等我回答，做完直接写出结果。\n\n"

// botTask 是一件定时工作。
type botTask struct {
	scheduleItem
	Task string `json:"task"`
	Chat string `json:"chat,omitempty"` // 结果放在哪个会话；还没运行过是空的
}

// botTaskRow 是 bot_tasks 里的一行。
type botTaskRow struct{ schedule, user, host, profile, task, chat string }

func (s *Server) botTaskRows() (map[string]botTaskRow, error) {
	rows, err := s.DB.Query(`SELECT schedule, user, host, profile, task, chat FROM bot_tasks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]botTaskRow{}
	for rows.Next() {
		var b botTaskRow
		if err := rows.Scan(&b.schedule, &b.user, &b.host, &b.profile, &b.task, &b.chat); err != nil {
			return nil, err
		}
		out[b.schedule] = b
	}
	return out, rows.Err()
}

func (s *Server) botTaskOf(schedule string) (b botTaskRow, ok bool) {
	err := s.DB.QueryRow(`SELECT schedule, user, host, profile, task, chat FROM bot_tasks WHERE schedule = ?`, schedule).
		Scan(&b.schedule, &b.user, &b.host, &b.profile, &b.task, &b.chat)
	return b, err == nil
}

// botGone 说明这件定时工作的智能体已经不在了：到点不再运行。
func (s *Server) botGone(b botTaskRow) bool {
	c, err := s.crewCard(b.host, "hermes", b.profile)
	return err == nil && c == nil
}

// botTaskCommand 是这件工作每次运行的命令。队友的名单按保存时的写进去。
func (s *Server) botTaskCommand(c *agentCard, task string) (string, error) {
	p := c.peer()
	p.timed = true
	id := make([]byte, 4)
	rand.Read(id)
	return agentCommand(p, withTeam(s.teamNote(p, "「"+c.Name+"」", "s-"+hex.EncodeToString(id), nil), botTaskNote+task), false, false, agentTune{})
}

// botTaskName 是这件工作在“定时”里的名字：智能体的名字加要做的事的开头。定时任务的名字最长 120 字节，长了先截前面的名字。
func botTaskName(name, task string) string {
	tail := "：" + clipText(strings.Join(strings.Fields(task), " "), 20)
	for r := []rune(name); len(name)+len(tail) > 120 && len(r) > 0; {
		r = r[:len(r)-1]
		name = string(r) + "…"
	}
	return name + tail
}

// botTaskRan 把刚提交的一次运行放进会话，像它自己发来的一条消息。会话没有了、太长了、上一条还没回复完，就新开一个：
// 会话里只有最后一条能是没回复完的，停止、未读都只看最后一条。
func (s *Server) botTaskRan(b botTaskRow, req *kernel.Request) {
	c, err := s.crewCard(b.host, "hermes", b.profile)
	if err != nil || c == nil {
		return
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	chat, err := s.chatLoad(b.user, b.chat)
	if err != nil && !errors.Is(err, errNoChat) {
		s.Log.Error("定时工作的结果没有放进会话", "err", err)
		return
	}
	now := time.Now().UTC()
	busy := false
	if chat != nil {
		s.settle(chat)
		for _, t := range chat.Turns {
			busy = busy || slices.ContainsFunc(t.Replies, chatReply.open)
		}
	}
	if chat == nil || busy || len(chat.Turns) >= maxChatTurns {
		id := make([]byte, 8)
		rand.Read(id)
		chat = &agentChat{V: 1, ID: "ch-" + hex.EncodeToString(id), Title: promptHead(b.task), Peers: []chatPeer{c.peer()}, At: now}
	}
	chat.Turns = append(chat.Turns, chatTurn{At: now, Text: b.task, Auto: true,
		Replies: []chatReply{replyOf(chatReply{Host: b.host, Kind: "hermes", Profile: b.profile, Request: req.ID}, req)}})
	if err := s.chatSave(b.user, chat); err != nil {
		s.Log.Error("定时工作的结果没有放进会话", "err", err)
		return
	}
	if chat.ID != b.chat {
		s.DB.Exec(`UPDATE bot_tasks SET chat = ? WHERE schedule = ?`, chat.ID, b.schedule)
	}
	s.Kernel.Publish(kernel.Event{Type: "system", Data: map[string]any{"chats": true}})
}

// ---------- 接口 ----------

// botTaskCard 取定时工作的那个智能体。改动还没做完时也能看、能停、能删，所以不用 botOf。
func (s *Server) botTaskCard(w http.ResponseWriter, r *http.Request) *agentCard {
	c, err := s.crewCard(r.PathValue("host"), "hermes", r.PathValue("profile"))
	if err != nil {
		writeErr(w, 500, "读取助手卡片失败")
		return nil
	}
	if c == nil || c.Profile == "" {
		writeErr(w, 404, "没有这个智能体")
		return nil
	}
	return c
}

func (s *Server) botTaskList(w http.ResponseWriter, r *http.Request) {
	c := s.botTaskCard(w, r)
	if c == nil {
		return
	}
	bound, err := s.botTaskRows()
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	runs, err := s.Kernel.ScheduleRuns(r.Context())
	if err != nil {
		writeErr(w, 500, "读取失败")
		return
	}
	out := []botTask{}
	for _, v := range s.Kernel.Schedules() {
		if b, ok := bound[v.ID]; ok && b.host == c.Host && b.profile == c.Profile {
			out = append(out, botTask{scheduleItem: itemOf(v, runs[v.ID]), Task: b.task, Chat: b.chat})
		}
	}
	writeJSON(w, 200, map[string]any{"tasks": out})
}

// botTaskSave 新建（没有 id）或修改一件定时工作。和保存定时任务一样：要当场验证过，保存就是批准。
func (s *Server) botTaskSave(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	c := s.botTaskCard(w, r)
	if c == nil {
		return
	}
	var in struct {
		Task    string `json:"task"`
		Cron    string `json:"cron"`
		TZ      string `json:"tz"`
		Enabled bool   `json:"enabled"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Task = strings.TrimSpace(in.Task)
	if !validPrompt(in.Task) {
		writeErr(w, 400, "要它做什么不能为空，也不能太长")
		return
	}
	if !c.Ready {
		writeErr(w, 409, c.Name+" 还没建好")
		return
	}
	id := r.PathValue("id")
	old, found := s.botTaskOf(id)
	if id != "" && (!found || old.host != c.Host || old.profile != c.Profile) {
		writeErr(w, 404, "没有这件定时工作")
		return
	}
	if id == "" {
		bound, err := s.botTaskRows()
		if err != nil {
			writeErr(w, 500, "读取失败")
			return
		}
		n := 0
		for _, b := range bound {
			if b.host == c.Host && b.profile == c.Profile {
				n++
			}
		}
		if n >= maxBotTasks {
			writeErr(w, 400, "一个智能体最多 20 件定时工作")
			return
		}
	}
	// 要做的事没变就沿用原来的命令：只改名单、停用启用时不用重新批准。命令里的队友名单是存的时候写死的：
	// 名单里有人后来当上了主 Agent，就不能再沿用（见 teamNote），除非是停用它。
	lead := s.crewMainNow()
	stale := func(cmd string) bool {
		return in.Enabled && lead != nil && lead.Profile != "" && lead.Profile != c.Profile && strings.Contains(cmd, "（编号 "+lead.Profile+"）")
	}
	cmd := ""
	for _, v := range s.Kernel.Schedules() {
		if v.ID == id && old.task == in.Task && !stale(v.Command) {
			cmd = v.Command
		}
	}
	if cmd == "" {
		if c.Job.open() {
			writeErr(w, 409, "上一次的改动还没做完，等它结束再改")
			return
		}
		var err error
		if cmd, err = s.botTaskCommand(c, in.Task); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if len(cmd) > 16<<10 {
			writeErr(w, 400, "要它做什么不能为空，也不能太长")
			return
		}
	}
	sess := sessionOf(r)
	verified := s.Auth.Verified(sess)
	v, err := s.Kernel.SaveSchedule(r.Context(), actor(sess), kernel.ScheduleInput{
		ID: id, Name: botTaskName(c.Name, in.Task), Cron: in.Cron, TZ: in.TZ, Hosts: []string{c.Host},
		Command: cmd, Enabled: in.Enabled, Source: agentSource(c.Kind, c.Profile)}, kernel.Proof{Reauthed: verified, DevBypass: verified && sess.Dev})
	if errors.Is(err, kernel.ErrReauth) {
		writeErr(w, http.StatusForbidden, auth.ErrNeedVerify.Error())
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	if _, err := s.DB.Exec(`INSERT INTO bot_tasks (schedule, user, host, profile, task) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(schedule) DO UPDATE SET task = excluded.task`, v.ID, sess.User.ID, c.Host, c.Profile, in.Task); err != nil {
		writeErr(w, 500, "定时任务已经存下，但没记住它是谁的，到“定时”里删掉重建")
		return
	}
	writeJSON(w, 200, botTask{scheduleItem: itemOf(v, nil), Task: in.Task, Chat: old.chat})
}

func (s *Server) botTaskDelete(w http.ResponseWriter, r *http.Request) {
	c := s.botTaskCard(w, r)
	if c == nil {
		return
	}
	if b, ok := s.botTaskOf(r.PathValue("id")); !ok || b.host != c.Host || b.profile != c.Profile {
		writeErr(w, 404, "没有这件定时工作")
		return
	}
	s.deleteSchedule(w, r)
}

// unbindBotTask 在定时任务删掉以后去掉对应的记录。
func (s *Server) unbindBotTask(schedule string) {
	if _, err := s.DB.Exec(`DELETE FROM bot_tasks WHERE schedule = ?`, schedule); err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.Log.Warn("定时工作的记录没有清掉", "err", err)
	}
}
