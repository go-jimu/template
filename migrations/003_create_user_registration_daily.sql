-- Intent: store the Daily Registrations read model, projected from UserCreated.
-- Compatibility: new table; counting starts with the deployment that binds it.
-- Reversal: DROP TABLE `user_registration_daily`; rebuildable from `user_account`.
CREATE TABLE `user_registration_daily` (
  `day` date NOT NULL COMMENT 'UTC calendar day',
  `registrations` bigint unsigned NOT NULL DEFAULT '0' COMMENT 'Users created on the day',
  PRIMARY KEY (`day`)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_unicode_ci
  COMMENT='Daily User registrations read model';
