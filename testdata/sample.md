# mdview 样例文档

这是一段正文，包含 **粗体**、*斜体*、~~删除线~~、`行内代码` 和 [一个链接](https://example.com)。
中文和 English 混排时，行高应该保持一致；软换行在两个汉字之间不加空格。

## 列表

- 第一项
- 第二项，带 **粗体**
  - 嵌套的第一项
  - 嵌套的第二项
    - 第三层
- 第三项

1. 有序列表第一项
2. 有序列表第二项
3. 有序列表第三项

- [x] 已完成的任务
- [ ] 未完成的任务

## 代码

```go
// highlight 返回代码的样式区间。
func highlight(u []uint16, lang string) []span {
	r := rulesFor(lang)
	if r == nil {
		return nil
	}
	count := 42
	return out // "字符串"
}
```

```python
def fib(n: int) -> int:
    """返回第 n 个斐波那契数。"""
    a, b = 0, 1
    for _ in range(n):
        a, b = b, a + b
    return a
```

## 表格

| 名称 | 类型 | 大小 | 状态 |
|---|---|---:|:---:|
| doc.md | Markdown | 3.70 MB | ✅ |
| mdview.exe | 程序 | 2.1 MB | ✅ |
| 一个比较长的单元格内容，用来测试换行 | 文本 | 12 KB | ⏳ |

## 图片

![本地图片：渐变横幅](img/demo.png)

![远程图片](https://example.com/banner.png)

## 引用和提示

> 引用块里的文字颜色稍浅。
> 第二行引用。

> [!NOTE]
> 这是一个 NOTE 提示块。

> [!WARNING]
> 这是一个 WARNING 提示块，提醒注意。

---

### 三级标题

#### 四级标题

正文结尾。😀
