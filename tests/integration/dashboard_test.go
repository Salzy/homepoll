package integration

import (
	"encoding/json/v2"
	"os"
	"testing"
)

// dashboardPanelQuery reads the query for a panel with one target in the named dashboard.
func dashboardPanelQuery(t *testing.T, dashboardName string, panelIdentifier int) string {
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
				RawSQL string `json:"rawSql"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if operationError := json.Unmarshal(contents, &dashboard); operationError != nil {
		t.Fatalf("parse %s dashboard: %v", dashboardName, operationError)
	}
	for _, panel := range dashboard.Panels {
		if panel.ID == panelIdentifier && len(panel.Targets) == 1 && panel.Targets[0].RawSQL != "" {
			return panel.Targets[0].RawSQL
		}
	}
	t.Fatalf("%s dashboard query for panel %d is missing", dashboardName, panelIdentifier)
	return ""
}
