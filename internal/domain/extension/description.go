package extension

import (
	"sort"
	"strings"

	"github.com/vinaycharlie01/gocode/internal/base/uri"
)

// Description is an IExtensionDescription as the extension host receives
// it: the translated manifest with the scanner's fields (extensions.ts
// IRelaxedExtensionDescription).
type Description map[string]any

// UndefinedPublisher is extensions.ts UNDEFINED_PUBLISHER.
const UndefinedPublisher = "undefined_publisher"

// TargetPlatformUndefined is extensions.ts TargetPlatform.UNDEFINED.
const TargetPlatformUndefined = "undefined"

// Identifier is extensions.ts ExtensionIdentifier as it serializes.
type Identifier struct {
	Value string `json:"value"`
	Lower string `json:"_lower"`
}

// NewIdentifier is new ExtensionIdentifier(value).
func NewIdentifier(value string) Identifier {
	return Identifier{Value: value, Lower: strings.ToLower(value)}
}

// Origin is how an extension was found.
type Origin struct {
	Location             uri.URI // the extension folder
	Builtin              bool    // ExtensionType.System
	UnderDevelopment     bool
	TargetPlatform       string // "" is TargetPlatformUndefined
	PreRelease           bool
	UUID                 string // gallery id; "" when none
	PublisherDisplayName string
}

// DefaultPublisher gives a manifest without a (truthy) publisher
// UndefinedPublisher, which the scanner does before translating and
// validating, so the authoring experience is smoother (scanExtension).
func DefaultPublisher(m Manifest) {
	if !truthy(m["publisher"]) {
		m["publisher"] = UndefinedPublisher
	}
}

// NewDescription is the scanner's last manifest fix-up (enabledApiProposals
// lose their @version and keep the original in originalEnabledApiProposals)
// followed by extensionsScannerService.ts toExtensionDescription. The
// manifest's own fields are spread last, so they win over the scanner's, as
// upstream's object spread does. m is changed in place.
func NewDescription(m Manifest, o Origin) Description {
	if proposals, ok := m["enabledApiProposals"].([]any); ok && truthy(m["enabledApiProposals"]) {
		original := append([]any(nil), proposals...)
		parsed := make([]any, len(proposals))
		for i, p := range proposals {
			name, _, _ := strings.Cut(jsString(p), "@")
			parsed[i] = name
		}
		m["originalEnabledApiProposals"] = original
		m["enabledApiProposals"] = parsed
	}
	publisher := jsString(m["publisher"])
	name := jsString(m["name"])
	id := publisher + "." + name
	platform := o.TargetPlatform
	if platform == "" {
		platform = TargetPlatformUndefined
	}
	d := Description{
		"id":                 id,
		"identifier":         NewIdentifier(id),
		"isBuiltin":          o.Builtin,
		"isUserBuiltin":      false,
		"isUnderDevelopment": o.UnderDevelopment,
		"extensionLocation":  o.Location,
		"targetPlatform":     platform,
		"preRelease":         o.PreRelease,
	}
	if o.UUID != "" {
		d["uuid"] = o.UUID
	}
	if o.PublisherDisplayName != "" {
		d["publisherDisplayName"] = o.PublisherDisplayName
	}
	for k, v := range m {
		d[k] = v
	}
	return d
}

// ID is the description's id field.
func (d Description) ID() string {
	s, _ := d["id"].(string)
	return s
}

// Identifier is the description's identifier.
func (d Description) Identifier() Identifier {
	if id, ok := d["identifier"].(Identifier); ok {
		return id
	}
	return NewIdentifier(d.ID())
}

func sortStrings(s []string) { sort.Strings(s) }
