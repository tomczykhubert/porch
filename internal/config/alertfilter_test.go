package config

import (
	"reflect"
	"slices"
	"testing"
)

// alertFilterSrc is a config with one Alertmanager widget whose filter key is written as filter,
// on its own lines: the key on line 9, a block list's first item on line 10.
func alertFilterSrc(filter string) string {
	return "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: Alerts\n            url: https://alerts.example.com\n" +
		"            widget:\n              filter:" + filter + "\n              type: alertmanager\n              url: http://alertmanager:9093\n"
}

// A matcher is taken as written, and in the order written: the text is what Alertmanager gets.
func TestAlertFilterTakesMatchersAsWritten(t *testing.T) {
	want := []string{`severity!="none"`, `alertname=~"Watchdog|InfoInhibitor"`, `team="a b"`, `job=""`,
		`summary=~"say \"hi\""`, `_x="y"`, `path=~"C:\\\\temp"`}
	src := alertFilterSrc("\n                - 'severity!=\"none\"'\n                - 'alertname=~\"Watchdog|InfoInhibitor\"'\n" +
		"                - 'team=\"a b\"'\n                - 'job=\"\"'\n                - 'summary=~\"say \\\"hi\\\"\"'\n" +
		"                - '_x=\"y\"'\n                - 'path=~\"C:\\\\\\\\temp\"'")
	c, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Tabs[0].Groups[0].Tiles[0].Widget.Alertmanager.Filter; !slices.Equal(got, want) {
		t.Errorf("filter %q, want %q", got, want)
	}
}

// Each mistake is reported at its item, with what is wrong and, where it is clear, the fix.
func TestAlertFilterErrors(t *testing.T) {
	const path = "tabs[0].groups[0].tiles[0].widget.filter"
	for _, tc := range []struct {
		name, filter string
		want         []Error
	}{
		{"a label name alone", " ['severity']",
			[]Error{{9, 24, path + "[0]", `"severity": after the label name, want one of = != =~ !~ (no spaces)`}}},
		{"a value without quotes", " ['severity!=none']",
			[]Error{{9, 24, path + "[0]", `"severity!=none": the value goes in double quotes: severity!="none"`}}},
		{"a value in single quotes", ` ["severity!='none'"]`,
			[]Error{{9, 24, path + "[0]", `"severity!='none'": the value goes in double quotes: severity!="none"`}}},
		{"a value in backquotes", " ['severity=~`a|b`']",
			[]Error{{9, 24, path + "[0]", "\"severity=~`a|b`\": the value goes in double quotes: severity=~\"a|b\""}}},
		{"braces", ` ['{severity!="none"}']`,
			[]Error{{9, 24, path + "[0]", `"{severity!=\"none\"}": one matcher per item, without braces`}}},
		{"two matchers in one item", ` ['severity!="none",job="x"']`,
			[]Error{{9, 24, path + "[0]", `"severity!=\"none\",job=\"x\"": one matcher per item: write each as its own item`}}},
		{"a quoted label name", ` ['"severity"="x"']`,
			[]Error{{9, 24, path + "[0]", `"\"severity\"=\"x\"": a label name is letters, digits and _, not starting with a digit`}}},
		{"a label name starting with a digit", ` ['1a="x"']`,
			[]Error{{9, 24, path + "[0]", `"1a=\"x\"": a label name is letters, digits and _, not starting with a digit`}}},
		{"spaces around the operator", ` ['severity != "none"']`,
			[]Error{{9, 24, path + "[0]", `"severity != \"none\"": after the label name, want one of = != =~ !~ (no spaces)`}}},
		{"a regex that does not compile", ` ['alertname=~"Disk("']`,
			[]Error{{9, 24, path + "[0]", `"alertname=~\"Disk(\"": the regex "Disk(" does not compile: missing closing )`}}},
		{"no closing quote", ` ['severity="none']`,
			[]Error{{9, 24, path + "[0]", `"severity=\"none": the value's closing quote is missing`}}},
		{"a backslash that starts no escape", ` ['instance=~"host\d+"']`,
			[]Error{{9, 24, path + "[0]", `"instance=~\"host\\d+\"": a \ in the value starts no escape; write \\ for a backslash, as in \\d`}}},
		{"the second item wrong, the first right", "\n                - 'severity!=\"none\"'\n                - 'job=x'",
			[]Error{{11, 19, path + "[1]", `"job=x": the value goes in double quotes: job="x"`}}},
		{"an empty list", " []",
			[]Error{{9, 23, path, "lists no matcher; leave the key out to count every alert"}}},
		{"text, not a list", ` 'severity!="none"'`,
			[]Error{{9, 23, path, `expected a list, got "severity!=\"none\""`}}},
		{"an empty item", " [~]",
			[]Error{{9, 24, path + "[0]", `expected a matcher, got "~"`}}},
		{"a mapping as an item", " [{severity: none}]",
			[]Error{{9, 24, path + "[0]", "expected text, got a mapping (key: value)"}}},
		// A plain scalar in a flow list ends at a comma, so a value holding one splits in two;
		// the docs advise a block list with each item in single quotes.
		{"a comma in a flow list's plain item", ` [alertname=~"a,b"]`,
			[]Error{
				{9, 24, path + "[0]", `"alertname=~\"a": the value's closing quote is missing`},
				{9, 38, path + "[1]", `"b\"": after the label name, want one of = != =~ !~ (no spaces)`},
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseErrors(t, alertFilterSrc(tc.filter)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
