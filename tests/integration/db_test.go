package integration

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"homepoll/internal/db"
)

const defaultDSN = "postgres://homepoll:homepoll@localhost:5432/homepoll?sslmode=disable"

// openTestDB connects to TEST_DATABASE_URL (or the compose default) and migrates.
// It skips under -short or when the fallback local database is unreachable.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode (-short)")
	}
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	requireDatabase := databaseURL != ""
	if !requireDatabase {
		databaseURL = defaultDSN
	}
	sqlDB, openError := sql.Open("pgx", databaseURL)
	if openError != nil {
		t.Fatalf("open test database: %v", openError)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	connectionContext, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if connectionError := sqlDB.PingContext(connectionContext); connectionError != nil {
		if requireDatabase {
			t.Fatalf("connect to configured test database: %v", connectionError)
		}
		t.Skipf("local test database unavailable: %v", connectionError)
	}

	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return sqlDB
}

func TestOpenTestDatabaseRequiresConfiguredConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode (-short)")
	}

	testContext, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	databaseURL := "postgres:///homepoll?sslmode=disable&host=" + url.QueryEscape(t.TempDir())
	testCommand := exec.CommandContext(
		testContext,
		os.Args[0],
		"-test.run=^TestListConfigurations$",
	)
	testCommand.Env = append(os.Environ(), "TEST_DATABASE_URL="+databaseURL)
	output, operationError := testCommand.CombinedOutput()
	var exitError *exec.ExitError
	if !errors.As(operationError, &exitError) || exitError.ExitCode() != 1 ||
		!strings.Contains(string(output), "connect to configured test database") {
		t.Fatalf("want an integration test failure for an unavailable database, got %v\n%s",
			operationError, output)
	}
}

// beginTx starts a transaction that is rolled back when the test ends, so
// nothing a test writes persists. It runs before openTestDB closes the database
// because cleanups run in reverse order.
func beginTx(ctx context.Context, t *testing.T, sqlDB *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Errorf("rollback: %v", err)
		}
	})
	return tx
}

