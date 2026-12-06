package web

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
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
		"Версии, проверка и установка",
		"Веб-интерфейс",
		"Прокси-протокол",
		"Автообновление",
		"По времени сервера",
		"Версия для установки",
		"Оставьте пустым, чтобы установить последнюю версию.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("updates page is missing %q", want)
		}
	}
	if strings.Contains(got, "Диагностика") {
		t.Fatal("updates page must not reuse the diagnostics subtitle")
	}
	if strings.Count(got, "<h2>Обновления</h2>") != 1 {
		t.Fatal("updates page must not repeat the page title in a section")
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
	})
	for _, want := range []string{
		"Панель Noctra UI",
		"mieru",
		"data-check-form",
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
}
