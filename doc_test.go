package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func parse(t *testing.T, src string) *document {
	t.Helper()
	return parseMarkdown([]byte(src), "")
}

func text(it item) string { return string(utf16.Decode(it.text)) }

func TestInlineStyles(t *testing.T) {
	d := parse(t, "a **b** *c* `d` [e](http://x) ~~f~~")
	if len(d.items) != 1 {
		t.Fatalf("items = %d", len(d.items))
	}
	it := d.items[0]
	if got := text(it); got != "a b c \u2009d\u2009 e f" {
		t.Fatalf("text = %q", got)
	}
	want := map[uint16]bool{stBold: false, stItalic: false, stCode: false, stLink: false, stStrike: false}
	for _, sp := range it.spans {
		for st := range want {
			if sp.style&st != 0 {
				want[st] = true
			}
		}
	}
	for st, ok := range want {
		if !ok {
			t.Errorf("缺少样式 %d", st)
		}
	}
	if len(it.links) != 1 || it.links[0] != "http://x" {
		t.Errorf("links = %v", it.links)
	}
}

func TestSoftBreakBetweenCJK(t *testing.T) {
	d := parse(t, "中文\n换行\nand\nmore")
	if got := text(d.items[0]); got != "中文换行 and more" {
		t.Fatalf("text = %q", got)
	}
}

func TestListsAndTasks(t *testing.T) {
	d := parse(t, "- a\n  - b\n- [x] c\n\n1. one\n2. two\n")
	var markers []uint8
	var depths []uint8
	for _, it := range d.items {
		markers = append(markers, it.marker)
		depths = append(depths, it.depth)
	}
	wantM := []uint8{mDisc, mCircle, mTaskDone, mNumber, mNumber}
	wantD := []uint8{1, 2, 1, 1, 1}
	for i := range wantM {
		if i >= len(markers) || markers[i] != wantM[i] || depths[i] != wantD[i] {
			t.Fatalf("markers = %v depths = %v", markers, depths)
		}
	}
	if d.items[4].num != 2 {
		t.Errorf("第二个序号 = %d", d.items[4].num)
	}
}

func TestCodeChunks(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("```go\n")
	for i := 0; i < codeChunkLines*2+5; i++ {
		sb.WriteString("x := 1 // c\n")
	}
	sb.WriteString("```\n")
	d := parse(t, sb.String())
	if len(d.items) != 3 {
		t.Fatalf("代码块应切成 3 段，实际 %d", len(d.items))
	}
	if d.items[0].edge != 1 || d.items[1].edge != 0 || d.items[2].edge != 2 {
		t.Errorf("edge = %d %d %d", d.items[0].edge, d.items[1].edge, d.items[2].edge)
	}
	total := 0
	for _, it := range d.items {
		total += int(it.lines)
		for _, sp := range it.spans {
			if int(sp.start+sp.n) > len(it.text) {
				t.Fatalf("样式区间越界：%v，文字长 %d", sp, len(it.text))
			}
		}
	}
	if total != codeChunkLines*2+5 {
		t.Errorf("总行数 = %d", total)
	}
}

func TestTableAndAlert(t *testing.T) {
	d := parse(t, "| a | b |\n|:-:|--:|\n| 1 | 2 |\n\n> [!WARNING]\n> 小心\n")
	if d.items[0].kind != kRow || d.items[1].kind != kRow || d.items[0].tbl != d.items[1].tbl {
		t.Fatalf("表格应为两行且共用一个表")
	}
	if len(d.items[0].tbl.rows) != 2 || d.items[0].tbl.rows[1] != &d.items[1] {
		t.Fatalf("表格的行指针不对")
	}
	if d.items[2].kind != kAlertTitle || d.items[2].alert != alWarning || text(d.items[3]) != "小心" {
		t.Fatalf("提示块解析不对：%v %q", d.items[2].kind, text(d.items[3]))
	}
}

func TestAnchors(t *testing.T) {
	d := parse(t, "# Hello World\n\n## 中文 标题\n")
	if d.anchors["hello-world"] != 0 || d.anchors["中文-标题"] != 1 {
		t.Fatalf("anchors = %v", d.anchors)
	}
}

func TestHighlightNoOverlap(t *testing.T) {
	for lang := range langs {
		src := utf16.Encode([]rune("x = \"a\\\"b\" // c\n/* d */ 'e' 123 fn(x) Type @x #y $z <a b=1>\n+ add\n- del\n\"unterminated"))
		end := uint32(0)
		for _, sp := range highlight(src, lang) {
			if sp.start < end || int(sp.start+sp.n) > len(src) {
				t.Fatalf("%s：区间重叠或越界 %v", lang, sp)
			}
			end = sp.start + sp.n
		}
	}
}

// TestParseCorpus 解析 Go 模块缓存里的所有 Markdown 文件，检查不崩溃、
// 样式区间不越界。MDVIEW_CORPUS 可以指定额外的目录。
func TestParseCorpus(t *testing.T) {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "go", "pkg", "mod"))
	}
	if extra := os.Getenv("MDVIEW_CORPUS"); extra != "" {
		roots = append(roots, extra)
	}
	n := 0
	for _, root := range roots {
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.EqualFold(filepath.Ext(p), ".md") {
				return nil
			}
			src, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			d := parseMarkdown(src, filepath.Dir(p))
			for _, it := range d.items {
				for _, sp := range it.spans {
					if int(sp.start+sp.n) > len(it.text) {
						t.Errorf("%s：样式区间越界", p)
					}
				}
			}
			n++
			return nil
		})
	}
	t.Logf("解析了 %d 个文件", n)
}
