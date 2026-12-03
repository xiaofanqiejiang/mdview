package main

// Markdown 转成扁平的块列表。解析用 goldmark，转换完语法树和原文都丢掉，只留下每块的
// UTF-16 文字、样式区间和少量排版参数。容器（引用、列表）不单独成块，而是记在每个叶子块上
// （引用层数、缩进层数、列表符号），这样长列表、长引用也能逐项只排版看得见的部分。
// 长代码块按行切成若干块，表格每行一块，原因相同。

import (
	"bytes"
	"html"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
)

const (
	kPara uint8 = iota
	kHeading
	kCode
	kRule
	kRow
	kAlertTitle
	kImage
)

const (
	mNone uint8 = iota
	mDisc
	mCircle
	mSquare
	mNumber
	mTaskOpen
	mTaskDone
)

// 样式位。代码高亮的词法类别放在第 8 到 11 位。
const (
	stBold uint16 = 1 << iota
	stItalic
	stCode
	stStrike
	stLink
)

const (
	tkNone uint16 = iota
	tkKeyword
	tkString
	tkComment
	tkNumber
	tkFunc
	tkType
	tkMeta
	tkDel
)

func tokStyle(k uint16) uint16  { return k << 8 }
func tokOf(style uint16) uint16 { return style >> 8 & 0xF }

// 提示块的类型（GitHub 的 > [!NOTE] 等）。
const (
	alNone uint8 = iota
	alNote
	alTip
	alImportant
	alWarning
	alCaution
)

var alertNames = []string{"", "NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION"}

type span struct {
	start, n uint32
	style    uint16
	link     int16 // links 中的下标，-1 表示不是链接
}

type cell struct {
	text  []uint16
	spans []span
	links []string
}

type table struct {
	align  []uint8 // 0 左，1 中，2 右
	rows   []*item // 所有行，算列宽用
	colW   []float32
	colGen int32 // colW 对应的排版代数
}

// imageRef 是独占一段的图片。尺寸在第一次排版时从图片头读出。
type imageRef struct {
	path   string // 本地文件的绝对路径；远程图片为空
	url    string // 原始地址
	link   string // 图片外层链接的地址
	alt    string
	w, h   int
	probed bool
	ok     bool
}

type codeBlock struct {
	lang string
	text []uint16 // 整个代码块，复制用
}

type item struct {
	kind   uint8
	level  uint8 // 标题级别
	marker uint8
	quote  uint8  // 所在引用的层数
	qid    uint16 // 所在最外层引用的编号，相邻的两个引用据此分开画竖条
	alert  uint8  // 最内层引用的提示类型
	depth  uint8  // 列表缩进层数
	edge   uint8  // 代码块和表格：1 = 第一段，2 = 最后一段
	num    int32  // 有序列表的序号
	gap    float32
	em     float32 // 文字的估计宽度（以字号为单位），估算高度用
	lines  int32   // 硬换行数加一
	text   []uint16
	spans  []span
	links  []string
	cells  []cell
	tbl    *table
	code   *codeBlock
	img    *imageRef
	h      float32 // 块的高度（含 gap），DIP
	hg     int32   // h 对应的排版代数：等于当前代数表示已实测，等于其相反数表示只是估计
}

type document struct {
	items   []item
	anchors map[string]int // 标题锚点到块下标
	title   string
}

const codeChunkLines = 40

type builder struct {
	quotes  uint16
	base    string
	src     []byte
	items   []item
	anchors map[string]int
	title   string
}

type ctx struct {
	quote uint8
	alert uint8
	depth uint8
}

func parseMarkdown(src []byte, base string) *document {
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	b := &builder{anchors: map[string]int{}, base: base}
	src = b.frontMatter(src)
	b.src = src
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	root := md.Parser().Parse(gtext.NewReader(src))
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		b.block(n, ctx{}, true)
	}
	b.src = nil
	d := &document{items: b.items, anchors: b.anchors, title: b.title}
	d.fixTables()
	return d
}

