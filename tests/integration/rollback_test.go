package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"homepoll/internal/db"
)

func TestCollectorRollback(t *testing.T) {
	previousBinary := os.Getenv("PREVIOUS_COLLECTOR_BINARY")
	candidateBinary := os.Getenv("CANDIDATE_COLLECTOR_BINARY")
	if previousBinary == "" && candidateBinary == "" {
		t.Skip("rollback test requires the previous and candidate collector binaries")
	}
	if previousBinary == "" || candidateBinary == "" {
		t.Fatal("set both PREVIOUS_COLLECTOR_BINARY and CANDIDATE_COLLECTOR_BINARY")
	}

	database, environment := rollbackDatabase(t)
	var heaterUnavailable atomic.Bool
	boilerRequests := make(chan struct{}, 1)
	externalSystems := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.Path {
			case "/api/v1/profile":
				_, _ = io.WriteString(writer, "[]")
			case "/user/var/264/10891/0/0/12161":
				defer func() {
					select {
					case boilerRequests <- struct{}{}:
					default:
					}
				}()
				if heaterUnavailable.Load() {
					http.Error(writer, "unavailable", http.StatusServiceUnavailable)
					return
				}
				fallthrough
			default:
				_, _ = io.WriteString(
					writer,
					`<eta><value scaleFactor="1" strValue="52">52</value></eta>`,
				)
			}
		}),
	)
	t.Cleanup(externalSystems.Close)
	heaterHost, heaterPort, err := net.SplitHostPort(externalSystems.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	environment = append(environment,
		"DRY_RUN=false", "MCP_ADDR=",
		"ETA_HOST="+heaterHost, "ETA_PORT="+heaterPort,
		"POWER_HOST="+externalSystems.URL, "POWER_TOKEN=test", "POWER_GPNR=test", "POWER_ZP=test",
	)

	if !t.Run("should write a reading before the rollout", func(t *testing.T) {
		pollContext, startedAt := startCollector(t, previousBinary, environment, boilerRequests)
		waitForBoilerReading(pollContext, t, database, startedAt)
	}) {
		return
	}
	heaterUnavailable.Store(true)
	if !t.Run(
		"should reject the candidate after it has started collecting on the migrated database",
		func(t *testing.T) {
			pollContext, startedAt := startCollector(
				t,
				candidateBinary,
				environment,
				boilerRequests,
			)
			readiness := exec.CommandContext(pollContext, candidateBinary,
				"check-heater-reading", startedAt.UTC().Format(time.RFC3339Nano))
			readiness.Env = environment
			output, err := readiness.CombinedOutput()
			if err == nil ||
				!strings.Contains(string(output), "no boiler temperature recorded since") {
				t.Fatalf("expected the candidate readiness probe to fail, got %v\n%s", err, output)
			}
		},
	) {
		return
	}
	heaterUnavailable.Store(false)
	t.Run(
		"should write a fresh reading after restoring the previous collector",
		func(t *testing.T) {
			pollContext, startedAt := startCollector(t, previousBinary, environment, boilerRequests)
			waitForBoilerReading(pollContext, t, database, startedAt)
		},
	)
}

// rollbackDatabase creates a separate schema so the previous binary starts without newer migrations.
func rollbackDatabase(t *testing.T) (database *sql.DB, environment []string) {
	t.Helper()
	base := openTestDB(t)
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = defaultDSN
	}
	configuration, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	sslMode := parsedURL.Query().Get("sslmode")
	if sslMode == "" {
		sslMode = "prefer"
	}
	schema := "rollback_" + strings.ToLower(rand.Text())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := base.ExecContext(t.Context(), "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create rollback schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupContext, cancel := context.WithTimeout(
			context.WithoutCancel(t.Context()),
			5*time.Second,
		)
		defer cancel()
		if _, err := base.ExecContext(
			cleanupContext,
			"DROP SCHEMA "+identifier+" CASCADE",
		); err != nil {
			t.Errorf("drop rollback schema: %v", err)
		}
	})

	configuration.RuntimeParams["search_path"] = schema
	database = stdlib.OpenDB(*configuration)
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	return database, append(os.Environ(),
		"POSTGRES_HOST="+configuration.Host, "POSTGRES_PORT="+strconv.Itoa(int(configuration.Port)),
		"POSTGRES_USER="+configuration.User, "POSTGRES_PASSWORD="+configuration.Password,
		"POSTGRES_DB="+configuration.Database, "POSTGRES_SSLMODE="+sslMode,
		"PGOPTIONS=-c search_path="+schema,
	)
}

// startCollector waits for a boiler request, which the collector makes after applying migrations.
func startCollector(
	t *testing.T, binary string, environment []string, boilerRequests <-chan struct{},
) (context.Context, time.Time) {
	t.Helper()
	pollContext, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	var output bytes.Buffer
	command := exec.CommandContext(pollContext, binary)
	command.Env = environment
	command.Stdout, command.Stderr = &output, &output
	command.Cancel = func() error { return command.Process.Signal(os.Interrupt) }
	command.WaitDelay = 2 * time.Second
	startedAt := time.Now()
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	var exitError error
	go func() {
		exitError = command.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		cancel()
		<-exited
		if exitError != nil && !errors.Is(exitError, context.Canceled) {
			t.Errorf("collector exited: %v\n%s", exitError, output.String())
		} else if t.Failed() {
			t.Log(output.String())
		}
	})
	select {
	case <-boilerRequests:
		return pollContext, startedAt
	case <-exited:
		t.Fatal("collector exited before requesting a boiler reading")
	case <-pollContext.Done():
		t.Fatal("collector did not request a boiler reading")
	}
	return pollContext, startedAt
}

func waitForBoilerReading(
	pollContext context.Context,
	t *testing.T,
	database *sql.DB,
	startedAt time.Time,
) {
	t.Helper()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		found, err := db.New(database).HasBoilerTemperatureSince(pollContext, startedAt)
		if err != nil {
			t.Fatalf("check boiler reading: %v", err)
		}
		if found {
			return
		}
		select {
		case <-pollContext.Done():
			t.Fatal("collector did not write a boiler reading")
		case <-ticker.C:
		}
	}
}