// TestListConfigurations guards the Configuration scan against schema drift.
func TestListConfigurations(t *testing.T) {
	sqlDB := openTestDB(t)

	configs, err := db.New(sqlDB).ListConfigurations(context.Background())
	if err != nil {
		t.Fatalf("ListConfigurations: %v", err)
	}
	if len(configs) == 0 {
		t.Fatal("ListConfigurations returned no rows; the migration seed is missing")
	}

	byName := make(map[string]db.Configuration, len(configs))
	for _, c := range configs {
		byName[c.Name] = c
	}

	// Both modules and both value types; description and unit are read only by MCP.
	if c := byName["boiler_temperature"]; c.Unit.String != "C" || c.Description.String == "" {
		t.Errorf(
			"boiler_temperature = {unit:%q description:%q}, want unit C and a non-empty description",
			c.Unit.String,
			c.Description.String,
		)
	}
	for _, name := range []string{"boiler_pressure", "boiler_pump_output"} {
		if byName[name].PollInterval != 60 {
			t.Errorf("%s should be sampled every minute", name)
		}
	}
	if flow := byName["flow_temperature"]; flow.Unit.String != "C" || flow.PollInterval != 60 {
		t.Errorf("flow_temperature = {unit:%q interval:%d}, want C and 60 s",
			flow.Unit.String, flow.PollInterval)
	}

	want := []struct {
		name, module, typ, path string
	}{
		{"boiler_temperature", "HEATER", "numeric", "/264/10891/0/0/12161"},
		{"flow_temperature", "HEATER", "numeric", "/264/10101/0/0/12241"},
		{"heating_circuit_mode", "HEATER", "text", "/264/10101/0/0/12090"},
		{"heating_circuit_pump", "HEATER", "text", "/264/10101/0/0/13922"},
		{"heating_curve_temperature", "HEATER", "numeric", "/264/10101/0/0/12111"},
		{"filtered_outside_temperature", "HEATER", "numeric", "/264/10101/12095/0/1073"},
		{"heating_curve_at_plus_10", "HEATER", "numeric", "/264/10101/0/0/12103"},
		{"heating_curve_at_minus_10", "HEATER", "numeric", "/264/10101/0/0/12104"},
		{"heating_curve_slider", "HEATER", "numeric", "/264/10101/0/0/12240"},
		{"flow_setback", "HEATER", "numeric", "/264/10101/0/0/12107"},
		{"heating_limit", "HEATER", "numeric", "/264/10101/0/0/12096"},
		{"setback_limit", "HEATER", "numeric", "/264/10101/0/0/12097"},
		{"buffer_top_temperature", "HEATER", "numeric", "/264/10601/0/11327/0"},
		{"buffer_upper_middle_temperature", "HEATER", "numeric", "/264/10601/0/11328/0"},
		{"buffer_lower_middle_temperature", "HEATER", "numeric", "/264/10601/0/11329/0"},
		{"buffer_bottom_temperature", "HEATER", "numeric", "/264/10601/0/11330/0"},
		{"buffer_top_target", "HEATER", "numeric", "/264/10601/0/0/13194"},
		{"boiler_return_temperature", "HEATER", "numeric", "/264/10891/0/0/12220"},
		{"flue_gas_chamber_temperature", "HEATER", "numeric", "/264/10891/0/0/14741"},
		{"hot_water_volume", "HEATER", "numeric", "/79/10531/0/0/2274"},
		{"hot_water_temperature", "HEATER", "numeric", "/79/10531/0/0/12291"},
		{"hot_water_target", "HEATER", "numeric", "/79/10531/0/0/12293"},
		{"hot_water_mode", "HEATER", "text", "/79/10531/0/0/12195"},
		{"boiler_mode", "HEATER", "text", "/264/10891/0/0/12000"},
		{"heat_energy", "HEATER", "numeric", "/264/10891/14877/0/2273"},
		{"requested_power", "HEATER", "numeric", "/264/10891/0/0/12077"},
		{"electricity_consumption", "POWER", "numeric", "1-1:1.9.0"},
	}
	for _, w := range want {
		c, ok := byName[w.name]
		if !ok {
			t.Errorf("seeded metric %q is missing", w.name)
			continue
		}
		if c.Module != w.module || c.Type != w.typ || c.Path != w.path {
			t.Errorf(
				"%q = {module:%q type:%q path:%q}, want {module:%q type:%q path:%q}",
				w.name, c.Module, c.Type, c.Path, w.module, w.typ, w.path,
			)
		}
	}
}

// TestBatchInsertManyRows runs the multi-row INSERT against real Postgres.
func TestBatchInsertManyRows(t *testing.T) {
	sqlDB := openTestDB(t)

	ctx := context.Background()
	tx := beginTx(ctx, t, sqlDB)

	var configID int32
	if err := tx.QueryRowContext(ctx, "SELECT id FROM configuration LIMIT 1").
		Scan(&configID); err != nil {
		t.Fatalf("need at least one seeded configuration: %v", err)
	}

	q := db.New(tx)
	base := time.Date(2099, 2, 1, 0, 0, 0, 0, time.UTC)
	num := func(at time.Time, v float64) db.InsertMetricParams {
		return db.InsertMetricParams{
			RecordedAt:      at,
			ValueNum:        sql.NullFloat64{Float64: v, Valid: true},
			ConfigurationID: configID,
		}
	}
	rows := []db.InsertMetricParams{
		num(base, 0.1),
		num(base.Add(15*time.Minute), 0.2),
		num(base.Add(30*time.Minute), 0.3),
	}
	if err := q.InsertMetrics(ctx, rows); err != nil {
		t.Fatalf("batch insert: %v", err)
	}

	var count int
	var sum float64
	err := tx.QueryRowContext(
		ctx,
		"SELECT count(*), coalesce(sum(value_num), 0) FROM metric WHERE configuration_id = $1 AND recorded_at BETWEEN $2 AND $3",
		configID,
		base,
		base.Add(30*time.Minute),
	).Scan(&count, &sum)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if count != 3 {
		t.Errorf("inserted rows = %d, want 3", count)
	}
	if math.Abs(sum-0.6) > 1e-9 {
		t.Errorf("sum(value_num) = %v, want 0.6", sum)
	}
}

