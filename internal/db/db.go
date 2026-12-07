// Package db is the hand-written database/sql access layer plus the embedded
// goose migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
)

// DBTX is satisfied by *sql.DB, *sql.Tx (integration tests roll back) and test
// fakes.
type DBTX interface { //nolint:revive // the conventional name; TX alone would hide that *sql.DB fits too
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Queries runs the service's SQL against a database handle or transaction.
type Queries struct {
	db DBTX
}

// New returns a Queries bound to the given database handle or transaction.
//
// Parameters:
//   - db: the *sql.DB pool or a *sql.Tx to run statements against.
//
// Returns the Queries wrapper.
func New(db DBTX) *Queries {
	return &Queries{db: db}
}

// Configuration is one row of the configuration table: one metric to collect.
type Configuration struct {
	Description  sql.NullString
	Unit         sql.NullString
	Module       string
	Name         string
	Path         string
	Type         string
	ID           int32
	PollInterval int32
}

const listConfigurations = `SELECT id, module, name, description, unit, path, type, poll_interval
FROM configuration
ORDER BY module, name`

// ListConfigurations returns every configured metric.
//
// Parameters:
//   - ctx: cancellation/deadline for the query.
//
// Returns the configuration rows, or an error if the query or a row scan fails.
func (queries *Queries) ListConfigurations(ctx context.Context) ([]Configuration, error) {
	rows, err := queries.db.QueryContext(ctx, listConfigurations)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Configuration
	for rows.Next() {
		var c Configuration
		if err := rows.Scan(
			&c.ID,
			&c.Module,
			&c.Name,
			&c.Description,
			&c.Unit,
			&c.Path,
			&c.Type,
			&c.PollInterval,
		); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

// InsertMetricParams is one metric reading to insert.
type InsertMetricParams struct {
	RecordedAt      time.Time
	ValueNum        sql.NullFloat64
	ValueText       sql.NullString
	ConfigurationID int32
}

// InsertMetrics writes all readings in one multi-row INSERT.
//
// Parameters:
//   - ctx: cancellation/deadline for the statement.
//   - args: the readings to insert; a nil/empty slice is a no-op.
//
// Returns an error if the insert fails.
func (queries *Queries) InsertMetrics(ctx context.Context, args []InsertMetricParams) error {
	return queries.writeMetrics(ctx, args, "DO NOTHING")
}

// UpsertPowerMetrics stores finite POWER readings, including corrections to existing values.
// Parameters:
//   - ctx: cancellation/deadline for the statement.
//   - readings: POWER readings with unique timestamps for each configuration.
//
// Returns an error if the write fails.
func (queries *Queries) UpsertPowerMetrics(
	ctx context.Context,
	readings []InsertMetricParams,
) error {
	validReadings := make([]InsertMetricParams, 0, len(readings))
	for _, reading := range readings {
		if reading.ValueNum.Valid && !math.IsNaN(reading.ValueNum.Float64) &&
			!math.IsInf(reading.ValueNum.Float64, 0) {
			reading.ValueText = sql.NullString{}
			validReadings = append(validReadings, reading)
		}
	}
	return queries.writeMetrics(ctx, validReadings, `DO UPDATE
SET value_num = EXCLUDED.value_num, value_text = NULL
WHERE metric.value_num IS DISTINCT FROM EXCLUDED.value_num OR metric.value_text IS NOT NULL`)
}

// PowerDayCoverage returns the number of stored finite readings and the number of expected
// quarter-hour intervals between the start of a Vienna day and the following midnight.
func (queries *Queries) PowerDayCoverage(
	ctx context.Context,
	configurationIdentifier int32,
	dayStart, dayEnd time.Time,
) (received, expected int64, err error) {
	rows, err := queries.db.QueryContext(ctx, `SELECT received_intervals, expected_intervals
FROM power_day_summary($1, $2, $3)`, configurationIdentifier, dayStart, dayEnd)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, 0, err
		}
		return 0, 0, sql.ErrNoRows
	}
	if err := rows.Scan(&received, &expected); err != nil {
		return 0, 0, err
	}
	return received, expected, rows.Err()
}

func (queries *Queries) writeMetrics(
	queryContext context.Context,
	readings []InsertMetricParams,
	conflictAction string,
) error {
	if len(readings) == 0 {
		return nil
	}
	parameters := make([]any, 0, len(readings)*4)
	for _, reading := range readings {
		parameters = append(parameters, reading.RecordedAt, reading.ValueNum, reading.ValueText,
			reading.ConfigurationID)
	}
	_, err := queries.db.ExecContext(
		queryContext, buildInsertMetrics(len(readings), conflictAction), parameters...,
	)
	return err
}

// buildInsertMetrics builds the INSERT for the given row count and conflict action.
func buildInsertMetrics(rows int, conflictAction string) string {
	var b strings.Builder
	b.WriteString(
		"INSERT INTO metric (recorded_at, value_num, value_text, configuration_id) VALUES ",
	)
	for i := range rows {
		if i > 0 {
			b.WriteByte(',')
		}
		n := i * 4
		fmt.Fprintf(&b, "($%d,$%d,$%d,$%d)", n+1, n+2, n+3, n+4)
	}
	b.WriteString(" ON CONFLICT (configuration_id, recorded_at) ")
	b.WriteString(conflictAction)
	return b.String()
}

// Reading is one stored value; ValueNum or ValueText is set per configuration.type.
type Reading struct {
	RecordedAt time.Time
	ValueNum   sql.NullFloat64
	ValueText  sql.NullString
}

// ListReadingsParams selects one metric's readings; a NULL From/To is unbounded.
type ListReadingsParams struct {
	From            sql.NullTime
	To              sql.NullTime
	ConfigurationID int32
	Limit           int32
}

// Newest first, so LIMIT 1 is the current value. Served by the primary key.
const listReadings = `SELECT recorded_at, value_num, value_text FROM metric
WHERE configuration_id = $1
  AND ($2::timestamptz IS NULL OR recorded_at >= $2)
  AND ($3::timestamptz IS NULL OR recorded_at <= $3)
ORDER BY recorded_at DESC
LIMIT $4`

// ListReadings returns the stored readings of a single metric, newest first.
//
// Parameters:
//   - ctx: cancellation/deadline for the query.
//   - arg: the metric, optional time window, and maximum number of rows.
//
// Returns the readings, or an error if the query or a row scan fails.
func (queries *Queries) ListReadings(
	ctx context.Context,
	arg ListReadingsParams,
) ([]Reading, error) {
	rows, err := queries.db.QueryContext(
		ctx, listReadings, arg.ConfigurationID, arg.From, arg.To, arg.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Reading
	for rows.Next() {
		var r Reading
		if err := rows.Scan(&r.RecordedAt, &r.ValueNum, &r.ValueText); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// HasBoilerTemperatureSince checks for a numeric boiler temperature between startup and now.
func (queries *Queries) HasBoilerTemperatureSince(
	queryContext context.Context,
	startedAt time.Time,
) (bool, error) {
	rows, queryError := queries.db.QueryContext(queryContext, `SELECT 1 FROM metric
WHERE configuration_id = (
  SELECT id FROM configuration WHERE module = 'HEATER' AND name = 'boiler_temperature'
)
  AND recorded_at >= $1 AND recorded_at <= now() AND value_num IS NOT NULL
LIMIT 1`, startedAt)
	if queryError != nil {
		return false, queryError
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}
