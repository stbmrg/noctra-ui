package web

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func renderDashboardContent(t *testing.T, overview *overviewData) string {
	return renderDashboardData(t, &dashboardData{Overview: overview})
}

func renderDashboardData(t *testing.T, data *dashboardData) string {
	t.Helper()
	funcs := template.FuncMap{
		"human":        mita.HumanBytes,
		"shortTime":    shortTime,
		"default":      defaultStr,
		"u64":          func(v uint64) int64 { return int64(v) },
		"statusText":   statusText,
		"shortVersion": shortPanelVersion,
	}
	tpl := buildTemplates(funcs, []string{"dashboard"})["dashboard"]
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "content", pageData{
		Translate: Translator("ru"),
		Data:      data,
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

func TestDashboardPanelBetaUpdateTile(t *testing.T) {
	got := renderDashboardData(t, &dashboardData{
		Overview:             &overviewData{Installed: true, Status: "RUNNING", Running: true},
		PanelVersion:         "0.4.1-beta.c5ae44d",
		PanelLatest:          "beta",
		PanelUpdateAvailable: true,
		PanelChecked:         true,
		PanelCanUpdate:       true,
		PanelChannel:         "beta",
	})
	if !strings.Contains(got, T("ru", "dash.panel_update_beta")) {
		t.Fatal("dashboard is missing the beta update label")
	}
	if !strings.Contains(got, "v0.4.1-beta") || strings.Contains(got, "v0.4.1-beta.c5ae44d") {
		t.Fatal("dashboard must show the short beta version without the commit")
	}
	if strings.Contains(got, "vbeta") {
		t.Fatal("dashboard must not render vbeta")
	}
}

func TestDashboardShowsCheckFormWhenCurrent(t *testing.T) {
	got := renderDashboardData(t, &dashboardData{
		Overview:             &overviewData{Installed: true, Status: "RUNNING", Running: true},
		PanelVersion:         "0.4.2",
		PanelLatest:          "0.4.2",
		PanelUpdateAvailable: false,
		PanelChecked:         true,
		PanelCanUpdate:       true,
		PanelChannel:         "stable",
	})
	if !strings.Contains(got, `data-check-form`) {
		t.Fatal("dashboard is missing the check form")
	}
	if strings.Contains(got, `data-update-form`) {
		t.Fatal("dashboard must not offer an update form when current")
	}
	if strings.Contains(got, `has-update`) {
		t.Fatal("current panel must not have the update glow")
	}
}

func TestDashboardPanelUpdateDialog(t *testing.T) {
	got := renderDashboardData(t, &dashboardData{
		Overview:             &overviewData{Installed: true, Status: "RUNNING", Running: true},
		PanelVersion:         "0.4.1",
		PanelLatest:          "0.4.2",
		PanelUpdateAvailable: true,
		PanelChecked:         true,
		PanelCanUpdate:       true,
		PanelChannel:         "stable",
		PanelHasNotes:        true,
	})
	for _, want := range []string{`id="panel-update-dialog"`, `data-update-start`, `data-update-form`, `data-check-form`, `has-update`, `data-status-url="/updates/status"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("dashboard update dialog is missing %q", want)
		}
	}
}

func TestDashboardPanelUpdateTile(t *testing.T) {
	got := renderDashboardData(t, &dashboardData{
		Overview:             &overviewData{Installed: true, Status: "RUNNING", Running: true},
		PanelVersion:         "0.3.3",
		PanelLatest:          "0.3.4",
		PanelUpdateAvailable: true,
		PanelChecked:         true,
		PanelCanUpdate:       true,
	})
	if !strings.Contains(got, "v0.3.3") || !strings.Contains(got, "v0.3.4") {
		t.Fatal("dashboard is missing panel versions")
	}
	if !strings.Contains(got, T("ru", "dash.panel_update")+" v0.3.4") {
		t.Fatal("dashboard update link does not include the target version")
	}
	if !strings.Contains(got, `action="/updates/install"`) {
		t.Fatal("dashboard is missing the panel update action")
	}
}
