package widgets

// A count asks for the torrents of one of qBittorrent's own filters, never for every torrent. A
// filter name qBittorrent doesn't know is not refused: it answers every torrent.
const (
	qbittorrentTransfer   = "/api/v2/transfer/info"
	qbittorrentUnfinished = "/api/v2/torrents/info?filter=downloading"
	qbittorrentErrored    = "/api/v2/torrents/info?filter=errored"
)

// qbittorrent reads a qBittorrent's speeds and counts of its torrents. The key goes only in
// Authorization as a Bearer token, which qBittorrent reads from 5.2: without one, each request from
// a whitelisted address starts a new WebUI session. What each figure counts:
// docs/widgets/qbittorrent.md.
var qbittorrent = recipe{
	name:      "qbittorrent",
	keyHeader: "Authorization",
	keyPrefix: "Bearer ",
	fields: map[string]recipeField{
		"download": {path: qbittorrentTransfer, value: []string{"dl_info_speed"}, label: "widget.qbittorrent.download", unit: ByteRate},
		"upload":   {path: qbittorrentTransfer, value: []string{"up_info_speed"}, label: "widget.qbittorrent.upload", unit: ByteRate},
		// Stopped, queued and stalled torrents included; one in error, missing files or moving is not.
		"unfinished": {path: qbittorrentUnfinished, count: true, label: "widget.qbittorrent.unfinished", unit: Count},
		// Torrents in error or with missing files.
		"errored": {path: qbittorrentErrored, count: true, label: "widget.qbittorrent.errored", unit: Count, warn: moreThan(0)},
	},
}
