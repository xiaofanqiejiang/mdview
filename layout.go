package main

// 块的排版：为一个块建立 DirectWrite 文字布局并算出高度。只为视口附近的块保留布局，
// 其余块只留高度（实测或估计）。宽度或缩放变化时排版代数加一，所有高度变回估计值。

import (
	"math"
	"unicode/utf16"
)

type sizes struct {
	z                              float32
	body, code, table, small       float32
	head                           [7]float32
	bodyLH, codeLH, tableLH        float32
	headLH                         [7]float32
	quoteIndent, listIndent        float32
	codePadX, codeHeader, codePadB float32
	cellPadX, cellPadY             float32
	radius                         float32
}

func makeSizes(z float32) sizes {
	s := sizes{z: z, body: 16 * z, code: 13.5 * z, table: 15 * z, small: 12.5 * z}
	hs := []float32{0, 30, 23, 19.5, 17, 16, 15}
	for i := 1; i <= 6; i++ {
		s.head[i] = hs[i] * z
		s.headLH[i] = s.head[i] * 1.4
	}
	s.bodyLH = s.body * 1.75
	s.codeLH = s.code * 1.6
	s.tableLH = s.table * 1.6
	s.quoteIndent = 20 * z
	s.listIndent = 28 * z
	s.codePadX = 18 * z
	s.codeHeader = 36 * z
	s.codePadB = 14 * z
	s.cellPadX = 14 * z
	s.cellPadY = 9 * z
	s.radius = 8 * z
	return s
}

// baseline 让文字在统一行高里垂直居中（按 Segoe UI 的上升 1.08em、总高 1.33em）。
func baseline(size, lh float32) float32 { return (lh-1.33*size)/2 + 1.08*size }

type fonts struct {
	body, code, table, tableHead, small, alert *TextFormat
	head                                       [7]*TextFormat
	codeFamily                                 *uint16
}

func (f *fonts) release() {
	for _, tf := range []*TextFormat{f.body, f.code, f.table, f.tableHead, f.small, f.alert} {
		tf.Release()
	}
	for _, tf := range f.head[1:] {
		tf.Release()
	}
}

var (
	bodyFamily = "Segoe UI"
	codeFamily = "Consolas"
)

func pickFamilies() {
	sys := dw.SystemFonts()
	for _, f := range []string{"Segoe UI Variable Text", "Segoe UI"} {
		if sys.HasFamily(f) {
			bodyFamily = f
			break
		}
	}
	for _, f := range []string{"Cascadia Mono", "JetBrains Mono", "Consolas"} {
		if sys.HasFamily(f) {
			codeFamily = f
			break
		}
	}
	sys.Release()
}

func makeFonts(s sizes) fonts {
	mk := func(family string, weight uint32, size float32) *TextFormat {
		tf, err := dw.CreateTextFormat(family, weight, styleNormal, size, "zh-cn")
		if err != nil {
			fail(err)
		}
		return tf
	}
	f := fonts{
		body:      mk(bodyFamily, weightNormal, s.body),
		code:      mk(codeFamily, weightNormal, s.code),
		table:     mk(bodyFamily, weightNormal, s.table),
		tableHead: mk(bodyFamily, weightSemiBold, s.table),
		small:     mk(bodyFamily, weightNormal, s.small),
		alert:     mk(bodyFamily, weightSemiBold, s.body),
	}
	for i := 1; i <= 6; i++ {
		f.head[i] = mk(bodyFamily, weightSemiBold, s.head[i])
	}
	f.code.SetWordWrapping(4) // EMERGENCY_BREAK：超长的行在任意处折行
	f.table.SetWordWrapping(4)
	f.tableHead.SetWordWrapping(4)
	f.codeFamily = utf16z(codeFamily)
	return f
}

// laid 是一个块排好的结果。坐标相对块的左上角（x 从正文栏左边起算，不含缩进）。
type laid struct {
	text     *TextLayout
	tx, ty   float32 // 文字布局的左上角
	pills    []RectF // 行内代码的底色，相对文字布局
	num      *TextLayout
	cells    []*TextLayout
	cellX    []float32
	copyRect RectF // 代码块第一段的"复制"按钮
	imgW     float32
	imgH     float32
	bmp      *Bitmap
	bmpTried bool
}

func (l *laid) release() {
	if l == nil {
		return
	}
	l.text.Release()
	l.num.Release()
	for _, c := range l.cells {
		c.Release()
	}
	l.bmp.Release()
}

func (it *item) indent(s *sizes) float32 {
	return float32(it.quote)*s.quoteIndent + float32(it.depth)*s.listIndent
}

