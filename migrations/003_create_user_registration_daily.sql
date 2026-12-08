-- Intent: store the daily registrations read model, the number of Users
--   created per UTC day, which the user.count-daily-registrations handler
--   projects from UserCreated.
-- Compatibility: creates a new table; apply it before deploying the code that
--   binds the handler, whose records otherwise fail and retry until it exists.
--   Counts start with that deployment: earlier Users are not counted.
-- Reversal: DROP TABLE `user_registration_daily`; the counts can be rebuilt
--   from `user_account`.`created_at`.
CREATE TABLE `user_registration_daily` (
  `day` date NOT NULL COMMENT 'UTC calendar day',
  `registrations` bigint unsigned NOT NULL DEFAULT '0' COMMENT 'Users created on the day',
  PRIMARY KEY (`day`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci
  COMMENT='Daily User registrations read model';
