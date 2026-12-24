package config

import (
	"reflect"
	"slices"
	"strconv"
)

// The widgets a tile can carry, one struct per type. The fetching is in internal/widgets.

// widgetConfigs is the one place the schema and the configuration reference learn which widget
// types exist.
var widgetConfigs = []struct {
	name   string
	config any
	// personal marks a type that shows one person's own figures (validatePersonalTile).
	personal bool
}{
	{"immich", ImmichWidget{}, false},
	{"proxmox", ProxmoxWidget{}, false},
	{"adguard", AdGuardWidget{}, false},
	{"alertmanager", AlertmanagerWidget{}, false},
	{"pbs", PBSWidget{}, false},
	{"backrest", BackrestWidget{}, false},
	{"jellyfin", JellyfinWidget{}, false},
	{"seerr", SeerrWidget{}, false},
	{"sonarr", SonarrWidget{}, false},
	{"radarr", RadarrWidget{}, false},
	{"bazarr", BazarrWidget{}, false},
	{"paperless", PaperlessWidget{}, false},
	{"cleanuparr", CleanuparrWidget{}, false},
	{"qbittorrent", QBittorrentWidget{}, false},
	{"aurral", AurralWidget{}, false},
	{"sparkyfitness", SparkyFitnessWidget{}, true},
	{"sure", SureWidget{}, true},
}

var WidgetTypes = func() []string {
	names := make([]string, len(widgetConfigs))
	for i, w := range widgetConfigs {
		names[i] = w.name
	}
	return names
}()

type ImmichWidget struct {
	Type   string `yaml:"type" required:"true" enum:"immich" doc:"Selects this widget."`
	URL    URL    `yaml:"url" required:"true" doc:"Immich's address as the Porch server reaches it." example:"http://immich:2283"`
	APIKey Secret `yaml:"api_key" required:"true" doc:"An API key of an admin account with the permissions server.statistics and server.storage." example:"{ env: IMMICH_API_KEY }"`
	// TLS options, the same on every widget type (see TLSOptions).
	CA            *Secret `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool    `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	// Who gets the figures, the same on every widget type (see Widget.Audiences).
	Audiences AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w ImmichWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type ProxmoxWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"proxmox" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Proxmox's address as the Porch server reaches it." example:"https://pve.example.com:8006"`
	TokenID       Secret       `yaml:"token_id" required:"true" doc:"An API token's ID (user@realm!name) with the PVEAuditor role on /." example:"{ env: PROXMOX_TOKEN_ID }"`
	TokenSecret   Secret       `yaml:"token_secret" required:"true" doc:"The API token's secret." example:"{ file: /run/secrets/proxmox_token }"`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's: for a self-signed Proxmox, its /etc/pve/pve-root-ca.pem." example:"{ file: /run/secrets/pve-root-ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w ProxmoxWidget) Secrets() map[string]Secret {
	return map[string]Secret{"token_id": w.TokenID, "token_secret": w.TokenSecret}
}

