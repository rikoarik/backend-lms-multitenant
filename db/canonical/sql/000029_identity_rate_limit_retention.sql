-- +goose Up
-- +goose StatementBegin
CREATE INDEX identity_rate_limits_public_expiry
  ON identity_rate_limits (window_start, subject_hash)
  WHERE bucket = 'public_auth';
-- +goose StatementEnd
