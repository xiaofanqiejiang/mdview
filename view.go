package main

// 视图：滚动位置、绘制和后台测量。
//
// 滚动位置记成"锚点块 + 块内偏移"，而不是总的像素位置：上方的块从估计高度变成实测高度时，
// 看到的内容不会跳动。总高度只在画滚动条和拖动滚动条时才累加一次。

import (
	"time"
	"unicode/utf16"
)

type view struct {
	hwnd      uintptr
	dpi       float32
	rt        *RenderTarget
	rtType    uint32
	brush     [bCount]*Brush
	pal       int
	sz        sizes
	f         fonts
	zoom      float32
	gen       int32
	doc       *document
	cache     map[int]*laid
	anchor    int
	offset    float32 // 锚点块顶部在视口顶部之上多少 DIP；在第一块时可以为负（显示顶部留白）
	pending   float32 // 平滑滚动还没走完的距离
	viewW     float32
	viewH     float32
	left      float32 // 正文栏左边
	colW      float32 // 正文栏宽度
	measureAt int     // 后台测量的进度

	hoverLink  bool
	hoverCopy  int
	copiedAt   time.Time
	copiedItem int
	scrollHot  bool
	dragBar    bool
	dragGrab   float32

	sel    selection
	find   finder
	toc    tocState
	frames frameStats
}

type frameStats struct {
	n     int
	total time.Duration
	worst time.Duration
}

const (
	topPad    = 40
	bottomPad = 120
	maxColW   = 880
	tocW      = 280
)

func newView(hwnd uintptr, rtType uint32) *view {
	v := &view{hwnd: hwnd, rtType: rtType, zoom: 1, gen: 1, cache: map[int]*laid{}, copiedItem: -1, hoverCopy: -1}
	v.sz = makeSizes(1)
	v.f = makeFonts(v.sz)
	v.updateDpi()
	return v
}

func (v *view) updateDpi() {
	d, _, _ := pGetDpiForWindow.Call(v.hwnd)
	if d == 0 {
		d = 96
	}
	v.dpi = float32(d)
	if v.rt != nil {
		v.rt.SetDpi(v.dpi, v.dpi)
	}
}

func (v *view) px2dip(p int32) float32 { return float32(p) * 96 / v.dpi }

func (v *view) setDoc(d *document, keepPlace bool) {
	old := 0
	if v.doc != nil && keepPlace {
		old = v.anchor
	}
	v.flush()
	v.doc = d
	v.gen++
	v.measureAt = 0
	v.sel = selection{}
	v.find.matches = nil
	v.toc.build(d)
	v.anchor, v.offset = min(old, max(len(d.items)-1, 0)), 0
	if !keepPlace {
		v.offset = -topPad * v.sz.z
	}
	v.pending = 0
	v.clampScroll()
}

// flush 释放所有排好的块（换文档、换宽度、换缩放、重建绘制目标时）。
func (v *view) flush() {
	for k, l := range v.cache {
		l.release()
		delete(v.cache, k)
	}
}

func (v *view) setZoom(z float32) {
	z = min(max(z, 0.6), 2.5)
	if z == v.zoom {
		return
	}
	ratio := z / v.zoom
	v.zoom = z
	v.f.release()
	v.sz = makeSizes(z)
	v.f = makeFonts(v.sz)
	v.flush()
	v.offset *= ratio
	v.relayout()
}

// relayout 在宽度或缩放变化后让所有高度变回估计值，并重新开始后台测量。
func (v *view) relayout() {
	v.flush()
	v.gen++
	v.measureAt = 0
	v.clampScroll()
	invalidate(v.hwnd)
}

func (v *view) resize(wpx, hpx int32) {
	if v.rt != nil {
		v.rt.Resize(uint32(wpx), uint32(hpx))
	}
	w, h := v.px2dip(wpx), v.px2dip(hpx)
	v.viewH = h
	if w != v.viewW {
		v.viewW = w
		v.updateColumn()
	}
}

