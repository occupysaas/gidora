
# Architecture: C4 model and BRACE study

This is a system study of Gidora at the repository level. It combines the C4
model with the B.R.A.C.E. technique:

- **B — Business:** why the system exists and who uses it.
- **R — Requirements:** observable behavior and system boundaries.
- **A — Architecture:** containers, components, responsibilities and
  dependencies.
- **C — Code:** entry points and representative implementation flows.
- **E — Execution:** startup, background work, delivery and operations.

The C4 zoom levels are used for architectural diagrams. They are not a
claim that each Gidora package is a separate deployment unit.

## Evidence

- **V — Verified:** established by this repository's code, configuration,
  migrations or tests.
- **L — Likely:** inferred from available evidence and not yet confirmed.
- **U — Unknown:** not established by this repository or this study.

Prefer a verified statement over an inferred or unknown one. Where a
production decision is not present, this document says that it is unknown
rather than presenting a convention as a fact.

## B — Business

Gidora is an issue tracker intended to serve clients that use the Jira Cloud
REST API. **[V]** It provides projects, issues, boards, sprints, workflows,
permissions, fields, notifications, automation, reports and imports.

Primary participants are:

| Participant | Responsibility |
|---|---|
| Person using a browser | Signs in, browses and changes projects and issues. |
| Jira-compatible API client | Calls the published REST contract. |
| Server administrator | Creates accounts and projects and configures server features. |
| Project administrator or lead | Configures project members, fields, workflows and access. |
| External program | Uses OAuth and webhooks or development-information APIs. |
| Mail server | Delivers notifications and password-related messages. |
| Identity provider | Authenticates people through OpenID Connect. |
| Jira Cloud site | Supplies projects and issue data during an import. |
| S3-compatible service | Optionally stores issue attachments. |

Important domain concepts include account, session, project, issue, issue type,
priority, status, workflow, transition, field, screen, board, sprint,
permission, role, comment, attachment and automation rule. **[V]**

The main business goal is to let a team plan and carry out work while remaining
compatible with Jira-compatible clients. The target environment, organization
size and service-level objectives are not established by this repository.
**[U]**

## C1 — System context

```mermaid
flowchart LR
    Person["Person<br/>Browser user"]
    Client["Jira-compatible client"]
    Admin["Server administrator"]
    Provider["OpenID Connect provider"]
    Mail["SMTP or OAuth email service"]
    Jira["Jira Cloud site"]
    S3["S3-compatible object storage"]
    Webhook["Webhook or external program"]

    Person -->|Uses| Gidora["Gidora<br/>Jira-compatible issue tracker"]
    Client -->|REST API| Gidora
    Admin -->|CLI and administration API| Gidora
    Provider -->|OIDC login and claims| Gidora
    Gidora -->|Notifications| Mail
    Gidora -->|OAuth and REST import| Jira
    Gidora -->|Stores attachments| S3
    Gidora -->|Signed events| Webhook
```

Gidora exposes browser pages and REST API routes through one HTTP process.
**[V]** External systems are optional or used for particular workflows; they are
not required for every Gidora deployment.

## R — Requirements

### Observable behavior

| Requirement | Evidence | Important outcome |
|---|---|---|
| Create and manage projects and accounts | [server routes](../internal/server/server.go) and project/auth packages | Private projects follow project visibility rules. |
| Create, read, edit and delete issues | [issues package](../internal/issues/) | Missing or invisible issues appear as nonexistent. |
| Run issue workflows and boards | [workflows package](../internal/workflows/) and [boards package](../internal/boards/) | Invalid moves and unauthorized transitions are refused. |
| Search issues and store saved filters | [search package](../internal/search/) and [filters package](../internal/filters/) | Search limits data to projects visible to the caller. |
| Configure fields, screens and schemes | [fields package](../internal/fields/) and [schemes package](../internal/schemes/) | Configuration participates in issue operations and permissions. |
| Apply permissions and issue security | [access package](../internal/access/) and [projects package](../internal/projects/) | Each operation uses the authenticated account and project visibility. |
| Store attachments | [attachments package](../internal/attachments/) | PostgreSQL is the default; a configured S3-compatible service replaces it. |
| Sign in by password or OIDC | [auth package](../internal/auth/) | Password and OIDC account paths share sessions and authorization. |
| Send live notifications and email | [notifications package](../internal/notifications/) | Pages can receive database news, while email delivery is queued. |
| Run scheduled and event automation | [automation package](../internal/automation/) | Rules match issues and enqueue bounded action work. |
| Deliver webhooks and app callbacks | [webhooks package](../internal/webhooks/) | Delivery has retries and an eventual stop policy. |
| Import from Jira Cloud | [Jira package](../internal/jira/) | CLI and HTTP flows copy supported projects and issues. |

