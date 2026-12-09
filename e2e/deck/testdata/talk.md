---
title: Plain text slides
deck:
  author: Ada Lovelace
  date: December 2026
  footer: Markdown Office
---
# Plain Text Slides

## A deck is just a markdown file

Write it like code, present it anywhere.

<!-- notes: Welcome everyone. Mention that the whole talk lives in one file. -->

---

## Why plain text

- Diffs, reviews and **version control** for free
- One format for *notes*, `code` and slides
<!-- pause -->
- Works over SSH, in a [terminal](https://example.com)
  - even on a very small one
<!-- pause -->
- [x] No lock-in
- [ ] No excuses

> Simplicity is prerequisite for reliability.

<!-- notes: Pause after the first two bullets.
Ask who still uses slide software. -->

---
<!-- layout: code -->
## Code stays readable

```go
package main

import "fmt"

// greet says hello to everyone in the room.
func greet(names []string) {
	for i, name := range names {
		fmt.Printf("%d: hello, %s!\n", i+1, name)
	}
}
```

---

## Numbers add up

| Quarter | Units | Price | Revenue      |
|:--------|------:|------:|-------------:|
| Q1      |   120 |   9.5 | =B2*C2       |
| Q2      |   180 |   9.5 | =B3*C3       |
| Q3      |   240 |    10 | =B4*C4       |
| Total   | =SUM(B2:B4) |  | =SUM(D2:D4) |

Formulas are computed live[^calc].

[^calc]: The same engine that powers Mathlines.

---
<!-- layout: split -->
## Pixels welcome

- Drawings live in the file too
- Half-block art, scaled to fit
- Edit them in Pixels

```pixels
size: 11x9
palette:
  .: transparent
  r: #E40303 red
  o: #FF8C00 orange
  w: #FFFFFF white
---
..rr...rr..
.rrrr.rrrr.
rrwrrrrrrrr
rwrrrrrrrrr
rrrrrrrrrrr
.rrrrrrrrr.
..rrrrrrr..
...rrrrr...
.....r.....
```

---

## 你好，世界 🌍

日本語のテキストも折り返されます。絵文字 🎉 と全角文字の幅を正しく数えます。

> [!TIP] Width aware
> CJK and emoji never break the layout.

---

# Thank You

Questions?
