package netatmo

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"homepoll/internal/db"
)

type credentials struct {
	ClientID string `json:"client_id"`
	Secret   string `json:"client_secret"`
	Refresh  string `json:"refresh_token"`
}

type client struct {
	directory *os.Root
	base      string
	access    string
	expires   time.Time
}

var transport = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Run polls immediately and every five minutes until cancellation.
func Run(ctx context.Context, queries *db.Queries, directory string) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		log.Printf("Netatmo: %v", err)
		return
	}
	defer root.Close()
	station := client{directory: root, base: "https://api.netatmo.com"}
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		snapshot, err := station.fetch(ctx)
		if err == nil {
			err = queries.StoreStationReadings(ctx, snapshot)
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("Netatmo: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (station *client) fetch(ctx context.Context) ([]db.StationReading, error) {
	if !time.Now().Before(station.expires) {
		if err := station.refresh(ctx); err != nil {
			return nil, err
		}
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		station.base+"/api/getstationsdata?get_favorites=false",
		http.NoBody,
	)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+station.access)
	response, err := transport.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		station.expires = time.Time{}
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("station returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return readings(data)
}

func (station *client) refresh(ctx context.Context) error {
	const filename = "credentials.json"
	data, err := station.directory.ReadFile(filename)
	if err != nil {
		return err
	}
	var keys credentials
	if json.Unmarshal(data, &keys) != nil || keys.ClientID == "" || keys.Secret == "" ||
		keys.Refresh == "" {
		return errors.New("invalid Netatmo credentials.json")
	}
	// Check write access before exchanging a single-use refresh token.
	pending := rand.Text() + ".tmp"
	file, err := station.directory.OpenFile(pending, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = station.directory.Remove(pending) }()
	defer file.Close()
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {keys.ClientID},
		"client_secret": {keys.Secret},
		"refresh_token": {keys.Refresh},
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		station.base+"/oauth2/token",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := transport.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("token exchange returned HTTP %d", response.StatusCode)
	}
	var token struct {
		Access   string `json:"access_token"`
		Refresh  string `json:"refresh_token"`
		Lifetime int    `json:"expires_in"`
	}
	if json.UnmarshalRead(io.LimitReader(response.Body, 65536), &token) != nil ||
		token.Access == "" ||
		token.Lifetime <= 0 {
		return errors.New("invalid token response")
	}
	if token.Refresh != "" && token.Refresh != keys.Refresh {
		keys.Refresh = token.Refresh
		if err := json.MarshalWrite(file, keys); err != nil {
			return err
		}
		if err := file.Sync(); err != nil {
			return err
		}
		if err := station.directory.Rename(pending, filename); err != nil {
			return err
		}
	}
	station.access = token.Access
	station.expires = time.Now().Add(time.Duration(token.Lifetime)*time.Second - time.Minute)
	return nil
}