### Constraints and boundaries

- PostgreSQL is the system of record. **[V]** Migrations run in one transaction
  and the server refuses databases from a newer Gidora. **[V]**
- The browser and API use the same origin and HTTP process. **[V]**
- REST operations are generated from the OpenAPI contract and matched by HTTP
  handlers. **[V]**
- Data for a project is limited through visibility checks and
  `visible_projects`. **[V]**
- Sessions and API tokens are hashed at rest. **[V]**
- Gidora may run behind a proxy, but proxy networks must be configured for
  trusted forwarding. **[V]**
- Production hosting, backups, data residency and scaling targets are
  deployment decisions rather than behaviors established here. **[U]**

## C2 — Containers

```mermaid
flowchart TB
    Person["Person or API client"]

    subgraph Deployment["One Gidora deployment"]
        Web["Browser SPA<br/>Vue, TypeScript, Pinia"]
        Server["Gidora server<br/>Go HTTP server and REST API"]
        Store["PostgreSQL<br/>Schema, projects, issues, sessions, queues"]
    end

    Identity["OpenID Connect provider"]
    Mail["SMTP or OAuth mail service"]
    S3["S3-compatible object storage"]
    Jira["Jira Cloud"]
    Webhook["Webhook endpoint"]

    Person -->|HTTPS| Web
    Web -->|HTTP API calls| Server
    Person -->|REST or basic auth| Server
    Server -->|SQL| Store
    Server -->|OIDC| Identity
    Server -->|SMTP or OAuth token flow| Mail
    Server -->|Optional S3 API| S3
    Server -->|Optional import| Jira
    Server -->|Signed delivery| Webhook
```

| Container | Responsibility |
|---|---|
| Browser SPA | Renders Gidora, maintains Pinia state, performs typed API calls and follows router/page boundaries. |
| Gidora server | Serves the SPA, registers HTTP routes, authenticates callers, validates operations and coordinates domain services. |
| PostgreSQL | Stores domain data, migrations, sessions, delivery queues and notification state. |

The Docker deployment runs the server and PostgreSQL in separate containers.
The server image is read-only and can only receive data from PostgreSQL and
explicit external integrations. **[V]**

## A — Architecture

### C3 — Server components

```mermaid
flowchart LR
    HTTP["HTTP surface<br/>internal/server"]
    Auth["Auth and identity"]
    Projects["Projects and access"]
    Issues["Issues and comments"]
    Search["Search and JQL"]
    Config["Fields, screens and schemes"]
    Boards["Boards and sprints"]
    Rules["Automation and rules"]
    Notify["Notifications and live news"]
    Integrations["Mail, webhooks, Jira import, S3"]
    Store["PostgreSQL store"]

    HTTP --> Auth
    HTTP --> Projects
    HTTP --> Issues
    HTTP --> Search
    HTTP --> Config
    HTTP --> Boards
    HTTP --> Rules
    HTTP --> Notify
    HTTP --> Integrations

    Auth --> Store
    Projects --> Store
    Issues --> Store
    Search --> Store
    Config --> Store
    Boards --> Store
    Rules --> Store
    Notify --> Store
    Integrations --> Store
```

Representative server components:

