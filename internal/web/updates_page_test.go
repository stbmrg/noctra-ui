package web

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/store"
)

func renderUpdatesPage(t *testing.T, data *updatesPageData) string {
	t.Helper()
	funcs := template.FuncMap{
		"shortVersion": shortPanelVersion,
		"shortTime":    shortTime,
		"default":      defaultStr,
	}
	tpl := buildTemplates(funcs, []string{"updates"})["updates"]
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "content", pageData{
		Translate: Translator("ru"),
		Data:      data,
	}); err != nil {
		t.Fatalf("render updates page: %v", err)
	}
	return out.String()
}

func TestUpdatesPageUsesDistinctLabels(t *testing.T) {
	got := renderUpdatesPage(t, &updatesPageData{
		Overview:       &overviewData{Installed: true, Version: "3.40.0"},
		PanelVersion:   "0.4.2-beta.20405ea",
		PanelChannel:   "beta",
		PanelCanUpdate: true,
		MitaInstalled:  "3.40.0",
		MitaLatest:     "3.40.0",
	})
	for _, want := range []string{
		"Веб-интерфейс",
		"Прокси-протокол",
		"Автообновление",
		"По времени сервера",
		"Версия для установки",
		"Выберите версию для обновления или отката.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("updates page is missing %q", want)
		}
	}
	if strings.Contains(got, "Диагностика") {
		t.Fatal("updates page must not reuse the diagnostics subtitle")
	}
	if strings.Contains(got, "page-head") || strings.Contains(got, "<h2>Обновления</h2>") {
		t.Fatal("updates page must not repeat the title in its content")
	}
}

func TestUpdatesPageCascadeWarning(t *testing.T) {
	got := renderUpdatesPage(t, &updatesPageData{
		Overview:       &overviewData{Installed: true, Version: "3.40.0"},
		PanelVersion:   "0.7.1",
		PanelCanUpdate: true,
		MitaInstalled:  "3.40.0",
		MitaLatest:     "3.41.0",
		CascadeActive:  true,
		CascadeNames:   "exit-b",
		CascadeCount:   1,
	})
	for _, want := range []string{
		T("ru", "updates.cascade_warning_title"),
		"exit-b",
		T("ru", "updates.cascade_confirm_check"),
		T("ru", "updates.auto_cascade_blocked"),
		"data-cascade-confirm",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("updates page is missing cascade warning %q", want)
		}
	}
}

func TestUpdatesLayoutUsesPageSubtitle(t *testing.T) {
	funcs := template.FuncMap{
		"shortVersion": shortPanelVersion,
		"shortTime":    shortTime,
		"default":      defaultStr,
	}
	tpl := buildTemplates(funcs, []string{"updates"})["updates"]
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "layout", pageData{
		Title:      "Обновления",
		Subtitle:   "Версии, проверка и установка",
		PanelTitle: "Noctra UI",
		Active:     "updates",
		Path:       "/updates",
		Lang:       "ru",
		Theme:      "dark",
		Admin:      &store.Admin{Username: "admin"},
		Translate:  Translator("ru"),
		Data: &updatesPageData{
			Overview:     &overviewData{Installed: true},
			PanelVersion: "0.4.2-beta.4f60a53",
			PanelChannel: "beta",
		},
	}); err != nil {
		t.Fatalf("render updates layout: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "<h1>Обновления</h1>") {
		t.Fatal("updates layout is missing the page title")
	}
	if !strings.Contains(got, "Версии, проверка и установка") {
		t.Fatal("updates layout is missing the page subtitle")
	}
	if strings.Contains(got, "Панель управления протоколом mieru") {
		t.Fatal("updates layout must replace the global subtitle")
	}
}

func TestUpdatesPageShowsNoneInsteadOfAvailableVersions(t *testing.T) {
	got := renderUpdatesPage(t, &updatesPageData{
		Overview:          &overviewData{Installed: true, Version: "3.40.0"},
		PanelVersion:      "0.4.2-beta.7aca0fa",
		PanelLatest:       "9.99.9",
		PanelLatestCommit: "deadbeef",
		PanelChannel:      "beta",
		PanelCanUpdate:    true,
		MitaInstalled:     "3.40.0",
		MitaLatest:        "9.99.9",
	})
	if !strings.Contains(got, "<span>Статус</span><b>Обновлений нет</b>") {
		t.Fatal("panel card must show the no-updates status")
	}
	if !strings.Contains(got, "<span data-mita-status-label>Статус</span><b data-mita-status-value>Обновлений нет</b>") {
		t.Fatal("mieru card must show the no-updates status")
	}
	if strings.Contains(got, "<span>Доступная версия</span><b>Бета-сборка") {
		t.Fatal("panel card must not show the beta build when no update is available")
	}
	if strings.Contains(got, "<span>Доступная версия</span><b>9.99.9</b>") {
		t.Fatal("mieru card must not show an available version when no update is available")
	}
	if !strings.Contains(got, "data-mita-install disabled") {
		t.Fatal("mieru install button must be disabled when no update is selected")
	}
	if !strings.Contains(got, "data-mita-open-update hidden") {
		t.Fatal("mieru card update button must be hidden when no update is available")
	}
}

func TestUpdatesPageRendersPanelAndMita(t *testing.T) {
	got := renderUpdatesPage(t, &updatesPageData{
		Overview:             &overviewData{Installed: true, Version: "3.40.0"},
		PanelVersion:         "0.4.2-beta.d6104a3",
		PanelLatest:          "beta",
		PanelLatestCommit:    "d6104a3",
		PanelUpdateAvailable: true,
		PanelChecked:         true,
		PanelCanUpdate:       true,
		PanelChannel:         "beta",
		PanelHasNotes:        true,
		MitaInstalled:        "3.40.0",
		MitaLatest:           "3.41.0",
		MitaUpdateAvailable:  true,
		MitaCanInstall:       true,
		MitaVersions: []mitaVersionOption{
			{Value: "latest", Label: "Последняя версия · 3.41.0", Selected: true},
			{Value: "3.40.0", Label: "3.40.0 (установлена)"},
			{Value: "3.39.0", Label: "3.39.0"},
		},
	})
	for _, want := range []string{
		"Панель Noctra UI",
		"mieru",
		"data-check-form",
		"data-mita-check",
		"data-mita-open-update",
		`id="mita-update-dialog"`,
		"data-mita-dialog-title",
		"data-mita-install-form",
		"data-mita-version",
		"data-mita-install",
		`option value="3.39.0"`,
		`href="/updates/whats-new"`,
		`href="https://github.com/enfein/mieru/releases"`,
		">Обновить</button>",
		"data-update-form",
		`action="/updates/mieru"`,
		`id="panel-update-dialog"`,
		"v0.4.2-beta",
		"d6104a3",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("updates page is missing %q", want)
		}
	}
	if strings.Contains(got, "v0.4.2-beta.d6104a3") {
		t.Fatal("updates page must show the short panel version")
	}
	if strings.Contains(got, "updates?check=1#mieru") {
		t.Fatal("mieru check must not navigate to an anchor")
	}
	if strings.Index(got, "data-check-form") > strings.Index(got, `href="/updates/whats-new"`) {
		t.Fatal("panel What's new button must be to the right of the check button")
	}
	if strings.Index(got, "data-mita-check") > strings.Index(got, `href="https://github.com/enfein/mieru/releases"`) {
		t.Fatal("mieru What's new button must be to the right of the check button")
	}
	if strings.Contains(got, "Канал: Бета") || strings.Contains(got, "Канал: Стабильная") {
		t.Fatal("update cards must not repeat channel labels")
	}
}
