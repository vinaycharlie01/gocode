package extension

import (
	"errors"
	"reflect"
	"testing"
)

func manifestFrom(t *testing.T, src string) (Description, KeyOrder) {
	t.Helper()
	m, order, err := ParseManifest([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	DefaultPublisher(m)
	return NewDescription(m, Origin{}), order
}

func TestActivationEvents(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
		errs int
	}{
		{"declarative extension has none", `{"name":"x","publisher":"p","activationEvents":["*"],"contributes":{"commands":[{"command":"c"}]}}`, []string{}, 0},
		{"explicit events keep their order, onUri becomes specific", `{"name":"Ext","publisher":"Pub","main":"m","activationEvents":["onStartupFinished","onUri"]}`, []string{"onStartupFinished", "onUri:pub.ext"}, 0},
		{"implicit events follow the contributes key order", `{"name":"x","publisher":"p","main":"m","contributes":{
			"taskDefinitions":[{"type":"npm"}],
			"commands":[{"command":"a"},{"title":"no command"},{"command":"b"}],
			"languages":[{"id":"json","configuration":"./c.json"},{"id":"noconf"}],
			"customEditors":[{"viewType":"v"}],
			"unknownPoint":[{"id":"ignored"}]}}`,
			[]string{"onTaskType:npm", "onCommand:a", "onCommand:b", "onLanguage:json", "onCustomEditor:v"}, 0},
		{"a single object counts as one contribution", `{"name":"x","publisher":"p","main":"m","contributes":{"commands":{"command":"one"}}}`, []string{"onCommand:one"}, 0},
		{"views by container in source order", `{"name":"x","publisher":"p","main":"m","contributes":{"views":{
			"scm":[{"id":"s1"}],"explorer":[{"id":"e1"},{"name":"no id"},{"id":"e2"}]}}}`,
			[]string{"onView:s1", "onView:e1", "onView:e2"}, 0},
		{"terminal profiles", `{"name":"x","publisher":"p","main":"m","contributes":{"terminal":{"profiles":[{"id":"t1"},{"id":"t2"}]}}}`, []string{"onTerminalProfile:t1", "onTerminalProfile:t2"}, 0},
		{"unguarded generators print undefined and null", `{"name":"x","publisher":"p","main":"m","contributes":{"chatParticipants":[{"name":"n"},{"id":null},{"id":7}]}}`,
			[]string{"onChatParticipant:undefined", "onChatParticipant:null", "onChatParticipant:7"}, 0},
		{"a TypeError drops that generator only", `{"name":"x","publisher":"p","main":"m","contributes":{"commands":[{"command":"a"},null],"walkthroughs":[{"id":"w"}]}}`,
			[]string{"onWalkthrough:w"}, 1},
		{"browser only extensions get events", `{"name":"x","publisher":"p","browser":"b","contributes":{"authentication":[{"id":"gh"}]}}`, []string{"onAuthenticationRequest:gh"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, order := manifestFrom(t, tt.src)
			got, errs := ActivationEvents(d, order)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("events\n got %q\nwant %q", got, tt.want)
			}
			if len(errs) != tt.errs {
				t.Errorf("errors = %v, want %d", errs, tt.errs)
			}
			for _, err := range errs {
				if !errors.Is(err, errTypeError) {
					t.Errorf("error %v is not a TypeError", err)
				}
			}
		})
	}
}

func TestEveryUpstreamGeneratorIsPorted(t *testing.T) {
	// One per registerExtensionPoint with activationEventsGenerator in
	// 1.151.0 (grep -rln activationEventsGenerator src/vs).
	if len(generators) != 20 {
		t.Errorf("%d generators, upstream 1.151.0 has 20", len(generators))
	}
}

