// Command noctra-node is the managed-node agent for Noctra UI.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/nodeagent"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version", "-version":
		fmt.Println("noctra-node", config.Version)
	case "init":
		runInit(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "help", "--help", "-h":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `noctra-node — private agent for managed Noctra UI nodes

Usage:
  noctra-node init  [--dir DIR] [--listen ADDR] [--mita-bin PATH] [--allow-cidrs LIST] [--force]
                    [--panel URL --code CODE [--panel-ca PATH]]
  noctra-node serve [--config PATH] [--allow-insecure]
  noctra-node version

The agent exposes only HTTPS /v1/health and /v1/sync. It does not accept shell
commands and never receives the addresses or tokens of other nodes.`)
}

func runInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	dir := fs.String("dir", nodeagent.DefaultDir, "configuration directory")
	listen := fs.String("listen", nodeagent.DefaultListen, "listen address, preferably a private/VPN IP")
	mitaBin := fs.String("mita-bin", "/usr/bin/mita", "path to the mita binary")
	allowCIDRs := fs.String("allow-cidrs", "", "optional comma-separated panel IP/CIDR allowlist")
	force := fs.Bool("force", false, "replace an existing configuration")
	panelURL := fs.String("panel", "", "panel base URL for one-time code enrollment")
	code := fs.String("code", "", "one-time enrollment code from the panel")
	panelCA := fs.String("panel-ca", "", "optional PEM CA for the panel HTTPS certificate")
	_ = fs.Parse(args)
	var cidrs []string
	for _, item := range strings.Split(*allowCIDRs, ",") {
		if item = strings.TrimSpace(item); item != "" {
			cidrs = append(cidrs, item)
		}
	}
	res, err := nodeagent.Init(nodeagent.InitOptions{
		Dir: *dir, Listen: *listen, MitaBin: *mitaBin, AllowCIDRs: cidrs, Force: *force,
		PanelURL: *panelURL, EnrollmentCode: *code, PanelCA: *panelCA, AgentVersion: config.Version,
	})
	if err != nil {
		log.Fatalf("init: %v", err)
	}
	tokenLine := res.Token
	if res.Enrolled {
		tokenLine = "received from the panel and saved in config"
	}
	fmt.Printf(`Noctra node initialised.

Config:       %s
Listen:       %s
Token:        %s
Fingerprint:  %s

`, res.ConfigPath, res.Listen, tokenLine, res.Fingerprint)
	if res.Enrolled {
		fmt.Printf(`The agent is registered with the panel. Start the service:
  systemctl enable --now noctra-node

Then return to the panel and click Check, followed by Sync.
`)
		return
	}
	fmt.Printf(`Add these values in the panel: Nodes → Add node.
  - management URL: https://%s
  - token and fingerprint exactly as printed above
  - public address/ports: the address clients use for mita (not the agent port)

The agent config is readable by root only. Keep the token secret.
Start the agent with:
  noctra-node serve --config %s
`, res.Listen, res.ConfigPath)
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configPath := fs.String("config", nodeagent.DefaultDir+"/config.json", "agent config path")
	allowInsecure := fs.Bool("allow-insecure", false, "use plain HTTP; only for local development")
	_ = fs.Parse(args)
	cfg, err := nodeagent.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	agent, err := nodeagent.New(cfg, *allowInsecure)
	if err != nil {
		log.Fatalf("agent: %v", err)
	}
	if *allowInsecure {
		log.Printf("WARNING: agent is running without TLS; do not expose this port")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("noctra-node listening on %s", cfg.Listen)
	if err := agent.Serve(ctx); err != nil && ctx.Err() == nil {
		log.Fatalf("serve: %v", err)
	}
}
