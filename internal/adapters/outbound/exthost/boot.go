package exthost

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/vinaycharlie01/gocode/internal/adapters/outbound/exthost/protocol"
)

// configurationModel is configuration.ts IConfigurationModel.
type configurationModel struct {
	Contents  map[string]any `json:"contents"`
	Keys      []string       `json:"keys"`
	Overrides []any          `json:"overrides"`
}

func emptyModel() configurationModel {
	return configurationModel{Contents: map[string]any{}, Keys: []string{}, Overrides: []any{}}
}

// configurationInitData is extHost.protocol.ts IConfigurationInitData.
type configurationInitData struct {
	Defaults            configurationModel `json:"defaults"`
	Policy              configurationModel `json:"policy"`
	Application         configurationModel `json:"application"`
	UserLocal           configurationModel `json:"userLocal"`
	UserRemote          configurationModel `json:"userRemote"`
	Workspace           configurationModel `json:"workspace"`
	Folders             []any              `json:"folders"`
	ConfigurationScopes []any              `json:"configurationScopes"`
}

// extensionsDelta is extensionHostProtocol.ts IExtensionDescriptionDelta.
type extensionsDelta struct {
	VersionID           int                 `json:"versionId"`
	ToRemove            []ExtensionID       `json:"toRemove"`
	ToAdd               []any               `json:"toAdd"`
	AddActivationEvents map[string][]string `json:"addActivationEvents"`
	MyToRemove          []ExtensionID       `json:"myToRemove"`
	MyToAdd             []ExtensionID       `json:"myToAdd"`
}

// workbenchModeEditor is workspace.ts WorkbenchMode.Editor.
const workbenchModeEditor = 1

// editorTabGroup is extHost.protocol.ts IEditorTabGroupDto.
type editorTabGroup struct {
	IsActive   bool  `json:"isActive"`
	ViewColumn int   `json:"viewColumn"` // EditorGroupColumn: the 0-based index in grid order
	Tabs       []any `json:"tabs"`
	GroupID    int   `json:"groupId"`
}

// initialTabGroup is what MainThreadEditorTabs._createTabsModel sends for a
// new window: its one editor group, active, empty, first in the grid, with
// the first id EditorGroupModel.IDS gives (0). Upstream never sends an empty
// model (it skips zero groups), and extensions read window.tabGroups.activeTabGroup
// at activation (typescript-language-features does).
var initialTabGroup = editorTabGroup{IsActive: true, ViewColumn: 0, Tabs: []any{}, GroupID: 0}

// telemetryLevelNone is telemetry.ts TelemetryLevel.NONE: telemetry is
// removed (port/notes.md, decision "telemetry").
const telemetryLevelNone = 0

// Boot sends what the main-thread customers send when they are created
// (MainThreadConfiguration, MainThreadWorkspace, MainThreadTelemetry,
// MainThreadEditorTabs), then $startExtensionHost, which the host answers
// once its eager extensions are activated (extHostExtensionService.ts
// _startExtensionHost). Configuration and extensions are empty until the
// configuration and extension services are ported.
func Boot(ctx context.Context, rpc *RPC) error {
	empty := emptyModel()
	notifications := []struct {
		proxy  protocol.ProxyID
		method string
		args   []any
	}{
		{protocol.ProxyExtHostConfiguration, "$initializeConfiguration", []any{configurationInitData{
			Defaults: empty, Policy: empty, Application: empty, UserLocal: empty, UserRemote: empty, Workspace: empty,
			Folders: []any{}, ConfigurationScopes: []any{},
		}}},
		{protocol.ProxyExtHostWorkspace, "$initializeWorkspace", []any{nil, workbenchModeEditor, true}},
		{protocol.ProxyExtHostTelemetry, "$initializeTelemetryLevel", []any{telemetryLevelNone, false}},
		{protocol.ProxyExtHostEditorTabs, "$acceptEditorTabModel", []any{[]editorTabGroup{initialTabGroup}}},
	}
	for _, n := range notifications {
		if err := rpc.Notify(n.proxy, n.method, n.args...); err != nil {
			return fmt.Errorf("boot: %w", err)
		}
	}
	delta := extensionsDelta{ToRemove: []ExtensionID{}, ToAdd: []any{}, AddActivationEvents: map[string][]string{}, MyToRemove: []ExtensionID{}, MyToAdd: []ExtensionID{}}
	if _, err := rpc.Call(ctx, protocol.ProxyExtHostExtensionService, "$startExtensionHost", []any{delta}, false); err != nil {
		return fmt.Errorf("boot: %w", err)
	}
	return nil
}