func (v *view) updateColumn() {
	area := v.viewW
	x := float32(0)
	if v.toc.open {
		x = tocW * v.sz.z
		area -= x
	}
	pad := 44 * v.sz.z
	col := min(area-2*pad, maxColW*v.sz.z)
	col = max(col, 200)
	left := x + max((area-col)/2, 16)
	if col != v.colW {
		v.colW = col
		v.left = left
		v.relayout()
	}
	v.left = left
}

// ---- 滚动 ----

func (v *view) totalHeight() float32 {
	h := (topPad + bottomPad) * v.sz.z
	for i := range v.doc.items {
		h += v.height(i)
	}
	return h
}

// scrollY 返回视口顶部在整篇文档中的位置。
func (v *view) scrollY() float32 {
	y := topPad * v.sz.z
	for i := 0; i < v.anchor; i++ {
		y += v.height(i)
	}
	return y + v.offset
}

func (v *view) setScrollY(y float32) {
	if v.doc == nil || len(v.doc.items) == 0 {
		return
	}
	y -= topPad * v.sz.z
	i := 0
	for i < len(v.doc.items)-1 && y >= v.height(i) {
		y -= v.height(i)
		i++
	}
	v.anchor, v.offset = i, y
	v.clampScroll()
}

func (v *view) scrollBy(d float32) {
	if v.doc == nil || len(v.doc.items) == 0 {
		return
	}
	v.offset += d
	for v.offset < 0 && v.anchor > 0 {
		v.anchor--
		v.offset += v.height(v.anchor)
	}
	for v.anchor < len(v.doc.items)-1 && v.offset >= v.height(v.anchor) {
		v.offset -= v.height(v.anchor)
		v.anchor++
	}
	v.clampScroll()
}

// atEnd 报告是否已经滚到底。
func (v *view) atEnd() bool {
	return v.remaining() <= v.viewH+0.5
}

// remaining 是从视口顶部到文档末尾（含底部留白）的高度。
func (v *view) remaining() float32 {
	r := bottomPad*v.sz.z - v.offset
	for i := v.anchor; i < len(v.doc.items); i++ {
		r += v.height(i)
		if r > v.viewH*2 {
			break
		}
	}
	return r
}

func (v *view) clampScroll() {
	if v.doc == nil || len(v.doc.items) == 0 {
		v.anchor, v.offset = 0, -topPad*v.sz.z
		return
	}
	if r := v.remaining(); r < v.viewH {
		// 末尾还空着一截：往回滚，但不越过开头。
		need := v.viewH - r
		v.offset -= need
		for v.offset < 0 && v.anchor > 0 {
			v.anchor--
			v.offset += v.height(v.anchor)
		}
	}
	if v.anchor == 0 && v.offset < -topPad*v.sz.z {
		v.offset = -topPad * v.sz.z
	}
}

// smoothBy 把滚动距离交给动画，按每帧走剩余距离的一部分。
func (v *view) smoothBy(d float32) {
	v.pending += d
	pSetTimer.Call(v.hwnd, timerAnim, 8, 0)
}

