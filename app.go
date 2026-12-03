package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	timerAnim    = 1
	timerWatch   = 2
	timerMeasure = 3
	timerBench   = 4
	timerIdle    = 5
	timerRepaint = 6
)

type app struct {
	hwnd    uintptr
	view    *view
	path    string
	modTime time.Time
	size    int64

	bench       bool
	noScroll    bool
	benchAt     time.Time
	benchStep   int
	parseDur    time.Duration
	jumpStats   frameStats
	smoothStats frameStats
	shown       bool
	measured    bool

	cursorArrow, cursorHand, cursorBeam uintptr
}

var theApp *app

func (a *app) open(path string) {
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	src, err := os.ReadFile(path)
	if err != nil {
		a.showMessage("无法打开文件", err.Error())
		return
	}
	st, _ := os.Stat(path)
	same := path == a.path
	a.path = path
	if st != nil {
		a.modTime, a.size = st.ModTime(), st.Size()
	}
	t0 := time.Now()
	d := parseMarkdown(src, filepath.Dir(path))
	a.parseDur = time.Since(t0)
	src = nil
	a.view.setDoc(d, same)
	// 语法树和原文已经不再引用，立即回收，打开大文件时的内存峰值不用等到空闲才退下去。
	runtime.GC()
	debug.FreeOSMemory()
	name := filepath.Base(path)
	if d.title != "" && d.title != name {
		setTitle(a.hwnd, d.title+" — "+name+" — mdview")
	} else {
		setTitle(a.hwnd, name+" — mdview")
	}
	a.startMeasure()
	a.idleSoon()
	invalidate(a.hwnd)
}

// showMessage 用欢迎页的样式显示一条错误。
func (a *app) showMessage(title, detail string) {
	a.view.setDoc(parseMarkdown([]byte("# "+title+"\n\n"+"```\n"+detail+"\n```\n"), ""), false)
	invalidate(a.hwnd)
}

func (a *app) showWelcome() {
	a.view.setDoc(parseMarkdown([]byte(welcome), ""), false)
	setTitle(a.hwnd, "mdview")
	a.startMeasure()
}

// checkFile 发现文件被改动时重新载入，保持阅读位置。
func (a *app) checkFile() {
	if a.path == "" {
		return
	}
	st, err := os.Stat(a.path)
	if err != nil {
		return
	}
	if !st.ModTime().Equal(a.modTime) || st.Size() != a.size {
		a.open(a.path)
	}
}

func (a *app) startMeasure() {
	a.measured = false
	pSetTimer.Call(a.hwnd, timerMeasure, 15, 0)
}

// idleSoon 安排一次空闲整理：停止操作 2 秒后回收垃圾，把空出来的内存还给系统。
func (a *app) idleSoon() {
	pSetTimer.Call(a.hwnd, timerIdle, 2000, 0)
}

func (a *app) onTimer(id uintptr) {
	v := a.view
	switch id {
	case timerAnim:
		if !v.animate() {
			pKillTimer.Call(a.hwnd, timerAnim)
			a.idleSoon()
		}
		invalidate(a.hwnd)
	case timerWatch:
		a.checkFile()
	case timerMeasure:
		if v.measureSome(6 * time.Millisecond) {
			pKillTimer.Call(a.hwnd, timerMeasure)
			a.measured = true
			invalidate(a.hwnd)
			a.idleSoon()
		} else if v.measureAt%512 < 32 {
			invalidate(a.hwnd) // 偶尔重画一次，滚动条跟着变准
		}
	case timerIdle:
		pKillTimer.Call(a.hwnd, timerIdle)
		runtime.GC()
		debug.FreeOSMemory()
	case timerRepaint:
		pKillTimer.Call(a.hwnd, timerRepaint)
		invalidate(a.hwnd)
	case timerBench:
		a.benchTick()
	}
}

// ---- 测量模式 ----

func (a *app) benchTick() {
	v := a.view
	switch {
	case a.benchStep == 0 && time.Since(a.benchAt) > 5*time.Second:
		a.benchStep = 1
		v.frames = frameStats{}
	case a.benchStep == 1:
		v.scrollBy(v.viewH * 3)
		v.paint()
		pValidateRect.Call(a.hwnd, 0)
		if v.atEnd() {
			a.benchStep = 2
		}
	case a.benchStep == 2 && a.measured:
		// 快速翻页的帧统计到此为止；接下来按平常滚轮的节奏往回滚 240 帧，每帧 24 DIP。
		a.jumpStats = v.frames
		v.frames = frameStats{}
		a.benchStep = 3
	case a.benchStep == 3:
		v.scrollBy(-24 * v.sz.z)
		v.paint()
		pValidateRect.Call(a.hwnd, 0)
		if v.frames.n >= 240 {
			a.smoothStats = v.frames
			a.benchStep = 4
			a.benchAt = time.Now()
			a.idleSoon()
		}
	case a.benchStep == 4 && time.Since(a.benchAt) > 2500*time.Millisecond:
		pKillTimer.Call(a.hwnd, timerBench)
		writePhase(2, "jump["+a.jumpStats.String()+"] smooth["+a.smoothStats.String()+"]"+fmt.Sprintf(" cached=%d", len(v.cache))+memInfo())
	}
}

