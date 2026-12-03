package main

// 选中复制、查找、目录、链接点击。

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

// ---- 命中测试 ----

// itemAt 返回视口中 y 处的块、它的排版结果和顶部位置。
func (v *view) itemAt(y float32) (int, *laid, float32, bool) {
	if v.doc == nil || len(v.doc.items) == 0 {
		return 0, nil, 0, false
	}
	top := -v.offset
	for i := v.anchor; i < len(v.doc.items); i++ {
		l := v.get(i)
		h := v.doc.items[i].h
		if y < top+h || i == len(v.doc.items)-1 {
			return i, l, top, true
		}
		top += h
	}
	return 0, nil, 0, false
}

// textPos 返回点 (x, y) 在块文字中的位置。
func (v *view) textPos(i int, l *laid, top, x, y float32) uint32 {
	it := &v.doc.items[i]
	if l.text == nil {
		if it.kind == kRow && x > v.left+v.colW/2 {
			return 1
		}
		return 0
	}
	pos, _, trailing := l.text.HitTestPoint(x-v.left-l.tx, y-top-l.ty)
	if trailing {
		pos++
	}
	return min(pos, uint32(len(it.text)))
}

// linkAt 返回点下的链接地址。
func (v *view) linkAt(x, y float32) (string, bool) {
	i, l, top, ok := v.itemAt(y)
	if !ok || x < v.left || x > v.left+v.colW {
		return "", false
	}
	it := &v.doc.items[i]
	probe := func(tl *TextLayout, ox, oy float32, spans []span, links []string) (string, bool) {
		pos, inside, _ := tl.HitTestPoint(x-ox, y-oy)
		if !inside {
			return "", false
		}
		for _, sp := range spans {
			if sp.link >= 0 && pos >= sp.start && pos < sp.start+sp.n && int(sp.link) < len(links) {
				return links[sp.link], true
			}
		}
		return "", false
	}
	if it.kind == kImage {
		ix, iy := v.left+l.tx, top+l.ty
		if x >= ix && x <= ix+l.imgW && y >= iy && y <= iy+l.imgH {
			switch {
			case it.img.link != "":
				return it.img.link, true
			case it.img.path != "":
				return it.img.path, true
			}
			return it.img.url, true
		}
		return "", false
	}
	if l.text != nil {
		return probe(l.text, v.left+l.tx, top+l.ty, it.spans, it.links)
	}
	for c, cl := range l.cells {
		cx := v.left + l.cellX[c]
		if x >= cx-v.sz.cellPadX && x < cx+v.colWidth(it.tbl, c) {
			return probe(cl, cx, top+l.ty, it.cells[c].spans, it.cells[c].links)
		}
	}
	return "", false
}

// copyAt 报告点是否落在某个代码块的"复制"按钮上。
func (v *view) copyAt(x, y float32) int {
	i, l, top, ok := v.itemAt(y)
	if !ok || v.doc.items[i].kind != kCode || v.doc.items[i].edge&1 == 0 {
		return -1
	}
	r := l.copyRect
	if x >= v.left+r.Left && x <= v.left+r.Right && y >= top+r.Top && y <= top+r.Bottom {
		return i
	}
	return -1
}

// ---- 选中 ----

type selPos struct {
	item int
	pos  uint32
}

type selection struct {
	active   bool
	dragging bool
	a, b     selPos
}

func (s *selection) ordered() (selPos, selPos) {
	if s.b.item < s.a.item || (s.b.item == s.a.item && s.b.pos < s.a.pos) {
		return s.b, s.a
	}
	return s.a, s.b
}

func (s *selection) empty() bool { return !s.active || s.a == s.b }

