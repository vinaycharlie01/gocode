package extension

import (
	"reflect"
	"testing"
)

// The cases of upstream's extensionNls.test.ts ("Localize Manifest").

func nlsManifest() Manifest {
	return Manifest{
		"name": "test", "publisher": "test", "version": "1.0.0",
		"engines": map[string]any{"vscode": "*"},
		"contributes": map[string]any{
			"commands": []any{map[string]any{
				"command": "test.command", "title": "%test.command.title%", "category": "%test.command.category%",
			}},
			"authentication": []any{map[string]any{"id": "test.authentication", "label": "%test.authentication.label%"}},
			"configuration": map[string]any{
				"title":      "%test.configuration.title%",
				"properties": map[string]any{"test.configuration": map[string]any{"type": "string", "description": "not important"}},
			},
		},
	}
}

func contributed(m Manifest) (command map[string]any, auth map[string]any, config map[string]any) {
	c := m["contributes"].(map[string]any)
	return c["commands"].([]any)[0].(map[string]any), c["authentication"].([]any)[0].(map[string]any), c["configuration"].(map[string]any)
}

var english = Messages{
	"test.command.title":        "Test Command",
	"test.command.category":     "Test Category",
	"test.authentication.label": "Test Authentication",
	"test.configuration.title":  "Test Configuration",
}

func TestLocalize(t *testing.T) {
	t.Run("replaces template strings", func(t *testing.T) {
		m := nlsManifest()
		Localize(m, english, nil)
		cmd, auth, conf := contributed(m)
		want := []any{"Test Command", "Test Category", "Test Authentication", "Test Configuration"}
		if got := []any{cmd["title"], cmd["category"], auth["label"], conf["title"]}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v", got)
		}
	})
	t.Run("replaces template strings with fallback if not found in translations", func(t *testing.T) {
		m := nlsManifest()
		Localize(m, Messages{}, english)
		cmd, auth, conf := contributed(m)
		want := []any{"Test Command", "Test Category", "Test Authentication", "Test Configuration"}
		if got := []any{cmd["title"], cmd["category"], auth["label"], conf["title"]}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v", got)
		}
	})
	t.Run("command title and category become ILocalizedString", func(t *testing.T) {
		m := nlsManifest()
		Localize(m, Messages{
			"test.command.title":        "Befehl test",
			"test.command.category":     "Testkategorie",
			"test.authentication.label": "Testauthentifizierung",
			"test.configuration.title":  "Testkonfiguration",
		}, english)
		cmd, auth, conf := contributed(m)
		if got, want := cmd["title"], (LocalizedString{"Befehl test", "Test Command"}); got != want {
			t.Errorf("title = %v", got)
		}
		if got, want := cmd["category"], (LocalizedString{"Testkategorie", "Test Category"}); got != want {
			t.Errorf("category = %v", got)
		}
		if auth["label"] != "Testauthentifizierung" || conf["title"] != "Testkonfiguration" {
			t.Errorf("label %v, configuration title %v: everything else stays a string", auth["label"], conf["title"])
		}
	})
	t.Run("is best effort #164630", func(t *testing.T) {
		m := Manifest{
			"name": "test", "publisher": "test", "version": "1.0.0", "engines": map[string]any{"vscode": "*"},
			"contributes": map[string]any{
				"authentication": []any{map[string]any{"id": "test.authentication", "label": "%doesnotexist%"}},
				"commands":       []any{map[string]any{"command": "test.command", "title": "%test.command.title%", "category": "%test.command.category%"}},
			},
		}
		missing := Localize(m, Messages{"test.command.title": "Test Command", "test.command.category": "Test Category"}, nil)
		c := m["contributes"].(map[string]any)
		cmd := c["commands"].([]any)[0].(map[string]any)
		auth := c["authentication"].([]any)[0].(map[string]any)
		if cmd["title"] != "Test Command" || cmd["category"] != "Test Category" || auth["label"] != "%doesnotexist%" {
			t.Errorf("title %v, category %v, label %v", cmd["title"], cmd["category"], auth["label"])
		}
		if !reflect.DeepEqual(missing, []string{"doesnotexist"}) {
			t.Errorf("missing = %v, want the key upstream warns about", missing)
		}
	})
	t.Run("message object form", func(t *testing.T) {
		m := Manifest{"displayName": "%n%"}
		Localize(m, Messages{"n": map[string]any{"message": "Name", "comment": []any{"c"}}}, nil)
		if m["displayName"] != "Name" {
			t.Errorf("displayName = %v", m["displayName"])
		}
	})
}
