package integration

import (
	"context"
	"database/sql"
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
		Replace(dashboardPanelQuery(t, "heater", 4, "A"))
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

func TestHeaterTemperatureMedians(t *testing.T) {
	queryContext := context.Background()
	transaction := beginTx(queryContext, t, openTestDB(t))
	rangeStart := time.Date(2099, time.July, 11, 0, 0, 0, 0, time.UTC)
	rangeEnd := rangeStart.Add(2 * time.Hour)
	_, operationError := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num)
SELECT configuration.id, $1::timestamptz + samples.minutes * interval '1 minute',
       CASE configuration.name
           WHEN 'flow_temperature' THEN samples.flow_temperature
           ELSE samples.outside_temperature
       END
FROM (VALUES (-1, 200, 200), (1, 38, 4), (5, 65, 16), (9, 40, 6),
             (20, 42, 8), (29, 47, 10), (121, 200, 200))
     AS samples (minutes, flow_temperature, outside_temperature)
CROSS JOIN configuration
WHERE configuration.module = 'HEATER'
  AND configuration.name IN ('flow_temperature', 'outside_temperature')`, rangeStart)
	if operationError != nil {
		t.Fatalf("seed temperature readings: %v", operationError)
	}

	replacements := strings.NewReplacer(
		"$__unixEpochFrom()", "extract(epoch FROM $1::timestamptz)::bigint",
		"$__unixEpochTo()", "extract(epoch FROM $2::timestamptz)::bigint",
		"$__timeFilter(m.recorded_at)", "m.recorded_at BETWEEN $1::timestamptz AND $2::timestamptz",
	)
	for _, testCase := range []struct {
		name            string
		panelIdentifier int
		medians         []float64
	}{
		{"should calculate medians from outside temperature readings", 8, []float64{6, 9}},
		{"should calculate medians from flow temperature readings", 12, []float64{40, 44.5}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			query := replacements.Replace(
				dashboardPanelQuery(t, "heater", testCase.panelIdentifier, "B"),
			)
			rows, operationError := transaction.QueryContext(
				t.Context(),
				query,
				rangeStart,
				rangeEnd,
			)
			if operationError != nil {
				t.Fatalf("query temperature medians: %v", operationError)
			}
			defer rows.Close()

			columns, operationError := rows.Columns()
			if operationError != nil || !slices.Equal(columns, []string{"time", "Median"}) {
				t.Fatalf("median columns = %v, want [time Median]: %v", columns, operationError)
			}
			for index, expectedMedian := range testCase.medians {
				if !rows.Next() {
					t.Fatalf("missing temperature median: %v", rows.Err())
				}
				var recordedAt time.Time
				var median float64
				if operationError := rows.Scan(&recordedAt, &median); operationError != nil {
					t.Fatalf("scan temperature median: %v", operationError)
				}
				// The range divides into ten-minute buckets. The second bucket has no readings.
				expectedTime := rangeStart.Add(time.Duration(5+20*index) * time.Minute)
				if !recordedAt.Equal(expectedTime) || median != expectedMedian {
					t.Errorf("median at %s = %v, want %v at %s",
						recordedAt, median, expectedMedian, expectedTime)
				}
			}
			if rows.Next() {
				t.Error("temperature medians returned an unexpected sample")
			}
			if operationError := rows.Err(); operationError != nil {
				t.Fatalf("read temperature medians: %v", operationError)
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
	).Replace(dashboardPanelQuery(t, "heater", 11, "A"))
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
