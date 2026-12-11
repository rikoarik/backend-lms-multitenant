-- +goose Up
-- +goose StatementBegin
ALTER TABLE orders ADD COLUMN checkout_cart_revision text
  CHECK (checkout_cart_revision ~ '^[0-9a-f]{64}$');
-- +goose StatementEnd
