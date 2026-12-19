package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
)

// sure reads one person's money in Sure: this month's household budget and the balance sheet. A
// key sees what its user sees, and even the household budget counts only the accounts that user
// counts in their finances, so the tile is personal. What each figure means: docs/widgets/sure.md.
type sure struct {
	url   string
	shown []string // names from sureMenu
}

const (
	sureBudgetsPath      = "/api/v1/budgets"
	sureBudgetPath       = "/api/v1/budgets/{id}" // as errors name it; the id comes from the list
	sureBalanceSheetPath = "/api/v1/balance_sheet"
)

// sureMenu is what each name of the config's fields shows, and the answer it is read from. Only
// spent, income and left need the budget read by its id: the list leaves out what was spent.
var sureMenu = map[string]sureFigure{
	"spent":       {label: "widget.sure.spent", path: sureBudgetPath},
	"income":      {label: "widget.sure.income", path: sureBudgetPath},
	"left":        {label: "widget.sure.left", path: sureBudgetPath},
	"budget":      {label: "widget.sure.budget", path: sureBudgetsPath},
	"net_worth":   {label: "widget.sure.net_worth", path: sureBalanceSheetPath},
	"assets":      {label: "widget.sure.assets", path: sureBalanceSheetPath},
	"liabilities": {label: "widget.sure.liabilities", path: sureBalanceSheetPath},
}

type sureFigure struct {
	label string // i18n key
	path  string
}

const sureOverBudget = "widget.sure.over_budget_warn"

func (w sure) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	month, sheet, err := w.ask(ctx, client, http.Header{"X-Api-Key": {secrets["api_key"]}})
	if err != nil {
		return nil, fmt.Errorf("sure: %w", err)
	}
	fields := w.Placeholder()
	for i, name := range w.shown {
		var err error
		if sureMenu[name].path == sureBalanceSheetPath {
			err = sheet.fill(&fields[i], name)
		} else {
			err = month.fill(&fields[i], name)
		}
		if err != nil {
			return nil, fmt.Errorf("sure: %w", err)
		}
	}
	return fields, nil
}

func (w sure) Placeholder() []Field {
	fields := make([]Field, len(w.shown))
	for i, name := range w.shown {
		fields[i] = Field{Label: sureMenu[name].label, Unit: Money, Bar: name == "spent"}
	}
	return fields
}

// ask reads the balance sheet while it finds the budget. When both fail, the error is always the
// budget's.
func (w sure) ask(ctx context.Context, client *http.Client, header http.Header) (sureMonth, sureBalanceSheet, error) {
	var month sureMonth
	var sheet sureBalanceSheet
	var monthErr, sheetErr error
	var wg sync.WaitGroup
	if w.needs(sureBudgetsPath) || w.needs(sureBudgetPath) {
		wg.Go(func() { month, monthErr = w.month(ctx, client, header) })
	}
	if w.needs(sureBalanceSheetPath) {
		wg.Go(func() { sheetErr = getJSON(ctx, client, w.url, sureBalanceSheetPath, header, &sheet) })
	}
	wg.Wait()
	for _, err := range []error{monthErr, sheetErr} {
		if err != nil {
			return sureMonth{}, sureBalanceSheet{}, err
		}
	}
	return month, sheet, nil
}

func (w sure) needs(path string) bool {
	return slices.ContainsFunc(w.shown, func(name string) bool { return sureMenu[name].path == path })
}

// sureMonth is the month's household budget, from the list or, with what was spent, read by its id.
type sureMonth struct {
	where string // the request it was read from, for errors
	sureBudget
}

// Pointers and raw values tell a missing field from a zero or a null.
type sureBudget struct {
	ID       *string         `json:"id"`
	Owner    json.RawMessage `json:"owner"` // null for the household budget; missing before 2026.11.30
	Currency *string         `json:"currency"`
	Current  *bool           `json:"current"`
	Budgeted json.RawMessage `json:"budgeted_spending_cents"` // null while no amount is set
	Spent    *int64          `json:"actual_spending_cents"`   // the rest only when read by its id
	Income   *int64          `json:"actual_income_cents"`
	Left     *int64          `json:"available_to_spend_cents"`
}

