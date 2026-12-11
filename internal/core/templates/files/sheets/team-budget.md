---
template:
  name: Team Budget
  kind: sheet
  description: office costs against the budget with a total
  order: 20
---
# Team Budget

| Category  |      Budget |      Actual |  Difference |
| --------- | ----------: | ----------: | ----------: |
| Travel    |             |             |      =B2-C2 |
| Software  |             |             |      =B3-C3 |
| Equipment |             |             |      =B4-C4 |
| Training  |             |             |      =B5-C5 |
| Catering  |             |             |      =B6-C6 |
| Other     |             |             |      =B7-C7 |
| Total     | =SUM(B2:B7) | =SUM(C2:C7) | =SUM(D2:D7) |
