---
template:
  name: A Tour of Spreadsheets
  kind: learn
  description: tables with formulas that add up a hiking trip
  order: 20
---
# A Tour of Spreadsheets

A spreadsheet here is a plain markdown table. Put the cursor in a table and press Alt+A to work on it as a grid, with cell names like B2 and formulas that start with =.

These numbers are for a made-up day of hiking from Sunrise on Mount Rainier.

## The route

| Leg                        |       Miles | Climb in feet |
| -------------------------- | ----------: | ------------: |
| Sunrise to Frozen Lake     |         2.6 |           700 |
| Frozen Lake to the lookout |         1.4 |           800 |
| Lookout back to Sunrise    |         3.8 |            50 |
| Total                      | =SUM(B2:B4) |   =SUM(C2:C4) |

Change a number of miles and the total follows.

## Food for three people

| Item           | Each | Price |        Cost |
| -------------- | ---: | ----: | ----------: |
| Sandwiches     |    3 |  6.50 |      =B2*C2 |
| Apples         |    6 |  0.80 |      =B3*C3 |
| Trail mix bags |    3 |  2.25 |      =B4*C4 |
| Total          |      |       | =SUM(D2:D4) |

## Try this

- Open a table with Alt+A, move with the arrow keys and type to change a cell.
- Start a cell with = to write a formula, like =B2*2.
- Press Escape to go back to writing.
