// mdview：省内存的 Markdown 阅读器。
//
// 窗口用 Win32，文字由 DirectWrite 排版（字体由系统共享，不复制进本进程），Direct2D 在 CPU 上
// 绘制。只为视口附近的块保留排版结果，其余块只留高度，所以内存几乎不随文档变大而增长。
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"unsafe"
)

func init() { runtime.LockOSThread() }

var (
	d2d *D2DFactory
	dw  *DWFactory
)

func fail(err error) {
	msg := utf16z(err.Error())
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(utf16z("mdview"))), 0x10)
	os.Exit(1)
}

func main() {
	bench := flag.Bool("bench", false, "测量模式：显示后自动从头滚到尾，各阶段写入 phase 文件")
	noScroll := flag.Bool("noscroll", false, "测量模式下不滚动")
	gpu := flag.Bool("gpu", false, "用显卡绘制（默认用 CPU 绘制，内存更少）")
	at := flag.Float64("at", 0, "打开后滚动到这个位置（DIP），截图检查用")
	themeName := flag.String("theme", "", "使用指定主题，例如 Nord")
	toc := flag.Bool("toc", false, "打开目录")
	findQ := flag.String("find", "", "打开后查找这段文字")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "用法：mdview [-gpu] [文件.md]")
	}
	flag.Parse()

	// 解析后的文档常驻内存，GC 目标设低一些，空闲时堆不会涨到存活数据的两倍。
	debug.SetGCPercent(50)

	pSetDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	var err error
	if d2d, err = newD2DFactory(); err != nil {
		fail(err)
	}
	if dw, err = newDWFactory(); err != nil {
		fail(err)
	}
	pickFamilies()
	initWIC()

	inst, _, _ := pGetModuleHandleW.Call(0)
	a := &app{bench: *bench, noScroll: *noScroll}
	a.cursorArrow, _, _ = pLoadCursorW.Call(0, idcArrow)
	a.cursorHand, _, _ = pLoadCursorW.Call(0, idcHand)
	a.cursorBeam, _, _ = pLoadCursorW.Call(0, idcIBeam)
	icon, _, _ := user32.NewProc("LoadIconW").Call(inst, 1)

	cls := utf16z("mdview")
	wc := wndClassEx{Style: csDblClks, WndProc: syscall.NewCallback(wndProc), Instance: inst,
		Cursor: a.cursorArrow, ClassName: cls, Icon: icon, IconSm: icon}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	w, h := uintptr(1280), uintptr(900)
	if !*bench {
		dpi, _, _ := user32.NewProc("GetDpiForSystem").Call()
		w, h = 1100*dpi/96, 880*dpi/96
	}
	hwnd, _, _ := pCreateWindowExW.Call(0x10 /* WS_EX_ACCEPTFILES */, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(utf16z("mdview"))),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, w, h, 0, 0, inst, 0)
	if hwnd == 0 {
		fail(fmt.Errorf("CreateWindowEx 失败"))
	}
	a.hwnd = hwnd
	rtType := uint32(rtTypeSoftware)
	if *gpu {
		rtType = rtTypeDefault
	}
	a.view = newView(hwnd, rtType)
	loadSettings(a.view)
	for i, p := range palettes {
		if strings.EqualFold(p.name, *themeName) {
			a.view.pal = i
		}
	}
	if *toc {
		a.view.toc.open = true
	}
	theApp = a
	useDarkTitleBar(hwnd, palettes[a.view.pal].dark)
	pDragAcceptFiles.Call(hwnd, 1)

	cw, ch := clientSize(hwnd)
	a.view.resize(cw, ch)
	if flag.NArg() > 0 {
		a.open(flag.Arg(0))
	} else {
		a.showWelcome()
	}
	if *at > 0 {
		a.view.setScrollY(float32(*at))
	}
	if *findQ != "" {
		v := a.view
		v.find.open, v.find.query = true, []rune(*findQ)
		v.find.search(v)
		v.find.reveal(v)
	}
	pSetTimer.Call(hwnd, timerWatch, 800, 0)
	pShowWindow.Call(hwnd, swShow)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