func (s *selection) drawFor(v *view, i int, l *laid, x, y float32) {
	if s.empty() {
		return
	}
	lo, hi := s.ordered()
	if i < lo.item || i > hi.item {
		return
	}
	it := &v.doc.items[i]
	b := v.brush[bSelection]
	if l.text == nil {
		if it.kind == kRow {
			v.rt.FillRectangle(&RectF{x + it.indent(&v.sz), y + it.gap*v.sz.z, x + it.indent(&v.sz) + v.tableWidth(it.tbl), y + it.h}, b)
		}
		return
	}
	start, end := uint32(0), uint32(len(it.text))
	if i == lo.item {
		start = lo.pos
	}
	if i == hi.item {
		end = hi.pos
	}
	if end <= start {
		return
	}
	var buf [64]HitTestMetrics
	for _, m := range l.text.HitTestTextRange(start, end-start, buf[:]) {
		v.rt.FillRectangle(&RectF{x + l.tx + m.Left, y + l.ty + m.Top, x + l.tx + m.Left + m.Width, y + l.ty + m.Top + m.Height}, b)
	}
}

// selectedText 拼出选中的文字：表格一行的单元格用制表符分隔，块之间换行。
func (v *view) selectedText() string {
	if v.sel.empty() {
		return ""
	}
	lo, hi := v.sel.ordered()
	var sb strings.Builder
	for i := lo.item; i <= hi.item && i < len(v.doc.items); i++ {
		it := &v.doc.items[i]
		if i > lo.item {
			sb.WriteByte('\n')
			prev := &v.doc.items[i-1]
			if it.kind != kCode && it.kind != kRow && it.marker == mNone && prev.kind != kRow && it.depth == 0 {
				sb.WriteByte('\n')
			}
		}
		if it.kind == kRow {
			for c, cl := range it.cells {
				if c > 0 {
					sb.WriteByte('\t')
				}
				sb.WriteString(string(utf16.Decode(cl.text)))
			}
			continue
		}
		start, end := uint32(0), uint32(len(it.text))
		if i == lo.item {
			start = min(lo.pos, end)
		}
		if i == hi.item {
			end = min(hi.pos, end)
		}
		if end > start {
			sb.WriteString(strings.ReplaceAll(string(utf16.Decode(it.text[start:end])), "\u2009", ""))
		}
	}
	return sb.String()
}

func (v *view) selectAll() {
	if v.doc == nil || len(v.doc.items) == 0 {
		return
	}
	last := len(v.doc.items) - 1
	v.sel = selection{active: true, a: selPos{0, 0}, b: selPos{last, uint32(len(v.doc.items[last].text))}}
	invalidate(v.hwnd)
}

// ---- 查找 ----

type match struct {
	item int32
	pos  uint32
	n    uint32
}

type finder struct {
	open    bool
	query   []rune
	matches []match
	cur     int
}

const maxMatches = 100000

func fold(c uint16) uint16 {
	if c < 0x80 {
		if c >= 'A' && c <= 'Z' {
			return c + 32
		}
		return c
	}
	return uint16(unicode.ToLower(rune(c)))
}

func (f *finder) search(v *view) {
	f.matches = f.matches[:0]
	f.cur = 0
	if len(f.query) == 0 || v.doc == nil {
		return
	}
	q := utf16.Encode([]rune(strings.ToLower(string(f.query))))
	for i := range v.doc.items {
		t := v.doc.items[i].text
		for p := 0; p+len(q) <= len(t); p++ {
			k := 0
			for k < len(q) && fold(t[p+k]) == q[k] {
				k++
			}
			if k == len(q) {
				f.matches = append(f.matches, match{int32(i), uint32(p), uint32(len(q))})
				if len(f.matches) >= maxMatches {
					return
				}
				p += len(q) - 1
			}
		}
	}
	// 从当前位置往后找第一处。
	f.cur = sort.Search(len(f.matches), func(k int) bool { return int(f.matches[k].item) >= v.anchor })
	if f.cur == len(f.matches) {
		f.cur = 0
	}
}

func (f *finder) step(v *view, d int) {
	if len(f.matches) == 0 {
		return
	}
	f.cur = (f.cur + d + len(f.matches)) % len(f.matches)
	f.reveal(v)
}

func (f *finder) reveal(v *view) {
	if len(f.matches) == 0 {
		return
	}
	v.jumpTo(int(f.matches[f.cur].item), v.viewH/3)
}

