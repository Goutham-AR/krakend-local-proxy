package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"krakend-local-proxy/internal/config"
)

func newResolveCmd() *cobra.Command {
	var (
		resolveMethod     string
		resolveWorkspaces string
		resolveConfig     string
		resolvePrefix     string
	)

	cmd := &cobra.Command{
		Use:   "resolve <gateway-path>",
		Short: "Resolve a KrakenD gateway path to its downstream service URL",
		Long: `Resolve looks up a KrakenD gateway path in the loaded configuration and
prints the matching downstream service URL(s), along with the service name,
version, and workspace.

Path parameters in the pattern use the {param} notation — you can pass either
the exact pattern or a concrete path and both will be matched.

Examples:
  krakend-local-proxy resolve /fms/billing/v1/periods
  krakend-local-proxy resolve /fms/billing/v1/periods/{id} --method GET
  krakend-local-proxy resolve /data-platform/jobs/123 --workspaces ./workspaces.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			zerolog.SetGlobalLevel(zerolog.ErrorLevel)
			input := args[0]

			// Load workspaces.
			var (
				workspaces []config.WorkspaceConfig
				err        error
			)
			if resolveWorkspaces != "" {
				workspaces, err = config.LoadWorkspacesFile(resolveWorkspaces)
				if err != nil {
					return fmt.Errorf("loading workspaces: %w", err)
				}
			} else {
				workspaces = config.SingleWorkspace(resolveConfig, resolvePrefix)
			}

			cfg, err := config.Load(workspaces)
			if err != nil {
				return fmt.Errorf("loading config: %w", err)
			}

			type match struct {
				method        string
				gatewayPath   string
				downstreamURL string
				service       string
				version       string
				workspace     string
			}

			var matches []match
			for _, r := range cfg.Routes {
				prefix := cfg.PrefixMap[r.Workspace]
				fullGateway := resolveNormalizePath(prefix + r.GatewayPath)

				if !pathMatches(input, fullGateway) {
					continue
				}
				if resolveMethod != "" && !strings.EqualFold(r.Method, resolveMethod) {
					continue
				}

				matches = append(matches, match{
					method:        r.Method,
					gatewayPath:   fullGateway,
					downstreamURL: r.DownstreamHost + r.DownstreamPath,
					service:       r.ServiceName,
					version:       r.Version,
					workspace:     r.Workspace,
				})
			}

			if len(matches) == 0 {
				fmt.Fprintf(os.Stderr, "no routes found matching %q", input)
				if resolveMethod != "" {
					fmt.Fprintf(os.Stderr, " [method: %s]", strings.ToUpper(resolveMethod))
				}
				fmt.Fprintln(os.Stderr)
				return fmt.Errorf("no match")
			}

			tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintf(tw, "METHOD\tGATEWAY PATH\tDOWNSTREAM URL\tSERVICE\tVERSION\tWORKSPACE\n")
			fmt.Fprintf(tw, "──────\t────────────\t──────────────\t───────\t───────\t─────────\n")
			for _, m := range matches {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
					m.method, m.gatewayPath, m.downstreamURL, m.service, m.version, m.workspace)
			}
			_ = tw.Flush()

			return nil
		},
	}

	cmd.Flags().StringVarP(&resolveMethod, "method", "m", "", "Filter by HTTP method (GET, POST, PUT, DELETE, PATCH)")
	cmd.Flags().StringVar(&resolveWorkspaces, "workspaces", "", "Path to workspaces.yaml (multi-workspace mode)")
	cmd.Flags().StringVar(&resolveConfig, "config", "./services", "Path to services directory (single-workspace mode)")
	cmd.Flags().StringVar(&resolvePrefix, "prefix", "/fms", "Gateway path prefix (single-workspace mode)")

	return cmd
}

// resolveNormalizePath ensures the path starts with exactly one leading slash
// and has no trailing slash (unless it is the root "/").
func resolveNormalizePath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if p != "/" {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// pathMatches reports whether input matches a gateway path pattern.
// It handles two cases:
//  1. Exact string match (both may contain {param} placeholders).
//  2. Concrete path vs. parameterised pattern: each segment of pattern is either
//     a literal (must equal the input segment) or a {param} wildcard (matches any).
func pathMatches(input, pattern string) bool {
	if input == pattern {
		return true
	}

	inputSegs := splitPath(input)
	patternSegs := splitPath(pattern)

	if len(inputSegs) != len(patternSegs) {
		return false
	}

	for i, ps := range patternSegs {
		isParam := strings.HasPrefix(ps, "{") && strings.HasSuffix(ps, "}")
		if !isParam && !strings.EqualFold(inputSegs[i], ps) {
			return false
		}
	}
	return true
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
