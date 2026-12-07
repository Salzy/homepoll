package power

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestNextDailyPoll(t *testing.T) {
	for _, testCase := range []struct {
		name string
		now  string
		want string
	}{
		{"should keep an exact noon", "2026-03-28T11:00:00Z", "2026-03-28T11:00:00Z"},
		{"should cross into summer time", "2026-03-28T11:01:00Z", "2026-03-29T10:00:00Z"},
		{"should cross into winter time", "2026-10-24T10:01:00Z", "2026-10-25T11:00:00Z"},
		{"should wait until noon today", "2026-12-07T04:30:00Z", "2026-12-07T11:00:00Z"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, testCase.now)
			if err != nil {
				t.Fatal(err)
			}
			if got := nextDailyPoll(now).UTC().Format(time.RFC3339); got != testCase.want {
				t.Errorf("next poll: got %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestRunSchedule(t *testing.T) {
	t.Run(
		"should retry once on an incomplete day and skip retries on a complete day",
		func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pollContext, cancel := context.WithCancel(t.Context())
				defer cancel()
				var pollTimes []string
				runSchedule(
					pollContext,
					unexpectedCoverageCheck(t),
					func(_ context.Context, now time.Time) bool {
						pollTimes = append(pollTimes, now.In(vienna).Format(time.DateTime))
						if len(pollTimes) == 4 {
							cancel()
						}
						return len(pollTimes) >= 3
					},
				)
				want := []string{
					"2000-01-01 12:00:00", "2000-01-01 16:00:00",
					"2000-01-02 12:00:00", "2000-01-03 12:00:00",
				}
				if !slices.Equal(pollTimes, want) {
					t.Errorf("polls: got %v, want %v", pollTimes, want)
				}
			})
		},
	)

	t.Run("should stop a pending retry on cancellation", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			pollContext, cancel := context.WithCancel(t.Context())
			defer cancel()
			go func() {
				time.Sleep(12 * time.Hour)
				cancel()
			}()
			pollCount := 0
			runSchedule(
				pollContext,
				unexpectedCoverageCheck(t),
				func(context.Context, time.Time) bool {
					pollCount++
					return false
				},
			)
			if pollCount != 1 {
				t.Errorf("poll count: got %d, want 1", pollCount)
			}
		})
	})

	t.Run(
		"should use stored coverage after a restart between noon and the retry",
		func(t *testing.T) {
			for _, complete := range []bool{false, true} {
				synctest.Test(t, func(t *testing.T) {
					time.Sleep(12 * time.Hour)
					pollContext, cancel := context.WithCancel(t.Context())
					defer cancel()
					var coverageChecks, pollTimes []string
					runSchedule(pollContext, func(_ context.Context, now time.Time) bool {
						coverageChecks = append(
							coverageChecks,
							now.In(vienna).Format(time.DateTime),
						)
						return complete
					}, func(_ context.Context, now time.Time) bool {
						pollTimes = append(pollTimes, now.In(vienna).Format(time.DateTime))
						if now.In(vienna).Hour() == dailyPollHour {
							cancel()
						}
						return true
					})
					if !slices.Equal(coverageChecks, []string{"2000-01-01 16:00:00"}) {
						t.Errorf("coverage checks: got %v, want one at 16:00", coverageChecks)
					}
					want := []string{"2000-01-02 12:00:00"}
					if !complete {
						want = []string{"2000-01-01 16:00:00", "2000-01-02 12:00:00"}
					}
					if !slices.Equal(pollTimes, want) {
						t.Errorf("polls: got %v, want %v", pollTimes, want)
					}
				})
			}
		},
	)
}

func unexpectedCoverageCheck(t *testing.T) func(context.Context, time.Time) bool {
	t.Helper()
	return func(context.Context, time.Time) bool {
		t.Error("only a restart between scheduled polls needs a separate coverage check")
		return true
	}
}
