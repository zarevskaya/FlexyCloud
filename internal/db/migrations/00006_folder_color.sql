-- +goose Up
ALTER TABLE folders ADD COLUMN color TEXT;

-- +goose Down
-- SQLite conserve la colonne lors d'un rollback simple