func TestNewDescription(t *testing.T) {
	d, _ := manifestFrom(t, `{"name":"git","publisher":"vscode","version":"1.0.0","enabledApiProposals":["scmHistoryProvider@2","diffCommand"]}`)
	if d.ID() != "vscode.git" || d.Identifier() != (Identifier{"vscode.git", "vscode.git"}) {
		t.Errorf("id %q, identifier %+v", d.ID(), d.Identifier())
	}
	if got := d["enabledApiProposals"]; !reflect.DeepEqual(got, []any{"scmHistoryProvider", "diffCommand"}) {
		t.Errorf("enabledApiProposals = %v", got)
	}
	if got := d["originalEnabledApiProposals"]; !reflect.DeepEqual(got, []any{"scmHistoryProvider@2", "diffCommand"}) {
		t.Errorf("originalEnabledApiProposals = %v", got)
	}
	if d["targetPlatform"] != "undefined" || d["isUserBuiltin"] != false {
		t.Errorf("targetPlatform %v, isUserBuiltin %v", d["targetPlatform"], d["isUserBuiltin"])
	}
	if _, ok := d["uuid"]; ok {
		t.Error("uuid set without a gallery id")
	}
	t.Run("missing publisher", func(t *testing.T) {
		d, _ := manifestFrom(t, `{"name":"x","publisher":""}`)
		if d.ID() != "undefined_publisher.x" {
			t.Errorf("id = %q", d.ID())
		}
	})
	t.Run("manifest fields win, as the object spread", func(t *testing.T) {
		d, _ := manifestFrom(t, `{"name":"x","publisher":"p","isBuiltin":"from manifest"}`)
		if d["isBuiltin"] != "from manifest" {
			t.Errorf("isBuiltin = %v", d["isBuiltin"])
		}
	})
}

func TestValidateManifest(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		builtin bool
		errors  []string
		warns   int
	}{
		{"valid", `{"name":"x","publisher":"p","version":"1.0.0","engines":{"vscode":"^1.100.0"},"main":"./out/main"}`, false, nil, 0},
		{"no name", `{"publisher":"p","version":"1.0.0","engines":{"vscode":"*"}}`, false, []string{"property `name` is mandatory and must be of type `string`"}, 0},
		{"no engines", `{"name":"x","version":"1.0.0"}`, false, []string{"property `engines` is mandatory and must be of type `object`"}, 0},
		{"activation events without main", `{"name":"x","version":"1.0.0","engines":{"vscode":"*"},"activationEvents":["*"]}`, false,
			[]string{"property `activationEvents` should be omitted if the extension doesn't have a `main` or `browser` property."}, 0},
		{"not semver", `{"name":"x","version":"1.0","engines":{"vscode":"*"}}`, false, []string{"Extension version is not semver compatible."}, 0},
		{"main outside the folder warns", `{"name":"x","version":"1.0.0","engines":{"vscode":"^1.0.0"},"main":"../m","extensionKind":["ui"]}`, false, nil, 1},
		{"too new engine", `{"name":"x","version":"1.0.0","engines":{"vscode":"^1.200.0"},"main":"m"}`, false, []string{"Extension is not compatible with Code 1.151.0. Extension requires: ^1.200.0."}, 0},
		{"built-in skips the engine check", `{"name":"x","version":"1.0.0","engines":{"vscode":"^1.200.0"},"main":"m"}`, true, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, err := ParseManifest([]byte(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			var errs []string
			warns := 0
			for _, v := range ValidateManifest("1.151.0", "", "/ext/x", m, tt.builtin) {
				if v.Severity == SeverityError {
					errs = append(errs, v.Message)
				} else {
					warns++
				}
			}
			if !reflect.DeepEqual(errs, tt.errors) {
				t.Errorf("errors\n got %q\nwant %q", errs, tt.errors)
			}
			if warns != tt.warns {
				t.Errorf("warnings = %d, want %d", warns, tt.warns)
			}
		})
	}
}

func TestParseManifestRejectsNonObjects(t *testing.T) {
	for _, src := range []string{`[]`, `"x"`, `{`} {
		if _, _, err := ParseManifest([]byte(src)); err == nil {
			t.Errorf("ParseManifest(%s) accepted", src)
		}
	}
}
