package executor

import (
	"archive/tar"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"path"
	"strings"
	"unicode"
)

// 模拟助手生成的文件：让它截图或者写报告时，在模拟主机上真的放一张图片和几份文档，页面上能看到、能点开。

// simAskFiles 看这次是不是要助手交出文件；是的话把文件放进 files，返回回复。
func simAskFiles(ask string, files map[string][]byte) []string {
	low := strings.ToLower(ask)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	zh := strings.IndexFunc(ask, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
	switch {
	case has("截图", "截个图", "screenshot"):
		files["/tmp/home-page.png"] = simPNG()
		if zh {
			return []string{"打开了首页，加载正常，标题和导航都在。", "", "截图保存在 `/tmp/home-page.png`，1280×800。"}
		}
		return []string{"The home page opens fine; the title and navigation are there.", "", "Screenshot saved to `/tmp/home-page.png`, 1280×800."}
	case has("报告", "report"):
		files["/tmp/report/weekly.pdf"] = simPDF("Weekly report", "Load average 0.42", "Disk usage 41%")
		files["/tmp/report/disk.csv"] = []byte("host,used,free\nweb-1,41%,118G\nweb-2,87%,26G\n")
		files["/tmp/report/summary.md"] = []byte("# 本周小结\n\n- 负载平稳\n- `web-2` 的 `/var` 要清理\n")
		if zh {
			return []string{"报告写好了：", "", "- 完整报告：/tmp/report/weekly.pdf", "- 磁盘明细：/tmp/report/disk.csv", "- 小结：/tmp/report/summary.md"}
		}
		return []string{"The report is ready:", "", "- Full report: /tmp/report/weekly.pdf", "- Disk details: /tmp/report/disk.csv", "- Summary: /tmp/report/summary.md"}
	}
	return nil
}

// simPNG 画一张像网页的图。
func simPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
	}
	fill(0, 0, 1280, 800, color.RGBA{250, 250, 252, 255})
	fill(0, 0, 1280, 64, color.RGBA{24, 32, 56, 255})
	fill(40, 22, 180, 42, color.RGBA{120, 170, 255, 255})
	for i := 0; i < 3; i++ {
		fill(900+i*110, 26, 980+i*110, 38, color.RGBA{150, 160, 190, 255})
		fill(80+i*380, 420, 420+i*380, 680, color.RGBA{232, 238, 250, 255})
		fill(110+i*380, 450, 300+i*380, 466, color.RGBA{60, 80, 130, 255})
		fill(110+i*380, 490, 390+i*380, 500, color.RGBA{180, 190, 210, 255})
		fill(110+i*380, 514, 350+i*380, 524, color.RGBA{180, 190, 210, 255})
	}
	fill(80, 140, 760, 180, color.RGBA{40, 50, 80, 255})
	fill(80, 206, 620, 220, color.RGBA{160, 170, 190, 255})
	fill(80, 232, 560, 246, color.RGBA{160, 170, 190, 255})
	fill(80, 290, 260, 334, color.RGBA{45, 110, 240, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// simPDF 写一页最简单的 PDF（只有英文字，内置字体不带中文）。
func simPDF(lines ...string) []byte {
	var text strings.Builder
	text.WriteString("BT /F1 24 Tf 72 720 Td 34 TL")
	for _, l := range lines {
		text.WriteString(" (" + l + ") Tj T*")
	}
	text.WriteString(" ET")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", text.Len(), text.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var at []int
	for i, o := range objs {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// simMemory 是模拟智能体的记忆文件，写法和 Hermes 的一样（一条一条用 § 隔开）。
var simMemory = map[string]string{
	"MEMORY.md": "每篇笔记先给三个标题让用户挑，再写正文。\n§\n标签最多 6 个，第一个放“周末去哪儿”。",
	"USER.md":   "有两个孩子，周末喜欢短途自驾。\n§\n说话喜欢短句，不要感叹号。",
}

// simDockerCp 模拟 docker cp 容器:路径 -：把那个文件打成 tar 送到标准输出。认不出这条命令时返回 false。
func simDockerCp(command string, files map[string][]byte, out io.Writer) (int, bool) {
	rest, ok := strings.CutPrefix(command, "docker cp ")
	if !ok {
		return 0, false
	}
	src, ok := strings.CutSuffix(rest, " - 2>/dev/null")
	if !ok {
		return 0, false
	}
	_, p, _ := strings.Cut(strings.Trim(src, "'"), ":")
	data, ok := files[p]
	if m := simMemory[path.Base(p)]; !ok && m != "" && strings.Contains(p, "/profiles/") {
		data, ok = []byte(m), true // 智能体的记忆：每个都有一点，好看到资料库里的样子
	}
	if !ok {
		return 1, true
	}
	tw := tar.NewWriter(out)
	tw.WriteHeader(&tar.Header{Name: path.Base(p), Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(data))})
	tw.Write(data)
	tw.Close()
	return 0, true
}
