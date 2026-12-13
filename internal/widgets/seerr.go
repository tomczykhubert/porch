package widgets

// Seerr's two answers the figures come from.
const (
	seerrRequests = "/api/v1/request/count"
	seerrIssues   = "/api/v1/issue/count"
)

// seerr reads a Seerr's request and issue counts, which cover every user's requests. The key is
// Seerr's single API key, sent in X-Api-Key; a wrong one answers 403. What each count means, and
// the oldest versions that have it: docs/widgets.md.
var seerr = recipe{
	name:      "seerr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Waiting for an admin to approve or decline them.
		"pending": {path: seerrRequests, value: []string{"pending"}, label: "widget.seerr.pending", unit: Count, warn: moreThan(0)},
		// Approved, not yet available.
		"processing": {path: seerrRequests, value: []string{"processing"}, label: "widget.seerr.processing", unit: Count},
		// Reported by someone and not resolved.
		"issues":    {path: seerrIssues, value: []string{"open"}, label: "widget.seerr.issues", unit: Count, warn: moreThan(0)},
		"approved":  {path: seerrRequests, value: []string{"approved"}, label: "widget.seerr.approved", unit: Count},
		"completed": {path: seerrRequests, value: []string{"completed"}, label: "widget.seerr.completed", unit: Count},
		"total":     {path: seerrRequests, value: []string{"total"}, label: "widget.seerr.total", unit: Count},
	},
}
