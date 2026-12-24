package config

import (
	"fmt"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// Notifications is where the messages on the card beside the clock come from. The reading is in
// internal/notifications.
type Notifications struct {
	Sources []NotificationSource `yaml:"sources" doc:"The ntfy servers and topics to show messages from, together, newest first."`
}

// NotificationSource is topics of one ntfy server, read with one login.
type NotificationSource struct {
	Name          string       `yaml:"name" required:"true" doc:"Name of the source: the title of its messages that have none, and what the card names when the source cannot be read. Each source has its own." example:"Backups"`
	URL           URL          `yaml:"url" required:"true" doc:"The ntfy server's address as the Porch server reaches it, without a topic." example:"http://ntfy"`
	Topics        Topics       `yaml:"topics" required:"true" doc:"The topics to read, at most 150. Porch never sends a topic's name to the browser and never logs it: on a server open to everyone, such as ntfy.sh, whoever knows the name can read the topic." example:"[backups, alerts]"`
	Token         *Secret      `yaml:"token" doc:"An access token of a user who may read the topics. Not with username and password." example:"{ env: NTFY_TOKEN }"`
	Username      *Secret      `yaml:"username" doc:"A user who may read the topics. Set together with password; not with token." example:"{ env: NTFY_USER }"`
	Password      *Secret      `yaml:"password" doc:"That user's password. Set together with username." example:"{ file: /run/secrets/ntfy_password }"`
	CA            *Secret      `yaml:"ca" doc:"A CA certificate (PEM) to trust besides the system's, for a server with a self-signed certificate." example:"{ file: /run/secrets/ca.pem }"`
	SkipTLSVerify bool         `yaml:"skip_tls_verify" default:"false" doc:"Do not check who answers: still encrypted, but open to impersonation. Prefer ca. Cannot be true while ca is set."`
	Audiences     AudienceList `yaml:"audiences" doc:"Only these audiences get the source's messages. Default: everyone." example:"[admin]"`
}

// Secrets returns the source's credentials by name: a token, a username and password, or none.
func (s NotificationSource) Secrets() map[string]Secret {
	secrets := loginSecrets(s.Username, s.Password)
	if s.Token != nil {
		secrets["token"] = *s.Token
	}
	return secrets
}

func (s NotificationSource) TLS() TLSOptions {
	return TLSOptions{CA: s.CA, SkipVerify: s.SkipTLSVerify}
}

// Topics are names of ntfy topics. The type decodes itself so that no error shows a value: a
// topic's name can be its password.
type Topics []string

// ntfy refuses a request for more topics.
const maxTopics = 150

// ntfy's own rule for a topic's name (topicRegex in its server).
var topicName = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

func (t *Topics) unmarshalNode(d *decoder, n *yaml.Node, path string) {
	if n.Kind != yaml.SequenceNode {
		d.errorf(n, path, "expected a list of topics")
		return
	}
	*t = make(Topics, len(n.Content))
	for i, item := range n.Content {
		item, p := resolveAlias(item), fmt.Sprintf("%s[%d]", path, i)
		if i == maxTopics {
			d.errorf(item, p, "ntfy reads at most %d topics at once; split them between sources", maxTopics)
			return
		}
		if item.Kind != yaml.ScalarNode || !topicName.MatchString(item.Value) {
			d.errorf(item, p, "not a topic's name: 1 to 64 letters, digits, - and _")
			continue
		}
		(*t)[i] = item.Value
	}
}

func (Topics) jsonSchema() map[string]any {
	return map[string]any{
		"type":     "array",
		"items":    map[string]any{"type": "string", "pattern": topicName.String()},
		"minItems": 1,
		"maxItems": maxTopics,
	}
}

func (d *decoder) validateNotifications(n Notifications, audiences []string) {
	names := map[string]bool{}
	for i, s := range n.Sources {
		p := fmt.Sprintf("notifications.sources[%d]", i)
		if names[s.Name] {
			d.at(p+".name", "%q is the name of another source", s.Name)
		}
		names[s.Name] = s.Name != "" // empty: reported as a missing required key
		d.validateAppURL(p+".url", string(s.URL))
		d.checkLogin(p, s.Username, s.Password)
		if s.Token != nil && (s.Username != nil || s.Password != nil) {
			d.at(p, "token and username/password exclude each other")
		}
		d.validateTLSOptions(p, s.TLS())
		d.checkAudiences(p+".audiences", s.Audiences, audiences)
	}
}
