package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"homepoll/internal/config"
	"homepoll/internal/db"
)

// checkHeaterReading verifies that the collector stored a boiler temperature since startup.
func checkHeaterReading(containerStartTime string) error {
	startedAt, parseError := time.Parse(time.RFC3339Nano, containerStartTime)
	if parseError != nil {
		return fmt.Errorf("parse container start time: %w", parseError)
	}
	database, openError := sql.Open("pgx", config.Load().DSN)
	if openError != nil {
		return fmt.Errorf("open database: %w", openError)
	}
	defer database.Close()

	queryContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	found, queryError := db.New(database).HasBoilerTemperatureSince(queryContext, startedAt)
	if queryError != nil {
		return fmt.Errorf("check for a fresh boiler temperature: %w", queryError)
	}
	if !found {
		return fmt.Errorf("no boiler temperature recorded since %s", containerStartTime)
	}
	return nil
}
