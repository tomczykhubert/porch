package config

import (
	"errors"
	"os"
	"reflect"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Load reads and validates the config file at path. A missing file is reported as an error
// wrapping fs.ErrNotExist; an invalid one as *Errors.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse validates a config file's content; name is used in error messages.
func Parse(name string, data []byte) (*Config, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, newErrors(name, []Error{syntaxError(err)})
	}
	c := &Config{}
	applyDefaults(reflect.ValueOf(c).Elem())
	d := newDecoder()
	doc := &root
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		doc = doc.Content[0]
	}
	if doc.Kind == 0 { // empty file
		d.errorf(nil, "", "the file is empty; it needs at least \"version: %d\"", Version)
	} else {
		d.decode(reflect.ValueOf(c).Elem(), doc, "")
		applyPresets(&c.Auth)
		d.validate(c)
	}
	if len(d.errs) > 0 {
		return nil, newErrors(name, d.errs)
	}
	return c, nil
}

var yamlLine = regexp.MustCompile(`^yaml: (?:line (\d+): )?(.*)$`)

func syntaxError(err error) Error {
	var te *yaml.TypeError
	if errors.As(err, &te) && len(te.Errors) > 0 {
		err = errors.New(te.Errors[0])
	}
	m := yamlLine.FindStringSubmatch(err.Error())
	if m == nil {
		return Error{Msg: "invalid YAML: " + err.Error()}
	}
	line, _ := strconv.Atoi(m[1])
	return Error{Line: line, Column: 1, Msg: "invalid YAML: " + m[2]}
}
