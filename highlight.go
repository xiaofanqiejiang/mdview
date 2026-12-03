package main

// 轻量的代码高亮：按语言选一组规则（注释写法、关键字、是否有反引号字符串等），逐字符扫描
// 产出样式区间。目标是读起来舒服，不追求与编辑器一致的精确语法分析。

import "strings"

type langRules struct {
	line      []string // 行注释的起始符号
	blockOpen string   // 块注释
	blockEnd  string
	keywords  map[string]bool
	types     map[string]bool
	backtick  bool // ` 是字符串
	single    bool // ' 是字符串
	tripleQ   bool // """ 字符串（Python）
	dollarVar bool // $name 是变量（shell、PHP）
	diff      bool
	markup    bool // HTML/XML：<tag 和属性
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	cKeywords = "if else for while do switch case default break continue return goto struct union enum typedef sizeof static const extern volatile register inline void"
	cTypes    = "int char short long float double signed unsigned bool size_t uint8_t uint16_t uint32_t uint64_t int8_t int16_t int32_t int64_t"

	langs = map[string]*langRules{
		"go": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", backtick: true, single: true,
			keywords: words("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false iota"),
			types:    words("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any")},
		"js": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", backtick: true, single: true,
			keywords: words("async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield null undefined true false"),
			types:    words("Array Object String Number Boolean Promise Map Set Date Error RegExp JSON Math console window document")},
		"ts": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", backtick: true, single: true,
			keywords: words("abstract as async await break case catch class const continue declare default delete do else enum export extends finally for from function if implements import in instanceof interface keyof let namespace new of private protected public readonly return satisfies static super switch this throw try type typeof var void while yield null undefined true false"),
			types:    words("string number boolean any unknown never void object Array Record Partial Promise Map Set Date Error")},
		"python": {line: []string{"#"}, single: true, tripleQ: true,
			keywords: words("and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield None True False self"),
			types:    words("int float str bool list dict set tuple bytes object type Exception")},
		"rust": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/",
			keywords: words("as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
			types:    words("i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 bool char str String Vec Option Result Box Rc Arc Some None Ok Err")},
		"java": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", single: true,
			keywords: words("abstract assert break case catch class const continue default do else enum extends final finally for if implements import instanceof interface native new package private protected public return static super switch synchronized this throw throws try var void volatile while null true false"),
			types:    words("int long short byte char float double boolean String Object Integer Long List Map Set")},
		"c":   {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", single: true, keywords: words(cKeywords + " NULL true false #include #define #ifdef #ifndef #endif #if #else #pragma"), types: words(cTypes)},
		"cpp": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", single: true, keywords: words(cKeywords + " class namespace template typename public private protected virtual override new delete this using try catch throw nullptr true false auto constexpr noexcept"), types: words(cTypes + " std string vector map")},
		"cs":  {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", single: true, keywords: words("abstract as async await base break case catch class const continue default delegate do else enum event explicit extern finally fixed for foreach get if implicit in interface internal is lock namespace new operator out override params private protected public readonly ref return sealed set static struct switch this throw try typeof using var virtual void while yield null true false"), types: words("int long short byte char float double decimal bool string object Task List Dictionary")},
		"kotlin": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/", single: true,
			keywords: words("as break class continue do else false for fun if in interface is null object package return super this throw true try typealias val var when while data sealed open override private public internal companion suspend"),
			types:    words("Int Long String Boolean Double Float Any Unit List Map Set")},
		"swift": {line: []string{"//"}, blockOpen: "/*", blockEnd: "*/",
			keywords: words("class deinit enum extension func import init let protocol struct subscript typealias var break case continue default do else fallthrough for guard if in repeat return switch where while as catch false is nil self super throw throws true try async await"),
			types:    words("Int String Bool Double Float Array Dictionary Optional")},
		"shell": {line: []string{"#"}, single: true, dollarVar: true,
			keywords: words("if then else elif fi for while do done case esac in function return export local echo cd sudo exit source set unset")},
		"powershell": {line: []string{"#"}, blockOpen: "<#", blockEnd: "#>", single: true, dollarVar: true,
			keywords: words("if else elseif foreach for while do switch function param return try catch finally throw begin process end")},
		"sql": {line: []string{"--"}, blockOpen: "/*", blockEnd: "*/", single: true,
			keywords: words("select from where and or not insert into values update set delete create table drop alter index join left right inner outer on group by order having limit offset as distinct union all null is in like between case when then else end primary key foreign references SELECT FROM WHERE AND OR NOT INSERT INTO VALUES UPDATE SET DELETE CREATE TABLE DROP ALTER INDEX JOIN LEFT RIGHT INNER OUTER ON GROUP BY ORDER HAVING LIMIT OFFSET AS DISTINCT UNION ALL NULL IS IN LIKE BETWEEN CASE WHEN THEN ELSE END PRIMARY KEY FOREIGN REFERENCES"),
			types:    words("int integer varchar text boolean date timestamp float decimal INT INTEGER VARCHAR TEXT BOOLEAN DATE TIMESTAMP FLOAT DECIMAL")},
		"json":       {keywords: words("true false null")},
		"yaml":       {line: []string{"#"}, single: true, keywords: words("true false null yes no on off")},
		"toml":       {line: []string{"#"}, single: true, keywords: words("true false")},
		"css":        {blockOpen: "/*", blockEnd: "*/", single: true, keywords: words("@media @import @keyframes @font-face !important")},
		"html":       {blockOpen: "<!--", blockEnd: "-->", single: true, markup: true},
		"diff":       {diff: true},
		"lua":        {line: []string{"--"}, single: true, keywords: words("and break do else elseif end false for function if in local nil not or repeat return then true until while")},
		"ruby":       {line: []string{"#"}, single: true, keywords: words("begin end def class module if elsif else unless while until for in do return yield self nil true false require puts")},
		"php":        {line: []string{"//", "#"}, blockOpen: "/*", blockEnd: "*/", single: true, dollarVar: true, keywords: words("abstract and as break case catch class const continue default do echo else elseif extends final for foreach function if implements interface namespace new or private protected public return static switch throw trait try use while null true false")},
		"dockerfile": {line: []string{"#"}, keywords: words("FROM RUN CMD LABEL EXPOSE ENV ADD COPY ENTRYPOINT VOLUME USER WORKDIR ARG ONBUILD AS")},
	}

	langAlias = map[string]string{
		"golang": "go", "javascript": "js", "jsx": "js", "mjs": "js", "cjs": "js", "node": "js",
		"typescript": "ts", "tsx": "ts", "py": "python", "python3": "python", "rs": "rust",
		"h": "c", "c++": "cpp", "cc": "cpp", "hpp": "cpp", "csharp": "cs", "c#": "cs",
		"kt": "kotlin", "sh": "shell", "bash": "shell", "zsh": "shell", "console": "shell", "ps1": "powershell", "pwsh": "powershell",
		"yml": "yaml", "xml": "html", "svg": "html", "vue": "html", "scss": "css", "less": "css", "jsonc": "json", "json5": "json",
		"patch": "diff", "rb": "ruby", "docker": "dockerfile", "mysql": "sql", "postgresql": "sql", "sqlite": "sql",
	}
)

