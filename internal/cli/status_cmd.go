package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
)

func printStatusText(w io.Writer, rep StatusReport) {
	fmt.Fprintf(w, "Noctra UI %s — %s\n", rep.Version, rep.DataDir)
	if rep.PanelURL != "" {
		fmt.Fprintf(w, "Panel: %s\n", rep.PanelURL)
	}
	marks := map[string]string{"ok": "[ ok ]", "warn": "[warn]", "fail": "[FAIL]"}
	for _, c := range rep.Checks {
		mark := marks[c.Status]
		if mark == "" {
			mark = "[" + c.Status + "]"
		}
		fmt.Fprintf(w, "%s %-16s %s\n", mark, c.Name, c.Detail)
	}
	fmt.Fprintf(w, "Overall: %s (exit %d)\n", strings.ToUpper(rep.Status), rep.ExitCode)
}

const statusUsage = `Usage: noctra-ui status [--json] [--data-dir DIR] [--mita-bin PATH]
       noctra-ui doctor [--json] [--data-dir DIR] [--mita-bin PATH]

Reports the health of the panel, database, mita, users, TLS and exit IP.
Exit codes: 0 = ok, 1 = warnings, 2 = failures, 3 = usage error.
`

// RunStatus implements `noctra-ui status` and its alias `doctor`.
func RunStatus(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true},
		map[string]bool{"json": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "status:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, statusUsage)
		return ExitOK
	}
	if len(p.pos) > 0 {
		fmt.Fprintf(stderr, "status: unexpected argument %q\n", p.pos[0])
		return ExitUsage
	}
	dataDir := resolveDataDir(p.values["data-dir"])
	mitaBin := resolveMitaBin(p.values["mita-bin"])
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	rep := buildStatus(ctx, dataDir, config.Version, mitaBin, defaultStatusDeps())
	if p.bools["json"] {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "status:", err)
			return ExitUsage
		}
		fmt.Fprintln(stdout, string(b))
	} else {
		printStatusText(stdout, rep)
	}
	return rep.ExitCode
}
