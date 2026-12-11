---
template:
  name: Budget
  kind: sheet
  description: household costs, planned and actual, with a total
  order: 10
---
# Budget

| Category  |     Planned |      Actual |  Difference |
| --------- | ----------: | ----------: | ----------: |
| Rent      |             |             |      =B2-C2 |
| Food      |             |             |      =B3-C3 |
| Transport |             |             |      =B4-C4 |
| Fun       |             |             |      =B5-C5 |
| Total     | =SUM(B2:B5) | =SUM(C2:C5) | =SUM(D2:D5) |
