-- schema.sql that widened email without a patch saying so.
CREATE TABLE `account` (
  `id` varchar(36) NOT NULL COMMENT 'Account UUIDv7',
  `email` varchar(64) NOT NULL DEFAULT '' COMMENT 'Email address',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Account';
