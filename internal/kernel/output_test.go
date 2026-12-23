package kernel_test

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/store"
)

// chunkExec 按给定的几段输出，用来看太长的输出留下了什么。
type chunkExec struct {
	*executor.Sim
	chunks []string
}

func (c *chunkExec) Exec(ctx context.Context, h inventory.Host, command string, out io.Writer) (int, error) {
	for _, s := range c.chunks {
		io.WriteString(out, s)
	}
	return 0, nil
}

// 输出超过上限时保留开头和结尾，中间写明省了多少；没超过的一个字都不少。
func TestLongOutputKeepsHeadAndTail(t *testing.T) {
	const max = 1000
	var lines []string
	for i := range 400 {
		lines = append(lines, fmt.Sprintf("第 %03d 行\n", i))
	}
	all := strings.Join(lines, "")
	for name, c := range map[string]struct {
		chunks []string
		cut    bool
	}{
		"没超过":   {lines[:50], false},
		"正好到上限": {[]string{strings.Repeat("a", max)}, false},
		"多一个字节": {[]string{strings.Repeat("a", max), "b"}, true},
		"一行一行":  {lines, true},
		"一次全来":  {[]string{all}, true},
		"切开了汉字": {[]string{all[:997], all[997:1500], all[1500:]}, true},
	} {
		db, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		inv, _ := inventory.Parse([]byte(testInventory))
		k, err := kernel.New(kernel.Config{DataDir: t.TempDir(), MaxOutput: max}, db, risk.New(), audit.Open(db, nil),
			executor.Registry{"sim": &chunkExec{executor.NewSim(), c.chunks}}, inv)
		if err != nil {
			t.Fatal(err)
		}
		r, err := k.SubmitCommand(context.Background(), owner, cmd("uptime", "web-1"))
		if err != nil {
			t.Fatal(err)
		}
		r = wait(t, k, r.ID)
		tg, want := r.Targets[0], strings.Join(c.chunks, "")
		if tg.Truncated != c.cut || tg.OutputBytes != int64(len(want)) {
			t.Fatalf("%s：truncated=%v bytes=%d", name, tg.Truncated, tg.OutputBytes)
		}
		if !c.cut {
			if tg.Output != want {
				t.Fatalf("%s：输出变了：%q", name, tg.Output)
			}
			db.Close()
			continue
		}
		head, tail, ok := strings.Cut(tg.Output, "\n\n[… ")
		_, tail, ok2 := strings.Cut(tail, " bytes …]\n\n")
		if !ok || !ok2 || !strings.HasPrefix(want, head) || !strings.HasSuffix(want, tail) || strings.ContainsRune(tg.Output, '\uFFFD') {
			t.Fatalf("%s：开头或结尾不对：%q", name, tg.Output)
		}
		if n := len(head) + len(tail); n > max || n < max-8 {
			t.Fatalf("%s：留下了 %d 字节，要接近 %d", name, n, max)
		}
		db.Close()
	}
}
