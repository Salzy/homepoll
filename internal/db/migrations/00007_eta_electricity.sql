-- +goose Up
-- Group the meters and actuator states on the same clock for short events.
INSERT INTO configuration (module, name, description, unit, path, type, poll_interval)
VALUES
  ('HEATER', 'igniter_state', 'Igniter output state.', NULL, '/264/10891/0/0/12163', 'text', 10),
  ('HEATER', 'boiler_electrical_energy', 'Cumulative boiler electricity use.', 'kWh', '/264/10891/0/0/14943', 'numeric', 900),
  ('HEATER', 'heating_system_electrical_energy', 'Cumulative auxiliary heating equipment electricity use.', 'kWh', '/264/10891/0/0/14945', 'numeric', 900),
  ('HEATER', 'boiler_electrical_power', 'Boiler electrical power.', 'W', '/264/10911/0/0/6670', 'numeric', 10),
  ('HEATER', 'hydraulic_electrical_power', 'Hydraulic equipment electrical power.', 'W', '/264/10911/0/0/6702', 'numeric', 10),
  ('HEATER', 'mains_voltage', 'Mains supply voltage at the controller.', 'V', '/264/10911/0/0/11411', 'numeric', 300),
  ('HEATER', 'electrical_line_neutral', 'Line and neutral check.', NULL, '/264/10911/0/0/6671', 'text', 300),
  ('HEATER', 'electrical_drive_supply', '24 V drive supply.', NULL, '/264/10911/0/0/6616', 'text', 300),
  ('HEATER', 'electrical_fuse_f12', 'Fuse F12.', NULL, '/264/10911/0/0/6627', 'text', 300),
  ('HEATER', 'electrical_fuse_f14', 'Fuse F14.', NULL, '/264/10911/0/0/6613', 'text', 300),
  ('HEATER', 'electrical_fuse_f15', 'Fuse F15.', NULL, '/264/10911/0/0/6614', 'text', 300),
  ('HEATER', 'electrical_fuse_f16', 'Fuse F16.', NULL, '/264/10911/0/0/6615', 'text', 300),
  ('HEATER', 'electrical_switch_s143', 'S143.', NULL, '/264/10911/0/0/6531', 'text', 300),
  ('HEATER', 'electrical_switch_s142', 'S142.', NULL, '/264/10911/0/0/6530', 'text', 300),
  ('HEATER', 'electrical_switch_s145_service', 'S145 service switch.', NULL, '/264/10911/0/0/6533', 'text', 300),
  ('HEATER', 'electrical_switch_s149_cover', 'S149 cover switch.', NULL, '/264/10911/0/0/6681', 'text', 300),
  ('HEATER', 'electrical_switch_s145_limiter', 'S145 safety temperature limiter.', NULL, '/264/10911/0/0/6532', 'text', 300),
  ('HEATER', 'electrical_input_s701', 'S701 digital input.', NULL, '/264/10911/0/0/6684', 'text', 300),
  ('HEATER', 'electrical_voltage_s701', 'S701 analog input.', 'V', '/264/10911/0/0/6685', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s701_air', 'S701 primary air feedback.', 'V', '/264/10911/0/0/6703', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s702_air', 'S702 secondary air feedback.', 'V', '/264/10911/0/0/6704', 'numeric', 300),
  ('HEATER', 'electrical_frequency_s703', 'S703 sensor frequency.', 'Hz', '/264/10911/0/0/6689', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s703', 'S703 analog input.', 'V', '/264/10911/0/0/6690', 'numeric', 300),
  ('HEATER', 'electrical_input_s714', 'S714 digital input.', NULL, '/264/10911/0/0/6691', 'text', 300),
  ('HEATER', 'electrical_input_s715', 'S715-S.', NULL, '/264/10911/0/0/6611', 'text', 300),
  ('HEATER', 'electrical_input_s715_2', 'S715-S2.', NULL, '/264/10911/0/0/6612', 'text', 300),
  ('HEATER', 'electrical_frequency_s716', 'S716-3 sensor frequency.', 'Hz', '/264/10911/0/0/6576', 'numeric', 300),
  ('HEATER', 'electrical_heat_supply', '24 V heat output.', NULL, '/264/10911/0/0/6624', 'text', 300),
  ('HEATER', 'electrical_output_s144', 'S144.', NULL, '/264/10911/0/0/6534', 'text', 60),
  ('HEATER', 'electrical_direction_s144', 'S144 direction.', NULL, '/264/10911/0/0/6625', 'text', 60),
  ('HEATER', 'electrical_current_s144', 'S144 current.', 'A', '/264/10911/0/0/6628', 'numeric', 60),
  ('HEATER', 'electrical_power_s144', 'S144 active power.', 'W', '/264/10911/0/0/6629', 'numeric', 60),
  ('HEATER', 'electrical_power_factor_s144', 'S144 power factor.', NULL, '/264/10911/0/0/6630', 'numeric', 60),
  ('HEATER', 'electrical_suction_output', 'S145 suction output.', NULL, '/264/10911/0/0/6680', 'text', 10),
  ('HEATER', 'electrical_current_s152', 'S152 current.', 'A', '/264/10911/0/0/6539', 'numeric', 60),
  ('HEATER', 'electrical_power_s152', 'S152 active power.', 'W', '/264/10911/0/0/6669', 'numeric', 60),
  ('HEATER', 'electrical_oxygen_sensor_resistance', 'Oxygen sensor internal resistance.', 'Ohm', '/264/10891/0/11108/2058', 'numeric', 300),
  ('HEATER', 'electrical_oxygen_heater_voltage', 'Oxygen sensor heater voltage.', 'V', '/264/10891/0/11108/2069', 'numeric', 60),
  ('HEATER', 'electrical_oxygen_signal', 'Oxygen sensor signal.', 'mV', '/264/10891/0/11108/2066', 'numeric', 300),
  ('HEATER', 'electrical_oxygen_corrected_signal', 'Corrected oxygen sensor signal.', 'mV', '/264/10891/0/11108/2065', 'numeric', 300),
  ('HEATER', 'electrical_igniter_current', 'Igniter current.', 'A', '/264/10891/0/11041/11462', 'numeric', 10),
  ('HEATER', 'electrical_extraction_motor_current', 'Pellet extraction motor current.', 'A', '/264/10201/0/11029/2091', 'numeric', 10),
  ('HEATER', 'electrical_extraction_motor_minimum_current', 'Minimum extraction motor current.', 'A', '/264/10201/0/11029/2097', 'numeric', 3600),
  ('HEATER', 'electrical_extraction_motor_rated_current', 'Rated extraction motor current.', 'A', '/264/10201/0/11029/2098', 'numeric', 3600),
  ('HEATER', 'electrical_extraction_motor_maximum_current', 'Maximum extraction motor current.', 'A', '/264/10201/0/11029/2096', 'numeric', 3600),
  ('HEATER', 'electrical_extraction_motor_heating', 'Pellet extraction motor heating indicator.', '%', '/264/10201/0/11029/2092', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s513', 'S513 analog input.', 'V', '/264/10911/0/0/5143', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s514', 'S514 analog input.', 'V', '/264/10911/0/0/5144', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s515', 'S515 analog input.', 'V', '/264/10911/0/0/6674', 'numeric', 300),
  ('HEATER', 'electrical_voltage_s516', 'S516 analog input.', 'V', '/264/10911/0/0/6675', 'numeric', 300),
  ('HEATER', 'electrical_input_s513', 'S513 digital input.', NULL, '/264/10911/0/0/5141', 'text', 300),
  ('HEATER', 'electrical_input_s514', 'S514 digital input.', NULL, '/264/10911/0/0/5142', 'text', 300),
  ('HEATER', 'electrical_input_s515', 'S515 digital input.', NULL, '/264/10911/0/0/6672', 'text', 300),
  ('HEATER', 'electrical_input_s516', 'S516 digital input.', NULL, '/264/10911/0/0/6673', 'text', 300),
  ('HEATER', 'electrical_output_s2', 'S2 output.', NULL, '/264/10911/0/0/5119', 'text', 300),
  ('HEATER', 'electrical_output_s3', 'S3 output.', NULL, '/264/10911/0/0/5121', 'text', 300),
  ('HEATER', 'electrical_output_s4', 'S4 output.', NULL, '/264/10911/0/0/5123', 'text', 300),
  ('HEATER', 'electrical_output_s5', 'S5 output.', NULL, '/264/10911/0/0/5125', 'text', 300),
  ('HEATER', 'electrical_output_s10', 'S10 output.', NULL, '/264/10911/0/0/5129', 'text', 300),
  ('HEATER', 'electrical_output_s6_la', 'S6 LA output.', NULL, '/264/10911/0/0/5132', 'text', 300),
  ('HEATER', 'electrical_output_s6_lz', 'S6 LZ output.', NULL, '/264/10911/0/0/5133', 'text', 300),
  ('HEATER', 'electrical_output_s8_la', 'S8 LA output.', NULL, '/264/10911/0/0/5134', 'text', 300),
  ('HEATER', 'electrical_output_s8_lz', 'S8 LZ output.', NULL, '/264/10911/0/0/5135', 'text', 300),
  ('HEATER', 'electrical_output_s7', 'S7 output.', NULL, '/264/10911/0/0/5138', 'text', 300),
  ('HEATER', 'electrical_output_s149', 'S149 output.', NULL, '/264/10911/0/0/6537', 'text', 300),
  ('HEATER', 'electrical_output_s152', 'S152 output.', NULL, '/264/10911/0/0/6538', 'text', 300),
  ('HEATER', 'electrical_output_s153', 'S153 output.', NULL, '/264/10911/0/0/6540', 'text', 300),
  ('HEATER', 'electrical_output_s150_a', 'S150 A output.', NULL, '/264/10911/0/0/6543', 'text', 300),
  ('HEATER', 'electrical_output_s150_z', 'S150 Z output.', NULL, '/264/10911/0/0/6544', 'text', 300),
  ('HEATER', 'electrical_output_s147', 'S147 output.', NULL, '/264/10911/0/0/6626', 'text', 300),
  ('HEATER', 'electrical_output_s151', 'S151 output.', NULL, '/264/10911/0/0/6682', 'text', 300),
  ('HEATER', 'electrical_suction_turbine', 'Pellet suction turbine state.', NULL, '/264/10891/0/11042/0', 'text', 10),
  ('HEATER', 'electrical_ignition_monitor', 'Ignition monitoring status.', NULL, '/264/10891/0/0/13628', 'text', 60);

CREATE VIEW eta_electrical_power AS
SELECT m.recorded_at,
       max(m.value_num) FILTER (WHERE c.name = 'boiler_electrical_power') AS boiler,
       max(m.value_num) FILTER (WHERE c.name = 'hydraulic_electrical_power') AS hydraulics
FROM metric m JOIN configuration c ON c.id = m.configuration_id
WHERE c.module = 'HEATER' AND c.name IN ('boiler_electrical_power', 'hydraulic_electrical_power')
GROUP BY m.recorded_at;

-- Check each meter separately so a rise on one cannot hide a reset on the other.
-- +goose StatementBegin
CREATE FUNCTION eta_electricity_intervals(range_start timestamptz, range_end timestamptz)
RETURNS TABLE (recorded_at timestamptz, elapsed interval, boiler_kwh float8, hydraulic_kwh float8)
LANGUAGE sql STABLE AS $$
  WITH samples AS (
    SELECT m.recorded_at,
           max(value_num) FILTER (WHERE c.name = 'boiler_electrical_energy') AS boiler,
           max(value_num) FILTER (WHERE c.name = 'heating_system_electrical_energy') AS hydraulic
    FROM metric m JOIN configuration c ON c.id = m.configuration_id
    WHERE c.module = 'HEATER' AND c.name IN ('boiler_electrical_energy', 'heating_system_electrical_energy')
      AND m.recorded_at BETWEEN range_start AND range_end
      AND m.value_num >= 0 AND m.value_num < 'Infinity'::float8
    GROUP BY m.recorded_at
  ), changes AS (
    SELECT recorded_at, recorded_at - lag(recorded_at) OVER w AS duration,
           boiler - lag(boiler) OVER w AS boiler_change,
           hydraulic - lag(hydraulic) OVER w AS hydraulic_change
    FROM samples WINDOW w AS (ORDER BY recorded_at)
  )
  SELECT recorded_at, duration, boiler_change, hydraulic_change
  FROM changes
  WHERE duration <= interval '22 minutes 30 seconds' AND boiler_change >= 0 AND hydraulic_change >= 0;
$$;
-- +goose StatementEnd

-- +goose Down
DROP VIEW eta_electrical_power;
DROP FUNCTION eta_electricity_intervals(timestamptz, timestamptz);
CREATE TEMP TABLE removed_metrics ON COMMIT DROP AS
SELECT id FROM configuration WHERE module = 'HEATER' AND name IN (
  'igniter_state',
  'boiler_electrical_energy',
  'heating_system_electrical_energy',
  'boiler_electrical_power',
  'hydraulic_electrical_power',
  'mains_voltage',
  'electrical_line_neutral',
  'electrical_drive_supply',
  'electrical_fuse_f12',
  'electrical_fuse_f14',
  'electrical_fuse_f15',
  'electrical_fuse_f16',
  'electrical_switch_s143',
  'electrical_switch_s142',
  'electrical_switch_s145_service',
  'electrical_switch_s149_cover',
  'electrical_switch_s145_limiter',
  'electrical_input_s701',
  'electrical_voltage_s701',
  'electrical_voltage_s701_air',
  'electrical_voltage_s702_air',
  'electrical_frequency_s703',
  'electrical_voltage_s703',
  'electrical_input_s714',
  'electrical_input_s715',
  'electrical_input_s715_2',
  'electrical_frequency_s716',
  'electrical_heat_supply',
  'electrical_output_s144',
  'electrical_direction_s144',
  'electrical_current_s144',
  'electrical_power_s144',
  'electrical_power_factor_s144',
  'electrical_suction_output',
  'electrical_current_s152',
  'electrical_power_s152',
  'electrical_oxygen_sensor_resistance',
  'electrical_oxygen_heater_voltage',
  'electrical_oxygen_signal',
  'electrical_oxygen_corrected_signal',
  'electrical_igniter_current',
  'electrical_extraction_motor_current',
  'electrical_extraction_motor_minimum_current',
  'electrical_extraction_motor_rated_current',
  'electrical_extraction_motor_maximum_current',
  'electrical_extraction_motor_heating',
  'electrical_voltage_s513',
  'electrical_voltage_s514',
  'electrical_voltage_s515',
  'electrical_voltage_s516',
  'electrical_input_s513',
  'electrical_input_s514',
  'electrical_input_s515',
  'electrical_input_s516',
  'electrical_output_s2',
  'electrical_output_s3',
  'electrical_output_s4',
  'electrical_output_s5',
  'electrical_output_s10',
  'electrical_output_s6_la',
  'electrical_output_s6_lz',
  'electrical_output_s8_la',
  'electrical_output_s8_lz',
  'electrical_output_s7',
  'electrical_output_s149',
  'electrical_output_s152',
  'electrical_output_s153',
  'electrical_output_s150_a',
  'electrical_output_s150_z',
  'electrical_output_s147',
  'electrical_output_s151',
  'electrical_suction_turbine',
  'electrical_ignition_monitor'
);
DELETE FROM metric WHERE configuration_id IN (SELECT id FROM removed_metrics);
DELETE FROM configuration WHERE id IN (SELECT id FROM removed_metrics);
