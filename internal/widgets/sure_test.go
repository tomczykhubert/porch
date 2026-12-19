package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tomczykhubert/porch/internal/config"
)

// The ids of the hand-made answers: this month's household budget, and member-1's own.
const (
	sureHousehold = "/api/v1/budgets/0b5e2f7c-8d1a-4c3e-9f60-2a7b4d9e1c35"
	surePersonal  = "/api/v1/budgets/9a3f6e28-1c4b-4d7a-b5e3-7f2c8a1d6b90"
)

func sureAt(t *testing.T, url string, fields ...string) Widget {
	t.Helper()
	w, ok := New(config.Widget{Type: "sure", Sure: &config.SureWidget{Type: "sure", URL: config.URL(url), Fields: fields}})
	if !ok {
		t.Fatal("sure is not a known widget")
	}
	return w
}

// sureApp answers the budgets, the household budget and the balance sheet from the named files of
// testdata/sure; an empty name is 404.
func sureApp(t *testing.T, budgets, budget, sheet string) (*httptest.Server, func() []*http.Request) {
	t.Helper()
	answers := map[string]string{}
	for path, file := range map[string]string{sureBudgetsPath: budgets, sureHousehold: budget, sureBalanceSheetPath: sheet} {
		if file != "" {
			answers[path] = readFile(t, "testdata/sure/"+file)
		}
	}
	return recordingApp(t, answers)
}

func sureField(name string, value float64) Field {
	return Field{Label: "widget.sure." + name, Value: value, Unit: Money, Currency: "PLN"}
}

// sureSpent is spent with its bar of the budget; a whole of 0 is no budget set.
func sureSpent(value, whole float64, warn bool) Field {
	f := sureField("spent", value)
	f.Bar, f.Whole, f.Warn, f.WarnWords = true, whole, warn, "widget.sure.over_budget_warn"
	return f
}

func TestSureFetch(t *testing.T) {
	left := func(value float64, warn bool) Field {
		f := sureField("left", value)
		f.Warn, f.WarnWords = warn, "widget.sure.over_budget_warn"
		return f
	}
	for _, tc := range []struct {
		name                   string
		budgets, budget, sheet string
		fields                 []string
		want                   []Field
	}{
		{"the defaults, under budget", "budgets.json", "budget.json", "balance-sheet.json", []string{"spent", "income", "net_worth"},
			[]Field{sureSpent(2650.3, 4000, false), sureField("income", 9870), sureField("net_worth", 1_521_450)}},
		{"over budget: spent and left warn", "budgets.json", "budget-over.json", "", []string{"spent", "left", "budget"},
			[]Field{sureSpent(4312.45, 4000, true), left(-312.45, true), sureField("budget", 4000)}},
		{"no amount set: spent with an empty bar, and no warning", "budgets-not-set.json", "budget-not-set.json", "", []string{"spent", "income"},
			[]Field{sureSpent(5234.8, 0, false), sureField("income", 11_400)}},
		{"the household's amount, never member-1's own budget", "budgets.json", "", "", []string{"budget"},
			[]Field{sureField("budget", 4000)}},
		{"in debt: net worth below 0, as given", "", "", "balance-sheet-in-debt.json", []string{"net_worth", "assets", "liabilities"},
			[]Field{sureField("net_worth", -48_210), sureField("assets", 312_790), sureField("liabilities", 361_000)}},
		{"a balance sheet in another currency, as given", "", "", "balance-sheet-eur.json", []string{"net_worth"},
			[]Field{{Label: "widget.sure.net_worth", Value: 1_521_450, Unit: Money, Currency: "EUR"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := sureApp(t, tc.budgets, tc.budget, tc.sheet)
			got, err := sureAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}
		})
	}
}

