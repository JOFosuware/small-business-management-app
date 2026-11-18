ALTER TABLE users
    ADD COLUMN password_reset_required BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE users
SET password_reset_required = TRUE;
