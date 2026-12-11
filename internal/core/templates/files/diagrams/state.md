---
template:
  name: State Diagram
  kind: diagram
  description: states and the events that move between them
  order: 50
---
# State Diagram

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Working: start
    Working --> Idle: done
    Working --> [*]
```