// TestMetricDedup checks re-inserting the same instant is a no-op. Rolled back.
func TestMetricDedup(t *testing.T) {
	sqlDB := openTestDB(t)

	ctx := context.Background()
	tx := beginTx(ctx, t, sqlDB)

	var configID int32
	if err := tx.QueryRowContext(ctx, "SELECT id FROM configuration LIMIT 1").
		Scan(&configID); err != nil {
		t.Fatalf("need at least one seeded configuration: %v", err)
	}

	q := db.New(tx)
	at := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	row := func(v float64) db.InsertMetricParams {
		return db.InsertMetricParams{
			RecordedAt:      at,
			ValueNum:        sql.NullFloat64{Float64: v, Valid: true},
			ConfigurationID: configID,
		}
	}

	// Insert a reading, then re-fetch the same instant with a different value.
	if err := q.InsertMetrics(ctx, []db.InsertMetricParams{row(1.0)}); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if err := q.InsertMetrics(ctx, []db.InsertMetricParams{row(2.0)}); err != nil {
		t.Fatalf("re-insert: %v", err)
	}

	var count int
	var stored float64
	err := tx.QueryRowContext(
		ctx,
		"SELECT count(*), max(value_num) FROM metric WHERE configuration_id = $1 AND recorded_at = $2",
		configID,
		at,
	).Scan(&count, &stored)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if count != 1 {
		t.Errorf("got %d rows for the same (config, instant), want 1 - dedup failed", count)
	}
	if stored != 1.0 {
		t.Errorf(
			"stored value = %v, want 1.0 - ON CONFLICT DO NOTHING must keep the original",
			stored,
		)
	}
}

func TestUpsertPowerMetrics(t *testing.T) {
	queryContext := context.Background()
	transaction := beginTx(queryContext, t, openTestDB(t))
	queries := db.New(transaction)
	var configurationIdentifier int32
	if err := transaction.QueryRowContext(queryContext, `
		SELECT id FROM configuration WHERE module = 'POWER' AND name = 'electricity_consumption'
	`).Scan(&configurationIdentifier); err != nil {
		t.Fatalf("find power configuration: %v", err)
	}

	firstInterval := time.Date(2099, 2, 2, 0, 0, 0, 0, time.UTC)
	secondInterval := firstInterval.Add(15 * time.Minute)
	thirdInterval := secondInterval.Add(15 * time.Minute)
	fourthInterval := thirdInterval.Add(15 * time.Minute)
	reading := func(recordedAt time.Time, value float64) db.InsertMetricParams {
		return db.InsertMetricParams{
			RecordedAt:      recordedAt,
			ConfigurationID: configurationIdentifier,
			ValueNum:        sql.NullFloat64{Float64: value, Valid: true},
		}
	}
	if err := queries.InsertMetrics(queryContext, []db.InsertMetricParams{
		reading(firstInterval, 0),
		reading(secondInterval, 0.25),
		{RecordedAt: fourthInterval, ConfigurationID: configurationIdentifier},
	}); err != nil {
		t.Fatalf("seed power readings: %v", err)
	}
	revised := []db.InsertMetricParams{
		reading(firstInterval, 0.125),
		reading(secondInterval, 0),
		reading(thirdInterval, 0.375),
		reading(fourthInterval, 0.5),
	}
	for range 2 {
		if err := queries.UpsertPowerMetrics(queryContext, revised); err != nil {
			t.Fatalf("write power readings: %v", err)
		}
	}
	if err := queries.UpsertPowerMetrics(queryContext, []db.InsertMetricParams{
		reading(firstInterval, math.NaN()),
		reading(secondInterval, math.Inf(1)),
		reading(thirdInterval, math.Inf(-1)),
		{
			RecordedAt:      fourthInterval,
			ConfigurationID: configurationIdentifier,
			ValueText:       sql.NullString{String: "invalid", Valid: true},
		},
		reading(fourthInterval.Add(-time.Minute), math.NaN()),
	}); err != nil {
		t.Fatalf("write invalid power readings: %v", err)
	}
	stored, err := queries.ListReadings(queryContext, db.ListReadingsParams{
		ConfigurationID: configurationIdentifier,
		From:            sql.NullTime{Time: firstInterval, Valid: true},
		To:              sql.NullTime{Time: fourthInterval, Valid: true},
		Limit:           5,
	})
	if err != nil || len(stored) != len(revised) {
		t.Fatalf(
			"read stored power readings: got %d rows, %v, want %d",
			len(stored),
			err,
			len(revised),
		)
	}
	for index, want := range revised {
		actual := stored[len(stored)-1-index]
		if !actual.RecordedAt.Equal(want.RecordedAt) ||
			actual.ValueNum != want.ValueNum || actual.ValueText.Valid {
			t.Errorf("stored reading = %+v, want %v at %v", actual, want.ValueNum, want.RecordedAt)
		}
	}
}

