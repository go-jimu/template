-- Intent: store the Inbox records of consumed Integration Messages: one row
--   per consumer and message ID, written in the transaction that applied the
--   message, so a redelivery is recognized and changes nothing.
--   idx_processed_at serves the Inbox's purge. Consumers and message IDs
--   compare byte for byte (utf8mb4_0900_bin). This is the schema of
--   contrib/message/inbox/xorm Store.Schema; change both together.
-- Compatibility: creates a new table; deploy it before code that consumes
--   through the Inbox, whose every message otherwise fails and is retried.
-- Reversal: DROP TABLE `inbox_records`; a message redelivered after the drop
--   is applied again.
CREATE TABLE `inbox_records` (
  consumer     VARCHAR(191) NOT NULL,
  message_id   VARCHAR(191) NOT NULL,
  processed_at BIGINT       NOT NULL,
  PRIMARY KEY (consumer, message_id),
  KEY idx_processed_at (processed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
