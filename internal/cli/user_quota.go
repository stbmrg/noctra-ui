package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

func runUserQuota(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true, "days": true},
		map[string]bool{"dry-run": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "user quota:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	}
	if len(p.pos) != 2 {
		fmt.Fprintln(stderr, "usage: noctra-ui user quota <username> <SIZE|off> [--days N] [--dry-run]")
		return ExitUsage
	}
	username := strings.TrimSpace(p.pos[0])
	value := strings.ToLower(strings.TrimSpace(p.pos[1]))
	env, err := openCommandEnv(p.values["data-dir"], p.values["mita-bin"], true)
	if err != nil {
		fmt.Fprintln(stderr, "user quota:", err)
		return 1
	}
	defer env.Close()
	u, err := env.Store.UserByUsername(username)
	if err != nil {
		fmt.Fprintln(stderr, "user quota:", err)
		return 1
	}
	if u == nil {
		fmt.Fprintf(stderr, "user %q not found\n", username)
		return 1
	}
	quotaMB, quotaDays := 0, 0
	if value != "off" && value != "none" && value != "unlimited" && value != "0" {
		mb, err := parseQuotaMB(value)
		if err != nil {
			fmt.Fprintln(stderr, "user quota:", err)
			return ExitUsage
		}
		if mb > 0 {
			quotaMB = mb
			if raw, ok := p.value("days"); ok {
				n, err := strconv.Atoi(strings.TrimSpace(raw))
				if err != nil || n < 1 || n > 3650 {
					fmt.Fprintln(stderr, "user quota: --days must be 1..3650")
					return ExitUsage
				}
				quotaDays = n
			} else if u.QuotaDays > 0 {
				quotaDays = u.QuotaDays
			} else {
				quotaDays = 30
			}
		}
	}
	if p.bools["dry-run"] {
		fmt.Fprintf(stdout, "[dry-run] would set quota for %q to %s\n", username, formatQuota(quotaDays, quotaMB))
		return ExitOK
	}
	lock, ok := lockForWrite(env, stderr)
	if !ok {
		return 1
	}
	defer lock.Release()
	u.QuotaDays = quotaDays
	u.QuotaMB = quotaMB
	if err := env.Store.UpdateUser(u); err != nil {
		fmt.Fprintln(stderr, "user quota:", err)
		return 1
	}
	_ = env.Store.Audit("cli", "user_quota", fmt.Sprintf("%s=%s", u.Username, formatQuota(quotaDays, quotaMB)), "cli")
	ctx, cancel := applyCtx()
	applyErr := applyCLI(ctx, env, stderr)
	cancel()
	fmt.Fprintf(stdout, "quota for %q: %s\n", username, formatQuota(quotaDays, quotaMB))
	if applyErr != nil {
		fmt.Fprintln(stderr, "quota updated, but", applyErr)
		return 1
	}
	return ExitOK
}
