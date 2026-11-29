package provider

import (
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"thrasymedes/internal/domain/modelroute"
)

func TestCompetingDefaultsRejectedAndReplaced(t *testing.T) {
	bindings := []struct {
		field string
		value any
	}{
		{"default_route", "existing"},
		{"openai_default", apiChoice("api-model")},
		{"chatgpt_default", modelroute.ChatGPTDefault{Endpoint: modelroute.ChatGPTEndpoint, Account: "plan", Model: "plan-model"}},
		{"custom_default", modelroute.CustomDefault{Endpoint: "fixture https://fixture.invalid/v1", Account: "fixture", Model: "custom-model"}},
	}
	original := strings.Replace(preservedConfig, "model: {default_route: existing, tuning: {future: true}}\n", "", 1)
	for i, first := range bindings {
		for _, second := range bindings[i+1:] {
			t.Run(first.field+"+"+second.field, func(t *testing.T) {
				model, err := yaml.Marshal(map[string]any{"model": map[string]any{
					first.field: first.value, second.field: second.value, "retained": true,
				}})
				if err != nil {
					t.Fatal(err)
				}
				workspace, _ := configFixture(t, original+string(model))
				t.Setenv("FIXTURE_KEY", "custom-test-credential")
				cfg, err := LoadCustomConfig(workspace)
				if !errors.Is(err, modelroute.ErrAmbiguousDefault) {
					t.Fatalf("loader did not reject ambiguity: %v", err)
				}
				routes := cfg.SelectionConfig()
				if _, found, err := routes.ResolveRoute("", false); !found || !errors.Is(err, modelroute.ErrAmbiguousDefault) {
					t.Fatalf("implicit resolution could fall back: found=%v, err=%v", found, err)
				}
				if sel, found, err := routes.ResolveRoute("existing", true); !found || err != nil || sel.Route.Model != "keep-this-alias" {
					t.Fatalf("explicit alias unusable: found=%v, err=%v", found, err)
				}
			})
		}
	}

	all := map[string]any{"retained": true}
	for _, b := range bindings {
		all[b.field] = b.value
	}
	model, err := yaml.Marshal(map[string]any{"model": all})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bindings[1:] {
		t.Run("replace-with-"+b.field, func(t *testing.T) {
			out, err := defaultDocument([]byte(original+string(model)), b.field, b.value)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Model map[string]any `yaml:"model"`
			}
			if err := yaml.Unmarshal(out, &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Model) != 2 || doc.Model[b.field] == nil || doc.Model["retained"] != true {
				t.Fatalf("replacement did not leave exactly one default and preserve unrelated settings: %v", doc.Model)
			}
		})
	}
}
