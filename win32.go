package main

// Win32 窗口所需的系统调用和结构。

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pShowWindow             = user32.NewProc("ShowWindow")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pValidateRect           = user32.NewProc("ValidateRect")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pLoadCursorW            = user32.NewProc("LoadCursorW")
	pSetCursor              = user32.NewProc("SetCursor")
	pSetTimer               = user32.NewProc("SetTimer")
	pKillTimer              = user32.NewProc("KillTimer")
	pGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	pSetDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetWindowTextW         = user32.NewProc("SetWindowTextW")
	pGetKeyState            = user32.NewProc("GetKeyState")
	pSetCapture             = user32.NewProc("SetCapture")
	pReleaseCapture         = user32.NewProc("ReleaseCapture")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pOpenClipboard          = user32.NewProc("OpenClipboard")
	pEmptyClipboard         = user32.NewProc("EmptyClipboard")
	pSetClipboardData       = user32.NewProc("SetClipboardData")
	pCloseClipboard         = user32.NewProc("CloseClipboard")
	pTrackMouseEvent        = user32.NewProc("TrackMouseEvent")
	pGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	pGlobalLock             = kernel32.NewProc("GlobalLock")
	pGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
	pDragAcceptFiles        = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW         = shell32.NewProc("DragQueryFileW")
	pDragFinish             = shell32.NewProc("DragFinish")
	pShellExecuteW          = shell32.NewProc("ShellExecuteW")
	pGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
	pDwmSetWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmSetCursor     = 0x0020
	wmKeyDown       = 0x0100
	wmChar          = 0x0102
	wmTimer         = 0x0113
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmMouseWheel    = 0x020A
	wmDropFiles     = 0x0233
	wmMouseLeave    = 0x02A3
	wmDpiChanged    = 0x02E0
	wmApp           = 0x8000

	wsOverlappedWindow = 0x00CF0000
	cwUseDefault       = 0x80000000
	csDblClks          = 0x0008
	idcArrow           = 32512
	idcHand            = 32649
	idcIBeam           = 32513
	swShow             = 5
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

func loword(v uintptr) int32 { return int32(int16(v & 0xffff)) }
func hiword(v uintptr) int32 { return int32(int16((v >> 16) & 0xffff)) }

func keyDown(vk int) bool {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

func clientSize(hwnd uintptr) (int32, int32) {
	var r rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r.Right - r.Left, r.Bottom - r.Top
}

func invalidate(hwnd uintptr) { pInvalidateRect.Call(hwnd, 0, 0) }

func setTitle(hwnd uintptr, s string) {
	pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(utf16z(s))))
}

// useDarkTitleBar 让标题栏跟随深色主题（DWMWA_USE_IMMERSIVE_DARK_MODE = 20）。
func useDarkTitleBar(hwnd uintptr, dark bool) {
	v := int32(0)
	if dark {
		v = 1
	}
	pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&v)), 4)
}

// setClipboardText 把 UTF-16 文字放进剪贴板（CF_UNICODETEXT = 13，GMEM_MOVEABLE = 2）。
func setClipboardText(hwnd uintptr, s string) {
	u, _ := syscall.UTF16FromString(s)
	if r, _, _ := pOpenClipboard.Call(hwnd); r == 0 {
		return
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	h, _, _ := pGlobalAlloc.Call(2, uintptr(len(u)*2))
	if h == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(h)
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	pGlobalUnlock.Call(h)
	pSetClipboardData.Call(13, h)
}

type openFileName struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	Reserved      uintptr
	Reserved2     uint32
	FlagsEx       uint32
}

// openFileDialog 弹出系统的打开文件对话框，取消时返回空字符串。
func openFileDialog(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	filter := syscall.StringToUTF16("Markdown (*.md;*.markdown)\x00*.md;*.markdown;*.mdown;*.mkd\x00所有文件\x00*.*\x00\x00")
	ofn := openFileName{
		Owner:   hwnd,
		Filter:  &filter[0],
		File:    &buf[0],
		MaxFile: uint32(len(buf)),
		Flags:   0x00001000 | 0x00000800 | 0x00080000, // FILEMUSTEXIST | PATHMUSTEXIST | EXPLORER
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func shellOpen(target string) {
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16z("open"))), uintptr(unsafe.Pointer(utf16z(target))), 0, 0, 1)
}
