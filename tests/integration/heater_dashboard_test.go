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
		Replace(heaterCostTableQuery(t))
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

// heaterCostTableQuery reads the query from the provisioned heater dashboard.
func heaterCostTableQuery(t *testing.T) string {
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
		if panel.ID == 4 && len(panel.Targets) == 1 && panel.Targets[0].RawSQL != "" {
			return panel.Targets[0].RawSQL
		}
	}
	t.Fatal("heater cost table query is missing")
	return ""
}