func rulesFor(lang string) *langRules {
	if a, ok := langAlias[lang]; ok {
		lang = a
	}
	return langs[lang]
}

func isIdentStart(c uint16) bool {
	return c == '_' || c == '$' || c == '@' || c == '#' || (c|0x20 >= 'a' && c|0x20 <= 'z') || c >= 0x80
}

func isIdent(c uint16) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

func hasPrefix16(u []uint16, i int, s string) bool {
	if s == "" || i+len(s) > len(u) {
		return false
	}
	for k := 0; k < len(s); k++ {
		if u[i+k] != uint16(s[k]) {
			return false
		}
	}
	return true
}

// highlight 返回代码的样式区间，按起点排列、互不重叠。
func highlight(u []uint16, lang string) []span {
	r := rulesFor(lang)
	if r == nil {
		return nil
	}
	var out []span
	emit := func(start, end int, tok uint16) {
		if end > start {
			out = append(out, span{uint32(start), uint32(end - start), tokStyle(tok), -1})
		}
	}
	if r.diff {
		lineStart := 0
		for i := 0; i <= len(u); i++ {
			if i == len(u) || u[i] == '\n' {
				if i > lineStart {
					switch u[lineStart] {
					case '+':
						emit(lineStart, i, tkString)
					case '-':
						emit(lineStart, i, tkDel)
					case '@':
						emit(lineStart, i, tkMeta)
					}
				}
				lineStart = i + 1
			}
		}
		return out
	}
	i := 0
	lineStart := true
	for i < len(u) {
		c := u[i]
		// 注释
		if r.blockOpen != "" && hasPrefix16(u, i, r.blockOpen) {
			end := indexFrom(u, i+len(r.blockOpen), r.blockEnd)
			if end < 0 {
				end = len(u)
			} else {
				end += len(r.blockEnd)
			}
			emit(i, end, tkComment)
			i = end
			continue
		}
		isLine := false
		for _, l := range r.line {
			if hasPrefix16(u, i, l) {
				isLine = true
			}
		}
		if isLine {
			end := i
			for end < len(u) && u[end] != '\n' {
				end++
			}
			emit(i, end, tkComment)
			i = end
			continue
		}
		// 字符串
		if r.tripleQ && (hasPrefix16(u, i, `"""`) || hasPrefix16(u, i, `'''`)) {
			q := string(rune(c)) + string(rune(c)) + string(rune(c))
			end := indexFrom(u, i+3, q)
			if end < 0 {
				end = len(u)
			} else {
				end += 3
			}
			emit(i, end, tkString)
			i = end
			continue
		}
		if c == '"' || (c == '\'' && r.single) || (c == '`' && r.backtick) {
			end := i + 1
			for end < len(u) {
				ch := u[end]
				if ch == '\\' {
					end += 2
					continue
				}
				if ch == c {
					end++
					break
				}
				if ch == '\n' && c != '`' {
					break
				}
				end++
			}
			end = min(end, len(u))
			tok := tkString
			if lang == "json" || lang == "jsonc" || lang == "yaml" {
				// JSON 的键（后面跟冒号）显示成属性色。
				k := end
				for k < len(u) && (u[k] == ' ' || u[k] == '\t') {
					k++
				}
				if k < len(u) && u[k] == ':' {
					tok = tkFunc
				}
			}
			emit(i, end, tok)
			i = end
			continue
		}
		if r.markup && c == '<' {
			end := i + 1
			if end < len(u) && (u[end] == '/' || u[end] == '!' || u[end] == '?') {
				end++
			}
			for end < len(u) && (isIdent(u[end]) || u[end] == '-' || u[end] == ':') {
				end++
			}
			emit(i, end, tkKeyword)
			i = end
			continue
		}
		if r.dollarVar && c == '$' {
			end := i + 1
			for end < len(u) && (isIdent(u[end]) || u[end] == '{' || u[end] == '}') {
				end++
			}
			emit(i, end, tkType)
			i = end
			continue
		}
		// 数字
		if c >= '0' && c <= '9' && (i == 0 || !isIdent(u[i-1])) {
			end := i + 1
			for end < len(u) && (isIdent(u[end]) || u[end] == '.') {
				end++
			}
			emit(i, end, tkNumber)
			i = end
			continue
		}
		// 标识符
		if isIdentStart(c) && c < 0x80 {
			end := i + 1
			for end < len(u) && isIdent(u[end]) && u[end] < 0x80 {
				end++
			}
			w := string(utf16Ascii(u[i:end]))
			next := end
			for next < len(u) && u[next] == ' ' {
				next++
			}
			switch {
			case r.keywords[w] || (lang == "sql" && r.keywords[strings.ToUpper(w)]):
				emit(i, end, tkKeyword)
			case r.types[w]:
				emit(i, end, tkType)
			case r.markup && next < len(u) && u[next] == '=':
				emit(i, end, tkFunc)
			case (lang == "yaml" || lang == "toml") && lineStart && next < len(u) && (u[next] == ':' || u[next] == '='):
				emit(i, end, tkFunc)
			case next < len(u) && u[next] == '(':
				emit(i, end, tkFunc)
			case w[0] >= 'A' && w[0] <= 'Z' && len(w) > 1 && lang != "sql" && lang != "dockerfile":
				emit(i, end, tkType)
			case w[0] == '@' || w[0] == '#':
				emit(i, end, tkMeta)
			}
			lineStart = false
			i = end
			continue
		}
		if c == '\n' {
			lineStart = true
		} else if c != ' ' && c != '\t' && c != '-' {
			lineStart = false
		}
		i++
	}
	return out
}

func indexFrom(u []uint16, from int, s string) int {
	for i := from; i+len(s) <= len(u); i++ {
		if hasPrefix16(u, i, s) {
			return i
		}
	}
	return -1
}

func utf16Ascii(u []uint16) []byte {
	b := make([]byte, len(u))
	for i, c := range u {
		b[i] = byte(c)
	}
	return b
}
