package main

// 配色。界面颜色取自 HeroMD（globals.css 的 token：bg-primary、text-primary、border-color、
// code-bg、accent-color 等），代码高亮色取自各主题的原版配色。

type palette struct {
	name      string
	dark      bool
	bg        uint32 // 页面底色
	surface   uint32 // 表头、代码块标题栏
	border    uint32
	subtle    uint32 // 表格隔行、弱分隔线
	fg        uint32
	secondary uint32 // 引用文字
	muted     uint32 // 列表符号、代码语言名
	accent    uint32 // 链接、任务勾选
	codeBg    uint32
	inlineBg  uint32
	selection uint32
	success   uint32
	warning   uint32
	danger    uint32
	purple    uint32
	syntax    [9]uint32 // 按 tk* 的顺序：普通、关键字、字符串、注释、数字、函数、类型、元信息、删除
}

var palettes = []palette{
	{name: "Hero Dark", dark: true, bg: 0x121316, surface: 0x181a1f, border: 0x2e323d, subtle: 0x181a1f,
		fg: 0xe6e7ea, secondary: 0x9ca3af, muted: 0x6b7280, accent: 0x60a5fa, codeBg: 0x1a1c22, inlineBg: 0x23262e,
		selection: 0x1e3a8a, success: 0x34d399, warning: 0xfbbf24, danger: 0xf87171, purple: 0xa78bfa,
		syntax: [9]uint32{0xd4d4d8, 0xc792ea, 0x98c379, 0x6b7280, 0xf78c6c, 0x82aaff, 0xffcb6b, 0x89ddff, 0xf87171}},
	{name: "Clean Light", bg: 0xffffff, surface: 0xf6f8fa, border: 0xe5e7eb, subtle: 0xf8f9fa,
		fg: 0x1f2328, secondary: 0x59636e, muted: 0x8b949e, accent: 0x2563eb, codeBg: 0xf6f8fa, inlineBg: 0xeff1f3,
		selection: 0xbfdbfe, success: 0x1a7f37, warning: 0x9a6700, danger: 0xcf222e, purple: 0x8250df,
		syntax: [9]uint32{0x1f2328, 0xcf222e, 0x0a3069, 0x6e7781, 0x0550ae, 0x8250df, 0x953800, 0x0550ae, 0xcf222e}},
	{name: "Dracula", dark: true, bg: 0x282a36, surface: 0x21222c, border: 0x44475a, subtle: 0x2d303e,
		fg: 0xf8f8f2, secondary: 0xc5c8d4, muted: 0x6272a4, accent: 0xbd93f9, codeBg: 0x21222c, inlineBg: 0x343746,
		selection: 0x44475a, success: 0x50fa7b, warning: 0xf1fa8c, danger: 0xff5555, purple: 0xff79c6,
		syntax: [9]uint32{0xf8f8f2, 0xff79c6, 0xf1fa8c, 0x6272a4, 0xbd93f9, 0x50fa7b, 0x8be9fd, 0xffb86c, 0xff5555}},
	{name: "Nord", dark: true, bg: 0x2e3440, surface: 0x3b4252, border: 0x4c566a, subtle: 0x333a47,
		fg: 0xeceff4, secondary: 0xd8dee9, muted: 0x8892b0, accent: 0x88c0d0, codeBg: 0x242933, inlineBg: 0x3b4252,
		selection: 0x434c5e, success: 0xa3be8c, warning: 0xebcb8b, danger: 0xbf616a, purple: 0xb48ead,
		syntax: [9]uint32{0xd8dee9, 0x81a1c1, 0xa3be8c, 0x616e88, 0xb48ead, 0x88c0d0, 0x8fbcbb, 0x5e81ac, 0xbf616a}},
	{name: "Catppuccin", dark: true, bg: 0x1e1e2e, surface: 0x181825, border: 0x45475a, subtle: 0x232334,
		fg: 0xcdd6f4, secondary: 0xa6adc8, muted: 0x6c7086, accent: 0xcba6f7, codeBg: 0x181825, inlineBg: 0x313244,
		selection: 0x45475a, success: 0xa6e3a1, warning: 0xf9e2af, danger: 0xf38ba8, purple: 0xf5c2e7,
		syntax: [9]uint32{0xcdd6f4, 0xcba6f7, 0xa6e3a1, 0x6c7086, 0xfab387, 0x89b4fa, 0xf9e2af, 0x94e2d5, 0xf38ba8}},
	{name: "Tokyo Night", dark: true, bg: 0x1a1b26, surface: 0x16161e, border: 0x3b4261, subtle: 0x1f2030,
		fg: 0xc0caf5, secondary: 0x9aa5ce, muted: 0x565f89, accent: 0x7aa2f7, codeBg: 0x16161e, inlineBg: 0x24283b,
		selection: 0x283457, success: 0x9ece6a, warning: 0xe0af68, danger: 0xf7768e, purple: 0xbb9af7,
		syntax: [9]uint32{0xc0caf5, 0xbb9af7, 0x9ece6a, 0x565f89, 0xff9e64, 0x7aa2f7, 0x2ac3de, 0x89ddff, 0xf7768e}},
	{name: "One Dark", dark: true, bg: 0x282c34, surface: 0x21252b, border: 0x3e4451, subtle: 0x2c313a,
		fg: 0xabb2bf, secondary: 0x9da5b4, muted: 0x5c6370, accent: 0x61afef, codeBg: 0x21252b, inlineBg: 0x2c313a,
		selection: 0x3e4451, success: 0x98c379, warning: 0xe5c07b, danger: 0xe06c75, purple: 0xc678dd,
		syntax: [9]uint32{0xabb2bf, 0xc678dd, 0x98c379, 0x5c6370, 0xd19a66, 0x61afef, 0xe5c07b, 0x56b6c2, 0xe06c75}},
	{name: "Solarized", dark: true, bg: 0x002b36, surface: 0x073642, border: 0x0e5466, subtle: 0x04303c,
		fg: 0x93a1a1, secondary: 0x839496, muted: 0x586e75, accent: 0x268bd2, codeBg: 0x073642, inlineBg: 0x0a4352,
		selection: 0x0e5466, success: 0x859900, warning: 0xb58900, danger: 0xdc322f, purple: 0x6c71c4,
		syntax: [9]uint32{0x93a1a1, 0x859900, 0x2aa198, 0x586e75, 0xd33682, 0x268bd2, 0xb58900, 0xcb4b16, 0xdc322f}},
}