func (f frameStats) String() string {
	avg := time.Duration(0)
	if f.n > 0 {
		avg = f.total / time.Duration(f.n)
	}
	return fmt.Sprintf("frames=%d avg=%s worst=%s", f.n, avg.Round(10*time.Microsecond), f.worst.Round(10*time.Microsecond))
}

func memInfo() string {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return fmt.Sprintf(" heapAlloc=%.1fMB heapInuse=%.1fMB released=%.1fMB goSys=%.1fMB", float64(m.HeapAlloc)/1048576, float64(m.HeapInuse)/1048576, float64(m.HeapReleased)/1048576, float64(m.Sys)/1048576)
}

func writePhase(n int, info string) {
	exe, _ := os.Executable()
	_ = os.WriteFile(filepath.Join(filepath.Dir(exe), "phase"+strconv.Itoa(n)+".txt"), []byte(info), 0o644)
}

// ---- 窗口消息 ----

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	a := theApp
	if a == nil || a.view == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	v := a.view
	switch m {
	case wmPaint:
		v.paint()
		pValidateRect.Call(hwnd, 0)
		if !a.shown && v.rt != nil {
			a.shown = true
			if a.bench {
				items := 0
				if v.doc != nil {
					items = len(v.doc.items)
				}
				writePhase(1, fmt.Sprintf("items=%d parse=%s%s", items, a.parseDur.Round(time.Millisecond), memInfo()))
				if !a.noScroll {
					a.benchAt = time.Now()
					pSetTimer.Call(hwnd, timerBench, 16, 0)
				}
			}
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSize:
		v.resize(loword(lp), hiword(lp))
		a.startMeasure()
		invalidate(hwnd)
		return 0
	case wmDpiChanged:
		r := (*rect)(unsafe.Pointer(lp))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0014)
		v.updateDpi()
		w, h := clientSize(hwnd)
		v.viewW = 0
		v.resize(w, h)
		invalidate(hwnd)
		return 0
	case wmTimer:
		a.onTimer(wp)
		return 0
	case wmMouseWheel:
		a.onWheel(float32(int16(wp>>16)), loword(lp), hiword(lp))
		return 0
	case wmLButtonDown:
		a.onDown(v.px2dip(loword(lp)), v.px2dip(hiword(lp)))
		return 0
	case wmLButtonDblClk:
		a.onDoubleClick(v.px2dip(loword(lp)), v.px2dip(hiword(lp)))
		return 0
	case wmMouseMove:
		a.onMove(v.px2dip(loword(lp)), v.px2dip(hiword(lp)))
		return 0
	case wmLButtonUp:
		v.dragBar = false
		v.sel.dragging = false
		pReleaseCapture.Call()
		invalidate(hwnd)
		return 0
	case wmMouseLeave:
		v.scrollHot, v.hoverCopy, v.toc.hover = false, -1, -1
		invalidate(hwnd)
		return 0
	case wmSetCursor:
		if loword(lp) == 1 { // HTCLIENT
			c := a.cursorArrow
			if v.hoverLink || v.hoverCopy >= 0 || v.toc.hover >= 0 {
				c = a.cursorHand
			}
			pSetCursor.Call(c)
			return 1
		}
	case wmKeyDown:
		if a.onKey(int(wp)) {
			return 0
		}
	case wmChar:
		if v.find.open && wp >= 32 && !keyDown(0x11) {
			v.find.query = append(v.find.query, rune(wp))
			v.find.search(v)
			v.find.reveal(v)
			invalidate(hwnd)
			return 0
		}
	case wmDropFiles:
		buf := make([]uint16, 1024)
		n, _, _ := pDragQueryFileW.Call(wp, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		pDragFinish.Call(wp)
		if n > 0 {
			a.open(syscall.UTF16ToString(buf[:n]))
		}
		return 0
	case wmDestroy:
		saveSettings(a)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func (a *app) onWheel(delta float32, sx, sy int32) {
	v := a.view
	if keyDown(0x11) { // Ctrl：缩放
		if delta > 0 {
			a.setZoom(v.zoom + 0.1)
		} else {
			a.setZoom(v.zoom - 0.1)
		}
		return
	}
	// 滚轮消息里是屏幕坐标，换成窗口坐标判断是否在目录上。
	p := struct{ X, Y int32 }{sx, sy}
	user32.NewProc("ScreenToClient").Call(a.hwnd, uintptr(unsafe.Pointer(&p)))
	if v.toc.open && v.px2dip(p.X) < tocW*v.sz.z {
		v.toc.scrollBy(v, -delta/120*3*tocRow*v.sz.z)
		invalidate(a.hwnd)
		return
	}
	v.smoothBy(-delta / 120 * 100 * v.sz.z)
}

func (a *app) setZoom(z float32) {
	v := a.view
	v.setZoom(float32(int(z*10+0.5)) / 10)
	v.updateColumnForce()
	a.startMeasure()
	invalidate(a.hwnd)
}

func (a *app) onDown(x, y float32) {
	v := a.view
	pSetCapture.Call(a.hwnd)
	if k := v.toc.entryAt(v, x, y); k >= 0 {
		v.jumpTo(v.toc.entries[k].item, 8*v.sz.z)
		return
	}
	if v.toc.open && x < tocW*v.sz.z {
		return
	}
	if v.onBar(x, y) {
		if _, top, h, ok := v.barGeom(); ok {
			v.dragBar = true
			if y >= top && y <= top+h {
				v.dragGrab = y - top
			} else {
				v.dragGrab = h / 2
				v.dragBarTo(y)
			}
		}
		return
	}
	if i := v.copyAt(x, y); i >= 0 {
		setClipboardText(a.hwnd, strings.ReplaceAll(string(utf16.Decode(v.doc.items[i].code.text)), "\n", "\r\n"))
		v.copiedItem, v.copiedAt = i, time.Now()
		pSetTimer.Call(a.hwnd, timerRepaint, 1600, 0)
		invalidate(a.hwnd)
		return
	}
	if url, ok := v.linkAt(x, y); ok && !keyDown(0x10) {
		a.openLink(url)
		invalidate(a.hwnd)
		return
	}
	if i, l, top, ok := v.itemAt(y); ok {
		p := selPos{i, v.textPos(i, l, top, x, y)}
		if keyDown(0x10) && v.sel.active { // Shift：扩展选区
			v.sel.b = p
		} else {
			v.sel = selection{active: true, a: p, b: p}
		}
		v.sel.dragging = true
	}
	invalidate(a.hwnd)
}

func (a *app) onDoubleClick(x, y float32) {
	v := a.view
	if i, _, _, ok := v.itemAt(y); ok && x >= v.left && x <= v.left+v.colW {
		v.sel = selection{active: true, a: selPos{i, 0}, b: selPos{i, uint32(len(v.doc.items[i].text))}}
		invalidate(a.hwnd)
	}
}

func (a *app) onMove(x, y float32) {
	v := a.view
	tme := struct {
		Size, Flags uint32
		Hwnd        uintptr
		Hover       uint32
	}{Flags: 2 /* TME_LEAVE */, Hwnd: a.hwnd}
	tme.Size = uint32(unsafe.Sizeof(tme))
	pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))

	if v.dragBar {
		v.dragBarTo(y)
		return
	}
	if v.sel.dragging {
		yy := y
		if y < 0 {
			v.scrollBy(y)
			yy = 0
		} else if y > v.viewH {
			v.scrollBy(y - v.viewH)
			yy = v.viewH - 1
		}
		if i, l, top, ok := v.itemAt(yy); ok {
			v.sel.b = selPos{i, v.textPos(i, l, top, x, yy)}
		}
		invalidate(a.hwnd)
		return
	}
	hot := v.onBar(x, y)
	_, link := v.linkAt(x, y)
	copyHover := v.copyAt(x, y)
	tocHover := v.toc.entryAt(v, x, y)
	if hot != v.scrollHot || link != v.hoverLink || copyHover != v.hoverCopy || tocHover != v.toc.hover {
		v.scrollHot, v.hoverLink, v.hoverCopy, v.toc.hover = hot, link, copyHover, tocHover
		invalidate(a.hwnd)
	}
}

