-- schema.sql at the merge-base: account without email.
CREATE TABLE `account` (
  `id` varchar(36) NOT NULL COMMENT 'Account UUIDv7',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Account';
