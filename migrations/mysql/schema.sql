-- The complete current schema of the MySQL database. Each table names its
-- owner: the bounded context or internal/pkg/runtime capability that alone maps it.
-- A change edits this file and appends the statements that make it to a
-- patch in patches/, headed by Intent, Compatibility and Reversal comments;
-- make integration checks that the patches rebuild this file.

-- Owner: outbox
-- Outbox records, one per transaction and must-run handler. Mirrors
-- contrib/event/outbox/xorm Store.Schema; change both together.
CREATE TABLE `outbox_records` (
  `id` varchar(64) NOT NULL COMMENT 'Record ID; message IDs are derived from it',
  `handler` varchar(191) NOT NULL COMMENT 'Must-run handler Name',
  `events` longtext NOT NULL COMMENT 'The transaction''s events for this handler, as JSON',
  `event_count` int NOT NULL COMMENT 'Number of events in events',
  `progress` int NOT NULL COMMENT 'Events done; only grows',
  `status` tinyint NOT NULL COMMENT 'Pending, completed, or failed',
  `attempts` int NOT NULL COMMENT 'Leases taken on the record',
  `lease_owner` varchar(191) NOT NULL COMMENT 'Relay holding the lease',
  `lease_until` bigint NOT NULL COMMENT 'Lease expiry in microseconds',
  `next_attempt_at` bigint NOT NULL COMMENT 'Next claim time in microseconds',
  `last_error` mediumtext NOT NULL COMMENT 'Error of the last failed attempt',
  `trace` text NOT NULL COMMENT 'Trace carrier of the dispatching request',
  `created_at` bigint NOT NULL COMMENT 'Commit time in microseconds',
  `updated_at` bigint NOT NULL COMMENT 'Update time in microseconds',
  PRIMARY KEY (`id`),
  KEY `idx_due` (`status`, `handler`, `next_attempt_at`, `lease_until`, `created_at`),
  KEY `idx_counts` (`status`, `handler`, `created_at`),
  KEY `idx_created` (`status`, `created_at`),
  KEY `idx_updated` (`status`, `updated_at`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_0900_bin
  COMMENT='Outbox records of must-run Domain Event handlers';

-- Owner: idempotency
-- Idempotency records of requests that carry a request ID. Mirrors
-- contrib/idempotency/xorm Store.Schema; change both together.
CREATE TABLE `idempotency_records` (
  scope       VARCHAR(191) NOT NULL,
  idem_key    VARCHAR(191) NOT NULL,
  fingerprint VARCHAR(128) NOT NULL,
  status      TINYINT      NOT NULL,
  response    LONGBLOB,
  owner       VARCHAR(191) NOT NULL,
  attempt     INT          NOT NULL,
  lease_until BIGINT       NOT NULL,
  created_at  BIGINT       NOT NULL,
  updated_at  BIGINT       NOT NULL,
  expires_at  BIGINT       NOT NULL,
  PRIMARY KEY (scope, idem_key),
  KEY idx_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- Owner: messagebus
-- Inbox records, one per consumer and consumed message ID. Mirrors
-- contrib/message/inbox/xorm Store.Schema; change both together.
CREATE TABLE `inbox_records` (
  consumer     VARCHAR(191) NOT NULL,
  message_id   VARCHAR(191) NOT NULL,
  processed_at BIGINT       NOT NULL,
  PRIMARY KEY (consumer, message_id),
  KEY idx_processed_at (processed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- Owner: user
-- The User Aggregate; the indexes serve name-prefix lookups and the
-- newest-first keyset page.
CREATE TABLE `user_account` (
  `id` varchar(36) NOT NULL COMMENT 'User UUIDv7; sorts in creation order',
  `name` varchar(24) NOT NULL DEFAULT '' COMMENT 'User display name',
  `password` varchar(128) NOT NULL DEFAULT '' COMMENT 'Bcrypt password hash',
  `email` varchar(48) NOT NULL DEFAULT '' COMMENT 'Normalized email address',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Optimistic lock version',
  `created_at` bigint NOT NULL DEFAULT '0' COMMENT 'Creation timestamp in milliseconds',
  `updated_at` bigint NOT NULL DEFAULT '0' COMMENT 'Update timestamp in milliseconds',
  `deleted_at` bigint NOT NULL DEFAULT '0' COMMENT 'Soft deletion timestamp; 0 means active',
  PRIMARY KEY (`id`),
  KEY `idx_name_deleted_at` (`name`, `deleted_at`),
  KEY `idx_deleted_at_id` (`deleted_at`, `id`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci
  COMMENT='User Aggregate persistence';

-- Owner: user
-- Role: projection
-- The Daily Registrations read model, projected from UserCreated; rebuildable
-- from `user_account`.
CREATE TABLE `user_registration_daily` (
  `day` date NOT NULL COMMENT 'UTC calendar day',
  `registrations` bigint unsigned NOT NULL DEFAULT '0' COMMENT 'Users created on the day',
  PRIMARY KEY (`day`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci
  COMMENT='Daily User registrations read model';

-- Owner: notification
-- The WelcomeNotification Aggregate.
CREATE TABLE `welcome_notification` (
  `id` varchar(36) NOT NULL COMMENT 'Notification UUIDv7',
  `recipient_address` varchar(254) NOT NULL COMMENT 'Recipient email address',
  `recipient_name` varchar(64) NOT NULL COMMENT 'Recipient display name',
  `reference` varchar(191) NOT NULL COMMENT 'Upstream message that requested it',
  `status` tinyint unsigned NOT NULL COMMENT '1 pending, 2 sent',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Optimistic lock version',
  `created_at` bigint NOT NULL DEFAULT '0' COMMENT 'Creation timestamp in milliseconds',
  `updated_at` bigint NOT NULL DEFAULT '0' COMMENT 'Update timestamp in milliseconds',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci
  COMMENT='Welcome Notification persistence';