func TestHasBoilerTemperatureSince(t *testing.T) {
	queryContext := context.Background()
	transaction := beginTx(queryContext, t, openTestDB(t))
	var startedAt time.Time
	if operationError := transaction.QueryRowContext(queryContext, "SELECT now()").
		Scan(&startedAt); operationError != nil {
		t.Fatalf("read database clock: %v", operationError)
	}
	_, operationError := transaction.ExecContext(queryContext, `
INSERT INTO metric (configuration_id, recorded_at, value_num, value_text)
SELECT configuration.id, now() + samples.age, samples.value_num, samples.value_text
FROM (VALUES
  ('boiler_temperature', interval '-1 minute', 40, NULL),
  ('boiler_temperature', interval '1 minute', 41, NULL),
  ('boiler_temperature', interval '0', NULL, 'unavailable'),
  ('flow_temperature', interval '0', 42, NULL)
) AS samples (name, age, value_num, value_text)
JOIN configuration ON configuration.name = samples.name AND configuration.module = 'HEATER'`)
	if operationError != nil {
		t.Fatalf("seed readings: %v", operationError)
	}

	queries := db.New(transaction)
	found, operationError := queries.HasBoilerTemperatureSince(queryContext, startedAt)
	if operationError != nil || found {
		t.Fatalf(
			"checking stale, future and unrelated readings = %t, %v; want false",
			found,
			operationError,
		)
	}

	_, operationError = transaction.ExecContext(queryContext, `
UPDATE metric SET value_num = 43, value_text = NULL
WHERE recorded_at = now() AND configuration_id = (
  SELECT id FROM configuration WHERE module = 'HEATER' AND name = 'boiler_temperature'
)`)
	if operationError != nil {
		t.Fatalf("seed a fresh numeric boiler temperature: %v", operationError)
	}
	found, operationError = queries.HasBoilerTemperatureSince(queryContext, startedAt)
	if operationError != nil || !found {
		t.Fatalf("checking a fresh boiler temperature = %t, %v; want true", found, operationError)
	}
}

