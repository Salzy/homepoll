package collector

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"homepoll/internal/db"
)

func TestRunUsesModuleSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		collectionContext, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(2500 * time.Millisecond)
			cancel()
		}()
		configurations := []db.Configuration{
			{Module: "HEATER", PollInterval: 1},
			{Module: "POWER", PollInterval: 1},
		}
		var heaterPolls, powerPolls int
		fetchers := map[string]Fetch{
			"HEATER": func(context.Context, db.Configuration) ([]Reading, error) {
				heaterPolls++
				return nil, nil
			},
			"POWER": func(context.Context, db.Configuration) ([]Reading, error) {
				powerPolls++
				return nil, nil
			},
		}
		schedules := map[string]Schedule{
			"POWER": func(
				pollContext context.Context,
				_ []db.Configuration,
				collect func(context.Context) error,
			) {
				if err := collect(pollContext); err != nil {
					t.Error(err)
				}
				<-pollContext.Done()
			},
		}
		Run(collectionContext, db.New(nil), configurations, fetchers, schedules)
		if heaterPolls != 3 || powerPolls != 1 {
			t.Errorf("polls: heater %d, power %d, want 3 and 1", heaterPolls, powerPolls)
		}
	})
}

func TestPollDiscardsLateGroup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 11*time.Second)
		defer cancel()
		group := []db.Configuration{{Module: "HEATER"}, {Module: "HEATER"}}
		fake := &fakeDBTX{}
		calls := 0
		fetch := func(ctx context.Context, _ db.Configuration) ([]Reading, error) {
			calls++
			if calls == 2 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return []Reading{{Value: "1"}}, nil
		}
		poll(ctx, db.New(fake), group, 10*time.Second, map[string]Fetch{"HEATER": fetch})
		if calls != 4 || fake.execCount != 1 || len(fake.lastArgs) != 8 {
			t.Fatalf(
				"expected only the second pair, got %d calls and %d writes",
				calls,
				fake.execCount,
			)
		}
	})
}

func TestRow(t *testing.T) {
	numeric := db.Configuration{ID: 1, Name: "boiler_temperature", Type: "numeric"}
	if got := row(numeric, Reading{Value: " 22.7 "}, time.Now()); got.ValueNum.Float64 != 22.7 ||
		got.ValueText.Valid {
		t.Errorf("row(numeric, 22.7) = %+v, want ValueNum 22.7 and no text", got)
	}
	// A numeric metric that reads non-numeric falls back to text, not a dropped row.
	if got := row(numeric, Reading{Value: "Heizen"}, time.Now()); got.ValueNum.Valid ||
		got.ValueText.String != "Heizen" {
		t.Errorf("row(numeric, Heizen) = %+v, want text fallback", got)
	}
}

func TestCollectDispatchesByModuleAndSkipsUnknown(t *testing.T) {
	configs := []db.Configuration{
		{ID: 1, Module: "HEATER", Name: "boiler_temperature", Type: "numeric"},
		{ID: 2, Module: "SOLAR", Name: "panel_output", Type: "numeric"},
		{ID: 3, Module: "UNKNOWN", Name: "ignored", Type: "numeric"},
	}
	var heaterCalls, solarCalls int
	fetchers := map[string]Fetch{
		"HEATER": func(_ context.Context, _ db.Configuration) ([]Reading, error) {
			heaterCalls++
			return []Reading{{Value: "42"}}, nil
		},
		"SOLAR": func(_ context.Context, _ db.Configuration) ([]Reading, error) {
			solarCalls++
			return []Reading{{Value: "7"}}, nil
		},
	}

	fake := &fakeDBTX{}
	if err := collect(t.Context(), db.New(fake), configs, fetchers); err != nil {
		t.Fatal(err)
	}

	if heaterCalls != 1 || solarCalls != 1 {
		t.Errorf("fetch calls: heater=%d solar=%d, want 1 and 1", heaterCalls, solarCalls)
	}
	// UNKNOWN has no fetcher: one query, 2 rows * 4 params.
	if fake.execCount != 1 {
		t.Errorf("ExecContext called %d times, want 1", fake.execCount)
	}
	if len(fake.lastArgs) != 8 {
		t.Errorf("inserted %d params, want 8 (2 rows)", len(fake.lastArgs))
	}
}

func TestCollectFlattensMultipleReadings(t *testing.T) {
	configs := []db.Configuration{
		{ID: 1, Module: "POWER", Name: "electricity_consumption", Type: "numeric"},
	}
	start := time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)
	fetchers := map[string]Fetch{
		"POWER": func(_ context.Context, _ db.Configuration) ([]Reading, error) {
			return []Reading{
				{Value: "0.1", RecordedAt: start},
				{Value: "0.2", RecordedAt: start.Add(15 * time.Minute)},
				{Value: "0.3", RecordedAt: start.Add(30 * time.Minute)},
			}, nil
		},
	}

	fake := &fakeDBTX{}
	if err := collect(t.Context(), db.New(fake), configs, fetchers); err != nil {
		t.Fatal(err)
	}

	// One config returning three readings inserts three rows in one query.
	if fake.execCount != 1 {
		t.Errorf("ExecContext called %d times, want 1", fake.execCount)
	}
	if len(fake.lastArgs) != 12 {
		t.Errorf("inserted %d params, want 12 (3 rows * 4)", len(fake.lastArgs))
	}
	if !strings.Contains(fake.lastQuery, "DO UPDATE") {
		t.Errorf("power readings should use the conflict action for revisions: %s", fake.lastQuery)
	}
}

// fakeDBTX records ExecContext calls, the only method collect uses.
type fakeDBTX struct {
	execCount int
	lastQuery string
	lastArgs  []any
}

func (f *fakeDBTX) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	f.execCount++
	f.lastQuery = query
	f.lastArgs = args
	return fakeResult{}, nil
}

func (f *fakeDBTX) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, nil
}

type fakeResult struct{}

func (fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (fakeResult) RowsAffected() (int64, error) { return 0, nil }
