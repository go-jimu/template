# Go-Jimu DDD Template

An executable reference for a small Domain-Driven Design service in Go, on
[go-jimu components](https://github.com/go-jimu/components), Uber Fx,
ConnectRPC, pgx, PostgreSQL, Kafka, and asynq on Redis.

This branch, `postgresql`, is the PostgreSQL variant; `master` is the MySQL
variant on xorm. The two differ only in the files bound to the database:
`internal/pkg/runtime/database`, the store wiring in `internal/pkg/runtime`,
each context's `infrastructure`, `migrations`, and the configuration. A change
to any other file lands on one branch and is cherry-picked to the other.

Package docs (`go doc ./...`) state each package's contract. This README holds
what code cannot: how to run and change it, the domain model, and the design
decisions. Surface any contradiction between code and those two sections.

## Getting started

Requirements: Go 1.26+, PostgreSQL 14+, Kafka, Redis, Make; Docker for `make
integration`.

~~~bash
psql -U postgres -d jimu -f migrations/postgresql/schema.sql   # create the schema
make server                                                    # run from the repository root
go run ./cmd/client                                            # call the example client
~~~

Kafka needs one topic per published message kind, such as
`user.integration.v1.UserRegisteredV1`.

## Making a change

1. Name the trigger, the use case, the invariant's owner, and the outcome.
2. Update "Domain model" or "Design decisions" in the same change when
   business meaning or a design choice changes.
3. Place code by "Conventions" and register it in its context's Fx module.
4. Done when `make verify` passes with no lint warnings either, plus `make
   integration` when SQL, the schema, or a repository changed. On this
   branch, run it as `SCHEMA_BASE=origin/postgresql make integration`, so the
   schema check replays patches onto this branch's schema, not `master`'s.

The infrastructure (`cmd/server/main.go` and `main_test.go`,
`internal/pkg/runtime`, `configs`, `migrations/postgresql/schema.sql` up to
the first context's table, the Makefile, `.gitignore`, and
`.github/workflows/ci.yml`) has the shape `go tool jimu new --database
postgresql` generates with every capability. The template leads: change it
here, then open a go-jimu/jimu issue so the skeleton follows.
`scripts/regenerate.sh <jimu version>` takes in a jimu release; it overwrites
these files, so review its diff and keep what the skeleton has not caught up
with. The script says which hand-written lines it carries over.

## Scope

The stack above is fixed; a library with the same role (Gin, GORM, another DI
container) stays out. The example implements exactly the "Domain model";
email uniqueness, activation, deletion, a real notification provider, and a
dead-letter store arrive only when the user asks.

## Conventions

`go tool jimu lint ./...` checks where code goes and what it may depend on.
`go tool jimu explain` lists every rule and design topic; `go tool jimu
explain <rule|group|topic>` states the target, an example, and how to move
existing code there. Start with `go tool jimu explain workflow`.

One convention has no rule: a function's doc is one sentence and its body has
no comments.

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
  defines no uniqueness, activation, or deletion use case; `user_account`
  keeps a `deleted_at` soft-deletion column (`NULL` means active) and indexes
  active rows as the aggregate persistence convention.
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

The server keeps serving for `connect.shutdown-delay` (5s) after readiness
turns `NOT_SERVING`. All shutdown steps run sequentially and share
`fx.StopTimeout` (30s): the stage timeouts (`connect.shutdown-delay` 5s,
`task.shutdown-timeout` 5s, `kafka.handler-timeout` 5s,
`eventbus.handler-timeout` 5s) total 20s, leaving headroom for in-flight RPC
drain and client close, and the kill grace period exceeds it, such as
Kubernetes `terminationGracePeriodSeconds: 40`. A task still running at
`task.shutdown-timeout` returns to its queue.

## License

MIT
