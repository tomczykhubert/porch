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

// adguard shows an AdGuard Home's statistics over the period it keeps them for (a day, or 7, 30 or
// 90 days, set in AdGuard): DNS queries, the share it blocked, and the average time it took. One
// request, /control/stats, gives all of it. Credentials are sent only when the config has them:
// AdGuard behind an SSO proxy usually has its own login off.
type adguard struct{ url string }

// adguardStats is the part of /control/stats the widget reads; pointers tell a missing field from
// a zero.
type adguardStats struct {
	TimeUnits  *string   `json:"time_units"` // "hours" or "days": the unit of the series below
	DNSQueries []float64 `json:"dns_queries"`
	Queries    *float64  `json:"num_dns_queries"`
	Blocked    *float64  `json:"num_blocked_filtering"`
	AvgSeconds *float64  `json:"avg_processing_time"`
}

func (w adguard) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	stats, err := w.stats(ctx, client, secrets)
	if err != nil {
		return nil, err
	}
	label, err := adguardPeriodLabel(*stats.TimeUnits)
	if err != nil {
		return nil, err
	}
	blocked := 0.0
	if *stats.Queries > 0 {
		blocked = *stats.Blocked / *stats.Queries * 100
	}
	return []Field{
		{Label: label, LabelArg: strconv.Itoa(len(stats.DNSQueries)), Value: *stats.Queries, Unit: Count},
		{Label: "widget.adguard.blocked", Value: blocked, Unit: Percent, Bar: true},
		{Label: "widget.adguard.time", Value: *stats.AvgSeconds * 1000, Unit: Ms},
	}, nil
}

func (adguard) Placeholder() []Field {
	return []Field{
		{Label: "widget.adguard.queries_hours", LabelArg: "24", Unit: Count},
		{Label: "widget.adguard.blocked", Unit: Percent, Bar: true},
		{Label: "widget.adguard.time", Unit: Ms},
	}
}

// stats asks AdGuard for its statistics. Errors name the status, never the credentials.
func (w adguard) stats(ctx context.Context, client *http.Client, secrets map[string]string) (adguardStats, error) {
	var stats adguardStats
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(w.url, "/")+"/control/stats", nil)
	if err != nil {
		return stats, fmt.Errorf("adguard: %w", err)
	}
	if secrets["username"] != "" {
		req.SetBasicAuth(secrets["username"], secrets["password"])
	}
	res, err := client.Do(req)
	if err != nil {
		return stats, fmt.Errorf("adguard: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return stats, fmt.Errorf("adguard: %s", res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(&stats); err != nil {
		return stats, fmt.Errorf("adguard: %w", err)
	}
	if stats.TimeUnits == nil || stats.Queries == nil || stats.Blocked == nil || stats.AvgSeconds == nil {
		return stats, errors.New("adguard: the answer lacks its counts or its period")
	}
	return stats, nil
}

// adguardPeriodLabel is the queries' label for the unit of AdGuard's period: the period's length
// goes in its {n}.
func adguardPeriodLabel(unit string) (string, error) {
	switch unit {
	case "hours":
		return "widget.adguard.queries_hours", nil
	case "days":
		return "widget.adguard.queries_days", nil
	}
	return "", fmt.Errorf("adguard: unknown period unit %q", unit)
}
