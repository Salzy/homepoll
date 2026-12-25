-- +goose Up
-- Match the existing boiler pressure interval to compare startup transients.
INSERT INTO configuration (module, name, description, unit, path, type, poll_interval)
VALUES ('HEATER', 'boiler_pump_output', 'Boiler pump control output, independent of the radiator circuit pump.', '%', '/264/10891/0/0/12414', 'numeric', 60);

-- +goose Down
DELETE FROM metric
WHERE configuration_id = (SELECT id FROM configuration WHERE module = 'HEATER' AND name = 'boiler_pump_output');

DELETE FROM configuration WHERE module = 'HEATER' AND name = 'boiler_pump_output';
