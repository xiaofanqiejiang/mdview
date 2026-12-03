package main

// 不用 cgo 直接调用 COM：对象的第一个字段是虚表指针，按序号取出函数地址再调用。
// Windows x64 调用约定中前 4 个参数走 RCX/RDX/R8/R9 或 XMM0-3；Go 的 syscall 会把前 4 个
// 整数参数同时放进 XMM0-3，所以 float32 按位转成 uintptr 传入即可，第 5 个起在栈上同样成立。

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

// IUnknown 是所有 COM 对象的公共头部。
type IUnknown struct {
	vtbl *[512]uintptr
}

func (o *IUnknown) call(idx int, args ...uintptr) uintptr {
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(unsafe.Pointer(o)))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[idx], all...)
	return r
}

// call0 到 call6 避免可变参数分配切片，用在每帧都会调用的绘制方法上。
func (o *IUnknown) call1(idx int, a uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[idx], uintptr(unsafe.Pointer(o)), a)
	return r
}

func (o *IUnknown) call2(idx int, a, b uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[idx], uintptr(unsafe.Pointer(o)), a, b)
	return r
}

func (o *IUnknown) call3(idx int, a, b, c uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[idx], uintptr(unsafe.Pointer(o)), a, b, c)
	return r
}

func (o *IUnknown) call4(idx int, a, b, c, d uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[idx], uintptr(unsafe.Pointer(o)), a, b, c, d)
	return r
}

func (o *IUnknown) Release() {
	if o != nil {
		o.call(2)
	}
}

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func hr(r uintptr, what string) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08X", what, uint32(r))
	}
	return nil
}

func f32(x float32) uintptr { return uintptr(math.Float32bits(x)) }

// pt 把两个 float32 打包成一个 8 字节的值，用于按值传递的 D2D1_POINT_2F 等结构。
func pt(x, y float32) uintptr {
	return uintptr(math.Float32bits(x)) | uintptr(math.Float32bits(y))<<32
}

// rng 打包按值传递的 DWRITE_TEXT_RANGE。
func rng(start, length uint32) uintptr { return uintptr(start) | uintptr(length)<<32 }

func utf16z(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// 各类对象的 Release 允许空指针，释放可选的成员时不用逐个判断。
func (t *TextLayout) Release() {
	if t != nil {
		t.IUnknown.Release()
	}
}

func (t *TextFormat) Release() {
	if t != nil {
		t.IUnknown.Release()
	}
}

func (b *Brush) Release() {
	if b != nil {
		b.IUnknown.Release()
	}
}

func (t *RenderTarget) Release() {
	if t != nil {
		t.IUnknown.Release()
	}
}

func (c *FontCollection) Release() {
	if c != nil {
		c.IUnknown.Release()
	}
}
