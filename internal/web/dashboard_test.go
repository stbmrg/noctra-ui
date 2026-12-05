package web

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func renderDashboardContent(t *testing.T, overview *overviewData) string {
	t.Helper()
	funcs := template.FuncMap{
		"human":      mita.HumanBytes,
		"shortTime":  shortTime,
		"default":    defaultStr,
		"u64":        func(v uint64) int64 { return int64(v) },
		"statusText": statusText,
	}
	tpl := buildTemplates(funcs, []string{"dashboard"})["dashboard"]
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "content", pageData{
		Translate: Translator("ru"),
		Data:      &dashboardData{Overview: overview},
	}); err != nil {
		t.Fatalf("render dashboard: %v", err)
	}
	return out.String()
}

func TestDashboardShowsNoUsersHint(t *testing.T) {
	got := renderDashboardContent(t, &overviewData{Installed: true, Status: "IDLE"})
	if !strings.Contains(got, T("ru", "diag.no_users_hint")) {
		t.Fatal("dashboard is missing the diagnostics no-users hint")
	}
	if !strings.Contains(got, `href="/users"`) {
		t.Fatal("dashboard hint has no link to users")
	}
}

func TestDashboardNoUsersHintHiddenWhenRunning(t *testing.T) {
	got := renderDashboardContent(t, &overviewData{Installed: true, Status: "RUNNING", Running: true})
	if strings.Contains(got, T("ru", "diag.no_users_hint")) {
		t.Fatal("dashboard should not show the no-users hint while mita is running")
	}
}
