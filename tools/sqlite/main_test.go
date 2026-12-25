package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha3"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestReleaseRecord(t *testing.T) {
	data, err := os.ReadFile("version.txt")
	if err != nil {
		t.Fatal(err)
	}
	v, err := parse(data)
	if err != nil || v.line != strings.TrimSpace(string(data)) {
		t.Fatalf("锁定记录不合法 %v", err)
	}
	const prefix = "PRODUCT,3.55.0,2026/sqlite-amalgamation-3550000.zip,123,"
	line := prefix + strings.Repeat("a", 64)
	for _, s := range []string{"", prefix, line + "\n" + line, strings.Replace(line, "3550000", "3540100", 1), strings.Replace(line, "2026/", "../", 1), strings.Replace(line, ",123,", ",99999999,", 1)} {
		if _, err := parse([]byte(s)); err == nil {
			t.Fatal("接受了异常的上游记录")
		}
	}
	r, err := parse([]byte("<!--\n" + line + "\r\n-->"))
	if err != nil || r.version != "3.55.0" || r.code() != "3550000" {
		t.Fatalf("识别上游源码失败 %v", err)
	}
}

func TestVerifiedSource(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"sqlite3.c", "sqlite3.h", "shell.c"} {
		f, err := z.Create("sqlite-amalgamation-3550000/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte("#define SQLITE_VERSION        \"3.55.0\"\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	r := release{path: "2026/sqlite-amalgamation-3550000.zip", version: "3.55.0", size: len(b), digest: fmt.Sprintf("%x", sha3.Sum256(b))}
	if src, err := r.source(b); err != nil || len(src) != 2 || src["sqlite3.c"] == nil || src["sqlite3.h"] == nil {
		t.Fatalf("提取失败 %v", err)
	}
	if _, err := r.source(b[:len(b)-1]); err == nil {
		t.Fatal("未拒绝截断包")
	}
	r.version = "3.55.1"
	if _, err := r.source(b); err == nil {
		t.Fatal("未拒绝错误版本")
	}
	r.version = "3.55.0"
	b[len(b)-1] ^= 1
	if _, err := r.source(b); err == nil {
		t.Fatal("未拒绝摘要错误")
	}
}
