package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// backrest shows a Backrest's backup plans from one answer, its dashboard's summaries, which
// Connect RPC gives only to a POST. The plans are read, never the repositories: every backup
// belongs to one of each, so reading both would count it twice. When a plan is overdue is
// Backrest's own judgement. GetConfig is never asked: it holds the whole configuration.
type backrest struct {
	url   string
	shown []string // names from backrestMenu
}

const backrestPath = "/v1.Backrest/GetSummaryDashboard"

// backrestMenu is what each name of the config's fields shows.
var backrestMenu = map[string]backrestFigure{
	"overdue":     {label: "widget.backrest.overdue", unit: Count},
	"last_backup": {label: "widget.backrest.last_backup", unit: Age},
	"failing":     {label: "widget.backrest.failing", unit: Count},
	"failed":      {label: "widget.backrest.failed", unit: Count},
	"added":       {label: "widget.backrest.added", unit: Bytes},
}

type backrestFigure struct {
	label string // i18n key
	unit  Unit
}

// backrestStatuses are the statuses of Backrest's operations, as its answers name them.
var backrestStatuses = []string{
	"STATUS_UNKNOWN", "STATUS_PENDING", "STATUS_INPROGRESS", "STATUS_SUCCESS", "STATUS_WARNING",
	"STATUS_ERROR", "STATUS_SYSTEM_CANCELLED", "STATUS_USER_CANCELLED",
}

// backrestSummary is the part of a plan's summary the widget reads. Protobuf's JSON writes a 64-bit
// number as a string and leaves out every zero, so a missing count is 0.
type backrestSummary struct {
	BackupsFailed30days  string `json:"backupsFailed30days"`
	BytesAddedLast30days string `json:"bytesAddedLast30days"`
	RecentBackups        struct {
		TimestampMs []string `json:"timestampMs"` // when each began, newest first
		Status      []string `json:"status"`
	} `json:"recentBackups"`
	// One bucket per day, oldest first, the last one today; from Backrest 1.14, always with today.
	HistoryLast30days []struct {
		Overdue bool `json:"overdue"`
	} `json:"historyLast30days"`
}

type backrestTotals struct {
	overdue       int       // plans Backrest marks overdue today
	newest        time.Time // the newest successful backup of any plan; zero if none
	newestOverdue bool      // whether Backrest marks that backup's plan overdue
	failing       int       // plans whose last finished backup failed
	failed        int64     // backups failed in the last 30 days
	added         int64     // bytes the backups added in the last 30 days
}

type backrestPlan struct {
	overdue  bool      // Backrest marks today overdue for it
	newestOK time.Time // its newest successful backup among the recent ones; zero if none
	failing  bool      // its last finished backup failed
	failed   int64
	added    int64
}

func (w backrest) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	t, err := w.totals(ctx, client, secrets)
	if err != nil {
		return nil, fmt.Errorf("backrest: %w", err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		f := &fields[i]
		// last_backup warns when even the newest backup is late by Backrest's measure. failed never
		// warns: good backups may already follow a failure, and failing is the figure to act on.
		switch name {
		case "overdue":
			f.Value, f.Warn, f.WarnWords = float64(t.overdue), t.overdue > 0, needsAttention
		case "last_backup":
			f.At, f.Warn, f.WarnWords = t.newest, t.newestOverdue, needsAttention
		case "failing":
			f.Value, f.Warn, f.WarnWords = float64(t.failing), t.failing > 0, needsAttention
		case "failed":
			f.Value = float64(t.failed)
		case "added":
			f.Value = float64(t.added)
		}
	}
	return fields, nil
}

func (w backrest) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		f := backrestMenu[name]
		fields[i] = Field{Label: f.label, Unit: f.unit}
	}
	return fields
}

// totals adds up the plans' summaries. No plans, a plan without the day history a shown figure
// reads, and no successful backup for last_backup are errors, never a reassuring 0. Its errors name
// no value from the answer.
func (w backrest) totals(ctx context.Context, client *http.Client, secrets map[string]string) (backrestTotals, error) {
	const where = "POST " + backrestPath + ": "
	var answer struct {
		PlanSummaries []backrestSummary `json:"planSummaries"`
	}
	if err := postJSON(ctx, client, w.url, backrestPath, `{}`, optionalLogin(secrets), &answer); err != nil {
		return backrestTotals{}, err
	}
	if len(answer.PlanSummaries) == 0 {
		return backrestTotals{}, errors.New(where + "Backrest lists no plans")
	}
	needsHistory := slices.Contains(w.shown, "overdue") || slices.Contains(w.shown, "last_backup")
	var t backrestTotals
	for _, s := range answer.PlanSummaries {
		if needsHistory && len(s.HistoryLast30days) == 0 {
			return backrestTotals{}, errors.New(where + "a plan has no day history: overdue and last_backup need Backrest 1.14 or later")
		}
		p, err := s.plan()
		if err != nil {
			return backrestTotals{}, errors.New(where + err.Error())
		}
		t.add(p)
	}
	if slices.Contains(w.shown, "last_backup") && t.newest.IsZero() {
		return backrestTotals{}, errors.New(where + "no plan has a successful backup among its recent ones")
	}
	return t, nil
}

func (t *backrestTotals) add(p backrestPlan) {
	if p.overdue {
		t.overdue++
	}
	if p.failing {
		t.failing++
	}
	if p.newestOK.After(t.newest) {
		t.newest, t.newestOverdue = p.newestOK, p.overdue
	}
	t.failed += p.failed
	t.added += p.added
}

// plan compares the recent backups by the time each began, never by their place in the list. A
// warning is a success, as Backrest counts it; a running or cancelled backup neither fails a plan
// nor clears its failure.
func (s backrestSummary) plan() (backrestPlan, error) {
	var p backrestPlan
	var err error
	if p.failed, err = protobufInt(s.BackupsFailed30days, "backupsFailed30days"); err != nil {
		return p, err
	}
	if p.added, err = protobufInt(s.BytesAddedLast30days, "bytesAddedLast30days"); err != nil {
		return p, err
	}
	if h := s.HistoryLast30days; len(h) > 0 {
		p.overdue = h[len(h)-1].Overdue
	}
	recent := s.RecentBackups
	if len(recent.TimestampMs) != len(recent.Status) {
		return p, errors.New("a plan's recent backups have unequal lists of times and statuses")
	}
	var lastFinished time.Time
	for i, status := range recent.Status {
		ms, err := strconv.ParseInt(recent.TimestampMs[i], 10, 64)
		if err != nil {
			return p, errors.New("a plan's recent backup has a time that is not a whole number")
		}
		if !slices.Contains(backrestStatuses, status) {
			return p, errors.New("a plan's recent backup has a status that is none of Backrest's")
		}
		began := time.UnixMilli(ms)
		ok := status == "STATUS_SUCCESS" || status == "STATUS_WARNING"
		if ok && began.After(p.newestOK) {
			p.newestOK = began
		}
		if (ok || status == "STATUS_ERROR") && !began.Before(lastFinished) {
			lastFinished, p.failing = began, status == "STATUS_ERROR"
		}
	}
	return p, nil
}

// protobufInt reads a 64-bit count as protobuf's JSON writes it: a string, missing when 0.
func protobufInt(s, name string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, errors.New("a plan's " + name + " is not a whole number")
	}
	return n, nil
}
