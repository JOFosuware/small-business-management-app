ALTER TABLE products
    ALTER COLUMN price TYPE REAL USING price::REAL;

ALTER TABLE purchased_oncredit
    ALTER COLUMN price TYPE REAL USING price::REAL,
    ALTER COLUMN deposit TYPE REAL USING deposit::REAL,
    ALTER COLUMN balance TYPE REAL USING balance::REAL;

ALTER TABLE payments
    ALTER COLUMN amount TYPE REAL USING amount::REAL;

ALTER TABLE purchases
    ALTER COLUMN amount TYPE REAL USING amount::REAL;
