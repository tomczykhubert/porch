package notifications

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOnlyTheNewestMessagesAreKept(t *testing.T) {
	var body strings.Builder
	for i := range 60 {
		body.WriteString(line(map[string]any{"id": fmt.Sprint(i), "time": i + 1, "title": fmt.Sprint(i)}))
	}
	h := history{}
	if _, _, err := h.read(strings.NewReader(body.String())); err != nil {
		t.Fatal(err)
	}
	if len(h.messages) != keep || h.messages[0].title != "10" || h.newest != 60 {
		t.Errorf("%d messages from %q, newest %d", len(h.messages), h.messages[0].title, h.newest)
	}
}

func TestALineOver64KiBIsSkipped(t *testing.T) {
	h := history{}
	body := line(map[string]any{"id": "a", "time": 1}) + line(map[string]any{"id": "b", "time": 2, "message": strings.Repeat("x", 3*maxLine)}) + line(map[string]any{"id": "c", "time": 3})
	skipped, cut, err := h.read(strings.NewReader(body))
	if !skipped || cut || err != nil || len(h.messages) != 2 || h.messages[1].sequence != "c" {
		t.Errorf("skipped %v, cut %v, %v: %d messages", skipped, cut, err, len(h.messages))
	}
}

func TestAPageOnOneLongLineIsNotAnEmptyAnswer(t *testing.T) {
	page := "<html>" + strings.Repeat("x", 2*maxLine)
	for name, answer := range map[string]io.Reader{"a page": strings.NewReader(page), "an endless page": &endless{line: page}} {
		if _, _, err := new(history).read(answer); err == nil {
			t.Errorf("%s was read as ntfy's answer", name)
		}
	}
}

// endless repeats one line forever and counts what was read of it.
type endless struct {
	line string
	read int
}

func (e *endless) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		n += copy(p[n:], e.line[(e.read+n)%len(e.line):])
	}
	e.read += n
	return n, nil
}

func TestAnAnswerIsReadUpTo64MiB(t *testing.T) {
	h := history{}
	answer := &endless{line: line(map[string]any{"id": "a", "time": 5, "message": strings.Repeat("x", 60_000)})}
	_, cut, err := h.read(io.Reader(answer))
	if !cut || err != nil || answer.read != maxRead || h.newest != 5 || len(h.messages) != 1 {
		t.Errorf("cut %v, %v: read %d bytes, newest %d, %d messages", cut, err, answer.read, h.newest, len(h.messages))
	}
}

func TestEvents(t *testing.T) {
	a := line(map[string]any{"id": "a", "time": 1, "title": "A"})
	for _, tc := range []struct{ name, then, want string }{
		{"the same message again", a, "A"},
		{"an update", line(map[string]any{"id": "b", "sequence_id": "a", "time": 2, "title": "B"}), "B"},
		{"a deletion", line(map[string]any{"id": "b", "sequence_id": "a", "time": 2, "event": "message_delete"}), ""},
		{"a clear", line(map[string]any{"id": "b", "sequence_id": "a", "time": 2, "event": "message_clear"}), ""},
		{"the same sequence in another topic", line(map[string]any{"id": "b", "sequence_id": "a", "topic": "other", "time": 2, "event": "message_delete"}), "A"},
		{"an event of no message", line(map[string]any{"id": "b", "time": 2, "event": "keepalive"}), "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := history{}
			if _, _, err := h.read(strings.NewReader(a + tc.then)); err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, m := range h.messages {
				got += m.title
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLongTextIsCutBetweenCharacters(t *testing.T) {
	if got := clipTitle(strings.Repeat("ż", 300)); utf8.RuneCountInString(got) != 256 {
		t.Errorf("title of %d characters", utf8.RuneCountInString(got))
	}
	if got := clipText("a" + strings.Repeat("ż", 3000)); len(got) != 4095 || !utf8.ValidString(got) {
		t.Errorf("message of %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
}

func TestSafeLink(t *testing.T) {
	for address, safe := range map[string]bool{
		"https://nas.example.com/x?y=1#z":               true,
		"http://192.168.1.2:8080":                       true,
		"HTTPS://nas.example.com":                       true,
		"":                                              false,
		"javascript:alert(1)":                           false,
		"mailto:a@example.com":                          false,
		"nas.example.com":                               false,
		"//nas.example.com":                             false,
		"https:///path":                                 false,
		"https://:8080/":                                false,
		"https://bank.example@evil.example":             false,
		"https://a:b@nas.example.com":                   false,
		" https://nas.example.com":                      false,
		"https://nas.example.com/\njavascript:alert(1)": false,
	} {
		if got := safeLink(address); (got != "") != safe {
			t.Errorf("%q: %q, want safe %v", address, got, safe)
		}
	}
}
