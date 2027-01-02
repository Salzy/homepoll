-- +goose Up
ALTER TYPE module_type ADD VALUE 'NETATMO';

-- +goose Down
-- PostgreSQL cannot drop an enum value. Keep any discovered measurements.
SELECT 1;
