package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// alertmanager shows counts of an Alertmanager's alerts: by default the active ones (amber above
// 0) and the silenced ones. One request, /api/v2/alerts, gives every alert that has not resolved,
// with its state; the config's filter goes with it, each matcher as its own filter parameter,
// written as the config has it. Every figure is counted from that one answer, so no flag of the
// API (active, silenced, inhibited, unprocessed) is sent. /api/v2/status, which holds the whole
// configuration, is never asked. The same request works through Grafana's proxy for an
// Alertmanager data source, whose path is part of the url.
type alertmanager struct {
	url    string
	filter []string // matchers in Alertmanager's syntax, as the config has them
	shown  []string // names from alertmanagerMenu
}

const alertmanagerPath = "/api/v2/alerts"

// alertmanagerMenu is what each name of the config's fields counts. The counts are independent: an
// alert both silenced and inhibited counts in both, as the checkboxes of Alertmanager's own page do.
var alertmanagerMenu = map[string]alertmanagerFigure{
	"active":    {label: "widget.alertmanager.active", warn: moreThan(0), counts: func(s alertStatus) bool { return s.active }},
	"silenced":  {label: "widget.alertmanager.silenced", counts: func(s alertStatus) bool { return s.silenced }},
	"inhibited": {label: "widget.alertmanager.inhibited", counts: func(s alertStatus) bool { return s.inhibited }},
}

// alertmanagerFigure is one figure on the menu: the alerts it counts, its label, its threshold.
type alertmanagerFigure struct {
	label  string // i18n key
	warn   threshold
	counts func(alertStatus) bool // whether an alert of this status counts
}

// alertStatus is what the figures read of one alert.
type alertStatus struct {
	// active is true for the alerts Alertmanager notifies about: processed and neither silenced
	// nor inhibited (state "active"), and new ones it has not processed yet ("unprocessed"). An
	// alert muted by a time interval is still "active".
	active    bool
	silenced  bool // a silence matches it
	inhibited bool // another firing alert inhibits it
}

// alertmanagerAlert is the part of an alert in the answer that the widget reads; pointers tell a
// missing field from an empty one. mutedBy is not read: the alerts endpoint leaves it empty, and
// Grafana drops it.
type alertmanagerAlert struct {
	Status *struct {
		State       *string   `json:"state"`
		SilencedBy  *[]string `json:"silencedBy"`
		InhibitedBy *[]string `json:"inhibitedBy"`
	} `json:"status"`
}

func (w alertmanager) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	statuses, err := w.statuses(ctx, client, secrets)
	if err != nil {
		return nil, fmt.Errorf("alertmanager: %w", err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		figure := alertmanagerMenu[name]
		for _, s := range statuses {
			if figure.counts(s) {
				fields[i].Value++
			}
		}
		if figure.warn != nil {
			fields[i].Warn, fields[i].WarnWords = figure.warn(fields[i].Value), needsAttention
		}
	}
	return fields, nil
}

// Placeholder gives the shown figures' labels.
func (w alertmanager) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		fields[i] = Field{Label: alertmanagerMenu[name].label, Unit: Count}
	}
	return fields
}

// statuses asks for the alerts the filter matches and returns their statuses, each checked to
// have everything the figures read. An error names no value from the answer: it may hold anything.
func (w alertmanager) statuses(ctx context.Context, client *http.Client, secrets map[string]string) ([]alertStatus, error) {
	var alerts *[]alertmanagerAlert
	query := url.Values{"filter": w.filter} // no filter: no query
	if err := getJSONQuery(ctx, client, w.url, alertmanagerPath, query, alertmanagerHeader(secrets), &alerts); err != nil {
		return nil, err
	}
	if alerts == nil {
		return nil, errors.New("GET " + alertmanagerPath + ": the answer is null, not a list")
	}
	statuses := make([]alertStatus, len(*alerts))
	for i, a := range *alerts {
		s := a.Status
		if s == nil || s.State == nil || s.SilencedBy == nil || s.InhibitedBy == nil {
			return nil, errors.New("GET " + alertmanagerPath + ": an alert lacks its status")
		}
		if *s.State != "active" && *s.State != "unprocessed" && *s.State != "suppressed" {
			return nil, errors.New("GET " + alertmanagerPath + ": an alert's state is none of active, unprocessed, suppressed")
		}
		statuses[i] = alertStatus{
			active:    *s.State != "suppressed",
			silenced:  len(*s.SilencedBy) > 0,
			inhibited: len(*s.InhibitedBy) > 0,
		}
	}
	return statuses, nil
}

// alertmanagerHeader is a bearer token (Grafana's service account), basic auth (Alertmanager's own
// --web.config.file), or no header at all: the config allows one at most.
func alertmanagerHeader(secrets map[string]string) http.Header {
	switch {
	case secrets["token"] != "":
		return http.Header{"Authorization": {"Bearer " + secrets["token"]}}
	case secrets["username"] != "":
		return basicAuth(secrets["username"], secrets["password"])
	}
	return nil
}