| Component | Responsibility |
|---|---|
| `internal/server` | Creates the complete HTTP handler and registers package routes. |
| `internal/auth` | Sessions, API tokens, passwords, OIDC, OAuth, SCIM and account authorization. |
| `internal/projects`, `internal/access` | Project visibility, membership, roles and access decisions. |
| `internal/issues`, `internal/comments` | Issue lifecycle, rich text, fields, links, worklogs and comments. |
| `internal/search`, `internal/jql` | JQL parsing and database-backed issue search. |
| `internal/fields`, `internal/schemes`, `internal/workflows` | Issue configuration and transition behavior. |
| `internal/boards`, `internal/sprints` | Board views, moves and sprint/report behavior. |
| `internal/automation`, `internal/rules`, `internal/events` | Rule matching, schedules and rule actions. |
| `internal/notifications`, `internal/push` | Email, live streams, notification preferences and device pushes. |
| `internal/webhooks`, `internal/outbound` | Event queues, delivery retries and external HTTP calls. |
| `internal/jira` | Jira Cloud checks and import workflows. |
| `internal/store` | PostgreSQL connection setup and migrations. |

### C3 — Browser components

The browser is organized by feature rather than only by page:

| Area | Responsibility |
|---|---|
| `web/src/issues` | Issue pages, dialogs, comments, fields and rich text. |
| `web/src/boards` | Boards, backlog, sprints and reports. |
| `web/src/projects` | Project pages, members, roles and project configuration. |
| `web/src/search` | JQL, simple search, filters and bulk operations. |
| `web/src/workflows` | Workflow editor and transition configuration. |
| `web/src/automation` | Automation rule setup and execution trials. |
| `web/src/notifications` | Notification pages, preferences and live updates. |
| `web/src/api` | OpenAPI-generated types and the typed API client. |
| `web/src/stores` | Cross-page session and locale state. |
| `web/src/ui` | Shared controls and layout components. |

The browser starts by loading locale state, then mounts the Vue application
with the router and Pinia. **[V]**

## C — Code

### C4 — Server entry points

The main server starts in [`cmd/gidora/main.go`](../cmd/gidora/main.go). The
`run` path opens PostgreSQL, loads configuration and mail/S3 integrations,
creates the HTTP handler and starts background services. **[V]**

[`internal/server/server.go`](../internal/server/server.go) is the route
composition root. It registers authentication, project, issue, search, board,
notification, webhook and administrative services on one `http.ServeMux`.
**[V]**

[`internal/store/store.go`](../internal/store/store.go) opens the PostgreSQL
pool and applies embedded migrations. It refuses an incomplete or newer
schema. **[V]**

### C4 — Representative issue read

```mermaid
sequenceDiagram
    participant Browser
    participant HTTP as internal/server HTTP handler
    participant Auth as auth.Service
    participant Issue as issues.Service
    participant DB as PostgreSQL

    Browser->>HTTP: GET issue
    HTTP->>Auth: Require and resolve account
    Auth->>DB: Validate session or API token
    DB-->>Auth: Account and session result
    Auth->>Issue: Authorized request
    Issue->>DB: Read issue and visible project data
    DB-->>Issue: Issue or no result
    Issue-->>HTTP: Issue response or 404
    HTTP-->>Browser: JSON
```

An issue in an invisible project is treated like no issue. **[V]** The exact
handler and field shape is covered by the generated API contract and the
route implementation rather than this study.

### C4 — Representative issue update

```mermaid
sequenceDiagram
    participant Browser
    participant HTTP as internal/server HTTP handler
    participant Issue as issues.Service
    participant DB as PostgreSQL
    participant Events as Events and automation

    Browser->>HTTP: Update issue
    HTTP->>Issue: Authorized operation
    Issue->>DB: Validate fields and project visibility
    Issue->>DB: Transactionally write allowed changes
    DB-->>Issue: Result
    Issue->>Events: Publish issue/news events
    Events-->>DB: Queue live news, notifications or webhooks
    Issue-->>Browser: Updated issue
```

Database transactions and project visibility are the main correctness
boundaries. **[V]** Automation and notification side effects can be separate
queued work rather than blocking the browser response. **[V]**

## E — Execution

### Startup

The Docker Compose deployment starts a password-generator task, PostgreSQL and
Gidora. The Gidora container waits for PostgreSQL health, applies migrations,
starts the HTTP listener and serves the embedded Vue application. **[V]**

