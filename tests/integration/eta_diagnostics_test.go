package integration

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"homepoll/internal/db"
	"homepoll/internal/eta"
)

// Replay the display and raw values captured from the installation. Several
// counters display hours and minutes but store seconds, and a displayed zero
// can be an inactive switch or a valid numeric reading.
func TestDiagnostics(t *testing.T) {
	configurations, err := db.New(openTestDB(t)).ListConfigurations(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	heater := make(map[string]db.Configuration)
	for _, configuration := range configurations {
		if configuration.Module == "HEATER" {
			heater[configuration.Name] = configuration
		}
	}

	file, err := os.Open("testdata/eta_diagnostics.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 9
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	responses := make(map[string]string)
	for _, record := range records[1:] {
		responses["/user/var"+record[1]] = fmt.Sprintf(
			`<eta><value strValue=%q scaleFactor=%q>%s</value></eta>`,
			record[5], record[6], record[7])
	}
	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			response, exists := responses[request.URL.Path]
			if !exists || request.Method != http.MethodGet {
				http.NotFound(writer, request)
				return
			}
			_, _ = writer.Write([]byte(response))
		}),
	)
	defer server.Close()
	fetch := eta.Fetcher(server.URL)
	for _, record := range records[1:] {
		t.Run("should collect "+record[0], func(t *testing.T) {
			configuration := heater[record[0]]
			if configuration.Path != record[1] || configuration.Unit.String != record[2] ||
				strconv.Itoa(
					int(configuration.PollInterval),
				) != record[3] || configuration.Type != record[4] {
				t.Fatalf("unexpected configuration: %+v", configuration)
			}
			readings, err := fetch(t.Context(), configuration)
			if err != nil || len(readings) != 1 || readings[0].Value != record[8] {
				t.Fatalf("expected %s, got %v, error %v", record[8], readings, err)
			}
		})
	}
}
