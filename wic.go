package main

// 用 Windows 自带的 WIC 解码本地图片。只读图片头得到尺寸用来排版；真正显示时才按显示所需的
// 像素缩小解码，交给 Direct2D 画。离开视口附近的图片立即释放位图。

import (
	"syscall"
	"unsafe"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	pCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	pCoCreateInstance    = ole32.NewProc("CoCreateInstance")
	clsidWICFactory      = GUID{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
	iidIWICFactory       = GUID{0xec5ec8a9, 0xc395, 0x4314, [8]byte{0x9c, 0x77, 0x54, 0xd7, 0xa9, 0x35, 0xff, 0x70}}
	guidPixelFormatPBGRA = GUID{0x6fddc324, 0x4e03, 0x4bfe, [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x10}}
	wic                  *IUnknown
)

type Bitmap struct{ IUnknown }

func (b *Bitmap) Release() {
	if b != nil {
		b.IUnknown.Release()
	}
}

func initWIC() {
	pCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	r, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidWICFactory)), 0, 1,
		uintptr(unsafe.Pointer(&iidIWICFactory)), uintptr(unsafe.Pointer(&wic)))
	if int32(r) < 0 {
		wic = nil
	}
}

// openFrame 打开图片的第一帧。调用方负责释放返回的两个对象。
func openFrame(path string) (decoder, frame *IUnknown, ok bool) {
	if wic == nil {
		return nil, nil, false
	}
	r := wic.call(3, uintptr(unsafe.Pointer(utf16z(path))), 0, 0x80000000, 0, uintptr(unsafe.Pointer(&decoder)))
	if int32(r) < 0 || decoder == nil {
		return nil, nil, false
	}
	if r := decoder.call2(13, 0, uintptr(unsafe.Pointer(&frame))); int32(r) < 0 || frame == nil {
		decoder.Release()
		return nil, nil, false
	}
	return decoder, frame, true
}

// imageSize 只读图片头，返回像素尺寸。
func imageSize(path string) (int, int, bool) {
	dec, frame, ok := openFrame(path)
	if !ok {
		return 0, 0, false
	}
	defer dec.Release()
	defer frame.Release()
	var w, h uint32
	frame.call2(3, uintptr(unsafe.Pointer(&w)), uintptr(unsafe.Pointer(&h)))
	return int(w), int(h), w > 0 && h > 0
}

// loadBitmap 把图片缩放到 w×h 像素解码，生成绘制目标可用的位图。
func loadBitmap(rt *RenderTarget, path string, w, h int) *Bitmap {
	dec, frame, ok := openFrame(path)
	if !ok {
		return nil
	}
	defer dec.Release()
	defer frame.Release()
	var scaler *IUnknown
	if r := wic.call1(11, uintptr(unsafe.Pointer(&scaler))); int32(r) < 0 {
		return nil
	}
	defer scaler.Release()
	if r := scaler.call4(8, uintptr(unsafe.Pointer(frame)), uintptr(w), uintptr(h), 3 /* Fant */); int32(r) < 0 {
		return nil
	}
	var conv *IUnknown
	if r := wic.call1(10, uintptr(unsafe.Pointer(&conv))); int32(r) < 0 {
		return nil
	}
	defer conv.Release()
	if r := conv.call(8, uintptr(unsafe.Pointer(scaler)), uintptr(unsafe.Pointer(&guidPixelFormatPBGRA)), 0, 0, 0, 0); int32(r) < 0 {
		return nil
	}
	var bmp *Bitmap
	// ID2D1RenderTarget::CreateBitmapFromWicBitmap：5 号。
	if r := rt.call3(5, uintptr(unsafe.Pointer(conv)), 0, uintptr(unsafe.Pointer(&bmp))); int32(r) < 0 {
		return nil
	}
	return bmp
}

// DrawBitmap：ID2D1RenderTarget 第 26 号，插值方式 1 = 线性。
func (t *RenderTarget) DrawBitmap(b *Bitmap, dst *RectF) {
	t.call(26, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(dst)), f32(1), 1, 0)
}
