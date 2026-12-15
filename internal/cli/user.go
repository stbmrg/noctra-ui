package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/stbmrg/noctra-ui/internal/lockfile"
)

// RunUser implements `noctra-ui user ...`.
func RunUser(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, userUsage)
		return ExitUsage
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	case "list", "ls":
		return runUserList(args[1:], stdout, stderr)
	case "add", "create":
		return runUserAdd(args[1:], stdout, stderr)
	case "del", "delete", "rm":
		return runUserDel(args[1:], stdout, stderr)
	case "passwd", "password", "rotate":
		return runUserPasswd(args[1:], stdout, stderr)
	case "quota":
		return runUserQuota(args[1:], stdout, stderr)
	case "show":
		return RunShow(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "user: unknown subcommand %q\n", args[0])
		fmt.Fprint(stderr, userUsage)
		return ExitUsage
	}
}

func runUserList(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"data-dir": true, "mita-bin": true},
		map[string]bool{"json": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "user list:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, userUsage)
		return ExitOK
	}
	if len(p.pos) > 0 {
		fmt.Fprintf(stderr, "user list: unexpected argument %q\n", p.pos[0])
		return ExitUsage
	}
	env, err := openCommandEnv(p.values["data-dir"], p.values["mita-bin"], false)
	if err != nil {
		fmt.Fprintln(stderr, "user list:", err)
		return 1
	}
	defer env.Close()
	users, err := env.Store.ListUsers()
	if err != nil {
		fmt.Fprintln(stderr, "user list:", err)
		return 1
	}
	if p.bools["json"] {
		items := make([]userListItem, 0, len(users))
		for _, u := range users {
			items = append(items, userListItem{
				ID: u.ID, Username: u.Username, Enabled: u.Enabled,
				QuotaDays: u.QuotaDays, QuotaMB: u.QuotaMB,
				ExpiresAt: u.ExpiresAt, Note: u.Note, Tags: u.Tags,
				CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
			})
		}
		b, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "user list:", err)
			return 1
		}
		fmt.Fprintln(stdout, string(b))
		return ExitOK
	}
	if len(users) == 0 {
		fmt.Fprintln(stdout, "no users")
		return ExitOK
	}
	now := time.Now()
	width := len("USERNAME")
	for _, u := range users {
		if len(u.Username) > width {
			width = len(u.Username)
		}
	}
	fmt.Fprintf(stdout, "%-*s  %-8s  %-16s  %-10s  %s\n", width, "USERNAME", "STATUS", "QUOTA", "EXPIRES", "NOTE")
	for _, u := range users {
		expires := u.ExpiresAt
		if expires == "" {
			expires = "-"
		}
		fmt.Fprintf(stdout, "%-*s  %-8s  %-16s  %-10s  %s\n", width, u.Username, userState(u, now), formatQuota(u.QuotaDays, u.QuotaMB), expires, u.Note)
	}
	return ExitOK
}

func lockForWrite(env *commandEnv, stderr io.Writer) (*lockfile.Lock, bool) {
	lock, err := env.lock()
	if err != nil {
		if errors.Is(err, lockfile.ErrLocked) {
			fmt.Fprintln(stderr, "error:", err)
		} else {
			fmt.Fprintln(stderr, "lock error:", err)
		}
		return nil, false
	}
	return lock, true
}

func applyCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 90*time.Second)
}
