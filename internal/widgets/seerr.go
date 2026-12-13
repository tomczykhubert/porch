package widgets

// seerr reads a Seerr's request and issue counts (GET /api/v1/request/count and
// /api/v1/issue/count), which cover every user's requests. The key is Seerr's single API key, sent
// in X-Api-Key; a wrong one answers 403. What each count means, and the oldest versions that have
// it: docs/widgets.md.
var seerr = recipe{
	name:      "seerr",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Waiting for an admin to approve or decline them.
		"pending": {path: "/api/v1/request/count", value: []string{"pending"}, label: "widget.seerr.pending", unit: Count, warn: moreThan(0)},
		// Approved, not yet available.
		"processing": {path: "/api/v1/request/count", value: []string{"processing"}, label: "widget.seerr.processing", unit: Count},
		// Reported by someone and not resolved.
		"issues":    {path: "/api/v1/issue/count", value: []string{"open"}, label: "widget.seerr.issues", unit: Count, warn: moreThan(0)},
		"approved":  {path: "/api/v1/request/count", value: []string{"approved"}, label: "widget.seerr.approved", unit: Count},
		"completed": {path: "/api/v1/request/count", value: []string{"completed"}, label: "widget.seerr.completed", unit: Count},
		"total":     {path: "/api/v1/request/count", value: []string{"total"}, label: "widget.seerr.total", unit: Count},
	},
}
