-- +goose Up
ALTER TABLE users 
ADD COLUMN email_verified_at TIMESTAMPTZ,
ADD COLUMN otp_code TEXT,
ADD COLUMN otp_expires_at TIMESTAMPTZ;


-- +goose Down
ALTER TABLE users 
DROP COLUMN email_verified_at,
DROP COLUMN otp_code,
DROP COLUMN otp_expires_at;
