package widgets

// The dashboard's numbers for today.
const sparkyFitnessStats = "/api/dashboard/stats"

// sparkyfitness reads the numbers SparkyFitness's Diary shows for the day. The key is a user's own
// and nothing else sent names a user, so the tile is personal. No date is sent: SparkyFitness fails
// (500) on one it cannot read, and without one takes today in the user's time zone. Energy is in
// kcal whatever unit the user shows, and may be below 0. None warns: whether past the goal is good
// depends on a goal the answer does not say. What each figure means: docs/widgets/sparkyfitness.md.
var sparkyfitness = recipe{
	name:      "sparkyfitness",
	keyHeader: "X-Api-Key",
	fields: map[string]recipeField{
		// Food and supplements logged today.
		"eaten": {path: sparkyFitnessStats, value: []string{"eaten"}, label: "widget.sparkyfitness.eaten", unit: Kcal},
		// What is left of the day's goal, as the Diary shows it.
		"remaining": {path: sparkyFitnessStats, value: []string{"remaining"}, label: "widget.sparkyfitness.remaining", unit: Kcal},
		// Eaten as a share of the day's budget (eaten and remaining); not capped at 100 from 1.7.
		"progress": {path: sparkyFitnessStats, value: []string{"progress"}, label: "widget.sparkyfitness.progress", unit: Percent, bar: true},
		// Steps checked in for today; not carried over from earlier days.
		"steps": {path: sparkyFitnessStats, value: []string{"steps"}, label: "widget.sparkyfitness.steps", unit: Count},
		// Exercise and steps, and the BMR where the user counts it in net calories.
		"burned": {path: sparkyFitnessStats, value: []string{"burned"}, label: "widget.sparkyfitness.burned", unit: Kcal},
		"net":    {path: sparkyFitnessStats, value: []string{"net"}, label: "widget.sparkyfitness.net", unit: Kcal},
	},
}
