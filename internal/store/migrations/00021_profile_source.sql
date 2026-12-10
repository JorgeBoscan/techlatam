-- M21 -- where the profile came from (v0-36). Expand only: one nullable column. NULL for rows saved before it
-- existed (read as 'form').

-- +goose Up
ALTER TABLE profiles ADD COLUMN source text CHECK (source IN ('form', 'paste', 'mcp'));

-- +goose Down
ALTER TABLE profiles DROP COLUMN source;
