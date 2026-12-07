package web

import (
	"regexp"
	"testing"
)

func TestExtractChangelogSection(t *testing.T) {
	md := `# Changelog

## 0.9.4 — fixes

- item a
- item b

## 0.9.3 — sync

- item c
`
	if got := extractChangelogSection(md, ""); got != "## 0.9.4 — fixes\n\n- item a\n- item b" {
		t.Fatalf("newest section = %q", got)
	}
	if got := extractChangelogSection(md, "0.9.3"); got != "## 0.9.3 — sync\n\n- item c" {
		t.Fatalf("versioned section = %q", got)
	}
	if got := extractChangelogSection(md, "1.0.0"); got != "" {
		t.Fatalf("missing section = %q, want empty", got)
	}
}

func TestPanelNotesForBindsToVersion(t *testing.T) {
	s, st := newNodesTestServer(t)
	_ = st.SetSetting("panel_latest_notes", "notes-body")
	_ = st.SetSetting("panel_latest_notes_version", "v1.2.3")
	if got := s.panelNotesFor("1.2.3"); got != "notes-body" {
		t.Fatalf("notes for matching version = %q", got)
	}
	if got := s.panelNotesFor("1.2.4"); got != "" {
		t.Fatalf("notes for another version = %q, want empty", got)
	}
}

func TestCompatCellsLocalized(t *testing.T) {
	s, _ := newNodesTestServer(t)
	cyr := regexp.MustCompile("[А-Яа-яЁё]")
	en := s.compatReport("en")
	for _, row := range en.Rows {
		for _, cell := range []string{row.Clash, row.Hiddify, row.Official, row.Links} {
			if cyr.MatchString(cell) {
				t.Errorf("EN compat cell contains Cyrillic: %q", cell)
			}
		}
	}
}

func TestNewUIStrings094(t *testing.T) {
	keys := []string{
		"nodes.compare_title",
		"nodes.rollout_mtu_keep",
		"nodes.rollout_canary",
		"diag.updates_moved",
		"diag.d_agent",
		"user.qr_reveal_hint",
		"dash.strip_version",
		"outbounds.c_sep_outbound",
		"explain.d_custom_rule",
		"explain.d_no_custom",
		"diag.d_ports_fail",
		"glossary.title",
		"glossary.mita_d",
		"glossary.cascade_d",
		"glossary.degraded_d",
		"settings.telegram",
		"settings.telegram_test",
		"tg.help",
		"tg.node_down",
		"tg.panel_update",
	}
	for _, key := range keys {
		if msg := T("ru", key); msg == key || msg == "" {
			t.Errorf("missing Russian translation for %q", key)
		}
		if msg := T("en", key); msg == key || msg == "" {
			t.Errorf("missing English translation for %q", key)
		}
	}
}
