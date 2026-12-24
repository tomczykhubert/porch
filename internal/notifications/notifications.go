// Package notifications reads the messages ntfy keeps, for the card beside the clock. It asks a
// server only while someone looks, and keeps in memory only what ntfy sent
// (docs/development/decisions/notifications.md).
package notifications

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tomczykhubert/porch/internal/api"
	"github.com/tomczykhubert/porch/internal/appclient"
	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/live"
)

const (
	ttl        = 30 * time.Second // messages read longer ago are read again when someone looks
	retryAfter = time.Minute      // the wait after a failed read
	timeout    = 10 * time.Second // of one read, its whole answer included
	// answerWait is how long Get gives the reads it starts before answering "pending".
	answerWait = time.Second
	// overlap is how far before the newest message a later read starts. ntfy publishes a scheduled
	// message some seconds after the time it gives it, so newer ones may have been read by then.
	overlap = 30 * time.Second
)

// Service keeps the messages of each source. Use New.
type Service struct {
	store   *live.Store[history]
	clients *appclient.Clients
	secrets config.SecretSource
	logger  *slog.Logger
	wait    time.Duration // answerWait; shorter in tests
	warned  sync.Map      // warnings already logged (warnOnce)
}

// New: secrets are read from src at every read, so a replaced secret file applies without a
// restart.
func New(src config.SecretSource, logger *slog.Logger) *Service {
	return &Service{
		store:   live.New[history](ttl, retryAfter),
		clients: appclient.New(src, timeout),
		secrets: src,
		logger:  logger,
		wait:    answerWait,
	}
}

// Get answers the messages of sources, which must already be limited to what the viewer may see.
// It starts the reads that are due and gives them up to s.wait, all together.
func (s *Service) Get(ctx context.Context, sources []config.NotificationSource) api.Notifications {
	out := api.Notifications{Messages: []api.Notification{}, Sources: []api.NotificationSource{}}
	if s == nil {
		return out
	}
	now := s.store.Now()
	entries := make([]live.Entry[history], len(sources))
	for i, src := range sources {
		entries[i] = s.store.Get(keyOf(src), func(ctx context.Context) (history, error) { return s.refresh(ctx, src) })
	}
	ctx, cancel := context.WithTimeout(ctx, s.wait)
	defer cancel()
	shown := map[string]bool{} // two sources may read one topic
	for i, src := range sources {
		e := entries[i]
		// After an old failure too: the read that is now running may end it.
		if stateOf(e, now) != "ok" {
			e = s.store.Await(ctx, keyOf(src))
		}
		out.Sources = append(out.Sources, api.NotificationSource{Name: src.Name, State: stateOf(e, now)})
		for _, m := range slices.Backward(e.Value.messages) {
			id := strings.Join([]string{string(src.URL), m.topic, m.sequence}, " ")
			if m.expired(now) || shown[id] {
				continue
			}
			shown[id] = true
			out.Messages = append(out.Messages, api.Notification{
				Key: publicKey(src, m), Source: src.Name, Time: m.time, Expires: m.expires,
				Title: cmp.Or(m.title, src.Name), Message: m.text, Priority: m.priority, Tags: m.tags, Link: m.link,
			})
		}
	}
	slices.SortStableFunc(out.Messages, func(a, b api.Notification) int { return cmp.Compare(b.Time, a.Time) })
	return out
}

// publicKey names a message in the browser. A digest of the topic's or the server's name would let a
// short one be guessed until the digests match, so its place among the source's topics stands for
// it: two topics may use one sequence. An urgent version has a key of its own, so it shows although
// an earlier one is hidden.
func publicKey(src config.NotificationSource, m message) string {
	digest := sha256.Sum256(fmt.Appendf(nil, "%q %d %q %t", src.Name, slices.Index(src.Topics, m.topic), m.sequence, m.priority >= 4))
	return hex.EncodeToString(digest[:6])
}

func stateOf(e live.Entry[history], now time.Time) string {
	switch {
	case e.Has && now.Sub(e.At) < ttl:
		return "ok"
	case e.Failed:
		return "unavailable"
	}
	return "pending"
}

