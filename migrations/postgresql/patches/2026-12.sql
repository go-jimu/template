-- Intent: the IDs of the User and WelcomeNotification Aggregates are uuid, which takes 16 bytes where the text took 37 and refuses a value that is no UUID.
-- Compatibility: code reads and writes the IDs as text before and after. The statements rewrite both tables under an ACCESS EXCLUSIVE lock, and fail on a row whose ID is no UUID.
-- Reversal: ALTER TABLE user_account ALTER COLUMN id TYPE TEXT COLLATE "C" USING id::text, ADD CHECK (char_length(id) <= 36); ALTER TABLE welcome_notification ALTER COLUMN id TYPE TEXT COLLATE "C" USING id::text, ADD CHECK (char_length(id) <= 36);
SET lock_timeout = '5s';
ALTER TABLE user_account DROP CONSTRAINT user_account_id_check, ALTER COLUMN id TYPE UUID USING id::uuid;
ALTER TABLE welcome_notification DROP CONSTRAINT welcome_notification_id_check, ALTER COLUMN id TYPE UUID USING id::uuid;