// frontMatter 把开头的 YAML 头显示成一个 yaml 代码块。
func (b *builder) frontMatter(src []byte) []byte {
	if !bytes.HasPrefix(src, []byte("---\n")) && !bytes.HasPrefix(src, []byte("---\r\n")) {
		return src
	}
	rest := src[bytes.IndexByte(src, '\n')+1:]
	for off := 0; off < len(rest); {
		nl := bytes.IndexByte(rest[off:], '\n')
		line := rest[off:]
		if nl >= 0 {
			line = rest[off : off+nl]
		}
		if t := bytes.TrimRight(line, "\r"); string(t) == "---" || string(t) == "..." {
			b.code(string(rest[:off]), "yaml", ctx{}, 0)
			if nl < 0 {
				return nil
			}
			return rest[off+nl+1:]
		}
		if nl < 0 {
			break
		}
		off += nl + 1
	}
	return src
}

func (b *builder) push(it item) {
	b.items = append(b.items, it)
}

// gapFor 是块上方的留白（DIP，缩放前），模仿 GitHub 的段落间距。
func (b *builder) gapFor(kind uint8, level uint8) float32 {
	if len(b.items) == 0 {
		return 0
	}
	if kind == kHeading {
		if level <= 2 {
			return 30
		}
		return 24
	}
	return 16
}

func (b *builder) block(n ast.Node, c ctx, first bool) {
	switch v := n.(type) {
	case *ast.Heading:
		ib := b.inline(n)
		it := item{kind: kHeading, level: uint8(v.Level), quote: c.quote, alert: c.alert, depth: c.depth}
		ib.into(&it)
		it.gap = b.gapFor(kHeading, it.level)
		slug := slugify(string(utf16.Decode(it.text)))
		if _, dup := b.anchors[slug]; !dup {
			b.anchors[slug] = len(b.items)
		}
		if b.title == "" && v.Level == 1 {
			b.title = string(utf16.Decode(it.text))
		}
		b.push(it)
	case *ast.Paragraph, *ast.TextBlock:
		if img, link := soleImage(n, b.src); img != nil {
			ref := &imageRef{url: string(img.Destination), link: link, alt: strings.TrimSpace(string(textOf(img, b.src)))}
			ref.path = b.localPath(ref.url)
			b.push(item{kind: kImage, quote: c.quote, alert: c.alert, depth: c.depth, img: ref, gap: b.gapFor(kPara, 0), lines: 1})
			return
		}
		ib := b.inline(n)
		if ib.empty() {
			return
		}
		it := item{kind: kPara, quote: c.quote, alert: c.alert, depth: c.depth}
		ib.into(&it)
		it.gap = b.gapFor(kPara, 0)
		b.push(it)
	case *ast.ThematicBreak:
		b.push(item{kind: kRule, quote: c.quote, depth: c.depth, gap: b.gapFor(kRule, 0) + 8})
	case *ast.FencedCodeBlock:
		b.code(b.lines(n), string(v.Language(b.src)), c, b.gapFor(kCode, 0))
	case *ast.CodeBlock:
		b.code(b.lines(n), "", c, b.gapFor(kCode, 0))
	case *ast.HTMLBlock:
		// 只保留标签之间的文字；README 里常见的居中徽章、图片标签不显示成原始 HTML。
		var raw strings.Builder
		raw.WriteString(b.lines(n))
		if v.HasClosure() {
			raw.Write(v.ClosureLine.Value(b.src))
		}
		txt := strings.TrimSpace(html.UnescapeString(stripTags(raw.String())))
		if txt == "" {
			return
		}
		ib := &inlineBuilder{}
		ib.add(txt, 0, -1)
		it := item{kind: kPara, quote: c.quote, alert: c.alert, depth: c.depth}
		ib.into(&it)
		it.gap = b.gapFor(kPara, 0)
		b.push(it)
	case *ast.Blockquote:
		inner := ctx{quote: c.quote + 1, depth: c.depth}
		start := len(b.items)
		for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
			b.block(ch, inner, ch == n.FirstChild())
		}
		b.alertize(start, inner.quote)
		if c.quote == 0 {
			b.quotes++
			for i := start; i < len(b.items); i++ {
				b.items[i].qid = b.quotes
			}
		}
	case *ast.List:
		b.list(v, c)
	case *east.Table:
		b.table(v, c)
	}
}

