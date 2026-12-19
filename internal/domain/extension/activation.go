package extension

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// KeyOrder is the source order of the object keys the activation events
// depend on. Upstream iterates `contributes` and each `views` object in
// insertion order (JavaScript's for-in and Object.values), so the order of
// the implicit events follows the manifest text; a Go map does not keep it.
type KeyOrder struct {
	Contributes []string
	Views       []string
}

// generator is one contribution point's activationEventsGenerator.
type generator func(contribs []any, order KeyOrder) ([]string, error)

// errTypeError is a JavaScript TypeError in a generator (a property read on
// null, a for-of over a non-iterable); upstream's try/catch drops that
// generator's events and reports the error.
var errTypeError = errors.New("TypeError")

// generators maps a contribution point to its generator, one entry per
// registerExtensionPoint with activationEventsGenerator in 1.151.0.
var generators = map[string]generator{
	"commands":                     byField("command", "onCommand:"),                 // menusExtensionPoint.ts
	"views":                        views,                                            // viewsExtensionPoint.ts
	"languages":                    languages,                                        // languageService.ts
	"authentication":               byField("id", "onAuthenticationRequest:"),        // authenticationService.ts
	"customEditors":                byField("viewType", "onCustomEditor:"),           // customEditor/common/extensionPoint.ts
	"notebooks":                    byField("type", "onNotebookSerializer:"),         // notebookExtensionPoint.ts
	"notebookRenderer":             byField("id", "onRenderer:"),                     // notebookExtensionPoint.ts
	"taskDefinitions":              byField("type", "onTaskType:"),                   // taskDefinitionRegistry.ts
	"terminal":                     terminal,                                         // terminal/common/terminal.ts
	"terminalQuickFixes":           always("id", "onTerminalQuickFixRequest:"),       // terminalQuickFixService.ts
	"walkthroughs":                 byField("id", "onWalkthrough:"),                  // gettingStartedExtensionPoint.ts
	"debugVisualizers":             byField("id", "onDebugVisualizer:"),              // debugVisualizers.ts
	"linkPresentationProviders":    byField("id", "onLinkPresentation:"),             // dataChannelService.ts
	"mcpServerDefinitionProviders": byField("id", "onMcpCollection:"),                // mcpConfiguration.ts
	"chatParticipants":             always("id", "onChatParticipant:"),               // chatParticipant.contribution.ts
	"chatContext":                  always("id", "onChatContextProvider:"),           // chatContext.contribution.ts
	"chatSessions":                 always("type", "onChatSession:"),                 // chatSessions.contribution.ts
	"chatOutputRenderers":          always("viewType", "onChatOutputRenderer:"),      // chatOutputItemRenderer.ts
	"languageModelChatProviders":   always("vendor", "onLanguageModelChatProvider:"), // languageModels.ts
	"languageModelTools":           always("name", "onLanguageModelTool:"),           // languageModelToolsContribution.ts
}

// field reads contrib[name] as JavaScript does: undefined for a primitive,
// a TypeError for null.
func field(contrib any, name string) (any, error) {
	switch c := contrib.(type) {
	case nil:
		return nil, fmt.Errorf("%w: cannot read properties of null (reading '%s')", errTypeError, name)
	case map[string]any:
		v, present := c[name]
		if present && v == nil {
			return jsNull{}, nil
		}
		return v, nil
	}
	return nil, nil
}

// jsNull is a property that is present with the value null, which a
// template literal prints as "null" where a missing one prints "undefined".
type jsNull struct{}

// byField yields prefix+contrib[name] for each contribution whose field is
// truthy.
func byField(name, prefix string) generator {
	return func(contribs []any, _ KeyOrder) ([]string, error) {
		var out []string
		for _, c := range contribs {
			v, err := field(c, name)
			if err != nil {
				return nil, err
			}
			if truthy(v) {
				out = append(out, prefix+jsString(v))
			}
		}
		return out, nil
	}
}

// always yields prefix+contrib[name] for every contribution, as the
// generators without a guard do ("undefined" when it is missing).
func always(name, prefix string) generator {
	return func(contribs []any, _ KeyOrder) ([]string, error) {
		var out []string
		for _, c := range contribs {
			v, err := field(c, name)
			if err != nil {
				return nil, err
			}
			out = append(out, prefix+jsString(v))
		}
		return out, nil
	}
}

