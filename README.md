# mdview

只做阅读的 Windows Markdown 阅读器。目标是内存占用在几十 MB 以内，同时排版好看。

单个 exe，约 3 MB，不依赖运行库。

![浅色主题](docs/light.png)

![深色主题](docs/dark.png)

![目录和查找](docs/toc-find.png)

## 实测内存

统计口径为进程的私有工作集，与任务管理器"内存"列一致。测试机为 1280×900 窗口、CPU 绘制。

| 文档 | 打开后 | 从头滚到尾后 |
|---|---|---|
| 只有一行的小文件 | 16 MB | 16 MB |
| `testdata/sample.md`（含一张 1600×600 图片） | 19 MB | 25 MB |
| 3.70 MB 的长文档（30,819 个块） | 50 MB | 56 MB |

作为对比，在同一份 3.70 MB 文档上（开发时的单独实验，脚本不在本仓库）：

| 方案 | 内存 |
|---|---|
| Edge 整篇渲染（HeroMD 的做法） | 931 MB |
| Edge 只渲染视口附近 | 262 到 410 MB |
| Go + Gio | 338 MB |

重测方法：先编译出 `mdview.exe`，再运行 `.\bench.ps1 -Doc 文件.md`（不带参数时打开 `testdata\sample.md`）。

## 为什么省内存

- **不用浏览器内核。** 窗口用 Win32，文字由 Windows 自带的 DirectWrite 排版，Direct2D 在 CPU 上绘制（`-gpu` 改用显卡，滚动更快，内存多约 20 MB）。
- **字体不进本进程。** DirectWrite 通过系统字体缓存服务以内存映射共享字体。Gio 方案光是解析微软雅黑就要约 90 MB 堆。
- **只为视口附近的块保留排版结果。** 文档解析成扁平的块列表（列表项、表格行、每 40 行代码各算一块），离视口较远的块释放 DirectWrite 布局对象，只留高度。
- **滚动位置记成"锚点块 + 块内偏移"。** 高度先按字数估算，空闲时在后台逐块实测，实测时看到的内容不会跳动。
- **图片按显示尺寸解码。** 排版时只读图片头取尺寸，滚到附近才用 WIC 缩小解码，离开后立即释放位图。
- **解析完立即回收。** 语法树和原文在转成块列表后就丢掉，Go 的 GC 目标设为 50%，空闲 2 秒后把空出的内存还给系统。

## 功能

- CommonMark 和 GFM：表格（对齐、自动列宽）、任务列表、删除线、自动链接、`> [!NOTE]` 等提示块、YAML 头
- 代码高亮，内置规则覆盖 Go、JS/TS、Python、Rust、Java、C/C++、C#、Kotlin、Swift、Shell、PowerShell、SQL、JSON、YAML、TOML、CSS、HTML/XML、diff、Lua、Ruby、PHP、Dockerfile；代码块右上角可一键复制
- 本地图片；远程图片显示为占位，点击在浏览器中打开
- 链接：页内锚点跳转，本地 `.md` 在本窗口打开，其他交给系统
- 目录侧栏、查找（支持中文输入法）、选中复制
- 8 套主题，配色来自 HeroMD：Hero Dark、Clean Light、Dracula、Nord、Catppuccin、Tokyo Night、One Dark、Solarized；默认跟随系统深浅色
- 文件被修改后自动重新载入并保持阅读位置；支持拖入文件；按显示器 DPI 缩放

## 用法

```
mdview.exe [文件.md]
```

| 按键 | 作用 |
|---|---|
| `Ctrl+O` | 打开文件 |
| `Ctrl+F` | 查找；`Enter` / `Shift+Enter` 下一处 / 上一处；`Esc` 关闭 |
| `Ctrl+B` | 目录 |
| `T` / `Shift+T` | 切换主题 |
| `Ctrl+滚轮`、`Ctrl+加号 / 减号 / 0` | 缩放 |
| `Ctrl+C`、`Ctrl+A` | 复制、全选；双击选中一段 |
| `空格`、`PgUp`、`PgDn`、`Home`、`End`、方向键 | 滚动 |
| `F5` | 重新载入 |

主题、缩放和目录开关保存在 `%APPDATA%\mdview\settings.ini`。

## 构建

只需要 Go 1.22 以上，不需要 C 编译器：

```
go build -ldflags "-s -w -H windowsgui" -o mdview.exe .
go test .
```

## 目前不支持

- 数学公式和 Mermaid 图：按代码块显示
- 脚注：按普通文字显示
- HTML：只显示标签之间的文字
- 表格内只能整行选中
- 只支持 Windows 10 1703 及以上（依赖 DirectWrite 和 Per-Monitor V2 DPI）

## 致谢

- 主题配色取自 [HeroMD](https://github.com/codeheroidn/heromd)（MIT License，Copyright (c) 2026 PT Code Hero Indonesia）。
- Markdown 解析使用 [goldmark](https://github.com/yuin/goldmark)（MIT License）。
- 省内存的思路参考了 [Winc](https://github.com/DEEIX-AI/Winc) 的设计说明，没有使用它的代码。

## 许可证

MIT，见 [LICENSE](LICENSE)。

## 文件

| 文件 | 内容 |
|---|---|
| `main.go`、`app.go` | 入口、窗口消息、文件打开与监听、设置 |
| `doc.go` | Markdown 转成块列表 |
| `layout.go` | 块的排版、高度估算、表格列宽 |
| `view.go` | 滚动、绘制、后台测量、滚动条 |
| `interact.go` | 选中、查找、目录、链接 |
| `highlight.go` | 代码高亮 |
| `theme.go` | 主题配色 |
| `com.go`、`win32.go`、`d2d.go`、`dwrite.go`、`wic.go` | 不用 cgo 的系统接口绑定 |
| `bench.ps1`、`shot.ps1`、`interact-test.ps1` | 内存测量、截图、交互冒烟测试 |
