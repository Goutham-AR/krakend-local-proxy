package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
	"krakend-local-proxy/internal/proxy"
)

const version = "0.2.0"

var (
	flagConfig     string
	flagPort       int
	flagPrefix     string
	flagOverride   []string
	flagDryRun     bool
	flagLogLevel   string
	flagWatch      bool
	flagWorkspaces string
)

func main() {
	root := &cobra.Command{
		Use:   "krakend-local-proxy",
		Short: "Local API gateway proxy built from KrakenD configuration",
		Long: `krakend-local-proxy reads KrakenD service.json + plugins.json configuration files
and starts a local reverse-proxy server that mirrors the KrakenD gateway.

Single-workspace mode (backward compatible):
  krakend-local-proxy --config ../fms/services --prefix /fms

Multi-workspace mode (workspaces.yaml):
  krakend-local-proxy --workspaces ./workspaces.yaml

Use --override to redirect specific services to locally-running instances
while everything else is proxied to the upstream dev environment.`,
		Version:      version,
		SilenceUsage: true,
		RunE:         run,
	}

	root.Flags().StringVar(&flagConfig, "config", "./services", "Path to the services configuration directory (single-workspace mode)")
	root.Flags().IntVar(&flagPort, "port", 8080, "Port to listen on")
	root.Flags().StringVar(&flagPrefix, "prefix", "/fms", "Gateway path prefix for all routes (single-workspace mode)")
	root.Flags().StringVar(&flagWorkspaces, "workspaces", "", "Path to workspaces.yaml for multi-workspace mode")
	root.Flags().StringArrayVar(&flagOverride, "override", nil, "Override a service host: [workspace:]service-name=http://localhost:PORT (repeatable)")
	root.Flags().BoolVar(&flagDryRun, "dry-run", false, "Print route table and exit without starting the server")
	root.Flags().StringVar(&flagLogLevel, "log-level", "info", "Log level: debug, info, warn, error")
	root.Flags().BoolVar(&flagWatch, "watch", false, "Watch config files and reload on change")

	root.AddCommand(newResolveCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func run(cmd *cobra.Command, args []string) error {
	configureLogger(flagLogLevel)

	// Parse overrides.
	overrides, err := override.New(flagOverride)
	if err != nil {
		return fmt.Errorf("invalid --override flag: %w", err)
	}

	// Resolve workspaces: prefer --workspaces file; fall back to single-workspace flags.
	var workspaces []config.WorkspaceConfig
	if flagWorkspaces != "" {
		if cmd.Flags().Changed("config") || cmd.Flags().Changed("prefix") {
			log.Warn().Msg("--workspaces is set; --config and --prefix flags are ignored")
		}
		workspaces, err = config.LoadWorkspacesFile(flagWorkspaces)
		if err != nil {
			return fmt.Errorf("loading workspaces: %w", err)
		}
		log.Info().Str("file", flagWorkspaces).Int("workspaces", len(workspaces)).Msg("loaded workspaces file")
	} else {
		workspaces = config.SingleWorkspace(flagConfig, flagPrefix)
		log.Info().Str("config", flagConfig).Str("prefix", flagPrefix).Msg("loading configuration")
	}

	// Load configuration across all workspaces.
	cfg, err := config.Load(workspaces)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Build the server (but don't start it yet if dry-run).
	srv := proxy.New(cfg, overrides, flagPort)

	if flagDryRun {
		printDryRun(cfg, overrides, srv.Routes())
		return nil
	}

	printBanner(cfg, overrides, srv.Routes())

	// Start hot-reload watcher in background if requested.
	if flagWatch {
		go srv.WatchAndReload(workspaces, overrides)
	}

	return srv.Start()
}

// printBanner prints the startup information.
func printBanner(cfg *config.GatewayConfig, overrides *override.Map, routes []proxy.RouteInfo) {
	fmt.Printf("\n")
	fmt.Printf("  🚀  krakend-local-proxy  v%s\n", version)
	fmt.Printf("  ──────────────────────────────────────────\n")

	if len(cfg.Workspaces) == 1 {
		fmt.Printf("  📂  Config:    %s\n", cfg.Workspaces[0].ServicesDir)
		fmt.Printf("  🌐  Prefix:    %s\n", cfg.Workspaces[0].Prefix)
	} else {
		fmt.Printf("  📂  Workspaces:\n")
		for _, ws := range cfg.Workspaces {
			wsRouteCount := countWorkspaceRoutes(routes, ws.Name)
			fmt.Printf("      %-20s  %-20s  %s  (%d routes)\n", ws.Name, ws.Prefix, ws.ServicesDir, wsRouteCount)
		}
	}

	fmt.Printf("  🔌  Port:      %d\n", flagPort)
	fmt.Printf("  📋  Services:  %d  |  Routes: %d\n", len(cfg.Services), len(cfg.Routes))

	overrideMap := overrides.All()
	if len(overrideMap) > 0 {
		fmt.Printf("\n  🔀  Host Overrides:\n")
		for svc, host := range overrideMap {
			count := countServiceRoutes(routes, svc)
			fmt.Printf("      %-30s → %s  (%d routes)\n", svc, host, count)
		}
	}

	fmt.Printf("\n  Sample routes (first 8):\n")
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  METHOD\tGATEWAY PATH\tDOWNSTREAM\n")
	fmt.Fprintf(tw, "  ──────\t────────────\t──────────\n")
	shown := 0
	for _, r := range routes {
		if shown >= 8 {
			break
		}
		marker := ""
		if r.OverrideActive {
			marker = "  ← override"
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s%s\n", r.Method, r.GatewayPath, r.DownstreamURL, marker)
		shown++
	}
	if len(routes) > 8 {
		fmt.Fprintf(tw, "  ...\t(%d more routes — see /__proxy/routes)\t\n", len(routes)-8)
	}
	_ = tw.Flush()

	fmt.Printf("\n  ✅  Listening on http://localhost:%d\n", flagPort)
	fmt.Printf("  ❤️   Health:     http://localhost:%d/__proxy/health\n", flagPort)
	fmt.Printf("  📌  Routes:     http://localhost:%d/__proxy/routes\n\n", flagPort)
}

// printDryRun prints the full route table and exits.
func printDryRun(cfg *config.GatewayConfig, overrides *override.Map, routes []proxy.RouteInfo) {
	overrideMap := overrides.All()

	fmt.Printf("\nkrakend-local-proxy v%s — dry run\n", version)

	if len(cfg.Workspaces) == 1 {
		fmt.Printf("Config: %s | Prefix: %s | Services: %d | Routes: %d\n\n",
			cfg.Workspaces[0].ServicesDir, cfg.Workspaces[0].Prefix, len(cfg.Services), len(routes))
	} else {
		fmt.Printf("Workspaces: %d | Services: %d | Routes: %d\n", len(cfg.Workspaces), len(cfg.Services), len(routes))
		for _, ws := range cfg.Workspaces {
			fmt.Printf("  %-20s  %-20s  %s\n", ws.Name, ws.Prefix, ws.ServicesDir)
		}
		fmt.Println()
	}

	if len(overrideMap) > 0 {
		fmt.Println("Active overrides:")
		for svc, host := range overrideMap {
			fmt.Printf("  %s → %s\n", svc, host)
		}
		fmt.Println()
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "METHOD\tGATEWAY PATH\tDOWNSTREAM URL\tSERVICE\tVERSION\tWORKSPACE\tOVERRIDE\n")
	fmt.Fprintf(tw, "──────\t────────────\t──────────────\t───────\t───────\t─────────\t────────\n")

	for _, r := range routes {
		overrideFlag := ""
		if r.OverrideActive {
			overrideFlag = "YES"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Method, r.GatewayPath, r.DownstreamURL, r.ServiceName, r.Version, r.Workspace, overrideFlag)
	}
	_ = tw.Flush()

	// Print timing summary.
	fmt.Printf("\n%d routes registered in %s\n", len(routes), time.Since(time.Now()).Truncate(time.Millisecond))
}

// configureLogger sets up zerolog with the requested level and human-readable output.
func configureLogger(level string) {
	output := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: "15:04:05"}
	log.Logger = log.Output(output)

	switch strings.ToLower(level) {
	case "debug":
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case "warn", "warning":
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case "error":
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

// countServiceRoutes returns how many routes belong to the given service name
// (matched against the full override key which may be "workspace:service" or "service").
func countServiceRoutes(routes []proxy.RouteInfo, overrideKey string) int {
	count := 0
	for _, r := range routes {
		// Match both scoped ("fms:billing-apis") and global ("billing-apis") keys.
		if r.ServiceName == overrideKey || r.Workspace+":"+r.ServiceName == overrideKey {
			count++
		}
	}
	return count
}

// countWorkspaceRoutes returns how many routes belong to the given workspace.
func countWorkspaceRoutes(routes []proxy.RouteInfo, workspace string) int {
	count := 0
	for _, r := range routes {
		if r.Workspace == workspace {
			count++
		}
	}
	return count
}
