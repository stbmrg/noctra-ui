package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func runUserAdd(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true, "password": true, "quota": true, "days": true, "note": true, "tags": true, "expires": true},
		map[string]bool{"disabled": true, "dry-run": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "user add:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	}
	if len(p.pos) != 1 {
		fmt.Fprintln(stderr, "user add: exactly one username is required")
		return ExitUsage
	}
	username := strings.TrimSpace(p.pos[0])
	if !cliUsernameRe.MatchString(username) {
		fmt.Fprintf(stderr, "user add: invalid username %q (use letters, digits, _ . -; max 32 chars)\n", username)
		return ExitUsage
	}
	password := p.values["password"]
	if password != "" && len(password) < 8 {
		fmt.Fprintln(stderr, "user add: password must be at least 8 characters")
		return ExitUsage
	}
	note := strings.TrimSpace(p.values["note"])
	tags := strings.TrimSpace(p.values["tags"])
	if len(tags) > 200 {
		fmt.Fprintln(stderr, "user add: tags are too long (max 200 chars)")
		return ExitUsage
	}
	expires := strings.TrimSpace(p.values["expires"])
	if !validExpiryCLI(expires) {
		fmt.Fprintln(stderr, "user add: --expires must be YYYY-MM-DD")
		return ExitUsage
	}
	quotaRaw, hasQuota := p.value("quota")
	daysRaw, hasDays := p.value("days")
	quotaMB, quotaDays := 0, 0
	if hasQuota {
		mb, err := parseQuotaMB(quotaRaw)
		if err != nil {
			fmt.Fprintln(stderr, "user add:", err)
			return ExitUsage
		}
		if mb > 0 {
			quotaMB = mb
			quotaDays = 30
			if hasDays {
				n, err := strconv.Atoi(strings.TrimSpace(daysRaw))
				if err != nil || n < 1 || n > 3650 {
					fmt.Fprintln(stderr, "user add: --days must be 1..3650")
					return ExitUsage
				}
				quotaDays = n
			}
		} else if hasDays {
			fmt.Fprintln(stderr, "user add: --days requires a positive --quota")
			return ExitUsage
		}
	} else if hasDays {
		fmt.Fprintln(stderr, "user add: --days requires --quota")
		return ExitUsage
	}
	enabled := !p.bools["disabled"]
	env, err := openCommandEnv(p.values["data-dir"], p.values["mita-bin"], true)
	if err != nil {
		fmt.Fprintln(stderr, "user add:", err)
		return 1
	}
	defer env.Close()
	if existing, _ := env.Store.UserByUsername(username); existing != nil {
		fmt.Fprintf(stderr, "user %q already exists\n", username)
		return 1
	}
	if p.bools["dry-run"] {
		fmt.Fprintf(stdout, "[dry-run] would create user %q (quota: %s, expires: %s, enabled: %v)\n",
			username, formatQuota(quotaDays, quotaMB), defaultDash(expires), enabled)
		return ExitOK
	}
	generated := false
	if password == "" {
		password = cryptox.RandomPassword(18)
		generated = true
	}
	enc, err := cryptox.Encrypt(env.Key, password)
	if err != nil {
		fmt.Fprintln(stderr, "user add:", err)
		return 1
	}
	lock, ok := lockForWrite(env, stderr)
	if !ok {
		return 1
	}
	defer lock.Release()
	u := &store.User{
		Username: username, PasswordEnc: enc, Enabled: enabled, Note: note, Tags: tags,
		QuotaDays: quotaDays, QuotaMB: quotaMB, ExpiresAt: expires,
		SubToken: cryptox.RandomToken(16),
	}
	if err := env.Store.CreateUser(u); err != nil {
		if strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
			fmt.Fprintf(stderr, "user %q already exists\n", username)
		} else {
			fmt.Fprintln(stderr, "user add:", err)
		}
		return 1
	}
	_ = env.Store.Audit("cli", "user_create", username, "cli")
	ctx, cancel := applyCtx()
	applyErr := applyCLI(ctx, env, stderr)
	cancel()
	fmt.Fprintf(stdout, "created user %q\n", username)
	if generated {
		fmt.Fprintf(stdout, "  password: %s\n", password)
	}
	if quotaDays > 0 && quotaMB > 0 {
		fmt.Fprintf(stdout, "  quota: %s\n", formatQuota(quotaDays, quotaMB))
	}
	if expires != "" {
		fmt.Fprintf(stdout, "  expires: %s\n", expires)
	}
	fmt.Fprintf(stdout, "  status: %s\n", map[bool]string{true: "enabled", false: "disabled"}[enabled])
	if applyErr != nil {
		fmt.Fprintln(stderr, "user created, but", applyErr)
		return 1
	}
	fmt.Fprintf(stdout, "Run `noctra-ui show %s` to print connection details.\n", username)
	return ExitOK
}
