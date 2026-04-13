package config

// Protocol represents the downstream communication protocol.
type Protocol string

const (
	ProtocolHTTP      Protocol = "http"
	ProtocolWebSocket Protocol = "websocket"
)

// WorkspaceConfig represents a single workspace declaration from workspaces.yaml.
type WorkspaceConfig struct {
	// Name is the logical identifier for this workspace (e.g., "fms").
	Name string `yaml:"name"`
	// Prefix is the URL path prefix for all routes in this workspace (e.g., "/fms").
	Prefix string `yaml:"prefix"`
	// ServicesDir is the path to the directory containing service subdirectories.
	ServicesDir string `yaml:"services_dir"`
}

// Route represents a single proxied endpoint derived from one path+method entry
// in a service.json file.
type Route struct {
	// Name is the unique identifier (the "summary" field).
	Name string
	// GatewayPath is the path that clients call on the gateway (the "description" field).
	// It does NOT include the workspace prefix (e.g., /fms).
	GatewayPath string
	// DownstreamPath is the actual path on the downstream service (the paths key).
	DownstreamPath string
	// Method is the HTTP method (GET, POST, PUT, DELETE, PATCH).
	Method string
	// ServiceName is the parent service directory name (e.g., "billing-apis").
	ServiceName string
	// Version is the version directory name (e.g., "v1", "v2.1").
	Version string
	// DownstreamHost is the base URL of the downstream service (copied from info.host).
	DownstreamHost string
	// Protocol indicates whether this route uses HTTP or WebSocket.
	Protocol Protocol
	// Workspace is the workspace this route belongs to (e.g., "fms").
	Workspace string
}

// Host returns the downstream base URL for this route.
func (r Route) Host() string {
	return r.DownstreamHost
}

// ServiceConfig holds the parsed configuration for one version of one service.
type ServiceConfig struct {
	// Name is the directory name under services/ (e.g., "billing-apis").
	Name string
	// Version is the version directory name (e.g., "v1").
	Version string
	// Title is the human-readable service title from info.title.
	Title string
	// Host is the downstream base URL (info.host).
	Host string
	// Protocol indicates whether this service uses HTTP or WebSocket.
	Protocol Protocol
	// Routes contains all routes parsed from this version's service.json.
	Routes []Route
	// Plugins holds the raw plugin configuration from plugins.json.
	Plugins PluginConfig
	// Workspace is the workspace this service belongs to (e.g., "fms").
	Workspace string
}

// PluginConfig holds the plugin configuration from plugins.json.
// Plugins are parsed but not enforced locally (auth is bypassed in dev).
type PluginConfig struct {
	// ServicePlugins are plugins applied to all routes in this service.
	ServicePlugins []PluginEntry
	// RoutePlugins maps a route name (summary) to its specific plugins.
	RoutePlugins []RoutePlugin
}

// PluginEntry is a generic plugin definition.
type PluginEntry struct {
	Name    string                 `json:"name"`
	Enabled bool                   `json:"enabled"`
	Config  map[string]interface{} `json:"-"`
}

// RoutePlugin associates plugins to a specific named route.
type RoutePlugin struct {
	RouteName string
	Plugins   []PluginEntry
}

// GatewayConfig is the top-level config object built from all parsed services and workspaces.
type GatewayConfig struct {
	// Workspaces holds the configuration for all loaded workspaces.
	Workspaces []WorkspaceConfig
	// PrefixMap maps a workspace name to its URL prefix (e.g., "fms" → "/fms").
	PrefixMap map[string]string
	// Services holds all parsed service configurations across all workspaces.
	Services []ServiceConfig
	// Routes is a flat list of all routes across all services and workspaces.
	Routes []Route
	// HostMap maps "workspace:service-name" to the downstream host URL.
	HostMap map[string]string
}
