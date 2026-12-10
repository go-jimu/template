-- Intent: accounts carry an email address.
-- Compatibility: the column has a default, so running code keeps working.
-- Reversal: ALTER TABLE account DROP COLUMN email;
ALTER TABLE account ADD COLUMN email TEXT NOT NULL DEFAULT '' CHECK (char_length(email) <= 48);
COMMENT ON COLUMN account.email IS 'Email address';
