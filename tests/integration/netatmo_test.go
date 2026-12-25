package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"homepoll/internal/db"
)

func TestStationDiscoveryAndDashboard(t *testing.T) {
	ctx := context.Background()
	transaction := beginTx(ctx, t, openTestDB(t))
	queries := db.New(transaction)
	recorded := time.Date(2099, 12, 24, 12, 0, 0, 0, time.UTC)
	var snapshot []db.StationReading
	for _, path := range []string{"indoor/temperature", "indoor/humidity", "indoor/co2", "outdoor/temperature"} {
		snapshot = append(
			snapshot,
			db.StationReading{
				Name:     "test_" + path,
				Label:    "Station",
				Path:     path,
				Recorded: recorded,
				Value:    21,
			},
		)
	}
	for _, batch := range [][]db.StationReading{snapshot[:1], snapshot, snapshot} {
		if err := queries.StoreStationReadings(ctx, batch); err != nil {
			t.Fatal(err)
		}
		snapshot[0].Label = "Living room"
	}
	for _, panel := range []int{8, 15, 16, 17} {
		reference := "A"
		if panel == 8 {
			reference = "C"
		}
		query := strings.ReplaceAll(
			dashboardPanelQuery(t, "heater", panel, reference),
			"$__timeFilter(m.recorded_at)",
			"m.recorded_at = $1",
		)
		var count int
		var label string
		var value float64
		if err := transaction.QueryRowContext(ctx, "SELECT count(*),min(metric),min(value) FROM ("+query+") AS readings", recorded).
			Scan(&count, &label, &value); err != nil {
			t.Fatal(err)
		}
		if count != 1 || value != 21 || (panel == 15 && label != "Living room") {
			t.Fatalf("panel %d: %d rows, %s %f", panel, count, label, value)
		}
	}
}