The command-line entry point also supports account setup, demo loading,
Jira import checks and file-storage validation. **[V]**

### Background work

| Process | Trigger | Repository behavior |
|---|---|---|
| Email delivery | Configured notifications and queue rows | A ticker retries and sends queued mail. |
| Live notifications | PostgreSQL `LISTEN/NOTIFY` | Pages receive a change signal and request fresh data themselves. |
| Automation schedules | Stored next-run time | A tick advances due schedules and creates bounded automation events. |
| Event automation | Issue or project changes | Matching rules enqueue actions. |
| Webhook delivery | Database webhook events | Multiple workers claim, retry, deliver and record deliveries. |
| Scheduled notifications | Stored schedule and notification configuration | Email and alert work is computed by notification services. |

The exact worker count and retry timing are implementation details in
[`internal/webhooks/send.go`](../internal/webhooks/send.go),
[`internal/automation/requests.go`](../internal/automation/requests.go) and
[`internal/notifications/`](../internal/notifications/). **[V]**

Gidora has no external message broker in the normal deployment. Queues are
PostgreSQL-backed rows with timers and workers inside the server process.
**[V]**

### Change delivery

A source change normally follows this route:

1. A developer builds and tests the Go and web work.
2. GitHub Actions validates the repository.
3. The release process builds the Docker image and publication artifacts.
4. Docker Compose or a host deploys the Gidora container and PostgreSQL.
5. Gidora applies migrations at startup before serving the new application.

The release scripts and workflows in [`.github/`](../.github/) establish the
repository's automation. **[V]** The organization-specific deployment target,
rollback ownership and production monitoring are unknown here. **[U]**

### Observability

The server logs operational errors and exposes `/healthz`. **[V]** Webhook
deliveries, notification and automation state are visible through domain APIs
where implemented. **[V]** A centralized metrics system, alert policy,
tracing backend and on-call ownership are not established. **[U]**

### Failure boundaries

- PostgreSQL unavailable: migrations and normal database operations cannot
  proceed. **[V]**
- SMTP unavailable: mail delivery remains retryable where the queue supports
  it. **[V]**
- OIDC unavailable: password and already authenticated sessions may still
  operate, subject to server configuration. **[L]**
- S3 unavailable: attachment operations that require object storage fail
  according to the configured storage path. **[V]**
- Webhook endpoint unavailable: delivery uses bounded retries and records
  failures. **[V]**
- Jira Cloud unavailable: import operations cannot complete. **[V]**
- Live news listener disconnected: Gidora reconnects and notifies open streams
  to ask for current state. **[V]**

## Reused study questions

This study can be deepened through the B.R.A.C.E. questions:

1. **Business:** verify stakeholder goals and participant roles.
2. **Requirements:** identify one feature and inspect its contract, handler,
   database query and browser flow.
3. **Architecture:** determine which components own and validate the feature.
4. **Code:** trace the request from the Vue call or CLI through route
   composition and migration-backed persistence.
5. **Execution:** inspect startup, workers, queues, configuration and failure
   recovery.

For a small change, only the relevant B.R.A.C.E. slice is needed. For a
production investigation or architectural change, add evidence for deployment,
ownership and operational unknowns.

## Code coverage

The repository has tests for both Go packages and browser behavior, but this
study does not claim that 100% of statements or branches are currently
covered. A 100% coverage target should mean that every production behavior
introduced by a change has a corresponding test at the appropriate level.

| Area | Verification |
|---|---|
| Go packages | Package tests run under race detection in GitHub Actions. |
| HTTP server | Integration tests exercise routes, authorization and PostgreSQL behavior. |
| Browser feature code | Vitest unit tests exercise TypeScript and Vue behavior. |
| Browser pages and dialogs | Playwright accessibility and interaction checks cover the rendered application. |
| Architecture changes | Add or update tests for changed entry points, boundaries and failure states. |

Coverage is an evidence signal, not a substitute for behavior tests or
review. It should be reported by the CI system rather than inferred from this
document.

## Data table view

The architecture inventory can be read as a table as well as by C4 or BRACE
level:

| Study view | Gidora evidence | C4 relationship |
|---|---|---|
| Business and people | Issue-tracking goals, projects, accounts and external participants | C1 context |
| Requirements and outcomes | API operations, issue workflows and failure behavior | C2 containers |
| Server components | HTTP routes, domain services and PostgreSQL boundaries | C3 components |
| Browser components | Vue feature areas and typed API client | C3 components |
| Entry points and rules | Server and browser startup, package methods and transactions | C4 code |
| Runtime and delivery | Docker Compose, workers, queues, health and external services | Runtime execution |

Gidora also already presents tabular data in two application patterns:

- Search results use an accessible wide-screen table and a card fallback on
  small screens.
- Report charts provide an optional same-data table view for people who do
  not use the chart pointer interaction.

## 10X architecture study

The sections below add ten study lenses. They are cumulative: a reader can
start with C1 for orientation or start with a specific operational question
and follow the links to code and tests.

### 1. Domain map

Gidora separates configuration from tenant-like project data. A project is
not merely a container for issues: it carries members, schemes, fields,
screens, workflows, boards, sprints and notification settings.

| Domain | Aggregate or owner | Adjacent domains |
|---|---|---|
| Identity | Accounts, sessions and API tokens | OIDC, SCIM, OAuth and groups |
| Projects | Project details, membership and roles | Permissions, trash and project categories |
| Issues | Issue fields, key, history and assignees | Comments, attachments, links and worklogs |
| Configuration | Issue types, statuses, priorities and resolutions | Fields, screens and schemes |
| Workflow | Statuses, transitions and rules | Boards and issue moves |
| Search | JQL parse, filters and issue listing | Custom fields and saved columns |
| Planning | Boards, backlogs and sprints | Reports, estimates and issue ranking |
| Collaboration | Comments, watchers, notifications and votes | Mail and live news |
| Integration | Webhooks, OAuth apps and Jira import | Development information and outbound HTTP |
| Storage | PostgreSQL, S3, avatars and attachment metadata | Backup and migration behavior |

The server packages are centered on these domains. The browser mirrors the
boundaries with feature directories, while the API contract provides the
shared vocabulary.

### 2. Trust and authorization boundaries

Every mutating or private-read request must establish two facts:

1. The caller is authenticated or otherwise permitted for the operation.
2. The caller can see or change the requested project and issue data.

```mermaid
flowchart TD
    Request["Browser or API request"] --> Session["Session or API token"]
    Session --> Account["Resolve account"]
    Account --> Operation["Operation-specific route"]
    Operation --> Visibility["visible_projects and project visibility"]
    Operation --> Permission["Permission or role check"]
    Operation --> Security["Issue security check"]
    Visibility --> DB["PostgreSQL"]
    Permission --> DB
    Security --> DB
    DB --> Response["Authorized result"]
```

| Boundary | Expected behavior | Verification |
|---|---|---|
| Authentication | Missing or invalid credentials are refused. | Server auth tests. |
| Project visibility | A hidden project appears as nonexistent. | Integration SQL and server tests. |
| Project permission | The requested action requires the relevant grant. | Permission and role tests. |
| Issue security | Secure issues are filtered for authorized readers. | Issue-security SQL tests. |
| Cross-origin requests | Browser state-changing requests use origin protection. | Server HTTP tests. |
| External callback URLs | Webhook and app URLs pass network and host checks. | Webhook URL tests. |
| Attachment ownership | A caller must retain project issue access. | Attachment route tests. |
| Administration | Server-only operations require administrator authority. | Administration tests. |

Authorization is enforced again at the database-facing operation where the
feature is performed. UI state is presentation only and must not authorize a
request.

### 3. Data ownership and persistence

PostgreSQL owns durable application state. Object storage owns attachment
blobs only when explicitly configured; PostgreSQL still owns their metadata.