// AdGuard Home behind an SSO proxy with its own login off needs no credentials, so they are
// optional.
type AdGuardWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"adguard" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"AdGuard Home's address as the Porch server reaches it." example:"http://adguard:3000"`
	Username      *Secret      `yaml:"username" doc:"An AdGuard Home user, if its login is on. AdGuard has no read-only users. Set together with password." example:"{ env: ADGUARD_USER }"`
	Password      *Secret      `yaml:"password" doc:"That user's password. Set together with username." example:"{ file: /run/secrets/adguard_password }"`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w AdGuardWidget) Secrets() map[string]Secret {
	return loginSecrets(w.Username, w.Password)
}

// loginSecrets is the username and password when both are set, none otherwise.
func loginSecrets(username, password *Secret) map[string]Secret {
	if username == nil || password == nil {
		return map[string]Secret{}
	}
	return map[string]Secret{"username": *username, "password": *password}
}

// The credentials are optional: none, a Grafana token, or a user of Alertmanager's own basic
// auth.
type AlertmanagerWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"alertmanager" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Alertmanager's address as the Porch server reaches it, with any --web.route-prefix path; or, through Grafana, http://grafana:3000/api/alertmanager/ followed by the Alertmanager data source's UID." example:"http://alertmanager:9093"`
	Token         *Secret      `yaml:"token" doc:"Through Grafana: a service account's token (role Viewer), sent as a bearer token. A Viewer token can also read every dashboard and query every data source. Not with username and password." example:"{ env: GRAFANA_TOKEN }"`
	Username      *Secret      `yaml:"username" doc:"A user of Alertmanager's own basic auth (--web.config.file). Set together with password; not with token." example:"{ env: ALERTMANAGER_USER }"`
	Password      *Secret      `yaml:"password" doc:"That user's password. Set together with username." example:"{ file: /run/secrets/alertmanager_password }"`
	Filter        AlertFilter  `yaml:"filter" doc:"Matchers in Alertmanager's syntax, one per item: a label name, one of = != =~ !~ and a value in double quotes, in which a backslash escapes only a backslash, a double quote or n (a line break); a regex's backslash is written twice. An alert counts when it matches them all. Default: every alert." example:"['severity!=\"none\"']"`
	Fields        WidgetFields `yaml:"fields" enum:"active,silenced,inhibited" default:"active,silenced" doc:"Up to three figures, shown in this order: active (alerts firing, neither silenced nor inhibited, new ones not yet processed included; a warning above 0), silenced (alerts a silence matches) and inhibited (alerts another firing alert inhibits). An alert both silenced and inhibited counts in both."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w AlertmanagerWidget) Secrets() map[string]Secret {
	secrets := loginSecrets(w.Username, w.Password)
	if w.Token != nil {
		secrets["token"] = *w.Token
	}
	return secrets
}

func (w AlertmanagerWidget) keyOptions() []string {
	options := make([]string, len(w.Filter))
	for i, matcher := range w.Filter {
		options[i] = "filter=" + matcher
	}
	return options
}

type PBSWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"pbs" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Proxmox Backup Server's address as the Porch server reaches it, by a name its certificate holds." example:"https://pbs.example.com:8007"`
	TokenID       Secret       `yaml:"token_id" required:"true" doc:"An API token's ID (user@realm!name) with the Audit role on /." example:"{ env: PBS_TOKEN_ID }"`
	TokenSecret   Secret       `yaml:"token_secret" required:"true" doc:"The API token's secret." example:"{ file: /run/secrets/pbs_token }"`
	Datastore     string       `yaml:"datastore" required:"true" doc:"The datastore whose backups and usage the tile shows, by its name in PBS. Only its root namespace is read." example:"local"`
	MaxAgeHours   int          `yaml:"max_age_hours" default:"26" doc:"A machine whose newest backup is older than this many hours is overdue; from 1 to 8760 (a year). 26 suits a daily backup, with time for the run and a sync after it."`
	Fields        WidgetFields `yaml:"fields" enum:"overdue,last_backup,usage,failed" default:"overdue,last_backup,failed" doc:"Up to three figures, shown in this order: overdue (machines whose newest backup is older than max_age_hours; a warning above 0), last_backup (how long ago the newest backup was; a warning past max_age_hours), usage (the share of the datastore's disk in use; a warning at 90% or more; not for a datastore on S3; PBS 4.1.6 or later) and failed (backup, verify, sync, prune and garbage collection tasks of the whole server that started in the last 24 hours and failed; a warning above 0)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's: for PBS's own self-signed certificate, its /etc/proxmox-backup/proxy.pem." example:"{ file: /run/secrets/pbs-proxy.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w PBSWidget) Secrets() map[string]Secret {
	return map[string]Secret{"token_id": w.TokenID, "token_secret": w.TokenSecret}
}

// The datastore decides whose figures the widget fetches; the limit, what is overdue.
func (w PBSWidget) keyOptions() []string {
	return []string{"datastore=" + w.Datastore, "max_age_hours=" + strconv.Itoa(w.MaxAgeHours)}
}

// Backrest behind an SSO proxy often has its own login off, so the credentials are optional.
type BackrestWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"backrest" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Backrest's address as the Porch server reaches it, directly rather than through the forward-auth proxy." example:"http://backrest:9898"`
	Username      *Secret      `yaml:"username" doc:"A Backrest user, if its login is on. Backrest's users have no roles: each can do anything in Backrest. Set together with password." example:"{ env: BACKREST_USER }"`
	Password      *Secret      `yaml:"password" doc:"That user's password. Set together with username." example:"{ file: /run/secrets/backrest_password }"`
	Fields        WidgetFields `yaml:"fields" enum:"overdue,last_backup,failing,failed,added" default:"overdue,last_backup,failing" doc:"Up to three figures, shown in this order: overdue (plans Backrest marks overdue today, with no successful backup for 1.25 times their schedule's period; a warning above 0), last_backup (how long ago the newest successful backup of any plan was; a warning when Backrest marks that plan overdue), failing (plans whose last finished backup failed; a warning above 0), failed (backups that failed in the last 30 days, all plans together) and added (the data the backups added in the last 30 days, all plans together). overdue and last_backup need Backrest 1.14 or later."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w BackrestWidget) Secrets() map[string]Secret {
	return loginSecrets(w.Username, w.Password)
}

type JellyfinWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"jellyfin" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Jellyfin's address as the Porch server reaches it, with its base URL path if one is set (Dashboard → Networking)." example:"http://jellyfin:8096"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"A Jellyfin API key (Dashboard → API Keys). Every API key has an administrator's rights in Jellyfin." example:"{ env: JELLYFIN_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"playing,paused,movies,series,episodes,albums,songs,books,music_videos,collections" default:"playing,movies,episodes" doc:"Up to three figures, shown in this order: playing (streams playing now, paused ones left out; each device playing counts once, whoever watches), paused (streams paused now), and how many of each the server's libraries hold, every library whatever a user may see: movies, series, episodes (missing episodes not counted), albums, songs, books (audiobooks not counted), music_videos and collections."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w JellyfinWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type SeerrWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"seerr" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Seerr's address as the Porch server reaches it." example:"http://seerr:5055"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"Seerr's API key (Settings → General → API Key)." example:"{ env: SEERR_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"pending,processing,issues,approved,completed,total" default:"pending,processing,issues" doc:"Up to three figures, shown in this order: pending (requests waiting for approval; a warning above 0), processing (approved, not yet available), issues (open issues; a warning above 0), approved (approved, not yet completed), completed (Seerr 3.0 or later) and total (every request)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w SeerrWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type SonarrWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"sonarr" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Sonarr's address as the Porch server reaches it." example:"http://sonarr:8989"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"Sonarr's API key (Settings → General → Security → API Key); it has full rights in Sonarr." example:"{ env: SONARR_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"queue,missing,health,unknown,cutoff" default:"queue,missing,health" doc:"Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored episodes that have aired and have no file), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Sonarr cannot match to a series; a warning above 0) and cutoff (monitored episodes whose file is below the quality cutoff, waiting for an upgrade)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w SonarrWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type RadarrWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"radarr" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Radarr's address as the Porch server reaches it." example:"http://radarr:7878"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"Radarr's API key (Settings → General → Security → API Key); it has full rights in Radarr." example:"{ env: RADARR_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"queue,missing,health,unknown,cutoff" default:"queue,missing,health" doc:"Up to three figures, shown in this order: queue (downloads in the queue, unmatched ones included), missing (monitored movies without a file, released or not; Radarr 5.6 or later), health (entries in System → Status → Health, notices included; a warning above 0), unknown (queued downloads Radarr cannot match to a movie; a warning above 0) and cutoff (monitored movies whose file is below the quality cutoff, waiting for an upgrade; Radarr 5.6 or later)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w RadarrWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type BazarrWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"bazarr" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Bazarr's address as the Porch server reaches it." example:"http://bazarr:6767"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"Bazarr's API key (Settings → Application → General → Security → API Key); it has full rights in Bazarr." example:"{ env: BAZARR_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"episode_subtitles,movie_subtitles,health,providers,announcements,episodes,movies" default:"episode_subtitles,movie_subtitles,health" doc:"Up to three figures, shown in this order: episode_subtitles (subtitles missing from episodes, one for each language the profiles ask for and an episode lacks; Bazarr 1.3 or later), movie_subtitles (the same for movies; Bazarr 1.3 or later), health (entries in System → Status → Health; a warning above 0), providers (subtitle providers Bazarr has paused after errors or limits), announcements (announcements not dismissed), episodes (episodes missing at least one subtitle, each counted once) and movies (movies missing at least one subtitle, each counted once)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

type PaperlessWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"paperless" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Paperless-ngx's address as the Porch server reaches it, by a host name Paperless-ngx accepts (PAPERLESS_URL, PAPERLESS_ALLOWED_HOSTS)." example:"http://paperless:8000"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"The API auth token of the Paperless-ngx user Porch counts as (My Profile → API Auth Token); it has all of that user's rights, and the counts cover what that user may see." example:"{ env: PAPERLESS_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"documents,inbox,characters,tags,correspondents,document_types,storage_paths" default:"documents,correspondents,tags" doc:"Up to three figures, shown in this order: documents (documents the user may see), inbox (documents with an inbox tag; a warning above 0; needs an inbox tag the user can see, as Paperless-ngx creates none, and without one the widget has no data), characters (characters of text in the documents; Paperless-ngx 1.14 or later, where before 3.0 there is no data while the user sees no documents), tags, correspondents and document_types (how many the user may see; Paperless-ngx 2.0 or later) and storage_paths (the same; Paperless-ngx 2.0 or later)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w BazarrWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

func (w PaperlessWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type CleanuparrWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"cleanuparr" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Cleanuparr's address as the Porch server reaches it, with its base path if it has one." example:"http://cleanuparr:11011"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"Cleanuparr's API key, shown in its account settings; there is one, it is the admin's and it has full rights in Cleanuparr." example:"{ env: CLEANUPARR_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"removed,strikes,recovered,cleaned,searches,events" default:"removed,strikes,cleaned" doc:"Up to three figures, shown in this order, each over the last 7 days: removed (downloads removed from the queues of Sonarr, Radarr and the other *arr apps, malware included), strikes (strikes issued; a download can get several), recovered (downloads that recovered and had their strikes reset, one for each download and kind of strike), cleaned (downloads removed after reaching their seeding goal), searches (searches Cleanuparr started in the *arr apps: for missing items, upgrades and replacements) and events (everything Cleanuparr logged, a removal counting twice). Cleanuparr 2.9.16 or later."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w CleanuparrWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type QBittorrentWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"qbittorrent" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"qBittorrent's WebUI address as the Porch server reaches it, with the port qBittorrent itself listens on, not one Docker maps to it." example:"http://qbittorrent:8080"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"qBittorrent's API key (Options → WebUI → API Key; qBittorrent 5.2 or later); there is one, and it has every right of the WebUI, running programs as qBittorrent's user included." example:"{ env: QBITTORRENT_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"download,upload,unfinished,errored" default:"download,upload,unfinished" doc:"Up to three figures, shown in this order: download and upload (the speeds when the figures were fetched, in bytes per second), unfinished (torrents not yet complete, as qBittorrent's Downloading filter counts them: stopped, queued and stalled ones included) and errored (torrents in error or with missing files; a warning above 0)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w QBittorrentWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

type AurralWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"aurral" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Aurral's address as the Porch server reaches it." example:"http://aurral:3001"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"The API key of an Aurral user with no permissions, from Settings → Profile → Security & access; the admin API key (Settings → System → General) also works; neither key is read-only." example:"{ env: AURRAL_API_KEY }"`
	Fields        WidgetFields `yaml:"fields" enum:"artists,albums,tracks,missing,queue,review" default:"artists,queue,review" doc:"Up to three figures, shown in this order: artists, albums and tracks (what Aurral's library lists), missing (albums with a track that has no file), queue (the downloads in Aurral's queue, an album counting once) and review (queued downloads waiting for someone to approve or deny them; a warning above 0). Aurral 3.0 or later."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the figures; other viewers who see the tile get it without them. Each must be able to see the tile. Default: everyone who sees the tile." example:"[admin]"`
}

