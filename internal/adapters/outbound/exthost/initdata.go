package exthost

import (
	"github.com/vinaycharlie01/gocode/internal/base/uri"
	"github.com/vinaycharlie01/gocode/internal/domain/extension"
)

// URI is UriComponents as JSON.stringify writes a URI: URI.revive on the host
// side rebuilds it from these fields (internal/base/uri).
type URI = uri.URI

// FileURI is URI.file for an absolute path.
func FileURI(path string) URI { return uri.File(path) }

// LogLevel is log.ts LogLevel.
type LogLevel int

// The LogLevel values.
const (
	LogOff LogLevel = iota
	LogTrace
	LogDebug
	LogInfo
	LogWarning
	LogError
)

// UIKind is extensionHostProtocol.ts UIKind.
type UIKind int

// UIKindDesktop is UIKind.Desktop.
const UIKindDesktop UIKind = 1

// Environment is extensionHostProtocol.ts IEnvironment.
type Environment struct {
	IsExtensionDevelopmentDebug     bool     `json:"isExtensionDevelopmentDebug"`
	AppName                         string   `json:"appName"`
	AppHost                         string   `json:"appHost"`
	AppRoot                         *URI     `json:"appRoot,omitempty"`
	AppLanguage                     string   `json:"appLanguage"`
	IsExtensionTelemetryLoggingOnly bool     `json:"isExtensionTelemetryLoggingOnly"`
	AppURIScheme                    string   `json:"appUriScheme"`
	IsPortable                      bool     `json:"isPortable,omitempty"`
	GlobalStorageHome               URI      `json:"globalStorageHome"`
	WorkspaceStorageHome            URI      `json:"workspaceStorageHome"`
	ExtensionLogLevel               [][2]any `json:"extensionLogLevel,omitempty"`
}

// Workspace is extensionHostProtocol.ts IStaticWorkspaceData.
type Workspace struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Transient     bool   `json:"transient,omitempty"`
	Configuration *URI   `json:"configuration,omitempty"`
	IsUntitled    bool   `json:"isUntitled,omitempty"`
}

// ExtensionsSnapshot is extensionHostProtocol.ts IExtensionDescriptionSnapshot.
// Extension descriptions stay raw JSON: they are the scanner's output.
type ExtensionsSnapshot struct {
	VersionID        int                 `json:"versionId"`
	AllExtensions    []any               `json:"allExtensions"`
	ActivationEvents map[string][]string `json:"activationEvents"`
	MyExtensions     []ExtensionID       `json:"myExtensions"`
}

// ExtensionID is ExtensionIdentifier as JSON: its value and lower-case key.
type ExtensionID = extension.Identifier

// NewExtensionsSnapshot is the init data's extensions from scanned
// descriptions (internal/application/extensions.Snapshot).
func NewExtensionsSnapshot(all []extension.Description, events map[string][]string, mine []extension.Identifier) ExtensionsSnapshot {
	s := ExtensionsSnapshot{AllExtensions: make([]any, len(all)), ActivationEvents: events, MyExtensions: mine}
	for i, d := range all {
		s.AllExtensions[i] = d
	}
	if s.ActivationEvents == nil {
		s.ActivationEvents = map[string][]string{}
	}
	if s.MyExtensions == nil {
		s.MyExtensions = []ExtensionID{}
	}
	return s
}

// TelemetryInfo is IExtensionHostInitData.telemetryInfo. Telemetry is removed
// (port/notes.md, decision "telemetry"), so every id is empty.
type TelemetryInfo struct {
	SessionID        string `json:"sessionId"`
	MachineID        string `json:"machineId"`
	SqmID            string `json:"sqmId"`
	DevDeviceID      string `json:"devDeviceId"`
	FirstSessionDate string `json:"firstSessionDate"`
}

// Remote is IExtensionHostInitData.remote for a local host.
type Remote struct {
	IsRemote       bool    `json:"isRemote"`
	Authority      *string `json:"authority"`
	ConnectionData any     `json:"connectionData"`
}

// ConsoleForward is IExtensionHostInitData.consoleForward.
type ConsoleForward struct {
	IncludeStack bool `json:"includeStack"`
	LogNative    bool `json:"logNative"`
}

// InitData is extensionHostProtocol.ts IExtensionHostInitData, the first
// message main sends after the host's Ready
// (localProcessExtensionHost.ts _createExtHostInitData).
type InitData struct {
	Version        string             `json:"version"`
	Quality        string             `json:"quality,omitempty"`
	Commit         string             `json:"commit,omitempty"`
	Date           string             `json:"date,omitempty"`
	ParentPID      int                `json:"parentPid"`
	Environment    Environment        `json:"environment"`
	Workspace      *Workspace         `json:"workspace,omitempty"`
	Extensions     ExtensionsSnapshot `json:"extensions"`
	TelemetryInfo  TelemetryInfo      `json:"telemetryInfo"`
	LogLevel       LogLevel           `json:"logLevel"`
	Loggers        []any              `json:"loggers"`
	LogsLocation   URI                `json:"logsLocation"`
	AutoStart      bool               `json:"autoStart"`
	Remote         Remote             `json:"remote"`
	ConsoleForward ConsoleForward     `json:"consoleForward"`
	UIKind         UIKind             `json:"uiKind"`
}
