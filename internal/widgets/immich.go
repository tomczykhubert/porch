package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// immichDiskWarn is the share of the library's disk past which the figure is marked.
const immichDiskWarn = 90

// immich shows a photo library's size: photos and videos (/api/server/statistics, which needs an
// admin's key) and how full the library's disk is (/api/server/storage).
type immich struct{ url string }

func (w immich) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	var stats struct {
		Photos *float64 `json:"photos"`
		Videos *float64 `json:"videos"`
	}
	var storage struct {
		Used *float64 `json:"diskUsagePercentage"`
	}
	if err := w.get(ctx, client, secrets["api_key"], "/api/server/statistics", &stats); err != nil {
		return nil, err
	}
	if err := w.get(ctx, client, secrets["api_key"], "/api/server/storage", &storage); err != nil {
		return nil, err
	}
	// A field missing from the answer is an error, never a zero shown as if it were true.
	if stats.Photos == nil || stats.Videos == nil || storage.Used == nil {
		return nil, errors.New("immich: the answer lacks photos, videos or disk usage")
	}
	return []Field{
		{Label: "widget.immich.photos", Value: *stats.Photos, Unit: Count},
		{Label: "widget.immich.videos", Value: *stats.Videos, Unit: Count},
		{Label: "widget.immich.disk", Value: *storage.Used, Unit: Percent, Bar: true,
			Warn: *storage.Used >= immichDiskWarn, WarnWords: "widget.immich.disk_warn"},
	}, nil
}

func (immich) Placeholder() []Field {
	return []Field{
		{Label: "widget.immich.photos", Unit: Count},
		{Label: "widget.immich.videos", Unit: Count},
		{Label: "widget.immich.disk", Unit: Percent, Bar: true},
	}
}

// get asks one endpoint and decodes its JSON into into. Errors name the path and the status,
// never the key.
func (w immich) get(ctx context.Context, client *http.Client, key, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(w.url, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("immich %s: %w", path, err)
	}
	req.Header.Set("x-api-key", key)
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("immich %s: %w", path, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("immich %s: %s", path, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(into); err != nil {
		return fmt.Errorf("immich %s: %w", path, err)
	}
	return nil
}
