-- One of each physical property the schema check rejects.
CREATE TABLE `legacy` (
  `id` int NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=MyISAM DEFAULT CHARSET=latin1;

CREATE TABLE `account` (
  `id` varchar(36) NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE `payment` (
  `id` varchar(36) NOT NULL,
  `account_id` varchar(36) NOT NULL,
  `nickname` varchar(32) CHARACTER SET latin1 NOT NULL,
  `amount` float NOT NULL,
  `state` enum('open', 'paid') NOT NULL,
  `paid_at` datetime NOT NULL,
  `a` int NOT NULL,
  `b` int NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_wide` (`account_id`, `state`, `paid_at`, `amount`, `a`, `b`),
  CONSTRAINT `fk_payment_account` FOREIGN KEY (`account_id`) REFERENCES `account` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TRIGGER `payment_touch` BEFORE INSERT ON `payment` FOR EACH ROW SET NEW.a = 1;

CREATE VIEW `payment_total` AS SELECT `account_id`, SUM(`amount`) AS `total` FROM `payment` GROUP BY `account_id`;

CREATE PROCEDURE `payment_purge`() DELETE FROM `payment` WHERE `state` = 'paid';

CREATE EVENT `payment_expire` ON SCHEDULE EVERY 1 DAY DO DELETE FROM `payment` WHERE `state` = 'open';
