-- Intent: store the WelcomeNotification Aggregate: one row per welcome owed
--   to a registered person, pending until delivered, then sent. Rows are read
--   by primary key only.
-- Compatibility: creates a new table; apply it, and 005, before deploying the
--   code that consumes UserRegisteredV1 into it.
-- Reversal: DROP TABLE `welcome_notification`; pending welcomes are lost,
--   and delivery tasks still queued then fail as unknown notifications.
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
