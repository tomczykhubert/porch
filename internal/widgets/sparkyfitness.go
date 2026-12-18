package widgets

// SparkyFitness's one answer the figures come from: the dashboard's numbers for today.
const sparkyFitnessStats = "/api/dashboard/stats"

// sparkyfitness reads SparkyFitness's dashboard, the numbers its Diary shows for the day. The key,
// in X-Api-Key, is a user's own: the figures are that user's, as nothing else is sent that could
// name another (no cookie, no on-behalf-of header), so the widget is personal and its tile is for
// that user alone. Today is the day in the user's SparkyFitness time zone (UTC without one): no
// date is sent, as SparkyFitness takes one as given and fails (500) on one it cannot read. Every
// energy figure is in kcal, whatever unit the user shows energy in, and below 0 where the day is past its
// goal (remaining) or more was burned than eaten (net); none warns, as whether past the goal is
// good depends on a goal the answer does not say. A wrong key answers 401. What each figure means,
// and the oldest version: docs/widgets/sparkyfitness.md.
var sparkyfitness = recipe{
	name:      "sparkyfitness",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Food and supplements logged today.
		"eaten": {path: sparkyFitnessStats, value: []string{"eaten"}, label: "widget.sparkyfitness.eaten", unit: Kcal},
		// What is left of the day's goal, by the user's goal adjustment mode, as the Diary shows it.
		"remaining": {path: sparkyFitnessStats, value: []string{"remaining"}, label: "widget.sparkyfitness.remaining", unit: Kcal},
		// Eaten as a share of the day's budget (eaten and remaining); not capped at 100 from 1.7.
		"progress": {path: sparkyFitnessStats, value: []string{"progress"}, label: "widget.sparkyfitness.progress", unit: Percent, bar: true},
		// The steps checked in for today; not carried over from earlier days.
		"steps": {path: sparkyFitnessStats, value: []string{"steps"}, label: "widget.sparkyfitness.steps", unit: Count},
		// Exercise and steps, and the BMR where the user counts it in net calories.
		"burned": {path: sparkyFitnessStats, value: []string{"burned"}, label: "widget.sparkyfitness.burned", unit: Kcal},
		// Eaten minus burned.
		"net": {path: sparkyFitnessStats, value: []string{"net"}, label: "widget.sparkyfitness.net", unit: Kcal},
	},
}
