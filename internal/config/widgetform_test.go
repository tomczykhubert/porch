package config

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The form for a widget that stopped working offers every widget type, so a new type is not
// forgotten there.
func TestTheWidgetFormOffersEveryWidgetType(t *testing.T) {
	data, err := os.ReadFile("../../.github/ISSUE_TEMPLATE/widget-broken.yml")
	if err != nil {
		t.Fatal(err)
	}
	var form struct {
		Body []struct {
			ID         string `yaml:"id"`
			Attributes struct {
				Options []any `yaml:"options"`
			} `yaml:"attributes"`
		} `yaml:"body"`
	}
	if err := yaml.Unmarshal(data, &form); err != nil {
		t.Fatal(err)
	}
	var offered []string
	for _, field := range form.Body {
		if field.ID == "type" {
			for _, option := range field.Attributes.Options {
				offered = append(offered, fmt.Sprint(option))
			}
		}
	}
	for _, widgetType := range WidgetTypes {
		if !slices.Contains(offered, widgetType) {
			t.Errorf("the dropdown `type` of .github/ISSUE_TEMPLATE/widget-broken.yml lacks %q: add it to its options", widgetType)
		}
	}
	for _, option := range offered {
		if !slices.Contains(WidgetTypes, option) {
			t.Errorf("the dropdown `type` of .github/ISSUE_TEMPLATE/widget-broken.yml offers %q, which is no widget type", option)
		}
	}
}
