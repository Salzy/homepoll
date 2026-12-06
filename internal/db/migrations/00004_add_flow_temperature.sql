-- +goose Up
INSERT INTO configuration (module, name, description, unit, path, type, poll_interval)
VALUES (
  'HEATER',
  'flow_temperature',
  'Measured heating circuit flow temperature (C).',
  'C',
  '/264/10101/0/0/12241',
  'numeric',
  60
);

-- +goose Down
DELETE FROM metric
WHERE configuration_id = (SELECT id FROM configuration WHERE module = 'HEATER' AND name = 'flow_temperature');

DELETE FROM configuration
WHERE module = 'HEATER' AND name = 'flow_temperature';
