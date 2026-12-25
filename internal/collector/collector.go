// Package collector groups metrics by poll interval, fetches them through each
// module's Fetch, and batch-inserts the readings.
package collector

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"homepoll/internal/db"
)

// Reading is one value to store. A zero RecordedAt means now.
type Reading struct {
	Value      string
	RecordedAt time.Time
}

// Fetch retrieves the readings for one configured metric.
type Fetch func(context.Context, db.Configuration) ([]Reading, error)

// Schedule runs collection for a module on its own schedule until cancellation.
type Schedule func(context.Context, []db.Configuration, func(context.Context) error)

// Run polls interval groups and scheduled modules until the context is cancelled.
func Run(
	ctx context.Context,
	q *db.Queries,
	configs []db.Configuration,
	fetchers map[string]Fetch,
	schedules map[string]Schedule,
) {
	groups := map[int32][]db.Configuration{}
	scheduledGroups := map[string][]db.Configuration{}
	for _, cfg := range configs {
		if schedules[cfg.Module] != nil {
			scheduledGroups[cfg.Module] = append(scheduledGroups[cfg.Module], cfg)
			continue
		}
		groups[cfg.PollInterval] = append(groups[cfg.PollInterval], cfg)
	}

	var wg sync.WaitGroup
	for module, group := range scheduledGroups {
		wg.Go(func() {
			schedules[module](ctx, group, func(pollContext context.Context) error {
				return collect(pollContext, q, group, fetchers)
			})
		})
	}
	for interval, group := range groups {
		wg.Go(func() {
			poll(ctx, q, group, time.Duration(interval)*time.Second, fetchers)
		})
	}
	wg.Wait()
}

// poll collects the group immediately, then once per interval until cancelled.
func poll(
	ctx context.Context,
	q *db.Queries,
	group []db.Configuration,
	interval time.Duration,
	fetchers map[string]Fetch,
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// A late actuator state must not be paired with power from the previous interval.
		pollContext, cancel := context.WithTimeout(ctx, interval)
		err := collect(pollContext, q, group, fetchers)
		cancel()
		if err != nil {
			log.Printf("collect: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// collect fetches every metric, writes successful readings, and reports failures.
func collect(
	ctx context.Context,
	q *db.Queries,
	group []db.Configuration,
	fetchers map[string]Fetch,
) error {
	now := time.Now()
	rows := make([]db.InsertMetricParams, 0, len(group))
	var powerRows []db.InsertMetricParams
	var collectionError error
	for _, cfg := range group {
		fetch, ok := fetchers[cfg.Module]
		if !ok {
			log.Printf("%s: no fetcher for module %q, skipping", cfg.Name, cfg.Module)
			continue
		}
		readings, err := fetch(ctx, cfg)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			collectionError = errors.Join(
				collectionError,
				fmt.Errorf("%s: fetch: %w", cfg.Name, err),
			)
			continue
		}
		for _, r := range readings {
			reading := row(cfg, r, now)
			if cfg.Module == "POWER" {
				powerRows = append(powerRows, reading)
			} else {
				rows = append(rows, reading)
			}
		}
	}
	if err := q.InsertMetrics(ctx, rows); err != nil {
		collectionError = errors.Join(
			collectionError,
			fmt.Errorf("insert %d metrics: %w", len(rows), err),
		)
	}
	if err := q.UpsertPowerMetrics(ctx, powerRows); err != nil {
		collectionError = errors.Join(
			collectionError,
			fmt.Errorf("upsert %d power readings: %w", len(powerRows), err),
		)
	}
	return collectionError
}

// row maps a reading to the numeric or text column per the configured type.
func row(cfg db.Configuration, r Reading, now time.Time) db.InsertMetricParams {
	at := r.RecordedAt
	if at.IsZero() {
		at = now
	}
	arg := db.InsertMetricParams{ConfigurationID: cfg.ID, RecordedAt: at}
	if cfg.Type == "numeric" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(r.Value), 64); err == nil {
			arg.ValueNum = sql.NullFloat64{Float64: f, Valid: true}
			return arg
		}
		log.Printf("%s: %q not numeric, storing as text", cfg.Name, r.Value)
	}
	arg.ValueText = sql.NullString{String: r.Value, Valid: true}
	return arg
}