// keyOf covers all that decides which messages a source reads, so sources for different audiences
// share one read. It names the topics, so it never leaves the server.
func keyOf(src config.NotificationSource) string {
	parts := append([]string{string(src.URL), strconv.FormatBool(src.SkipTLSVerify)}, src.Topics...)
	for _, secret := range []*config.Secret{src.Token, src.Username, src.Password, src.CA} {
		reference := ""
		if secret != nil {
			reference = secret.String()
		}
		parts = append(parts, reference)
	}
	return fmt.Sprintf("%q", parts)
}

// refresh reads what is new since the last read, or everything ntfy keeps.
func (s *Service) refresh(ctx context.Context, src config.NotificationSource) (history, error) {
	last := s.store.Peek(keyOf(src))
	h, err := s.read(ctx, src, last.Value)
	// Once per streak of failures: the operator learns why without a line every minute.
	if err != nil && !last.Failed {
		s.logger.Warn("notifications not refreshed", "source", src.Name, "err", err)
	}
	return h, err
}

func (s *Service) read(ctx context.Context, src config.NotificationSource, last history) (history, error) {
	login, err := s.login(src)
	if err != nil {
		return history{}, err
	}
	if src.SkipTLSVerify {
		s.warnOnce(src, "TLS verification is off for this source of notifications: anyone in between can read its credentials")
	}
	client, done, err := s.clients.For(src.TLS())
	if err != nil {
		return history{}, err
	}
	defer done()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addressOf(src, last), nil)
	if err != nil {
		return history{}, appclient.WithoutURL(err)
	}
	req.Header = login
	started := s.store.Now()
	res, err := appclient.WithoutRedirects(client).Do(req)
	if err != nil {
		return history{}, noAnswer(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return history{}, fmt.Errorf("ntfy answered %d %s", res.StatusCode, http.StatusText(res.StatusCode))
	}
	// A copy: h changes its list in place, and the last one stays if this read fails.
	h := history{messages: slices.Clone(last.messages), newest: last.newest}
	skipped, cut, err := h.read(res.Body)
	if err != nil {
		return history{}, err
	}
	// A message dated in the future, by ntfy's clock, must not hide what comes before that time.
	h.newest = min(h.newest, started.Unix())
	if skipped {
		s.warnOnce(src, "a message over 64 KiB is left out")
	}
	if cut {
		s.warnOnce(src, "ntfy sent over 64 MiB at once, so its messages are read in parts; ntfy 2.28 or later sends less")
	}
	return h, nil
}

// noAnswer says why a request brought no answer. Only a network or certificate error is quoted, as
// it names no more than hosts: others can quote the answer, or a redirect with the topic in it.
func noAnswer(err error) error {
	var network *net.OpError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.As(err, &network):
		return network
	case errors.As(err, &certificate):
		return certificate
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("no answer within %s", timeout)
	}
	return errors.New("the answer is not valid HTTP")
}

// addressOf asks by time, never by a message's id: once that message has expired, ntfy answers
// with everything it keeps.
func addressOf(src config.NotificationSource, last history) string {
	since := "all"
	if last.newest > 0 {
		since = strconv.FormatInt(last.newest-int64(overlap/time.Second), 10)
	}
	return strings.TrimSuffix(string(src.URL), "/") + "/" + strings.Join(src.Topics, ",") + "/json?poll=1&since=" + since
}

func (s *Service) login(src config.NotificationSource) (http.Header, error) {
	values := map[string]string{}
	for name, secret := range src.Secrets() {
		v, err := secret.Resolve(s.secrets)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		values[name] = v.Value()
	}
	switch {
	case values["token"] != "":
		return http.Header{"Authorization": {"Bearer " + values["token"]}}, nil
	case values["username"] != "":
		return appclient.BasicAuth(values["username"], values["password"]), nil
	}
	return http.Header{}, nil
}

func (s *Service) warnOnce(src config.NotificationSource, msg string) {
	if _, seen := s.warned.LoadOrStore(keyOf(src)+msg, true); !seen {
		s.logger.Warn(msg, "source", src.Name)
	}
}