func (a *app) onKey(vk int) bool {
	v := a.view
	ctrl, shift := keyDown(0x11), keyDown(0x10)
	line := 60 * v.sz.z
	page := max(v.viewH-80*v.sz.z, line)
	if v.find.open {
		switch vk {
		case 0x1B:
			v.find.open = false
		case 0x0D, 0x72:
			if shift {
				v.find.step(v, -1)
			} else {
				v.find.step(v, 1)
			}
		case 0x08:
			if n := len(v.find.query); n > 0 {
				v.find.query = v.find.query[:n-1]
				v.find.search(v)
				v.find.reveal(v)
			}
		default:
			goto normal
		}
		invalidate(a.hwnd)
		return true
	}
normal:
	switch {
	case ctrl && vk == 'F':
		v.find.open = true
		if q := v.selectedText(); q != "" && !strings.ContainsAny(q, "\n\t") && len([]rune(q)) < 80 {
			v.find.query = []rune(q)
		}
		v.find.search(v)
	case ctrl && vk == 'O':
		if p := openFileDialog(a.hwnd); p != "" {
			a.open(p)
		}
	case ctrl && vk == 'C':
		if s := v.selectedText(); s != "" {
			setClipboardText(a.hwnd, strings.ReplaceAll(s, "\n", "\r\n"))
		}
	case ctrl && vk == 'A':
		v.selectAll()
	case ctrl && vk == 'B', ctrl && vk == 0xDC:
		v.toc.open = !v.toc.open
		v.toc.reveal(v)
		v.updateColumnForce()
		a.startMeasure()
	case ctrl && (vk == 0xBB || vk == 0x6B):
		a.setZoom(v.zoom + 0.1)
	case ctrl && (vk == 0xBD || vk == 0x6D):
		a.setZoom(v.zoom - 0.1)
	case ctrl && (vk == '0' || vk == 0x60):
		a.setZoom(1)
	case vk == 'T' && !ctrl:
		if shift {
			v.setPalette(v.pal - 1)
		} else {
			v.setPalette(v.pal + 1)
		}
	case vk == 0x74: // F5
		if a.path != "" {
			a.open(a.path)
		}
	case vk == 0x26:
		v.smoothBy(-line)
	case vk == 0x28:
		v.smoothBy(line)
	case vk == 0x21:
		v.smoothBy(-page)
	case vk == 0x22, vk == 0x20 && !shift:
		v.smoothBy(page)
	case vk == 0x20 && shift:
		v.smoothBy(-page)
	case vk == 0x24:
		v.pending = 0
		v.setScrollY(0)
	case vk == 0x23:
		v.pending = 0
		v.setScrollY(v.totalHeight())
	case vk == 0x1B:
		v.sel = selection{}
	default:
		return false
	}
	invalidate(a.hwnd)
	return true
}

