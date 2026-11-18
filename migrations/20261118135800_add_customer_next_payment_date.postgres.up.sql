ALTER TABLE customers
    ADD COLUMN IF NOT EXISTS next_payment_date DATE;

UPDATE customers
SET next_payment_date = COALESCE(
    (
        SELECT MAX(payment_date)::date + INTERVAL '1 month'
        FROM payments
        WHERE payments.customer_id = customers.customer_id
    ),
    COALESCE(created_at::date, CURRENT_DATE) + INTERVAL '1 month'
)
WHERE next_payment_date IS NULL;