// Spent warns only past the budget, left only below 0, both compared in whole minor units.
func TestSureWarnsOnlyPastTheBudget(t *testing.T) {
	for _, tc := range []struct {
		name        string
		spent, left string
		want        bool
	}{
		{"a cent under", "399999", "1", false},
		{"exactly the budget", "400000", "0", false},
		{"a cent over", "400001", "-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			budget := strings.NewReplacer(
				`"actual_spending_cents": 265030`, `"actual_spending_cents": `+tc.spent,
				`"available_to_spend_cents": 134970`, `"available_to_spend_cents": `+tc.left,
			).Replace(readFile(t, "testdata/sure/budget.json"))
			srv, _ := recordingApp(t, map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets.json"), sureHousehold: budget})
			got, err := sureAt(t, srv.URL, "spent", "left").Fetch(context.Background(), testClient(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Warn != tc.want || got[1].Warn != tc.want {
				t.Errorf("spent warns %v, left warns %v; want %v", got[0].Warn, got[1].Warn, tc.want)
			}
		})
	}
}

// Sure's own table, not ISO 4217: HUF counts whole forints, where ISO has two decimals.
func TestSureCountsInSuresOwnMinorUnits(t *testing.T) {
	for _, tc := range []struct {
		currency string
		want     float64
	}{
		{"PLN", 2650.3},
		{"EUR", 2650.3},
		{"HUF", 265_030},
		{"JPY", 265_030},
		{"KWD", 265.03},
		{"USDC", 2650.3},
		{"DOGE", 0.0026503},
		{"MGA", 53_006},
		{"BTC", 0.0026503},
	} {
		t.Run(tc.currency, func(t *testing.T) {
			budget := strings.ReplaceAll(readFile(t, "testdata/sure/budget.json"), `"PLN"`, `"`+tc.currency+`"`)
			srv, _ := recordingApp(t, map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets.json"), sureHousehold: budget})
			got, err := sureAt(t, srv.URL, "spent").Fetch(context.Background(), testClient(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Value != tc.want || got[0].Currency != tc.currency {
				t.Errorf("%v %s, want %v %s", got[0].Value, got[0].Currency, tc.want, tc.currency)
			}
		})
	}
}

// The error says why and never holds the key, an answer's body or the address.
func TestSureFetchErrors(t *testing.T) {
	const budgetsError = "sure: GET /api/v1/budgets: "
	const budgetError = "sure: GET /api/v1/budgets/{id}: "
	const sheetError = "sure: GET /api/v1/balance_sheet: "
	budgets := func(t *testing.T) string { return readFile(t, "testdata/sure/budgets.json") }
	budget := func(t *testing.T) string { return readFile(t, "testdata/sure/budget.json") }
	sheet := func(t *testing.T) string { return readFile(t, "testdata/sure/balance-sheet.json") }
	marker := `"` + bodyMarker + `"`
	for _, tc := range []struct {
		name      string
		answers   func(t *testing.T) map[string]string
		fields    []string
		wantError string
	}{
		{"a wrong or revoked key: 401", nil, []string{"spent"}, budgetsError + "401 Unauthorized"},
		{"a wrong key, for the balance sheet", nil, []string{"net_worth"}, sheetError + "401 Unauthorized"},
		{"no budget this month yet", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets-none-current.json")}
		}, []string{"spent"}, budgetsError + "no current household budget"},
		{"only a personal budget this month", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets-personal-only.json"), surePersonal: budget(t)}
		}, []string{"spent"}, budgetsError + "no current household budget"},
		{"budgets without their owner: Sure before 2026.11.30", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets-without-owner.json"), sureHousehold: budget(t)}
		}, []string{"spent"}, budgetsError + "a budget lacks its owner: Sure is older than 2026.11.30"},
		{"two current household budgets", func(t *testing.T) map[string]string {
			two := strings.Replace(budgets(t), `"owner": {`+"\n"+`        "id"`, `"owner": null, "x": {`+"\n"+`        "id"`, 1)
			return map[string]string{sureBudgetsPath: two}
		}, []string{"spent"}, budgetsError + "more than one current household budget"},
		{"a list without budgets", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: `{"error":` + marker + `}`}
		}, []string{"spent"}, budgetsError + "the answer has no list of budgets"},
		{"an id that is not a UUID", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: strings.Replace(budgets(t), "0b5e2f7c-8d1a-4c3e-9f60-2a7b4d9e1c35", "../"+bodyMarker, 1)}
		}, []string{"spent"}, budgetsError + "the current household budget's id is not a UUID"},
		{"the budget gone since the list: 404", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t)}
		}, []string{"spent"}, budgetError + "404 Not Found"},
		{"a figure missing", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t), sureHousehold: strings.Replace(budget(t), `"actual_spending_cents"`, `"x"`, 1)}
		}, []string{"spent"}, budgetError + "actual_spending_cents is missing"},
		{"cents as a decimal", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t), sureHousehold: strings.Replace(budget(t), "987000", "9870.5", 1)}
		}, []string{"income"}, budgetError + "json: cannot unmarshal number 9870.5"},
		{"cents past int64", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t), sureHousehold: strings.Replace(budget(t), "987000", "9223372036854775808", 1)}
		}, []string{"income"}, budgetError + "json: cannot unmarshal number 9223372036854775808"},
		{"cents as text", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t), sureHousehold: strings.Replace(budget(t), "987000", marker, 1)}
		}, []string{"income"}, budgetError + "json: cannot unmarshal string"},
		{"a currency that is not a code", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: budgets(t), sureHousehold: strings.Replace(budget(t), `"PLN"`, `"zł"`, 1)}
		}, []string{"income"}, budgetError + "the currency is not a currency code"},
		{"a budget without current", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: strings.Replace(budgets(t), `"current": true`, `"x": true`, 1), sureHousehold: budget(t)}
		}, []string{"spent"}, budgetsError + "a budget lacks current"},
		{"left with no amount set", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets-not-set.json"), sureHousehold: readFile(t, "testdata/sure/budget-not-set.json")}
		}, []string{"spent", "left"}, budgetError + "the current household budget has no amount set"},
		{"the budget with no amount set", func(t *testing.T) map[string]string {
			return map[string]string{sureBudgetsPath: readFile(t, "testdata/sure/budgets-not-set.json")}
		}, []string{"budget"}, budgetsError + "the current household budget has no amount set"},
		{"an amount missing from the balance sheet", func(t *testing.T) map[string]string {
			return map[string]string{sureBalanceSheetPath: strings.Replace(sheet(t), `"assets"`, `"x"`, 1)}
		}, []string{"assets"}, sheetError + "assets is missing"},
		{"an amount that is not a decimal", func(t *testing.T) map[string]string {
			return map[string]string{sureBalanceSheetPath: strings.Replace(sheet(t), `"1521450.0"`, `"1.5e6"`, 1)}
		}, []string{"net_worth"}, sheetError + "net_worth.amount is not a decimal number"},
		{"a balance sheet's currency that is not a code", func(t *testing.T) map[string]string {
			return map[string]string{sureBalanceSheetPath: strings.Replace(sheet(t), `"currency": "PLN",`+"\n"+`    "formatted": "1 521 450,00 zł"`, `"currency": "zł",`+"\n"+`    "formatted": "1 521 450,00 zł"`, 1)}
		}, []string{"net_worth"}, sheetError + "net_worth.currency is not a currency code"},
		{"an amount as a number", func(t *testing.T) map[string]string {
			return map[string]string{sureBalanceSheetPath: strings.Replace(sheet(t), `"1521450.0"`, `1521450.0`, 1)}
		}, []string{"net_worth"}, sheetError + "json: cannot unmarshal number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var srv *httptest.Server
			if tc.answers == nil {
				srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(readFile(t, "testdata/sure/401.json")))
				}))
				t.Cleanup(srv.Close)
			} else {
				srv, _ = recordingApp(t, tc.answers(t))
			}
			got, err := sureAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret})
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantError) {
				t.Fatalf("got %+v, %v; want an error starting %q", got, err, tc.wantError)
			}
			checkErrorLeaksNothing(t, err)
		})
	}
}

