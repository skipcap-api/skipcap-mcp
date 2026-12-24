// Command skipcap-mcp is the MCP server of SkipCap: it lets an AI agent solve
// CAPTCHAs through the SkipCap API over stdio.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Set at release: -ldflags "-X main.version=v0.1.0 -X main.commit=abc123".
var (
	version = "dev"
	commit  = ""
)

const usage = `skipcap-mcp: the SkipCap MCP server for AI agents (stdio).

Add it to your MCP client as a stdio server. Settings come from environment variables:
  SKIPCAP_API_KEY       your API key from the SkipCap dashboard (required for solving)
  SKIPCAP_MAX_TASKS     tasks one server run may send, default 100, 0 for no limit
  SKIPCAP_WAIT_SECONDS  how long one tool call waits for the answer, 10 to 280, default 45
  SKIPCAP_BASE_URL      address of the API, default https://api.skipcap.io

Flags:
  --version  print the version
  --help     print this help
`

func buildCommit() string {
	if commit != "" {
		return commit
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 12 {
				return s.Value[:12]
			}
		}
	}
	return "unknown"
}

// logError writes an error to stderr without any API key in it: a setting
// may hold the key by mistake.
func logError(w io.Writer, err error, apiKey string) {
	fmt.Fprintln(w, "skipcap-mcp:", redact(err.Error(), strings.TrimSpace(apiKey)))
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-version", "version":
			if len(os.Args) != 2 {
				fmt.Fprintf(os.Stderr, "skipcap-mcp: unexpected arguments after %q\n\n%s", os.Args[1], usage)
				os.Exit(2)
			}
			fmt.Printf("skipcap-mcp %s (%s)\n", version, buildCommit())
			return
		case "--help", "-help", "-h", "help":
			if len(os.Args) != 2 {
				fmt.Fprintf(os.Stderr, "skipcap-mcp: unexpected arguments after %q\n\n%s", os.Args[1], usage)
				os.Exit(2)
			}
			fmt.Print(usage)
			return
		default:
			fmt.Fprintf(os.Stderr, "skipcap-mcp: unknown argument %q\n\n%s", os.Args[1], usage)
			os.Exit(2)
		}
	}
	cfg, err := loadConfigFromEnv()
	if err != nil {
		logError(os.Stderr, err, os.Getenv("SKIPCAP_API_KEY"))
		os.Exit(2)
	}
	srv, err := newServer(cfg, newAPIClient("skipcap-mcp/"+version))
	if err != nil {
		logError(os.Stderr, err, cfg.apiKey)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(os.Stderr, "skipcap-mcp %s started\n", version)
	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		logError(os.Stderr, err, cfg.apiKey)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "skipcap-mcp stopped")
}
