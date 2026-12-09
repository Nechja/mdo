---
title: Quarterly Notes
tags: [demo, office]
---

# Markdown Office export

Welcome to the **sample document**. It exercises *every* corner of the exporter:
***bold italic***, ~~strikethrough~~, ==highlight==, `inline code`, a
[regular link](https://example.com "Example"), a wikilink to [[Roadmap]], one
with an alias, [[Roadmap#Next Up|what is next]], and a broken one: [[Nowhere]].
Tags such as #todo and footnotes[^one] work too.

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

| Month | Income | Costs | Net         |
|:------|-------:|------:|:-----------:|
| Jan   |   1200 |   800 | =B2-C2      |
| Feb   |   1350 |   790 | =B3-C3      |
| Total |        |       | =SUM(D2:D3) |

#### Code

```go
package main

import "fmt"

// greet prints a greeting.
func main() {
	count := 42
	fmt.Println("hello, 世界", count)
}
```

##### Pixels

```pixels
size: 8x6
palette:
  .: transparent
  r: #E40303
  o: #FF8C00
  y: #FFED00
  g: #008026
  b: #24408E
  p: #732982
---
rrrrrrrr
oooooooo
yyyyyyyy
gggggggg
bbbbbbbb
pppppppp
```

###### Smallest heading

---

Unicode: 日本語のテキスト, emoji 👩‍💻🏳️‍🌈.

[^one]: The first footnote, with *emphasis*.
