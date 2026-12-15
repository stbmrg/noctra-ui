package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ops"
	"github.com/stbmrg/noctra-ui/internal/store"
)

var cliUsernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)

const userUsage = `Usage:
  noctra-ui user list [--json]
  noctra-ui user add <username> [--password PW] [--quota 50GB] [--days 30]
                    [--note TEXT] [--tags TEXT] [--expires YYYY-MM-DD] [--disabled] [--dry-run]
  noctra-ui user del <username> [--dry-run]
  noctra-ui user passwd <username> [--password PW] [--dry-run]
  noctra-ui user quota <username> <SIZE|off> [--days N] [--dry-run]
  noctra-ui user show <username> [--format ...] [--copy]

SIZE accepts GB/MB suffixes: 50GB, 500MB, or a plain number of gigabytes.
A quota window defaults to --days 30. Common flags: --data-dir DIR, --mita-bin PATH.
Mutating commands take the single-instance lock and apply the mita config.
`

func validExpiryCLI(v string) bool {
	if strings.TrimSpace(v) == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", v)
	return err == nil
}

// parseQuotaMB parses 50GB, 50G, 500MB, 500M or a plain number of gigabytes.
// It returns the size in megabytes; 0 means unlimited.
func parseQuotaMB(v string) (int, error) {
	s := strings.ToUpper(strings.TrimSpace(v))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, fmt.Errorf("empty quota")
	}
	mult := 1024 // gigabytes by default
	switch {
	case strings.HasSuffix(s, "GB"):
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "G"):
		s = strings.TrimSuffix(s, "G")
	case strings.HasSuffix(s, "MB"):
		s = strings.TrimSuffix(s, "MB")
		mult = 1
	case strings.HasSuffix(s, "M"):
		s = strings.TrimSuffix(s, "M")
		mult = 1
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid quota %q (examples: 50GB, 500MB, off)", v)
	}
	if n == 0 {
		return 0, nil
	}
	const maxMB = 100 * 1024 * 1024
	if n > maxMB/mult {
		return 0, fmt.Errorf("quota is too large")
	}
	return n * mult, nil
}

func formatQuota(days, mb int) string {
	if days <= 0 || mb <= 0 {
		return "unlimited"
	}
	if mb%1024 == 0 {
		return fmt.Sprintf("%d GB / %dd", mb/1024, days)
	}
	return fmt.Sprintf("%d MB / %dd", mb, days)
}

func userState(u *store.User, now time.Time) string {
	if !u.Enabled {
		return "disabled"
	}
	if !ops.UserActive(u, now) {
		return "expired"
	}
	return "enabled"
}

type userListItem struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Enabled   bool   `json:"enabled"`
	QuotaDays int    `json:"quota_days"`
	QuotaMB   int    `json:"quota_mb"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Note      string `json:"note,omitempty"`
	Tags      string `json:"tags,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

func defaultDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "never"
	}
	return v
}
