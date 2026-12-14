-- The complete current schema of the PostgreSQL database. Each table names
-- its owner: the bounded context or internal/pkg/runtime capability that alone maps
-- it. A change edits this file and appends the statements that make it to a
-- patch in patches/, headed by Intent, Compatibility and Reversal comments;
-- make integration checks that the patches rebuild this file.
--
-- Text is TEXT with a CHECK on char_length, identifiers COLLATE "C" so they
-- compare and sort byte for byte, and time TIMESTAMPTZ. Text without a
-- collation takes the database's, which compares case-sensitively. A UUID,
-- such as an Aggregate's ID, is uuid: 16 bytes that compare byte for byte, so
-- a UUIDv7 key sorts in creation order. A patch that alters a table sets
-- lock_timeout before its DDL, so a statement that waits for its lock gives up
-- instead of blocking every later query on the table.

-- Owner: outbox
-- Outbox records, one per transaction and must-run handler. Mirrors
-- contrib/event/outbox/pgx Store.Schema; change both together.
CREATE TABLE outbox_records (
  id              TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (char_length(id) <= 64),
  handler         TEXT COLLATE "C" NOT NULL CHECK (char_length(handler) <= 191),
  events          JSON         NOT NULL,
  event_count     INTEGER      NOT NULL,
  progress        INTEGER      NOT NULL,
  status          SMALLINT     NOT NULL,
  attempts        INTEGER      NOT NULL,
  lease_owner     TEXT COLLATE "C" NOT NULL CHECK (char_length(lease_owner) <= 191),
  lease_until     TIMESTAMPTZ  NOT NULL,
  next_attempt_at TIMESTAMPTZ  NOT NULL,
  last_error      TEXT         NOT NULL,
  trace           JSONB,
  created_at      TIMESTAMPTZ  NOT NULL,
  updated_at      TIMESTAMPTZ  NOT NULL
);
CREATE INDEX outbox_records_pending_idx ON outbox_records (handler, next_attempt_at) WHERE status = 1;
CREATE INDEX outbox_records_failed_idx ON outbox_records (created_at) WHERE status = 3;
CREATE INDEX outbox_records_done_idx ON outbox_records (updated_at) WHERE status = 2;
COMMENT ON TABLE outbox_records IS 'Outbox records of must-run Domain Event handlers';

-- Owner: idempotency
-- Idempotency records of requests that carry a request ID. Mirrors
-- contrib/idempotency/pgx Store.Schema; change both together.
CREATE TABLE idempotency_records (
  scope       TEXT COLLATE "C" NOT NULL CHECK (char_length(scope) <= 191),
  idem_key    TEXT COLLATE "C" NOT NULL CHECK (char_length(idem_key) <= 191),
  fingerprint TEXT COLLATE "C" NOT NULL CHECK (char_length(fingerprint) <= 128),
  status      SMALLINT     NOT NULL,
  response    BYTEA,
  owner       TEXT COLLATE "C" NOT NULL CHECK (char_length(owner) <= 191),
  attempt     INTEGER      NOT NULL,
  lease_until TIMESTAMPTZ  NOT NULL,
  created_at  TIMESTAMPTZ  NOT NULL,
  updated_at  TIMESTAMPTZ  NOT NULL,
  expires_at  TIMESTAMPTZ  NOT NULL,
  PRIMARY KEY (scope, idem_key)
);
CREATE INDEX idempotency_records_expires_idx ON idempotency_records (expires_at);

-- Owner: messagebus
-- Inbox records, one per consumer and consumed message ID. Mirrors
-- contrib/message/inbox/pgx Store.Schema; change both together.
CREATE TABLE inbox_records (
  consumer     TEXT COLLATE "C" NOT NULL CHECK (char_length(consumer) <= 191),
  message_id   TEXT COLLATE "C" NOT NULL CHECK (char_length(message_id) <= 191),
  processed_at TIMESTAMPTZ  NOT NULL,
  PRIMARY KEY (consumer, message_id)
);
CREATE INDEX inbox_records_processed_idx ON inbox_records (processed_at);

