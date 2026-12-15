package widgets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tomczykhubert/porch/internal/config"
)

// pbs shows one datastore of a Proxmox Backup Server, read with an API token that has the Audit
// role on /. It makes up to three requests, only those the shown figures need, all at once: the
// datastore's backup groups (one per machine), every datastore's usage, and the server's failed
// tasks. The limit past which a machine is overdue comes from the config, as PBS does not know when
// backups are due: the schedules live in Proxmox VE.
type pbs struct {
	url       string
	datastore string        // checked by the config as PBS checks it, so it is one path segment
	maxAge    time.Duration // a newest backup older than this is overdue
	shown     []string      // names from pbsMenu
	now       func() time.Time
}

func newPBS(c config.PBSWidget) pbs {
	return pbs{
		url:       string(c.URL),
		datastore: c.Datastore,
		maxAge:    time.Duration(c.MaxAgeHours) * time.Hour,
		shown:     c.Fields,
		now:       time.Now,
	}
}

// pbsAnswer is one of the requests the figures read.
type pbsAnswer int

const (
	pbsGroups pbsAnswer = iota
	pbsUsage
	pbsTasks
)

// The paths the widget asks; the groups' holds the datastore's name.
const (
	pbsUsagePath = "/api2/json/status/datastore-usage"
	pbsTasksPath = "/api2/json/nodes/localhost/tasks"
)

func pbsGroupsPath(datastore string) string {
	return "/api2/json/admin/datastore/" + datastore + "/groups"
}

// pbsMenu is what each name of the config's fields shows, and the request it is read from.
var pbsMenu = map[string]pbsFigure{
	"overdue":     {label: "widget.pbs.overdue", unit: Count, answer: pbsGroups},
	"last_backup": {label: "widget.pbs.last_backup", unit: Age, answer: pbsGroups},
	"usage":       {label: "widget.pbs.usage", unit: Percent, bar: true, answer: pbsUsage},
	"failed":      {label: "widget.pbs.failed", unit: Count, answer: pbsTasks},
}

// pbsFigure is one figure on the menu.
type pbsFigure struct {
	label  string // i18n key
	unit   Unit
	bar    bool
	answer pbsAnswer
}

// pbsAnswers is what the figures read, from the requests they need.
type pbsAnswers struct {
	overdue int       // machines whose newest backup is past the limit
	newest  time.Time // the newest backup of all the machines
	usage   float64   // the share of the datastore's disk in use, in percent
	failed  int       // failed tasks of the last 24 hours
}

func (w pbs) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	now := w.now()
	oldest := now.Add(-w.maxAge) // the oldest a machine's newest backup may be without being overdue
	a, err := w.ask(ctx, client, secrets, now, oldest)
	if err != nil {
		return nil, fmt.Errorf("pbs: %w", err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		f := &fields[i]
		// Every figure has a threshold. last_backup's warning is decided here, its age when the
		// answer is formatted, so right at the limit the two can disagree while an answer is kept.
		switch name {
		case "overdue":
			f.Value, f.Warn = float64(a.overdue), a.overdue > 0
		case "last_backup":
			f.At, f.Warn = a.newest, a.newest.Before(oldest)
		case "usage":
			f.Value, f.Warn = a.usage, a.usage >= 90 // the store is running out of space
		case "failed":
			f.Value, f.Warn = float64(a.failed), a.failed > 0
		}
		f.WarnWords = needsAttention
	}
	return fields, nil
}

// Placeholder gives the shown figures' labels, units and bars.
func (w pbs) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		f := pbsMenu[name]
		fields[i] = Field{Label: f.label, Unit: f.unit, Bar: f.bar}
	}
	return fields
}

