// Package mock generates plausible readings for every module when DRY_RUN=true,
// so the collector runs without contacting any external system.
package mock

import (
	"context"
	"math/rand"
	"strconv"
	"sync"

	"homepoll/internal/collector"
	"homepoll/internal/db"
)

// Mock generates plausible values for every module when DRY_RUN=true.
type Mock struct {
	mu       sync.Mutex
	counters map[string]float64
}

// New creates a Mock with zeroed counter state.
func New() *Mock {
	return &Mock{counters: map[string]float64{}}
}

// Fetcher adapts Value to a collector.Fetch returning one current reading.
func (m *Mock) Fetcher() collector.Fetch {
	return func(_ context.Context, cfg db.Configuration) ([]collector.Reading, error) {
		value, err := m.Value(cfg)
		if err != nil {
			return nil, err
		}
		return []collector.Reading{{Value: value}}, nil
	}
}

// Fixed examples for controller settings, states and infrequent events.
var diagnosticExamples = map[string]string{
	"electrical_line_neutral":                     "OK",
	"electrical_drive_supply":                     "Ein",
	"electrical_fuse_f12":                         "OK",
	"electrical_fuse_f14":                         "OK",
	"electrical_fuse_f15":                         "OK",
	"electrical_fuse_f16":                         "OK",
	"electrical_switch_s143":                      "Ein",
	"electrical_switch_s142":                      "Ein",
	"electrical_switch_s145_service":              "Ein",
	"electrical_switch_s149_cover":                "Ein",
	"electrical_switch_s145_limiter":              "Ein",
	"electrical_input_s701":                       "Aus",
	"electrical_voltage_s701":                     "1.0492",
	"electrical_voltage_s701_air":                 "7.80331",
	"electrical_voltage_s702_air":                 "0.00146752",
	"electrical_frequency_s703":                   "85.62",
	"electrical_voltage_s703":                     "1.9412",
	"electrical_input_s714":                       "Aus",
	"electrical_input_s715":                       "Ein",
	"electrical_input_s715_2":                     "Aus",
	"electrical_frequency_s716":                   "29.409",
	"electrical_heat_supply":                      "Ein",
	"electrical_output_s144":                      "Aus",
	"electrical_direction_s144":                   "Ein",
	"electrical_current_s144":                     "0",
	"electrical_power_s144":                       "0.044451",
	"electrical_power_factor_s144":                "1",
	"electrical_suction_output":                   "Aus",
	"electrical_current_s152":                     "0",
	"electrical_power_s152":                       "0.0114542",
	"electrical_oxygen_sensor_resistance":         "200",
	"electrical_oxygen_heater_voltage":            "13.108",
	"electrical_oxygen_signal":                    "8.7",
	"electrical_oxygen_corrected_signal":          "8.2",
	"electrical_igniter_current":                  "0",
	"electrical_extraction_motor_current":         "0",
	"electrical_extraction_motor_minimum_current": "0.1",
	"electrical_extraction_motor_rated_current":   "2.1",
	"electrical_extraction_motor_maximum_current": "3",
	"electrical_extraction_motor_heating":         "0.2",
	"electrical_voltage_s513":                     "0.000736869",
	"electrical_voltage_s514":                     "0.000702669",
	"electrical_voltage_s515":                     "0.000820816",
	"electrical_voltage_s516":                     "0.000699559",
	"electrical_input_s513":                       "Aus",
	"electrical_input_s514":                       "Aus",
	"electrical_input_s515":                       "Aus",
	"electrical_input_s516":                       "Aus",
	"electrical_output_s2":                        "Ein",
	"electrical_output_s3":                        "Aus",
	"electrical_output_s4":                        "Aus",
	"electrical_output_s5":                        "Aus",
	"electrical_output_s10":                       "Aus",
	"electrical_output_s6_la":                     "Aus",
	"electrical_output_s6_lz":                     "Aus",
	"electrical_output_s8_la":                     "Aus",
	"electrical_output_s8_lz":                     "Aus",
	"electrical_output_s7":                        "Ein",
	"electrical_output_s149":                      "Aus",
	"electrical_output_s152":                      "Aus",
	"electrical_output_s153":                      "Ein",
	"electrical_output_s150_a":                    "Aus",
	"electrical_output_s150_z":                    "Aus",
	"electrical_output_s147":                      "Ein",
	"electrical_output_s151":                      "Aus",
	"electrical_suction_turbine":                  "Aus",
	"electrical_ignition_monitor":                 "OK",
	"boiler_pump_mode":                            "Regeln",
	"boiler_return_target":                        "60",
	"boiler_temperature_target":                   "70",
	"requested_temperature":                       "66",
	"residual_oxygen_target":                      "8",
	"igniter_state":                               "Aus",
	"grate_state":                                 "Geschlossen",
	"ash_removal_mode":                            "Bereit",
	"temperature_limiter_trips":                   "0",
	"safety_pump_starts":                          "0",
	"low_return_events":                           "0",
	"pellet_stock":                                "2759.3",
	"pellet_extraction_mode":                      "Aus",
	"hot_water_venting_cycles":                    "0",
	"heating_circuit_operation":                   "Heizen",
	"buffer_mode":                                 "Laden",
	"buffer_consumer_1_demand":                    "Ja",
	"buffer_consumer_1_target":                    "55",
	"buffer_consumer_2_demand":                    "Ja",
	"buffer_consumer_2_target":                    "43",
	"boiler_pressure_minimum":                     "0.8",
	"boiler_pressure_refill":                      "1.2",
	"boiler_pressure_maximum":                     "2.8",
	"boiler_minimum_flow":                         "0.32",
	"boiler_minimum_runtime":                      "1800",
	"boiler_minimum_power":                        "2.7",
	"boiler_maximum_power":                        "9",
	"pellet_consumption_correction":               "100",
	"ash_box_emptying_threshold":                  "1300",
	"pellet_stock_warning":                        "1000",
	"low_heating_curve_mode":                      "Abschalten",
	"heating_curve_cutoff":                        "30",
	"flow_temperature_maximum":                    "65",
	"hot_water_priority":                          "Nein",
	"buffer_volume":                               "1000",
	"buffer_effective_volume":                     "770",
	"buffer_charge_duration_target":               "7200",
	"buffer_minimum_temperature":                  "10",
	"buffer_stop_temperature":                     "10",
	"buffer_top_hysteresis":                       "6",
	"buffer_extra_charge_schedule":                "Nein",
	"buffer_complete_charge":                      "Nein",
}