// sureID is the form of a budget's id, checked before it goes into a path.
var sureID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// month finds the current household budget in the list, then reads it by its id when a figure
// needs what was spent.
func (w sure) month(ctx context.Context, client *http.Client, header http.Header) (sureMonth, error) {
	var list struct {
		Budgets []sureBudget `json:"budgets"` // null or missing leaves it nil
	}
	if err := getJSONQuery(ctx, client, w.url, sureBudgetsPath, url.Values{"per_page": {"100"}}, header, &list); err != nil {
		return sureMonth{}, err
	}
	budget, err := household(list.Budgets)
	if err != nil {
		return sureMonth{}, fmt.Errorf("GET %s: %w", sureBudgetsPath, err)
	}
	if !w.needs(sureBudgetPath) {
		return sureMonth{where: sureBudgetsPath, sureBudget: budget}, nil
	}
	req, err := newRequest(ctx, http.MethodGet, w.url, sureBudgetsPath+"/"+*budget.ID, nil, nil, header)
	if err != nil {
		return sureMonth{}, err
	}
	var read sureBudget
	if err := send(client, req, sureBudgetPath, &read); err != nil {
		return sureMonth{}, err
	}
	return sureMonth{where: sureBudgetPath, sureBudget: read}, nil
}

// household picks the current budget without an owner. A key also sees its user's own budget and
// those shared with them, which count only their owners' accounts.
func household(budgets []sureBudget) (sureBudget, error) {
	if budgets == nil {
		return sureBudget{}, errors.New("the answer has no list of budgets")
	}
	var found []sureBudget
	for _, b := range budgets {
		if b.Owner == nil {
			return sureBudget{}, errors.New("a budget lacks its owner: Sure is older than 2026.11.30")
		}
		if b.Current == nil {
			return sureBudget{}, errors.New("a budget lacks current")
		}
		if *b.Current && string(b.Owner) == "null" {
			found = append(found, b)
		}
	}
	switch {
	case len(found) == 0:
		return sureBudget{}, errors.New("no current household budget: Sure makes a month's budget when someone opens Budgets")
	case len(found) > 1:
		return sureBudget{}, errors.New("more than one current household budget")
	case found[0].ID == nil || !sureID.MatchString(*found[0].ID):
		return sureBudget{}, errors.New("the current household budget's id is not a UUID")
	}
	return found[0], nil
}

// fill sets f to the month's figure name. The warnings compare whole minor units, before any
// division.
func (m sureMonth) fill(f *Field, name string) error {
	if m.Currency == nil || !sureCurrency.MatchString(*m.Currency) {
		return fmt.Errorf("GET %s: the currency is not a currency code", m.where)
	}
	budgeted, set, err := m.budgeted()
	if err != nil {
		return fmt.Errorf("GET %s: %w", m.where, err)
	}
	if !set && (name == "left" || name == "budget") {
		return fmt.Errorf("GET %s: the current household budget has no amount set", m.where)
	}
	cents, err := m.cents(name, budgeted)
	if err != nil {
		return fmt.Errorf("GET %s: %w", m.where, err)
	}
	f.Value, f.Currency = sureAmount(cents, *m.Currency), *m.Currency
	switch name {
	case "spent":
		f.Whole = sureAmount(budgeted, *m.Currency) // 0 while no amount is set: an empty bar
		f.Warn, f.WarnWords = set && cents > budgeted, sureOverBudget
	case "left":
		f.Warn, f.WarnWords = cents < 0, sureOverBudget
	}
	return nil
}

