-- +goose Up
ALTER TABLE users
ADD COLUMN otp_attempts INT NOT NULL DEFAULT 0;


-- +goose Down
ALTER TABLE users
DROP COLUMN otp_attempts;