// ask makes the requests the shown figures need, all at once: one after another, their times
// would add up against the single deadline of a widget's fetch. It returns the first failed
// request's error, in the order of pbsAnswer.
func (w pbs) ask(ctx context.Context, client *http.Client, secrets map[string]string, now, oldest time.Time) (pbsAnswers, error) {
	header := http.Header{"Authorization": {"PBSAPIToken=" + secrets["token_id"] + ":" + secrets["token_secret"]}}
	var a pbsAnswers
	var groupsErr, usageErr, tasksErr error
	var wg sync.WaitGroup
	if w.needs(pbsGroups) {
		wg.Go(func() { a.overdue, a.newest, groupsErr = w.backups(ctx, client, header, oldest) })
	}
	if w.needs(pbsUsage) {
		wg.Go(func() { a.usage, usageErr = w.usage(ctx, client, header) })
	}
	if w.needs(pbsTasks) {
		wg.Go(func() { a.failed, tasksErr = w.failedTasks(ctx, client, header, now) })
	}
	wg.Wait()
	for _, err := range []error{groupsErr, usageErr, tasksErr} {
		if err != nil {
			return pbsAnswers{}, err
		}
	}
	return a, nil
}

// needs reports whether a shown figure is read from answer.
func (w pbs) needs(answer pbsAnswer) bool {
	return slices.ContainsFunc(w.shown, func(name string) bool { return pbsMenu[name].answer == answer })
}

// backups asks for the datastore's backup groups, one per machine (vm, ct or host), and counts
// those whose newest backup is older than oldest (one exactly at it is not overdue yet), and finds
// the newest backup of all. Without a namespace PBS lists the root namespace only, so backups in
// other namespaces are not read; a store with no backup there is an error, never a reassuring 0
// overdue. PBS gives a group without a finished backup the time 0, which counts as overdue.
func (w pbs) backups(ctx context.Context, client *http.Client, header http.Header, oldest time.Time) (overdue int, newest time.Time, err error) {
	path := pbsGroupsPath(w.datastore)
	where := "GET " + path + ": "
	var answer struct {
		Data *[]struct {
			LastBackup *int64 `json:"last-backup"` // seconds since the epoch
		} `json:"data"`
	}
	if err := getJSON(ctx, client, w.url, path, header, &answer); err != nil {
		return 0, time.Time{}, err
	}
	if answer.Data == nil {
		return 0, time.Time{}, errors.New(where + "the answer has no data")
	}
	newest = time.Unix(0, 0)
	for _, g := range *answer.Data {
		if g.LastBackup == nil {
			return 0, time.Time{}, errors.New(where + "a group lacks its last-backup")
		}
		last := time.Unix(*g.LastBackup, 0)
		if last.Before(oldest) {
			overdue++
		}
		if last.After(newest) {
			newest = last
		}
	}
	if newest.Unix() == 0 {
		return 0, time.Time{}, fmt.Errorf(where+"datastore %q has no backups in its root namespace (backups in other namespaces are not counted)", w.datastore)
	}
	return overdue, newest, nil
}

// usage reads the datastore's row of every datastore's usage. On a filesystem store, used and
// total describe its disk; on an S3 store they describe the local cache, so the figure is refused
// there. PBS names the backend from 4.1.6; before that an S3 store looks like any other, so a row
// without the backend is refused too.
func (w pbs) usage(ctx context.Context, client *http.Client, header http.Header) (float64, error) {
	const where = "GET " + pbsUsagePath + ": "
	var answer struct {
		Data *[]pbsStoreUsage `json:"data"`
	}
	if err := getJSON(ctx, client, w.url, pbsUsagePath, header, &answer); err != nil {
		return 0, err
	}
	if answer.Data == nil {
		return 0, errors.New(where + "the answer has no data")
	}
	i := slices.IndexFunc(*answer.Data, func(s pbsStoreUsage) bool {
		return s.Store != nil && *s.Store == w.datastore
	})
	if i < 0 {
		return 0, fmt.Errorf(where+"datastore %q is not listed: there is no such datastore, or the token may not audit it", w.datastore)
	}
	switch s := (*answer.Data)[i]; {
	case s.Used == nil || s.Total == nil:
		return 0, fmt.Errorf(where+"datastore %q has no usage figures: %s", w.datastore, s.whyNoFigures())
	case *s.Total <= 0:
		return 0, fmt.Errorf(where+"datastore %q reports a size of 0", w.datastore)
	case s.BackendType == nil:
		return 0, fmt.Errorf(where+"datastore %q has no backend type: usage needs PBS 4.1.6 or later", w.datastore)
	case *s.BackendType != "filesystem":
		return 0, fmt.Errorf(where+"usage is not available on datastore %q: it is not on a filesystem, and on S3 PBS's used and total describe the local cache", w.datastore)
	default:
		return *s.Used / *s.Total * 100, nil
	}
}