// TestListReadings covers ordering, window bounds, limit and both value columns.
// Rolled back.
func TestListReadings(t *testing.T) {
	sqlDB := openTestDB(t)

	ctx := context.Background()
	tx := beginTx(ctx, t, sqlDB)

	q := db.New(tx)
	configs, err := q.ListConfigurations(ctx)
	if err != nil {
		t.Fatalf("ListConfigurations: %v", err)
	}
	byName := make(map[string]db.Configuration, len(configs))
	for _, c := range configs {
		byName[c.Name] = c
	}
	numeric, ok := byName["boiler_temperature"]
	if !ok {
		t.Fatal("seeded metric boiler_temperature is missing")
	}
	text, ok := byName["boiler_mode"]
	if !ok {
		t.Fatal("seeded metric boiler_mode is missing")
	}

	// In the future, so these rows are newest even in a dev database.
	base := time.Date(2099, 3, 1, 0, 0, 0, 0, time.UTC)
	at := func(i int) time.Time { return base.Add(time.Duration(i) * 15 * time.Minute) }
	rows := make([]db.InsertMetricParams, 0, 5)
	for i := range 4 {
		rows = append(rows, db.InsertMetricParams{
			RecordedAt:      at(i),
			ValueNum:        sql.NullFloat64{Float64: float64(i), Valid: true},
			ConfigurationID: numeric.ID,
		})
	}
	rows = append(rows, db.InsertMetricParams{
		RecordedAt:      base,
		ValueText:       sql.NullString{String: "Heizen", Valid: true},
		ConfigurationID: text.ID,
	})
	if err := q.InsertMetrics(ctx, rows); err != nil {
		t.Fatalf("seed readings: %v", err)
	}

	t.Run("should return the newest readings first, honouring the limit", func(t *testing.T) {
		got, err := q.ListReadings(ctx, db.ListReadingsParams{
			ConfigurationID: numeric.ID,
			Limit:           2,
		})
		if err != nil {
			t.Fatalf("ListReadings: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d readings, want 2", len(got))
		}
		if !got[0].RecordedAt.Equal(at(3)) || !got[1].RecordedAt.Equal(at(2)) {
			t.Errorf("readings = %v, %v, want %v, %v then descending",
				got[0].RecordedAt, got[1].RecordedAt, at(3), at(2))
		}
		if got[0].ValueNum.Float64 != 3 {
			t.Errorf("newest value = %v, want 3", got[0].ValueNum.Float64)
		}
	})

	t.Run("should keep both window bounds inclusive", func(t *testing.T) {
		got, err := q.ListReadings(ctx, db.ListReadingsParams{
			ConfigurationID: numeric.ID,
			From:            sql.NullTime{Time: at(1), Valid: true},
			To:              sql.NullTime{Time: at(2), Valid: true},
			Limit:           100,
		})
		if err != nil {
			t.Fatalf("ListReadings: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d readings in [at(1), at(2)], want 2 (bounds are inclusive)", len(got))
		}
	})

	t.Run("should leave the other side open when only one bound is set", func(t *testing.T) {
		got, err := q.ListReadings(ctx, db.ListReadingsParams{
			ConfigurationID: numeric.ID,
			From:            sql.NullTime{Time: at(2), Valid: true},
			Limit:           100,
		})
		if err != nil {
			t.Fatalf("ListReadings: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d readings from at(2) onwards, want 2", len(got))
		}
	})

	t.Run("should scan a text metric into value_text", func(t *testing.T) {
		got, err := q.ListReadings(ctx, db.ListReadingsParams{
			ConfigurationID: text.ID,
			From:            sql.NullTime{Time: base, Valid: true},
			Limit:           1,
		})
		if err != nil {
			t.Fatalf("ListReadings: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d readings, want 1", len(got))
		}
		if got[0].ValueNum.Valid || got[0].ValueText.String != "Heizen" {
			t.Errorf("reading = %+v, want value_text Heizen and a NULL value_num", got[0])
		}
	})
}

// TestConfigurationTypeCheck checks the database rejects an unknown type. Rolled back.
func TestConfigurationTypeCheck(t *testing.T) {
	sqlDB := openTestDB(t)

	ctx := context.Background()
	tx := beginTx(ctx, t, sqlDB)

	_, err := tx.ExecContext(
		ctx,
		`INSERT INTO configuration (module, name, path, type, poll_interval)
VALUES ('HEATER', 'type_check_probe', '/x', 'numerc', 60)`,
	)
	if err == nil {
		t.Error("inserted a configuration with type 'numerc', want a CHECK violation")
	}
}