// Value returns a generated value: counters increase, gauges vary in range.
// ponytail: counters reset on restart; seed from the database if continuity matters.
func (m *Mock) Value(cfg db.Configuration) (string, error) {
	if value, found := diagnosticExamples[cfg.Name]; found {
		return value, nil
	}
	switch cfg.Name {
	case "heat_meter_flow":
		return gauge(0.32, 0.8), nil
	case "heat_meter_supply_temperature":
		return gauge(65, 75), nil
	case "heat_meter_return_temperature":
		return gauge(55, 65), nil
	case "boiler_power_target", "requested_power":
		return gauge(2.7, 9), nil
	case "residual_oxygen":
		return gauge(6, 10), nil
	case "last_ignition_duration":
		return gauge(120, 420), nil
	case "pellet_hopper_level":
		return gauge(0, 30), nil
	case "pellets_since_ash_removal", "pellets_since_ash_box_emptied":
		return m.tick(cfg.Name, rand.Float64()*0.4), nil
	case "boiler_electrical_energy", "heating_system_electrical_energy":
		return m.tick(cfg.Name, rand.Float64()*0.01), nil
	case "mains_voltage":
		return gauge(225, 240), nil
	case "hot_water_flow":
		return gauge(0, 12), nil
	case "hot_water_primary_supply":
		return gauge(45, 70), nil
	case "hot_water_primary_return":
		return gauge(20, 40), nil
	case "heating_circuit_load":
		return gauge(500, 6000), nil
	case "boiler_mode":
		modes := []string{"Heizen", "Bereit", "Entaschen", "Zuenden"}
		return modes[rand.Intn(len(modes))], nil
	case "total_consumption":
		return m.tick(cfg.Name, 0.5+rand.Float64()*1.5), nil
	case "full_load_hours":
		return m.tick(cfg.Name, rand.Float64()*900), nil
	case "heating_cycles", "ignitions", "buffer_load_cycles":
		return m.tick(cfg.Name, float64(rand.Intn(2))), nil
	case "boiler_temperature":
		return gauge(60, 80), nil
	case "heating_circuit_mode":
		return "Ein [Heizen]", nil
	case "heating_circuit_pump":
		return "Ein", nil
	case "hot_water_mode":
		return "Bereit", nil
	case "hot_water_volume":
		return m.tick(cfg.Name, rand.Float64()*0.01), nil
	case "heating_curve_at_plus_10":
		return "40", nil
	case "heating_curve_at_minus_10":
		return "58", nil
	case "heating_curve_slider":
		return "-30", nil
	case "flow_setback", "setback_limit":
		return "10", nil
	case "heating_limit":
		return "15", nil
	case "buffer_top_target":
		return "61", nil
	case "hot_water_target":
		return "50", nil
	case "buffer_top_temperature":
		return gauge(60, 75), nil
	case "buffer_upper_middle_temperature", "boiler_return_temperature":
		return gauge(50, 60), nil
	case "buffer_lower_middle_temperature":
		return gauge(40, 50), nil
	case "buffer_bottom_temperature":
		return gauge(25, 40), nil
	case "flue_gas_chamber_temperature":
		return gauge(35, 230), nil
	case "flow_temperature", "heating_curve_temperature", "hot_water_temperature":
		return gauge(25, 55), nil
	case "boiler_pressure":
		return gauge(1.2, 1.8), nil
	case "heat_energy":
		return m.tick(cfg.Name, rand.Float64()*2), nil
	case "buffer_charge", "boiler_pump_output":
		return gauge(0, 100), nil
	case "exhaust_fan":
		return gauge(0, 1400), nil
	case "outside_temperature", "filtered_outside_temperature":
		return gauge(-5, 25), nil
	default:
		if cfg.Unit.String == "s" {
			return m.tick(cfg.Name, rand.Float64()*float64(cfg.PollInterval)), nil
		}
		return gauge(0, 100), nil
	}
}

// tick increases the named counter by delta and returns the new total.
func (m *Mock) tick(name string, delta float64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counters[name] += delta
	return strconv.FormatFloat(m.counters[name], 'f', 2, 64)
}

// gauge returns a random value within [low, high].
func gauge(low, high float64) string {
	return strconv.FormatFloat(low+rand.Float64()*(high-low), 'f', 2, 64)
}
