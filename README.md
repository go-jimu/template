# Go-Jimu DDD Template

An executable reference for a small Domain-Driven Design service in Go, built
on [go-jimu components](https://github.com/go-jimu/components), Uber Fx,
ConnectRPC, xorm, MySQL, Kafka, and asynq on Redis.

The code is the reference: each package's doc (`go doc ./...`) states its
role and contract, and the tests show the behavior. This README holds what
the code cannot: how to run it, how to change it, and the business and design
decisions behind it. When code contradicts the "Domain model" or "Design
decisions", surface it to the user.

## Getting started

Requirements: Go 1.26+, MySQL 8+, Kafka, Redis, Make; Docker for `make
integration`.

~~~bash
cat migrations/*.sql | mysql -u root -p jimu   # create the schema
make server                                   # run from the repository root
make client                                   # call the example client
~~~

Kafka needs one topic per published message, named after its kind, such as
`user.integration.v1.UserRegisteredV1`. Tasks queue in Redis's `default`
queue; asynq tooling, such as `asynq dash`, inspects and reruns them.

## Making a change

1. Name the actor or trigger, the use case, the invariant's owner, and the
   observable outcome.
2. Update "Domain model" when accepted business meaning changes, and "Design
   decisions" when a design choice changes, in the same change.
3. Place the code by "Conventions", and register it in the owning bounded
   context's Fx module.
4. Add the test at the lowest boundary that catches the intended regression.
5. Done when `make verify` passes, and `make integration` too when SQL, a
   migration, or a repository changed.

## Scope

The stack is ConnectRPC, xorm, Uber Fx, MySQL, Kafka, asynq on Redis, and
the go-jimu components; a library serving the same role (Gin, GORM, a second DI container)
stays out. The example implements exactly the "Domain model": email
uniqueness, account activation, a deletion lifecycle (`deleted_at` is
technical), a real notification provider, and a dead-letter store for
Integration Messages arrive when the user asks, each starting from an explicit
failure-tolerance decision.

## Conventions

`internal/architecture_test.go` enforces the dependency rules; these are the
rest.

- **Domain**: the Aggregate changes state only through behavior methods; its
  fields are exported for Infrastructure's conversion alone. A Domain Event
  carries `json` tags, since the Outbox stores it.
- **Application**: one `Application` per context, one method per write use
  case, with its Command in the same file. A use case runs the Aggregate's
  behavior first, then saves and dispatches its events in one `Within`, or in
  `idempotency.DoWithin` when it takes a client request ID. Reads
  are query objects in `application/query` that never load the Aggregate. A
  handler in `application/eventhandler` reacts to a Domain Event with a
  business decision.
- **Transport**: inbound adapters only. An RPC handler or Message Handler
  delegates once and maps errors; it logs nothing it returns.
- **Infrastructure**: Repositories write in the use case's transaction
  (`jimuxorm.DB.Session(ctx)`); Data Objects convert explicitly in
  `convert.go`. Each published Integration Message is a translation and one
  `publish.Bind` line in `publication.Bind`; nothing else publishes.
- **Runtime**: a shared resource opens and closes in its constructor's Fx
  hooks; a component that runs work joins the Group in
  `internal/pkg/lifecycle.go`. Each component validates its own Option.
- **Errors**: wrap a dependency's error once where it enters our code, with
  `oops.With(...).Wrap(err)`; the outermost boundary prints it once, with
  `logging.Error(err)`.
- **Code**: exported identifiers have comments; adapters carry compile-time
  interface assertions. A migration opens with its intent, compatibility, and
  reversal; applied migrations are immutable.

### Logging

The ConnectRPC interceptor writes one access log per RPC, so a handler logs
only a fact its outcome does not show, with the request's ctx: Debug for a
diagnostic, Info for a business decision worth keeping. A log attribute, and
the `oops.With` context the access log prints, hold IDs and outcomes: log the
`user_id`, never a payload, header, credential, DSN, email, or name.

## Domain model

The accepted business model, and only that.

| Term | Meaning |
| --- | --- |
| User | A person identity with profile and credential data owned by the User context. |
| Registration | Creation of a valid User with a new stable identity. |
| Registration Request | A client's request to register, named by a request ID the client generates once and sends again on every retry of it. |
| Credential | The secret that proves control of a User identity. |
| User Created | The User context's internal fact recorded at registration. |
| User Registered | The stable fact published to other contexts after a User was created. |
| Password Changed | The fact that a User replaced their credential, published to other contexts, such as for a security notice. It never carries the credential. |
| Daily Registrations | The number of Users registered on each UTC day. |
| Welcome Notification | A welcome owed to a person registered upstream: requested once per registration, pending until delivered, then sent. |

A Registration Request registers at most one User: within the retention, 24
hours by default, a retry with the same request ID, name, and email returns
the registered User, and one with another name or email is rejected. The
password takes no part in telling a retry apart: the first one stays.

The User context is the source of truth for User identity, display name,
email, and credentials; `internal/business/user/domain` holds their rules. It
defines no email or display-name uniqueness, account activation, or deletion
lifecycle: those policies come from the user, never from common account
systems or database columns.

A User change commits together with the commitment to act on its facts, to
count and to publish them, or none of these. Each then retries until it
succeeds; one that can never succeed stops and waits for a restart or an
operator. No counting, publication, or notification failure rolls the User
change back.

The User context is upstream: it publishes `UserRegisteredV1` and
`PasswordChangedV1`. Notification is downstream and consumes
`UserRegisteredV1` as a historical snapshot, translated into its own
`Recipient` and `Reference`; nothing consumes `PasswordChangedV1` yet.
Notification owns the Welcome Notification: one per registration message,
however often it is delivered, and sent at most once as far as Notification
knows. A delivery the provider accepted but Notification failed to record is
attempted again, so a real provider deduplicates by the notification's ID.

## Design decisions

### Contracts and exposure

The private contract (`proto/<context>/private`) serves the deployment and
changes with it; the public one (`proto/<context>/public`) serves web and app
clients and only grows backward compatibly, a breaking change becoming `v2`
beside `v1`. One listener serves both: the gateway authenticates external
callers and routes only `*.public.v*` services in, and it starts or replaces
their trace context. Caller identity between services and per-procedure
access belong to the platform, such as a service mesh's authorization policy;
a service authorizes access to its own resources in the Application.

### Integration Messages

Every Integration Message leaves through the Outbox, so it is published at
least once, under a message ID the consumer deduplicates by: the event's
Delivery key, or one derived from the fact's own identity when the
translation sets `FactID`, as `UserRegistered` does with the User ID, so a
fact dispatched again publishes no second message. A message that must follow another handler's
success announces that handler's result: the handler dispatches a new Domain
Event in the transaction that calls `outbox.MarkDone`, and the publication
listens to that event.

### Failures

A commit whose reply is lost is `unknown` to the client: the User may exist.
`Create` takes a `request_id`, so the client retries with the same one: a
committed registration replays; one still running, or whose outcome was
unknown, answers `aborted` until it ends or its lease (`idempotency.lease`)
runs out; and one that did not commit then runs again. Records stay for
`idempotency.retention`, 24 hours by default, in `idempotency_records`, and the
Guard purges them after. A record holds the User ID and a digest of the name
and email, never the password.
A record whose handler fails permanently stops; failed records retry when an
instance starts, and an operator skips one event with `Store.Skip`, with
`Store.Counts` reporting each handler's backlog.

### Welcome delivery

A `UserRegisteredV1` message becomes a Welcome Notification in one
transaction that also records the message in the Inbox (`inbox_records`) and
the request's event in the Outbox, so a redelivery within `inbox.retention`, 7
days, changes nothing; set it above the topic's retention. The Outbox's
must-run handler enqueues the delivery task under the notification's ID, and
the worker delivers it: a failed delivery retries with backoff up to asynq's
25 retries, then the task is archived in Redis, where an operator reruns or
deletes it with asynq tooling. A task that finds the notification sent does
nothing.

### Access log levels

A successful RPC logs at Info, above the go-jimu components' Debug, because
the access log is the traffic record production keeps. A client-caused
failure is Info too, so Error means a server fault, never a client mistake.

### Shutdown

The server keeps serving for `connect.shutdown-delay` after readiness turns
`NOT_SERVING`, so load balancers stop routing first. The shutdown steps share
one deadline, `fx.StopTimeout` (30s), and their timeouts add up: the
orchestrator's kill grace period exceeds it, such as Kubernetes
`terminationGracePeriodSeconds: 40`, and a longer delay, handler timeout, or
`task.shutdown-timeout` raises both. A task still running at
`task.shutdown-timeout` returns to its queue and runs again.

## License

MIT
