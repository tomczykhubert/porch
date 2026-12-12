package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const secretValue = "s3cr3t-Value-42"

func fakeSource(env map[string]string, files map[string]string) SecretSource {
	return SecretSource{
		LookupEnv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		ReadFile: func(p string) ([]byte, error) {
			if v, ok := files[p]; ok {
				return []byte(v), nil
			}
			return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
		},
	}
}

func TestResolve(t *testing.T) {
	src := fakeSource(
		map[string]string{"API_KEY": secretValue, "EMPTY": ""},
		map[string]string{"/s/key": secretValue + "\n", "/s/crlf": secretValue + "\r\n", "/s/blank": "\n", "/s/spaces": " a b "},
	)
	ok := map[Secret]string{
		{Env: "API_KEY"}:    secretValue,
		{File: "/s/key"}:    secretValue,
		{File: "/s/crlf"}:   secretValue,
		{File: "/s/spaces"}: " a b ", // only the trailing newline is dropped
	}
	for s, want := range ok {
		r, err := s.Resolve(src)
		if err != nil || r.Value() != want {
			t.Errorf("%v: got %q, %v; want %q", s, r.Value(), err, want)
		}
	}
	bad := map[Secret]string{
		{Env: "MISSING"}:   "secret unavailable: environment variable MISSING is not set",
		{Env: "EMPTY"}:     "secret unavailable: environment variable EMPTY is empty",
		{File: "/s/none"}:  "secret unavailable: secret file /s/none: file does not exist",
		{File: "/s/blank"}: "secret unavailable: secret file /s/blank is empty",
		{}:                 "secret unavailable: no env or file given",
	}
	for s, want := range bad {
		r, err := s.Resolve(src)
		if err == nil || err.Error() != want || !errors.Is(err, ErrSecretUnavailable) || r.Value() != "" {
			t.Errorf("%v: got %q, %v; want error %q", s, r.Value(), err, want)
		}
	}
}

func TestResolveFromRealFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte(secretValue+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Secret{File: p}.Resolve(OS)
	if err != nil || r.Value() != secretValue {
		t.Errorf("got %q, %v", r.Value(), err)
	}
	t.Setenv("PORCH_TEST_SECRET", secretValue)
	if r, err := (Secret{Env: "PORCH_TEST_SECRET"}).Resolve(OS); err != nil || r.Value() != secretValue {
		t.Errorf("env: got %q, %v", r.Value(), err)
	}
}

// The value must not leak through any way a value is commonly printed.
func TestRedactedNeverPrintsTheValue(t *testing.T) {
	r, err := Secret{Env: "K"}.Resolve(fakeSource(map[string]string{"K": secretValue}, nil))
	if err != nil {
		t.Fatal(err)
	}
	type holder struct {
		Public  Redacted
		private Redacted
	}
	h := holder{Public: r, private: r}

	var outputs []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		outputs = append(outputs, fmt.Sprintf(verb, r), fmt.Sprintf(verb, h), fmt.Sprintf(verb, &h))
	}
	outputs = append(outputs, fmt.Sprint(r), fmt.Sprintln(h))

	j, _ := json.Marshal(h)
	outputs = append(outputs, string(j))

	var buf bytes.Buffer
	for _, handler := range []slog.Handler{slog.NewTextHandler(&buf, nil), slog.NewJSONHandler(&buf, nil)} {
		l := slog.New(handler)
		l.Info("x", "secret", r, "holder", h, "any", any(r))
	}
	outputs = append(outputs, buf.String())

	for _, out := range outputs {
		if strings.Contains(out, secretValue) || strings.Contains(out, fmt.Sprintf("%x", secretValue)) {
			t.Errorf("secret leaked: %s", out)
		}
	}
	if !strings.Contains(fmt.Sprint(r), "[redacted]") {
		t.Errorf("want [redacted], got %s", fmt.Sprint(r))
	}
}

// A literal secret in the config is rejected without echoing it.
func TestLiteralSecretIsNotEchoed(t *testing.T) {
	var s struct {
		Key Secret `yaml:"key"`
	}
	d := decodeInto(t, &s, "key: "+secretValue+"\n")
	if len(d.errs) != 1 {
		t.Fatalf("errors: %v", d.errs)
	}
	errs := &Errors{File: "x.yaml", List: d.errs}
	if strings.Contains(errs.Error(), secretValue) {
		t.Errorf("error echoes the secret: %s", errs.Error())
	}
}

func TestSecretString(t *testing.T) {
	if got := (Secret{Env: "A"}).String(); got != "env A" {
		t.Error(got)
	}
	if got := (Secret{File: "/run/secrets/a"}).String(); got != "file /run/secrets/a" {
		t.Error(got)
	}
}

func decodeInto(t *testing.T, v any, src string) *decoder {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(src), &root); err != nil {
		t.Fatal(err)
	}
	d := newDecoder()
	d.decode(reflect.ValueOf(v).Elem(), root.Content[0], "")
	return d
}
