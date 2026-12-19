package exthost

import "path/filepath"

// URI is UriComponents as JSON.stringify writes a URI: URI.revive on the host
// side rebuilds it from these fields ($mid 1 is MarshalledId.Uri).
type URI struct {
	Mid       int    `json:"$mid"`
	Scheme    string `json:"scheme"`
	Authority string `json:"authority,omitempty"`
	Path      string `json:"path"`
	Query     string `json:"query,omitempty"`
	Fragment  string `json:"fragment,omitempty"`
}

// FileURI is URI.file for an absolute path.
func FileURI(path string) URI {
	return URI{Mid: 1, Scheme: "file", Path: filepath.ToSlash(path)}
}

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
type ExtensionID struct {
	Value string `json:"value"`
	Lower string `json:"_lower"`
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
