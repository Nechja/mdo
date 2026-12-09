package layout_test

import "strings"

const ciPipeline = `flowchart TD
    push([Push]) --> lint[Lint]
    subgraph build [Build]
        lint --> test[Unit tests]
        test --> compile[Compile]
    end
    compile --> staging[(Deploy staging)]
    staging --> approve{Approve?}
    approve -->|yes| prod[Deploy prod]
    approve -->|no| fix[Fix it]
    fix -.->|retry| lint`

const loginSequence = `sequenceDiagram
    actor User
    participant Browser
    participant API
    participant DB
    User->>Browser: enter credentials
    Browser->>+API: POST /login
    API->>DB: find user
    DB-->>API: user row
    alt password ok
        API-->>Browser: 200 + token
        Browser-->>User: dashboard
    else wrong password
        API-->>-Browser: 401
        Note over Browser: show error
    end`

const erModel = `erDiagram
    CUSTOMER ||--o{ ORDER : places
    ORDER ||--|{ LINE_ITEM : contains
    PRODUCT ||--o{ LINE_ITEM : "ordered in"
    CUSTOMER {
        string name
        string email
    }
    ORDER {
        int id
        date placed
    }
    PRODUCT {
        string sku
        float price
    }`

const stateMachine = `stateDiagram-v2
    [*] --> Idle
    Idle --> Loading : fetch
    Loading --> Success : ok
    Loading --> Error : fail
    Error --> Loading : retry
    Success --> [*]`

var samples = []struct{ name, src string }{
	{"ci-td", ciPipeline},
	{"ci-lr", strings.Replace(ciPipeline, "flowchart TD", "flowchart LR", 1)},
	{"login", loginSequence},
	{"er", erModel},
	{"state", stateMachine},
}