// RegisterStartupActors answers the calls the host makes while it starts,
// before the main-thread services behind them are ported. Each answer is the
// value the host needs to go on; the actors are stubs in the ledger
// (seam/main-thread-actors).
func RegisterStartupActors(rpc *RPC) {
	none := func(context.Context, Request) (any, error) { return nil, nil }
	stubs := []struct {
		proxy  protocol.ProxyID
		method string
	}{
		{protocol.ProxyMainThreadLogger, "$registerLogger"},
		{protocol.ProxyMainThreadCommands, "$registerCommand"},
		{protocol.ProxyMainThreadTerminalService, "$registerProcessSupport"},
		{protocol.ProxyMainThreadSearch, "$registerTextSearchProvider"},
		{protocol.ProxyMainThreadTask, "$registerSupportedExecutions"},
		{protocol.ProxyMainThreadTask, "$registerTaskSystem"},
		{protocol.ProxyMainThreadDebugService, "$registerDebugTypes"},
		{protocol.ProxyMainThreadExtensionService, "$onWillActivateExtension"},
		{protocol.ProxyMainThreadExtensionService, "$onDidActivateExtension"},
		{protocol.ProxyMainThreadExtensionService, "$setPerformanceMarks"},
		// No extension state is stored yet: undefined is what a first run reads.
		{protocol.ProxyMainThreadStorage, "$initializeExtensionStorage"},
	}
	for _, s := range stubs {
		rpc.Handle(s.proxy, s.method, none)
	}
	// extHostWindow.ts destructures { isFocused, isActive }.
	// Telemetry is removed (port/notes.md, decision "telemetry"): main drops
	// every event the host still reports.
	for _, method := range []string{"$publicLog", "$publicLog2"} {
		rpc.Handle(protocol.ProxyMainThreadTelemetry, method, none)
	}
	rpc.Handle(protocol.ProxyMainThreadWindow, "$getInitialState", func(context.Context, Request) (any, error) {
		return map[string]bool{"isFocused": true, "isActive": true}, nil
	})
	// extHostLanguageModelTools.ts iterates the tools.
	rpc.Handle(protocol.ProxyMainThreadLanguageModelTools, "$getTools", func(context.Context, Request) (any, error) {
		return []any{}, nil
	})
	rpc.Handle(protocol.ProxyMainThreadConsole, "$logExtensionHostMessage", func(_ context.Context, req Request) (any, error) {
		rpc.logger.Info("extension host console", "message", json.RawMessage(req.Args))
		return nil, nil
	})
	for _, method := range []string{"$onExtensionActivationError", "$onExtensionRuntimeError"} {
		rpc.Handle(protocol.ProxyMainThreadExtensionService, method, func(_ context.Context, req Request) (any, error) {
			rpc.logger.Error("extension error", "method", req.Method, "args", json.RawMessage(req.Args))
			return nil, nil
		})
	}
	rpc.Handle(protocol.ProxyMainThreadErrors, "$onUnexpectedError", func(_ context.Context, req Request) (any, error) {
		rpc.logger.Error("extension host unexpected error", "error", json.RawMessage(req.Args))
		return nil, nil
	})
}
