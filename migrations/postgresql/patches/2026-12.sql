-- Intent: the IDs of the User and WelcomeNotification Aggregates are uuid, which takes 16 bytes where the text took 37 and refuses a value that is no UUID.
-- Compatibility: code reads and writes the IDs as text before and after. The statements rewrite both tables under an ACCESS EXCLUSIVE lock, and fail on a row whose ID is no UUID.
-- Reversal: ALTER TABLE user_account ALTER COLUMN id TYPE TEXT COLLATE "C" USING id::text, ADD CHECK (char_length(id) <= 36); ALTER TABLE welcome_notification ALTER COLUMN id TYPE TEXT COLLATE "C" USING id::text, ADD CHECK (char_length(id) <= 36);
SET lock_timeout = '5s';
ALTER TABLE user_account DROP CONSTRAINT user_account_id_check, ALTER COLUMN id TYPE UUID USING id::uuid;
ALTER TABLE welcome_notification DROP CONSTRAINT welcome_notification_id_check, ALTER COLUMN id TYPE UUID USING id::uuid;

-- Intent: widen user_account.email to RFC 5321's 254 characters to match the domain policy and welcome_notification.recipient_address.
-- Compatibility: relaxing the length check is backward compatible; dropping and adding the constraint takes an ACCESS EXCLUSIVE lock briefly under lock_timeout.
-- Reversal: ALTER TABLE user_account DROP CONSTRAINT user_account_email_check, ADD CONSTRAINT user_account_email_check CHECK (char_length(email) <= 48);
SET lock_timeout = '5s';
ALTER TABLE user_account DROP CONSTRAINT user_account_email_check, ADD CONSTRAINT user_account_email_check CHECK (char_length(email) <= 254);