| Data | Owner | Notes |
|---|---|---|
| Accounts and credentials | PostgreSQL | Password hashes and token hashes; plain credentials are not stored. |
| Sessions | PostgreSQL | Random session values with server-side lookup. |
| Projects and roles | PostgreSQL | Project visibility is implemented as database policy helpers. |
| Issues and history | PostgreSQL | Issue fields and change state use transactional SQL. |
| Workflows | PostgreSQL | Statuses, schemes, transitions and drafts are durable data. |
| Search state | PostgreSQL | JQL is evaluated against database records and visible projects. |
| Attachments | PostgreSQL or S3 | S3 mode requires matching metadata and object-storage configuration. |
| Email queue | PostgreSQL | Retries and delivery state belong to notification services. |
| Webhook queue | PostgreSQL | Delivery claims, attempts and response history are stored. |
| Automation state | PostgreSQL | Rule schedules and event rows coordinate execution. |
| Live news | PostgreSQL notifications | `LISTEN/NOTIFY` carries a change signal, not private data. |

Migrations are embedded in the server binary and applied in name order.
Several servers can synchronize migrations using a PostgreSQL advisory lock.
The server prevents a database from opening if it contains migrations unknown
to the running binary.

### 4. API and contract lifecycle

The contract is the external boundary between browser/API clients and server
implementations.

```mermaid
flowchart LR
    Spec["api/openapi.json"] --> Client["Generated TypeScript client"]
    Spec --> Types["Generated Go types"]
    Overlay["api/overlay.json"] --> Spec
    Operations["api/operations.json"] --> Spec
    Types --> Handlers["internal package handlers"]
    Client --> Pages["Vue pages"]
    Handlers --> DB["PostgreSQL"]
```

| Step | Responsibility |
|---|---|
| Declare operations | Document intended API operations and ownership. |
| Generate types | Keep Go and TypeScript shapes in sync with the contract. |
| Add handlers | Implement the route on the server side. |
| Add browser use | Call the typed client for application behavior. |
| Add mock behavior | Keep mock and browser flows usable without a server. |
| Integrate PostgreSQL | Provide real authorization and persistence behavior. |
| Test contract behavior | Cover status codes, payloads and missing or hidden resources. |

The `api/openapi.json` file is generated and should not be edited directly.
Changes start in the operation and overlay sources, then generate Go and
TypeScript types. API compatibility decisions are recorded outside this
architecture document.

### 5. Representative end-to-end workflows

#### Sign in

```mermaid
sequenceDiagram
    participant Browser
    participant HTTP
    participant Auth
    participant DB

    Browser->>HTTP: Sign-in request
    HTTP->>Auth: Validate credentials
    Auth->>DB: Compare account and password hash
    DB-->>Auth: Account
    Auth->>DB: Create hashed session record
    Auth-->>HTTP: HttpOnly session cookie
    HTTP-->>Browser: Authenticated session
```

Sessions last 30 days. Password sign-in can be disabled by configuration.
OIDC providers and API tokens use the same account and permission model after
authentication.

#### Create and read an issue

1. The browser sends a typed create request.
2. The server resolves the account and project.
3. Project visibility and project permissions are checked.
4. The issue key and record are created in a transaction.
5. Field values, rich-text content and metadata are persisted.
6. Live news, notifications or automation events are queued.
7. The response is returned with the published issue shape.

Reading follows the inverse read path but repeats project and issue-security
checks. A hidden issue must not distinguish itself from a missing issue.

#### Move an issue

1. The browser shows moves allowed for the current status.
2. The server resolves the issue, workflow and destination status.
3. Permission, role, security and transition rules are evaluated.
4. Required screens and field values are validated.
5. The status and history are written transactionally.
6. Post-transition actions, notifications or automation are queued.
7. The browser reloads or receives a live change signal.

#### Deliver a webhook

1. A domain change creates a webhook event row.
2. Workers claim a due event while preserving ordering for the same target.
3. The worker signs and sends the HTTP payload.
4. Success or failure is recorded as a delivery attempt.
5. Failure schedules a retry according to repository policy.
6. Long-lived or repeatedly failing webhooks stop or expire as defined.
7. Administrators can inspect deliveries through the management API.

### 6. Background processing model

Gidora uses database-backed coordination instead of a separate broker. This
keeps work on the same server and database but places responsibility for
crash-safe claims and repeated workers in application code.

