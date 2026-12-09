-- Intent: store the idempotency records of write requests that carry a client
--   request ID, such as UserService.Create's request_id: one row per scope and
--   key, holding the lease of the running request and then its response
--   snapshot until expires_at. idx_expires_at serves the Guard's purge. Scopes,
--   keys, and owners compare byte for byte (utf8mb4_0900_bin). This is the
--   schema of contrib/idempotency/xorm Store.Schema; change both together.
--   Personal data: a registration's fingerprint is an unsalted SHA-256 of
--   the name and email, and its response the User ID; both go with the
--   purge after idempotency.retention.
-- Compatibility: creates a new table; deploy it before code that registers
--   through the Guard, whose every Create otherwise fails.
-- Reversal: DROP TABLE `idempotency_records`; retries of requests sent before
--   the drop then run again instead of replaying.
CREATE TABLE `idempotency_records` (
  scope       VARCHAR(191) NOT NULL,
  idem_key    VARCHAR(191) NOT NULL,
  fingerprint VARCHAR(128) NOT NULL,
  status      TINYINT      NOT NULL,
  response    LONGBLOB,
  owner       VARCHAR(191) NOT NULL,
  attempt     INT          NOT NULL,
  lease_until BIGINT       NOT NULL,
  created_at  BIGINT       NOT NULL,
  updated_at  BIGINT       NOT NULL,
  expires_at  BIGINT       NOT NULL,
  PRIMARY KEY (scope, idem_key),
  KEY idx_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
