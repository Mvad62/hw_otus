-- +goose Up
ALTER TABLE events
    ALTER COLUMN id TYPE TEXT USING id::TEXT;

-- +goose Down
ALTER TABLE events
    ALTER COLUMN id TYPE UUID USING id::UUID;
