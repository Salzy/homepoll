package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"homepoll/internal/db"
	"homepoll/internal/eta"
	"homepoll/internal/mock"
)

// ETA can display hours and minutes while reporting seconds.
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

	records, err := mock.DiagnosticSamples()
	if err != nil {
		t.Fatal(err)
	}
	responses := make(map[string]string)
	for _, record := range records {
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
	for _, record := range records {
		t.Run("should collect "+record[0], func(t *testing.T) {
			configuration := heater[record[0]]
			interval := strconv.Itoa(int(configuration.PollInterval))
			if configuration.Path != record[1] || configuration.Unit.String != record[2] ||
				interval != record[3] || configuration.Type != record[4] {
				t.Fatalf("unexpected configuration: %+v", configuration)
			}
			value, err := eta.Fetch(t.Context(), server.URL, configuration.Path)
			if err != nil {
				t.Fatal(err)
			}
			got := value.Str
			if configuration.Type == "numeric" {
				if !value.NumOK {
					t.Fatalf("missing numeric value for %s", configuration.Name)
				}
				got = strconv.FormatFloat(value.Num, 'f', -1, 64)
			}
			if got != record[8] {
				t.Fatalf("expected %s, got %s", record[8], got)
			}
		})
	}
}
