-- Intent: align business tables on utf8mb4_0900_bin for byte-wise UUID and text comparison, and widen user_account.email to RFC 5321's 254 characters.
-- Compatibility: widening email is backward compatible; converting tables to utf8mb4_0900_bin rewrites rows and makes text comparisons case-sensitive, matching the PostgreSQL variant.
-- Reversal: ALTER TABLE `user_account` MODIFY COLUMN `email` varchar(48) NOT NULL DEFAULT '' COMMENT 'Normalized email address'; ALTER TABLE `user_account` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci; ALTER TABLE `user_registration_daily` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci; ALTER TABLE `welcome_notification` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE `user_account`
  CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin;
ALTER TABLE `user_account`
  MODIFY COLUMN `email` varchar(254) NOT NULL DEFAULT '' COMMENT 'Normalized email address';
ALTER TABLE `user_registration_daily`
  CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin;
ALTER TABLE `welcome_notification`
  CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin;
