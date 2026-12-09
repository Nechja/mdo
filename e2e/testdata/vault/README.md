---
title: Sample Vault
tags: [demo, office]
created: 2026-11-30
---

# Markdown Office sample vault

Welcome to the **sample vault**. It exercises *every* corner of the highlighter:
***bold italic***, ~~strikethrough~~, ==highlight==, `inline code`, and a
[regular link](https://example.com "Example") next to a wikilink to [[Roadmap]]
and one with an alias, [[projects/Budget|the budget]]. A broken one: [[Nowhere]].

## Tasks

- [x] Write the shell
- [ ] Ship the plugins #todo
- [ ] Celebrate 🎉
  1. Cake
  2. More cake

> A quote with **bold** inside.
> Second line of the quote.

> [!note] Callout title
> Callouts are quotes with a marker.

### A table

| Item      | Qty | Price |
|:----------|----:|------:|
| Notebook  |   2 |  4.50 |
| Pen 🖊     |  10 |  1.20 |
| 日本語ノート |   1 |  9.00 |

#### Code

```go
package main

import "fmt"

func main() {
	fmt.Println("hello, 世界") // greet
}
```

```python
def fib(n: int) -> int:
    return n if n < 2 else fib(n - 1) + fib(n - 2)
```

##### Unicode

日本語のテキスト、한국어, emoji 👩‍💻🏳️‍🌈, combining é → é, and a	tab.

###### Smallest heading

---

Footnote reference[^1] and an autolink <https://charm.land>, plus $E = mc^2$.

[^1]: The footnote itself.