func (v *view) animate() bool {
	if v.pending == 0 {
		return false
	}
	step := v.pending * 0.35
	if abs32(v.pending) < 1 {
		step = v.pending
	}
	v.pending -= step
	before := v.scrollY()
	v.scrollBy(step)
	if v.scrollY() == before {
		v.pending = 0
	}
	return v.pending != 0
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// jumpTo 滚到第 i 块，让它出现在视口上部。
func (v *view) jumpTo(i int, above float32) {
	if v.doc == nil || i < 0 || i >= len(v.doc.items) {
		return
	}
	v.pending = 0
	v.anchor = i
	v.offset = v.doc.items[i].gap*v.sz.z - above
	v.scrollBy(0)
	invalidate(v.hwnd)
}

// ---- 后台测量 ----

// measureSome 在时间预算内实测一批只有估计高度的块，让滚动条越来越准。返回是否全部测完。
func (v *view) measureSome(budget time.Duration) bool {
	if v.doc == nil || v.rt == nil {
		return true
	}
	deadline := time.Now().Add(budget)
	n := len(v.doc.items)
	for v.measureAt < n {
		if v.doc.items[v.measureAt].hg != v.gen {
			v.measureItem(v.measureAt)
		}
		v.measureAt++
		if v.measureAt%16 == 0 && time.Now().After(deadline) {
			return false
		}
	}
	return true
}

// measureItem 实测一个块但不保留排版结果。滚动位置记在锚点块上，所以锚点之上的块
// 从估计变成实测时，看到的内容不动。
func (v *view) measureItem(i int) {
	if _, ok := v.cache[i]; ok {
		return
	}
	v.build(i).release()
}

// ---- 绘制 ----

func (v *view) ensureTarget() bool {
	if v.rt != nil {
		return true
	}
	w, h := clientSize(v.hwnd)
	if w <= 0 || h <= 0 {
		return false
	}
	rt, err := d2d.CreateHwndRenderTarget(v.hwnd, uint32(w), uint32(h), v.rtType)
	if err != nil {
		fail(err)
	}
	v.rt = rt
	rt.SetDpi(v.dpi, v.dpi)
	rt.SetTextAntialiasMode(0) // DEFAULT：按系统设置，通常是 ClearType
	cols := palettes[v.pal].colors()
	for i := range v.brush {
		v.brush[i], _ = rt.CreateSolidColorBrush(cols[i])
	}
	return true
}

func (v *view) dropTarget() {
	v.flush()
	for i, b := range v.brush {
		b.Release()
		v.brush[i] = nil
	}
	v.rt.Release()
	v.rt = nil
}

func (v *view) setPalette(i int) {
	v.pal = (i + len(palettes)) % len(palettes)
	if v.rt != nil {
		cols := palettes[v.pal].colors()
		for k, b := range v.brush {
			b.SetColor(cols[k])
		}
	}
	useDarkTitleBar(v.hwnd, palettes[v.pal].dark)
	invalidate(v.hwnd)
}

func (v *view) paint() {
	if !v.ensureTarget() {
		return
	}
	start := time.Now()
	t := v.rt
	t.BeginDraw()
	m := identity()
	t.SetTransform(&m)
	bg := palettes[v.pal].colors()[bBg]
	t.Clear(&bg)
	if v.doc != nil {
		v.drawDoc()
	}
	v.toc.draw(v)
	v.drawScrollbar()
	v.find.draw(v)
	if r := t.EndDraw(); r == errRecreateTarget {
		v.dropTarget()
		invalidate(v.hwnd)
	}
	d := time.Since(start)
	v.frames.n++
	v.frames.total += d
	v.frames.worst = max(v.frames.worst, d)
}

func (v *view) drawDoc() {
	items := v.doc.items
	if len(items) == 0 {
		return
	}
	y := -v.offset
	first := v.anchor
	last := first
	for i := first; i < len(items) && y < v.viewH; i++ {
		l := v.get(i)
		v.drawItem(i, l, v.left, y)
		y += items[i].h
		last = i
	}
	v.evict(first, last)
}

// evict 释放离视口较远的块的排版结果，只留高度。
func (v *view) evict(first, last int) {
	if len(v.cache) <= 160 {
		return
	}
	for k, l := range v.cache {
		if k < first-40 || k > last+40 {
			l.release()
			delete(v.cache, k)
		}
	}
}

func (v *view) drawItem(i int, l *laid, x, y float32) {
	it := &v.doc.items[i]
	s := &v.sz
	t := v.rt
	gap := it.gap * s.z
	right := x + v.colW
	ix := x + it.indent(s)

	// 引用的竖条：与上一块同属一个引用时从块顶画起，连成一条。
	for q := 0; q < int(it.quote); q++ {
		top := y + gap
		if prev := &v.doc.items[max(i-1, 0)]; i > 0 && int(prev.quote) > q && prev.qid == it.qid {
			top = y
		}
		b := v.brush[bBorder]
		if it.alert != alNone && q == int(it.quote)-1 {
			b = v.brush[bAlert0+int(it.alert)]
		}
		bx := x + float32(q)*s.quoteIndent
		t.FillRectangle(&RectF{bx, top, bx + 3.5*s.z, y + it.h}, b)
	}

	switch it.kind {
	case kCode:
		v.drawCodeBg(it, ix, right, y+gap, y+it.h)
		if it.edge&1 != 0 {
			v.drawCodeHeader(i, it, l, x, ix, right, y+gap)
		}
	case kRow:
		v.drawRow(it, l, ix, y+gap, y+it.h)
	case kRule:
		t.FillRectangle(&RectF{ix, y + gap + 4*s.z, right, y + gap + 6*s.z}, v.brush[bBorder])
	case kImage:
		v.drawImage(it, l, x+l.tx, y+l.ty)
	case kHeading:
		if it.level <= 2 {
			t.FillRectangle(&RectF{ix, y + it.h - 1, right, y + it.h}, v.brush[bBorder])
		}
	}

	v.sel.drawFor(v, i, l, x, y)
	v.find.drawFor(v, i, l, x, y)

	if l.text != nil {
		tx, ty := x+l.tx, y+l.ty
		for _, p := range l.pills {
			rr := RoundedRect{RectF{tx + p.Left - 1, ty + p.Top, tx + p.Right + 1, ty + p.Bottom}, 4 * s.z, 4 * s.z}
			t.FillRoundedRectangle(&rr, v.brush[bInlineBg])
		}
		t.DrawTextLayout(tx, ty, l.text, v.textBrush(it))
	}
	for c, cl := range l.cells {
		t.DrawTextLayout(x+l.cellX[c], y+l.ty, cl, v.brush[bFg])
	}
	if it.marker != mNone {
		v.drawMarker(it, l, ix, y+l.ty)
	}
}

func (v *view) drawImage(it *item, l *laid, x, y float32) {
	img := it.img
	s := &v.sz
	if img.ok && !l.bmpTried {
		l.bmpTried = true
		scale := v.dpi / 96
		l.bmp = loadBitmap(v.rt, img.path, max(int(l.imgW*scale+0.5), 1), max(int(l.imgH*scale+0.5), 1))
	}
	if l.bmp != nil {
		v.rt.DrawBitmap(l.bmp, &RectF{x, y, x + l.imgW, y + l.imgH})
		return
	}
	box := RoundedRect{RectF{x + 0.5, y + 0.5, x + l.imgW - 0.5, y + l.imgH - 0.5}, 6 * s.z, 6 * s.z}
	v.rt.FillRoundedRectangle(&box, v.brush[bSubtle])
	v.rt.DrawRoundedRectangle(&box, v.brush[bBorder], 1)
	alt := img.alt
	if alt == "" {
		alt = "图片"
	}
	note := "  ·  无法读取 " + img.url
	if img.path == "" {
		note = "  ·  " + img.url + "（点击在浏览器中打开）"
	}
	v.textLine("🖼  "+alt+note, x+14*s.z, y, l.imgW-28*s.z, l.imgH, v.brush[bMuted], false)
}

func (v *view) textBrush(it *item) *Brush {
	switch {
	case it.kind == kAlertTitle:
		return v.brush[bAlert0+int(it.alert)]
	case it.kind == kCode:
		return v.brush[bSyntax0]
	case it.quote > 0 && it.alert == alNone:
		return v.brush[bSecondary]
	}
	return v.brush[bFg]
}

func (v *view) drawMarker(it *item, l *laid, ix, textTop float32) {
	s := &v.sz
	t := v.rt
	lh, size := s.bodyLH, s.body
	if it.kind == kHeading {
		lh, size = s.headLH[it.level], s.head[it.level]
	}
	cy := textTop + baseline(size, lh) - size*0.33
	cx := ix - s.listIndent/2 - 2*s.z
	switch it.marker {
	case mDisc:
		t.FillEllipse(cx, cy, 2.8*s.z, 2.8*s.z, v.brush[bMuted])
	case mCircle:
		t.DrawEllipse(cx, cy, 2.6*s.z, 2.6*s.z, v.brush[bMuted], 1.2*s.z)
	case mSquare:
		r := 2.4 * s.z
		t.FillRectangle(&RectF{cx - r, cy - r, cx + r, cy + r}, v.brush[bMuted])
	case mNumber:
		if l.num != nil {
			t.DrawTextLayout(ix-s.listIndent, textTop, l.num, v.brush[bMuted])
		}
	case mTaskOpen, mTaskDone:
		r := 7.5 * s.z
		cx -= 2 * s.z
		box := RoundedRect{RectF{cx - r, cy - r, cx + r, cy + r}, 3.5 * s.z, 3.5 * s.z}
		if it.marker == mTaskDone {
			t.FillRoundedRectangle(&box, v.brush[bAccent])
			w := 1.8 * s.z
			t.DrawLine(cx-3.8*s.z, cy+0.2*s.z, cx-1.2*s.z, cy+2.8*s.z, v.brush[bBg], w)
			t.DrawLine(cx-1.2*s.z, cy+2.8*s.z, cx+4*s.z, cy-2.8*s.z, v.brush[bBg], w)
		} else {
			t.DrawRoundedRectangle(&box, v.brush[bMuted], 1.4*s.z)
		}
	}
}

// drawCodeBg 画代码块一段的底色和边框。被切成多段的代码块，只有第一段画上圆角、最后一段画下圆角。
func (v *view) drawCodeBg(it *item, x0, x1, y0, y1 float32) {
	s := &v.sz
	t := v.rt
	r := s.radius
	top, bottom := y0, y1
	if it.edge&1 == 0 {
		top -= r + 2
	}
	if it.edge&2 == 0 {
		bottom += r + 2
	}
	clip := RectF{x0 - 1, y0, x1 + 1, y1}
	t.PushAxisAlignedClip(&clip)
	rr := RoundedRect{RectF{x0, top, x1, bottom}, r, r}
	t.FillRoundedRectangle(&rr, v.brush[bCodeBg])
	rr.Rect = RectF{x0 + 0.5, top + 0.5, x1 - 0.5, bottom - 0.5}
	t.DrawRoundedRectangle(&rr, v.brush[bBorder], 1)
	t.PopAxisAlignedClip()
}

func (v *view) drawCodeHeader(i int, it *item, l *laid, x, x0, x1, y0 float32) {
	s := &v.sz
	t := v.rt
	h := s.codeHeader
	clip := RectF{x0, y0, x1, y0 + h}
	t.PushAxisAlignedClip(&clip)
	rr := RoundedRect{RectF{x0 + 0.5, y0 + 0.5, x1 - 0.5, y0 + h + s.radius}, s.radius, s.radius}
	t.FillRoundedRectangle(&rr, v.brush[bSurface])
	t.DrawRoundedRectangle(&rr, v.brush[bBorder], 1)
	t.PopAxisAlignedClip()
	t.FillRectangle(&RectF{x0, y0 + h - 1, x1, y0 + h}, v.brush[bBorder])

	lang := it.code.lang
	if lang == "" {
		lang = "text"
	}
	v.label(lang, x0+s.codePadX, y0, h, v.brush[bMuted], false)
	txt, b := "复制", v.brush[bMuted]
	if v.hoverCopy == i {
		b = v.brush[bFg]
	}
	if v.copiedItem == i && time.Since(v.copiedAt) < 1500*time.Millisecond {
		txt, b = "已复制 ✓", v.brush[bAlert0+alTip]
	}
	v.label(txt, x+l.copyRect.Left, y0, h, b, true)
}

// label 画一行小字，垂直居中在 [y, y+h]。right 为真时右对齐到 copyRect 的右边。
func (v *view) label(s string, x, y, h float32, b *Brush, alignRight bool) {
	z := v.sz.z
	u := utf16.Encode([]rune(s))
	w := float32(56) * z
	tl, err := dw.CreateTextLayout(u, v.f.small, w, h)
	if err != nil {
		return
	}
	defer tl.Release()
	tl.SetParagraphAlignment(2) // 垂直居中
	if alignRight {
		tl.SetTextAlignment(1)
	} else {
		tl.SetMaxWidth(400 * z)
	}
	v.rt.DrawTextLayout(x, y, tl, b)
}

func (v *view) drawRow(it *item, l *laid, x0, y0, y1 float32) {
	s := &v.sz
	t := v.rt
	tb := it.tbl
	w := v.tableWidth(tb)
	x1 := x0 + w
	r := s.radius
	first, last := it.edge&1 != 0, it.edge&2 != 0
	top, bottom := y0, y1
	if !first {
		top -= r + 2
	}
	if !last {
		bottom += r + 2
	}
	clip := RectF{x0 - 1, y0, x1 + 1, y1}
	t.PushAxisAlignedClip(&clip)
	var fill *Brush
	switch {
	case it.num == 0:
		fill = v.brush[bSurface]
	case it.num%2 == 0:
		fill = v.brush[bSubtle]
	}
	if fill != nil {
		rr := RoundedRect{RectF{x0, top, x1, bottom}, r, r}
		t.FillRoundedRectangle(&rr, fill)
	}
	rr := RoundedRect{RectF{x0 + 0.5, top + 0.5, x1 - 0.5, bottom - 0.5}, r, r}
	t.DrawRoundedRectangle(&rr, v.brush[bBorder], 1)
	t.PopAxisAlignedClip()
	if !last {
		t.FillRectangle(&RectF{x0, y1 - 1, x1, y1}, v.brush[bBorder])
	}
	cx := x0
	for c := 0; c < len(tb.colW)-1; c++ {
		cx += tb.colW[c]
		t.FillRectangle(&RectF{cx - 0.5, y0, cx + 0.5, y1}, v.brush[bBorder])
	}
}

// ---- 滚动条 ----

func (v *view) barGeom() (x, top, h float32, ok bool) {
	if v.doc == nil {
		return
	}
	total := v.totalHeight()
	if total <= v.viewH+1 {
		return
	}
	h = max(v.viewH*v.viewH/total, 36)
	top = (v.viewH - h) * min(max(v.scrollY()/(total-v.viewH), 0), 1)
	return v.viewW - 12, top, h, true
}

func (v *view) drawScrollbar() {
	x, top, h, ok := v.barGeom()
	if !ok {
		return
	}
	w := float32(6)
	b := v.brush[bScroll]
	if v.scrollHot || v.dragBar {
		w = 9
		b = v.brush[bScrollHot]
	}
	rr := RoundedRect{RectF{x + 10 - w - 2, top + 2, x + 8, top + h - 2}, w / 2, w / 2}
	v.rt.FillRoundedRectangle(&rr, b)
}

func (v *view) onBar(x, y float32) bool {
	return v.doc != nil && x >= v.viewW-16
}

func (v *view) dragBarTo(y float32) {
	_, _, h, ok := v.barGeom()
	if !ok {
		return
	}
	total := v.totalHeight()
	frac := min(max((y-v.dragGrab)/(v.viewH-h), 0), 1)
	v.pending = 0
	v.setScrollY(frac * (total - v.viewH))
	invalidate(v.hwnd)
}