// pbsStoreUsage is the part of a datastore's usage the widget reads; pointers tell a missing field
// from a zero.
type pbsStoreUsage struct {
	Store       *string  `json:"store"`
	BackendType *string  `json:"backend-type"` // filesystem or s3
	Used        *float64 `json:"used"`         // bytes
	Total       *float64 `json:"total"`
	MountStatus *string  `json:"mount-status"` // mounted, notmounted or nonremovable
	Error       *string  `json:"error"`        // why PBS could not open the store
}

// whyNoFigures says why PBS sent a store's row without used and total: a removable store that is
// not mounted, a store PBS could not open (its error text is not repeated: an answer may hold
// anything), or a token that may see the store but not audit it.
func (s pbsStoreUsage) whyNoFigures() string {
	switch {
	case s.MountStatus != nil && *s.MountStatus == "notmounted":
		return "it is not mounted"
	case s.Error != nil:
		return "PBS could not open it (its page in PBS says why)"
	default:
		return "the token may not audit it (it needs the Audit role on /)"
	}
}

// pbsTasksLimit is how many unsuccessful tasks the widget reads. It asks for one more: an answer
// that holds more may have left failures out, and PBS's total only says whether more may follow,
// so it is an error rather than a count too low.
const pbsTasksLimit = 500

// pbsBackupTasks are the types of the tasks that make and keep backups, as PBS names its workers:
// a backup; a verification of a store, group or snapshot, or by a verify job; a sync, or by a sync
// job; a prune, or by a prune job; garbage collection. Others, such as a restore's reader, which
// fails whenever a client goes away, or a tape job, are not counted.
var pbsBackupTasks = []string{
	"backup",
	"verify", "verify_group", "verify_snapshot", "verificationjob",
	"sync", "syncjob",
	"prune", "prunejob",
	"garbage_collection",
}

// failedTasks counts the tasks of pbsBackupTasks's types, on the whole server, that started in
// the 24 hours before now and failed. errors=1 leaves out the tasks that ended OK, and from PBS
// 4.2.8 the running ones, which before that come without a status and are skipped here. Of the
// rest, those that ended with warnings ("WARNINGS: n") are not failures. Any other status,
// "unknown" included, is one.
func (w pbs) failedTasks(ctx context.Context, client *http.Client, header http.Header, now time.Time) (int, error) {
	const where = "GET " + pbsTasksPath + ": "
	query := url.Values{
		"since":  {strconv.FormatInt(now.Add(-24*time.Hour).Unix(), 10)},
		"errors": {"1"},
		"limit":  {strconv.Itoa(pbsTasksLimit + 1)},
	}
	var answer struct {
		Data *[]struct {
			WorkerType *string `json:"worker_type"`
			Status     *string `json:"status"` // absent while a task runs
		} `json:"data"`
	}
	if err := getJSONQuery(ctx, client, w.url, pbsTasksPath, query, header, &answer); err != nil {
		return 0, err
	}
	if answer.Data == nil {
		return 0, errors.New(where + "the answer has no data")
	}
	if len(*answer.Data) > pbsTasksLimit {
		return 0, fmt.Errorf(where+"more than %d unsuccessful tasks in 24 hours, too many to count", pbsTasksLimit)
	}
	failed := 0
	for _, t := range *answer.Data {
		if t.WorkerType == nil {
			return 0, errors.New(where + "a task lacks its type")
		}
		if t.Status != nil && *t.Status != "OK" && !strings.HasPrefix(*t.Status, "WARNINGS: ") && slices.Contains(pbsBackupTasks, *t.WorkerType) {
			failed++
		}
	}
	return failed, nil
}