func (f *finder) drawFor(v *view, i int, l *laid, x, y float32) {
	if !f.open || len(f.matches) == 0 || l.text == nil {
		return
	}
	k := sort.Search(len(f.matches), func(k int) bool { return int(f.matches[k].item) >= i })
	var buf [8]HitTestMetrics
	for ; k < len(f.matches) && int(f.matches[k].item) == i; k++ {
		b := v.brush[bFind]
		if k == f.cur {
			b = v.brush[bFindCur]
		}
		m := f.matches[k]
		for _, r := range l.text.HitTestTextRange(m.pos, m.n, buf[:]) {
			rr := RoundedRect{RectF{x + l.tx + r.Left, y + l.ty + r.Top + 2, x + l.tx + r.Left + r.Width, y + l.ty + r.Top + r.Height - 2}, 3, 3}
			v.rt.FillRoundedRectangle(&rr, b)
		}
	}
}

func (f *finder) draw(v *view) {
	if !f.open {
		return
	}
	z := v.sz.z
	w, h := 340*z, 40*z
	x, y := v.viewW-w-28, 14*z
	box := RoundedRect{RectF{x, y, x + w, y + h}, 8 * z, 8 * z}
	v.rt.FillRoundedRectangle(&box, v.brush[bSurface])
	v.rt.DrawRoundedRectangle(&box, v.brush[bAccent], 1.2)
	q := string(f.query)
	b := v.brush[bFg]
	if q == "" {
		q, b = "查找…", v.brush[bMuted]
	} else {
		q += "▏"
	}
	v.textLine(q, x+14*z, y, w-110*z, h, b, false)
	count := "无结果"
	if len(f.matches) > 0 {
		count = itoa(f.cur+1) + " / " + itoa(len(f.matches))
		if len(f.matches) >= maxMatches {
			count += "+"
		}
	} else if len(f.query) == 0 {
		count = ""
	}
	v.textLine(count, x+w-104*z, y, 92*z, h, v.brush[bMuted], true)
}

// textLine 画一行界面文字（不换行，超出裁掉），垂直居中在 [y, y+h]。
func (v *view) textLine(s string, x, y, w, h float32, b *Brush, right bool) {
	if s == "" {
		return
	}
	tl, err := dw.CreateTextLayout(utf16.Encode([]rune(s)), v.f.small, w, h)
	if err != nil {
		return
	}
	defer tl.Release()
	tl.SetWordWrapping(1) // NO_WRAP
	tl.SetParagraphAlignment(2)
	if right {
		tl.SetTextAlignment(1)
	}
	clip := RectF{x, y, x + w, y + h}
	v.rt.PushAxisAlignedClip(&clip)
	v.rt.DrawTextLayout(x, y, tl, b)
	v.rt.PopAxisAlignedClip()
}

// ---- 目录 ----

type tocEntry struct {
	item  int
	level uint8
}

type tocState struct {
	open    bool
	entries []tocEntry
	scroll  float32
	hover   int
}

func (t *tocState) build(d *document) {
	t.entries = t.entries[:0]
	t.scroll = 0
	t.hover = -1
	for i := range d.items {
		if it := &d.items[i]; it.kind == kHeading && it.level <= 3 && it.quote == 0 && it.depth == 0 {
			t.entries = append(t.entries, tocEntry{i, it.level})
		}
	}
}

const tocRow = 30
const tocHead = 56

func (t *tocState) current(v *view) int {
	k := sort.Search(len(t.entries), func(k int) bool { return t.entries[k].item > v.anchor })
	return k - 1
}

