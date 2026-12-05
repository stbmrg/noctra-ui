package web

import (
	"testing"
	"time"
)

func TestBackupDue(t *testing.T) {
	day := func(y int, m time.Month, d, h int) time.Time {
		return time.Date(y, m, d, h, 0, 0, 0, time.Local)
	}
	if backupDue("daily", time.Time{}, day(2026, 1, 2, 3)) {
		t.Fatal("daily backup must not run before 04:00")
	}
	if !backupDue("daily", time.Time{}, day(2026, 1, 2, 4)) {
		t.Fatal("first daily backup must run at 04:00")
	}
	if backupDue("daily", day(2026, 1, 2, 4), day(2026, 1, 2, 23)) {
		t.Fatal("daily backup must run only once per day")
	}
	if !backupDue("daily", day(2026, 1, 2, 4), day(2026, 1, 3, 4)) {
		t.Fatal("next daily backup must run")
	}
	if !backupDue("3days", day(2026, 1, 2, 4), day(2026, 1, 5, 4)) {
		t.Fatal("3-day backup must run after 72 hours")
	}
	if backupDue("3days", day(2026, 1, 2, 4), day(2026, 1, 5, 3)) {
		t.Fatal("3-day backup must not run before 04:00")
	}
}
