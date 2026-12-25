package db

import (
	"context"
	"encoding/json/v2"
	"time"
)

// StationReading identifies a series independently of its editable room label.
type StationReading struct {
	Name     string
	Label    string
	Path     string
	Unit     string
	Recorded time.Time
	Value    float64
}

// StoreStationReadings registers new sensors and records one snapshot atomically.
func (queries *Queries) StoreStationReadings(ctx context.Context, readings []StationReading) error {
	if len(readings) == 0 {
		return nil
	}
	data, err := json.Marshal(readings)
	if err != nil {
		return err
	}
	_, err = queries.db.ExecContext(ctx, `
WITH snapshot AS (
 SELECT * FROM jsonb_to_recordset($1::jsonb) AS r(
   "Name" text, "Label" text, "Path" text, "Unit" text, "Recorded" timestamptz, "Value" float8)
), discovered AS (
 INSERT INTO configuration (module,name,description,path,unit,type,poll_interval)
 SELECT 'NETATMO', s."Name", s."Label", s."Path", s."Unit", 'numeric', 300
 FROM snapshot s
 LEFT JOIN configuration c ON c.module='NETATMO' AND c.name=s."Name"
 WHERE c.id IS NULL OR c.description IS DISTINCT FROM s."Label"
 ON CONFLICT (module,name) DO UPDATE SET description=excluded.description
 RETURNING id,name
)
INSERT INTO metric(configuration_id, recorded_at, value_num)
SELECT coalesce(d.id,c.id), s."Recorded", s."Value"
FROM snapshot s
LEFT JOIN discovered d ON d.name=s."Name"
LEFT JOIN configuration c ON c.module='NETATMO' AND c.name=s."Name"
ON CONFLICT DO NOTHING`, data)
	return err
}