func (t *tocState) draw(v *view) {
	if !t.open {
		return
	}
	z := v.sz.z
	w := tocW * z
	rt := v.rt
	rt.FillRectangle(&RectF{0, 0, w, v.viewH}, v.brush[bSurface])
	rt.FillRectangle(&RectF{w - 1, 0, w, v.viewH}, v.brush[bBorder])
	v.textLine("目录", 22*z, 10*z, w-44*z, 36*z, v.brush[bMuted], false)
	if len(t.entries) == 0 {
		v.textLine("没有标题", 22*z, tocHead*z, w-44*z, tocRow*z, v.brush[bMuted], false)
		return
	}
	clip := RectF{0, tocHead * z, w, v.viewH}
	rt.PushAxisAlignedClip(&clip)
	cur := t.current(v)
	row := tocRow * z
	first := int(t.scroll / row)
	for k := max(first, 0); k < len(t.entries); k++ {
		y := tocHead*z + float32(k)*row - t.scroll
		if y > v.viewH {
			break
		}
		e := t.entries[k]
		it := &v.doc.items[e.item]
		ind := float32(e.level-1) * 14 * z
		b := v.brush[bSecondary]
		if k == cur {
			rr := RoundedRect{RectF{10 * z, y + 2, w - 10*z, y + row - 2}, 6 * z, 6 * z}
			rt.FillRoundedRectangle(&rr, v.brush[bInlineBg])
			rt.FillRectangle(&RectF{10 * z, y + 7*z, 13 * z, y + row - 7*z}, v.brush[bAccent])
			b = v.brush[bFg]
		} else if k == t.hover {
			b = v.brush[bFg]
		}
		v.textLine(strings.ReplaceAll(string(utf16.Decode(it.text)), "\u2009", ""), 24*z+ind, y, w-40*z-ind, row, b, false)
	}
	rt.PopAxisAlignedClip()
}

func (t *tocState) entryAt(v *view, x, y float32) int {
	z := v.sz.z
	if !t.open || x >= tocW*z || y < tocHead*z {
		return -1
	}
	k := int((y - tocHead*z + t.scroll) / (tocRow * z))
	if k < 0 || k >= len(t.entries) {
		return -1
	}
	return k
}

func (t *tocState) scrollBy(v *view, d float32) {
	z := v.sz.z
	maxScroll := max(float32(len(t.entries))*tocRow*z-(v.viewH-tocHead*z)+20*z, 0)
	t.scroll = min(max(t.scroll+d, 0), maxScroll)
}

// reveal 让当前标题出现在目录的可见范围内。
func (t *tocState) reveal(v *view) {
	cur := t.current(v)
	if cur < 0 {
		return
	}
	z := v.sz.z
	y := float32(cur) * tocRow * z
	visible := v.viewH - tocHead*z
	if y < t.scroll || y > t.scroll+visible-tocRow*z {
		t.scroll = 0
		t.scrollBy(v, y-visible/3)
	}
}

// ---- 链接 ----

// openLink 处理点击链接：页内锚点跳转，本地 Markdown 在本窗口打开，其余交给系统。
func (a *app) openLink(url string) {
	v := a.view
	switch {
	case strings.HasPrefix(url, "#"):
		if i, ok := v.doc.anchors[slugify(strings.TrimPrefix(url, "#"))]; ok {
			v.jumpTo(i, 8*v.sz.z)
		} else if i, ok := v.doc.anchors[strings.ToLower(strings.TrimPrefix(url, "#"))]; ok {
			v.jumpTo(i, 8*v.sz.z)
		}
	case strings.HasPrefix(url, "http://"), strings.HasPrefix(url, "https://"), strings.HasPrefix(url, "mailto:"):
		shellOpen(url)
	default:
		if a.path == "" || strings.Contains(url, "://") {
			return
		}
		target, frag, _ := strings.Cut(url, "#")
		target = strings.ReplaceAll(target, "%20", " ")
		p := target
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(a.path), filepath.FromSlash(target))
		}
		if _, err := os.Stat(p); err != nil {
			return
		}
		if isMarkdown(p) {
			a.open(p)
			if frag != "" {
				a.openLink("#" + frag)
			}
			return
		}
		shellOpen(p)
	}
}

func isMarkdown(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown", ".mdown", ".mkd", ".mdx", ".txt":
		return true
	}
	return false
}