// estimate 不排版，按字数估算块高。
func (v *view) estimate(it *item) float32 {
	s := &v.sz
	w := max(v.colW-it.indent(s), 50)
	gap := it.gap * s.z
	lines := func(size float32) float32 {
		return float32(math.Ceil(float64(it.em*size/w))) + float32(it.lines-1)
	}
	switch it.kind {
	case kHeading:
		h := gap + max(1, lines(s.head[it.level]))*s.headLH[it.level]
		if it.level <= 2 {
			h += 10*s.z + 1
		}
		return h
	case kCode:
		h := gap + float32(it.lines)*s.codeLH
		if it.edge&1 != 0 {
			h += s.codeHeader + 12*s.z
		}
		if it.edge&2 != 0 {
			h += s.codePadB
		}
		return h
	case kRow:
		cols := float32(max(1, len(it.cells)))
		perCol := max(w/cols-2*s.cellPadX, 30)
		return gap + max(1, float32(math.Ceil(float64(it.em*s.table/perCol))))*s.tableLH + 2*s.cellPadY
	case kRule:
		return gap + 10*s.z
	case kImage:
		if it.img.probed {
			_, h := v.imageBox(it, w)
			return gap + h
		}
		if it.img.path == "" {
			return gap + 44*s.z
		}
		return gap + 240*s.z
	}
	return gap + max(1, lines(s.body))*s.bodyLH
}

// height 返回块高：已实测的直接用，否则按当前宽度估计并记下。
func (v *view) height(i int) float32 {
	it := &v.doc.items[i]
	if it.hg == v.gen || it.hg == -v.gen {
		return it.h
	}
	it.h = v.estimate(it)
	it.hg = -v.gen
	return it.h
}

// get 返回块 i 排好的结果，没有时排版并缓存。
func (v *view) get(i int) *laid {
	if l, ok := v.cache[i]; ok {
		return l
	}
	l := v.build(i)
	v.cache[i] = l
	return l
}

func (v *view) build(i int) *laid {
	it := &v.doc.items[i]
	s := &v.sz
	l := &laid{}
	gap := it.gap * s.z
	x0 := it.indent(s)
	w := max(v.colW-x0, 50)
	var h float32
	switch it.kind {
	case kHeading:
		l.text, l.pills = v.textLayout(it.text, it.spans, v.f.head[it.level], s.head[it.level], s.headLH[it.level], w)
		l.tx, l.ty = x0, gap
		h = gap + l.text.Metrics().Height
		if it.level <= 2 {
			h += 10*s.z + 1
		}
	case kCode:
		top := gap
		if it.edge&1 != 0 {
			top += s.codeHeader + 12*s.z
		}
		l.text, _ = v.textLayout(it.text, it.spans, v.f.code, s.code, s.codeLH, max(w-2*s.codePadX, 20))
		l.tx, l.ty = x0+s.codePadX, top
		h = top + float32(it.lines)*s.codeLH
		if it.edge&2 != 0 {
			h += s.codePadB
		}
		if it.edge&1 != 0 {
			l.copyRect = RectF{v.colW - 64*s.z, gap + 6*s.z, v.colW - 8*s.z, gap + s.codeHeader - 6*s.z}
		}
	case kRow:
		v.tableColumns(it.tbl)
		f := v.f.table
		if it.num == 0 {
			f = v.f.tableHead
		}
		x := x0
		var rowH float32
		for c := range it.cells {
			cw := v.colWidth(it.tbl, c)
			cl, _ := v.textLayout(it.cells[c].text, it.cells[c].spans, f, s.table, s.tableLH, max(cw-2*s.cellPadX, 10))
			if c < len(it.tbl.align) {
				cl.SetTextAlignment([]uint32{0, 2, 1}[it.tbl.align[c]])
			}
			l.cells = append(l.cells, cl)
			l.cellX = append(l.cellX, x+s.cellPadX)
			rowH = max(rowH, cl.Metrics().Height)
			x += cw
		}
		l.ty = gap + s.cellPadY
		h = gap + max(rowH, s.tableLH) + 2*s.cellPadY
	case kRule:
		h = gap + 10*s.z
	case kImage:
		img := it.img
		if !img.probed {
			img.probed = true
			if img.path != "" {
				img.w, img.h, img.ok = imageSize(img.path)
			}
		}
		l.imgW, l.imgH = v.imageBox(it, w)
		l.tx, l.ty = x0, gap
		h = gap + l.imgH
	case kAlertTitle:
		l.text, _ = v.textLayout(it.text, nil, v.f.alert, s.body, s.bodyLH, w)
		l.tx, l.ty = x0, gap
		h = gap + l.text.Metrics().Height
	default:
		l.text, l.pills = v.textLayout(it.text, it.spans, v.f.body, s.body, s.bodyLH, w)
		l.tx, l.ty = x0, gap
		h = gap + l.text.Metrics().Height
	}
	if it.marker == mNumber {
		u := utf16.Encode([]rune(itoa(int(it.num)) + "."))
		l.num, _ = v.textLayout(u, nil, v.f.body, s.body, s.bodyLH, 60*s.z)
		l.num.SetTextAlignment(1) // 右对齐
		l.num.SetMaxWidth(s.listIndent - 8*s.z)
	}
	it.h = h
	it.hg = v.gen
	return l
}

