---
template:
  name: Sequence Diagram
  kind: diagram
  description: who sends what to whom, in order
  order: 30
---
# Sequence Diagram

```mermaid
sequenceDiagram
    actor U as User
    participant A as App
    U->>A: Sign in
    A-->>U: Welcome back
```
