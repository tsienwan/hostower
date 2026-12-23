package gateway

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 群的名字。几个助手一起聊过就是一个群，没起名时页面写成员的名字；和同一群人的几个会话是几个话题，共用一个群名。
// 只是显示用的：按“成员是谁”记在各自的账号下，不进请求和审计，也不影响谁能回答。

const maxGroupName = 40

// groupKey 是一个群的编号：成员的 peerKey 排好序连起来，和页面上的写法一样。
func groupKey(list []chatPeer) string {
	keys := make([]string, len(list))
	for i, p := range list {
		keys[i] = p.key()
	}
	slices.Sort(keys)
	return strings.Join(keys, "+")
}

// chatGroups 是一个人起过的群名：群的编号 → 名字。
func (s *Server) chatGroups(user string) (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT members, name FROM chat_groups WHERE user = ?`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, name string
		if err := rows.Scan(&k, &name); err != nil {
			return nil, err
		}
		out[k] = name
	}
	return out, rows.Err()
}

// agentGroupName 给群起名或改名，网页和会话入口共用；名字留空就回到写成员的名字。
func (s *Server) agentGroupName(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Peers []chatPeer `json:"peers"`
		Name  string     `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if utf8.RuneCountInString(in.Name) > maxGroupName {
		writeErr(w, 400, "群名最长 "+strconv.Itoa(maxGroupName)+" 个字")
		return
	}
	if len(in.Peers) < 2 {
		writeErr(w, 400, "群里至少要有两个助手")
		return
	}
	if err := s.chatPeers(in.Peers, false); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	user, key := chatActor(r).ID, groupKey(in.Peers)
	var err error
	if in.Name == "" {
		_, err = s.DB.Exec(`DELETE FROM chat_groups WHERE user = ? AND members = ?`, user, key)
	} else {
		_, err = s.DB.Exec(`INSERT INTO chat_groups (user, members, name) VALUES (?, ?, ?) ON CONFLICT (user, members) DO UPDATE SET name = excluded.name`, user, key, in.Name)
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"name": in.Name})
}

// dropGroupName 在一个群的最后一个话题删掉以后，把群名也去掉：以后再拉同一群人是个新群。
func (s *Server) dropGroupName(user string, peers []chatPeer) {
	if len(peers) < 2 {
		return
	}
	list, err := s.chatBriefs(user)
	if err != nil || slices.ContainsFunc(list, func(b chatBrief) bool { return groupKey(b.Peers) == groupKey(peers) }) {
		return
	}
	s.DB.Exec(`DELETE FROM chat_groups WHERE user = ? AND members = ?`, user, groupKey(peers))
}
