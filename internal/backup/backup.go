// Package backup 把面板自己的数据打成一个用口令加密的备份文件，以及从它恢复。
//
// 备份里有：数据库的一致快照、主密钥、审计的文件副本和归档、终端录像、改文件前留的副本、还没改掉的初始密码。
// 有了主密钥，备份文件加上口令就等于全部主机凭据，所以整个文件用口令加密（Argon2id 派生密钥，AES-256-GCM 分块）：
// 口令不存在任何地方，丢了就恢复不了。上传暂存和更新暂存是临时文件，不备份。
//
// 文件格式（版本 1）：
//
//	"HTBK" 0x01 | 16 字节盐 | 4 字节随机数前缀 | 若干块
//	每块：4 字节密文长度（大端）| 密文。随机数是“前缀 + 8 字节块序号”，附加数据是“文件头 5 字节 + 是否最后一块”。
//
// 最后一块带着标记，所以被截断的文件读得出来；口令不对时第一块就解不开。明文是 gzip 压缩的 tar，最后一项是清单
// manifest.json（格式版本、程序版本、数据库结构版本、每个文件的大小和 SHA-256）。
package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	// Format 是备份文件的格式版本。
	Format = 1
	// MinPassphrase 是口令的最短长度（字符）。
	MinPassphrase = 10

	chunkSize    = 64 << 10
	maxChunk     = chunkSize + 16
	manifestName = "manifest.json"
)

var magic = []byte{'H', 'T', 'B', 'K', Format}

// ErrPassphrase 表示口令不对，或者文件不是完整的备份。两者从密文上分不出来。
var ErrPassphrase = errors.New("口令不对，或者备份文件已经损坏")

// File 是备份里的一个文件。
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest 是备份的清单。
type Manifest struct {
	Format    int    `json:"format"`
	Version   string `json:"version"` // 做备份的 Hostower 版本
	Schema    int    `json:"schema"`  // 数据库结构版本
	CreatedAt string `json:"createdAt"`
	Files     []File `json:"files"`
}

// Source 是要备份的一项：Name 是它在备份里的名字，Path 是磁盘上的文件或目录。不存在的跳过。
type Source struct {
	Name string
	Path string
}

func deriveKey(passphrase, salt []byte) []byte {
	return argon2.IDKey(passphrase, salt, 3, 64<<10, 4, 32)
}

func newAEAD(passphrase, salt []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(deriveKey(passphrase, salt))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// ---------- 加密的分块流 ----------

type sealer struct {
	w      io.Writer
	aead   cipher.AEAD
	prefix []byte
	n      uint64
	buf    []byte
}

func (s *sealer) flush(final bool) error {
	nonce := make([]byte, 12)
	copy(nonce, s.prefix)
	binary.BigEndian.PutUint64(nonce[4:], s.n)
	s.n++
	flag := byte(0)
	if final {
		flag = 1
	}
	ct := s.aead.Seal(nil, nonce, s.buf, append(append([]byte{}, magic...), flag))
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(ct)))
	if _, err := s.w.Write(n[:]); err != nil {
		return err
	}
	_, err := s.w.Write(ct)
	s.buf = s.buf[:0]
	return err
}

func (s *sealer) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		n := min(chunkSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p = p[n:]
		if len(s.buf) == chunkSize {
			if err := s.flush(false); err != nil {
				return 0, err
			}
		}
	}
	return total, nil
}

func (s *sealer) Close() error { return s.flush(true) }

type opener struct {
	r      io.Reader
	aead   cipher.AEAD
	prefix []byte
	n      uint64
	buf    []byte
	done   bool
}

func (o *opener) Read(p []byte) (int, error) {
	for len(o.buf) == 0 {
		if o.done {
			return 0, io.EOF
		}
		var n [4]byte
		if _, err := io.ReadFull(o.r, n[:]); err != nil {
			return 0, ErrPassphrase // 没读到“最后一块”就结束了：文件被截断
		}
		size := binary.BigEndian.Uint32(n[:])
		if size < 16 || size > maxChunk {
			return 0, ErrPassphrase
		}
		ct := make([]byte, size)
		if _, err := io.ReadFull(o.r, ct); err != nil {
			return 0, ErrPassphrase
		}
		nonce := make([]byte, 12)
		copy(nonce, o.prefix)
		binary.BigEndian.PutUint64(nonce[4:], o.n)
		o.n++
		pt, err := o.aead.Open(nil, nonce, ct, append(append([]byte{}, magic...), 0))
		if err != nil {
			if pt, err = o.aead.Open(nil, nonce, ct, append(append([]byte{}, magic...), 1)); err != nil {
				return 0, ErrPassphrase
			}
			o.done = true
		}
		o.buf = pt
	}
	n := copy(p, o.buf)
	o.buf = o.buf[n:]
	return n, nil
}

// ---------- 备份 ----------