// alertize 识别 > [!NOTE] 这类提示块：去掉标记，插入一行标题，并给块记上提示类型。
func (b *builder) alertize(start int, quote uint8) {
	if start >= len(b.items) || b.items[start].kind != kPara {
		return
	}
	first := &b.items[start]
	s := string(utf16.Decode(first.text))
	if !strings.HasPrefix(s, "[!") {
		return
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return
	}
	kind := alNone
	for i, name := range alertNames {
		if i > 0 && strings.EqualFold(s[2:end], name) {
			kind = uint8(i)
		}
	}
	if kind == alNone {
		return
	}
	cut := len(utf16.Encode([]rune(s[:end+1])))
	for cut < len(first.text) && (first.text[cut] == ' ' || first.text[cut] == '\n') {
		cut++
	}
	first.text = first.text[cut:]
	kept := first.spans[:0]
	for _, sp := range first.spans {
		if sp.start+sp.n <= uint32(cut) {
			continue
		}
		if sp.start < uint32(cut) {
			sp.n -= uint32(cut) - sp.start
			sp.start = uint32(cut)
		}
		sp.start -= uint32(cut)
		kept = append(kept, sp)
	}
	first.spans = kept
	first.em = emWidth(first.text)
	first.gap = 6
	for i := start; i < len(b.items); i++ {
		if b.items[i].quote == quote {
			b.items[i].alert = kind
		}
	}
	title := item{kind: kAlertTitle, quote: quote, alert: kind, depth: first.depth, gap: b.gapAt(start)}
	label := []string{"", "ⓘ  Note", "💡  Tip", "❕  Important", "⚠  Warning", "⛔  Caution"}[kind]
	title.text = utf16.Encode([]rune(label))
	title.spans = []span{{0, uint32(len(title.text)), stBold, -1}}
	title.em = emWidth(title.text)
	title.lines = 1
	if len(first.text) == 0 {
		b.items[start] = title
		return
	}
	b.items = append(b.items, item{})
	copy(b.items[start+1:], b.items[start:])
	b.items[start] = title
	for k, v := range b.anchors {
		if v >= start {
			b.anchors[k] = v + 1
		}
	}
}

func (b *builder) gapAt(i int) float32 {
	if i == 0 {
		return 0
	}
	return 16
}

func (b *builder) list(l *ast.List, c ctx) {
	num := int32(l.Start)
	firstItem := true
	for li := l.FirstChild(); li != nil; li = li.NextSibling() {
		inner := ctx{quote: c.quote, alert: c.alert, depth: c.depth + 1}
		start := len(b.items)
		for ch := li.FirstChild(); ch != nil; ch = ch.NextSibling() {
			b.block(ch, inner, ch == li.FirstChild())
		}
		if start == len(b.items) {
			// 空列表项：补一个空段落，让符号有地方画。
			b.push(item{kind: kPara, quote: c.quote, depth: inner.depth, lines: 1})
		}
		it := &b.items[start]
		switch {
		case l.IsOrdered():
			it.marker = mNumber
			it.num = num
			num++
		default:
			it.marker = []uint8{mDisc, mCircle, mSquare}[int(c.depth)%3]
		}
		if box := taskBox(li); box != nil {
			it.marker = mTaskOpen
			if box.IsChecked {
				it.marker = mTaskDone
			}
		}
		// 列表项之间的间距：紧凑列表 4，松散列表 10；嵌套列表的第一项紧贴上一项。
		switch {
		case firstItem && c.depth > 0:
			it.gap = 4
		case firstItem:
			if start > 0 {
				it.gap = 16
			}
		case l.IsTight:
			it.gap = 4
		default:
			it.gap = 10
		}
		for i := start + 1; i < len(b.items); i++ {
			if b.items[i].depth == inner.depth && b.items[i].marker == mNone && b.items[i].kind == kPara {
				b.items[i].gap = 8
			}
		}
		firstItem = false
	}
}

