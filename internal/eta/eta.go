// Package eta fetches heater values from the ETA boiler REST API.
package eta

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"homepoll/internal/collector"
	"homepoll/internal/db"
)

// Value is a decoded <value> element: Str is the display string, Num the scaled
// body. NumOK is false for unavailable displays or a non-numeric body.
type Value struct {
	Str   string
	Num   float64
	NumOK bool
}

// etaValue mirrors <value>; the body holds the true number, strValue is display only.
type etaValue struct {
	StrValue    string `xml:"strValue,attr"`
	ScaleFactor string `xml:"scaleFactor,attr"`
	Raw         string `xml:",chardata"`
}

// etaResponse mirrors the <eta> root element.
type etaResponse struct {
	Value etaValue `xml:"value"`
}

var client = &http.Client{Timeout: 10 * time.Second}

// Fetcher returns a collector.Fetch for the heater at baseURL, yielding one
// current reading. All polling intervals share a request budget per boiler.
// Unavailable readings leave gaps.
func Fetcher(baseURL string) collector.Fetch {
	// Spread bursts when minute, five-minute, quarter-hour and hourly polls coincide.
	requestSlots := time.Tick(100 * time.Millisecond)
	return func(ctx context.Context, cfg db.Configuration) ([]collector.Reading, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-requestSlots:
		}
		v, err := Fetch(ctx, baseURL, cfg.Path)
		if err != nil {
			return nil, err
		}
		if unavailable(v.Str) {
			return nil, nil
		}
		if cfg.Type == "numeric" {
			if !v.NumOK {
				log.Printf("%s: heater returned no numeric value (%q), skipping", cfg.Name, v.Str)
				return nil, nil
			}
			return []collector.Reading{{Value: strconv.FormatFloat(v.Num, 'f', -1, 64)}}, nil
		}
		return []collector.Reading{{Value: v.Str}}, nil
	}
}

// Fetch reads a single variable from the ETAtouch REST API and decodes it.
func Fetch(ctx context.Context, baseURL, path string) (Value, error) {
	target := baseURL + "/user/var" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return Value{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return Value{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Value{}, fmt.Errorf("eta %s: status %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Value{}, err
	}
	var r etaResponse
	if err := xml.Unmarshal(body, &r); err != nil {
		return Value{}, fmt.Errorf("eta %s: parse: %w", path, err)
	}
	return decode(r.Value), nil
}

func unavailable(display string) bool {
	return display == "xxx" || display == "---"
}

// decode scales the body by scaleFactor (default 1). Unavailable display
// markers take precedence over a stale numeric body.
func decode(v etaValue) Value {
	out := Value{Str: strings.TrimSpace(v.StrValue)}
	if unavailable(out.Str) {
		return out
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v.Raw), 64)
	if err != nil {
		return out
	}
	scale := 1.0
	if s, err := strconv.ParseFloat(strings.TrimSpace(v.ScaleFactor), 64); err == nil && s != 0 {
		scale = s
	}
	out.Num = n / scale
	out.NumOK = true
	return out
}
