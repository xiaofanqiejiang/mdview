package main

// DirectWrite 的最小绑定。虚表序号按 dwrite.h 中的声明顺序。
// 字体由系统的字体缓存服务以内存映射共享，不复制进本进程的堆。

import (
	"syscall"
	"unsafe"
)

var (
	modDWrite         = syscall.NewLazyDLL("dwrite.dll")
	procDWriteFactory = modDWrite.NewProc("DWriteCreateFactory")
	iidIDWriteFactory = GUID{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
)

type DWFactory struct{ IUnknown }
type TextFormat struct{ IUnknown }
type TextLayout struct{ IUnknown }
type FontCollection struct{ IUnknown }

const (
	weightNormal   = 400
	weightSemiBold = 600
	weightBold     = 700
	styleNormal    = 0
	styleItalic    = 2
	stretchNormal  = 5
)

type TextMetrics struct {
	Left, Top, Width, WidthWithTrailing, Height, LayoutWidth, LayoutHeight float32
	MaxBidiDepth, LineCount                                                uint32
}

type HitTestMetrics struct {
	TextPosition, Length     uint32
	Left, Top, Width, Height float32
	BidiLevel                uint32
	IsText, IsTrimmed        int32
}

type LineMetrics struct {
	Length, TrailingWhitespace, NewlineLength uint32
	Height, Baseline                          float32
	IsTrimmed                                 int32
}

func newDWFactory() (*DWFactory, error) {
	var f *DWFactory
	r, _, _ := procDWriteFactory.Call(0 /* SHARED */, uintptr(unsafe.Pointer(&iidIDWriteFactory)), uintptr(unsafe.Pointer(&f)))
	return f, hr(r, "DWriteCreateFactory")
}

func (f *DWFactory) SystemFonts() *FontCollection {
	var c *FontCollection
	f.call2(3, uintptr(unsafe.Pointer(&c)), 0)
	return c
}

// HasFamily：IDWriteFontCollection 第 5 号 FindFamilyName。
func (c *FontCollection) HasFamily(name string) bool {
	var idx uint32
	var exists int32
	c.call3(5, uintptr(unsafe.Pointer(utf16z(name))), uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&exists)))
	return exists != 0
}

// CreateTextFormat：15 号。参数依次是字体族、字体集合、粗细、样式、拉伸、字号、区域。
func (f *DWFactory) CreateTextFormat(family string, weight, style uint32, size float32, locale string) (*TextFormat, error) {
	var tf *TextFormat
	r, _, _ := syscall.SyscallN(f.vtbl[15], uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(utf16z(family))), 0, uintptr(weight), uintptr(style), stretchNormal,
		f32(size), uintptr(unsafe.Pointer(utf16z(locale))), uintptr(unsafe.Pointer(&tf)))
	return tf, hr(r, "CreateTextFormat")
}

// CreateTextLayout：18 号。text 是 UTF-16，不含结尾的 0。
func (f *DWFactory) CreateTextLayout(text []uint16, tf *TextFormat, maxW, maxH float32) (*TextLayout, error) {
	var l *TextLayout
	p := &emptyText[0]
	if len(text) > 0 {
		p = &text[0]
	}
	r, _, _ := syscall.SyscallN(f.vtbl[18], uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(p)), uintptr(len(text)), uintptr(unsafe.Pointer(tf)),
		f32(maxW), f32(maxH), uintptr(unsafe.Pointer(&l)))
	return l, hr(r, "CreateTextLayout")
}

// IDWriteTextFormat（IDWriteTextLayout 也继承这些）。

func (t *TextFormat) SetWordWrapping(mode uint32) { t.call1(5, uintptr(mode)) }

// SetLineSpacing：10 号，method 1 = UNIFORM，单位 DIP。
func (t *TextFormat) SetLineSpacing(spacing, baseline float32) {
	t.call3(10, 1, f32(spacing), f32(baseline))
}

func (t *TextFormat) SetTextAlignment(a uint32) { t.call1(3, uintptr(a)) }

// IDWriteTextLayout 自己的方法从 28 号起。

func (l *TextLayout) SetMaxWidth(w float32) { l.call1(28, f32(w)) }

