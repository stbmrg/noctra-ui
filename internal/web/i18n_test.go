package web

import "testing"

func TestNavigationLabels(t *testing.T) {
	cases := []struct {
		lang, key, want string
	}{
		{"ru", "nav.connections", "Сессии"},
		{"ru", "nav.outbounds", "Подключения"},
		{"ru", "conn.title", "Активные сессии"},
		{"ru", "users.search_ph", "Поиск"},
		{"en", "users.search_ph", "Search"},
		{"ru", "outbounds.title", "Подключения"},
		{"en", "nav.connections", "Sessions"},
		{"en", "nav.outbounds", "Connections"},
		{"en", "conn.title", "Active sessions"},
		{"en", "outbounds.title", "Connections"},
	}
	for _, tc := range cases {
		if got := T(tc.lang, tc.key); got != tc.want {
			t.Errorf("T(%q, %q) = %q, want %q", tc.lang, tc.key, got, tc.want)
		}
	}
	for _, lang := range []string{"ru", "en"} {
		if T(lang, "nav.connections") == T(lang, "nav.outbounds") {
			t.Errorf("%s: navigation must not contain duplicate Connections labels", lang)
		}
	}
}

func TestDiagnosticStatusTranslations(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{statusText("RUNNING", "ru"), "РАБОТАЕТ"},
		{statusText("IDLE", "ru"), "ОСТАНОВЛЕН"},
		{systemdText("active", "ru"), "активна"},
		{systemdText("failed", "ru"), "не активна"},
		{ntpText("yes", "ru"), "синхронизировано"},
		{ntpText("no", "ru"), "не синхронизировано"},
		{ntpText("", "ru"), "нет данных"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("translation = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestNewUII18nKeysExist(t *testing.T) {
	keys := []string{
		"server.mtu_help",
		"server.logging_help",
		"server.metrics_interval_help",
		"server.preset_strong_desc",
		"settings.multiplexing_help",
		"settings.handshake_help",
		"diag.systemd_help",
		"diag.status_help_bbr",
		"diag.service_status_help",
		"diag.cert_title",
		"diag.cert_browser_hint",
		"diag.checks",
		"panel.check_rate_limited",
		"panel.check_rate_limited_soon",
		"diag.check_ping_desc",
		"diag.check_tcp_desc",
		"diag.check_trace_desc",
		"outbounds.intro",
		"outbounds.example2",
		"outbounds.action_help",
		"nodes.intro",
		"nodes.security_text",
		"nodes.err_token_required",
		"nodes.setup_firewall",
		"nodes.user_access",
		"nodes.mtu_help",
		"nodes.health_note",
		"nodes.network_not_applied",
		"nodes.auth_mode",
		"nodes.enroll_title",
		"nodes.enroll_https_warning",
		"nodes.setup_methods",
		"nodes.setup_manual",
		"nodes.setup_enroll",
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