// Create 把 sources 打包、加密后写到 w。version 和 schema 记进清单。
func Create(w io.Writer, passphrase []byte, version string, schema int, sources []Source) (*Manifest, error) {
	salt, prefix := make([]byte, 16), make([]byte, 4)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(prefix); err != nil {
		return nil, err
	}
	aead, err := newAEAD(passphrase, salt)
	if err != nil {
		return nil, err
	}
	for _, b := range [][]byte{magic, salt, prefix} {
		if _, err := w.Write(b); err != nil {
			return nil, err
		}
	}
	enc := &sealer{w: w, aead: aead, prefix: prefix}
	gz := gzip.NewWriter(enc)
	tw := tar.NewWriter(gz)
	m := &Manifest{Format: Format, Version: version, Schema: schema, CreatedAt: time.Now().UTC().Format(time.RFC3339), Files: []File{}}
	for _, src := range sources {
		if err := addSource(tw, m, src); err != nil {
			return nil, err
		}
	}
	body, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(body)), ModTime: time.Now()}); err != nil {
		return nil, err
	}
	if _, err := tw.Write(body); err != nil {
		return nil, err
	}
	for _, c := range []io.Closer{tw, gz, enc} {
		if err := c.Close(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func addSource(tw *tar.Writer, m *Manifest, src Source) error {
	info, err := os.Stat(src.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return addFile(tw, m, src.Name, src.Path, info)
	}
	return filepath.WalkDir(src.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil // 目录本身不用记；链接和设备不备份
		}
		rel, err := filepath.Rel(src.Path, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return addFile(tw, m, path.Join(src.Name, filepath.ToSlash(rel)), p, info)
	})
}

func addFile(tw *tar.Writer, m *Manifest, name, p string, info fs.FileInfo) error {
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // 列目录之后被清理掉了（过期的录像之类）
	}
	if err != nil {
		return err
	}
	defer f.Close()
	// 文件可能还在被追加（审计副本）：以这一刻的大小为准，只读这么多。
	size := info.Size()
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: info.ModTime()}); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(tw, h), f, size); err != nil {
		return fmt.Errorf("读取 %s：%w", p, err)
	}
	m.Files = append(m.Files, File{Name: name, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
	return nil
}

// ---------- 恢复 ----------

// Extract 解密备份，把里面的文件写到 dir（必须是空的新目录），核对清单后返回它。
// allowed 报告一个名字能不能出现在备份里：备份虽然有口令保护，名字仍然只按白名单接受，不会写到 dir 之外。
func Extract(r io.Reader, passphrase []byte, dir string, allowed func(name string) bool) (*Manifest, error) {
	return read(r, passphrase, allowed, func(name string) (io.WriteCloser, error) {
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return nil, err
		}
		return os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	})
}

// Verify 和 Extract 一样把备份从头到尾解开、核对清单，但不写出任何文件。
func Verify(r io.Reader, passphrase []byte, allowed func(name string) bool) (*Manifest, error) {
	return read(r, passphrase, allowed, func(string) (io.WriteCloser, error) { return discard{io.Discard}, nil })
}

type discard struct{ io.Writer }

func (discard) Close() error { return nil }

func read(r io.Reader, passphrase []byte, allowed func(name string) bool, create func(name string) (io.WriteCloser, error)) (*Manifest, error) {
	head := make([]byte, len(magic)+16+4)
	if _, err := io.ReadFull(r, head); err != nil || !bytes.Equal(head[:4], magic[:4]) {
		return nil, errors.New("这不是 Hostower 的备份文件")
	}
	if head[4] != Format {
		return nil, fmt.Errorf("备份文件的格式版本是 %d，这个程序只认识 %d：请用更新的版本恢复", head[4], Format)
	}
	aead, err := newAEAD(passphrase, head[5:21])
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(&opener{r: r, aead: aead, prefix: head[21:25]})
	if err != nil {
		if errors.Is(err, ErrPassphrase) {
			return nil, err
		}
		return nil, ErrPassphrase
	}
	tr := tar.NewReader(gz)
	got := map[string]File{}
	var m *Manifest
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, unwrap(err)
		}
		if hdr.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("备份里有不认识的条目 %q", hdr.Name)
		}
		if hdr.Name == manifestName {
			body, err := io.ReadAll(io.LimitReader(tr, 16<<20))
			if err != nil {
				return nil, unwrap(err)
			}
			m = &Manifest{}
			if err := json.Unmarshal(body, m); err != nil {
				return nil, errors.New("备份的清单读不懂")
			}
			continue
		}
		name := path.Clean(hdr.Name)
		if name != hdr.Name || path.IsAbs(name) || strings.HasPrefix(name, "..") || strings.Contains(name, `\`) || !allowed(name) {
			return nil, fmt.Errorf("备份里有不该出现的文件 %q", hdr.Name)
		}
		f, err := create(name)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), tr)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, unwrap(err)
		}
		got[name] = File{Name: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}
	}
	// 读到底：最后一块的标记在这里才核对得到。
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return nil, unwrap(err)
	}
	if m == nil {
		return nil, errors.New("备份里没有清单")
	}
	if m.Format != Format {
		return nil, fmt.Errorf("备份清单的格式版本是 %d，这个程序只认识 %d", m.Format, Format)
	}
	if len(m.Files) != len(got) {
		return nil, errors.New("备份里的文件和清单对不上")
	}
	for _, f := range m.Files {
		if got[f.Name] != f {
			return nil, fmt.Errorf("备份里的 %s 和清单对不上", f.Name)
		}
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Name < m.Files[j].Name })
	return m, nil
}

func unwrap(err error) error {
	if errors.Is(err, ErrPassphrase) {
		return ErrPassphrase
	}
	return fmt.Errorf("备份文件读不完整：%w", err)
}
