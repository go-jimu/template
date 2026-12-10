-- One of each physical property the schema check rejects.
CREATE UNLOGGED TABLE legacy (
  id INTEGER NOT NULL PRIMARY KEY
);

CREATE TABLE account (
  id TEXT NOT NULL PRIMARY KEY
);

CREATE TYPE payment_state AS ENUM ('open', 'paid');

CREATE TABLE payment (
  id         TEXT NOT NULL PRIMARY KEY,
  serial_no  SERIAL NOT NULL,
  account_id TEXT NOT NULL,
  nickname   VARCHAR(32) NOT NULL,
  amount     DOUBLE PRECISION NOT NULL,
  state      payment_state NOT NULL,
  paid_at    TIMESTAMP NOT NULL,
  a          INTEGER NOT NULL,
  b          INTEGER NOT NULL,
  CONSTRAINT fk_payment_account FOREIGN KEY (account_id) REFERENCES account (id)
);

CREATE INDEX idx_wide ON payment (account_id, state, paid_at, amount, a, b);

CREATE FUNCTION payment_touch_row() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.a := 1;
  RETURN NEW;
END;
$$;

CREATE TRIGGER payment_touch BEFORE INSERT ON payment FOR EACH ROW EXECUTE FUNCTION payment_touch_row();

CREATE VIEW payment_total AS SELECT account_id, SUM(amount) AS total FROM payment GROUP BY account_id;

CREATE PROCEDURE payment_purge() LANGUAGE sql AS $$ DELETE FROM payment WHERE state = 'paid' $$;