// The budget is read by its id only when a figure needs what the list leaves out, and the balance
// sheet only for its own figures.
func TestSureAsksOnlyWhatTheChosenFiguresNeed(t *testing.T) {
	for _, tc := range []struct {
		fields []string
		want   []string
	}{
		{[]string{"spent", "income", "net_worth"}, []string{sureBalanceSheetPath, sureBudgetsPath + "?per_page=100", sureHousehold}},
		{[]string{"left"}, []string{sureBudgetsPath + "?per_page=100", sureHousehold}},
		{[]string{"budget"}, []string{sureBudgetsPath + "?per_page=100"}},
		{[]string{"net_worth", "assets", "liabilities"}, []string{sureBalanceSheetPath}},
	} {
		t.Run(strings.Join(tc.fields, ","), func(t *testing.T) {
			srv, asked := sureApp(t, "budgets.json", "budget.json", "balance-sheet.json")
			if _, err := sureAt(t, srv.URL, tc.fields...).Fetch(context.Background(), testClient(), nil); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, r := range asked() {
				got = append(got, r.URL.RequestURI())
			}
			if slices.Sort(got); !slices.Equal(got, slices.Sorted(slices.Values(tc.want))) {
				t.Errorf("asked %v, want %v", got, tc.want)
			}
		})
	}
}

// Each answer waits until both requests have arrived, so a widget that asked one after the other
// would time out here.
func TestSureAsksTheBalanceSheetAlongsideTheBudgets(t *testing.T) {
	srv := answersAtOnceApp(t, map[string]string{
		sureBudgetsPath:      readFile(t, "testdata/sure/budgets.json"),
		sureBalanceSheetPath: readFile(t, "testdata/sure/balance-sheet.json"),
	})
	if _, err := sureAt(t, srv.URL, "budget", "net_worth").Fetch(context.Background(), testClient(), nil); err != nil {
		t.Errorf("the requests did not run at once: %v", err)
	}
}

func TestSureSendsTheKeyOnlyInItsHeader(t *testing.T) {
	srv, asked := sureApp(t, "budgets.json", "budget.json", "balance-sheet.json")
	if _, err := sureAt(t, srv.URL, "spent", "net_worth").Fetch(context.Background(), testClient(), map[string]string{"api_key": requestSecret}); err != nil {
		t.Fatal(err)
	}
	for _, r := range asked() {
		if got := r.Header.Get("X-Api-Key"); got != requestSecret {
			t.Errorf("%s: X-Api-Key %q", r.URL.Path, got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("%s: Authorization %q", r.URL.Path, got)
		}
		if strings.Contains(r.URL.String(), requestSecret) {
			t.Errorf("the address %q holds the key", r.URL)
		}
	}
}

func TestSurePlaceholderHasTheChosenLabelsWithoutValues(t *testing.T) {
	want := []Field{
		{Label: "widget.sure.net_worth", Unit: Money},
		{Label: "widget.sure.spent", Unit: Money, Bar: true},
	}
	if got := sureAt(t, "http://sure", "net_worth", "spent").Placeholder(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