func taskBox(li ast.Node) *east.TaskCheckBox {
	if tb := li.FirstChild(); tb != nil {
		if box, ok := tb.FirstChild().(*east.TaskCheckBox); ok {
			return box
		}
	}
	return nil
}

func (b *builder) table(t *east.Table, c ctx) {
	tb := &table{}
	for _, a := range t.Alignments {
		switch a {
		case east.AlignCenter:
			tb.align = append(tb.align, 1)
		case east.AlignRight:
			tb.align = append(tb.align, 2)
		default:
			tb.align = append(tb.align, 0)
		}
	}
	start := len(b.items)
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		it := item{kind: kRow, quote: c.quote, alert: c.alert, depth: c.depth, tbl: tb, num: int32(len(b.items) - start)}
		for cn := r.FirstChild(); cn != nil; cn = cn.NextSibling() {
			ib := b.inline(cn)
			it.cells = append(it.cells, cell{text: ib.buf, spans: ib.spans, links: ib.links})
			it.em = max(it.em, emWidth(ib.buf))
		}
		for len(it.cells) < len(tb.align) {
			it.cells = append(it.cells, cell{})
		}
		it.lines = 1
		b.push(it)
	}
	if start == len(b.items) {
		return
	}
	b.items[start].gap = b.gapFor(kRow, 0)
	b.items[start].edge |= 1
	b.items[len(b.items)-1].edge |= 2
	for i := start; i < len(b.items); i++ {
		tb.rows = append(tb.rows, &b.items[i])
	}
}

// fixTables 在块列表最终确定后重新指向表格的行（append 可能移动了底层数组）。
func (d *document) fixTables() {
	var cur *table
	for i := range d.items {
		it := &d.items[i]
		if it.kind != kRow {
			continue
		}
		if it.tbl != cur {
			cur = it.tbl
			cur.rows = cur.rows[:0]
		}
		cur.rows = append(cur.rows, it)
	}
}

func (b *builder) lines(n ast.Node) string {
	var sb strings.Builder
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		seg := ls.At(i)
		sb.Write(seg.Value(b.src))
	}
	return sb.String()
}

// code 把代码块按 codeChunkLines 行切成若干块；高亮在整块上做一次，再按块分配样式区间。
func (b *builder) code(text, lang string, c ctx, gap float32) {
	text = strings.TrimRight(strings.ReplaceAll(text, "\t", "    "), "\n")
	u := utf16.Encode([]rune(text))
	lang = strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(lang, " {"); i >= 0 {
		lang = lang[:i]
	}
	cb := &codeBlock{lang: lang, text: u}
	spans := highlight(u, lang)
	start, line, si := 0, 0, 0
	first := true
	flush := func(end int, last bool) {
		it := item{kind: kCode, quote: c.quote, alert: c.alert, depth: c.depth, code: cb}
		it.text = u[start:end]
		for si < len(spans) && int(spans[si].start) < end {
			sp := spans[si]
			if int(sp.start+sp.n) > end {
				// 跨块的区间（多行注释、字符串）拆成两段。
				head := sp
				head.n = uint32(end) - sp.start
				head.start -= uint32(start)
				it.spans = append(it.spans, head)
				spans[si].n -= head.n
				spans[si].start = uint32(end)
				break
			}
			sp.start -= uint32(start)
			it.spans = append(it.spans, sp)
			si++
		}
		it.lines = int32(line)
		if first {
			it.edge |= 1
			it.gap = gap
		}
		if last {
			it.edge |= 2
		}
		first = false
		b.push(it)
	}
	for i, ch := range u {
		if ch == '\n' {
			line++
			if line == codeChunkLines {
				flush(i, false)
				start, line = i+1, 0
			}
		}
	}
	line++
	flush(len(u), true)
}

