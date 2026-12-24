package notifications

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	keep     = 50       // the newest messages kept of a source; the full list names it (notifications.ts)
	maxLine  = 64 << 10 // a longer line is skipped, so no message can fill the server's memory
	maxRead  = 64 << 20 // of one answer: ntfy before 2.28 sends all it keeps, however much
	maxTitle = 256      // characters
	maxText  = 4096     // bytes, ntfy's own default limit
	maxTags  = 20
)

// history is what Porch knows of a source: its newest messages, oldest first, and the time of the
// newest event it has read.
type history struct {
	messages []message
	newest   int64
}

type message struct {
	topic, sequence string // together they name the message across its updates
	time, expires   int64  // Unix time; expires is 0 when ntfy does not say
	title, text     string
	link            string
	priority        int
	tags            []string
}

func (m message) expired(now time.Time) bool { return m.expires != 0 && m.expires <= now.Unix() }

// event is a line of ntfy's answer, with the keys Porch uses.
type event struct {
	ID         string   `json:"id"`
	SequenceID string   `json:"sequence_id"` // left out while it is the id
	Event      string   `json:"event"`
	Topic      string   `json:"topic"`
	Time       int64    `json:"time"`
	Expires    int64    `json:"expires"`
	Title      string   `json:"title"`
	Message    string   `json:"message"`
	Priority   int      `json:"priority"`
	Click      string   `json:"click"`
	Tags       []string `json:"tags"`
}

// errNotNtfy never quotes the answer, which may hold a message.
var errNotNtfy = errors.New("the answer is not ntfy's")

// read applies an answer's lines, oldest first, as they arrive. skipped: a line was too long. cut:
// the answer was longer than maxRead; the next read goes on from there. An empty answer means no
// messages, but one of too long lines alone is some other page.
func (h *history) read(answer io.Reader) (skipped, cut bool, err error) {
	limited := &io.LimitedReader{R: answer, N: maxRead}
	lines := bufio.NewReaderSize(limited, maxLine)
	events := 0
	for {
		line, err := lines.ReadSlice('\n')
		for errors.Is(err, bufio.ErrBufferFull) {
			skipped, line = true, nil
			_, err = lines.ReadSlice('\n')
		}
		if err != nil && err != io.EOF {
			return skipped, false, errors.New("the answer broke off")
		}
		cut = err == io.EOF && limited.N == 0
		if !cut && len(bytes.TrimSpace(line)) > 0 { // when cut, the last line may be half of one
			var e event
			if json.Unmarshal(line, &e) != nil || e.Event == "" {
				return skipped, false, errNotNtfy
			}
			h.apply(e)
			events++
		}
		if err == io.EOF && skipped && events == 0 {
			return skipped, cut, errNotNtfy
		}
		if err == io.EOF {
			return skipped, cut, nil
		}
	}
}

// apply puts a message in place of its earlier versions. ntfy tells of one deleted, or cleared (read
// and dismissed), with an event of the same sequence. Reading an event again changes nothing.
func (h *history) apply(e event) {
	if e.Event != "message" && e.Event != "message_delete" && e.Event != "message_clear" {
		return // open, keepalive and what later versions add
	}
	h.newest = max(h.newest, e.Time)
	sequence := cmp.Or(e.SequenceID, e.ID)
	h.messages = slices.DeleteFunc(h.messages, func(m message) bool { return m.topic == e.Topic && m.sequence == sequence })
	if e.Event != "message" {
		return
	}
	h.messages = append(h.messages, message{
		topic: e.Topic, sequence: sequence, time: e.Time, expires: e.Expires,
		title: clipTitle(strings.TrimSpace(e.Title)), text: clipText(e.Message),
		link: safeLink(e.Click), priority: cmp.Or(e.Priority, 3), tags: clipTags(e.Tags),
	})
	if len(h.messages) > keep {
		h.messages = slices.Delete(h.messages, 0, 1)
	}
}

func clipTitle(s string) string {
	if r := []rune(s); len(r) > maxTitle {
		return string(r[:maxTitle])
	}
	return s
}

func clipTags(tags []string) []string {
	var out []string
	for _, tag := range tags[:min(len(tags), maxTags)] {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, clipTitle(tag))
		}
	}
	return out
}

func clipText(s string) string {
	if len(s) > maxText {
		return strings.ToValidUTF8(s[:maxText], "") // the cut may split a character
	}
	return s
}

// safeLink is address when a browser may open it, else "". ntfy lets a message open any address:
// javascript:, an app's own scheme, or a host hidden behind a user name.
func safeLink(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return address
}