// imageBox 返回图片的显示尺寸（DIP）：按图片像素当作 DIP，太宽时等比缩到栏宽。
// 读不到的图片显示成一行占位。
func (v *view) imageBox(it *item, avail float32) (float32, float32) {
	img := it.img
	if !img.ok {
		return avail, 44 * v.sz.z
	}
	w := float32(img.w) * v.sz.z
	h := float32(img.h) * v.sz.z
	if w > avail {
		h = h * avail / w
		w = avail
	}
	return w, max(h, 1)
}

// textLayout 建立一段文字的布局并套用样式区间，返回行内代码的底色矩形。
func (v *view) textLayout(text []uint16, spans []span, f *TextFormat, size, lh, w float32) (*TextLayout, []RectF) {
	tl, err := dw.CreateTextLayout(text, f, w, 1e7)
	if err != nil {
		fail(err)
	}
	tl.SetLineSpacing(lh, baseline(size, lh))
	var pills []RectF
	for _, sp := range spans {
		st := sp.style
		if st&stBold != 0 {
			tl.SetFontWeight(weightBold, sp.start, sp.n)
		}
		if st&stItalic != 0 {
			tl.SetFontStyle(styleItalic, sp.start, sp.n)
		}
		if st&stStrike != 0 {
			tl.SetStrikethrough(true, sp.start, sp.n)
			tl.SetDrawingEffect(v.brush[bMuted], sp.start, sp.n)
		}
		if st&stCode != 0 {
			tl.SetFontFamily(v.f.codeFamily, sp.start, sp.n)
			tl.SetFontSize(size*0.87, sp.start, sp.n)
		}
		if st&stLink != 0 {
			tl.SetDrawingEffect(v.brush[bAccent], sp.start, sp.n)
		}
		if tok := tokOf(st); tok != tkNone {
			tl.SetDrawingEffect(v.brush[bSyntax0+int(tok)], sp.start, sp.n)
		}
	}
	for _, sp := range spans {
		if sp.style&stCode == 0 {
			continue
		}
		var buf [16]HitTestMetrics
		for _, m := range tl.HitTestTextRange(sp.start, sp.n, buf[:]) {
			ph := size * 1.42
			top := m.Top + (m.Height-ph)/2 + size*0.03
			pills = append(pills, RectF{m.Left, top, m.Left + m.Width, top + ph})
		}
	}
	return tl, pills
}

// tableColumns 按内容算出表格的列宽：放得下时用自然宽度，放不下时在最小宽度之上按比例分配。
func (v *view) tableColumns(t *table) {
	if t.colGen == v.gen {
		return
	}
	s := &v.sz
	ncol := 0
	for _, r := range t.rows {
		ncol = max(ncol, len(r.cells))
	}
	nat := make([]float32, ncol)
	mn := make([]float32, ncol)
	sample := t.rows[:min(len(t.rows), 200)]
	for ri, r := range sample {
		f := v.f.table
		if ri == 0 {
			f = v.f.tableHead
		}
		for c, cl := range r.cells {
			tl, _ := v.textLayout(cl.text, cl.spans, f, s.table, s.tableLH, 1e5)
			nat[c] = max(nat[c], tl.Metrics().WidthWithTrailing)
			mn[c] = max(mn[c], tl.MinWidth())
			tl.Release()
		}
	}
	avail := max(v.colW-t.rows[0].indent(s), 100)
	var sumNat, sumMin float32
	for c := range nat {
		nat[c] = max(nat[c]+2*s.cellPadX+2, 48*s.z)
		mn[c] = min(max(mn[c]+2*s.cellPadX+2, 48*s.z), nat[c])
		sumNat += nat[c]
		sumMin += mn[c]
	}
	w := make([]float32, ncol)
	switch {
	case sumNat <= avail:
		copy(w, nat)
	case sumMin >= avail:
		for c := range w {
			w[c] = mn[c] * avail / sumMin
		}
	default:
		extra := avail - sumMin
		for c := range w {
			w[c] = mn[c] + extra*(nat[c]-mn[c])/(sumNat-sumMin)
		}
	}
	t.colW = w
	t.colGen = v.gen
}

func (v *view) colWidth(t *table, c int) float32 {
	if c < len(t.colW) {
		return t.colW[c]
	}
	return 60 * v.sz.z
}

func (v *view) tableWidth(t *table) float32 {
	var w float32
	for _, c := range t.colW {
		w += c
	}
	return w
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
