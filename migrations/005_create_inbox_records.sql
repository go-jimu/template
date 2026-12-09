-- Intent: store Inbox records, one per consumer and consumed message ID.
--   Mirrors contrib/message/inbox/xorm Store.Schema; change both together.
-- Compatibility: new table; apply before code that consumes through the Inbox.
-- Reversal: DROP TABLE `inbox_records`; a later redelivery is applied again.
CREATE TABLE `inbox_records` (
  consumer     VARCHAR(191) NOT NULL,
  message_id   VARCHAR(191) NOT NULL,
  processed_at BIGINT       NOT NULL,
  PRIMARY KEY (consumer, message_id),
  KEY idx_processed_at (processed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