// inlineBuilder 把行内节点拼成 UTF-16 文字和样式区间。
type inlineBuilder struct {
	buf      []uint16
	spans    []span
	links    []string
	softWrap bool
}

func (ib *inlineBuilder) empty() bool {
	for _, c := range ib.buf {
		if c != ' ' && c != '\n' {
			return false
		}
	}
	return true
}

func (ib *inlineBuilder) into(it *item) {
	// 去掉末尾的换行和空格。
	n := len(ib.buf)
	for n > 0 && (ib.buf[n-1] == '\n' || ib.buf[n-1] == ' ') {
		n--
	}
	ib.buf = ib.buf[:n:n]
	it.text = ib.buf
	kept := ib.spans[:0]
	for _, sp := range ib.spans {
		if sp.start >= uint32(n) {
			continue
		}
		sp.n = min(sp.n, uint32(n)-sp.start)
		kept = append(kept, sp)
	}
	it.spans = kept[:len(kept):len(kept)]
	it.links = ib.links
	it.em = emWidth(ib.buf)
	it.lines = 1
	for _, c := range ib.buf {
		if c == '\n' {
			it.lines++
		}
	}
}

func isWide(r rune) bool {
	return r >= 0x2E80 && (r <= 0x9FFF || (r >= 0xAC00 && r <= 0xD7AF) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFF00 && r <= 0xFFEF) || r >= 0x20000)
}

// add 追加一段文字。软换行在两个汉字之间不加空格（浏览器会加，中文读起来别扭）。
func (ib *inlineBuilder) add(s string, style uint16, link int16) {
	if s == "" {
		return
	}
	if ib.softWrap {
		ib.softWrap = false
		prev := rune(0)
		if len(ib.buf) > 0 {
			prev = rune(ib.buf[len(ib.buf)-1])
		}
		next := []rune(s[:min(len(s), 4)])
		if len(ib.buf) > 0 && !(isWide(prev) && len(next) > 0 && isWide(next[0])) {
			ib.buf = append(ib.buf, ' ')
		}
	}
	start := uint32(len(ib.buf))
	for _, r := range s {
		ib.buf = utf16.AppendRune(ib.buf, r)
	}
	if style != 0 || link >= 0 {
		n := uint32(len(ib.buf)) - start
		if k := len(ib.spans) - 1; k >= 0 && ib.spans[k].style == style && ib.spans[k].link == link && ib.spans[k].start+ib.spans[k].n == start {
			ib.spans[k].n += n
		} else {
			ib.spans = append(ib.spans, span{start, n, style, link})
		}
	}
}

func (b *builder) inline(n ast.Node) *inlineBuilder {
	ib := &inlineBuilder{}
	b.walkInline(ib, n, 0, -1)
	return ib
}

