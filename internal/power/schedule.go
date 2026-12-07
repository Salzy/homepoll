package power

import (
	"context"
	"log"
	"time"

	_ "time/tzdata" // provide the Vienna time zone in the collector image

	"homepoll/internal/collector"
	"homepoll/internal/db"
)

const (
	dailyPollHour = 12
	retryHour     = 16
)

var vienna = loadVienna()

func loadVienna() *time.Location {
	location, err := time.LoadLocation("Europe/Vienna")
	if err != nil {
		panic(err)
	}
	return location
}

// Schedule polls at noon in Vienna and retries incomplete or failed imports once at 16:00.
// Coverage includes readings saved by earlier imports, including before a restart.
func Schedule(queries *db.Queries) collector.Schedule {
	return func(
		scheduleContext context.Context,
		configurations []db.Configuration,
		collect func(context.Context) error,
	) {
		checkCoverage := func(pollContext context.Context, now time.Time) bool {
			return yesterdayIsComplete(pollContext, queries, configurations, now)
		}
		runSchedule(
			scheduleContext,
			checkCoverage,
			func(pollContext context.Context, now time.Time) bool {
				if err := collect(pollContext); err != nil {
					log.Printf("power: collect: %v", err)
					return false
				}
				return checkCoverage(pollContext, now)
			},
		)
	}
}

// runSchedule runs one daily poll and at most one retry. A restart can pick up a pending retry.
func runSchedule(
	scheduleContext context.Context,
	checkCoverage, poll func(context.Context, time.Time) bool,
) {
	startedAt := time.Now()
	if startedAt.After(viennaHour(startedAt, dailyPollHour)) &&
		waitForRetry(scheduleContext, startedAt) {
		if now := time.Now(); !checkCoverage(scheduleContext, now) {
			poll(scheduleContext, now)
		}
	}
	for scheduledAt := nextDailyPoll(time.Now()); waitForPoll(scheduleContext, scheduledAt); {
		pollTime := time.Now()
		if !poll(scheduleContext, pollTime) && waitForRetry(scheduleContext, pollTime) {
			poll(scheduleContext, time.Now())
		}
		scheduledAt = viennaHour(pollTime, dailyPollHour).AddDate(0, 0, 1)
	}
}

func waitForRetry(scheduleContext context.Context, day time.Time) bool {
	retryAt := viennaHour(day, retryHour)
	return time.Now().Before(retryAt) && waitForPoll(scheduleContext, retryAt) &&
		time.Now().Before(viennaHour(day, 0).AddDate(0, 0, 1))
}

// nextDailyPoll finds the next noon in Vienna, including an exact match.
func nextDailyPoll(now time.Time) time.Time {
	scheduledAt := viennaHour(now, dailyPollHour)
	if now.After(scheduledAt) {
		return scheduledAt.AddDate(0, 0, 1)
	}
	return scheduledAt
}

func viennaHour(day time.Time, hour int) time.Time {
	year, month, dayOfMonth := day.In(vienna).Date()
	return time.Date(year, month, dayOfMonth, hour, 0, 0, 0, vienna)
}

func waitForPoll(scheduleContext context.Context, scheduledAt time.Time) bool {
	timer := time.NewTimer(time.Until(scheduledAt))
	defer timer.Stop()
	select {
	case <-scheduleContext.Done():
		return false
	case <-timer.C:
		return scheduleContext.Err() == nil
	}
}

func yesterdayIsComplete(
	pollContext context.Context,
	queries *db.Queries,
	configurations []db.Configuration,
	now time.Time,
) bool {
	dayEnd := viennaHour(now, 0)
	dayStart := dayEnd.AddDate(0, 0, -1)
	complete := true
	for _, configuration := range configurations {
		received, expected, err := queries.PowerDayCoverage(
			pollContext,
			configuration.ID,
			dayStart,
			dayEnd,
		)
		if err != nil {
			log.Printf("power: %s coverage: %v", configuration.Name, err)
			complete = false
			continue
		}
		if received != expected {
			log.Printf("power: %s has %d/%d intervals for %s",
				configuration.Name, received, expected, dayStart.Format(time.DateOnly))
			complete = false
		}
	}
	return complete
}
