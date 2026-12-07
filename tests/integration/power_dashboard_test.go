package integration

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPowerDashboardYesterday(t *testing.T) {
	queryContext := context.Background()
	database := openTestDB(t)
	for _, testCase := range []struct {
		name            string
		dayStart        time.Time
		dayEnd          time.Time
		wantConsumption float64
		wantCost        float64
	}{
		{
			name:            "should total the 23-hour spring day",
			dayStart:        time.Date(2099, time.March, 28, 23, 0, 0, 0, time.UTC),
			dayEnd:          time.Date(2099, time.March, 29, 22, 0, 0, 0, time.UTC),
			wantConsumption: 92,
			wantCost:        23,
		},
		{
			name:            "should total the 25-hour autumn day",
			dayStart:        time.Date(2099, time.October, 24, 22, 0, 0, 0, time.UTC),
			dayEnd:          time.Date(2099, time.October, 25, 23, 0, 0, 0, time.UTC),
			wantConsumption: 100,
			wantCost:        25,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			transaction := beginTx(queryContext, t, database)
			if _, operationError := transaction.ExecContext(
				queryContext,
				"SET LOCAL TIME ZONE 'UTC'",
			); operationError != nil {
				t.Fatalf("set session time zone: %v", operationError)
			}
			_, operationError := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num)
SELECT configuration.id, samples.recorded_at,
       CASE WHEN samples.recorded_at >= $1 AND samples.recorded_at < $2 THEN 1 ELSE 100 END
FROM configuration
CROSS JOIN generate_series($1::timestamptz - interval '1 hour',
                           $2::timestamptz + interval '1 hour',
                           interval '15 minutes') AS samples(recorded_at)
WHERE configuration.module = 'POWER' AND configuration.name = 'electricity_consumption'`,
				testCase.dayStart, testCase.dayEnd,
			)
			if operationError != nil {
				t.Fatalf("seed electricity consumption: %v", operationError)
			}

			reportTime := testCase.dayEnd.Add(12 * time.Hour)
			replacements := strings.NewReplacer("now()", "$1::timestamptz", "${kwh_price}", "0.25")
			for _, panel := range []struct {
				identifier int
				name       string
				want       float64
			}{
				{1, "consumption", testCase.wantConsumption},
				{2, "cost", testCase.wantCost},
			} {
				query := replacements.Replace(dashboardPanelQuery(t, "power", panel.identifier))
				var actual float64
				if operationError := transaction.QueryRowContext(queryContext, query, reportTime).
					Scan(&actual); operationError != nil {
					t.Fatalf("query yesterday's %s: %v", panel.name, operationError)
				}
				if actual != panel.want {
					t.Errorf("yesterday's %s = %g, want %g", panel.name, actual, panel.want)
				}
			}
		})
	}
}