func colorOf(c uint32) ColorF {
	return ColorF{float32(c>>16&0xff) / 255, float32(c>>8&0xff) / 255, float32(c&0xff) / 255, 1}
}

// 画刷的编号。主题切换时只改画刷颜色，已排好的文字（引用这些画刷）不用重排。
const (
	bFg = iota
	bSecondary
	bMuted
	bAccent
	bBorder
	bSurface
	bSubtle
	bCodeBg
	bInlineBg
	bSelection
	bBg
	bScroll
	bScrollHot
	bFind
	bFindCur
	bAlert0  // 5 种提示：note、tip、important、warning、caution
	bSyntax0 = bAlert0 + 6
	bCount   = bSyntax0 + 9
)

func (p *palette) colors() [bCount]ColorF {
	var c [bCount]ColorF
	c[bFg] = colorOf(p.fg)
	c[bSecondary] = colorOf(p.secondary)
	c[bMuted] = colorOf(p.muted)
	c[bAccent] = colorOf(p.accent)
	c[bBorder] = colorOf(p.border)
	c[bSurface] = colorOf(p.surface)
	c[bSubtle] = colorOf(p.subtle)
	c[bCodeBg] = colorOf(p.codeBg)
	c[bInlineBg] = colorOf(p.inlineBg)
	c[bSelection] = colorOf(p.selection)
	c[bBg] = colorOf(p.bg)
	scroll := colorOf(p.muted)
	scroll.A = 0.35
	c[bScroll] = scroll
	scroll.A = 0.6
	c[bScrollHot] = scroll
	find := colorOf(p.warning)
	find.A = 0.3
	c[bFind] = find
	find.A = 0.75
	c[bFindCur] = find
	alerts := []uint32{p.accent, p.accent, p.success, p.purple, p.warning, p.danger}
	for i := 0; i < 6; i++ {
		c[bAlert0+i] = colorOf(alerts[i])
	}
	for i := 0; i < 9; i++ {
		c[bSyntax0+i] = colorOf(p.syntax[i])
	}
	return c
}
