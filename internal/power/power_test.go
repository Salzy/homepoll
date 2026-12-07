package power

import (
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRecordTime(t *testing.T) {
	got, err := recordTime("21.06.2026", "00:15:00", "+2")
	if err != nil {
		t.Fatalf("recordTime: %v", err)
	}
	// 00:15 at +02:00 is 22:15 on the previous day in UTC.
	want := time.Date(2026, 6, 20, 22, 15, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("recordTime = %v, want %v", got.UTC(), want)
	}
}

func TestWindow(t *testing.T) {
	// 23:30 UTC on 2026-06-21 is already 2026-06-22 in Vienna.
	from, to := window(time.Date(2026, 6, 21, 23, 30, 0, 0, time.UTC))
	if from != "2026-06-15" || to != "2026-06-21" {
		t.Errorf("window = %s..%s, want 2026-06-15..2026-06-21", from, to)
	}
}

func TestFetch(t *testing.T) {
	const responseBody = `[
	  {
	    "Datum":"21.06.2026","Uhrzeit":"00:00:00","UTC":"+2","Wert":"0",
	    "Qualität_Beschreibung":"Wert ist nicht vorhanden"
	  },
	  {
	    "Datum":"21.06.2026","Uhrzeit":"00:00:00","UTC":"+2","Wert":"0,086",
	    "Qualität_Beschreibung":"Wert ist gültig (L1)","Einheit":"kWh"
	  },
	  {
	    "Datum":"21.06.2026","Uhrzeit":"00:15:00","UTC":"+2","Wert":"0,000",
	    "Qualität_Beschreibung":"Wert ist gültig (L1)"
	  },
	  {
	    "Datum":"21.06.2026","Uhrzeit":"00:30:00","UTC":"+2","Wert":"0",
	    "Qualität_Beschreibung":"Wert ist nicht vorhanden"
	  }
	]`
	var gotAuth, gotMethod, gotPath string
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotMethod, gotPath = r.Header.Get("Authorization"), r.Method, r.URL.Path
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusCreated) // API returns 201, not 200
		if _, err := w.Write([]byte(responseBody)); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer srv.Close()

	readings, err := Fetch(
		context.Background(), srv.URL, "tok", "10745740", "AT00ZP", "2026-06-14", "2026-06-21",
	)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/api/v1/profile" {
		t.Errorf("path = %q, want /api/v1/profile", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	want := map[string]string{
		"GPNR":   "10745740",
		"ZP":     "AT00ZP",
		"AB":     "2026-06-14",
		"BIS":    "2026-06-21",
		"FORMAT": "json",
	}
	for k, v := range want {
		if gotBody[k] != v {
			t.Errorf("request body[%q] = %q, want %q", k, gotBody[k], v)
		}
	}

	if len(readings) != 2 {
		t.Fatalf("got %d readings, want 2", len(readings))
	}
	if readings[0].Value != "0.086" {
		t.Errorf(
			"readings[0].Value = %q, want %q (comma decimal normalized)",
			readings[0].Value,
			"0.086",
		)
	}
	if u := readings[1].RecordedAt.UTC(); !u.Equal(time.Date(2026, 6, 20, 22, 15, 0, 0, time.UTC)) {
		t.Errorf("readings[1].RecordedAt = %v, want 2026-06-20T22:15:00Z", u)
	}
	if readings[1].Value != "0.000" {
		t.Errorf("readings[1].Value = %q, want the valid zero", readings[1].Value)
	}
}

func TestReadings(t *testing.T) {
	t.Run("should skip a full day of unavailable intervals", func(t *testing.T) {
		records := make([]profileRecord, 96)
		for index := range records {
			records[index] = profileRecord{Wert: "0", Quality: unavailableQuality}
		}
		if result := readings(records); len(result) != 0 {
			t.Fatalf("readings = %d readings, want none", len(result))
		}
	})
	t.Run("should retry a zero-only local day until consumption is available", func(t *testing.T) {
		const validQuality = "Wert ist gültig (L1)"
		records := []profileRecord{
			{Datum: "21.06.2026", Uhrzeit: "23:45:00", UTC: "+2", Wert: "0,150",
				Quality: validQuality},
		}
		midnight := time.Date(2026, 6, 22, 0, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
		for interval := range 96 {
			records = append(records, profileRecord{
				Datum: "22.06.2026",
				Uhrzeit: midnight.Add(time.Duration(interval) * 15 * time.Minute).
					Format(time.TimeOnly),
				UTC:     "+2",
				Wert:    "0,000",
				Quality: validQuality,
			})
		}

		initial := readings(records)
		if len(initial) != 1 || initial[0].Value != "0.150" {
			t.Fatalf("initial readings = %+v, want only the previous day", initial)
		}

		records[2].Wert = "0,125"
		retried := readings(records)
		if len(retried) != len(records) {
			t.Fatalf("retried readings = %d, want %d", len(retried), len(records))
		}
		if !retried[1].RecordedAt.Equal(midnight) || retried[1].Value != "0.000" ||
			retried[2].Value != "0.125" {
			t.Errorf(
				"retried midnight readings = %+v, want both zero and nonzero intervals",
				retried[1:3],
			)
		}
	})
	t.Run("should deduplicate intervals while preserving the repeated Vienna hour",
		func(t *testing.T) {
			records := []profileRecord{
				{Datum: "25.10.2026", Uhrzeit: "02:00:00", UTC: "+2", Wert: "0,1"},
				{Datum: "25.10.2026", Uhrzeit: "02:00:00", UTC: "+2", Wert: "0,2"},
				{Datum: "25.10.2026", Uhrzeit: "02:00:00", UTC: "+1", Wert: "0,3"},
			}
			result := readings(records)
			if len(result) != 2 {
				t.Fatalf("readings = %d, want two", len(result))
			}
			if result[0].Value != "0.1" || result[1].Value != "0.3" ||
				result[1].RecordedAt.Sub(result[0].RecordedAt) != time.Hour {
				t.Errorf("readings = %+v, want first values from both Vienna offsets", result)
			}
		},
	)
	t.Run(
		"should use the valid duplicate even when invalid readings arrive first",
		func(t *testing.T) {
			records := []profileRecord{
				{Datum: "07.12.2026", Uhrzeit: "00:00:00", UTC: "+1", Wert: "NaN"},
				{Datum: "07.12.2026", Uhrzeit: "00:00:00", UTC: "+1", Wert: "inf"},
				{Datum: "07.12.2026", Uhrzeit: "00:00:00", UTC: "+1", Wert: "invalid"},
				{Datum: "invalid", Uhrzeit: "00:00:00", UTC: "+1", Wert: "0,9"},
				{Datum: "07.12.2026", Uhrzeit: "00:00:00", UTC: "+1", Wert: "0,125"},
				{Datum: "07.12.2026", Uhrzeit: "00:15:00", UTC: "+1", Wert: "-inf"},
				{Datum: "07.12.2026", Uhrzeit: "00:30:00", UTC: "+1", Wert: "0"},
			}
			result := readings(records)
			if len(result) != 2 || result[0].Value != "0.125" || result[1].Value != "0" {
				t.Fatalf("readings = %+v, want only the two valid readings", result)
			}
		},
	)
}

func TestFetchStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := Fetch(
		context.Background(), srv.URL, "tok", "10745740", "AT00ZP", "2026-06-21", "2026-06-21",
	)
	if err == nil {
		t.Error("Fetch: expected error on 401 status, got nil")
	}
}
