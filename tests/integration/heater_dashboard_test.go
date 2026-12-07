package integration

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHeaterCostTable(t *testing.T) {
	ctx := context.Background()
	transaction := beginTx(ctx, t, openTestDB(t))
	_, err := transaction.ExecContext(ctx, `
INSERT INTO metric (configuration_id, recorded_at, value_num)
SELECT configuration.id, readings.recorded_at::timestamptz, readings.value
FROM (VALUES
  ('total_consumption', '2099-07-30 21:50Z', 100),
  ('total_consumption', '2099-07-30 22:05Z', 102),
  ('total_consumption', '2099-07-31 22:05Z', 105),
  ('total_consumption', '2099-07-31 22:10Z', 1),
  ('total_consumption', '2099-08-01 22:05Z', 2),
  ('outside_temperature', '2099-07-30 21:59Z', 90),
  ('outside_temperature', '2099-07-30 22:10Z', -4),
  ('outside_temperature', '2099-07-31 21:55Z', 4),
  ('outside_temperature', '2099-07-31 22:10Z', 10),
  ('outside_temperature', '2099-08-01 12:00Z', 14),
  ('outside_temperature', '2099-08-02 12:01Z', 48)
) AS readings (name, recorded_at, value)
JOIN configuration ON configuration.name = readings.name AND configuration.module = 'HEATER'`)
	if err != nil {
		t.Fatalf("seed heater readings: %v", err)
	}

	type periodRow struct {
		period      string
		pellets     float64
		cost        float64
		temperature sql.NullFloat64
	}
	query := strings.NewReplacer("$__timeFrom()", "$1", "$__timeTo()", "$2", "${kg_price}", "0.50").
		Replace(heaterPanelQuery(t, 4))
	rangeStart := time.Date(2099, time.July, 31, 12, 0, 0, 0, time.UTC)
	for _, testCase := range []struct {
		name     string
		rangeEnd time.Time
		want     []periodRow
	}{
		{
			name:     "should use Vienna days and keep pellet rows without temperatures",
			rangeEnd: time.Date(2099, time.August, 2, 12, 0, 0, 0, time.UTC),
			want: []periodRow{
				{"2099-07-31", 2, 1, sql.NullFloat64{Float64: 0, Valid: true}},
				{"2099-08-01", 3, 1.5, sql.NullFloat64{Float64: 12, Valid: true}},
				{"2099-08-02", 1, 0.5, sql.NullFloat64{}},
			},
		},
		{
			name:     "should average individual readings within each month for long ranges",
			rangeEnd: time.Date(2099, time.October, 3, 12, 0, 0, 0, time.UTC),
			want: []periodRow{
				{"2099-07", 2, 1, sql.NullFloat64{Float64: 30, Valid: true}},
				{"2099-08", 4, 2, sql.NullFloat64{Float64: 24, Valid: true}},
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			rows, err := transaction.QueryContext(ctx, query, rangeStart, testCase.rangeEnd)
			if err != nil {
				t.Fatalf("query heater cost table: %v", err)
			}
			defer rows.Close()

			var actual []periodRow
			for rows.Next() {
				var row periodRow
				if err := rows.Scan(
					&row.period, &row.pellets, &row.cost, &row.temperature,
				); err != nil {
					t.Fatalf("scan heater cost table row: %v", err)
				}
				actual = append(actual, row)
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("read heater cost table rows: %v", err)
			}
			if !slices.Equal(actual, testCase.want) {
				t.Errorf("period rows = %+v, want %+v", actual, testCase.want)
			}
		})
	}
}

func TestHeatOutputGraph(t *testing.T) {
	queryContext := context.Background()
	transaction := beginTx(queryContext, t, openTestDB(t))
	start := time.Date(2099, time.July, 10, 0, 0, 0, 0, time.UTC)
	_, operationError := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num)
SELECT configuration.id, $1::timestamptz + samples.minutes * interval '1 minute', samples.energy
FROM (VALUES (-10, 100), (5, 103), (25, 107), (55, 130), (70, 132), (85, 2),
             (100, 2), (115, 5), (130, 9)) AS samples (minutes, energy)
CROSS JOIN configuration
WHERE configuration.module = 'HEATER' AND configuration.name = 'heat_energy'`, start)
	if operationError != nil {
		t.Fatalf("seed heat meter readings: %v", operationError)
	}
	query := strings.NewReplacer(
		"$__timeFrom()", "$1",
		"$__timeTo()", "$2",
		"$__timeFilter(recorded_at)", "recorded_at BETWEEN $1::timestamptz AND $2::timestamptz",
	).Replace(heaterPanelQuery(t, 11))
	rows, operationError := transaction.QueryContext(
		queryContext,
		query,
		start,
		start.Add(2*time.Hour),
	)
	if operationError != nil {
		t.Fatalf("query heat output: %v", operationError)
	}
	defer rows.Close()

	for _, expected := range []struct {
		minutes int
		power   sql.NullFloat64
	}{
		{5, sql.NullFloat64{Float64: 12, Valid: true}},
		{25, sql.NullFloat64{Float64: 12, Valid: true}},
		{55, sql.NullFloat64{}},
		{70, sql.NullFloat64{Float64: 8, Valid: true}},
		{85, sql.NullFloat64{}},
		{100, sql.NullFloat64{Float64: 0, Valid: true}},
		{115, sql.NullFloat64{Float64: 12, Valid: true}},
	} {
		if !rows.Next() {
			t.Fatalf("missing heat output at minute %d: %v", expected.minutes, rows.Err())
		}
		var recordedAt time.Time
		var power sql.NullFloat64
		if operationError := rows.Scan(&recordedAt, &power); operationError != nil {
			t.Fatalf("scan heat output: %v", operationError)
		}
		wantTime := start.Add(time.Duration(expected.minutes) * time.Minute)
		if !recordedAt.Equal(wantTime) || power != expected.power {
			t.Errorf(
				"sample at %s = %+v, want %+v at %s",
				recordedAt,
				power,
				expected.power,
				wantTime,
			)
		}
	}
	if rows.Next() {
		t.Error("heat output returned an unexpected sample")
	}
	if operationError := rows.Err(); operationError != nil {
		t.Fatalf("read heat output: %v", operationError)
	}
}

// heaterPanelQuery reads the query for a panel with one target in the heater dashboard.
func heaterPanelQuery(t *testing.T, panelID int) string {
	t.Helper()
	contents, err := os.ReadFile("../../grafana/dashboards/homepoll-heater.json")
	if err != nil {
		t.Fatalf("read heater dashboard: %v", err)
	}
	var dashboard struct {
		Panels []struct {
			ID      int `json:"id"`
			Targets []struct {
				RawSQL string `json:"rawSql"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if err := json.Unmarshal(contents, &dashboard); err != nil {
		t.Fatalf("parse heater dashboard: %v", err)
	}
	for _, panel := range dashboard.Panels {
		if panel.ID == panelID && len(panel.Targets) == 1 && panel.Targets[0].RawSQL != "" {
			return panel.Targets[0].RawSQL
		}
	}
	t.Fatalf("heater dashboard query for panel %d is missing", panelID)
	return ""
}
