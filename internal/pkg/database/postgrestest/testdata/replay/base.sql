-- schema.sql at the merge-base: account without email.
CREATE TABLE account (
  id TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (char_length(id) <= 36)
);
COMMENT ON TABLE account IS 'Account';
COMMENT ON COLUMN account.id IS 'Account UUIDv7';
