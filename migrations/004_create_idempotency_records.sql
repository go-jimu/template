-- Intent: store idempotency records of requests that carry a request ID.
--   Mirrors contrib/idempotency/xorm Store.Schema; change both together.
-- Compatibility: new table; apply before code that registers through the Guard.
-- Reversal: DROP TABLE `idempotency_records`; earlier requests then run again on retry.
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
