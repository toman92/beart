# **System Architecture & Design Specification**

## **1\. Storage Architecture & Definitive Schema**

To support sub-tasks, a Directed Acyclic Graph (DAG) for dependencies, and a cryptographically audited activity history, the storage layer requires five core relational tables.

### **SQLite Configuration (The Pragmas)**

The Go engine will initialize every database connection pool with the following execution profile to guarantee high performance during concurrent execution:

SQL  
PRAGMA journal\_mode \= WAL;  
PRAGMA synchronous \= NORMAL;  
PRAGMA foreign\_keys \= ON;  
PRAGMA busy\_timeout \= 5000;

### **Complete Schema DDL**

SQL  
\-- 1\. Projects: The top-level namespace container  
CREATE TABLE projects (  
    id TEXT PRIMARY KEY CHECK(length(id) \== 36),  
    name TEXT NOT NULL CHECK(length(trim(name)) \> 0),  
    identifier TEXT UNIQUE NOT NULL CHECK(length(identifier) BETWEEN 2 AND 5)  
);

\-- 2\. Cycles: Time-bounded iterations bound to a project  
CREATE TABLE cycles (  
    id TEXT PRIMARY KEY CHECK(length(id) \== 36),  
    project\_id TEXT NOT NULL,  
    name TEXT NOT NULL CHECK(length(trim(name)) \> 0),  
    start\_date TEXT NOT NULL CHECK(date(start\_date) IS NOT NULL),  
    end\_date TEXT NOT NULL CHECK(date(end\_date) IS NOT NULL),  
    FOREIGN KEY(project\_id) REFERENCES projects(id) ON DELETE CASCADE,  
    CHECK(date(start\_date) \<= date(end\_date))  
);

\-- 3\. Issues: The central work entity supporting hierarchical nesting (sub-tasks)  
CREATE TABLE issues (  
    id TEXT PRIMARY KEY CHECK(length(id) \== 36),  
    project\_id TEXT NOT NULL,  
    cycle\_id TEXT,  
    parent\_id TEXT,  
    sequence\_number INTEGER NOT NULL,  
    issue\_key TEXT UNIQUE NOT NULL, \-- e.g., 'ENG-104'  
    title TEXT NOT NULL CHECK(length(trim(title)) \> 0),  
    description TEXT NOT NULL DEFAULT '',  
    state TEXT NOT NULL CHECK(state IN ('backlog', 'todo', 'in\_progress', 'review', 'done')),  
    created\_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),  
    FOREIGN KEY(project\_id) REFERENCES projects(id) ON DELETE RESTRICT,  
    FOREIGN KEY(cycle\_id) REFERENCES cycles(id) ON DELETE SET NULL,  
    FOREIGN KEY(parent\_id) REFERENCES issues(id) ON DELETE CASCADE,  
    CHECK(id \<\> parent\_id)  
);

\-- 4\. Issue Dependencies: Adjacency list defining the DAG relationships  
CREATE TABLE issue\_dependencies (  
    blocking\_issue\_id TEXT NOT NULL,  
    blocked\_issue\_id TEXT NOT NULL,  
    created\_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),  
    PRIMARY KEY (blocking\_issue\_id, blocked\_issue\_id),  
    FOREIGN KEY(blocking\_issue\_id) REFERENCES issues(id) ON DELETE CASCADE,  
    FOREIGN KEY(blocked\_issue\_id) REFERENCES issues(id) ON DELETE CASCADE,  
    CHECK(blocking\_issue\_id \<\> blocked\_issue\_id)  
);

