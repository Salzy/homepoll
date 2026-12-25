package integration

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

func electricityQuery(t *testing.T, panel int) string {
	t.Helper()
	return strings.NewReplacer(
		"$__timeFrom()", "$1",
		"$__timeTo()", "$2",
		"${kwh_price:sqlstring}", "'0.25'",
	).Replace(dashboardPanelQuery(t, "eta-electricity", panel, "A"))
}

func TestElectricityCounters(t *testing.T) {
	transaction := beginTx(context.Background(), t, openTestDB(t))
	start := time.Date(2099, 3, 10, 22, 40, 0, 0, time.UTC)
	_, err := transaction.ExecContext(t.Context(), `
INSERT INTO metric(configuration_id, recorded_at, value_num)
SELECT c.id, $1::timestamptz + minutes * interval '1 minute',
       CASE c.name WHEN 'boiler_electrical_energy' THEN boiler ELSE hydraulic END
FROM (VALUES (-15, 5, 1), (0, 10, 2), (15, 11, 3), (30, 0, 20),
             (45, 2, 21), (60, 3, NULL), (75, 4, 22), (120, 10, 23))
     AS samples(minutes, boiler, hydraulic)
JOIN configuration c ON c.module = 'HEATER' AND c.name IN ('boiler_electrical_energy', 'heating_system_electrical_energy')
WHERE hydraulic IS NOT NULL OR c.name = 'boiler_electrical_energy'`, start)
	if err != nil {
		t.Fatal(err)
	}
	end := start.Add(2 * time.Hour)
	for panel, expected := range map[int]float64{3: 5, 4: 1.25} {
		var got float64
		if err := transaction.QueryRowContext(t.Context(), electricityQuery(t, panel), start, end).
			Scan(&got); err != nil ||
			got != expected {
			t.Fatalf("panel %d: got %v, want %v, error %v", panel, got, expected, err)
		}
	}
	var missing sql.NullFloat64
	if err := transaction.QueryRowContext(t.Context(), electricityQuery(t, 3), start, start.Add(time.Minute)).
		Scan(&missing); err != nil ||
		missing.Valid {
		t.Fatalf("a single sample should leave consumption unknown: %v, error %v", missing, err)
	}
	rows, err := transaction.QueryContext(t.Context(), electricityQuery(t, 9), start, end)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, date := range []string{"2099-03-11", "2099-03-10"} {
		var day string
		var boiler, hydraulic, total, cost, hours float64
		if !rows.Next() {
			t.Fatalf("missing day %s: %v", date, rows.Err())
		}
		if err := rows.Scan(&day, &boiler, &hydraulic, &total, &cost, &hours); err != nil {
			t.Fatal(err)
		}
		if day != date || hours != 0.25 || hydraulic != 1 || total != boiler+hydraulic ||
			cost != total*0.25 {
			t.Fatalf(
				"unexpected day %s: %v %v %v %v %v",
				day,
				boiler,
				hydraulic,
				total,
				cost,
				hours,
			)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("unexpected daily results: %v", rows.Err())
	}
}

func TestElectricityEvents(t *testing.T) {
	transaction := beginTx(context.Background(), t, openTestDB(t))
	start := time.Date(2099, 3, 1, 0, 0, 0, 0, time.UTC)
	_, err := transaction.ExecContext(t.Context(), `
INSERT INTO metric(configuration_id,recorded_at,value_num,value_text)
SELECT c.id, $1::timestamptz + seconds * interval '1 second',
       CASE c.name WHEN 'boiler_electrical_power' THEN watts WHEN 'hydraulic_electrical_power' THEN 12 END,
       CASE c.name WHEN 'igniter_state' THEN ignition WHEN 'electrical_suction_turbine' THEN suction END
FROM (VALUES (0, 30, 'Aus','Aus'),(10,360,'Ein','Aus'),(20,720,'Ein','Aus'),(30,20,'Aus','Aus'),
             (40,1080,'Aus','Ein'),(50,30,'Aus','Aus'),(60,360,'Ein','Aus'),(90,30,'Aus','Aus'))
     AS samples(seconds,watts,ignition,suction)
JOIN configuration c ON c.module = 'HEATER' AND c.name IN
  ('boiler_electrical_power','hydraulic_electrical_power','igniter_state','electrical_suction_turbine')`, start)
	if err != nil {
		t.Fatal(err)
	}
	end := start.Add(90 * time.Second)
	for panel, expected := range map[int]float64{1: 42, 2: 1092} {
		var got float64
		if err := transaction.QueryRowContext(t.Context(), electricityQuery(t, panel), start, end).
			Scan(&got); err != nil ||
			got != expected {
			t.Fatalf("panel %d: got %v, want %v, error %v", panel, got, expected, err)
		}
	}
	rows, err := transaction.QueryContext(t.Context(), electricityQuery(t, 6), start, end)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range []struct {
		operation, coverage   string
		seconds, peak, energy int
	}{
		{"Ignition", "Partial", 0, 360, 0},
		{"Pellet suction", "Complete", 10, 1080, 3},
		{"Ignition", "Complete", 20, 720, 3},
	} {
		var observed time.Time
		var operation, coverage string
		var peak int
		var seconds, energy sql.NullFloat64
		if !rows.Next() {
			t.Fatalf("missing event: %v", rows.Err())
		}
		if err := rows.Scan(
			&observed,
			&operation,
			&coverage,
			&seconds,
			&peak,
			&energy,
		); err != nil {
			t.Fatal(err)
		}
		if operation != want.operation || coverage != want.coverage || peak != want.peak ||
			seconds.Valid != (want.seconds > 0) || energy.Valid != (want.seconds > 0) ||
			seconds.Float64 != float64(want.seconds) || energy.Float64 != float64(want.energy) {
			t.Fatalf("unexpected event: %s %s %v %v %v", operation, coverage, seconds, peak, energy)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("unexpected additional events: %v", rows.Err())
	}
}
