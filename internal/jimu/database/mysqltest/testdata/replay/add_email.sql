-- Intent: accounts carry an email address.
-- Compatibility: the column has a default, so running code keeps working.
-- Reversal: ALTER TABLE `account` DROP COLUMN `email`;
ALTER TABLE `account` ADD COLUMN `email` varchar(48) NOT NULL DEFAULT '' COMMENT 'Email address';