func languages(contribs []any, _ KeyOrder) ([]string, error) {
	var out []string
	for _, c := range contribs {
		id, err := field(c, "id")
		if err != nil {
			return nil, err
		}
		conf, _ := field(c, "configuration")
		if truthy(id) && truthy(conf) {
			out = append(out, "onLanguage:"+jsString(id))
		}
	}
	return out, nil
}

func terminal(contribs []any, _ KeyOrder) ([]string, error) {
	var out []string
	for _, c := range contribs {
		profiles, err := field(c, "profiles")
		if err != nil {
			return nil, err
		}
		if profiles == nil {
			continue // contrib.profiles ?? []
		}
		list, ok := profiles.([]any)
		if !ok {
			return nil, fmt.Errorf("%w: profiles is not iterable", errTypeError)
		}
		for _, p := range list {
			id, err := field(p, "id")
			if err != nil {
				return nil, err
			}
			out = append(out, "onTerminalProfile:"+jsString(id))
		}
	}
	return out, nil
}

func views(contribs []any, order KeyOrder) ([]string, error) {
	var out []string
	for _, c := range contribs {
		obj, ok := c.(map[string]any)
		if !ok {
			if c == nil {
				return nil, fmt.Errorf("%w: cannot convert null to object", errTypeError)
			}
			continue // Object.values of a primitive is empty
		}
		for _, k := range orderedKeys(obj, order.Views) {
			list, ok := obj[k].([]any)
			if !ok {
				return nil, fmt.Errorf("%w: views.%s is not iterable", errTypeError, k)
			}
			for _, d := range list {
				id, err := field(d, "id")
				if err != nil {
					return nil, err
				}
				if truthy(id) {
					out = append(out, "onView:"+jsString(id))
				}
			}
		}
	}
	return out, nil
}

// orderedKeys returns obj's keys in the recorded order, then any key the
// order does not name, sorted, so the result is deterministic either way.
func orderedKeys(obj map[string]any, order []string) []string {
	keys := make([]string, 0, len(obj))
	seen := map[string]bool{}
	for _, k := range order {
		if _, ok := obj[k]; ok && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	var rest []string
	for k := range obj {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sortStrings(rest)
	return append(keys, rest...)
}

// ActivationEvents is implicitActivationEvents.ts _readActivationEvents: the
// manifest's activation events, "onUri" made specific to the extension, then
// the events each contribution implies. An extension with neither main nor
// browser has none. Errors are the generators that failed, whose events are
// left out, as upstream reports them with onUnexpectedError.
func ActivationEvents(d Description, order KeyOrder) ([]string, []error) {
	_, hasMain := d["main"]
	_, hasBrowser := d["browser"]
	if !hasMain && !hasBrowser {
		return []string{}, nil
	}
	events := []string{}
	if arr, ok := d["activationEvents"].([]any); ok {
		for _, e := range arr {
			s := jsString(e)
			if s == "onUri" {
				s = "onUri:" + strings.ToLower(d.ID())
			}
			events = append(events, s)
		}
	}
	contributes, ok := d["contributes"].(map[string]any)
	if !ok {
		return events, nil
	}
	var errs []error
	for _, point := range orderedKeys(contributes, order.Contributes) {
		gen, ok := generators[point]
		if !ok {
			continue
		}
		contrib := contributes[point]
		arr, isArr := contrib.([]any)
		if !isArr {
			arr = []any{contrib}
		}
		got, err := gen(arr, order)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: activation events of %s: %w", d.ID(), point, err))
			continue
		}
		events = append(events, got...)
	}
	return events, errs
}

// jsString is JavaScript's String(v) for decoded JSON values in a template
// literal.
func jsString(v any) string {
	switch t := v.(type) {
	case nil:
		return "undefined"
	case jsNull:
		return "null"
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case json.Number:
		return t.String()
	case []any:
		parts := make([]string, len(t))
		for i, e := range t {
			if e != nil {
				parts[i] = jsString(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}