-- Owner: user
-- The User Aggregate; a deleted User keeps its row with deleted_at set. The
-- indexes hold active Users only and serve name-prefix lookups and the
-- newest-first keyset page.
CREATE TABLE user_account (
  id         UUID         NOT NULL PRIMARY KEY,
  name       TEXT         NOT NULL CHECK (char_length(name) <= 24),
  password   TEXT COLLATE "C" NOT NULL CHECK (char_length(password) <= 128),
  email      TEXT         NOT NULL CHECK (char_length(email) <= 254),
  version    INTEGER      NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at TIMESTAMPTZ  NOT NULL,
  updated_at TIMESTAMPTZ  NOT NULL,
  deleted_at TIMESTAMPTZ
);
CREATE INDEX user_account_active_name_idx ON user_account (name text_pattern_ops) WHERE deleted_at IS NULL;
CREATE INDEX user_account_active_idx ON user_account (id) WHERE deleted_at IS NULL;
COMMENT ON TABLE user_account IS 'User Aggregate persistence';
COMMENT ON COLUMN user_account.id IS 'User UUIDv7; sorts in creation order';
COMMENT ON COLUMN user_account.name IS 'User display name';
COMMENT ON COLUMN user_account.password IS 'Bcrypt password hash';
COMMENT ON COLUMN user_account.email IS 'Normalized email address';
COMMENT ON COLUMN user_account.version IS 'Optimistic lock version';
COMMENT ON COLUMN user_account.created_at IS 'Creation time';
COMMENT ON COLUMN user_account.updated_at IS 'Update time';
COMMENT ON COLUMN user_account.deleted_at IS 'Soft deletion time; NULL means active';

-- Owner: user
-- Role: projection
-- The Daily Registrations read model, projected from UserCreated; rebuildable
-- from user_account.
CREATE TABLE user_registration_daily (
  day           DATE    NOT NULL PRIMARY KEY,
  registrations BIGINT  NOT NULL DEFAULT 0 CHECK (registrations >= 0)
);
COMMENT ON TABLE user_registration_daily IS 'Daily User registrations read model';
COMMENT ON COLUMN user_registration_daily.day IS 'UTC calendar day';
COMMENT ON COLUMN user_registration_daily.registrations IS 'Users created on the day';

-- Owner: notification
-- The WelcomeNotification Aggregate.
CREATE TABLE welcome_notification (
  id                UUID         NOT NULL PRIMARY KEY,
  recipient_address TEXT         NOT NULL CHECK (char_length(recipient_address) <= 254),
  recipient_name    TEXT         NOT NULL CHECK (char_length(recipient_name) <= 64),
  reference         TEXT COLLATE "C" NOT NULL CHECK (char_length(reference) <= 191),
  status            SMALLINT     NOT NULL CHECK (status IN (1, 2)),
  version           INTEGER      NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at        TIMESTAMPTZ  NOT NULL,
  updated_at        TIMESTAMPTZ  NOT NULL
);
COMMENT ON TABLE welcome_notification IS 'Welcome Notification persistence';
COMMENT ON COLUMN welcome_notification.id IS 'Notification UUIDv7';
COMMENT ON COLUMN welcome_notification.recipient_address IS 'Recipient email address';
COMMENT ON COLUMN welcome_notification.recipient_name IS 'Recipient display name';
COMMENT ON COLUMN welcome_notification.reference IS 'Upstream message that requested it';
COMMENT ON COLUMN welcome_notification.status IS '1 pending, 2 sent';
COMMENT ON COLUMN welcome_notification.version IS 'Optimistic lock version';
COMMENT ON COLUMN welcome_notification.created_at IS 'Creation time';
COMMENT ON COLUMN welcome_notification.updated_at IS 'Update time';