\-- 5\. Issue Activities: The linear cryptographic audit trail  
CREATE TABLE issue\_activities (  
    id TEXT PRIMARY KEY CHECK(length(id) \== 36),  
    issue\_id TEXT NOT NULL,  
    actor TEXT NOT NULL CHECK(actor IN ('user', 'agent')),  
    event\_type TEXT NOT NULL CHECK(event\_type IN ('create', 'update\_state', 'update\_spec', 'change\_cycle', 'add\_dependency')),  
    field\_changed TEXT NOT NULL DEFAULT '',  
    old\_value TEXT,  
    new\_value TEXT,  
    created\_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),  
    prev\_hash TEXT,  
    current\_hash TEXT NOT NULL,  
    FOREIGN KEY(issue\_id) REFERENCES issues(id) ON DELETE CASCADE  
);

## **2\. DAG Guard Rails & Cycle Detection**

To prevent logical loops in dependencies (e.g., Issue A blocks Issue B, which blocks Issue A), the Go core must validate mutations using a recursive query *before* committing a row to issue\_dependencies.  
When a client attempts to create a link where X blocks Y, the Go engine runs this validation transaction:

SQL  
WITH RECURSIVE check\_cycle(node) AS (  
    \-- Start with the target that is being blocked (Y)  
    VALUES(:blocked\_issue\_id)  
    UNION  
    \-- Recursively trace everything that Y blocks  
    SELECT dep.blocked\_issue\_id  
    FROM issue\_dependencies dep  
    JOIN check\_cycle cc ON dep.blocking\_issue\_id \= cc.node  
)  
SELECT EXISTS (  
    \-- If the proposed blocking node (X) shows up downstream, a cycle exists  
    SELECT 1 FROM check\_cycle WHERE node \= :blocking\_issue\_id  
);

If the query returns 1, the Go core aborts the transaction, returns an explicit architectural error code, and prevents database contamination.

## **3\. Communication Layer: Local Daemon IPC Contract**

To achieve high maintainability and speed, the application uses a decoupled layout where both the Native UI (Rust) and the Model Context Protocol (MCP) clients use the Go core as a centralized state machine.

* **Transport Mechanism:** Unix Domain Sockets (UDS) bound to a local runtime file path (e.g., $XDG\_RUNTIME\_DIR/local-tracker/core.sock).  
* **Protocol Framing:** Length-prefixed JSON-RPC 2.0 payloads. Every message is prefixed with a 4-byte big-endian unsigned integer indicating the length of the oncoming JSON string.

### **Core IPC Payload Schemas**

#### **Request Frame**

JSON  
{  
  "jsonrpc": "2.0",  
  "method": "issue.update\_state",  
  "params": {  
    "issue\_id": "8f3b610c-9d1a-4c22-b5e8-16ef20a3b110",  
    "state": "in\_progress",  
    "actor": "user"  
  },  
  "id": 1  
}

#### **Response Frame**

JSON  
{  
  "jsonrpc": "2.0",  
  "result": {  
    "issue\_id": "8f3b610c-9d1a-4c22-b5e8-16ef20a3b110",  
    "state": "in\_progress",  
    "sequence\_hash": "a4f8c2...3e90"  
  },  
  "id": 1  
}

## **4\. State Machine & Dependency Enforcement Rules**

An issue cannot transition cleanly if its dependent conditions are violated. The internal Go logic enforces two operational invariants:

1. **Blocker Enforcement:** An issue whose state is being moved out of backlog or todo must check its dependencies. If any entry in issue\_dependencies where this issue is the blocked\_issue\_id has a state other than done, the transition is rejected.  
2. **Parent-Child Rollups:** When all sub-tasks (parent\_id \== main\_id) transition to done, the parent issue automatically updates its status to review or done depending on project constraints. Conversely, if a parent issue moves to in\_progress, its sub-tasks update to match if they are currently in backlog.

## **5\. Directory Layout & XDG Compliance**

The system will layout files strictly adhering to the XDG Base Directory Specification on Linux to maintain an uncluttered filesystem.

\~/.config/local-tracker/  
├── config.toml               \# Daemon behaviors, logging parameters

\~/.local/share/local-tracker/  
└── data.db                   \# The primary SQLite database file

/run/user/1000/local-tracker/  
└── core.sock                 \# Volatile Unix Domain Socket for IPC


