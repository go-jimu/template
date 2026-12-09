# Go-Jimu DDD Template

An executable reference for a small Domain-Driven Design service in Go, on
[go-jimu components](https://github.com/go-jimu/components), Uber Fx,
ConnectRPC, xorm, MySQL, Kafka, and asynq on Redis.

Package docs (`go doc ./...`) state each package's contract. This README holds
what code cannot: how to run and change it, the domain model, and the design
decisions. Surface any contradiction between code and those two sections.

## Getting started

Requirements: Go 1.26+, MySQL 8+, Kafka, Redis, Make; Docker for `make
integration`.

~~~bash
mysql -u root -p jimu < migrations/mysql/schema.sql   # create the schema
make server                                          # run from the repository root
make client                                          # call the example client
~~~

Kafka needs one topic per published message kind, such as
`user.integration.v1.UserRegisteredV1`.

## Making a change

1. Name the trigger, the use case, the invariant's owner, and the outcome.
2. Update "Domain model" or "Design decisions" in the same change when
   business meaning or a design choice changes.
3. Place code by "Conventions" and register it in its context's Fx module.
4. Done when `make verify` passes, plus `make integration` when SQL, the
   schema, or a repository changed.

## Scope

The stack above is fixed; a library with the same role (Gin, GORM, another DI
container) stays out. The example implements exactly the "Domain model";
email uniqueness, activation, deletion, a real notification provider, and a
dead-letter store arrive only when the user asks.

## Conventions

`internal/architecture_test.go` enforces the dependency rules; these are the
rest.

- **Domain**: Aggregates change state only through behavior methods. Domain
  Events carry `json` tags, since the Outbox stores them.
- **Application**: one `Application` per context, one method per write use
  case with its Command in the same file. A use case saves and dispatches in
  one `Within`, or `idempotency.DoWithin` when keyed by a request ID. Reads
  live in `application/query`; reactions to Domain Events in
  `application/eventhandler`.
- **Transport**: RPC, Message, and Task Handlers delegate once and map errors.
- **Infrastructure**: Repositories write through `jimuxorm.DB.Session(ctx)`;
  Data Objects convert in `convert.go`. Integration Messages are published
  only through `publication.Bind`.
- **Runtime**: `pkg.Module` holds what every service has. Each capability
  (`outbox`, `idempotency`, `messagebus`, `task`) is one package under
  `internal/pkg` with its own `Module`, configuration section, and tables,
  listed in `cmd/server/main.go`. Shared resources open and close in Fx hooks;
  running work joins `pkg.Lifecycle` through `pkg.Contribute` at its Stage.
- **Errors**: every error becomes an oops error once, at its origin: one we
  return is built there with `oops.With(...)` (`.New`, `.Errorf`, or `.Wrap`
  of a sentinel); a dependency's (anything outside this module, go-jimu
  components and contrib included) is wrapped where our code first receives
  it. From there it passes up unchanged, also through `Within`, `DoWithin`,
  and `JoinTx`; `fmt.Errorf("%w: %w", ErrPermanent, err)` only classifies
  it. The outermost boundary logs it once.
- **Schema**: `migrations/<database>/schema.sql` is the database's complete
  current schema; each table names its Owner, the context or `internal/pkg`
  capability that alone maps it. A change edits it and appends the same change
  under `patches/`, opening with Intent, Compatibility, and Reversal. Patches
  only grow; naming, grouping, and applying them belong to the release process.
- **Code**: a function's doc is one sentence and its body has no comments.

### Logging

The ConnectRPC interceptor writes one access log per RPC; an RPC, Event,
Message, or Task Handler logs only what its outcome does not show. Logs and
`oops.With` hold IDs and outcomes, never payloads, headers, credentials, DSNs,
emails, or names.

## Domain model

| Term | Meaning |
| --- | --- |
| User | A person identity with profile and credential, owned by the User context. |
| Registration | Creation of a valid User with a new stable identity. |
| Registration Request | A request to register, named by a client-generated request ID reused on every retry. |
| Credential | The secret that proves control of a User identity. |
| User Created | The User context's internal fact recorded at registration. |
| User Registered | The fact published to other contexts after a User was created. |
| Password Changed | The published fact that a User replaced their credential; never carries it. |
| Daily Registrations | The number of Users registered on each UTC day. |
| Welcome Notification | A welcome owed to a registered person: pending until delivered, then sent. |

- A Registration Request registers at most one User: within 24 hours, a retry
  with the same request ID, name, and email returns that User; another name
  or email is rejected. The password is not compared.
- The User context owns identity, display name, email, and credentials. It
  defines no uniqueness, activation, or deletion policy.
- A User change commits together with counting and publishing its facts.
  Those retry until they succeed and never roll the change back.
- Notification consumes `UserRegisteredV1` into one Welcome Notification per
  message and sends it at most once as far as it knows; a real provider
  deduplicates by the notification ID.

## Design decisions

### Contracts and exposure

The private contract (`proto/<context>/private`) changes with the deployment;
the public one (`proto/<context>/public`) only grows compatibly, a break
becoming `v2` beside `v1`. One listener serves both; the gateway authenticates
external callers, routes only `*.public.v*` in, and resets their trace
context. Service-to-service identity belongs to the platform; a service
authorizes access to its own resources in the Application.

### Integration Messages

Every Integration Message leaves through the Outbox, at least once, under a
message ID the consumer deduplicates by: the event's Delivery key, or the
fact's own identity when the translation sets `FactID`. A message that must
follow a must-run Event Handler's success is published from a Domain Event
that handler dispatches with `outbox.MarkDone`.

### Failures

- An unknown commit outcome makes the client retry `Create` with the same
  `request_id`: a committed one replays, a running one answers `aborted`
  until its `idempotency.lease` ends, and an uncommitted one runs again.
- Outbox records that fail permanently stop; failed records retry when an
  instance starts, and an operator skips one with `Store.Skip`.

### Welcome delivery

The Inbox makes a redelivered `UserRegisteredV1` a no-op for
`inbox.retention` (7 days; keep it above the topic's retention). The Outbox
enqueues one task per notification ID; asynq retries a failed delivery 25
times, then archives it for an operator.

### Access log levels

Successful and client-caused failed RPCs log at Info, so Error always means a
server fault.

### Shutdown

The server keeps serving for `connect.shutdown-delay` after readiness turns
`NOT_SERVING`. All shutdown steps share `fx.StopTimeout` (30s) and their
timeouts add up, so the kill grace period exceeds it, such as Kubernetes
`terminationGracePeriodSeconds: 40`. A task still running at
`task.shutdown-timeout` returns to its queue.

## License

MIT
