-- schema.sql at the merge-base: account without email.
CREATE TABLE account (
  id UUID NOT NULL PRIMARY KEY
);
COMMENT ON TABLE account IS 'Account';
COMMENT ON COLUMN account.id IS 'Account UUIDv7';