func (v *view) updateColumnForce() {
	v.colW = 0
	v.updateColumn()
}

// ---- 设置 ----

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mdview", "settings.ini")
}

func loadSettings(v *view) {
	v.pal = 1
	if systemDark() {
		v.pal = 0
	}
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		k, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "theme":
			for i, p := range palettes {
				if p.name == val {
					v.pal = i
				}
			}
		case "zoom":
			if z, err := strconv.ParseFloat(val, 32); err == nil && z >= 0.6 && z <= 2.5 {
				v.zoom = 1 // 由 setZoom 重建字体
				v.setZoom(float32(z))
			}
		case "toc":
			v.toc.open = val == "1"
		}
	}
}

func saveSettings(a *app) {
	if a.bench {
		return
	}
	p := settingsPath()
	if p == "" {
		return
	}
	v := a.view
	toc := "0"
	if v.toc.open {
		toc = "1"
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(fmt.Sprintf("theme=%s\nzoom=%.1f\ntoc=%s\n", palettes[v.pal].name, v.zoom, toc)), 0o644)
}

// systemDark 读取系统的应用主题设置（AppsUseLightTheme = 0 表示深色）。
func systemDark() bool {
	advapi := syscall.NewLazyDLL("advapi32.dll").NewProc("RegGetValueW")
	var val, size uint32 = 1, 4
	r, _, _ := advapi.Call(0x80000001, // HKEY_CURRENT_USER
		uintptr(unsafe.Pointer(utf16z(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`))),
		uintptr(unsafe.Pointer(utf16z("AppsUseLightTheme"))), 0x10 /* RRF_RT_REG_DWORD */, 0,
		uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	return r == 0 && val == 0
}

const welcome = "# mdview\n\n" +
	"一个只做一件事的 Markdown 阅读器：**打开快、占内存少、看着舒服**。\n\n" +
	"把 `.md` 文件拖进窗口，或者按 `Ctrl+O` 打开。文件在别处被修改后会自动刷新。\n\n" +
	"## 快捷键\n\n" +
	"| 按键 | 作用 |\n|---|---|\n" +
	"| `Ctrl+O` | 打开文件 |\n" +
	"| `Ctrl+F` | 查找，`Enter` / `Shift+Enter` 跳到下一处 / 上一处 |\n" +
	"| `Ctrl+B` | 显示或隐藏目录 |\n" +
	"| `T` / `Shift+T` | 切换主题 |\n" +
	"| `Ctrl+滚轮`、`Ctrl+加号/减号/0` | 缩放 |\n" +
	"| `Ctrl+C`、`Ctrl+A` | 复制选中文字、全选 |\n" +
	"| `空格`、`PgUp`、`PgDn`、`Home`、`End` | 翻页 |\n" +
	"| `F5` | 重新载入 |\n\n" +
	"> [!TIP]\n> 主题有 Hero Dark、Clean Light、Dracula、Nord、Catppuccin、Tokyo Night、One Dark、Solarized，配色来自 HeroMD。\n"