func (b *builder) walkInline(ib *inlineBuilder, n ast.Node, style uint16, link int16) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch v := c.(type) {
		case *ast.Text:
			s := string(v.Segment.Value(b.src))
			if strings.IndexByte(s, '&') >= 0 {
				s = html.UnescapeString(s)
			}
			ib.add(s, style, link)
			if v.HardLineBreak() {
				ib.buf = append(ib.buf, '\n')
			} else if v.SoftLineBreak() {
				ib.softWrap = true
			}
		case *ast.String:
			ib.add(string(v.Value), style, link)
		case *ast.CodeSpan:
			var sb strings.Builder
			for t := c.FirstChild(); t != nil; t = t.NextSibling() {
				if tx, ok := t.(*ast.Text); ok {
					sb.Write(tx.Segment.Value(b.src))
				} else if st, ok := t.(*ast.String); ok {
					sb.Write(st.Value)
				}
			}
			// 两侧的细空格（U+2009）让行内代码的底色左右留出一点边距。
			ib.add("\u2009"+sb.String()+"\u2009", style|stCode, link)
		case *ast.Emphasis:
			st := style | stItalic
			if v.Level >= 2 {
				st = style | stBold
			}
			b.walkInline(ib, c, st, link)
		case *east.Strikethrough:
			b.walkInline(ib, c, style|stStrike, link)
		case *ast.Link:
			idx := int16(len(ib.links))
			ib.links = append(ib.links, string(v.Destination))
			b.walkInline(ib, c, style|stLink, idx)
		case *ast.AutoLink:
			idx := int16(len(ib.links))
			url := string(v.URL(b.src))
			if v.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(url, "mailto:") {
				url = "mailto:" + url
			}
			ib.links = append(ib.links, url)
			ib.add(string(v.Label(b.src)), style|stLink, idx)
		case *ast.Image:
			// 第一版不解码图片：显示替代文字，点击用系统程序打开图片。
			idx := int16(len(ib.links))
			ib.links = append(ib.links, string(v.Destination))
			alt := strings.TrimSpace(string(textOf(c, b.src)))
			if alt == "" {
				alt = "image"
			}
			ib.add("🖼 "+alt, style|stLink, idx)
		case *ast.RawHTML:
			var raw strings.Builder
			for i := 0; i < v.Segments.Len(); i++ {
				seg := v.Segments.At(i)
				raw.Write(seg.Value(b.src))
			}
			tag := strings.ToLower(raw.String())
			if strings.HasPrefix(tag, "<br") {
				ib.buf = append(ib.buf, '\n')
			}
		case *east.TaskCheckBox:
			// 由列表处理。
		default:
			b.walkInline(ib, c, style, link)
		}
	}
}

// soleImage 判断段落是否只有一张图片（可以包在链接里），是则返回图片和链接地址。
func soleImage(n ast.Node, src []byte) (*ast.Image, string) {
	var img *ast.Image
	link := ""
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch v := c.(type) {
		case *ast.Image:
			if img != nil {
				return nil, ""
			}
			img = v
		case *ast.Link:
			if img != nil || v.ChildCount() != 1 {
				return nil, ""
			}
			inner, ok := v.FirstChild().(*ast.Image)
			if !ok {
				return nil, ""
			}
			img, link = inner, string(v.Destination)
		case *ast.Text:
			if len(bytes.TrimSpace(v.Segment.Value(src))) > 0 {
				return nil, "" // 图片旁边还有文字：按普通段落处理
			}
		default:
			return nil, ""
		}
	}
	return img, link
}

// localPath 把图片地址解析成本地文件路径；远程地址和 data URI 返回空。
func (b *builder) localPath(url string) string {
	if url == "" || strings.Contains(url, "://") || strings.HasPrefix(url, "data:") || b.base == "" {
		return ""
	}
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		url = url[:i]
	}
	url = strings.ReplaceAll(url, "%20", " ")
	if filepath.IsAbs(url) {
		return url
	}
	return filepath.Join(b.base, filepath.FromSlash(url))
}

func textOf(n ast.Node, src []byte) []byte {
	var out []byte
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			out = append(out, t.Segment.Value(src)...)
		} else {
			out = append(out, textOf(c, src)...)
		}
	}
	return out
}

func stripTags(s string) string {
	var sb strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// emWidth 估算文字宽度（以字号为单位）：全角字符 1，其余约 0.55。
func emWidth(u []uint16) float32 {
	var w float32
	for _, c := range u {
		switch {
		case c == '\n':
		case c >= 0x2E80:
			w += 1
		default:
			w += 0.55
		}
	}
	return w
}

// slugify 生成与 GitHub 相同风格的锚点：小写，空格换成 -，去掉标点。
func slugify(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r == ' ' || r == '-':
			sb.WriteByte('-')
		case r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
