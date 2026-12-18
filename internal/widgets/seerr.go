package widgets

const (
	seerrRequests = "/api/v1/request/count"
	seerrIssues   = "/api/v1/issue/count"
)

// seerr reads a Seerr's request and issue counts, which cover every user's requests. What each
// count means, and the oldest versions that have it: docs/widgets/seerr.md.
var seerr = recipe{
	name:      "seerr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		"pending": {path: seerrRequests, value: []string{"pending"}, label: "widget.seerr.pending", unit: Count, warn: moreThan(0)},
		// Approved requests whose media is not available yet.
		"processing": {path: seerrRequests, value: []string{"processing"}, label: "widget.seerr.processing", unit: Count},
		"issues":     {path: seerrIssues, value: []string{"open"}, label: "widget.seerr.issues", unit: Count, warn: moreThan(0)},
		// Approved requests not yet completed: the processing ones and those available.
		"approved": {path: seerrRequests, value: []string{"approved"}, label: "widget.seerr.approved", unit: Count},
		// Seerr has this from 3.0.
		"completed": {path: seerrRequests, value: []string{"completed"}, label: "widget.seerr.completed", unit: Count},
		// Every request, declined ones included.
		"total": {path: seerrRequests, value: []string{"total"}, label: "widget.seerr.total", unit: Count},
	},
}
