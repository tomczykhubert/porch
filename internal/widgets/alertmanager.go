package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// alertmanager counts an Alertmanager's alerts from one request, so no flag of the API is sent.
// /api/v2/status is never asked: it holds the whole configuration. The same request works through
// Grafana's proxy for an Alertmanager data source, whose path is part of the url.
type alertmanager struct {
	url    string
	filter []string // matchers in Alertmanager's syntax, as the config has them
	shown  []string // names from alertmanagerMenu
}

const alertmanagerPath = "/api/v2/alerts"

// alertmanagerMenu is what each name of the config's fields counts. An alert both silenced and
// inhibited counts in both, as on Alertmanager's own page.
var alertmanagerMenu = map[string]alertmanagerFigure{
	"active":    {label: "widget.alertmanager.active", warn: moreThan(0), counts: func(s alertStatus) bool { return s.active }},
	"silenced":  {label: "widget.alertmanager.silenced", counts: func(s alertStatus) bool { return s.silenced }},
	"inhibited": {label: "widget.alertmanager.inhibited", counts: func(s alertStatus) bool { return s.inhibited }},
}

type alertmanagerFigure struct {
	label  string // i18n key
	warn   threshold
	counts func(alertStatus) bool
}

type alertStatus struct {
	// active: Alertmanager notifies about it, so its state is "active" or "unprocessed". An alert
	// muted by a time interval is still "active".
	active    bool
	silenced  bool
	inhibited bool
}

// Pointers tell a missing field from an empty one. mutedBy is not read: the alerts endpoint leaves
// it empty, and Grafana drops it.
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

func (w alertmanager) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		fields[i] = Field{Label: alertmanagerMenu[name].label, Unit: Count}
	}
	return fields
}

// statuses checks that each alert has everything the figures read. Its errors name no value from
// the answer: it may hold anything.
func (w alertmanager) statuses(ctx context.Context, client *http.Client, secrets map[string]string) ([]alertStatus, error) {
	const where = "GET " + alertmanagerPath + ": "
	var alerts *[]alertmanagerAlert
	query := url.Values{"filter": w.filter} // no filter: no query
	if err := getJSONQuery(ctx, client, w.url, alertmanagerPath, query, alertmanagerHeader(secrets), &alerts); err != nil {
		return nil, err
	}
	if alerts == nil {
		return nil, errors.New(where + "the answer is null, not a list")
	}
	statuses := make([]alertStatus, len(*alerts))
	for i, a := range *alerts {
		s := a.Status
		if s == nil || s.State == nil || s.SilencedBy == nil || s.InhibitedBy == nil {
			return nil, errors.New(where + "an alert lacks its status")
		}
		if *s.State != "active" && *s.State != "unprocessed" && *s.State != "suppressed" {
			return nil, errors.New(where + "an alert's state is none of active, unprocessed, suppressed")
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
// --web.config.file) or no header: the config allows one at most.
func alertmanagerHeader(secrets map[string]string) http.Header {
	if secrets["token"] != "" {
		return http.Header{"Authorization": {"Bearer " + secrets["token"]}}
	}
	return optionalLogin(secrets)
}
