// Package mock generates plausible readings for every module when DRY_RUN=true,
// so the collector runs without contacting any external system.
package mock

import (
	"context"
	_ "embed"
	"encoding/csv"
	"math/rand"
	"strconv"
	"strings"
	"sync"

	"homepoll/internal/collector"
	"homepoll/internal/db"
)

// Mock generates plausible values for every module when DRY_RUN=true.
type Mock struct {
	mu       sync.Mutex
	counters map[string]float64
	examples map[string]string
}

//go:embed eta_diagnostics.tsv
var diagnosticData string

// DiagnosticSamples returns the recorded ETA responses shared by dry runs and integration tests.
func DiagnosticSamples() ([][]string, error) {
	reader := csv.NewReader(strings.NewReader(diagnosticData))
	reader.Comma = '\t'
	reader.FieldsPerRecord = 9
	if _, err := reader.Read(); err != nil {
		return nil, err
	}
	return reader.ReadAll()
}

// New loads the embedded examples and starts counters at zero.
func New() (*Mock, error) {
	records, err := DiagnosticSamples()
	if err != nil {
		return nil, err
	}
	examples := make(map[string]string, len(records))
	for _, record := range records {
		examples[record[0]] = record[8]
	}
	return &Mock{counters: map[string]float64{}, examples: examples}, nil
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

// Value returns a generated value: counters increase, gauges vary in range.
// ponytail: counters reset on restart; seed from the database if continuity matters.
func (m *Mock) Value(cfg db.Configuration) (string, error) {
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
	case "boiler_electrical_energy", "heating_system_electrical_energy", "hot_water_volume":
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
	case "buffer_charge",
		"boiler_pump_output",
		"boiler_electrical_power",
		"hydraulic_electrical_power",
		"firing_rate",
		"pellet_feed_output",
		"combustion_differential_pressure",
		"hot_water_buffer_pump_output",
		"hot_water_mixing_pump_output":
		return gauge(0, 100), nil
	case "exhaust_fan":
		return gauge(0, 1400), nil
	case "outside_temperature", "filtered_outside_temperature":
		return gauge(-5, 25), nil
	default:
		if cfg.Unit.String == "s" && cfg.Name != "boiler_minimum_runtime" &&
			cfg.Name != "buffer_charge_duration_target" {
			return m.tick(cfg.Name, rand.Float64()*float64(cfg.PollInterval)), nil
		}
		if value, found := m.examples[cfg.Name]; found {
			return value, nil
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
