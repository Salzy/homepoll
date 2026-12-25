package netatmo

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestDiscoveryAndTokenRotation(t *testing.T) {
	directory, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	if err := directory.WriteFile(
		"credentials.json",
		[]byte(`{"client_id":"test","client_secret":"secret","refresh_token":"initial"}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	exchanges := 0
	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.Path {
			case "/oauth2/token":
				want := "initial"
				if exchanges > 0 {
					want = "rotated"
				}
				if request.PostFormValue("refresh_token") != want ||
					request.PostFormValue("grant_type") != "refresh_token" ||
					request.PostFormValue("client_secret") != "secret" {
					t.Error("wrong token request")
				}
				exchanges++
				fmt.Fprint(
					writer,
					`{"access_token":"access","refresh_token":"rotated","expires_in":10800}`,
				)
			case "/api/getstationsdata":
				if request.Header.Get("Authorization") != "Bearer access" ||
					request.URL.Query().Get("get_favorites") != "false" {
					t.Error("invalid station request")
				}
				fmt.Fprint(
					writer,
					`{"status":"ok","body":{"devices":[{"_id":"a","type":"NAMain","station_name":"Living","wifi_status":55,
 "dashboard_data":{"time_utc":100,"Temperature":21.5,"CO2":650,"Pressure":1021,"Noise":35,"AbsolutePressure":990},
 "modules":[{"_id":"b","type":"NAModule1","battery_percent":0,"rf_status":62,"dashboard_data":{"time_utc":90,"Temperature":0}},
 {"_id":"c","type":"NAModule4","module_name":"Office","dashboard_data":{"time_utc":99,"Humidity":47}},
 {"_id":"d","type":"NAModule4","reachable":false,"dashboard_data":{"time_utc":89,"Temperature":22}}]}]}}`,
				)
			default:
				t.Error("unexpected request")
			}
		}),
	)
	defer server.Close()
	station := client{directory: directory, base: server.URL}
	for i := range 3 {
		if i == 2 {
			station = client{directory: directory, base: server.URL}
		}
		got, err := station.fetch(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 10 || got[0].Label != "Living" || got[6].Path != "outdoor/temperature" ||
			got[6].Value != 0 ||
			!got[6].Recorded.Equal(time.Unix(90, 0)) ||
			got[9].Label != "Office" ||
			got[9].Value != 47 {
			t.Fatalf("unexpected snapshot: %+v", got)
		}
	}
	if exchanges != 2 {
		t.Fatalf("got %d token exchanges, want two", exchanges)
	}
}

func TestInvalidSnapshot(t *testing.T) {
	for _, payload := range []string{`{"status":"ok","body":{"devices":[]}}`, `{"error":"denied"}`, `invalid`} {
		if _, err := readings([]byte(payload)); err == nil {
			t.Error("accepted invalid snapshot")
		}
	}
}
