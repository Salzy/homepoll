package mock

import (
	"strconv"
	"testing"

	"homepoll/internal/db"
)

func TestCounterMonotonic(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	cfg := db.Configuration{Name: "total_consumption", Type: "numeric"}
	prev := -1.0
	for i := 0; i < 50; i++ {
		v, err := m.Value(cfg)
		if err != nil {
			t.Fatalf("Value: %v", err)
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			t.Fatalf("ParseFloat(%q): %v", v, err)
		}
		if f < prev {
			t.Fatalf("counter decreased: %v < %v", f, prev)
		}
		prev = f
	}
}

func TestGaugeInRange(t *testing.T) {
	for _, measurement := range []struct {
		name             string
		minimum, maximum float64
	}{
		{"boiler_temperature", 60, 80},
		{"boiler_pump_output", 0, 100},
		{"flow_temperature", 25, 55},
		{"buffer_top_temperature", 60, 75},
		{"buffer_bottom_temperature", 25, 40},
		{"heating_curve_slider", -100, 0},
		{"filtered_outside_temperature", -5, 25},
	} {
		t.Run("should generate plausible "+measurement.name+" values", func(t *testing.T) {
			generator, err := New()
			if err != nil {
				t.Fatal(err)
			}
			configuration := db.Configuration{Name: measurement.name, Type: "numeric"}
			for range 50 {
				value, err := generator.Value(configuration)
				if err != nil {
					t.Fatalf("Value: %v", err)
				}
				temperature, err := strconv.ParseFloat(value, 64)
				if err != nil {
					t.Fatalf("ParseFloat(%q): %v", value, err)
				}
				if temperature < measurement.minimum || temperature > measurement.maximum {
					t.Fatalf("temperature out of range: %v", temperature)
				}
			}
		})
	}
}

func TestDiagnosticExamples(t *testing.T) {
	generator, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, expected := range map[string]string{
		"electrical_suction_turbine": "Aus",
		"heating_curve_slider":       "-30",
		"boiler_minimum_runtime":     "1800",
	} {
		configuration := db.Configuration{Name: name}
		if name == "boiler_minimum_runtime" {
			configuration.Unit.String = "s"
		}
		if got, err := generator.Value(configuration); err != nil || got != expected {
			t.Errorf("%s = %q, want %q, error %v", name, got, expected, err)
		}
	}
}
