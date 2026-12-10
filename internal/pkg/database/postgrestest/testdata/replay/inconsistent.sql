-- schema.sql that widened email without a patch saying so.
CREATE TABLE account (
  id    TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (char_length(id) <= 36),
  email TEXT NOT NULL DEFAULT '' CHECK (char_length(email) <= 64)
);
COMMENT ON TABLE account IS 'Account';
COMMENT ON COLUMN account.id IS 'Account UUIDv7';
COMMENT ON COLUMN account.email IS 'Email address';
