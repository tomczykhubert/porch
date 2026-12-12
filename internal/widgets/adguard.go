package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// adguard shows an AdGuard Home's statistics over the period it keeps them for, set in AdGuard (a
// day, 7, 30 or 90 days, or a custom number of hours): DNS queries, the share it blocked, and the
// average time it took. /control/stats gives the figures, /control/stats/config the period.
// Credentials are sent only when the config has them: AdGuard behind an SSO proxy usually has its
// own login off.
type adguard struct{ url string }

// adguardStats is the part of /control/stats the widget reads; pointers tell a missing field from
// a zero.
type adguardStats struct {
	Queries    *float64 `json:"num_dns_queries"`
	Blocked    *float64 `json:"num_blocked_filtering"`
	AvgSeconds *float64 `json:"avg_processing_time"`
}

// adguardStatsConfig is the part of /control/stats/config the widget reads.
type adguardStatsConfig struct {
	IntervalMs *int64 `json:"interval"` // how long AdGuard keeps its statistics
}

func (w adguard) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	var stats adguardStats
	if err := w.get(ctx, client, secrets, "/control/stats", &stats); err != nil {
		return nil, err
	}
	if stats.Queries == nil || stats.Blocked == nil || stats.AvgSeconds == nil {
		return nil, errors.New("adguard: the statistics lack their counts")
	}
	var statsConfig adguardStatsConfig
	if err := w.get(ctx, client, secrets, "/control/stats/config", &statsConfig); err != nil {
		return nil, err
	}
	if statsConfig.IntervalMs == nil || *statsConfig.IntervalMs < hourMs {
		return nil, errors.New("adguard: the statistics' period is missing or under an hour")
	}
	label, arg := adguardPeriod(*statsConfig.IntervalMs)
	blocked := 0.0
	if *stats.Queries > 0 {
		blocked = *stats.Blocked / *stats.Queries * 100
	}
	return []Field{
		{Label: label, LabelArg: arg, Value: *stats.Queries, Unit: Count},
		{Label: "widget.adguard.blocked", Value: blocked, Unit: Percent, Bar: true},
		{Label: "widget.adguard.time", Value: *stats.AvgSeconds * 1000, Unit: Ms},
	}, nil
}

// Placeholder names no period: it is unknown until the first fetch.
func (adguard) Placeholder() []Field {
	return []Field{
		{Label: "widget.adguard.queries", Unit: Count},
		{Label: "widget.adguard.blocked", Unit: Percent, Bar: true},
		{Label: "widget.adguard.time", Unit: Ms},
	}
}

// get asks AdGuard for path and decodes the answer into out. Errors name the status, never the
// credentials.
func (w adguard) get(ctx context.Context, client *http.Client, secrets map[string]string, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(w.url, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("adguard: %w", err)
	}
	if secrets["username"] != "" {
		req.SetBasicAuth(secrets["username"], secrets["password"])
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("adguard: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("adguard %s: %s", path, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("adguard %s: %w", path, err)
	}
	return nil
}

const hourMs = 3_600_000

// adguardPeriod is the queries' label and its {n} for a period: whole days past one day read as
// days ("7 days"), anything else as hours ("24 h", a custom "36 h").
func adguardPeriod(intervalMs int64) (label, arg string) {
	hours := intervalMs / hourMs
	if hours > 24 && hours%24 == 0 {
		return "widget.adguard.queries_days", strconv.FormatInt(hours/24, 10)
	}
	return "widget.adguard.queries_hours", strconv.FormatInt(hours, 10)
}
