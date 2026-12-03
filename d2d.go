package main

// Direct2D 的最小绑定。虚表序号按 d2d1.h 中的声明顺序。

import (
	"syscall"
	"unsafe"
)

var (
	modD2D1           = syscall.NewLazyDLL("d2d1.dll")
	procD2D1Factory   = modD2D1.NewProc("D2D1CreateFactory")
	iidID2D1Factory   = GUID{0x06152247, 0x6f50, 0x465a, [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
	errRecreateTarget = uint32(0x8899000C) // D2DERR_RECREATE_TARGET
)

type ColorF struct{ R, G, B, A float32 }

type RectF struct{ Left, Top, Right, Bottom float32 }

type RoundedRect struct {
	Rect             RectF
	RadiusX, RadiusY float32
}

type Matrix3x2 struct{ M11, M12, M21, M22, Dx, Dy float32 }

type renderTargetProps struct {
	Type      uint32
	Format    uint32
	AlphaMode uint32
	DpiX      float32
	DpiY      float32
	Usage     uint32
	MinLevel  uint32
}

type hwndRenderTargetProps struct {
	Hwnd           uintptr
	Width, Height  uint32
	PresentOptions uint32
}

type D2DFactory struct{ IUnknown }
type RenderTarget struct{ IUnknown }
type Brush struct{ IUnknown }

const (
	rtTypeDefault  = 0
	rtTypeSoftware = 1
	rtTypeHardware = 2
)

func newD2DFactory() (*D2DFactory, error) {
	var f *D2DFactory
	r, _, _ := procD2D1Factory.Call(0, uintptr(unsafe.Pointer(&iidID2D1Factory)), 0, uintptr(unsafe.Pointer(&f)))
	return f, hr(r, "D2D1CreateFactory")
}

// CreateHwndRenderTarget：ID2D1Factory 第 14 号。
func (f *D2DFactory) CreateHwndRenderTarget(hwnd uintptr, w, h uint32, rtType uint32) (*RenderTarget, error) {
	props := renderTargetProps{Type: rtType, Format: 87 /* B8G8R8A8_UNORM */, AlphaMode: 3 /* IGNORE */}
	hp := hwndRenderTargetProps{Hwnd: hwnd, Width: w, Height: h}
	var rt *RenderTarget
	r := f.call3(14, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&hp)), uintptr(unsafe.Pointer(&rt)))
	return rt, hr(r, "CreateHwndRenderTarget")
}

// ID2D1RenderTarget 的方法（ID2D1Resource 之后从 4 号起）。

func (t *RenderTarget) CreateSolidColorBrush(c ColorF) (*Brush, error) {
	var b *Brush
	r := t.call3(8, uintptr(unsafe.Pointer(&c)), 0, uintptr(unsafe.Pointer(&b)))
	return b, hr(r, "CreateSolidColorBrush")
}

func (t *RenderTarget) DrawLine(x0, y0, x1, y1 float32, b *Brush, width float32) {
	syscall.SyscallN(t.vtbl[15], uintptr(unsafe.Pointer(t)), pt(x0, y0), pt(x1, y1), uintptr(unsafe.Pointer(b)), f32(width), 0)
}

func (t *RenderTarget) DrawRectangle(r *RectF, b *Brush, width float32) {
	t.call4(16, uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(b)), f32(width), 0)
}

func (t *RenderTarget) FillRectangle(r *RectF, b *Brush) {
	t.call2(17, uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(b)))
}

func (t *RenderTarget) DrawRoundedRectangle(r *RoundedRect, b *Brush, width float32) {
	t.call4(18, uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(b)), f32(width), 0)
}

func (t *RenderTarget) FillRoundedRectangle(r *RoundedRect, b *Brush) {
	t.call2(19, uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(b)))
}

func (t *RenderTarget) FillEllipse(cx, cy, rx, ry float32, b *Brush) {
	e := struct{ X, Y, RX, RY float32 }{cx, cy, rx, ry}
	t.call2(21, uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(b)))
}

func (t *RenderTarget) DrawEllipse(cx, cy, rx, ry float32, b *Brush, width float32) {
	e := struct{ X, Y, RX, RY float32 }{cx, cy, rx, ry}
	t.call4(20, uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(b)), f32(width), 0)
}

// DrawTextLayout：28 号。options 4 = D2D1_DRAW_TEXT_OPTIONS_CLIP 之外的 ENABLE_COLOR_FONT（彩色 emoji）。
func (t *RenderTarget) DrawTextLayout(x, y float32, l *TextLayout, b *Brush) {
	t.call4(28, pt(x, y), uintptr(unsafe.Pointer(l)), uintptr(unsafe.Pointer(b)), 4)
}

func (t *RenderTarget) SetTransform(m *Matrix3x2) { t.call1(30, uintptr(unsafe.Pointer(m))) }

func (t *RenderTarget) SetTextAntialiasMode(mode uint32) { t.call1(34, uintptr(mode)) }

func (t *RenderTarget) PushAxisAlignedClip(r *RectF) { t.call2(45, uintptr(unsafe.Pointer(r)), 0) }

func (t *RenderTarget) PopAxisAlignedClip() { t.call(46) }

func (t *RenderTarget) Clear(c *ColorF) { t.call1(47, uintptr(unsafe.Pointer(c))) }

func (t *RenderTarget) BeginDraw() { t.call(48) }

func (t *RenderTarget) EndDraw() uint32 { return uint32(t.call2(49, 0, 0)) }

func (t *RenderTarget) SetDpi(x, y float32) { t.call2(51, f32(x), f32(y)) }

// Resize：ID2D1HwndRenderTarget 第 58 号。
func (t *RenderTarget) Resize(w, h uint32) {
	s := struct{ W, H uint32 }{w, h}
	t.call1(58, uintptr(unsafe.Pointer(&s)))
}

// SetColor：ID2D1SolidColorBrush 第 8 号。
func (b *Brush) SetColor(c ColorF) { b.call1(8, uintptr(unsafe.Pointer(&c))) }

func identity() Matrix3x2 { return Matrix3x2{M11: 1, M22: 1} }
