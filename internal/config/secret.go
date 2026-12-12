package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// Redacted holds a resolved secret. It never prints its value: not with fmt (any verb), not in
// slog, not as JSON — and the value sits behind a pointer, so even a struct printed with %+v
// that holds a Redacted in an unexported field shows an address, not the secret.
// Use Value only where the secret is sent, e.g. into a request header.
type Redacted struct{ v *string }

const redacted = "[redacted]"

// Value returns the secret.
func (r Redacted) Value() string {
	if r.v == nil {
		return ""
	}
	return *r.v
}

func (Redacted) String() string               { return redacted }
func (Redacted) GoString() string             { return redacted }
func (Redacted) LogValue() slog.Value         { return slog.StringValue(redacted) }
func (Redacted) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (Redacted) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// ErrSecretUnavailable is wrapped by every Resolve error: the secret is unset, empty or
// unreadable, and whatever needs it should be left out (with one log line), not fail the page.
var ErrSecretUnavailable = errors.New("secret unavailable")

// SecretSource is where secrets are read from; OS reads the process environment and files.
type SecretSource struct {
	LookupEnv func(string) (string, bool)
	ReadFile  func(string) ([]byte, error)
}

// OS is the real environment and file system.
var OS = SecretSource{LookupEnv: os.LookupEnv, ReadFile: os.ReadFile}

// Resolve reads the secret. Errors wrap ErrSecretUnavailable and name the variable or file,
// never the value. A trailing newline in a file is dropped (editors and `echo` add one).
func (s Secret) Resolve(src SecretSource) (Redacted, error) {
	switch {
	case s.Env != "":
		v, ok := src.LookupEnv(s.Env)
		if !ok {
			return Redacted{}, fmt.Errorf("%w: environment variable %s is not set", ErrSecretUnavailable, s.Env)
		}
		if v == "" {
			return Redacted{}, fmt.Errorf("%w: environment variable %s is empty", ErrSecretUnavailable, s.Env)
		}
		return Redacted{v: &v}, nil
	case s.File != "":
		b, err := src.ReadFile(s.File)
		if err != nil {
			var pe *os.PathError
			if errors.As(err, &pe) {
				err = pe.Err // the path is named below; the OS message adds only the reason
			}
			return Redacted{}, fmt.Errorf("%w: secret file %s: %v", ErrSecretUnavailable, s.File, err)
		}
		v := strings.TrimRight(string(b), "\r\n")
		if v == "" {
			return Redacted{}, fmt.Errorf("%w: secret file %s is empty", ErrSecretUnavailable, s.File)
		}
		return Redacted{v: &v}, nil
	}
	return Redacted{}, fmt.Errorf("%w: no env or file given", ErrSecretUnavailable)
}

// String describes the reference, never the value: "env IMMICH_API_KEY" or "file /run/...".
func (s Secret) String() string {
	if s.Env != "" {
		return "env " + s.Env
	}
	return "file " + s.File
}