func (w AurralWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

// SparkyFitnessWidget is personal: it has no audiences key, as its tile is for the key's owner
// alone.
type SparkyFitnessWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"sparkyfitness" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"SparkyFitness's address as the Porch server reaches it: its server, or the front end that passes /api on to it." example:"http://sparkyfitness-server:3010"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"An API key of the person the tile is for: the figures are that user's own. From SparkyFitness 1.8, make it read-only. Each person's tile needs a key of their own." example:"{ env: SPARKYFITNESS_KEY_ALICE }"`
	Fields        WidgetFields `yaml:"fields" enum:"eaten,remaining,progress,steps,burned,net" default:"eaten,remaining,progress" doc:"Up to three figures, shown in this order, all of today in the person's SparkyFitness time zone, every energy figure in kcal: eaten (food logged), remaining (what is left of the day's goal, as SparkyFitness's Diary shows it; below 0 past the goal), progress (eaten as a share of the day's budget, with a bar; above 100% past it), steps (the steps checked in today), burned (exercise and steps, and the BMR where SparkyFitness counts it) and net (eaten minus burned; below 0 when more was burned)."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
}

func (w SparkyFitnessWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

// SureWidget is personal: even in the household budget, Sure counts only the accounts the key's
// user sees and counts in their finances.
type SureWidget struct {
	Type          string       `yaml:"type" required:"true" enum:"sure" doc:"Selects this widget."`
	URL           URL          `yaml:"url" required:"true" doc:"Sure's address as the Porch server reaches it; when Sure sets ALLOWED_HOSTS, a host on that list." example:"http://sure:3000"`
	APIKey        Secret       `yaml:"api_key" required:"true" doc:"An API key with the read scope, made by the person the tile is for (Settings → API Key): the figures are what that user sees. Each person's tile needs a key of their own." example:"{ env: SURE_KEY_ALICE }"`
	Fields        WidgetFields `yaml:"fields" enum:"spent,income,net_worth,left,budget,assets,liabilities" default:"spent,income,net_worth" doc:"Up to three figures, shown in this order, in the person's view of the family's money: spent (this month's spending in the household budget, with a bar of its share of the budget; a warning over budget), income (this month's income in the household budget), net_worth (as Sure's dashboard shows it), left (what is left of the budget; a warning below 0), budget (the month's budgeted spending), assets and liabilities (the balance sheet's totals). A month's budget exists once someone opens Budgets in Sure that month; left and budget also need its amount set. Sure 2026.11.30 or later."`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for an app with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
}

func (w SureWidget) Secrets() map[string]Secret {
	return map[string]Secret{"api_key": w.APIKey}
}

// TLSOptions is how a widget or a source of notifications checks the app's certificate. Each has the
// same two options.
type TLSOptions struct {
	CA         *Secret
	SkipVerify bool
}

// Secrets returns the widget's secrets by name: the widget needs all of them, and they tell two
// widgets with different credentials apart.
func (w Widget) Secrets() map[string]Secret {
	switch {
	case w.Immich != nil:
		return w.Immich.Secrets()
	case w.Proxmox != nil:
		return w.Proxmox.Secrets()
	case w.AdGuard != nil:
		return w.AdGuard.Secrets()
	case w.Alertmanager != nil:
		return w.Alertmanager.Secrets()
	case w.PBS != nil:
		return w.PBS.Secrets()
	case w.Backrest != nil:
		return w.Backrest.Secrets()
	case w.Jellyfin != nil:
		return w.Jellyfin.Secrets()
	case w.Seerr != nil:
		return w.Seerr.Secrets()
	case w.Sonarr != nil:
		return w.Sonarr.Secrets()
	case w.Radarr != nil:
		return w.Radarr.Secrets()
	case w.Bazarr != nil:
		return w.Bazarr.Secrets()
	case w.Paperless != nil:
		return w.Paperless.Secrets()
	case w.Cleanuparr != nil:
		return w.Cleanuparr.Secrets()
	case w.QBittorrent != nil:
		return w.QBittorrent.Secrets()
	case w.Aurral != nil:
		return w.Aurral.Secrets()
	case w.SparkyFitness != nil:
		return w.SparkyFitness.Secrets()
	case w.Sure != nil:
		return w.Sure.Secrets()
	}
	return nil
}

func (w Widget) TLS() TLSOptions {
	switch {
	case w.Immich != nil:
		return TLSOptions{CA: w.Immich.CA, SkipVerify: w.Immich.SkipTLSVerify}
	case w.Proxmox != nil:
		return TLSOptions{CA: w.Proxmox.CA, SkipVerify: w.Proxmox.SkipTLSVerify}
	case w.AdGuard != nil:
		return TLSOptions{CA: w.AdGuard.CA, SkipVerify: w.AdGuard.SkipTLSVerify}
	case w.Alertmanager != nil:
		return TLSOptions{CA: w.Alertmanager.CA, SkipVerify: w.Alertmanager.SkipTLSVerify}
	case w.PBS != nil:
		return TLSOptions{CA: w.PBS.CA, SkipVerify: w.PBS.SkipTLSVerify}
	case w.Backrest != nil:
		return TLSOptions{CA: w.Backrest.CA, SkipVerify: w.Backrest.SkipTLSVerify}
	case w.Jellyfin != nil:
		return TLSOptions{CA: w.Jellyfin.CA, SkipVerify: w.Jellyfin.SkipTLSVerify}
	case w.Seerr != nil:
		return TLSOptions{CA: w.Seerr.CA, SkipVerify: w.Seerr.SkipTLSVerify}
	case w.Sonarr != nil:
		return TLSOptions{CA: w.Sonarr.CA, SkipVerify: w.Sonarr.SkipTLSVerify}
	case w.Radarr != nil:
		return TLSOptions{CA: w.Radarr.CA, SkipVerify: w.Radarr.SkipTLSVerify}
	case w.Bazarr != nil:
		return TLSOptions{CA: w.Bazarr.CA, SkipVerify: w.Bazarr.SkipTLSVerify}
	case w.Paperless != nil:
		return TLSOptions{CA: w.Paperless.CA, SkipVerify: w.Paperless.SkipTLSVerify}
	case w.Cleanuparr != nil:
		return TLSOptions{CA: w.Cleanuparr.CA, SkipVerify: w.Cleanuparr.SkipTLSVerify}
	case w.QBittorrent != nil:
		return TLSOptions{CA: w.QBittorrent.CA, SkipVerify: w.QBittorrent.SkipTLSVerify}
	case w.Aurral != nil:
		return TLSOptions{CA: w.Aurral.CA, SkipVerify: w.Aurral.SkipTLSVerify}
	case w.SparkyFitness != nil:
		return TLSOptions{CA: w.SparkyFitness.CA, SkipVerify: w.SparkyFitness.SkipTLSVerify}
	case w.Sure != nil:
		return TLSOptions{CA: w.Sure.CA, SkipVerify: w.Sure.SkipTLSVerify}
	}
	return TLSOptions{}
}

// Audiences returns who gets the figures: empty for everyone who sees the tile, and for a personal
// type, which has no audiences key.
func (w Widget) Audiences() AudienceList {
	switch {
	case w.Immich != nil:
		return w.Immich.Audiences
	case w.Proxmox != nil:
		return w.Proxmox.Audiences
	case w.AdGuard != nil:
		return w.AdGuard.Audiences
	case w.Alertmanager != nil:
		return w.Alertmanager.Audiences
	case w.PBS != nil:
		return w.PBS.Audiences
	case w.Backrest != nil:
		return w.Backrest.Audiences
	case w.Jellyfin != nil:
		return w.Jellyfin.Audiences
	case w.Seerr != nil:
		return w.Seerr.Audiences
	case w.Sonarr != nil:
		return w.Sonarr.Audiences
	case w.Radarr != nil:
		return w.Radarr.Audiences
	case w.Bazarr != nil:
		return w.Bazarr.Audiences
	case w.Paperless != nil:
		return w.Paperless.Audiences
	case w.Cleanuparr != nil:
		return w.Cleanuparr.Audiences
	case w.QBittorrent != nil:
		return w.QBittorrent.Audiences
	case w.Aurral != nil:
		return w.Aurral.Audiences
	}
	return nil
}

func (w Widget) Address() string {
	switch {
	case w.Immich != nil:
		return string(w.Immich.URL)
	case w.Proxmox != nil:
		return string(w.Proxmox.URL)
	case w.AdGuard != nil:
		return string(w.AdGuard.URL)
	case w.Alertmanager != nil:
		return string(w.Alertmanager.URL)
	case w.PBS != nil:
		return string(w.PBS.URL)
	case w.Backrest != nil:
		return string(w.Backrest.URL)
	case w.Jellyfin != nil:
		return string(w.Jellyfin.URL)
	case w.Seerr != nil:
		return string(w.Seerr.URL)
	case w.Sonarr != nil:
		return string(w.Sonarr.URL)
	case w.Radarr != nil:
		return string(w.Radarr.URL)
	case w.Bazarr != nil:
		return string(w.Bazarr.URL)
	case w.Paperless != nil:
		return string(w.Paperless.URL)
	case w.Cleanuparr != nil:
		return string(w.Cleanuparr.URL)
	case w.QBittorrent != nil:
		return string(w.QBittorrent.URL)
	case w.Aurral != nil:
		return string(w.Aurral.URL)
	case w.SparkyFitness != nil:
		return string(w.SparkyFitness.URL)
	case w.Sure != nil:
		return string(w.Sure.URL)
	}
	return ""
}

// Fields returns the figures the widget shows, defaults filled in; nil for a type whose figures
// are fixed.
func (w Widget) Fields() []string {
	switch {
	case w.Alertmanager != nil:
		return w.Alertmanager.Fields
	case w.PBS != nil:
		return w.PBS.Fields
	case w.Backrest != nil:
		return w.Backrest.Fields
	case w.Jellyfin != nil:
		return w.Jellyfin.Fields
	case w.Seerr != nil:
		return w.Seerr.Fields
	case w.Sonarr != nil:
		return w.Sonarr.Fields
	case w.Radarr != nil:
		return w.Radarr.Fields
	case w.Bazarr != nil:
		return w.Bazarr.Fields
	case w.Paperless != nil:
		return w.Paperless.Fields
	case w.Cleanuparr != nil:
		return w.Cleanuparr.Fields
	case w.QBittorrent != nil:
		return w.QBittorrent.Fields
	case w.Aurral != nil:
		return w.Aurral.Fields
	case w.SparkyFitness != nil:
		return w.SparkyFitness.Fields
	case w.Sure != nil:
		return w.Sure.Fields
	}
	return nil
}

// Personal reports whether the widget's type shows one person's own figures
// (validatePersonalTile).
func (w Widget) Personal() bool {
	for _, c := range widgetConfigs {
		if c.name == w.Type {
			return c.personal
		}
	}
	return false
}

// maxMoreFields is how many figures the preview pane's list holds: four rows of two
// (docs/development/decisions/widgets.md).
const maxMoreFields = 8

// MoreFields lists the figures of the widget's menu that its tile doesn't show, the first
// maxMoreFields in the menu's order: the preview pane lists them below the tile's. nil for a type
// whose figures are fixed, or a tile that shows the whole menu.
func (w Widget) MoreFields() []string {
	var more []string
	for _, name := range w.menu() {
		if len(more) < maxMoreFields && !slices.Contains(w.Fields(), name) {
			more = append(more, name)
		}
	}
	return more
}

// menu is the enum tag of the type's fields key; nil for a type without the key. Read by reflection
// because the tag is the menu's one home, which the schema and the reference also read: a list in
// code beside it could drift.
func (w Widget) menu() []string {
	for _, c := range widgetConfigs {
		if c.name != w.Type {
			continue
		}
		for _, f := range fieldsOf(reflect.TypeOf(c.config)) {
			if f.name == "fields" {
				return f.enum
			}
		}
	}
	return nil
}

// KeyOptions lists the keys besides fields that change what the widget fetches or shows, as
// name=value parts for the widget's key; nil for a type that has none.
func (w Widget) KeyOptions() []string {
	switch {
	case w.Alertmanager != nil:
		return w.Alertmanager.keyOptions()
	case w.PBS != nil:
		return w.PBS.keyOptions()
	}
	return nil
}
