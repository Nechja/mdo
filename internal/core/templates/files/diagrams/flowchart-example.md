---
template:
  name: Flowchart Example
  kind: diagram
  description: a worked example with a decision
  order: 20
---
# Flowchart Example

```mermaid
flowchart TD
    start([Start]) --> idea[Have an idea]
    idea --> check{Worth it?}
    check -->|Yes| build[Build it]
    check -->|No| stop([Stop])
```