// cents is the figure name in minor units.
func (b sureBudget) cents(name string, budgeted int64) (int64, error) {
	var n *int64
	var key string
	switch name {
	case "budget":
		return budgeted, nil
	case "spent":
		n, key = b.Spent, "actual_spending_cents"
	case "income":
		n, key = b.Income, "actual_income_cents"
	case "left":
		n, key = b.Left, "available_to_spend_cents"
	}
	if n == nil {
		return 0, errors.New(key + " is missing")
	}
	return *n, nil
}

// budgeted is the budget's amount in minor units; set is false while none is set.
func (b sureBudget) budgeted() (cents int64, set bool, err error) {
	switch string(b.Budgeted) {
	case "":
		return 0, false, errors.New("budgeted_spending_cents is missing")
	case "null":
		return 0, false, nil
	}
	if err := json.Unmarshal(b.Budgeted, &cents); err != nil {
		return 0, false, err
	}
	return cents, true, nil
}

// sureCurrency is a code of Sure's table: ISO 4217's, and a few of four letters (USDC, DOGE).
var sureCurrency = regexp.MustCompile(`^[A-Z]{3,4}$`)

// sureAmount turns minor units into the currency's own.
func sureAmount(cents int64, currency string) float64 {
	units, ok := sureMinorUnits[currency]
	if !ok {
		units = 100
	}
	return float64(cents) / units
}

// sureMinorUnits are the currencies Sure doesn't count in hundredths, from its own table
// (config/currencies.yml, 2026.12.9). It is not ISO 4217's: HUF counts whole forints. Check it
// against that file when Sure changes it.
var sureMinorUnits = map[string]float64{
	"BIF": 1, "BYR": 1, "CLP": 1, "DJF": 1, "GBX": 1, "GNF": 1, "HUF": 1, "ISK": 1, "JPY": 1, "KMF": 1,
	"KRW": 1, "PYG": 1, "RWF": 1, "UGX": 1, "VND": 1, "VUV": 1, "XAF": 1, "XAG": 1, "XAU": 1, "XBA": 1,
	"XBB": 1, "XBC": 1, "XBD": 1, "XDR": 1, "XOF": 1, "XPD": 1, "XPF": 1, "XPT": 1, "XTS": 1,
	"MGA": 5, "MRU": 5,
	"BHD": 1000, "IQD": 1000, "JOD": 1000, "KWD": 1000, "LYD": 1000, "OMR": 1000, "TND": 1000,
	"CLF": 10_000,
	"BTC": 1e8, "DOGE": 1e8,
	"ETH": 1e18,
}

// Sure writes the balance sheet's amounts as decimal text ("1521450.0"), each with its currency.
type sureBalanceSheet struct {
	NetWorth    *sureMoney `json:"net_worth"`
	Assets      *sureMoney `json:"assets"`
	Liabilities *sureMoney `json:"liabilities"`
}

type sureMoney struct {
	Amount   *string `json:"amount"`
	Currency *string `json:"currency"`
}

var sureDecimal = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// fill sets f to the balance sheet's figure name, whose key in the answer is the same name.
func (s sureBalanceSheet) fill(f *Field, name string) error {
	const where = "GET " + sureBalanceSheetPath + ": "
	m := map[string]*sureMoney{"net_worth": s.NetWorth, "assets": s.Assets, "liabilities": s.Liabilities}[name]
	switch {
	case m == nil || m.Amount == nil:
		return errors.New(where + name + " is missing")
	case !sureDecimal.MatchString(*m.Amount):
		return errors.New(where + name + ".amount is not a decimal number")
	case m.Currency == nil || !sureCurrency.MatchString(*m.Currency):
		return errors.New(where + name + ".currency is not a currency code")
	}
	amount, err := strconv.ParseFloat(*m.Amount, 64)
	if err != nil {
		return errors.New(where + name + ".amount is not a decimal number")
	}
	f.Value, f.Currency = amount, *m.Currency
	return nil
}
