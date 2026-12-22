package kernel

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type chunks struct{ parts [][]byte }

func (c *chunks) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.parts[0])
	c.parts = c.parts[1:]
	return n, nil
}
func (*chunks) Write(p []byte) (int, error) { return len(p), nil }
func (*chunks) Resize(int, int) error       { return nil }
func (*chunks) Close() error                { return nil }

func TestRecordingKeepsSplitCharacters(t *testing.T) {
	text := "磁盘 ok 🚀 完成\xff尾巴"
	// 每次只来一个字节：每个汉字都会被拆开。
	var parts [][]byte
	for i := range len(text) {
		parts = append(parts, []byte{text[i]})
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "a.cast"))
	if err != nil {
		t.Fatal(err)
	}
	s := &TerminalSession{sh: &chunks{parts}, file: f, start: time.Now()}
	buf := make([]byte, 64)
	for {
		if _, err := s.Read(buf); err != nil {
			break
		}
	}
	s.Resize(132, 40)
	f.Close()
	raw, _ := os.ReadFile(f.Name())
	var got strings.Builder
	size := ""
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var ev []any
		if err := json.Unmarshal([]byte(line), &ev); err != nil || len(ev) != 3 {
			t.Fatalf("录像的一行不对：%q %v", line, err)
		}
		if ev[1] == "r" {
			size = ev[2].(string)
			continue
		}
		got.WriteString(ev[2].(string))
	}
	if want := strings.ReplaceAll(text, "\xff", "\ufffd"); got.String() != want {
		t.Fatalf("录像里的文字不对：%q，应是 %q", got.String(), want)
	}
	if size != "132x40" {
		t.Fatalf("调整大小没有记进录像：%q", size)
	}
}

func TestRecordingFailureEndsSession(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "a.cast"))
	if err != nil {
		t.Fatal(err)
	}
	f.Close() // 写不进去
	s := &TerminalSession{sh: &chunks{[][]byte{[]byte("secret")}}, file: f, start: time.Now()}
	if n, err := s.Read(make([]byte, 64)); n != 6 || !errors.Is(err, ErrRecording) {
		t.Fatalf("录像写不进去时应结束会话：%d %v", n, err)
	}
}
