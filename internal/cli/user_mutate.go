package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

func runUserDel(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true},
		map[string]bool{"dry-run": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "user del:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	}
	if len(p.pos) != 1 {
		fmt.Fprintln(stderr, "user del: exactly one username is required")
		return ExitUsage
	}
	username := strings.TrimSpace(p.pos[0])
	env, err := openCommandEnv(p.values["data-dir"], p.values["mita-bin"], true)
	if err != nil {
		fmt.Fprintln(stderr, "user del:", err)
		return 1
	}
	defer env.Close()
	u, err := env.Store.UserByUsername(username)
	if err != nil {
		fmt.Fprintln(stderr, "user del:", err)
		return 1
	}
	if u == nil {
		fmt.Fprintf(stderr, "user %q not found\n", username)
		return 1
	}
	if p.bools["dry-run"] {
		fmt.Fprintf(stdout, "[dry-run] would delete user %q and revoke node credentials\n", username)
		return ExitOK
	}
	lock, ok := lockForWrite(env, stderr)
	if !ok {
		return 1
	}
	defer lock.Release()
	if err := env.Store.DeleteUser(u.ID); err != nil {
		fmt.Fprintln(stderr, "user del:", err)
		return 1
	}
	_ = env.Store.DeleteGuardState(u.ID)
	_ = env.Store.DeleteNodeUsersByUsername(u.Username)
	_ = env.Store.Audit("cli", "user_delete", u.Username, "cli")
	ctx, cancel := applyCtx()
	applyErr := applyCLI(ctx, env, stderr)
	cancel()
	fmt.Fprintf(stdout, "deleted user %q\n", username)
	if applyErr != nil {
		fmt.Fprintln(stderr, "user deleted, but", applyErr)
		return 1
	}
	return ExitOK
}

func runUserPasswd(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true, "password": true},
		map[string]bool{"dry-run": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "user passwd:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	}
	if len(p.pos) != 1 {
		fmt.Fprintln(stderr, "user passwd: exactly one username is required")
		return ExitUsage
	}
	username := strings.TrimSpace(p.pos[0])
	password := p.values["password"]
	if password != "" && len(password) < 8 {
		fmt.Fprintln(stderr, "user passwd: password must be at least 8 characters")
		return ExitUsage
	}
	env, err := openCommandEnv(p.values["data-dir"], p.values["mita-bin"], true)
	if err != nil {
		fmt.Fprintln(stderr, "user passwd:", err)
		return 1
	}
	defer env.Close()
	u, err := env.Store.UserByUsername(username)
	if err != nil {
		fmt.Fprintln(stderr, "user passwd:", err)
		return 1
	}
	if u == nil {
		fmt.Fprintf(stderr, "user %q not found\n", username)
		return 1
	}
	if p.bools["dry-run"] {
		if password != "" {
			fmt.Fprintf(stdout, "[dry-run] would set the password for %q from --password\n", username)
		} else {
			fmt.Fprintf(stdout, "[dry-run] would generate a new password for %q\n", username)
		}
		return ExitOK
	}
	generated := false
	if password == "" {
		password = cryptox.RandomPassword(18)
		generated = true
	}
	enc, err := cryptox.Encrypt(env.Key, password)
	if err != nil {
		fmt.Fprintln(stderr, "user passwd:", err)
		return 1
	}
	lock, ok := lockForWrite(env, stderr)
	if !ok {
		return 1
	}
	defer lock.Release()
	u.PasswordEnc = enc
	if err := env.Store.UpdateUser(u); err != nil {
		fmt.Fprintln(stderr, "user passwd:", err)
		return 1
	}
	_ = env.Store.DeleteNodeUsersByUsername(u.Username)
	_ = env.Store.Audit("cli", "user_new_password", u.Username, "cli")
	ctx, cancel := applyCtx()
	applyErr := applyCLI(ctx, env, stderr)
	cancel()
	fmt.Fprintf(stdout, "updated password for %q\n", username)
	if generated {
		fmt.Fprintf(stdout, "  password: %s\n", password)
	}
	if applyErr != nil {
		fmt.Fprintln(stderr, "password updated, but", applyErr)
		return 1
	}
	return ExitOK
}
