package integration

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"homepoll/internal/db"
)

func TestPowerDashboardYesterday(t *testing.T) {
	database := openTestDB(t)
	for _, testCase := range []struct {
		name     string
		dayStart time.Time
		expected int64
		received int64
		status   string
	}{
		{
			"should total the 23-hour spring day",
			time.Date(2099, time.March, 28, 23, 0, 0, 0, time.UTC), 92, 92, "Complete",
		},
		{
			"should total the 25-hour autumn day",
			time.Date(2099, time.October, 24, 22, 0, 0, 0, time.UTC), 100, 100, "Complete",
		},
		{
			"should mark a day with missing and invalid intervals partial",
			time.Date(2099, time.January, 8, 23, 0, 0, 0, time.UTC), 96, 93, "Partial",
		},
		{
			"should leave totals unavailable when no intervals have arrived",
			time.Date(2099, time.January, 9, 23, 0, 0, 0, time.UTC), 96, 0, "No data",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			queryContext := t.Context()
			transaction := beginTx(context.WithoutCancel(queryContext), t, database)
			dayEnd := testCase.dayStart.Add(time.Duration(testCase.expected) * 15 * time.Minute)
			firstMissing := testCase.dayStart.Add(
				time.Duration(testCase.received) * 15 * time.Minute,
			)
			if _, err := transaction.ExecContext(
				queryContext,
				`SET LOCAL TIME ZONE 'UTC'`,
			); err != nil {
				t.Fatal(err)
			}
			var configurationIdentifier int32
			if err := transaction.QueryRowContext(queryContext, `
SELECT id FROM configuration WHERE module = 'POWER' AND name = 'electricity_consumption'`).
				Scan(&configurationIdentifier); err != nil {
				t.Fatal(err)
			}
			if _, err := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num)
SELECT $1::integer, recorded_at, 1
FROM generate_series($2::timestamptz, $3::timestamptz - interval '15 minutes',
                     interval '15 minutes') AS intervals(recorded_at)
UNION ALL SELECT $1, $2::timestamptz - interval '15 minutes', 100
UNION ALL SELECT $1, $4::timestamptz, 100`,
				configurationIdentifier, testCase.dayStart, firstMissing, dayEnd,
			); err != nil {
				t.Fatalf("seed electricity readings: %v", err)
			}
			if testCase.status == "Partial" {
				if _, err := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num) VALUES
($1, $2::timestamptz, 'NaN'),
($1, $2::timestamptz + interval '15 minutes', 'Infinity'),
($1, $2::timestamptz + interval '31 minutes', 100)`,
					configurationIdentifier, firstMissing,
				); err != nil {
					t.Fatalf("seed invalid electricity readings: %v", err)
				}
			}

			received, expected, err := db.New(transaction).PowerDayCoverage(
				queryContext, configurationIdentifier, testCase.dayStart, dayEnd,
			)
			if err != nil || received != testCase.received || expected != testCase.expected {
				t.Errorf("collector coverage = %d/%d (%v), want %d/%d",
					received, expected, err, testCase.received, testCase.expected)
			}

			reportTime := dayEnd.Add(12 * time.Hour)
			replacements := strings.NewReplacer("now()", "$1::timestamptz", "${kwh_price}", "0.25")
			query := replacements.Replace(dashboardPanelQuery(t, "power", 1, "A"))
			var consumption, cost sql.NullFloat64
			var coverage string
			if err := transaction.QueryRowContext(queryContext, query, reportTime).
				Scan(&consumption, &cost, &coverage); err != nil {
				t.Fatalf("query yesterday's electricity totals: %v", err)
			}
			wantCoverage := fmt.Sprintf(
				"%s (%d/%d)",
				testCase.status,
				testCase.received,
				testCase.expected,
			)
			if coverage != wantCoverage {
				t.Errorf("coverage = %q, want %q", coverage, wantCoverage)
			}
			wantConsumption := sql.NullFloat64{
				Float64: float64(testCase.received),
				Valid:   testCase.received > 0,
			}
			wantCost := sql.NullFloat64{
				Float64: wantConsumption.Float64 * 0.25,
				Valid:   wantConsumption.Valid,
			}
			if consumption != wantConsumption || cost != wantCost {
				t.Errorf("consumption and cost = %v, %v, want %v, %v",
					consumption, cost, wantConsumption, wantCost)
			}
		})
	}
}
