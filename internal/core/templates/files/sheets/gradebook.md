---
template:
  name: Grade Book
  kind: sheet
  description: scores with a per-student average
  order: 30
---
# Grade Book

| Name | Quiz 1 | Quiz 2 | Test |                      Average |
| ---- | -----: | -----: | ---: | ---------------------------: |
|      |        |        |      | =IFERROR(AVERAGE(B2:D2), "") |
|      |        |        |      | =IFERROR(AVERAGE(B3:D3), "") |
|      |        |        |      | =IFERROR(AVERAGE(B4:D4), "") |