func (l *TextLayout) SetLineSpacing(spacing, baseline float32) {
	l.call3(10, 1, f32(spacing), f32(baseline))
}

func (l *TextLayout) SetFontFamily(name *uint16, start, n uint32) {
	l.call2(31, uintptr(unsafe.Pointer(name)), rng(start, n))
}

func (l *TextLayout) SetFontWeight(w uint32, start, n uint32) { l.call2(32, uintptr(w), rng(start, n)) }

func (l *TextLayout) SetFontStyle(s uint32, start, n uint32) { l.call2(33, uintptr(s), rng(start, n)) }

func (l *TextLayout) SetFontSize(size float32, start, n uint32) {
	l.call2(35, f32(size), rng(start, n))
}

func (l *TextLayout) SetUnderline(on bool, start, n uint32) { l.call2(36, b2u(on), rng(start, n)) }

func (l *TextLayout) SetStrikethrough(on bool, start, n uint32) { l.call2(37, b2u(on), rng(start, n)) }

// SetDrawingEffect：38 号。D2D 绘制时把 ID2D1Brush 当作这一段文字的颜色。
func (l *TextLayout) SetDrawingEffect(b *Brush, start, n uint32) {
	l.call2(38, uintptr(unsafe.Pointer(b)), rng(start, n))
}

func (l *TextLayout) Metrics() TextMetrics {
	var m TextMetrics
	l.call1(60, uintptr(unsafe.Pointer(&m)))
	return m
}

// LineMetrics：59 号。返回第一行的度量（用来对齐列表符号和第一行文字）。
// 行数超过缓冲区时返回 E_NOT_SUFFICIENT_BUFFER 且不保证填写，所以按实际行数重试一次。
func (l *TextLayout) FirstLine() LineMetrics {
	var small [4]LineMetrics
	var n uint32
	if int32(l.call3(59, uintptr(unsafe.Pointer(&small[0])), 4, uintptr(unsafe.Pointer(&n)))) >= 0 || n == 0 {
		return small[0]
	}
	buf := make([]LineMetrics, n)
	l.call3(59, uintptr(unsafe.Pointer(&buf[0])), uintptr(n), uintptr(unsafe.Pointer(&n)))
	return buf[0]
}

// HitTestPoint：64 号。返回点所在的文字位置和是否落在文字上。
func (l *TextLayout) HitTestPoint(x, y float32) (pos uint32, inside bool, trailing bool) {
	var tr, in int32
	var m HitTestMetrics
	l.call(64, f32(x), f32(y), uintptr(unsafe.Pointer(&tr)), uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&m)))
	return m.TextPosition, in != 0, tr != 0
}

// HitTestTextPosition：65 号。返回文字位置的光标坐标。
func (l *TextLayout) HitTestTextPosition(pos uint32, trailing bool) (x, y float32, m HitTestMetrics) {
	l.call(65, uintptr(pos), b2u(trailing), uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&m)))
	return
}

// HitTestTextRange：66 号。返回一段文字占用的矩形（跨行时有多个）。
func (l *TextLayout) HitTestTextRange(start, n uint32, buf []HitTestMetrics) []HitTestMetrics {
	var count uint32
	r := l.call(66, uintptr(start), uintptr(n), f32(0), f32(0),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&count)))
	if int32(r) < 0 {
		return buf[:0]
	}
	return buf[:min(int(count), len(buf))]
}

var emptyText = []uint16{0}

// 以下几个 IDWriteTextFormat 的方法在 IDWriteTextLayout 上同样可用（继承）。

func (l *TextLayout) SetWordWrapping(mode uint32) { l.call1(5, uintptr(mode)) }

func (l *TextLayout) SetTextAlignment(a uint32) { l.call1(3, uintptr(a)) }

// SetParagraphAlignment：4 号，2 = 垂直居中。
func (l *TextLayout) SetParagraphAlignment(a uint32) { l.call1(4, uintptr(a)) }

// MinWidth：63 号 DetermineMinWidth，最长的不可断开片段的宽度。
func (l *TextLayout) MinWidth() float32 {
	var w float32
	l.call1(63, uintptr(unsafe.Pointer(&w)))
	return w
}

func b2u(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
