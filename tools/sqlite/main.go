// 开发和构建时使用。普通构建只接受仓库锁定的源码，检查更新不会修改版本。
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha3"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const pinFile = "tools/sqlite/version.txt"
const maxZip = 16 << 20

type release struct {
	line, version, path, digest string
	size                        int
}

var product = regexp.MustCompile(`(?m)^PRODUCT,(3\.[0-9]{1,2}\.[0-9]{1,2}),([0-9]{4}/sqlite-amalgamation-([0-9]{7})\.zip),([0-9]{1,8}),([0-9a-f]{64})\r?$`)

// SQLite 下载文件名的七位编号按版本递增，如 3.55.0 对应 3550000。
func (v release) code() string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(v.path), "sqlite-amalgamation-"), ".zip")
}

func parse(b []byte) (release, error) {
	m := product.FindAllStringSubmatch(string(b), -1)
	if len(m) != 1 {
		return release{}, errors.New("没有找到唯一的 SQLite 正式版源码记录")
	}
	row := m[0]
	size, _ := strconv.Atoi(row[4])
	var minor, patch int
	fmt.Sscanf(row[1], "3.%d.%d", &minor, &patch)
	if size < 1 || size > maxZip || row[3] != fmt.Sprintf("3%02d%02d00", minor, patch) {
		return release{}, errors.New("SQLite 源码版本或长度无效")
	}
	return release{strings.TrimSpace(row[0]), row[1], row[2], row[5], size}, nil
}

func read(r io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if len(data) > limit {
		return nil, errors.New("SQLite 文件过大")
	}
	return data, err
}

func download(path string, limit int) ([]byte, error) {
	client := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	var last error
	for _, base := range []string{"https://sqlite.org/", "https://www.sqlite.org/"} {
		resp, err := client.Get(base + path)
		if err != nil {
			last = err
			continue
		}
		data, err := read(resp.Body, limit)
		resp.Body.Close()
		if err == nil && resp.StatusCode == http.StatusOK {
			return data, nil
		}
		last = err
		if last == nil {
			last = fmt.Errorf("下载 SQLite %s 失败（%s）", path, resp.Status)
		}
	}
	return nil, last
}

// 不展开压缩包的目录结构，只取编译需要的两个文件。
func (v release) source(b []byte) (map[string][]byte, error) {
	if len(b) != v.size || fmt.Sprintf("%x", sha3.Sum256(b)) != v.digest {
		return nil, errors.New("SQLite 源码包长度或 SHA3-256 不匹配")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	src := make(map[string][]byte)
	for _, name := range []string{"sqlite3.c", "sqlite3.h"} {
		f, err := z.Open(strings.TrimSuffix(filepath.Base(v.path), ".zip") + "/" + name)
		if err != nil {
			return nil, err
		}
		data, err := read(f, 32<<20)
		f.Close()
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(data, []byte("#define SQLITE_VERSION        \""+v.version+"\"")) {
			return nil, fmt.Errorf("%s 的 SQLite 版本与记录不一致", name)
		}
		src[name] = data
	}
	return src, nil
}

func (v release) fetch(archive string) (map[string][]byte, error) {
	var b []byte
	var err error
	if archive == "" {
		b, err = download(v.path, v.size)
	} else {
		f, e := os.Open(archive)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b, err = read(f, v.size)
	}
	if err != nil {
		return nil, err
	}
	return v.source(b)
}

func run() error {
	check := flag.Bool("check", false, "比对 SQLite 官网当前版本，有更新时返回非零")
	update := flag.Bool("update", false, "校验官网新版本并更新锁定文件")
	out := flag.String("out", "", "写出已校验的官方 C 源码到构建目录")
	flag.Parse()
	if flag.NArg() != 0 || *check && *update || (*check || *update) && *out != "" {
		return errors.New("只选用 -check、-update、-out 中的一种")
	}
	b, err := os.ReadFile(pinFile)
	if err != nil {
		return err
	}
	cur, err := parse(b)
	if err != nil {
		return err
	}
	if *out != "" {
		src, err := cur.fetch(os.Getenv("SQLITE_ARCHIVE"))
		if err != nil {
			return err
		}
		if err = os.MkdirAll(*out, 0755); err != nil {
			return err
		}
		for name, data := range src {
			if err = os.WriteFile(filepath.Join(*out, name), data, 0644); err != nil {
				return err
			}
		}
	} else if *check || *update {
		page, err := download("download.html", 1<<20)
		if err != nil {
			return err
		}
		next, err := parse(page)
		if err != nil {
			return err
		}
		if next != cur {
			if next.code() <= cur.code() {
				return errors.New("SQLite 版本倒退或同版本的源码记录变化，请人工核对")
			}
			if *check {
				return fmt.Errorf("SQLite %s 可更新到 %s，请运行 go run ./tools/sqlite -update 并复测", cur.version, next.version)
			}
			if _, err = next.fetch(""); err != nil {
				return err
			}
			if err = os.WriteFile(pinFile, []byte(next.line+"\n"), 0644); err != nil {
				return err
			}
			cur = next
		}
	}
	fmt.Println(cur.version)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
