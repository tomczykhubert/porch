package server

import (
	"encoding/json"
	"net/http"

	"github.com/tomczykhubert/porch/internal/config"
	"github.com/tomczykhubert/porch/internal/i18n"
	"github.com/tomczykhubert/porch/internal/notifications"
)

// notificationsHandler serves GET /api/notifications: the messages of the viewer's sources. A
// message can be private, so the browser never stores the answer.
func notificationsHandler(svc *notifications.Service) scopedHandler {
	return func(w http.ResponseWriter, r *http.Request, visible *config.Config) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(svc.Get(r.Context(), visible.Notifications.Sources))
	}
}

// notificationsView has the words of the card and of the full list, both rendered empty.
type notificationsView struct {
	Title, Open, HideAll, Close string
}

func newNotificationsView(locale string) *notificationsView {
	return &notificationsView{
		Title:   i18n.T(locale, "notifications.title"),
		Open:    i18n.T(locale, "notifications.open"),
		HideAll: i18n.T(locale, "notifications.hide_all"),
		Close:   i18n.T(locale, "notifications.close"),
	}
}

// addNotificationLabels gives the client the words it sets itself, on a page that has the card.
func addNotificationLabels(labels map[string]string, locale string) {
	for _, key := range []string{
		"notifications.empty", "notifications.unavailable", "notifications.source_unavailable",
		"notifications.more", "notifications.priority_high", "notifications.priority_urgent",
		"notifications.source", "notifications.link", "notifications.hide", "notifications.older",
	} {
		labels[key] = i18n.T(locale, key)
	}
}
