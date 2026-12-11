---
template:
  name: ER Diagram
  kind: diagram
  description: entities, their fields and relationships
  order: 60
---
# ER Diagram

```mermaid
erDiagram
    CUSTOMER ||--o{ ORDER : places
    CUSTOMER {
        string name
    }
    ORDER {
        int id PK
    }
```
