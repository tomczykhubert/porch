package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// alertFilterSrc is a config with one Alertmanager widget whose filter key is written as filter,
// on its own lines: the key on line 9, a block list's first item on line 10.
func alertFilterSrc(filter string) string {
	return "version: 1\ntabs:\n  - name: Home\n    groups:\n      - tiles:\n          - name: Alerts\n            url: https://alerts.example.com\n" +
		"            widget:\n              filter:" + filter + "\n              type: alertmanager\n              url: http://alertmanager:9093\n"
}

// A matcher is taken as written, and in the order written: the text is what Alertmanager gets.
// The escapes \\, \" and \n, which every Alertmanager parser reads alike, are accepted.
func TestAlertFilterTakesMatchersAsWritten(t *testing.T) {
	want := []string{`severity!="none"`, `alertname=~"Watchdog|InfoInhibitor"`, `team="a b"`, `job=""`,
		`summary=~"say \"hi\""`, `_x="y"`, `path=~"C:\\\\temp"`, `instance=~"host\\d+"`, `text="two\nlines"`, `city="Kraków"`}
	src := alertFilterSrc("")
	for _, matcher := range want {
		src = strings.Replace(src, "\n              type:", "\n                - '"+matcher+"'\n              type:", 1)
	}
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
	// atFirst is one error at the first item of a flow list on the key's line.
	atFirst := func(msg string) []Error { return []Error{{9, 24, path + "[0]", msg}} }
	for _, tc := range []struct {
		name, filter string
		want         []Error
	}{
		{"a label name alone", " ['severity']",
			atFirst(`"severity": after the label name, want one of = != =~ !~ (no spaces)`)},
		{"a value without quotes", " ['severity!=none']",
			atFirst(`"severity!=none": the value goes in double quotes: severity!="none"`)},
		{"a value in single quotes", ` ["severity!='none'"]`,
			atFirst(`"severity!='none'": the value goes in double quotes: severity!="none"`)},
		{"a value in backquotes", " ['severity=~`a|b`']",
			atFirst("\"severity=~`a|b`\": the value goes in double quotes: severity=~\"a|b\"")},
		{"braces", ` ['{severity!="none"}']`,
			atFirst(`"{severity!=\"none\"}": one matcher per item, without braces`)},
		{"two matchers in one item", ` ['severity!="none",job="x"']`,
			atFirst(`"severity!=\"none\",job=\"x\"": one matcher per item: write each as its own item`)},
		{"a quoted label name", ` ['"severity"="x"']`,
			atFirst(`"\"severity\"=\"x\"": a label name is letters, digits and _, not starting with a digit`)},
		{"a label name starting with a digit", ` ['1a="x"']`,
			atFirst(`"1a=\"x\"": a label name is letters, digits and _, not starting with a digit`)},
		{"spaces around the operator", ` ['severity != "none"']`,
			atFirst(`"severity != \"none\"": after the label name, want one of = != =~ !~ (no spaces)`)},
		{"a regex that does not compile", ` ['alertname=~"Disk("']`,
			atFirst(`"alertname=~\"Disk(\"": the regex "Disk(" does not compile: missing closing )`)},
		{"no closing quote", ` ['severity="none']`,
			atFirst(`"severity=\"none": the value's closing quote is missing`)},
		{"a space after the operator", ` ['severity!= "none"']`,
			atFirst(`"severity!= \"none\"": no spaces around the operator or after the value`)},
		{"a space after the value", ` ['severity!="none" ']`,
			atFirst(`"severity!=\"none\" ": no spaces around the operator or after the value`)},
		{"two operators", ` ['a=="x"']`,
			atFirst(`"a==\"x\"": after the label name, want one of = != =~ !~ (no spaces)`)},
		{"a line break in the value", ` ["a=\"x\ny\""]`,
			atFirst(`"a=\"x\ny\"": the value holds a line break; write it as \n`)},
		// The classic parser, which Alertmanager's default mode prefers, keeps the backslash of
		// any escape but these three: \x41 would match the text \x41 there, not "A".
		{"a regex's \\d", ` ['instance=~"host\d+"']`,
			atFirst(`"instance=~\"host\\d+\"": \d is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`)},
		{"a hex escape", ` ['instance="\x41"']`,
			atFirst(`"instance=\"\\x41\"": \x is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`)},
		{"a tab escape", ` ['text="a\tb"']`,
			atFirst(`"text=\"a\\tb\"": \t is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`)},
		{"a Unicode escape", ` ['city="Krak\u00f3w"']`,
			atFirst(`"city=\"Krak\\u00f3w\"": \u is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`)},
		{"an escaped letter beyond ASCII", ` ['city="Krak\ów"']`,
			atFirst(`"city=\"Krak\\ów\"": \ó is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`)},
		{"the second item wrong, the first right", "\n                - 'severity!=\"none\"'\n                - 'job=x'",
			[]Error{{11, 19, path + "[1]", `"job=x": the value goes in double quotes: job="x"`}}},
		{"an empty list", " []",
			[]Error{{9, 23, path, "lists no matcher; leave the key out to count every alert"}}},
		{"text, not a list", ` 'severity!="none"'`,
			[]Error{{9, 23, path, `expected a list, got "severity!=\"none\""`}}},
		{"an empty item", " [~]",
			atFirst(`expected a matcher, got "~"`)},
		{"a mapping as an item", " [{severity: none}]",
			atFirst("expected text, got a mapping (key: value)")},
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
