package config

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// AlertFilter is an Alertmanager widget's matchers, in Alertmanager's own syntax. Each is checked
// as the file is read: a refused request's answer is never logged
// (docs/development/decisions/widget-apps.md).
type AlertFilter []string

// An empty list is an error: it reads as if it counted no alert, while leaving the key out
// counts every one.
func (f *AlertFilter) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	before := len(d.errs)
	d.decodeList(reflect.ValueOf(f).Elem(), n, path)
	if len(d.errs) > before {
		return
	}
	if len(*f) == 0 {
		d.errorf(n, path, "lists no matcher; leave the key out to count every alert")
		return
	}
	for i, matcher := range *f {
		item, p := resolveAlias(n.Content[i]), fmt.Sprintf("%s[%d]", path, i)
		if matcher == "" { // an empty value, as `~` or ""
			d.errorf(item, p, "expected a matcher, got %s", describe(item))
			continue
		}
		if err := checkMatcher(matcher); err != nil {
			d.errorf(item, p, "%q: %s", matcher, err)
		}
	}
}

// Longest first, so "=~" is not read as "=" and a value starting with "~".
var matcherOperators = []string{"=~", "!~", "!=", "="}

var (
	errOperator = errors.New("after the label name, want one of = != =~ !~ (no spaces)")
	errSpaces   = errors.New("no spaces around the operator or after the value")
)

// checkMatcher accepts only the escapes every Alertmanager parser reads alike, and anchors a regex
// at both ends as Alertmanager does. Quoted label names (Alertmanager's UTF-8 names) are refused.
func checkMatcher(s string) error {
	if strings.HasPrefix(s, "{") {
		return errors.New("one matcher per item, without braces")
	}
	name := labelName(s)
	if name == "" {
		return errors.New("a label name is letters, digits and _, not starting with a digit")
	}
	rest := s[len(name):]
	var op string
	for _, o := range matcherOperators {
		if strings.HasPrefix(rest, o) {
			op = o
			break
		}
	}
	if op == "" {
		return errOperator
	}
	value, err := matcherValue(name, op, rest[len(op):])
	if err != nil {
		return err
	}
	if op == "=~" || op == "!~" {
		if _, err := regexp.Compile("^(?:" + value + ")$"); err != nil {
			reason := err.Error()
			var re *syntax.Error
			if errors.As(err, &re) {
				reason = string(re.Code)
			}
			return fmt.Errorf("the regex %q does not compile: %s", value, reason)
		}
	}
	return nil
}

// labelName returns the label name s starts with.
func labelName(s string) string {
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
		if !letter && (i == 0 || r < '0' || r > '9') {
			return s[:i]
		}
	}
	return s
}

// matcherValue unquotes the value that follows a matcher's operator.
func matcherValue(name, op, quoted string) (string, error) {
	switch {
	case startsWithSpace(quoted):
		return "", errSpaces
	case startsWithAny(quoted, "=!~"): // a=="x", a=!"x": a second operator
		return "", errOperator
	case !strings.HasPrefix(quoted, `"`):
		return "", fmt.Errorf("the value goes in double quotes: %s%s%q", name, op, strings.Trim(quoted, "'`"))
	}
	switch end := closingQuote(quoted); {
	case end < 0:
		return "", errors.New("the value's closing quote is missing")
	case startsWithSpace(quoted[end+1:]):
		return "", errSpaces
	case end != len(quoted)-1:
		return "", errors.New("one matcher per item: write each as its own item")
	}
	return unquoteValue(quoted[1 : len(quoted)-1])
}

// unquoteValue accepts only the escapes \\, \" and \n. Alertmanager's classic parser, which its
// default mode prefers, keeps the backslash of any other: \x41 would match the text \x41 there and
// "A" in Go, with no error anywhere.
func unquoteValue(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\n':
			return "", errors.New(`the value holds a line break; write it as \n`)
		case c != '\\':
			b.WriteByte(c)
		default: // closingQuote leaves no \ at the end
			i++
			switch escaped, _ := utf8.DecodeRuneInString(s[i:]); escaped {
			case '\\', '"':
				b.WriteRune(escaped)
			case 'n':
				b.WriteByte('\n')
			default:
				return "", fmt.Errorf(`\%c is not an escape every Alertmanager reads alike: only \\, \" and \n are; write \\ for a backslash, as in \\d`, escaped)
			}
		}
	}
	return b.String(), nil
}

func startsWithSpace(s string) bool {
	return startsWithAny(s, " \t\r\n")
}

func startsWithAny(s, chars string) bool {
	return s != "" && strings.IndexByte(chars, s[0]) >= 0
}

// closingQuote returns where the quoted text s starts with ends, or -1.
func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

func (AlertFilter) jsonSchema() map[string]any {
	return map[string]any{
		"type":     "array",
		"items":    map[string]any{"type": "string", "pattern": `^[A-Za-z_][A-Za-z0-9_]*(=|!=|=~|!~)"([^"\\\n]|\\[\\"n])*"$`},
		"minItems": 1,
	}
}
