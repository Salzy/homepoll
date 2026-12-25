-- +goose Up
-- Installation-specific addresses from the ETAtouch menu. Read the four
-- physical probes directly because the logical middle sensor is unavailable.
INSERT INTO configuration (module, name, description, unit, path, type, poll_interval)
VALUES
  ('HEATER', 'heating_circuit_mode', 'Detailed radiator circuit state including heating and setback.', NULL, '/264/10101/0/0/12090', 'text', 60),
  ('HEATER', 'heating_circuit_pump', 'Radiator circuit pump state.', NULL, '/264/10101/0/0/13922', 'text', 60),
  ('HEATER', 'heating_curve_temperature', 'Calculated heating curve flow temperature.', 'C', '/264/10101/0/0/12111', 'numeric', 60),
  ('HEATER', 'filtered_outside_temperature', 'Delayed outdoor temperature used by the heating circuit.', 'C', '/264/10101/12095/0/1073', 'numeric', 300),
  ('HEATER', 'heating_curve_at_plus_10', 'Flow setting at +10 C outside.', 'C', '/264/10101/0/0/12103', 'numeric', 900),
  ('HEATER', 'heating_curve_at_minus_10', 'Flow setting at -10 C outside.', 'C', '/264/10101/0/0/12104', 'numeric', 900),
  ('HEATER', 'heating_curve_slider', 'Heating curve slider position.', '%', '/264/10101/0/0/12240', 'numeric', 900),
  ('HEATER', 'flow_setback', 'Flow temperature reduction during setback.', 'K', '/264/10101/0/0/12107', 'numeric', 900),
  ('HEATER', 'heating_limit', 'Outdoor cutoff during normal heating.', 'C', '/264/10101/0/0/12096', 'numeric', 900),
  ('HEATER', 'setback_limit', 'Outdoor cutoff during setback.', 'C', '/264/10101/0/0/12097', 'numeric', 900),
  ('HEATER', 'buffer_top_temperature', 'Buffer sensor 1 at the top.', 'C', '/264/10601/0/11327/0', 'numeric', 300),
  ('HEATER', 'buffer_upper_middle_temperature', 'Buffer sensor 2 from the top.', 'C', '/264/10601/0/11328/0', 'numeric', 300),
  ('HEATER', 'buffer_lower_middle_temperature', 'Buffer sensor 3 from the top.', 'C', '/264/10601/0/11329/0', 'numeric', 300),
  ('HEATER', 'buffer_bottom_temperature', 'Buffer sensor 4 at the bottom.', 'C', '/264/10601/0/11330/0', 'numeric', 300),
  ('HEATER', 'buffer_top_target', 'Requested temperature at the top of the buffer.', 'C', '/264/10601/0/0/13194', 'numeric', 300),
  ('HEATER', 'boiler_return_temperature', 'Boiler return temperature after return mixing.', 'C', '/264/10891/0/0/12220', 'numeric', 300),
  ('HEATER', 'flue_gas_chamber_temperature', 'Flue gas temperature in the reversing chamber.', 'C', '/264/10891/0/0/14741', 'numeric', 300),
  ('HEATER', 'hot_water_volume', 'Cumulative fresh water module volume. Use differences for consumption.', 'm³', '/79/10531/0/0/2274', 'numeric', 300),
  ('HEATER', 'hot_water_temperature', 'Fresh water module outlet temperature. May cool when idle.', 'C', '/79/10531/0/0/12291', 'numeric', 60),
  ('HEATER', 'hot_water_target', 'Fresh water module temperature setting.', 'C', '/79/10531/0/0/12293', 'numeric', 900),
  ('HEATER', 'hot_water_mode', 'Detailed fresh water module state.', NULL, '/79/10531/0/0/12195', 'text', 60);

-- +goose Down
CREATE TEMP TABLE removed_heater_metrics ON COMMIT DROP AS
SELECT id FROM configuration
WHERE module = 'HEATER' AND name IN (
  'heating_circuit_mode',
  'heating_circuit_pump',
  'heating_curve_temperature',
  'filtered_outside_temperature',
  'heating_curve_at_plus_10',
  'heating_curve_at_minus_10',
  'heating_curve_slider',
  'flow_setback',
  'heating_limit',
  'setback_limit',
  'buffer_top_temperature',
  'buffer_upper_middle_temperature',
  'buffer_lower_middle_temperature',
  'buffer_bottom_temperature',
  'buffer_top_target',
  'boiler_return_temperature',
  'flue_gas_chamber_temperature',
  'hot_water_volume',
  'hot_water_temperature',
  'hot_water_target',
  'hot_water_mode'
);

DELETE FROM metric WHERE configuration_id IN (SELECT id FROM removed_heater_metrics);
DELETE FROM configuration WHERE id IN (SELECT id FROM removed_heater_metrics);
