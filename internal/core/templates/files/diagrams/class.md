---
template:
  name: Class Diagram
  kind: diagram
  description: types, fields, methods and how they relate
  order: 40
---
# Class Diagram

```mermaid
classDiagram
    class Animal {
        +String name
        +speak()
    }
    class Dog
    Animal <|-- Dog
```
