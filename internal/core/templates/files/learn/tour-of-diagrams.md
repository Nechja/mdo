---
template:
  name: A Tour of Diagrams
  kind: learn
  description: a flowchart of a hiking day that you can change by hand or with the mouse
  order: 30
---
# A Tour of Diagrams

A diagram is a block of plain text between two fences. The words say which boxes there are and how the arrows join them, and the picture is drawn from that.

This one is a made-up day of hiking from Sunrise on Mount Rainier.

```mermaid
flowchart TD
    start([Sunrise]) --> lake[Frozen Lake]
    lake --> sky{Clear sky?}
    sky -->|Yes| ridge[Burroughs Mountain]
    sky -->|No| lookout[Mount Fremont Lookout]
    ridge --> home([Back at Sunrise])
    lookout --> home
```

## Try this

- Put the cursor in the diagram and press Alt+Shift+M to edit it with boxes and arrows.
- Or change the text: rename a box between its brackets, or add a line like `lake --> camp[Camp]`.
- Insert, Diagram adds a new one to any note.
