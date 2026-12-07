package integration

import (
	"encoding/json/v2"
	"os"
	"testing"
)

// dashboardPanelQuery reads a query by its target reference in the named dashboard panel.
func dashboardPanelQuery(
	t *testing.T, dashboardName string, panelIdentifier int, targetReference string,
) string {
	t.Helper()
	contents, operationError := os.ReadFile(
		"../../grafana/dashboards/homepoll-" + dashboardName + ".json",
	)
	if operationError != nil {
		t.Fatalf("read %s dashboard: %v", dashboardName, operationError)
	}
	var dashboard struct {
		Panels []struct {
			ID      int `json:"id"`
			Targets []struct {
				Reference string `json:"refId"`
				RawSQL    string `json:"rawSql"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if operationError := json.Unmarshal(contents, &dashboard); operationError != nil {
		t.Fatalf("parse %s dashboard: %v", dashboardName, operationError)
	}
	for _, panel := range dashboard.Panels {
		if panel.ID != panelIdentifier {
			continue
		}
		for _, target := range panel.Targets {
			if target.Reference == targetReference && target.RawSQL != "" {
				return target.RawSQL
			}
		}
	}
	t.Fatalf("%s dashboard query %s for panel %d is missing",
		dashboardName, targetReference, panelIdentifier)
	return ""
}
