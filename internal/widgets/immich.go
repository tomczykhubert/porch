package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
	header := http.Header{"X-Api-Key": {secrets["api_key"]}}
	if err := getJSON(ctx, client, w.url, "/api/server/statistics", header, &stats); err != nil {
		return nil, fmt.Errorf("immich: %w", err)
	}
	if err := getJSON(ctx, client, w.url, "/api/server/storage", header, &storage); err != nil {
		return nil, fmt.Errorf("immich: %w", err)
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