| Worker | Coordination mechanism | Reliability concern |
|---|---|---|
| Live news | PostgreSQL dedicated listener | Reconnect and reconnect replay |
| Email | Database queue plus ticker | Retry state and send completion |
| Webhooks | Claimed database rows | Claim expiry, ordering and timeouts |
| Automation | Schedule and event tables | Prevent duplicate schedule advances |
| Scheduled notifications | Stored times and notification settings | Time zones and missed runs |
| Import | CLI or server run state | Resume and avoid duplicate import records |
| Attachment cleanup | Stored delete state | Object and metadata consistency |

A worker must be idempotent enough to survive restart and duplicate claiming.
At-least-once delivery means downstream handlers or integrations must tolerate
repeated notifications.

### 7. Deployment topology and configuration

```mermaid
flowchart TB
    ReverseProxy["Optional reverse proxy"] --> Gidora

    subgraph Host["Docker Compose or host deployment"]
        Password["One-time database password task"]
        Gidora["Gidora server container or process"]
        PostgreSQL["PostgreSQL 18"]
        Password --> PostgreSQL
        Gidora -->|Pool and migrations| PostgreSQL
    end

    Gidora -->|Optional| OIDC["OIDC provider"]
    Gidora -->|Optional| Mail["Mail server"]
    Gidora -->|Optional| Storage["S3-compatible storage"]
    Gidora -->|Optional| Jira["Jira Cloud"]
    Gidora -->|Optional| Webhook["Webhook endpoints"]
```

The server image is read-only, drops Linux capabilities and does not expose
PostgreSQL externally in the Compose deployment. **[V]**

| Configuration | Architectural effect |
|---|---|
| `GIDORA_DATABASE_URL` | Point of all durable application and queue state. |
| `GIDORA_URL` | Public origin, HTTPS and origin protection behavior. |
| `GIDORA_PROXIES` | Trusted forwarded client networks. |
| `GIDORA_OIDC_*` | Identity provider, scopes and account linking behavior. |
| `GIDORA_ATTACHMENT_MB` | Maximum attachment size and whether uploads are enabled. |
| `GIDORA_S3_*` | External attachment storage instead of PostgreSQL blobs. |
| `GIDORA_WEBHOOK_NETWORKS` | Additional networks that webhook delivery may reach. |
| `GIDORA_SMTP_*` | Email delivery provider and TLS behavior. |

Configuration should be validated before construction of the HTTP surface
where possible. Operational defaults must not silently weaken proxy,
network or origin protections.

### 8. Security architecture

| Concern | Repository control | Residual risk |
|---|---|---|
| Account credentials | Argon2id password hashes | Weak operator configuration or exposed database backups. |
| Session and token secrecy | Random values, hashed storage, HttpOnly cookies | Browser, host or database compromise. |
| Cross-site requests | Go cross-origin protection and trusted origins | Misconfigured public origin or proxy. |
| SQL injection | SQL parameters and PostgreSQL queries | Incorrect use of dynamic SQL or generated fragments. |
| Project disclosure | Visibility helpers used by reads and writes | Missing visibility check in a newly added route. |
| Issue disclosure | Project and issue-security checks | UI hiding data does not protect an endpoint. |
| Webhook disclosure | HMAC signing and outbound-network controls | Compromised secret or malicious in-repo destination policy. |
| External HTML/rich text | Sanitization and server link checks | Unknown rich-text elements or future editor features. |
| File types | Upload format and size controls | Image parsing or future storage parser vulnerabilities. |
| Secrets in configuration | Environment settings and deployment secret files | Host, shell and logs can still expose values. |
| Dependency supply chain | Dependency lockfiles and licence checks | Compromised upstream package or build infrastructure. |

Security decisions should be tested as behavior. A route test is not complete
until it verifies unauthorized, visible and hidden-project variants.

### 9. Observability and operations

The repository exposes `/healthz`, application logs and domain-specific
delivery state. A production deployment should add:

