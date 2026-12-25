// Package netatmo polls the weather station and its paired modules.
package netatmo

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"homepoll/internal/db"
)

type device struct {
	ID        string   `json:"_id"`
	Type      string   `json:"type"`
	Name      string   `json:"module_name"`
	Station   string   `json:"station_name"`
	Reachable *bool    `json:"reachable"`
	Battery   *float64 `json:"battery_percent"`
	Radio     *float64 `json:"rf_status"`
	Wireless  *float64 `json:"wifi_status"`
	Modules   []device `json:"modules"`
	Data      struct {
		Timestamp        int64    `json:"time_utc"`
		Temperature      *float64 `json:"Temperature"`
		Humidity         *float64 `json:"Humidity"`
		CarbonDioxide    *float64 `json:"CO2"`
		Noise            *float64 `json:"Noise"`
		Pressure         *float64 `json:"Pressure"`
		AbsolutePressure *float64 `json:"AbsolutePressure"`
	} `json:"dashboard_data"`
}

func readings(data []byte) ([]db.StationReading, error) {
	var response struct {
		Status string `json:"status"`
		Body   struct {
			Devices []device `json:"devices"`
		} `json:"body"`
	}
	if json.Unmarshal(data, &response) != nil || response.Status != "ok" ||
		len(response.Body.Devices) == 0 {
		return nil, errors.New("invalid or empty station response")
	}
	var result []db.StationReading
	for i := range response.Body.Devices {
		station := &response.Body.Devices[i]
		if station.Reachable != nil && !*station.Reachable {
			continue
		}
		result = station.appendReadings(result)
		for j := range station.Modules {
			result = station.Modules[j].appendReadings(result)
		}
	}
	return result, nil
}

func (sensor *device) appendReadings(result []db.StationReading) []db.StationReading {
	if sensor.ID == "" || sensor.Data.Timestamp <= 0 ||
		(sensor.Reachable != nil && !*sensor.Reachable) {
		return result
	}
	location := "indoor"
	switch sensor.Type {
	case "NAMain", "NAModule4":
	case "NAModule1":
		location = "outdoor"
	default:
		return result
	}
	identifier := fmt.Sprintf("%x", sha256.Sum256([]byte(sensor.ID)))[:12]
	label := sensor.Name
	if label == "" {
		label = sensor.Station
	}
	if label == "" {
		label = location + " " + identifier
	}
	add := func(name, unit string, value *float64) {
		if value != nil {
			result = append(
				result,
				db.StationReading{
					Name:     location + "_" + name + "_" + identifier,
					Label:    label,
					Path:     location + "/" + name,
					Unit:     unit,
					Recorded: time.Unix(sensor.Data.Timestamp, 0).UTC(),
					Value:    *value,
				},
			)
		}
	}
	add("temperature", "C", sensor.Data.Temperature)
	add("humidity", "%", sensor.Data.Humidity)
	add("co2", "ppm", sensor.Data.CarbonDioxide)
	add("noise", "dB", sensor.Data.Noise)
	add("pressure", "hPa", sensor.Data.Pressure)
	add("absolute_pressure", "hPa", sensor.Data.AbsolutePressure)
	add("battery", "%", sensor.Battery)
	add("radio_status", "", sensor.Radio)
	add("wifi_status", "", sensor.Wireless)
	return result
}
