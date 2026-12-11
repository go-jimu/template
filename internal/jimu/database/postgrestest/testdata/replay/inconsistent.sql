-- schema.sql that widened email without a patch saying so.
CREATE TABLE account (
  id    UUID NOT NULL PRIMARY KEY,
  email TEXT NOT NULL DEFAULT '' CHECK (char_length(email) <= 64)
);
COMMENT ON TABLE account IS 'Account';
COMMENT ON COLUMN account.id IS 'Account UUIDv7';
COMMENT ON COLUMN account.email IS 'Email address';