| Capability | Minimum production expectation |
|---|---|
| Health | Readiness and liveness distinguished from process liveness. |
| Metrics | Request rates, error rates, latency, pool use and queue depth. |
| Logs | Request ID, operation, result category and sanitized actor context. |
| Traces | HTTP-to-database spans and outbound delivery spans where enabled. |
| Alerts | PostgreSQL health, queue stall, migration failure and delivery failures. |
| Runbooks | Restore, migration rollback/upgrade, queue recovery and secret rotation. |
| Backups | Encrypted PostgreSQL backup and restore drill. |
| Capacity | Pool size, connection count, attachment size and database growth. |
| Upgrades | Compatibility check and database backup before migration. |

No production alert thresholds or service-level objectives are established
by the repository. These are deployment-specific unknowns.

### 10. 10X verification matrix

The goal is not line coverage alone. It is coverage of evidence, boundaries,
user-visible behavior and failure recovery.

| Lens | Minimum tests | 100% interpretation |
|---|---|---|
| B — Business | Representative person, project, issue and external-program flows | The behavior claimed by a change is exercised. |
| R — Requirements | Success and alternate outcomes for every added requirement | Observable contract behavior is asserted. |
| C1 — Context | External-system configuration and unavailable integration tests | Known boundaries have failure coverage. |
| C2 — Containers | Browser-to-server and server-to-PostgreSQL tests | Container responsibilities are exercised. |
| C3 — Components | Package tests for service composition and route registration | Component entry and exit behavior is exercised. |
| C4 — Code | Unit tests for parsing, validation, transactions and errors | Statements and branches relevant to behavior are covered. |
| E — Execution | Worker, schedule, retry, reconnect and shutdown tests | Runtime state transitions are exercised. |
| Security | Authenticated, unauthorized and hidden-resource variants | Every access boundary has negative coverage. |
| Data | Migration, transaction, rollback and visibility tests | Data invariants are exercised. |
| UI/data table | Unit, accessibility and responsive/table-fallback tests | Controls, labels, loading, errors and empty states are exercised. |

A 100% statement target is not inferred from passing tests. It must be
measured in CI with the repository's actual runner and a documented coverage
tool. Coverage jobs must not replace tests for correctness or behavior.

## Table-oriented architecture inventory

Use this table to turn any architecture change into a traceable implementation
plan:

| ID | BRACE lens | Component | Contract or entry point | Persistence | Failure behavior | Test |
|---|---|---|---|---|---|---|
| A-001 | Business | Project management | REST project routes | PostgreSQL projects | Hidden project behaves as missing | Project/server tests |
| A-002 | Requirements | Issue lifecycle | REST issue routes | PostgreSQL issues | Invalid or forbidden update | Issue/server tests |
| A-003 | Architecture | Workflow | Workflow routes and services | PostgreSQL workflow state | Illegal transition refused | Workflow tests |
| A-004 | Architecture | Board | Board routes and moves | PostgreSQL board/sprint state | Stale or unauthorized move | Board tests |
| A-005 | Code | JQL | Parse and search routes | PostgreSQL issue/search rows | Invalid query and hidden data | JQL/search tests |
| A-006 | Execution | Webhooks | Database event and sender | PostgreSQL webhook queue | Retry, timeout or disable | Webhook tests |
| A-007 | Execution | Automation | Schedule and event workers | PostgreSQL automation tables | Stop invalid rule | Automation tests |
| A-008 | Execution | Notifications | Live stream and email | PostgreSQL and SMTP | Disconnect or delivery failure | Notification tests |
| A-009 | Architecture | Attachments | Attachment routes | PostgreSQL or S3 | Missing blob or storage failure | Attachment tests |
| A-010 | Business | Jira import | CLI and import routes | PostgreSQL import state | Resume, stop or report failures | Jira import tests |

## Traceability checklist

For each future change:

1. Name the B.R.A.C.E. lens and C4 level that it changes.
2. Link the relevant contract operation or CLI entry point.
3. List the package and database tables responsible.
4. State authorization and project-visibility requirements.
5. Define success, alternate and failure outcomes.
6. Identify queue, timer or external integration effects.
7. Document configuration and migration effects.
8. Add unit, integration, browser and accessibility tests where applicable.
9. Record verified, likely and unknown statements.
10. Update this study when the implementation changes a container or
    component boundary.
